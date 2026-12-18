package api

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"insightscope/go-backend/internal/data"
	"insightscope/go-backend/internal/wiki"
)

// Keep this prefix stable: recurrence events also identify previously seen evidence.
const recurrenceEvidencePrefix = "修复后出现新增同类负面反馈，评论 #"

var errNoRecurrence = errors.New("没有待确认的复发提示")
var errRecurrenceChanged = errors.New("待核查反馈已更新，请刷新后核对再排除")

// Serialize link moves within a dataset before locking cards or comments.
func lockProblemDataset(tx *gorm.DB, datasetID string) error {
	var dataset data.Dataset
	return tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id").Where("id = ?", datasetID).First(&dataset).Error
}

func recordProblemRecurrence(tx *gorm.DB, card *data.ProblemCard, comment data.Comment, actorID *uint64) error {
	if card.Kind != "problem" || card.Status != "resolved" || card.MergedInto != nil || card.ResolvedAt == nil || card.EffectiveAt == nil ||
		!comment.Analyzed || comment.Sentiment != "neg" || !comment.CreatedAt.After(*card.ResolvedAt) || comment.Timestamp.Before(*card.EffectiveAt) {
		return nil
	}
	detail := fmt.Sprintf("%s%d", recurrenceEvidencePrefix, comment.ID)
	var seen int64
	if err := tx.Model(&data.ProblemEvent{}).Where("problemId = ? AND kind = ? AND detail = ? AND createdAt >= ?", card.ID, "recurrence", detail, *card.ResolvedAt).Count(&seen).Error; err != nil {
		return err
	}
	if seen != 0 {
		return nil
	}
	if err := tx.Create(&data.ProblemEvent{ProblemID: card.ID, Kind: "recurrence", Detail: detail, ActorID: actorID}).Error; err != nil {
		return err
	}
	if err := wiki.RecordRecurrence(tx, card.ID); err != nil {
		return err
	}
	return refreshProblemRecurrence(tx, card)
}

// Call with the card locked. Only recorded evidence can become a reminder: reading,
// moving old links or merging types must never backfill historical notifications.
func refreshProblemRecurrence(tx *gorm.DB, card *data.ProblemCard) error {
	var evidence struct {
		CommentID  uint64    `gorm:"column:commentId"`
		DetectedAt time.Time `gorm:"column:detectedAt"`
	}
	if card.Kind == "problem" && card.Status == "resolved" && card.MergedInto == nil && card.ResolvedAt != nil && card.EffectiveAt != nil {
		lastDismiss := tx.Model(&data.ProblemEvent{}).Select("COALESCE(MAX(id), 0)").Where("problemId = ? AND kind = ? AND createdAt >= ?", card.ID, "dismiss", *card.ResolvedAt)
		err := tx.Table("problem_events pe").Select("comments.id AS commentId, pe.createdAt AS detectedAt").
			Joins("JOIN comments ON comments.id = CAST(SUBSTRING(pe.detail, CHAR_LENGTH(?) + 1) AS UNSIGNED) AND pe.detail = CONCAT(?, comments.id)", recurrenceEvidencePrefix, recurrenceEvidencePrefix).
			Joins("JOIN problem_comment_links pcl ON pcl.commentId = comments.id AND pcl.problemId = pe.problemId").
			Where("pe.problemId = ? AND pe.kind = ? AND pe.createdAt >= ? AND pe.id > (?)", card.ID, "recurrence", *card.ResolvedAt, lastDismiss).
			Where("comments.datasetId = ? AND comments.createdAt > ? AND comments.timestamp >= ? AND comments.analyzed = ? AND comments.sentiment = ?", card.DatasetID, *card.ResolvedAt, *card.EffectiveAt, true, "neg").
			Order("pe.id DESC").Limit(1).Scan(&evidence).Error
		if err != nil {
			return err
		}
	}
	var detectedAt *time.Time
	var commentID *uint64
	if evidence.CommentID != 0 {
		detectedAt, commentID = &evidence.DetectedAt, &evidence.CommentID
	}
	if sameDueAt(card.RecurrenceAt, detectedAt) && sameOptionalID(card.RecurrenceCommentID, commentID) {
		return nil
	}
	if err := tx.Model(card).UpdateColumns(map[string]any{"recurrenceAt": detectedAt, "recurrenceCommentId": commentID}).Error; err != nil {
		return err
	}
	card.RecurrenceAt, card.RecurrenceCommentID = detectedAt, commentID
	return nil
}

// Validate existing reminders on reads too, including evidence removed outside a
// classification operation. This never creates an event or changes manual status.
func validateProblemRecurrence(db *gorm.DB, card *data.ProblemCard) error {
	if card.RecurrenceAt == nil {
		return nil
	}
	return db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(card, card.ID).Error; err != nil {
			return err
		}
		return refreshProblemRecurrence(tx, card)
	})
}

func (s Server) dismissRecurrence(c *gin.Context) {
	datasetID, ok := feedID(c)
	if !ok {
		return
	}
	id, ok := problemID(c)
	if !ok {
		return
	}
	var body struct {
		Reason    string `json:"reason"`
		CommentID string `json:"commentId"`
	}
	if c.ShouldBindJSON(&body) != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请填写 2–500 字的判断依据"})
		return
	}
	body.Reason = strings.TrimSpace(body.Reason)
	if len([]rune(body.Reason)) < 2 || len([]rune(body.Reason)) > 500 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请填写 2–500 字的判断依据"})
		return
	}
	var expectedID uint64
	if body.CommentID != "" {
		var err error
		expectedID, err = strconv.ParseUint(body.CommentID, 10, 64)
		if err != nil || expectedID == 0 {
			c.JSON(400, gin.H{"error": "证据评论 ID 不合法"})
			return
		}
	}
	err := s.DB.WithContext(c).Transaction(func(tx *gorm.DB) error {
		var card data.ProblemCard
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND datasetId = ? AND mergedInto IS NULL", id, strconv.FormatUint(datasetID, 10)).First(&card).Error; err != nil {
			return err
		}
		if err := refreshProblemRecurrence(tx, &card); err != nil {
			return err
		}
		if card.RecurrenceAt == nil {
			return errNoRecurrence
		}
		if expectedID != 0 && *card.RecurrenceCommentID != expectedID {
			return errRecurrenceChanged
		}
		if err := tx.Create(&data.ProblemEvent{ProblemID: id, Kind: "dismiss", Detail: fmt.Sprintf("排除疑似复发（当前待核查反馈，最新证据评论 #%d）：%s", *card.RecurrenceCommentID, body.Reason), ActorID: problemActor(c)}).Error; err != nil {
			return err
		}
		return refreshProblemRecurrence(tx, &card)
	})
	if err != nil {
		switch {
		case errors.Is(err, errNoRecurrence):
			c.JSON(400, gin.H{"error": err.Error()})
		case errors.Is(err, errRecurrenceChanged):
			c.JSON(409, gin.H{"error": err.Error()})
		case errors.Is(err, gorm.ErrRecordNotFound):
			c.JSON(404, gin.H{"error": "问题不存在"})
		default:
			c.JSON(500, gin.H{"error": "排除提醒失败，请刷新后重试"})
		}
		return
	}
	c.JSON(200, gin.H{"ok": true})
}
