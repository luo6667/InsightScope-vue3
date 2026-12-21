package api

import (
	"context"
	"encoding/json"
	"fmt"
	"insightscope/go-backend/internal/analysis"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"insightscope/go-backend/internal/data"
)

func TestEvaluationOriginalPredictionsMySQL(t *testing.T) {
	db := workflowTestDB(t)
	s, dataset := workflowFixture(t, db)
	comments := addWorkflowComments(t, db, dataset, "原始反馈一", "原始反馈二", "原始反馈三")
	card := data.ProblemCard{DatasetID: dataset, Kind: "problem", Title: "登录问题", Status: "pending", Priority: "medium"}
	if err := db.Create(&card).Error; err != nil {
		t.Fatal(err)
	}
	base := "/api/datasets/" + dataset + "/classification-runs"
	cfg := `"baseUrl":"https://api.example.com/v1","model":"test-model","temperature":0.2`
	body := fmt.Sprintf(`{%s,"commentIds":["%d","%d","%d"]}`, cfg, comments[0].ID, comments[1].ID, comments[2].ID)
	created := requestJSON(s, "POST", base, body)
	var result struct{ Run data.EvaluationRun }
	if created.Code != 201 || json.Unmarshal(created.Body.Bytes(), &result) != nil {
		t.Fatalf("create: %d %s", created.Code, created.Body.String())
	}
	runPath := base + "/" + fmt.Sprint(result.Run.ID)
	if w := requestJSON(s, "POST", runPath+"/sample", "{}"); w.Code != 409 {
		t.Fatalf("running sample: %d", w.Code)
	}
	s.HTTPClient = &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		raw, _ := io.ReadAll(req.Body)
		if strings.Contains(string(raw), "forged-prompt") || !strings.Contains(string(raw), "原始反馈一") {
			t.Errorf("evaluated prompt must use server snapshots: %s", raw)
		}
		predictions := fmt.Sprintf(`[{"commentId":"%d","kind":"problem","problemId":"%d","reason":"登录异常"},{"commentId":"%d","kind":"uncertain","reason":"无法判断"}]`, comments[0].ID, card.ID, comments[1].ID)
		packet, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"delta": map[string]string{"content": predictions}}}})
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": []string{"text/event-stream"}}, Body: io.NopCloser(strings.NewReader("data: " + string(packet) + "\n\ndata: [DONE]\n\n"))}, nil
	})}
	streamBody := fmt.Sprintf(`{%s,"apiKey":"never-store-this","datasetId":%q,"messages":[{"role":"user","content":"forged-prompt"}],"evaluation":{"runId":"%d","commentIds":["%d","%d","%d"]}}`, cfg, dataset, result.Run.ID, comments[0].ID, comments[1].ID, comments[2].ID)
	if w := requestJSON(s, "POST", "/api/problem-ai", streamBody); w.Code != 200 {
		t.Fatalf("stream: %d %s", w.Code, w.Body.String())
	}
	if w := requestJSON(s, "POST", runPath+"/close", "{}"); w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	if w := requestJSON(s, "POST", runPath+"/sample", "{}"); w.Code != 200 || !strings.Contains(w.Body.String(), `"sampled":2`) {
		t.Fatalf("sample valid only: %d %s", w.Code, w.Body.String())
	}
	var rows []data.EvaluationPrediction
	if err := db.Where("runId = ?", result.Run.ID).Order("id").Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	if rows[0].Status != "valid" || rows[0].ProblemID == nil || *rows[0].ProblemID != card.ID || rows[1].Kind != "uncertain" || rows[2].Status != "failed" {
		t.Fatalf("snapshot: %+v", rows)
	}
	review := func(index int, body string) {
		t.Helper()
		w := requestJSON(s, "PATCH", runPath+"/predictions/"+fmt.Sprint(rows[index].ID), body)
		if w.Code != 200 {
			t.Fatalf("review: %d %s", w.Code, w.Body.String())
		}
	}
	review(0, `{"acceptPrediction":true}`)
	review(1, `{"kind":"praise"}`)
	detail := requestJSON(s, "GET", runPath, "")
	if detail.Code != 200 || !strings.Contains(detail.Body.String(), `"accuracy":0.5`) || !strings.Contains(detail.Body.String(), `"failed":1`) || strings.Contains(detail.Body.String(), "never-store-this") {
		t.Fatalf("accuracy: %s", detail.Body.String())
	}
	var count int64
	if err := db.Model(&data.ProblemCommentLink{}).Where("commentId IN ?", []uint64{comments[0].ID, comments[1].ID}).Count(&count).Error; err != nil || count != 0 {
		t.Fatalf("review changed business links: %d %v", count, err)
	}
	if err := db.First(&rows[0], rows[0].ID).Error; err != nil || rows[0].ProblemID == nil || *rows[0].ProblemID != card.ID {
		t.Fatal("human review overwrote original prediction")
	}
	// Same public model config reuses the round and retries only failed comments.
	retry := requestJSON(s, "POST", base, fmt.Sprintf(`{%s,"retryOf":"%d","commentIds":["%d"]}`, cfg, result.Run.ID, comments[2].ID))
	var retried struct{ Run data.EvaluationRun }
	_ = json.Unmarshal(retry.Body.Bytes(), &retried)
	if retry.Code != 201 || retried.Run.ID != result.Run.ID {
		t.Fatalf("retry: %s", retry.Body.String())
	}
	changed := requestJSON(s, "POST", base, fmt.Sprintf(`{"baseUrl":"https://api.example.com/v1","model":"new-model","temperature":0.2,"retryOf":"%d","commentIds":["%d"]}`, result.Run.ID, comments[2].ID))
	var next struct{ Run data.EvaluationRun }
	_ = json.Unmarshal(changed.Body.Bytes(), &next)
	if changed.Code != 201 || next.Run.ID == result.Run.ID {
		t.Fatalf("model change must start a new round: %s", changed.Body.String())
	}
	if w := requestJSON(s, "GET", base+"/"+fmt.Sprint(next.Run.ID), ""); w.Code != 200 || !strings.Contains(w.Body.String(), `"accuracy":null`) {
		t.Fatalf("fresh round: %s", w.Body.String())
	}
}

func TestEvaluationSampleCapAndFrozenMergedVerdictMySQL(t *testing.T) {
	db := workflowTestDB(t)
	s, dataset := workflowFixture(t, db)
	run := data.EvaluationRun{DatasetID: dataset, Source: "assist", Model: "test", Status: "completed"}
	if err := db.Create(&run).Error; err != nil {
		t.Fatal(err)
	}
	cards := []data.ProblemCard{{DatasetID: dataset, Title: "发货慢", Kind: "problem", Status: "pending", Priority: "medium"}, {DatasetID: dataset, Title: "物流问题", Kind: "problem", Status: "pending", Priority: "medium"}}
	if err := db.Create(&cards).Error; err != nil {
		t.Fatal(err)
	}
	rows := make([]data.EvaluationPrediction, 170)
	for i := range rows {
		rows[i] = data.EvaluationPrediction{RunID: run.ID, CommentID: uint64(i + 1), Content: "样本", Status: "valid", Kind: "problem", ProblemID: &cards[0].ID, PredictionTitle: cards[0].Title, SampleRank: fmt.Sprintf("%032d", i)}
	}
	rows[169].Status = "failed"
	if err := db.CreateInBatches(rows, 100).Error; err != nil {
		t.Fatal(err)
	}
	path := "/api/datasets/" + dataset + "/classification-runs/" + fmt.Sprint(run.ID)
	if w := requestJSON(s, "POST", path+"/sample", "{}"); w.Code != 200 || !strings.Contains(w.Body.String(), `"sampled":150`) {
		t.Fatalf("cap: %s", w.Body.String())
	}
	var page struct {
		Items []data.EvaluationPrediction
		Limit int
	}
	w := requestJSON(s, "GET", path+"?page=15", "")
	_ = json.Unmarshal(w.Body.Bytes(), &page)
	if len(page.Items) != 10 || page.Limit != 10 {
		t.Fatalf("pagination: %s", w.Body.String())
	}
	reviewPath := path + "/predictions/" + fmt.Sprint(rows[0].ID)
	// Before merging these distinct types do not match.
	if w := requestJSON(s, "PATCH", reviewPath, fmt.Sprintf(`{"kind":"problem","problemId":"%d"}`, cards[1].ID)); w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	if err := db.Model(&cards[0]).Update("mergedInto", cards[1].ID).Error; err != nil {
		t.Fatal(err)
	}
	if w := requestJSON(s, "GET", path, ""); !strings.Contains(w.Body.String(), `"accuracy":0,`) {
		t.Fatalf("later merge rewrote history: %s", w.Body.String())
	}
	// Explicit re-review resolves both IDs using the current merge relation.
	if w := requestJSON(s, "PATCH", reviewPath, fmt.Sprintf(`{"kind":"problem","problemId":"%d"}`, cards[1].ID)); w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	var previouslyUnsampled []uint64
	if err := db.Model(&data.EvaluationPrediction{}).Where("runId = ? AND status = 'valid' AND sampled = false", run.ID).
		Pluck("id", &previouslyUnsampled).Error; err != nil {
		t.Fatal(err)
	}
	if w := requestJSON(s, "POST", path+"/sample", "{}"); w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	var newSamples int64
	if err := db.Model(&data.EvaluationPrediction{}).Where("id IN ? AND sampled = true", previouslyUnsampled).
		Count(&newSamples).Error; err != nil || newSamples == 0 {
		t.Fatalf("random redraw did not pick any previously unsampled rows: %d, %v", newSamples, err)
	}
	if w := requestJSON(s, "GET", path, ""); !strings.Contains(w.Body.String(), `"accuracy":1,`) || !strings.Contains(w.Body.String(), `"sampled":150`) {
		t.Fatalf("re-review/resample: %s", w.Body.String())
	}
	var stored data.EvaluationPrediction
	if err := db.First(&stored, rows[0].ID).Error; err != nil || stored.ReviewedAt == nil || !stored.Sampled || stored.ProblemID == nil || *stored.ProblemID != cards[0].ID {
		t.Fatalf("original or review lost: %+v %v", stored, err)
	}
	// Abandoned streams can be sampled after their lease expires; late writes
	// cannot claim the cleared request token.
	stale := data.EvaluationRun{DatasetID: dataset, Source: "assist", Model: "test", Status: "running", UpdatedAt: time.Now().Add(-11 * time.Minute)}
	if err := db.Create(&stale).Error; err != nil {
		t.Fatal(err)
	}
	pred := data.EvaluationPrediction{RunID: stale.ID, CommentID: 999, Content: "中断", Status: "processing", RequestToken: "stale"}
	if err := db.Create(&pred).Error; err != nil {
		t.Fatal(err)
	}
	if w := requestJSON(s, "POST", "/api/datasets/"+dataset+"/classification-runs/"+fmt.Sprint(stale.ID)+"/sample", "{}"); w.Code != 200 {
		t.Fatalf("abandoned run: %s", w.Body.String())
	}
	db.First(&pred, pred.ID)
	if pred.Status != "failed" || pred.RequestToken != "" {
		t.Fatalf("lease not cleared: %+v", pred)
	}
}

func TestCardReviewFeedsWikiWithoutMovingCommentsMySQL(t *testing.T) {
	db := workflowTestDB(t)
	s, dataset := workflowFixture(t, db)
	card := data.ProblemCard{DatasetID: dataset, Title: "默认设置变更", Kind: "problem", Status: "resolved", Priority: "medium"}
	if err := db.Create(&card).Error; err != nil {
		t.Fatal(err)
	}
	comments := addWorkflowComments(t, db, dataset, "默认设置变了", "默认设置变了", "新默认值不适用", "未关联")
	cardPath := fmt.Sprintf("/api/datasets/%s/problems/%d", dataset, card.ID)
	for _, comment := range comments[:3] {
		if w := requestJSON(s, "POST", cardPath+"/comments", fmt.Sprintf(`{"commentId":"%d"}`, comment.ID)); w.Code != 200 {
			t.Fatalf("link test comment: %d %s", w.Code, w.Body.String())
		}
	}
	path := cardPath + "/reviews"
	if w := requestJSON(s, "GET", path, ""); w.Code != 200 || !strings.Contains(w.Body.String(), `"total":3`) {
		t.Fatalf("list without an AI round: %d %s", w.Code, w.Body.String())
	}
	for _, comment := range comments[:3] {
		body := fmt.Sprintf(`{"kind":"problem","problemId":"%d"}`, card.ID)
		if w := requestJSON(s, "PATCH", fmt.Sprintf("%s/%d", path, comment.ID), body); w.Code != 200 {
			t.Fatalf("save: %d %s", w.Code, w.Body.String())
		}
	}
	if w := requestJSON(s, "PATCH", fmt.Sprintf("%s/%d", path, comments[3].ID), `{"kind":"praise"}`); w.Code != 404 {
		t.Fatalf("unlinked comment: %d %s", w.Code, w.Body.String())
	}
	if w := requestJSON(s, "PATCH", fmt.Sprintf("%s/%d", path, comments[2].ID), `{"kind":"uncertain"}`); w.Code != 200 {
		t.Fatalf("update: %d %s", w.Code, w.Body.String())
	}
	if w := requestJSON(s, "GET", path, ""); w.Code != 200 || !strings.Contains(w.Body.String(), `"goldKind":"uncertain"`) {
		t.Fatalf("list saved answers: %d %s", w.Code, w.Body.String())
	}
	var link data.ProblemCommentLink
	if err := db.Where("commentId = ?", comments[2].ID).Take(&link).Error; err != nil || link.ProblemID != card.ID {
		t.Fatalf("comment moved by review: %+v %v", link, err)
	}
	progress, err := wikiCardReviewProgress(db, dataset, card.ID)
	if err != nil || progress != (cardReviewProgress{Total: 3, Reviewed: 3, Distinct: 2}) {
		t.Fatalf("review coverage: %+v %v", progress, err)
	}
	if w := requestJSON(s, "GET", "/api/datasets/"+dataset+"/classification-runs", ""); w.Code != 200 || strings.Contains(w.Body.String(), cardReviewSource) {
		t.Fatalf("manual reviews exposed as AI runs: %d %s", w.Code, w.Body.String())
	}
}

func TestWorkflowEvaluationOriginalsMySQL(t *testing.T) {
	db := workflowTestDB(t)
	s, dataset := workflowFixture(t, db)
	addWorkflowComments(t, db, dataset, "问题", "好评", "观望")
	jobID := startWorkflowForTest(t, s, dataset)
	s.HTTPClient = workflowModel(nil, nil)
	if err := s.RunWorkflow(context.Background(), jobID); err != nil {
		t.Fatal(err)
	}
	var job data.WorkflowJob
	db.First(&job, jobID)
	if job.EvaluationRunID == nil {
		t.Fatal("workflow evaluation missing")
	}
	var run data.EvaluationRun
	db.First(&run, *job.EvaluationRunID)
	var rows []data.EvaluationPrediction
	db.Where("runId = ?", run.ID).Order("id").Find(&rows)
	if run.Source != "automation" || len(rows) != 3 {
		t.Fatalf("run %+v predictions %+v", run, rows)
	}
	kinds := map[string]int{}
	for _, row := range rows {
		if row.Status != "valid" {
			t.Fatalf("invalid original: %+v", row)
		}
		kinds[row.Kind]++
	}
	if kinds["problem"] != 1 || kinds["praise"] != 1 || kinds["uncertain"] != 1 {
		t.Fatalf("original kinds: %+v", kinds)
	}
	path := "/api/datasets/" + dataset + "/classification-runs/" + fmt.Sprint(run.ID)
	if w := requestJSON(s, "POST", path+"/sample", "{}"); w.Code != 200 || !strings.Contains(w.Body.String(), `"sampled":3`) {
		t.Fatalf("automation sample: %s", w.Body.String())
	}
}

func TestEvaluationConfigDoesNotRetainURLCredentials(t *testing.T) {
	cfg := analysis.AIConfig{BaseURL: "https://user:secret@model.example/v1?key=secret#secret", Model: "model", Temperature: .2}
	if got := evaluationBaseURL(cfg.BaseURL); got != "https://model.example/v1" {
		t.Fatal(got)
	}
	cfg2 := cfg
	cfg2.BaseURL = "https://model.example/v1"
	if evaluationHash(cfg) != evaluationHash(cfg2) {
		t.Fatal("credential metadata affected public config hash")
	}
}

func TestEvaluationLegacyReviewResetMySQL(t *testing.T) {
	db := workflowTestDB(t)
	_, dataset := workflowFixture(t, db)
	comments := addWorkflowComments(t, db, dataset, "保留原评论")
	card := data.ProblemCard{DatasetID: dataset, Kind: "problem", Title: "保留类型", Status: "pending", Priority: "medium"}
	if err := db.Create(&card).Error; err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	reviewer := uint64(123)
	label := data.ClassificationLabel{DatasetID: dataset, CommentID: comments[0].ID, PredictedProblemID: &card.ID, GoldProblemID: &card.ID, ReviewerID: &reviewer, ReviewedAt: &now}
	if err := db.Create(&label).Error; err != nil {
		t.Fatal(err)
	}
	link := data.ProblemCommentLink{CommentID: comments[0].ID, ProblemID: card.ID, Source: "manual", AssignedAt: now}
	if err := db.Create(&link).Error; err != nil {
		t.Fatal(err)
	}
	script, err := os.ReadFile("../migrations/sql/035_clear_legacy_reviews.sql")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Exec(string(script)).Error; err != nil {
		t.Fatal(err)
	}
	var saved data.ClassificationLabel
	if err := db.First(&saved, label.ID).Error; err != nil || saved.ReviewedAt != nil || saved.ReviewerID != nil || saved.GoldProblemID != nil || saved.PredictedProblemID == nil || *saved.PredictedProblemID != card.ID {
		t.Fatalf("reset changed original snapshot: %+v %v", saved, err)
	}
	var count int64
	if err := db.Model(&data.ProblemCommentLink{}).Where("commentId = ? AND problemId = ?", comments[0].ID, card.ID).Count(&count).Error; err != nil || count != 1 {
		t.Fatal("reset changed business classification")
	}
	if err := db.First(&comments[0], comments[0].ID).Error; err != nil || comments[0].Content != "保留原评论" {
		t.Fatal("reset changed comment")
	}
}

func TestEvaluationWorkflowRetryRoundsMySQL(t *testing.T) {
	for _, changed := range []bool{false, true} {
		t.Run(fmt.Sprint(changed), func(t *testing.T) {
			db := workflowTestDB(t)
			s, dataset := workflowFixture(t, db)
			addWorkflowComments(t, db, dataset, "问题", "好评")
			jobID := startWorkflowForTest(t, s, dataset)
			invalid := true
			s.HTTPClient = workflowModel(nil, &invalid)
			if err := s.RunWorkflow(context.Background(), jobID); err != nil {
				t.Fatal(err)
			}
			var before data.WorkflowJob
			db.First(&before, jobID)
			if before.Status != "partial" || before.EvaluationRunID == nil {
				t.Fatalf("partial job: %+v", before)
			}
			cfg := workflowTestConfig
			if changed {
				cfg = strings.Replace(cfg, `"model":"test"`, `"model":"new-model"`, 1)
			}
			w := requestJSON(s, "POST", fmt.Sprintf("/api/datasets/%s/workflows/%d/retry", dataset, jobID), cfg)
			if w.Code != 200 {
				t.Fatal(w.Body.String())
			}
			var after data.WorkflowJob
			db.First(&after, jobID)
			if after.EvaluationRunID == nil || ((*after.EvaluationRunID != *before.EvaluationRunID) != changed) {
				t.Fatalf("retry round: before=%+v after=%+v", before, after)
			}
			invalid = false
			if err := s.RunWorkflow(context.Background(), jobID); err != nil {
				t.Fatal(err)
			}
			var n int64
			db.Model(&data.EvaluationPrediction{}).Where("runId = ? AND status = ?", *after.EvaluationRunID, "valid").Count(&n)
			if n != 2 {
				t.Fatalf("retry predictions: %d", n)
			}
			if changed {
				db.Model(&data.EvaluationPrediction{}).Where("runId = ? AND status = ?", *before.EvaluationRunID, "failed").Count(&n)
				if n != 2 {
					t.Fatalf("previous failed originals changed: %d", n)
				}
			}
		})
	}
}
