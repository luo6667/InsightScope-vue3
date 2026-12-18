package wiki

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/mozillazg/go-pinyin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"insightscope/go-backend/internal/data"
)

const (
	Draft      = "draft"
	Published  = "published"
	Archived   = "archived"
	Generating = "generating"
	Failed     = "failed"
	Ready      = "ready"
)

var ErrState = errors.New("Wiki 当前状态不允许此操作")
var ErrFields = errors.New("请检查标题、字段长度和标签数量")
var slugSeparators = regexp.MustCompile("[^a-z0-9]+")
var markdownEscapes = strings.NewReplacer("\\", "\\\\", "<", "\\<", ">", "\\>", "#", "\\#", "*", "\\*", "_", "\\_", "[", "\\[", "]", "\\]", "`", "\\`", "!", "\\!", "~", "\\~", "|", "\\|")

func SlugBase(title string, cardID uint64) string {
	args := pinyin.NewArgs()
	var transliterated strings.Builder
	for _, char := range strings.ToLower(title) {
		if ascii := char <= 127; ascii {
			transliterated.WriteRune(char)
		} else if sounds := pinyin.SinglePinyin(char, args); len(sounds) > 0 {
			fmt.Fprintf(&transliterated, "-%s-", sounds[0])
		} else {
			transliterated.WriteByte('-')
		}
	}
	slug := strings.Trim(slugSeparators.ReplaceAllString(transliterated.String(), "-"), "-")
	if slug == "" {
		return fmt.Sprintf("card-%d", cardID)
	}
	if len(slug) > 160 {
		slug = strings.TrimRight(slug[:160], "-")
	}
	if slug == "id" || slug == "by-card" {
		return "page-" + slug
	}
	return slug
}

func Render(fields data.WikiFields) string {
	sections := []struct{ name, content string }{
		{"症状", fields.Symptoms}, {"影响", fields.Impact}, {"根因", fields.RootCause},
		{"临时方案", fields.Workaround}, {"修复", fields.Resolution}, {"标准回复", fields.StandardReply},
	}
	title := strings.Join(strings.Fields(fields.Title), " ")
	if title == "" {
		title = "待补充"
	}
	var md strings.Builder
	fmt.Fprintf(&md, "# %s\n", markdownEscapes.Replace(title))
	for _, section := range sections {
		content := strings.TrimSpace(section.content)
		if content == "" {
			content = "待补充"
		}
		// Escape block prefixes as well as inline syntax, keeping user text as text.
		escaped := markdownEscapes.Replace(content)
		for _, prefix := range []string{"-", "+", "="} {
			escaped = strings.TrimPrefix(escaped, prefix)
			if strings.HasPrefix(content, prefix) {
				escaped = "\\" + prefix + escaped
			}
			escaped = strings.ReplaceAll(escaped, "\n"+prefix, "\n\\"+prefix)
		}
		fmt.Fprintf(&md, "\n## %s\n\n%s\n", section.name, escaped)
	}
	return md.String()
}

func Validate(fields *data.WikiFields) error {
	fields.Title = strings.TrimSpace(fields.Title)
	if utf8.RuneCountInString(fields.Title) > 200 || len(fields.Tags) > 12 {
		return ErrFields
	}
	for _, field := range []string{fields.Symptoms, fields.Impact, fields.RootCause, fields.Workaround, fields.Resolution, fields.StandardReply} {
		if utf8.RuneCountInString(field) > 4000 {
			return ErrFields
		}
	}
	for _, field := range []string{fields.Module, fields.IntroducedVersion, fields.FixedVersion} {
		if utf8.RuneCountInString(field) > 120 {
			return ErrFields
		}
	}
	tags := make([]string, 0, len(fields.Tags))
	for _, tag := range fields.Tags {
		tag = strings.TrimSpace(tag)
		if utf8.RuneCountInString(tag) > 50 {
			return ErrFields
		}
		if tag != "" {
			tags = append(tags, tag)
		}
	}
	fields.Tags = tags
	return nil
}

func Timeline(tx *gorm.DB, id uint64, kind, note string) error {
	return tx.Create(&data.WikiTimelineEvent{PageID: id, EventType: kind, Note: note}).Error
}

// DraftForCard runs with the source card locked. A unique slug retry also
// covers concurrent draft creation for cards with identical titles.
func DraftForCard(tx *gorm.DB, card data.ProblemCard, actor *uint64) (data.WikiPage, error) {
	page := data.WikiPage{}
	source := tx.Where("problem_card_id = ?", card.ID).Limit(1).Find(&page)
	if source.Error != nil {
		return page, source.Error
	}
	if source.RowsAffected > 0 {
		// Publication and editing lock the same row. Read the latest status before
		// allowing generation to change it.
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&page, page.ID).Error
		return page, err
	}
	var facts struct {
		FeedbackCount int64
		FirstSeenAt   *time.Time
	}
	err := tx.Table("problem_comment_links l").Joins("JOIN comments c ON c.id = l.commentId AND c.datasetId = ?", card.DatasetID).
		Where("l.problemId = ?", card.ID).Select("COUNT(*) AS feedback_count, MIN(c.timestamp) AS first_seen_at").Scan(&facts).Error
	if err != nil {
		return page, err
	}
	note := []rune(card.Note)
	if len(note) > 4000 {
		note = note[:4000]
	}
	page = data.WikiPage{
		ProblemCardID: card.ID, Status: Draft, CreatedBy: actor, ResolvedAt: card.ResolvedAt,
		FeedbackCount: facts.FeedbackCount, FirstSeenAt: facts.FirstSeenAt,
		WikiFields: data.WikiFields{Title: card.Title, RootCause: string(note), Tags: []string{}},
	}
	if err := tx.Model(&data.ProblemEvent{}).Where("problemId = ? AND kind = ?", card.ID, "recurrence").Count(&page.RecurrenceCount).Error; err != nil {
		return page, err
	}
	page.ContentMD = Render(page.WikiFields)
	base := SlugBase(card.Title, card.ID)
	for attempt := 1; ; attempt++ {
		page.Slug = base
		if attempt > 1 {
			page.Slug = fmt.Sprintf("%s-%d", base, attempt)
		}
		result := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&page)
		if result.Error != nil {
			return page, result.Error
		}
		if result.RowsAffected == 1 {
			return page, Timeline(tx, page.ID, "created", "创建草稿")
		}
		page.ID = 0
	}
}

func ChangeStatus(tx *gorm.DB, page *data.WikiPage, status string, actor *uint64) error {
	if page.GenerationStatus == Generating {
		return ErrState
	}
	switch {
	case page.Status == Draft && status == Published:
		if strings.TrimSpace(page.Title) == "" {
			return ErrFields
		}
		now := time.Now().UTC()
		if err := tx.Model(page).Updates(map[string]any{"status": status, "reviewed_by": actor, "published_at": now}).Error; err != nil {
			return err
		}
		return Timeline(tx, page.ID, "published", "发布知识页")
	case page.Status == Published && status == Archived:
		if err := tx.Model(page).Update("status", status).Error; err != nil {
			return err
		}
		return Timeline(tx, page.ID, "archived", "归档知识页")
	default:
		return ErrState
	}
}

func RecordRecurrence(tx *gorm.DB, cardID uint64) error {
	var page data.WikiPage
	result := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id").Where("problem_card_id = ?", cardID).Limit(1).Find(&page)
	if result.Error != nil || result.RowsAffected == 0 {
		return result.Error
	}
	if err := tx.Model(&page).Update("recurrence_count", gorm.Expr("recurrence_count + 1")).Error; err != nil {
		return err
	}
	return Timeline(tx, page.ID, "recurrence", "新增疑似复发反馈 +1")
}
