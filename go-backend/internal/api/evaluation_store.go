package api

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"
	"insightscope/go-backend/internal/analysis"
	"insightscope/go-backend/internal/data"
)

var errEvaluationInput = errors.New("评估参数不合法")
var errEvaluationState = errors.New("当前评估轮次不可执行此操作，请刷新状态")

func evaluationBaseURL(raw string) string {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return ""
	}
	// Public endpoint identity is sufficient; never retain credentials in a URL.
	parsed.User = nil
	parsed.RawQuery = ""
	parsed.Fragment = ""
	return strings.TrimRight(parsed.String(), "/")
}

func evaluationHash(cfg analysis.AIConfig) string {
	// Never retain credentials or a credential hash in evaluation metadata.
	raw, _ := json.Marshal([]any{evaluationBaseURL(cfg.BaseURL), strings.TrimSpace(cfg.Model), cfg.Temperature})
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func randomEvaluationToken() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}

func createEvaluationRun(tx *gorm.DB, dataset, source string, actor, job *uint64, cfg analysis.AIConfig, items []data.WorkflowItem) (data.EvaluationRun, error) {
	run := data.EvaluationRun{DatasetID: dataset, Source: source, ActorID: actor, JobID: job, Model: strings.TrimSpace(cfg.Model), BaseURL: evaluationBaseURL(cfg.BaseURL), Temperature: cfg.Temperature, ConfigHash: evaluationHash(cfg), Status: "running"}
	if err := tx.Create(&run).Error; err != nil {
		return run, err
	}
	rows := make([]data.EvaluationPrediction, 0, len(items))
	for _, item := range items {
		rank, err := randomEvaluationToken()
		if err != nil {
			return run, err
		}
		rows = append(rows, data.EvaluationPrediction{RunID: run.ID, CommentID: item.CommentID, Content: item.Content, Status: "pending", SampleRank: rank})
	}
	if len(rows) > 0 {
		if err := tx.CreateInBatches(rows, 250).Error; err != nil {
			return run, err
		}
	}
	return run, nil
}

func evaluationStatus(db *gorm.DB, run data.EvaluationRun) (string, error) {
	if run.Status != "running" {
		return run.Status, nil
	}
	if run.Source == "assist" {
		var pending int64
		if err := db.Model(&data.EvaluationPrediction{}).Where("runId = ? AND status IN ?", run.ID, []string{"pending", "processing"}).Count(&pending).Error; err != nil {
			return "", err
		}
		if pending == 0 {
			return "completed", nil
		}
		// A closed browser cannot send the close request. A stale assist round
		// remains inspectable instead of blocking sampling indefinitely.
		if time.Since(run.UpdatedAt) > 10*time.Minute {
			return "stopped", nil
		}
		return "running", nil
	}
	if run.JobID == nil {
		return run.Status, nil
	}
	var job data.WorkflowJob
	if err := db.First(&job, *run.JobID).Error; err != nil {
		return "", err
	}
	if job.Status == "pending" || job.Status == "running" || job.Status == "paused" {
		return "running", nil
	}
	return job.Status, nil
}

func evaluationPredictionUpdates(result workflowSuggestion, valid bool, cards []data.ProblemCard) map[string]any {
	if !valid {
		return map[string]any{"status": "failed", "requestToken": ""}
	}
	var id *uint64
	title := result.NewTitle
	if result.ProblemID != "" {
		value, _ := strconv.ParseUint(result.ProblemID, 10, 64)
		id = &value
		for _, card := range cards {
			if card.ID == value {
				title = card.Title
				break
			}
		}
	}
	if result.Kind == "praise" {
		title = "好评"
	}
	if result.Kind == "uncertain" {
		title = "暂不归类"
	}
	return map[string]any{"status": "valid", "kind": result.Kind, "problemId": id, "newTitle": result.NewTitle, "predictionTitle": title, "reason": result.Reason, "requestToken": ""}
}

func recordWorkflowEvaluation(tx *gorm.DB, job data.WorkflowJob, item data.WorkflowItem, result workflowSuggestion, valid bool, cards []data.ProblemCard) error {
	if job.EvaluationRunID == nil {
		return nil
	} // Legacy tasks are not backfilled.
	return tx.Model(&data.EvaluationPrediction{}).Where("runId = ? AND commentId = ? AND status <> ?", *job.EvaluationRunID, item.CommentID, "valid").Updates(evaluationPredictionUpdates(result, valid, cards)).Error
}

func canonicalEvaluationProblem(db *gorm.DB, dataset string, id uint64) (data.ProblemCard, error) {
	seen := map[uint64]bool{}
	for id != 0 && !seen[id] {
		seen[id] = true
		var card data.ProblemCard
		if err := db.Where("id = ? AND datasetId = ? AND kind = ?", id, dataset, "problem").First(&card).Error; err != nil {
			return card, err
		}
		if card.MergedInto == nil {
			return card, nil
		}
		id = *card.MergedInto
	}
	return data.ProblemCard{}, fmt.Errorf("%w: 类型合并关系不可用", errEvaluationInput)
}
