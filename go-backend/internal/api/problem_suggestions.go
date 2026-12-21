package api

import (
	"errors"
	"fmt"
	"log"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	mysqlDriver "github.com/go-sql-driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"insightscope/go-backend/internal/data"
)

type suggestionConfirmation struct {
	CommentID string `json:"commentId"`
	Kind      string `json:"kind"`
	ProblemID string `json:"problemId"`
	NewTitle  string `json:"newTitle"`
	Reason    string `json:"reason"`
}

var errProblemCommentAssigned = errors.New("评论已归类，请刷新后核对")

func (s Server) confirmProblemSuggestions(c *gin.Context) {
	id, ok := feedID(c)
	if !ok {
		return
	}
	var body struct {
		Items           []suggestionConfirmation `json:"items"`
		EvaluationRunID string                   `json:"evaluationRunId"`
	}
	if c.ShouldBindJSON(&body) != nil || len(body.Items) == 0 || len(body.Items) > 20 {
		c.JSON(400, gin.H{"error": "请选择 1 至 20 条建议"})
		return
	}
	datasetID := strconv.FormatUint(id, 10)
	results := make([]gin.H, 0, len(body.Items))
	createdTitles := map[string]uint64{}
	for _, item := range body.Items {
		commentID, parseErr := strconv.ParseUint(item.CommentID, 10, 64)
		title := strings.TrimSpace(item.NewTitle)
		problemID, problemErr := strconv.ParseUint(item.ProblemID, 10, 64)
		if parseErr != nil || commentID == 0 || len([]rune(item.Reason)) > 500 || (item.Kind != "" && item.Kind != "problem" && item.Kind != "praise") || (item.Kind == "praise" && (item.ProblemID != "" || title != "")) || (item.Kind != "praise" && item.ProblemID == "" && (title == "" || len([]rune(title)) > 200)) || (item.ProblemID != "" && (problemErr != nil || problemID == 0 || title != "")) {
			results = append(results, gin.H{"commentId": item.CommentID, "ok": false, "error": "建议参数不合法"})
			continue
		}
		var committedCardID uint64
		err := s.DB.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
			if err := linkSuggestion(tx, datasetID, commentID, problemID, title, item, createdTitles, problemActor(c), "ai", &committedCardID); err != nil {
				return err
			}
			if body.EvaluationRunID == "" || title == "" || item.Kind == "praise" {
				return nil
			}
			var run data.EvaluationRun
			if err := tx.Where("id = ? AND datasetId = ? AND source = ?", body.EvaluationRunID, datasetID, "assist").First(&run).Error; err != nil {
				return err
			}
			if !sameOptionalID(run.ActorID, problemActor(c)) {
				return errEvaluationState
			}
			// Only associate the unchanged AI-proposed new type with its created
			// card. A user's edited target must never become the AI prediction.
			return tx.Model(&data.EvaluationPrediction{}).Where("runId = ? AND commentId = ? AND status = ? AND kind = ? AND newTitle = ? AND problemId IS NULL AND resolvedProblemId IS NULL", run.ID, commentID, "valid", "problem", title).Update("resolvedProblemId", committedCardID).Error
		})
		if err != nil {
			message := "归类失败，请刷新后重试"
			var mysqlErr *mysqlDriver.MySQLError
			if errors.Is(err, gorm.ErrRecordNotFound) {
				message = "评论或问题不存在"
			} else if errors.Is(err, errProblemCommentAssigned) {
				message = err.Error()
			} else if errors.As(err, &mysqlErr) && (mysqlErr.Number == 1054 || mysqlErr.Number == 1146) {
				message = "数据库结构与当前版本不匹配，请执行数据库迁移并重启后端"
				log.Printf("confirm problem suggestion: dataset=%s comment=%d database error: %v", datasetID, commentID, err)
			} else {
				log.Printf("confirm problem suggestion: dataset=%s comment=%d error: %v", datasetID, commentID, err)
			}
			results = append(results, gin.H{"commentId": item.CommentID, "ok": false, "error": message})
			continue
		}
		if item.ProblemID == "" && item.Kind != "praise" {
			createdTitles[title] = committedCardID
		}
		results = append(results, gin.H{"commentId": item.CommentID, "ok": true})
	}
	c.JSON(200, gin.H{"results": results})
}

func (s Server) batchProblemComments(c *gin.Context) {
	datasetID, ok := feedID(c)
	if !ok {
		return
	}
	problemID, ok := problemID(c)
	if !ok {
		return
	}
	var body struct {
		Action     string   `json:"action"`
		CommentIDs []string `json:"commentIds"`
	}
	if c.ShouldBindJSON(&body) != nil || (body.Action != "assign" && body.Action != "unassign") || len(body.CommentIDs) == 0 || len(body.CommentIDs) > 100 {
		c.JSON(400, gin.H{"error": "请选择 1 至 100 条评论"})
		return
	}
	var card data.ProblemCard
	if err := s.DB.WithContext(c).Where("id = ? AND datasetId = ? AND mergedInto IS NULL", problemID, strconv.FormatUint(datasetID, 10)).First(&card).Error; err != nil {
		c.JSON(404, gin.H{"error": "问题不存在"})
		return
	}
	results := make([]gin.H, 0, len(body.CommentIDs))
	for _, raw := range body.CommentIDs {
		id, err := strconv.ParseUint(raw, 10, 64)
		if err != nil || id == 0 {
			results = append(results, gin.H{"commentId": raw, "ok": false, "error": "评论 ID 不合法"})
			continue
		}
		err = s.DB.WithContext(c).Transaction(func(tx *gorm.DB) error {
			if err := lockProblemDataset(tx, strconv.FormatUint(datasetID, 10)); err != nil {
				return err
			}
			var active data.ProblemCard
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND datasetId = ? AND mergedInto IS NULL", problemID, strconv.FormatUint(datasetID, 10)).First(&active).Error; err != nil {
				return err
			}
			var comment data.Comment
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND datasetId = ?", id, strconv.FormatUint(datasetID, 10)).First(&comment).Error; err != nil {
				return err
			}
			if body.Action == "assign" {
				result := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&data.ProblemCommentLink{CommentID: id, ProblemID: problemID, AssignedAt: time.Now().UTC(), Source: "manual"})
				if result.Error != nil {
					return result.Error
				}
				if result.RowsAffected == 0 {
					return errors.New("评论已归类")
				}
				if err := recordProblemRecurrence(tx, &active, comment, problemActor(c)); err != nil {
					return err
				}
			} else {
				result := tx.Where("problemId = ? AND commentId = ?", problemID, id).Delete(&data.ProblemCommentLink{})
				if result.Error != nil {
					return result.Error
				}
				if result.RowsAffected == 0 {
					return errors.New("评论未关联此问题")
				}
				if err := refreshProblemRecurrence(tx, &active); err != nil {
					return err
				}
			}
			return tx.Create(&data.ProblemEvent{ProblemID: problemID, Kind: body.Action, Detail: fmt.Sprintf("批量%s评论 #%d", map[string]string{"assign": "关联", "unassign": "移出"}[body.Action], id), ActorID: problemActor(c)}).Error
		})
		if err != nil {
			message := "操作失败或评论不属于此数据集"
			if err.Error() == "评论已归类" || err.Error() == "评论未关联此问题" {
				message = err.Error()
			}
			results = append(results, gin.H{"commentId": raw, "ok": false, "error": message})
			continue
		}
		results = append(results, gin.H{"commentId": raw, "ok": true})
	}
	c.JSON(200, gin.H{"results": results})
}

func linkSuggestion(tx *gorm.DB, datasetID string, commentID, problemID uint64, title string, item suggestionConfirmation, createdTitles map[string]uint64, actorID *uint64, source string, committedCardID *uint64) error {
	return applyProblemSuggestion(tx, datasetID, commentID, problemID, title, item, createdTitles, actorID, source, false, committedCardID)
}

func applyProblemSuggestion(tx *gorm.DB, datasetID string, commentID, problemID uint64, title string, item suggestionConfirmation, createdTitles map[string]uint64, actorID *uint64, source string, replaceAutomation bool, committedCardID *uint64) error {
	if err := lockProblemDataset(tx, datasetID); err != nil {
		return err
	}
	var comment data.Comment
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND datasetId = ?", commentID, datasetID).First(&comment).Error; err != nil {
		return err
	}
	var existing data.ProblemCommentLink
	err := tx.Where("commentId = ?", commentID).First(&existing).Error
	if err == nil && (!replaceAutomation || existing.Source != "automation") {
		return errProblemCommentAssigned
	}
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	var card data.ProblemCard
	if item.Kind == "praise" {
		var err error
		card, err = praiseCard(tx, datasetID)
		if err != nil {
			return err
		}
	} else if item.ProblemID != "" {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND datasetId = ? AND mergedInto IS NULL", problemID, datasetID).First(&card).Error; err != nil {
			return err
		}
	} else if existingID := createdTitles[title]; existingID != 0 {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND datasetId = ? AND mergedInto IS NULL", existingID, datasetID).First(&card).Error; err != nil {
			return err
		}
	} else {
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("datasetId = ? AND mergedInto IS NULL AND kind = ? AND title = ?", datasetID, "problem", title).First(&card).Error
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		if errors.Is(err, gorm.ErrRecordNotFound) {
			card = data.ProblemCard{DatasetID: datasetID, Kind: "problem", Title: title, Status: "pending", Priority: "medium"}
			if err := tx.Create(&card).Error; err != nil {
				return err
			}
		}
	}
	*committedCardID = card.ID
	previousID := existing.ProblemID
	if previousID == card.ID {
		if err := tx.Model(&existing).Update("evidence", item.Reason).Error; err != nil {
			return err
		}
		if err := recordProblemRecurrence(tx, &card, comment, actorID); err != nil {
			return err
		}
		return refreshProblemRecurrence(tx, &card)
	}
	if previousID != 0 {
		if err := tx.Model(&existing).Updates(map[string]any{
			"problemId": card.ID, "assignedAt": time.Now().UTC(), "evidence": item.Reason,
		}).Error; err != nil {
			return err
		}
		var previous data.ProblemCard
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND datasetId = ?", previousID, datasetID).First(&previous).Error; err != nil {
			return err
		}
		if err := refreshProblemRecurrence(tx, &previous); err != nil {
			return err
		}
		if err := tx.Create(&data.ProblemEvent{ProblemID: previous.ID, Kind: "unassign", Detail: fmt.Sprintf("全量重新分析移出评论 #%d", commentID), ActorID: actorID}).Error; err != nil {
			return err
		}
	} else if err := tx.Create(&data.ProblemCommentLink{CommentID: commentID, ProblemID: card.ID, AssignedAt: time.Now().UTC(), Source: source, Evidence: item.Reason}).Error; err != nil {
		return err
	}
	if err := recordProblemRecurrence(tx, &card, comment, actorID); err != nil {
		return err
	}
	detail := "确认 AI 建议"
	switch source {
	case "automation":
		detail = "AI 自动流程归类"
	case "semantic_cluster":
		detail = "确认语义聚类工单"
	}
	return tx.Create(&data.ProblemEvent{ProblemID: card.ID, Kind: "assign", Detail: fmt.Sprintf("%s，关联评论 #%d", detail, commentID), ActorID: actorID}).Error
}
