package api

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"insightscope/go-backend/internal/data"
	"insightscope/go-backend/internal/wiki"
)

func (s Server) registerWiki(api *gin.RouterGroup) {
	group := api.Group("/wiki")
	group.POST("/generate", s.generateWiki)
	group.GET("/pages", s.listWiki)
	group.POST("/search", s.searchWikiSemantically)
	group.GET("/embedding-provider", s.wikiEmbeddingProvider)
	group.GET("/pages/:key", s.readWiki)
	group.GET("/pages/id/:id", s.readWiki)
	group.GET("/pages/by-card/:problemId", s.wikiForCard)
	group.PUT("/pages/:id", s.updateWiki)
	group.DELETE("/pages/:id", s.requireAdmin, s.deleteWiki)
	group.POST("/pages/:id/preview", s.previewWiki)
	group.POST("/pages/:id/publish", s.changeWikiStatus(wiki.Published))
	group.POST("/pages/:id/archive", s.changeWikiStatus(wiki.Archived))
	group.GET("/pages/:key/suggest-links", s.suggestWikiLinks)
	group.POST("/pages/:id/match-recurrence", s.matchWikiRecurrence)
	group.POST("/pages/:id/links", s.addWikiLink)
	group.DELETE("/links/:id", s.deleteWikiLink)
}

func wikiError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		c.JSON(404, gin.H{"error": "问题卡片或 Wiki 页面不存在"})
	case errors.Is(err, wiki.ErrFields), errors.Is(err, errWikiRootCause):
		c.JSON(400, gin.H{"error": err.Error()})
	case errors.Is(err, wiki.ErrState):
		c.JSON(409, gin.H{"error": err.Error()})
	default:
		_ = c.Error(err)
		c.JSON(500, gin.H{"error": "服务器内部错误"})
	}
}

func wikiID(c *gin.Context, key string) (uint64, bool) {
	id, err := strconv.ParseUint(c.Param(key), 10, 64)
	if err != nil || id == 0 {
		c.JSON(400, gin.H{"error": "ID 不合法"})
		return 0, false
	}
	return id, true
}

func (s Server) wikiPages(c *gin.Context) *gorm.DB {
	return s.DB.WithContext(c.Request.Context()).Table("wiki_pages w").
		Joins("JOIN problem_cards p ON p.id = w.problem_card_id").
		Select("w.*, p.datasetId AS dataset_id")
}

func filterWikiDataset(query *gorm.DB, dataset string) *gorm.DB {
	if dataset != "" {
		return query.Where("p.datasetId = ?", dataset)
	}
	return query
}

// Limit counts, list rows, and linked summaries at the database layer.
func (s Server) wikiVisible(c *gin.Context, query *gorm.DB, published bool) *gorm.DB {
	if !s.AuthEnabled {
		return query
	}
	user, ok := currentUser(c)
	if !ok {
		return query.Where("1 = 0")
	}
	if user.Role == "admin" {
		return query
	}
	query = query.Where("EXISTS (SELECT 1 FROM dataset_permissions dp WHERE dp.datasetId = p.datasetId AND dp.userId = ? AND dp.permission = ?)", user.ID, permView)
	manage := "EXISTS (SELECT 1 FROM dataset_permissions dp WHERE dp.datasetId = p.datasetId AND dp.userId = ? AND dp.permission = ?)"
	if published {
		return query
	}
	return query.Where("(w.status = ? OR "+manage+")", wiki.Published, user.ID, permProblems)
}

var wikiLikeEscapes = strings.NewReplacer("!", "!!", "%", "!%", "_", "!_")

func wikiLikePattern(text string) string {
	return "%" + wikiLikeEscapes.Replace(text) + "%"
}

func filterWikiTagAndModule(query *gorm.DB, tag, module string) *gorm.DB {
	if tag = strings.TrimSpace(tag); tag != "" {
		query = query.Where("JSON_SEARCH(w.tags, 'one', ?, '!') IS NOT NULL", wikiLikePattern(tag))
	}
	if module = strings.TrimSpace(module); module != "" {
		query = query.Where("w.module LIKE ? ESCAPE '!'", wikiLikePattern(module))
	}
	return query
}

func (s Server) listWiki(c *gin.Context) {
	status := c.DefaultQuery("status", wiki.Published)
	if status != "all" && status != wiki.Published && status != wiki.Draft && status != wiki.Archived {
		c.JSON(400, gin.H{"error": "Wiki 状态不合法"})
		return
	}
	pageNumber, err := strconv.Atoi(c.DefaultQuery("page", "1"))
	if err != nil || pageNumber < 1 || pageNumber > 100000 {
		c.JSON(400, gin.H{"error": "页码不合法"})
		return
	}
	pages := filterWikiDataset(s.wikiPages(c), c.Query("dataset")).Session(&gorm.Session{})
	base := s.wikiVisible(c, pages, status == wiki.Published)
	if status != "all" {
		base = base.Where("w.status = ?", status)
	}
	if keyword := strings.TrimSpace(c.Query("keyword")); keyword != "" {
		pattern := wikiLikePattern(keyword)
		base = base.Where(`(w.title LIKE @pattern ESCAPE '!' OR w.symptoms LIKE @pattern ESCAPE '!'
			OR w.impact LIKE @pattern ESCAPE '!' OR w.root_cause LIKE @pattern ESCAPE '!'
			OR w.workaround LIKE @pattern ESCAPE '!' OR w.resolution LIKE @pattern ESCAPE '!'
			OR w.standard_reply LIKE @pattern ESCAPE '!' OR w.module LIKE @pattern ESCAPE '!'
			OR w.introduced_version LIKE @pattern ESCAPE '!' OR w.fixed_version LIKE @pattern ESCAPE '!'
			OR JSON_SEARCH(w.tags, 'one', @pattern, '!') IS NOT NULL)`, map[string]any{"pattern": pattern})
	}
	base = filterWikiTagAndModule(base, c.Query("tag"), c.Query("module"))
	var total, drafts int64
	if err := base.Session(&gorm.Session{}).Count(&total).Error; err != nil {
		wikiError(c, err)
		return
	}
	if err := s.wikiVisible(c, pages, false).Where("w.status = ?", wiki.Draft).Count(&drafts).Error; err != nil {
		wikiError(c, err)
		return
	}
	const pageSize = 20
	rows := []data.WikiPage{}
	if status == "all" {
		base = base.Order("CASE w.status WHEN 'published' THEN 1 WHEN 'draft' THEN 2 ELSE 3 END")
	}
	if err := base.Order("w.updated_at DESC, w.id DESC").Limit(pageSize).Offset((pageNumber - 1) * pageSize).Find(&rows).Error; err != nil {
		wikiError(c, err)
		return
	}
	c.JSON(200, gin.H{"pages": rows, "total": total, "page": pageNumber, "pageSize": pageSize, "draftCount": drafts})
}

func (s Server) wikiForCard(c *gin.Context) {
	id, ok := wikiID(c, "problemId")
	if !ok {
		return
	}
	var card data.ProblemCard
	if err := s.DB.WithContext(c.Request.Context()).Select("id", "datasetId").First(&card, id).Error; err != nil {
		wikiError(c, err)
		return
	}
	if s.permissionDenied(c, card.DatasetID, permView) {
		return
	}
	var page data.WikiPage
	result := s.wikiVisible(c, s.wikiPages(c), false).Where("w.problem_card_id = ?", id).Limit(1).Find(&page)
	if result.Error != nil {
		wikiError(c, result.Error)
		return
	}
	if result.RowsAffected == 0 {
		c.JSON(200, gin.H{"page": nil})
		return
	}
	if wikiExpired(page) {
		page.GenerationStatus, page.GenerationError = wiki.Failed, "生成超时，可以重试或手动填写"
	}
	c.JSON(200, gin.H{"page": page})
}

func (s Server) readWiki(c *gin.Context) {
	query := s.wikiVisible(c, s.wikiPages(c), false)
	if c.Param("id") != "" {
		id, ok := wikiID(c, "id")
		if !ok {
			return
		}
		query = query.Where("w.id = ?", id)
	} else {
		query = query.Where("w.slug = ?", c.Param("key"))
	}
	var page data.WikiPage
	if err := query.Take(&page).Error; err != nil {
		wikiError(c, err)
		return
	}
	if wikiExpired(page) {
		page.GenerationStatus, page.GenerationError = wiki.Failed, "生成超时，可以重试或手动填写"
	}
	var links = []data.WikiLink{}
	var timeline = []data.WikiTimelineEvent{}
	linkQuery := s.wikiVisible(c, s.wikiPages(c), false).Joins("JOIN wiki_links l ON l.to_page_id = w.id")
	if err := linkQuery.Where("l.from_page_id = ?", page.ID).Select("l.*, w.title, w.slug").Order("l.id DESC").Find(&links).Error; err != nil {
		wikiError(c, err)
		return
	}
	if err := s.DB.WithContext(c.Request.Context()).Where("page_id = ?", page.ID).Order("id DESC").Limit(100).Find(&timeline).Error; err != nil {
		wikiError(c, err)
		return
	}
	reviewProgress, err := wikiCardReviewProgress(s.DB.WithContext(c), page.DatasetID, page.ProblemCardID)
	if err != nil {
		wikiError(c, err)
		return
	}
	c.JSON(200, gin.H{"page": page, "links": links, "timeline": timeline, "reviewProgress": reviewProgress, "canManage": s.hasPermission(c, page.DatasetID, permProblems)})
}

func (s Server) managedWiki(c *gin.Context, id uint64) (data.WikiPage, bool) {
	var page data.WikiPage
	if err := s.wikiPages(c).Where("w.id = ?", id).Take(&page).Error; err != nil {
		wikiError(c, err)
		return page, false
	}
	return page, !s.permissionDenied(c, page.DatasetID, permProblems)
}

func (s Server) managedWikiParam(c *gin.Context) (data.WikiPage, bool) {
	id, ok := wikiID(c, "id")
	if !ok {
		return data.WikiPage{}, false
	}
	return s.managedWiki(c, id)
}

func bindWikiFields(c *gin.Context) (data.WikiFields, bool) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 140000)
	var fields data.WikiFields
	if c.ShouldBindJSON(&fields) != nil {
		c.JSON(400, gin.H{"error": "Wiki 字段不合法"})
		return fields, false
	}
	for _, field := range []*string{&fields.Module, &fields.IntroducedVersion, &fields.FixedVersion} {
		*field = strings.TrimSpace(*field)
	}
	if err := wiki.Validate(&fields); err != nil {
		wikiError(c, err)
		return fields, false
	}
	return fields, true
}

func (s Server) previewWiki(c *gin.Context) {
	if _, ok := s.managedWikiParam(c); !ok {
		return
	}
	if fields, ok := bindWikiFields(c); ok {
		c.JSON(200, gin.H{"content_md": wiki.Render(fields)})
	}
}

func (s Server) mutateWiki(c *gin.Context, id uint64, mutate func(*gorm.DB, *data.WikiPage) error) {
	var page data.WikiPage
	err := s.DB.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&page, id).Error; err != nil {
			return err
		}
		if wikiExpired(page) {
			if err := failWiki(tx, page.ID, page.GenerationAttempt, "生成超时，可以重试或手动填写"); err != nil {
				return err
			}
			page.GenerationStatus = wiki.Failed
		}
		if err := mutate(tx, &page); err != nil {
			return err
		}
		return tx.First(&page, id).Error
	})
	if err != nil {
		wikiError(c, err)
		return
	}
	c.JSON(200, gin.H{"page": page})
}

func (s Server) updateWiki(c *gin.Context) {
	page, ok := s.managedWikiParam(c)
	if !ok {
		return
	}
	fields, ok := bindWikiFields(c)
	if !ok {
		return
	}
	s.mutateWiki(c, page.ID, func(tx *gorm.DB, page *data.WikiPage) error {
		if page.Status == wiki.Archived || page.GenerationStatus == wiki.Generating {
			return wiki.ErrState
		}
		if page.Status == wiki.Published && fields.Title == "" {
			return wiki.ErrFields
		}
		if fields.RootCause != "" && fields.RootCause != page.RootCause {
			var source data.ProblemCard
			if err := tx.Select("id", "note").First(&source, page.ProblemCardID).Error; err != nil {
				return err
			}
			if !strings.Contains(source.Note, fields.RootCause) {
				return errWikiRootCause
			}
		}
		if err := writeWikiFields(tx, page, fields); err != nil {
			return err
		}
		return wiki.Timeline(tx, page.ID, "updated", "更新知识内容")
	})
}

var errWikiRootCause = errors.New("根因必须摘自问题卡片的处理备注")

func writeWikiFields(tx *gorm.DB, page *data.WikiPage, fields data.WikiFields) error {
	page.WikiFields = fields
	page.ContentMD = wiki.Render(fields)
	return tx.Model(page).Select("Title", "Symptoms", "Impact", "RootCause", "Workaround", "Resolution", "StandardReply",
		"Tags", "Module", "IntroducedVersion", "FixedVersion", "ContentMD", "UpdatedAt").Updates(page).Error
}

func (s Server) changeWikiStatus(status string) gin.HandlerFunc {
	return func(c *gin.Context) {
		page, ok := s.managedWikiParam(c)
		if !ok {
			return
		}
		s.mutateWiki(c, page.ID, func(tx *gorm.DB, page *data.WikiPage) error {
			return wiki.ChangeStatus(tx, page, status, problemActor(c))
		})
	}
}

func (s Server) deleteWiki(c *gin.Context) {
	id, ok := wikiID(c, "id")
	if !ok {
		return
	}
	result := s.DB.WithContext(c.Request.Context()).Delete(&data.WikiPage{}, id)
	if result.Error != nil {
		wikiError(c, result.Error)
		return
	}
	if result.RowsAffected == 0 {
		wikiError(c, gorm.ErrRecordNotFound)
		return
	}
	c.Status(http.StatusNoContent)
}

func (s Server) suggestWikiLinks(c *gin.Context) {
	id, ok := wikiID(c, "key")
	if !ok {
		return
	}
	page, ok := s.managedWiki(c, id)
	if !ok {
		return
	}
	var links = []data.WikiLink{}
	err := s.wikiVisible(c, s.wikiPages(c), true).
		Where("w.id <> ? AND w.status = ?", id, wiki.Published).
		Where("((? <> '' AND w.fixed_version = ?) OR (? <> '' AND w.module = ?))", page.FixedVersion, page.FixedVersion, page.Module, page.Module).
		Where("NOT EXISTS (SELECT 1 FROM wiki_links l WHERE l.from_page_id = ? AND l.to_page_id = w.id)", id).
		Select("w.id AS to_page_id, w.title, w.slug, IF(? <> '' AND w.fixed_version = ?, 'same_version', 'same_module') AS link_type", page.FixedVersion, page.FixedVersion).
		Order("w.updated_at DESC, w.id DESC").Limit(10).Find(&links).Error
	if err != nil {
		wikiError(c, err)
		return
	}
	pages := []struct {
		ID    uint64 `json:"id,string"`
		Title string `json:"title"`
	}{}
	if err := s.wikiVisible(c, s.wikiPages(c), true).
		Where("p.datasetId = ? AND w.id <> ? AND w.status = ?", page.DatasetID, id, wiki.Published).
		Where("NOT EXISTS (SELECT 1 FROM wiki_links l WHERE l.from_page_id = ? AND l.to_page_id = w.id)", id).
		Select("w.id, w.title").Order("w.title ASC, w.id ASC").Scan(&pages).Error; err != nil {
		wikiError(c, err)
		return
	}
	c.JSON(200, gin.H{"links": links, "pages": pages})
}

func (s Server) addWikiLink(c *gin.Context) {
	id, ok := wikiID(c, "id")
	if !ok {
		return
	}
	page, ok := s.managedWiki(c, id)
	if !ok {
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 4096)
	var input struct {
		TargetID uint64 `json:"to_page_id,string"`
		LinkType string `json:"link_type"`
	}
	if c.ShouldBindJSON(&input) != nil || input.TargetID == 0 || input.TargetID == id {
		c.JSON(400, gin.H{"error": "请选择其他 Wiki 页面"})
		return
	}
	var target data.WikiPage
	if err := s.wikiVisible(c, s.wikiPages(c), true).Where("w.id = ? AND w.status = ?", input.TargetID, wiki.Published).Take(&target).Error; err != nil {
		wikiError(c, err)
		return
	}
	valid := input.LinkType == "manual" || input.LinkType == "recurrence_of" ||
		input.LinkType == "same_version" && page.FixedVersion != "" && page.FixedVersion == target.FixedVersion ||
		input.LinkType == "same_module" && page.Module != "" && page.Module == target.Module
	if !valid {
		c.JSON(400, gin.H{"error": "关联类型不合法"})
		return
	}
	if input.LinkType == "manual" && page.DatasetID != target.DatasetID {
		c.JSON(400, gin.H{"error": "请选择当前数据集的 Wiki 页面"})
		return
	}
	link := data.WikiLink{FromPageID: id, ToPageID: input.TargetID, LinkType: input.LinkType}
	db := s.DB.WithContext(c.Request.Context())
	if err := db.Clauses(clause.OnConflict{DoNothing: true}).Create(&link).Error; err != nil {
		wikiError(c, err)
		return
	}
	if link.ID == 0 {
		if err := db.Where("from_page_id = ? AND to_page_id = ? AND link_type = ?", id, input.TargetID, input.LinkType).Take(&link).Error; err != nil {
			wikiError(c, err)
			return
		}
	}
	c.JSON(200, gin.H{"link": link})
}

func (s Server) deleteWikiLink(c *gin.Context) {
	id, ok := wikiID(c, "id")
	if !ok {
		return
	}
	var link data.WikiLink
	db := s.DB.WithContext(c.Request.Context())
	if err := db.First(&link, id).Error; err != nil {
		wikiError(c, err)
		return
	}
	if _, ok := s.managedWiki(c, link.FromPageID); !ok {
		return
	}
	if err := db.Delete(&link).Error; err != nil {
		wikiError(c, err)
		return
	}
	c.Status(204)
}
