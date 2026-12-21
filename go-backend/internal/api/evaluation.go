package api

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"insightscope/go-backend/internal/ai"
	"insightscope/go-backend/internal/analysis"
	"insightscope/go-backend/internal/data"
)

func evaluationError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		c.JSON(404, gin.H{"error": "评估轮次或样本不存在"})
	case errors.Is(err, errEvaluationInput):
		c.JSON(400, gin.H{"error": err.Error()})
	case errors.Is(err, errEvaluationState):
		c.JSON(409, gin.H{"error": err.Error()})
	default:
		c.JSON(500, gin.H{"error": "评估操作失败，请重试；如刚更新版本，请检查数据库迁移"})
	}
}

func evaluationRun(c *gin.Context, db *gorm.DB, lock bool) (data.EvaluationRun, error) {
	var run data.EvaluationRun
	id, err := strconv.ParseUint(c.Param("runId"), 10, 64)
	if err != nil || id == 0 {
		return run, errEvaluationInput
	}
	query := db.WithContext(c).Where("id = ? AND datasetId = ? AND source <> ?", id, c.Param("id"), cardReviewSource)
	if lock {
		query = query.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	err = query.First(&run).Error
	return run, err
}

func (s Server) listEvaluationRuns(c *gin.Context) {
	var runs []data.EvaluationRun
	if err := s.DB.WithContext(c).Where("datasetId = ? AND source <> ?", c.Param("id"), cardReviewSource).Order("id DESC").Find(&runs).Error; err != nil {
		evaluationError(c, err)
		return
	}
	for i := range runs {
		status, err := evaluationStatus(s.DB.WithContext(c), runs[i])
		if err != nil {
			evaluationError(c, err)
			return
		}
		runs[i].Status = status
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(200, gin.H{"runs": runs})
}

func (s Server) createAssistEvaluation(c *gin.Context) {
	var body struct {
		BaseURL     string   `json:"baseUrl"`
		Model       string   `json:"model"`
		Temperature float64  `json:"temperature"`
		CommentIDs  []string `json:"commentIds"`
		RetryOf     string   `json:"retryOf"`
	}
	if c.ShouldBindJSON(&body) != nil || len(body.CommentIDs) == 0 || len(body.CommentIDs) > 20 || strings.TrimSpace(body.Model) == "" || len(body.Model) > 128 || body.Temperature < 0 || body.Temperature > 2 {
		evaluationError(c, errEvaluationInput)
		return
	}
	base, err := ai.PublicBaseURL(body.BaseURL)
	if err != nil {
		evaluationError(c, errEvaluationInput)
		return
	}
	cfg := analysis.AIConfig{BaseURL: base, Model: strings.TrimSpace(body.Model), Temperature: body.Temperature}
	ids := make([]uint64, 0, len(body.CommentIDs))
	seen := map[uint64]bool{}
	for _, raw := range body.CommentIDs {
		id, e := strconv.ParseUint(raw, 10, 64)
		if e != nil || id == 0 || seen[id] {
			evaluationError(c, errEvaluationInput)
			return
		}
		seen[id] = true
		ids = append(ids, id)
	}
	var run data.EvaluationRun
	err = s.DB.WithContext(c).Transaction(func(tx *gorm.DB) error {
		if err := lockProblemDataset(tx, c.Param("id")); err != nil {
			return err
		}
		if body.RetryOf != "" {
			oldID, e := strconv.ParseUint(body.RetryOf, 10, 64)
			if e != nil {
				return errEvaluationInput
			}
			var old data.EvaluationRun
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND datasetId = ? AND source = ?", oldID, c.Param("id"), "assist").First(&old).Error; err != nil {
				return err
			}
			if !sameOptionalID(old.ActorID, problemActor(c)) {
				return errEvaluationState
			}
			if old.ConfigHash == evaluationHash(cfg) {
				var n int64
				if err := tx.Model(&data.EvaluationPrediction{}).Where("runId = ? AND commentId IN ? AND status IN ?", old.ID, ids, []string{"pending", "failed"}).Count(&n).Error; err != nil {
					return err
				}
				if n != int64(len(ids)) {
					return errEvaluationState
				}
				run = old
				run.Status = "running"
				return tx.Model(&old).Update("status", "running").Error
			}
			if old.Status == "running" {
				if err := tx.Model(&old).Update("status", "stopped").Error; err != nil {
					return err
				}
			}
		}
		var comments []data.Comment
		if err := tx.Where("datasetId = ? AND id IN ?", c.Param("id"), ids).Find(&comments).Error; err != nil {
			return err
		}
		if len(comments) != len(ids) {
			return errEvaluationInput
		}
		items := make([]data.WorkflowItem, 0, len(comments))
		for _, row := range comments {
			items = append(items, data.WorkflowItem{CommentID: row.ID, Content: row.Content})
		}
		var e error
		run, e = createEvaluationRun(tx, c.Param("id"), "assist", problemActor(c), nil, cfg, items)
		return e
	})
	if err != nil {
		evaluationError(c, err)
		return
	}
	c.JSON(201, gin.H{"run": run})
}

func (s Server) closeAssistEvaluation(c *gin.Context) {
	err := s.DB.WithContext(c).Transaction(func(tx *gorm.DB) error {
		run, err := evaluationRun(c, tx, true)
		if err != nil {
			return err
		}
		if run.Source != "assist" || !sameOptionalID(run.ActorID, problemActor(c)) {
			return errEvaluationState
		}
		// In-flight responses may still arrive after the user closes the preview.
		// Their request tokens protect valid predictions from being overwritten.
		return tx.Model(&run).Update("status", "completed").Error
	})
	if err != nil {
		evaluationError(c, err)
		return
	}
	c.JSON(200, gin.H{"ok": true})
}

func (s Server) sampleEvaluation(c *gin.Context) {
	var sampled int64
	err := s.DB.WithContext(c).Transaction(func(tx *gorm.DB) error {
		run, err := evaluationRun(c, tx, true)
		if err != nil {
			return err
		}
		status, err := evaluationStatus(tx, run)
		if err != nil {
			return err
		}
		if status == "running" {
			return errEvaluationState
		}
		if run.Source == "assist" && time.Since(run.UpdatedAt) > 10*time.Minute {
			if err := tx.Model(&run).Update("status", status).Error; err != nil {
				return err
			}
			if err := tx.Model(&data.EvaluationPrediction{}).Where("runId = ? AND status = ?", run.ID, "processing").Updates(map[string]any{"status": "failed", "requestToken": ""}).Error; err != nil {
				return err
			}
		}
		var processing int64
		if err := tx.Model(&data.EvaluationPrediction{}).Where("runId = ? AND status = ?", run.ID, "processing").Count(&processing).Error; err != nil {
			return err
		}
		if processing > 0 {
			return errEvaluationState
		}
		if err := tx.Model(&data.EvaluationPrediction{}).Where("runId = ? AND reviewedAt IS NOT NULL", run.ID).Count(&sampled).Error; err != nil {
			return err
		}
		if sampled > 150 {
			return errEvaluationState
		}
		var previous int64
		if err := tx.Model(&data.EvaluationPrediction{}).Where("runId = ? AND sampled = ?", run.ID, true).Count(&previous).Error; err != nil {
			return err
		}
		if err := tx.Model(&data.EvaluationPrediction{}).Where("runId = ? AND reviewedAt IS NULL", run.ID).Update("sampled", false).Error; err != nil {
			return err
		}
		var rows []data.EvaluationPrediction
		if sampled < 150 {
			order := "sampleRank, id"
			if previous > 0 {
				order = "RAND()"
			}
			if err := tx.Where("runId = ? AND status = ? AND reviewedAt IS NULL", run.ID, "valid").Order(order).Limit(150 - int(sampled)).Find(&rows).Error; err != nil {
				return err
			}
			ids := make([]uint64, 0, len(rows))
			for _, row := range rows {
				ids = append(ids, row.ID)
			}
			if len(ids) > 0 {
				if err := tx.Model(&data.EvaluationPrediction{}).Where("id IN ?", ids).Update("sampled", true).Error; err != nil {
					return err
				}
			}
		}
		sampled += int64(len(rows))
		return nil
	})
	if err != nil {
		evaluationError(c, err)
		return
	}
	c.JSON(200, gin.H{"sampled": sampled})
}

func (s Server) getEvaluation(c *gin.Context) {
	run, err := evaluationRun(c, s.DB, false)
	if err != nil {
		evaluationError(c, err)
		return
	}
	status, err := evaluationStatus(s.DB.WithContext(c), run)
	if err != nil {
		evaluationError(c, err)
		return
	}
	run.Status = status
	page, ok := commentPageInt(c, "page", 1)
	if !ok {
		return
	}
	var metrics struct {
		Total    int64 `json:"total"`
		Valid    int64 `json:"valid"`
		Failed   int64 `json:"failed"`
		Pending  int64 `json:"pending"`
		Sampled  int64 `json:"sampled"`
		Reviewed int64 `json:"reviewed"`
		Correct  int64 `json:"correct"`
	}
	query := s.DB.WithContext(c).Model(&data.EvaluationPrediction{}).Where("runId = ?", run.ID)
	err = query.Select("COUNT(*) AS total, COALESCE(SUM(status = 'valid'),0) AS valid, COALESCE(SUM(status = 'failed'),0) AS failed, COALESCE(SUM(status IN ('pending','processing')),0) AS pending, COALESCE(SUM(sampled),0) AS sampled, COALESCE(SUM(reviewedAt IS NOT NULL),0) AS reviewed, COALESCE(SUM(correct = 1),0) AS correct").Scan(&metrics).Error
	if err != nil {
		evaluationError(c, err)
		return
	}
	var rows []data.EvaluationPrediction
	if err := s.DB.WithContext(c).Where("runId = ? AND sampled = ?", run.ID, true).Order("id ASC").Offset((page - 1) * 10).Limit(10).Find(&rows).Error; err != nil {
		evaluationError(c, err)
		return
	}
	ids := make([]uint64, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.CommentID)
	}
	var previous []data.EvaluationPrediction
	if len(ids) > 0 {
		if err := s.DB.WithContext(c).Where("commentId IN ? AND runId < ? AND reviewedAt IS NOT NULL AND runId IN (SELECT id FROM evaluation_runs WHERE datasetId = ?)", ids, run.ID, run.DatasetID).Order("reviewedAt DESC, id DESC").Find(&previous).Error; err != nil {
			evaluationError(c, err)
			return
		}
	}
	references := map[string]gin.H{}
	for _, row := range previous {
		key := fmt.Sprint(row.CommentID)
		if _, ok := references[key]; !ok {
			references[key] = gin.H{"kind": row.GoldKind, "title": row.GoldTitle}
		}
	}
	var accuracy any
	if metrics.Reviewed > 0 {
		accuracy = float64(metrics.Correct) / float64(metrics.Reviewed)
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(200, gin.H{"run": run, "metrics": metrics, "accuracy": accuracy, "items": rows, "previous": references, "page": page, "limit": 10})
}

func (s Server) reviewEvaluation(c *gin.Context) {
	var body struct {
		AcceptPrediction bool   `json:"acceptPrediction"`
		Kind             string `json:"kind"`
		ProblemID        string `json:"problemId"`
		NewTitle         string `json:"newTitle"`
	}
	if c.ShouldBindJSON(&body) != nil {
		evaluationError(c, errEvaluationInput)
		return
	}
	itemID, err := strconv.ParseUint(c.Param("predictionId"), 10, 64)
	if err != nil || itemID == 0 {
		evaluationError(c, errEvaluationInput)
		return
	}
	err = s.DB.WithContext(c).Transaction(func(tx *gorm.DB) error {
		run, err := evaluationRun(c, tx, true)
		if err != nil {
			return err
		}
		status, err := evaluationStatus(tx, run)
		if err != nil {
			return err
		}
		if status == "running" {
			return errEvaluationState
		}
		var item data.EvaluationPrediction
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND runId = ? AND sampled = ? AND status = ?", itemID, run.ID, true, "valid").First(&item).Error; err != nil {
			return err
		}
		kind, title := body.Kind, strings.TrimSpace(body.NewTitle)
		var goldID *uint64
		correct := false
		if body.AcceptPrediction {
			kind = item.Kind
			title = item.PredictionTitle
			goldID = item.ProblemID
			predictedID := item.ProblemID
			if predictedID == nil {
				predictedID = item.ResolvedProblemID
			}
			if predictedID != nil {
				card, e := canonicalEvaluationProblem(tx, run.DatasetID, *predictedID)
				if e == nil {
					goldID = &card.ID
					title = card.Title
				} else if !errors.Is(e, gorm.ErrRecordNotFound) {
					return e
				}
			}
			correct = true
		} else {
			if kind != "problem" && kind != "praise" && kind != "uncertain" {
				return errEvaluationInput
			}
			if kind != "problem" {
				if body.ProblemID != "" || title != "" {
					return errEvaluationInput
				}
				title = map[string]string{"praise": "好评", "uncertain": "暂不归类"}[kind]
				correct = kind == item.Kind
			} else {
				if body.ProblemID != "" {
					if title != "" {
						return errEvaluationInput
					}
					id, e := strconv.ParseUint(body.ProblemID, 10, 64)
					if e != nil || id == 0 {
						return errEvaluationInput
					}
					card, e := canonicalEvaluationProblem(tx, run.DatasetID, id)
					if e != nil {
						return e
					}
					goldID = &card.ID
					title = card.Title
				} else if title == "" || len([]rune(title)) > 200 {
					return errEvaluationInput
				}
				if item.Kind == kind {
					predictedID := item.ProblemID
					if predictedID == nil {
						predictedID = item.ResolvedProblemID
					}
					if predictedID != nil && goldID != nil {
						predicted, e := canonicalEvaluationProblem(tx, run.DatasetID, *predictedID)
						if e == nil {
							correct = predicted.ID == *goldID
						} else if !errors.Is(e, gorm.ErrRecordNotFound) {
							return e
						}
					} else {
						correct = item.NewTitle != "" && item.NewTitle == title
					}
				}
			}
		}
		now := time.Now().UTC()
		return tx.Model(&item).Updates(map[string]any{"goldKind": kind, "goldProblemId": goldID, "goldTitle": title, "correct": correct, "reviewerId": problemActor(c), "reviewedAt": now}).Error
	})
	if err != nil {
		evaluationError(c, err)
		return
	}
	c.JSON(200, gin.H{"ok": true})
}
