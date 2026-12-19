package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/hibiken/asynq"

	"insightscope/go-backend/internal/analysis"
	"insightscope/go-backend/internal/data"
	"insightscope/go-backend/internal/tasks"
)

func TestSentimentDimensionsMySQL(t *testing.T) {
	db := workflowTestDB(t)
	s, id := workflowFixture(t, db)
	api := "/api/datasets/" + id
	comments := addWorkflowComments(t, db, id, "商品质量很好，就是送得慢", "只保留历史总体情感")
	if err := db.Model(&comments[1]).Updates(map[string]any{
		"analyzed": true, "sentiment": "pos", "timestamp": time.Now().UTC().AddDate(0, 0, -7),
	}).Error; err != nil {
		t.Fatal(err)
	}

	job := data.AnalysisJob{DatasetID: id, Status: "pending", Concurrency: 1}
	if err := db.Create(&job).Error; err != nil {
		t.Fatal(err)
	}
	var cfg analysis.AIConfig
	if err := json.Unmarshal([]byte(workflowTestConfig), &cfg); err != nil {
		t.Fatal(err)
	}
	nonce, ciphertext, err := s.Credentials.Encrypt(job.ID, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&data.AnalysisJobSecret{JobID: job.ID, Nonce: nonce, Ciphertext: ciphertext}).Error; err != nil {
		t.Fatal(err)
	}
	worker := analysis.Worker{DB: db, Credentials: s.Credentials, Model: analysis.LLM{Client: workflowModel(nil, nil)}}
	payload, _ := json.Marshal(tasks.AnalysisPayload{JobID: job.ID})
	if err := worker.Handle(context.Background(), asynq.NewTask(tasks.AnalysisType, payload)); err != nil {
		t.Fatal(err)
	}

	type comment struct {
		Sentiment           string
		SentimentDimensions map[string]string
	}
	latest := fmt.Sprintf("%s/comments/%d", api, comments[0].ID)
	var detail struct{ Comment comment }
	wikiRequest(t, s, http.MethodGet, latest, nil, 200, &detail)
	if detail.Comment.Sentiment != "neu" || detail.Comment.SentimentDimensions["quality"] != "pos" || detail.Comment.SentimentDimensions["delivery"] != "neg" {
		t.Fatalf("comment detail: %+v", detail)
	}
	var list struct{ Comments []comment }
	wikiRequest(t, s, http.MethodGet, api+"/comments", nil, 200, &list)
	if len(list.Comments) != 2 || list.Comments[0].SentimentDimensions["delivery"] != "neg" || list.Comments[1].SentimentDimensions != nil {
		t.Fatalf("comment compatibility: %+v", list)
	}
	var stats struct {
		Sentiment                  map[string]int
		SentimentDimensions        map[string]map[string]int
		SentimentDimensionComments int
	}
	wikiRequest(t, s, http.MethodGet, api+"/stats", nil, 200, &stats)
	if stats.Sentiment["pos"] != 1 || stats.SentimentDimensionComments != 1 || stats.SentimentDimensions["quality"]["pos"] != 1 || stats.SentimentDimensions["delivery"]["neg"] != 1 {
		t.Fatalf("stats: %+v", stats)
	}
	wikiRequest(t, s, http.MethodPatch, latest, map[string]string{"sentiment": "pos"}, 200, nil)
	wikiRequest(t, s, http.MethodGet, latest, nil, 200, &detail)
	if detail.Comment.Sentiment != "pos" || detail.Comment.SentimentDimensions["delivery"] != "neg" {
		t.Fatalf("overall correction changed AI dimensions: %+v", detail)
	}
	wikiRequest(t, s, http.MethodPost, api+"/analysis/reset", nil, 200, nil)
	stats.SentimentDimensions = nil
	wikiRequest(t, s, http.MethodGet, api+"/stats", nil, 200, &stats)
	if stats.SentimentDimensionComments != 0 || len(stats.SentimentDimensions) != 0 {
		t.Fatalf("reset retained dimensions: %+v", stats)
	}
}
