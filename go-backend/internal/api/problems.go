package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"insightscope/go-backend/internal/data"
)

var errIgnoreReasonRequired = errors.New("忽略问题需要备注原因")

func validLocalStatus(v string) bool {
	return v == "pending" || v == "in_progress" || v == "resolved" || v == "ignored"
}
func validPriority(v string) bool { return v == "low" || v == "medium" || v == "high" }

func problemID(c *gin.Context) (uint64, bool) {
	id, err := strconv.ParseUint(c.Param("problemId"), 10, 64)
	if err != nil || id == 0 {
		c.JSON(400, gin.H{"error": "问题 ID 不合法"})
		return 0, false
	}
	return id, true
}

func problemJSON(card data.ProblemCard, count int64, recent int64) gin.H {
	overdue := card.DueAt != nil && time.Now().UTC().After(*card.DueAt) && (card.Status == "pending" || card.Status == "in_progress")
	var mergedInto *string
	if card.MergedInto != nil {
		value := strconv.FormatUint(*card.MergedInto, 10)
		mergedInto = &value
	}
	return gin.H{"id": strconv.FormatUint(card.ID, 10), "datasetId": card.DatasetID, "title": card.Title, "kind": card.Kind,
		"mergedInto": mergedInto,
		"status":     card.Status, "priority": card.Priority, "note": card.Note, "commentCount": count,
		"recentCount": recent, "createdAt": card.CreatedAt, "updatedAt": card.UpdatedAt,
		"assigneeId": card.AssigneeID, "dueAt": card.DueAt, "overdue": overdue,
		"resolvedAt": card.ResolvedAt, "effectiveAt": card.EffectiveAt,
		"recurrenceAt": card.RecurrenceAt, "recurrenceCommentId": card.RecurrenceCommentID}
}

func problemActor(c *gin.Context) *uint64 {
	if user, ok := currentUser(c); ok {
		return &user.ID
	}
	return nil
}

func sameDueAt(a, b *time.Time) bool {
	return a == nil && b == nil || a != nil && b != nil && a.Equal(*b)
}

func (s Server) listProblems(c *gin.Context) {
	id, ok := feedID(c)
	if !ok {
		return
	}
	datasetID := strconv.FormatUint(id, 10)
	var cards []data.ProblemCard
	if err := s.DB.WithContext(c).Where("datasetId = ? AND mergedInto IS NULL", datasetID).Order("updatedAt DESC").Find(&cards).Error; err != nil {
		c.JSON(500, gin.H{"error": "服务器内部错误"})
		return
	}
	items := make([]gin.H, 0, len(cards))
	type cardCounts struct {
		ProblemID uint64 `gorm:"column:problemId"`
		Total     int64  `gorm:"column:total"`
		Recent    int64  `gorm:"column:recent"`
	}
	var counts []cardCounts
	if len(cards) > 0 {
		ids := make([]uint64, 0, len(cards))
		for _, card := range cards {
			ids = append(ids, card.ID)
		}
		if err := s.DB.WithContext(c).Table("problem_comment_links pcl").Select("pcl.problemId, COUNT(*) AS total, SUM(CASE WHEN comments.timestamp >= ? THEN 1 ELSE 0 END) AS recent", time.Now().UTC().Add(-7*24*time.Hour)).Joins("LEFT JOIN comments ON comments.id = pcl.commentId").Where("pcl.problemId IN ?", ids).Group("pcl.problemId").Scan(&counts).Error; err != nil {
			c.JSON(500, gin.H{"error": "服务器内部错误"})
			return
		}
	}
	byID := make(map[uint64]cardCounts, len(counts))
	for _, count := range counts {
		byID[count.ProblemID] = count
	}
	for _, card := range cards {
		if err := validateProblemRecurrence(s.DB.WithContext(c), &card); err != nil {
			c.JSON(500, gin.H{"error": "新增反馈提醒查询失败"})
			return
		}
		count := byID[card.ID]
		items = append(items, problemJSON(card, count.Total, count.Recent))
	}
	c.JSON(200, gin.H{"problems": items})
}

var errProblemTypeLimit = errors.New("问题类型已达 10 个，请先合并已有类型")

// lockProblemTypeCapacity serializes all type creation for a dataset.
func lockProblemTypeCapacity(tx *gorm.DB, datasetID string) error {
	var dataset data.Dataset
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", datasetID).First(&dataset).Error; err != nil {
		return err
	}
	var count int64
	if err := tx.Model(&data.ProblemCard{}).Clauses(clause.Locking{Strength: "UPDATE"}).Where("datasetId = ? AND mergedInto IS NULL AND kind = ?", datasetID, "problem").Count(&count).Error; err != nil {
		return err
	}
	if count >= 10 {
		return errProblemTypeLimit
	}
	return nil
}

func (s Server) createProblem(c *gin.Context) {
	id, ok := feedID(c)
	if !ok {
		return
	}
	var body struct {
		Title    string `json:"title"`
		Priority string `json:"priority"`
	}
	if c.ShouldBindJSON(&body) != nil || strings.TrimSpace(body.Title) == "" || len([]rune(body.Title)) > 200 {
		c.JSON(400, gin.H{"error": "问题标题不合法"})
		return
	}
	if body.Priority == "" {
		body.Priority = "medium"
	}
	if !validPriority(body.Priority) {
		c.JSON(400, gin.H{"error": "优先级不合法"})
		return
	}
	datasetID := strconv.FormatUint(id, 10)
	var dataset data.Dataset
	if err := s.DB.WithContext(c).First(&dataset, id).Error; err != nil {
		c.JSON(404, gin.H{"error": "数据集不存在"})
		return
	}
	card := data.ProblemCard{DatasetID: datasetID, Kind: "problem", Title: strings.TrimSpace(body.Title), Status: "pending", Priority: body.Priority}
	if err := s.DB.WithContext(c).Transaction(func(tx *gorm.DB) error {
		if err := lockProblemTypeCapacity(tx, datasetID); err != nil {
			return err
		}
		if err := tx.Create(&card).Error; err != nil {
			return err
		}
		return tx.Create(&data.ProblemEvent{ProblemID: card.ID, Kind: "create", Detail: "创建问题卡片", ActorID: problemActor(c)}).Error
	}); err != nil {
		if errors.Is(err, errProblemTypeLimit) {
			c.JSON(409, gin.H{"error": err.Error()})
			return
		}
		c.JSON(500, gin.H{"error": "服务器内部错误"})
		return
	}
	c.JSON(201, gin.H{"problem": problemJSON(card, 0, 0)})
}

func (s Server) getProblem(c *gin.Context) {
	datasetID, ok := feedID(c)
	if !ok {
		return
	}
	id, ok := problemID(c)
	if !ok {
		return
	}
	page, ok := commentPageInt(c, "page", 1)
	if !ok {
		return
	}
	var card data.ProblemCard
	if err := s.DB.WithContext(c).Where("id = ? AND datasetId = ?", id, strconv.FormatUint(datasetID, 10)).First(&card).Error; err != nil {
		c.JSON(404, gin.H{"error": "问题不存在"})
		return
	}
	var count int64
	if err := validateProblemRecurrence(s.DB.WithContext(c), &card); err != nil {
		c.JSON(500, gin.H{"error": "新增反馈提醒查询失败"})
		return
	}
	if err := s.DB.WithContext(c).Model(&data.ProblemCommentLink{}).Where("problemId = ?", id).Count(&count).Error; err != nil {
		c.JSON(500, gin.H{"error": "服务器内部错误"})
		return
	}
	var rows []data.Comment
	if err := s.DB.WithContext(c).Joins("JOIN problem_comment_links pcl ON pcl.commentId = comments.id").Where("pcl.problemId = ?", id).Order("comments.timestamp DESC").Offset((page - 1) * 20).Limit(20).Find(&rows).Error; err != nil {
		c.JSON(500, gin.H{"error": "服务器内部错误"})
		return
	}
	links, err := commentSourceURLs(s.DB.WithContext(c), rows)
	if err != nil {
		c.JSON(500, gin.H{"error": "服务器内部错误"})
		return
	}
	comments := make([]gin.H, 0, len(rows))
	var commentIDs []uint64
	for _, row := range rows {
		commentIDs = append(commentIDs, row.ID)
	}
	var linkRows []data.ProblemCommentLink
	if len(commentIDs) > 0 {
		if err := s.DB.WithContext(c).Where("problemId = ? AND commentId IN ?", id, commentIDs).Find(&linkRows).Error; err != nil {
			c.JSON(500, gin.H{"error": "服务器内部错误"})
			return
		}
	}
	evidence := make(map[uint64]data.ProblemCommentLink, len(linkRows))
	for _, link := range linkRows {
		evidence[link.CommentID] = link
	}
	for _, row := range rows {
		link := evidence[row.ID]
		comments = append(comments, gin.H{"id": strconv.FormatUint(row.ID, 10), "content": row.Content, "author": row.Author, "platform": row.Platform, "timestamp": row.Timestamp, "sentiment": row.Sentiment, "sourceUrl": links[row.ID], "assignmentSource": link.Source, "assignmentEvidence": link.Evidence})
	}
	var events []data.ProblemEvent
	if err := s.DB.WithContext(c).Where("problemId = ? OR problemId IN (SELECT id FROM problem_cards WHERE mergedInto = ?)", id, id).Order("createdAt DESC").Limit(100).Find(&events).Error; err != nil {
		c.JSON(500, gin.H{"error": "服务器内部错误"})
		return
	}
	for i := range events {
		events[i].Detail = problemEventDetail(events[i])
	}
	c.JSON(200, gin.H{"problem": problemJSON(card, count, 0), "comments": comments, "events": events, "page": page})
}

func (s Server) updateProblem(c *gin.Context) {
	datasetID, ok := feedID(c)
	if !ok {
		return
	}
	id, ok := problemID(c)
	if !ok {
		return
	}
	var body struct {
		Title       string          `json:"title"`
		Status      string          `json:"status"`
		Priority    string          `json:"priority"`
		Note        string          `json:"note"`
		AssigneeID  json.RawMessage `json:"assigneeId"`
		DueAt       json.RawMessage `json:"dueAt"`
		EffectiveAt string          `json:"effectiveAt"`
	}
	if c.ShouldBindJSON(&body) != nil || strings.TrimSpace(body.Title) == "" || len([]rune(body.Title)) > 200 || !validLocalStatus(body.Status) || !validPriority(body.Priority) || len([]rune(body.Note)) > 2000 {
		c.JSON(400, gin.H{"error": "问题字段不合法"})
		return
	}
	var card data.ProblemCard
	err := s.DB.WithContext(c).Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND datasetId = ? AND mergedInto IS NULL AND kind = ?", id, strconv.FormatUint(datasetID, 10), "problem").First(&card).Error; err != nil {
			return err
		}
		previous := card
		note := strings.TrimSpace(body.Note)
		if body.AssigneeID != nil {
			if string(body.AssigneeID) == "null" || string(body.AssigneeID) == `""` {
				card.AssigneeID = nil
			} else {
				var text string
				if json.Unmarshal(body.AssigneeID, &text) != nil {
					return errors.New("负责人 ID 不合法")
				}
				assignee, err := strconv.ParseUint(text, 10, 64)
				if err != nil || assignee == 0 {
					return errors.New("负责人 ID 不合法")
				}
				var user data.User
				if err := tx.Where("id = ? AND active = ?", assignee, true).First(&user).Error; err != nil {
					return errors.New("负责人不存在或已停用")
				}
				card.AssigneeID = &assignee
			}
		}
		if body.DueAt != nil {
			if string(body.DueAt) == "null" || string(body.DueAt) == `""` {
				card.DueAt = nil
			} else {
				var text string
				if json.Unmarshal(body.DueAt, &text) != nil {
					return errors.New("截止时间不合法")
				}
				parsed, err := time.Parse(time.RFC3339, text)
				if err != nil {
					return errors.New("截止时间不合法")
				}
				utc := parsed.UTC()
				card.DueAt = &utc
			}
		}
		if body.Status == "ignored" && card.Status != "ignored" && note == "" {
			return errIgnoreReasonRequired
		}
		if body.Status == "resolved" && card.Status != "resolved" {
			if note == "" {
				return errors.New("解决问题需要填写处理说明")
			}
			parsed, err := time.Parse(time.RFC3339, body.EffectiveAt)
			if err != nil || parsed.After(time.Now().Add(time.Minute)) {
				return errors.New("实际生效时间不合法")
			}
			effective := parsed.UTC()
			now := time.Now().UTC()
			card.EffectiveAt = &effective
			card.ResolvedAt = &now
			card.RecurrenceAt = nil
			card.RecurrenceCommentID = nil
		} else if body.Status != "resolved" && card.Status == "resolved" {
			card.EffectiveAt = nil
			card.ResolvedAt = nil
			card.RecurrenceAt = nil
			card.RecurrenceCommentID = nil
		}
		if previous.Title == strings.TrimSpace(body.Title) && previous.Status == body.Status && previous.Priority == body.Priority && note == "" && sameOptionalID(previous.AssigneeID, card.AssigneeID) && sameDueAt(previous.DueAt, card.DueAt) {
			return nil
		}
		detail := fmt.Sprintf("%s → %s；优先级 %s → %s", problemStatusLabel(previous.Status), problemStatusLabel(body.Status), problemPriorityLabel(previous.Priority), problemPriorityLabel(body.Priority))
		if !sameOptionalID(previous.AssigneeID, card.AssigneeID) {
			if card.AssigneeID == nil {
				detail += "；取消负责人"
			} else {
				detail += fmt.Sprintf("；负责人 #%d", *card.AssigneeID)
			}
		}
		if !sameDueAt(previous.DueAt, card.DueAt) {
			if card.DueAt == nil {
				detail += "；取消截止时间"
			} else {
				detail += "；截止 " + card.DueAt.Format(time.RFC3339)
			}
		}
		if card.EffectiveAt != nil && previous.Status != "resolved" && body.Status == "resolved" {
			detail += "；实际生效 " + card.EffectiveAt.Format(time.RFC3339)
		}
		if note != "" {
			detail += "；" + note
		}
		if err := tx.Create(&data.ProblemEvent{ProblemID: id, Kind: "update", Detail: detail, ActorID: problemActor(c)}).Error; err != nil {
			return err
		}
		card.Title = strings.TrimSpace(body.Title)
		card.Status = body.Status
		card.Priority = body.Priority
		if note != "" {
			card.Note = note
		}
		return tx.Save(&card).Error
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		c.JSON(404, gin.H{"error": "问题不存在"})
		return
	}
	if errors.Is(err, errIgnoreReasonRequired) {
		c.JSON(400, gin.H{"error": errIgnoreReasonRequired.Error()})
		return
	}
	if err != nil && (strings.Contains(err.Error(), "不合法") || strings.Contains(err.Error(), "需要填写") || strings.Contains(err.Error(), "已停用")) {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	if err != nil {
		c.JSON(500, gin.H{"error": "服务器内部错误"})
		return
	}
	c.JSON(200, gin.H{"problem": problemJSON(card, 0, 0)})
}

func (s Server) assignProblemComment(c *gin.Context) {
	datasetID, ok := feedID(c)
	if !ok {
		return
	}
	id, ok := problemID(c)
	if !ok {
		return
	}
	var body struct {
		CommentID string `json:"commentId"`
	}
	if c.ShouldBindJSON(&body) != nil {
		c.JSON(400, gin.H{"error": "评论 ID 不合法"})
		return
	}
	commentID, err := strconv.ParseUint(body.CommentID, 10, 64)
	if err != nil || commentID == 0 {
		c.JSON(400, gin.H{"error": "评论 ID 不合法"})
		return
	}
	err = s.DB.WithContext(c).Transaction(func(tx *gorm.DB) error {
		if err := lockProblemDataset(tx, strconv.FormatUint(datasetID, 10)); err != nil {
			return err
		}
		var card data.ProblemCard
		var comment data.Comment
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND datasetId = ? AND mergedInto IS NULL", id, strconv.FormatUint(datasetID, 10)).First(&card).Error; err != nil {
			return err
		}
		if err := tx.Where("id = ? AND datasetId = ?", commentID, strconv.FormatUint(datasetID, 10)).First(&comment).Error; err != nil {
			return err
		}
		var previous data.ProblemCommentLink
		previousErr := tx.Where("commentId = ?", commentID).First(&previous).Error
		if previousErr != nil && !errors.Is(previousErr, gorm.ErrRecordNotFound) {
			return previousErr
		}
		link := data.ProblemCommentLink{CommentID: commentID, ProblemID: id, AssignedAt: time.Now().UTC(), Source: "manual"}
		if err := tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "commentId"}}, DoUpdates: clause.AssignmentColumns([]string{"problemId", "assignedAt", "source", "evidence"})}).Create(&link).Error; err != nil {
			return err
		}
		if previousErr == nil && previous.ProblemID != id {
			var oldCard data.ProblemCard
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&oldCard, previous.ProblemID).Error; err != nil {
				return err
			}
			if err := refreshProblemRecurrence(tx, &oldCard); err != nil {
				return err
			}
		}
		if previousErr != nil || previous.ProblemID != id {
			if err := recordProblemRecurrence(tx, &card, comment, problemActor(c)); err != nil {
				return err
			}
		}
		return tx.Create(&data.ProblemEvent{ProblemID: id, Kind: "assign", Detail: fmt.Sprintf("关联评论 #%d", commentID), ActorID: problemActor(c)}).Error
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		c.JSON(404, gin.H{"error": "问题或评论不存在"})
		return
	}
	if err != nil {
		c.JSON(500, gin.H{"error": "服务器内部错误"})
		return
	}
	c.JSON(200, gin.H{"ok": true})
}

func (s Server) unassignProblemComment(c *gin.Context) {
	datasetID, ok := feedID(c)
	if !ok {
		return
	}
	id, ok := problemID(c)
	if !ok {
		return
	}
	commentID, err := strconv.ParseUint(c.Param("commentId"), 10, 64)
	if err != nil || commentID == 0 {
		c.JSON(400, gin.H{"error": "评论 ID 不合法"})
		return
	}
	var card data.ProblemCard
	if err := s.DB.WithContext(c).Where("id = ? AND datasetId = ?", id, strconv.FormatUint(datasetID, 10)).First(&card).Error; err != nil {
		c.JSON(404, gin.H{"error": "问题不存在"})
		return
	}
	removed := false
	err = s.DB.WithContext(c).Transaction(func(tx *gorm.DB) error {
		if err := lockProblemDataset(tx, strconv.FormatUint(datasetID, 10)); err != nil {
			return err
		}
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&card, id).Error; err != nil {
			return err
		}
		result := tx.Where("problemId = ? AND commentId = ?", id, commentID).Delete(&data.ProblemCommentLink{})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return nil
		}
		removed = true
		if err := refreshProblemRecurrence(tx, &card); err != nil {
			return err
		}
		return tx.Create(&data.ProblemEvent{ProblemID: id, Kind: "unassign", Detail: fmt.Sprintf("移出评论 #%d", commentID), ActorID: problemActor(c)}).Error
	})
	if err != nil {
		c.JSON(500, gin.H{"error": "服务器内部错误"})
		return
	}
	if !removed {
		c.JSON(404, gin.H{"error": "评论未关联到该问题"})
		return
	}
	c.JSON(200, gin.H{"ok": true})
}

func (s Server) listUnassignedComments(c *gin.Context) {
	id, ok := feedID(c)
	if !ok {
		return
	}
	page, ok := commentPageInt(c, "page", 1)
	if !ok {
		return
	}
	var total int64
	base := func() *gorm.DB {
		return s.DB.WithContext(c).Model(&data.Comment{}).Where("datasetId = ? AND id NOT IN (SELECT commentId FROM problem_comment_links)", strconv.FormatUint(id, 10))
	}
	if err := base().Count(&total).Error; err != nil {
		c.JSON(500, gin.H{"error": "服务器内部错误"})
		return
	}
	var rows []data.Comment
	if err := base().Order("timestamp DESC").Offset((page - 1) * 20).Limit(20).Find(&rows).Error; err != nil {
		c.JSON(500, gin.H{"error": "服务器内部错误"})
		return
	}
	items := make([]gin.H, 0, len(rows))
	for _, row := range rows {
		items = append(items, gin.H{"id": strconv.FormatUint(row.ID, 10), "content": row.Content, "timestamp": row.Timestamp, "author": row.Author, "sentiment": row.Sentiment})
	}
	c.JSON(200, gin.H{"comments": items, "total": total, "page": page})
}
