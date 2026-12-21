package api

import (
	"errors"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"insightscope/go-backend/internal/data"
)

const cardReviewSource = "card_review"
const cardReviewPageSize = 20

func linkedCardComments(db *gorm.DB, datasetID string, problemID uint64) *gorm.DB {
	return db.Table("comments AS c").
		Joins("JOIN problem_comment_links link ON link.commentId = c.id AND link.problemId = ?", problemID).
		Where("c.datasetId = ?", datasetID)
}

func latestCardReviewAnswers(db *gorm.DB, datasetID string) *gorm.DB {
	return workflowReviewedComments(db, datasetID).
		Select(`ep.id, ep.commentId, ep.content, ep.goldKind, ep.goldProblemId, ep.goldTitle, ep.reviewedAt,
			ROW_NUMBER() OVER (PARTITION BY ep.commentId ORDER BY ep.reviewedAt DESC, ep.id DESC) AS review_rank`)
}

func wikiComparisonCandidates(db *gorm.DB, datasetID string, problemID uint64, titles map[uint64]string) ([]data.EvaluationPrediction, error) {
	var reviewed []data.EvaluationPrediction
	err := db.Table("(?) AS reviewed", latestCardReviewAnswers(db, datasetID)).
		Select("reviewed.commentId, reviewed.content, reviewed.goldKind, reviewed.goldProblemId, reviewed.goldTitle").
		Joins("LEFT JOIN problem_comment_links link ON link.commentId = reviewed.commentId AND link.problemId = ?", problemID).
		Where("reviewed.review_rank = 1 AND (link.commentId IS NOT NULL OR reviewed.goldProblemId = ?)", problemID).
		Order("link.commentId IS NULL, reviewed.reviewedAt DESC, reviewed.id DESC").Find(&reviewed).Error
	if err != nil {
		return nil, err
	}
	return workflowComparisonEligible(reviewed, titles), nil
}

type cardReviewProgress struct {
	Total    int64 `json:"total"`
	Reviewed int64 `json:"reviewed"`
	Distinct int   `json:"distinct"`
}

func wikiCardReviewProgress(db *gorm.DB, datasetID string, problemID uint64) (cardReviewProgress, error) {
	var progress cardReviewProgress
	if err := linkedCardComments(db, datasetID, problemID).Count(&progress.Total).Error; err != nil {
		return progress, err
	}
	if err := workflowReviewedComments(db, datasetID).
		Joins("JOIN problem_comment_links link ON link.commentId = c.id AND link.problemId = ?", problemID).
		Distinct("ep.commentId").Count(&progress.Reviewed).Error; err != nil {
		return progress, err
	}
	var cards []data.ProblemCard
	if err := db.Select("id", "title").
		Where("datasetId = ? AND kind = 'problem' AND mergedInto IS NULL", datasetID).Find(&cards).Error; err != nil {
		return progress, err
	}
	titles := make(map[uint64]string, len(cards))
	for _, card := range cards {
		titles[card.ID] = card.Title
	}
	if _, ok := titles[problemID]; ok {
		candidates, err := wikiComparisonCandidates(db, datasetID, problemID, titles)
		if err != nil {
			return progress, err
		}
		progress.Distinct = len(candidates)
	}
	return progress, nil
}

func cardReviewProblem(db *gorm.DB, datasetID string, problemID uint64) error {
	var card data.ProblemCard
	return db.Select("id").
		Where("id = ? AND datasetId = ? AND kind = 'problem' AND mergedInto IS NULL", problemID, datasetID).
		Take(&card).Error
}

func (s Server) listCardReviews(c *gin.Context) {
	problemID, ok := wikiID(c, "problemId")
	if !ok {
		return
	}
	page, ok := commentPageInt(c, "page", 1)
	if !ok {
		return
	}
	db, datasetID := s.DB.WithContext(c), c.Param("id")
	if err := cardReviewProblem(db, datasetID, problemID); err != nil {
		evaluationError(c, err)
		return
	}
	var total int64
	if err := linkedCardComments(db, datasetID, problemID).Count(&total).Error; err != nil {
		evaluationError(c, err)
		return
	}
	items := []data.EvaluationPrediction{}
	if err := linkedCardComments(db, datasetID, problemID).
		Select("c.id AS commentId, c.content, reviewed.goldKind, reviewed.goldProblemId, reviewed.goldTitle, reviewed.reviewedAt").
		Joins("LEFT JOIN (?) AS reviewed ON reviewed.commentId = c.id AND reviewed.review_rank = 1", latestCardReviewAnswers(db, datasetID)).
		Order("c.id ASC").Limit(cardReviewPageSize).Offset((page - 1) * cardReviewPageSize).Scan(&items).Error; err != nil {
		evaluationError(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(200, gin.H{"items": items, "total": total, "page": page, "limit": cardReviewPageSize})
}

func (s Server) saveCardReview(c *gin.Context) {
	problemID, ok := wikiID(c, "problemId")
	if !ok {
		return
	}
	commentID, ok := wikiID(c, "commentId")
	if !ok {
		return
	}
	var body struct {
		Kind      string `json:"kind"`
		ProblemID string `json:"problemId"`
	}
	if c.ShouldBindJSON(&body) != nil {
		evaluationError(c, errEvaluationInput)
		return
	}
	datasetID := c.Param("id")
	err := s.DB.WithContext(c).Transaction(func(tx *gorm.DB) error {
		if err := lockProblemDataset(tx, datasetID); err != nil {
			return err
		}
		if err := cardReviewProblem(tx, datasetID, problemID); err != nil {
			return err
		}
		var comment data.Comment
		if err := linkedCardComments(tx, datasetID, problemID).Select("c.id, c.content").
			Where("c.id = ?", commentID).Take(&comment).Error; err != nil {
			return err
		}
		var goldID *uint64
		title := ""
		switch body.Kind {
		case "problem":
			id, err := strconv.ParseUint(body.ProblemID, 10, 64)
			if err != nil || id == 0 {
				return errEvaluationInput
			}
			card, err := canonicalEvaluationProblem(tx, datasetID, id)
			if err != nil {
				return err
			}
			goldID, title = &card.ID, card.Title
		case "praise", "uncertain":
			if body.ProblemID != "" {
				return errEvaluationInput
			}
			title = map[string]string{"praise": "好评", "uncertain": "暂不归类"}[body.Kind]
		default:
			return errEvaluationInput
		}
		var run data.EvaluationRun
		err := tx.Where("datasetId = ? AND source = ?", datasetID, cardReviewSource).First(&run).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			run = data.EvaluationRun{DatasetID: datasetID, Source: cardReviewSource, Status: "completed"}
			err = tx.Create(&run).Error
		}
		if err != nil {
			return err
		}
		now := time.Now().UTC()
		answer := data.EvaluationPrediction{
			RunID: run.ID, CommentID: commentID, Content: comment.Content, Status: "valid",
			GoldKind: body.Kind, GoldProblemID: goldID, GoldTitle: title, ReviewedAt: &now, ReviewerID: problemActor(c),
		}
		return tx.Clauses(clause.OnConflict{
			DoUpdates: clause.AssignmentColumns([]string{"content", "goldKind", "goldProblemId", "goldTitle", "reviewedAt", "reviewerId"}),
		}).Create(&answer).Error
	})
	if err != nil {
		evaluationError(c, err)
		return
	}
	c.JSON(200, gin.H{"ok": true})
}
