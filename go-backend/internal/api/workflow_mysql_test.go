package api

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"insightscope/go-backend/internal/alerts"
	"insightscope/go-backend/internal/analysis"
	"insightscope/go-backend/internal/data"
	"insightscope/go-backend/internal/migrations"
)

type workflowTestQueue struct {
	mu  sync.Mutex
	ids []uint64
}

func (q *workflowTestQueue) EnqueueWorkflow(_ context.Context, id uint64) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.ids = append(q.ids, id)
	return nil
}

func workflowTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := os.Getenv("GO_INTEGRATION_DSN")
	if dsn == "" {
		t.Skip("requires isolated MySQL")
	}
	if !strings.Contains(dsn, "/plfx_go_it?") {
		t.Fatal("requires isolated plfx_go_it")
	}
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&data.Dataset{}, &data.Comment{}, &data.AnalysisJob{}, &data.Alert{}, &data.AlertRule{}); err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { sqlDB.Close() })
	if err := migrations.Apply(context.Background(), sqlDB); err != nil {
		t.Fatal(err)
	}
	return db
}

func workflowFixture(t *testing.T, db *gorm.DB) (Server, string) {
	t.Helper()
	dataset := data.Dataset{Name: "自动流程测试", Type: "imported"}
	if err := db.Create(&dataset).Error; err != nil {
		t.Fatal(err)
	}
	id := fmt.Sprint(dataset.ID)
	credentials, err := analysis.NewCredentials(base64.StdEncoding.EncodeToString([]byte(strings.Repeat("x", 32))))
	if err != nil {
		t.Fatal(err)
	}
	server := Server{DB: db, Credentials: credentials, WorkflowQueue: &workflowTestQueue{}}
	t.Cleanup(func() {
		db.Model(&data.WorkflowJob{}).Where("datasetId = ?", id).Update("status", "stopped")
		r := requestJSON(server, http.MethodDelete, "/api/datasets/"+id, "")
		if r.Code != 200 {
			t.Errorf("cleanup status=%d body=%s", r.Code, r.Body.String())
		}
	})
	return server, id
}

const workflowTestConfig = `{"baseUrl":"https://model.example/v1","apiKey":"test-secret","model":"test","temperature":0.2}`

func addWorkflowComments(t *testing.T, db *gorm.DB, id string, contents ...string) []data.Comment {
	t.Helper()
	rows := make([]data.Comment, len(contents))
	for i, content := range contents {
		rows[i] = data.Comment{DatasetID: id, Content: content, Timestamp: time.Now().UTC()}
	}
	if err := db.Create(&rows).Error; err != nil {
		t.Fatal(err)
	}
	return rows
}

func startWorkflowForTest(t *testing.T, s Server, id string) uint64 {
	t.Helper()
	r := requestJSON(s, http.MethodPost, "/api/datasets/"+id+"/workflows", workflowTestConfig)
	if r.Code != 202 {
		t.Fatalf("start=%d %s", r.Code, r.Body.String())
	}
	var job data.WorkflowJob
	if err := s.DB.Where("datasetId = ?", id).Order("id DESC").First(&job).Error; err != nil {
		t.Fatal(err)
	}
	return job.ID
}

func workflowModel(before func(string), invalid *bool) *http.Client {
	return &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		var input struct {
			Messages []struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			} `json:"messages"`
		}
		if err := json.NewDecoder(req.Body).Decode(&input); err != nil {
			return nil, err
		}
		if len(input.Messages) != 2 {
			return nil, fmt.Errorf("invalid messages")
		}
		system, user := input.Messages[0].Content, input.Messages[1].Content
		stage := "analysis"
		if strings.Contains(system, "commentId") {
			stage = "classification"
		} else if strings.Contains(system, "实际统计") {
			stage = "report"
		}
		if before != nil {
			before(stage)
		}
		content := "自动报告总结。实际数据及来源见附录。"
		if stage == "analysis" {
			results := make([]map[string]any, strings.Count(user, "\n"))
			for i := range results {
				results[i] = map[string]any{"sentiment": "neu", "sentimentScore": 0, "topics": []string{"产品"}, "keywords": []string{"反馈"},
					"sentimentDimensions": map[string]string{"quality": "pos", "delivery": "neg"}}
			}
			raw, _ := json.Marshal(results)
			content = string(raw)
		} else if stage == "classification" {
			if invalid != nil && *invalid {
				content = "broken json"
			} else {
				var body struct {
					Comments []struct {
						ID      string `json:"commentId"`
						Content string `json:"content"`
					} `json:"comments"`
				}
				if err := json.Unmarshal([]byte(user), &body); err != nil {
					return nil, err
				}
				results := make([]workflowSuggestion, 0, len(body.Comments))
				for _, row := range body.Comments {
					result := workflowSuggestion{CommentID: row.ID, Reason: "测试依据"}
					switch row.Content {
					case "好评":
						result.Kind = "praise"
					case "观望":
						result.Kind = "uncertain"
					default:
						result.Kind = "problem"
						result.NewTitle = "物流问题"
					}
					results = append(results, result)
				}
				raw, _ := json.Marshal(results)
				content = string(raw)
			}
		}
		body, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": content}}}})
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(string(body)))}, nil
	})}
}

func TestWorkflowEndToEndMySQL(t *testing.T) {
	db := workflowTestDB(t)
	s, id := workflowFixture(t, db)
	rows := addWorkflowComments(t, db, id, "这个服务太垃圾了", "好评", "观望", "已有归类")
	s.Alerts = &alerts.Engine{DB: db}
	if err := db.Create(&data.AlertRule{DatasetID: id, Type: "keyword", Keyword: "垃圾", Enabled: true}).Error; err != nil {
		t.Fatal(err)
	}
	card := data.ProblemCard{DatasetID: id, Title: "已有问题", Kind: "problem", Status: "in_progress", Priority: "high"}
	if err := db.Create(&card).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&data.ProblemCommentLink{CommentID: rows[3].ID, ProblemID: card.ID, Source: "manual", AssignedAt: time.Now().UTC()}).Error; err != nil {
		t.Fatal(err)
	}
	jobID := startWorkflowForTest(t, s, id)
	addWorkflowComments(t, db, id, "任务启动后新增")
	locked := requestJSON(s, http.MethodPost, "/api/datasets/"+id+"/problems", `{"title":"不应创建"}`)
	if locked.Code != 409 {
		t.Fatalf("lock=%d %s", locked.Code, locked.Body.String())
	}
	s.HTTPClient = workflowModel(nil, nil)
	if err := s.RunWorkflow(context.Background(), jobID); err != nil {
		t.Fatal(err)
	}
	if err := s.RunWorkflow(context.Background(), jobID); err != nil {
		t.Fatal(err)
	}
	var job data.WorkflowJob
	if err := db.First(&job, jobID).Error; err != nil {
		t.Fatal(err)
	}
	if job.Status != "completed" || job.Total != 3 || job.ReportID == nil || len(job.Ciphertext) != 0 {
		t.Fatalf("job=%+v", job)
	}
	var alertRows []data.Alert
	if err := db.Where("datasetId = ? AND type = ?", id, "keyword").Find(&alertRows).Error; err != nil || len(alertRows) != 1 {
		t.Fatalf("expected one keyword alert: %+v %v", alertRows, err)
	}
	var evidence data.AlertEvidence
	if err := db.First(&evidence, "alertId = ?", alertRows[0].ID).Error; err != nil || evidence.CommentID != rows[0].ID {
		t.Fatalf("incorrect keyword alert evidence: %+v %v", evidence, err)
	}
	var analyzed data.Comment
	if err := db.First(&analyzed, rows[0].ID).Error; err != nil || analyzed.SentimentDimensions["quality"] != "pos" || analyzed.SentimentDimensions["delivery"] != "neg" {
		t.Fatalf("workflow dimensions=%+v, err=%v", analyzed.SentimentDimensions, err)
	}
	var links []data.ProblemCommentLink
	if err := db.Where("commentId IN ?", []uint64{rows[0].ID, rows[1].ID, rows[2].ID, rows[3].ID}).Find(&links).Error; err != nil {
		t.Fatal(err)
	}
	if len(links) != 3 {
		t.Fatalf("links=%+v", links)
	}
	for _, link := range links {
		if link.CommentID == rows[3].ID && (link.Source != "manual" || link.ProblemID != card.ID) {
			t.Fatal("manual assignment changed")
		}
	}
	var count int64
	db.Model(&data.DatasetReport{}).Where("datasetId = ?", id).Count(&count)
	if count != 1 {
		t.Fatalf("reports=%d", count)
	}
	var report data.DatasetReport
	db.First(&report, *job.ReportID)
	if !strings.Contains(report.Content, "本次实际处理数据") || !strings.Contains(report.Content, "评论 #") {
		t.Fatal("missing factual appendix")
	}
	status := requestJSON(s, http.MethodGet, "/api/datasets/"+id+"/workflows/current", "")
	if status.Code != 200 || strings.Contains(status.Body.String(), "test-secret") || strings.Contains(status.Body.String(), "ciphertext") {
		t.Fatalf("status=%d %s", status.Code, status.Body.String())
	}
}

func TestWorkflowPauseStopAndRetryMySQL(t *testing.T) {
	db := workflowTestDB(t)
	s, id := workflowFixture(t, db)
	addWorkflowComments(t, db, id, "问题", "好评")
	jobID := startWorkflowForTest(t, s, id)
	base := fmt.Sprintf("/api/datasets/%s/workflows/%d/", id, jobID)
	paused := false
	s.HTTPClient = workflowModel(func(stage string) {
		if stage == "analysis" && !paused {
			paused = true
			r := requestJSON(s, http.MethodPost, base+"pause", `{}`)
			if r.Code != 200 {
				t.Errorf("pause=%d", r.Code)
			}
		}
	}, nil)
	if err := s.RunWorkflow(context.Background(), jobID); err != nil {
		t.Fatal(err)
	}
	var job data.WorkflowJob
	db.First(&job, jobID)
	if job.Status != "paused" {
		t.Fatalf("status=%s", job.Status)
	}
	r := requestJSON(s, http.MethodPost, "/api/datasets/"+id+"/analysis", `{}`)
	if r.Code != 409 {
		t.Fatalf("pause did not lock writes: %d", r.Code)
	}
	r = requestJSON(s, http.MethodPost, base+"stop", `{}`)
	if r.Code != 200 {
		t.Fatalf("stop=%d", r.Code)
	}
	db.First(&job, jobID)
	if job.Status != "stopped" || len(job.Ciphertext) != 0 {
		t.Fatalf("stopped job=%+v", job)
	}
	if err := s.RunWorkflow(context.Background(), jobID); err != nil {
		t.Fatal(err)
	}
	r = requestJSON(s, http.MethodPost, base+"retry", workflowTestConfig)
	if r.Code != 200 {
		t.Fatalf("retry=%d %s", r.Code, r.Body.String())
	}
	s.HTTPClient = workflowModel(nil, nil)
	if err := s.RunWorkflow(context.Background(), jobID); err != nil {
		t.Fatal(err)
	}
	db.First(&job, jobID)
	if job.Status != "completed" || job.Attempt != 2 {
		t.Fatalf("retry job=%+v", job)
	}
}

func TestWorkflowPartialReportAndFailedOnlyRetryMySQL(t *testing.T) {
	db := workflowTestDB(t)
	s, id := workflowFixture(t, db)
	addWorkflowComments(t, db, id, "问题", "好评")
	jobID := startWorkflowForTest(t, s, id)
	invalid := true
	s.HTTPClient = workflowModel(nil, &invalid)
	if err := s.RunWorkflow(context.Background(), jobID); err != nil {
		t.Fatal(err)
	}
	var job data.WorkflowJob
	db.First(&job, jobID)
	if job.Status != "partial" || job.ReportID == nil {
		t.Fatalf("partial=%+v", job)
	}
	firstReport := *job.ReportID
	r := requestJSON(s, http.MethodPost, fmt.Sprintf("/api/datasets/%s/workflows/%d/retry", id, jobID), workflowTestConfig)
	if r.Code != 200 {
		t.Fatalf("retry=%d %s", r.Code, r.Body.String())
	}
	invalid = false
	if err := s.RunWorkflow(context.Background(), jobID); err != nil {
		t.Fatal(err)
	}
	db.First(&job, jobID)
	if job.Status != "completed" || job.ReportID == nil || *job.ReportID == firstReport {
		t.Fatalf("retry=%+v", job)
	}
	var count int64
	db.Model(&data.DatasetReport{}).Where("datasetId = ?", id).Count(&count)
	if count != 2 {
		t.Fatalf("explicit retry should preserve first report, count=%d", count)
	}
}

func TestFullWorkflowReanalyzesAndSafelyReassignsMySQL(t *testing.T) {
	db := workflowTestDB(t)
	s, dataset := workflowFixture(t, db)
	comments := addWorkflowComments(t, db, dataset, "好评", "需要人工跟进", "观望")
	old := data.ProblemCard{DatasetID: dataset, Title: "旧问题", Kind: "problem", Status: "pending", Priority: "medium"}
	if err := db.Create(&old).Error; err != nil {
		t.Fatal(err)
	}
	for i, comment := range comments {
		if err := db.Model(&comment).Updates(map[string]any{"analyzed": true, "sentiment": "pos"}).Error; err != nil {
			t.Fatal(err)
		}
		source := "automation"
		if i == 1 {
			source = "manual"
		}
		if err := db.Create(&data.ProblemCommentLink{CommentID: comment.ID, ProblemID: old.ID, Source: source, AssignedAt: time.Now().UTC()}).Error; err != nil {
			t.Fatal(err)
		}
	}
	r := requestJSON(s, http.MethodPost, "/api/datasets/"+dataset+"/workflows?scope=all", workflowTestConfig)
	if r.Code != 202 {
		t.Fatalf("start=%d %s", r.Code, r.Body.String())
	}
	var job data.WorkflowJob
	if err := db.Where("datasetId = ?", dataset).First(&job).Error; err != nil || job.Total != len(comments) {
		t.Fatalf("full scope: %+v %v", job, err)
	}
	invalid := true
	s.HTTPClient = workflowModel(nil, &invalid)
	if err := s.RunWorkflow(context.Background(), job.ID); err != nil {
		t.Fatal(err)
	}
	for _, comment := range comments {
		if err := db.First(&comment, comment.ID).Error; err != nil || comment.Sentiment != "neu" {
			t.Fatalf("previously analyzed comment was not updated: %+v %v", comment, err)
		}
		var link data.ProblemCommentLink
		if err := db.First(&link, "commentId = ?", comment.ID).Error; err != nil || link.ProblemID != old.ID {
			t.Fatalf("failed suggestion modified the original link: %+v %v", link, err)
		}
	}
	retryConfig := strings.Replace(workflowTestConfig, `"model":"test"`, `"model":"retry"`, 1)
	r = requestJSON(s, http.MethodPost, fmt.Sprintf("/api/datasets/%s/workflows/%d/retry", dataset, job.ID), retryConfig)
	if r.Code != 200 {
		t.Fatalf("retry=%d %s", r.Code, r.Body.String())
	}
	invalid = false
	if err := s.RunWorkflow(context.Background(), job.ID); err != nil {
		t.Fatal(err)
	}
	var praise data.ProblemCard
	if err := db.Where("datasetId = ? AND kind = ?", dataset, "praise").First(&praise).Error; err != nil {
		t.Fatal(err)
	}
	for i, want := range []uint64{praise.ID, old.ID, old.ID} {
		var link data.ProblemCommentLink
		if err := db.First(&link, "commentId = ?", comments[i].ID).Error; err != nil || link.ProblemID != want {
			t.Fatalf("comment %d: link=%+v want=%d err=%v", comments[i].ID, link, want, err)
		}
	}
}

func TestWorkflowStopsInFlightWritesMySQL(t *testing.T) {
	for _, mode := range []string{"stop", "revoke"} {
		t.Run(mode, func(t *testing.T) {
			db := workflowTestDB(t)
			s, id := workflowFixture(t, db)
			rows := addWorkflowComments(t, db, id, "问题")
			jobID := startWorkflowForTest(t, s, id)
			actor := data.User{Username: fmt.Sprintf("workflow-%d", jobID), DisplayName: "测试", PasswordHash: "unused", Role: "admin", Active: true}
			if err := db.Create(&actor).Error; err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { db.Delete(&actor) })
			if err := db.Model(&data.WorkflowJob{}).Where("id = ?", jobID).Update("actorId", actor.ID).Error; err != nil {
				t.Fatal(err)
			}
			s.HTTPClient = workflowModel(func(stage string) {
				if stage != "analysis" {
					return
				}
				if mode == "stop" {
					r := requestJSON(s, http.MethodPost, fmt.Sprintf("/api/datasets/%s/workflows/%d/stop", id, jobID), `{}`)
					if r.Code != 200 {
						t.Errorf("stop=%d", r.Code)
					}
				} else if err := db.Model(&actor).Update("active", false).Error; err != nil {
					t.Error(err)
				}
			}, nil)
			if err := s.RunWorkflow(context.Background(), jobID); err != nil {
				t.Fatal(err)
			}
			var comment data.Comment
			db.First(&comment, rows[0].ID)
			var job data.WorkflowJob
			db.First(&job, jobID)
			if comment.Analyzed || job.ReportID != nil || len(job.Ciphertext) != 0 || (job.Status != "stopped" && job.Status != "failed") {
				t.Fatalf("late write: analyzed=%v job=%+v", comment.Analyzed, job)
			}
		})
	}
}

func TestWorkflowConcurrentAdmissionAndRecoveryMySQL(t *testing.T) {
	db := workflowTestDB(t)
	s, id := workflowFixture(t, db)
	addWorkflowComments(t, db, id, "问题")
	var wg sync.WaitGroup
	codes := make(chan int, 2)
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes <- requestJSON(s, http.MethodPost, "/api/datasets/"+id+"/workflows", workflowTestConfig).Code
		}()
	}
	wg.Wait()
	close(codes)
	accepted, conflicts := 0, 0
	for code := range codes {
		if code == 202 {
			accepted++
		} else if code == 409 {
			conflicts++
		} else {
			t.Fatalf("unexpected status %d", code)
		}
	}
	if accepted != 1 || conflicts != 1 {
		t.Fatalf("accepted=%d conflicts=%d", accepted, conflicts)
	}
	var job data.WorkflowJob
	db.Where("datasetId = ?", id).First(&job)
	queue := &workflowTestQueue{}
	if err := RecoverWorkflows(context.Background(), db, queue); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, id := range queue.ids {
		if id == job.ID {
			found = true
		}
	}
	if !found {
		t.Fatal("pending task not recovered")
	}
	r := requestJSON(s, http.MethodPost, "/api/datasets/0"+id+"/problems", `{"title":"绕过"}`)
	if r.Code != 409 {
		t.Fatalf("noncanonical ID bypassed lock: %d", r.Code)
	}
	r = requestJSON(s, http.MethodPost, "/api/datasets/"+id+"/reports", `{"sourceKey":"standalone","content":"独立快照"}`)
	if r.Code != 201 || !strings.Contains(r.Body.String(), "阶段性快照") {
		t.Fatalf("missing persisted notice: %d %s", r.Code, r.Body.String())
	}
	requestJSON(s, http.MethodPost, fmt.Sprintf("/api/datasets/%s/workflows/%d/pause", id, job.ID), `{}`)
	queue.ids = nil
	if err := RecoverWorkflows(context.Background(), db, queue); err != nil {
		t.Fatal(err)
	}
	for _, id := range queue.ids {
		if id == job.ID {
			t.Fatal("paused task recovered for execution")
		}
	}
	r = requestJSON(s, http.MethodPost, fmt.Sprintf("/api/datasets/%s/workflows/%d/resume", id, job.ID), `{}`)
	if r.Code != 200 {
		t.Fatalf("resume=%d", r.Code)
	}
	s.HTTPClient = workflowModel(nil, nil)
	if err := s.RunWorkflow(context.Background(), job.ID); err != nil {
		t.Fatal(err)
	}
	db.First(&job, job.ID)
	if job.Status != "completed" {
		t.Fatalf("resumed=%s", job.Status)
	}
}

func TestWorkflowOldReportFailureCannotFailRetriedAttemptMySQL(t *testing.T) {
	db := workflowTestDB(t)
	s, id := workflowFixture(t, db)
	addWorkflowComments(t, db, id, "问题")
	jobID := startWorkflowForTest(t, s, id)
	retried := false
	model := workflowModel(func(stage string) {
		if stage != "report" {
			return
		}
		base := fmt.Sprintf("/api/datasets/%s/workflows/%d/", id, jobID)
		if r := requestJSON(s, http.MethodPost, base+"stop", `{}`); r.Code != 200 {
			t.Fatalf("stop=%d", r.Code)
		}
		if r := requestJSON(s, http.MethodPost, base+"retry", workflowTestConfig); r.Code != 200 {
			t.Fatalf("retry=%d", r.Code)
		}
		retried = true
	}, nil)
	s.HTTPClient = &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		response, err := model.Transport.RoundTrip(req)
		if retried && response != nil {
			response.StatusCode = 503
		}
		return response, err
	})}
	if err := s.RunWorkflow(context.Background(), jobID); err != nil {
		t.Fatal(err)
	}
	var job data.WorkflowJob
	db.First(&job, jobID)
	if job.Status != "pending" || job.Attempt != 2 || len(job.Ciphertext) == 0 {
		t.Fatalf("old request corrupted retry: %+v", job)
	}
	s.HTTPClient = workflowModel(nil, nil)
	if err := s.RunWorkflow(context.Background(), jobID); err != nil {
		t.Fatal(err)
	}
	db.First(&job, jobID)
	if job.Status != "completed" {
		t.Fatalf("new attempt=%s", job.Status)
	}
}

func TestWorkflowRetriedOlderJobIsVisibleAndSkipsManualCorrectionsMySQL(t *testing.T) {
	db := workflowTestDB(t)
	s, id := workflowFixture(t, db)
	rows := addWorkflowComments(t, db, id, "观望")
	jobID := startWorkflowForTest(t, s, id)
	base := fmt.Sprintf("/api/datasets/%s/workflows/%d/", id, jobID)
	if r := requestJSON(s, http.MethodPost, base+"stop", `{}`); r.Code != 200 {
		t.Fatalf("stop=%d", r.Code)
	}
	card := data.ProblemCard{DatasetID: id, Title: "人工处理", Kind: "problem", Status: "pending", Priority: "medium"}
	if err := db.Create(&card).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&data.ProblemCommentLink{CommentID: rows[0].ID, ProblemID: card.ID, Source: "manual", AssignedAt: time.Now()}).Error; err != nil {
		t.Fatal(err)
	}
	newer := data.WorkflowJob{DatasetID: id, Status: "completed", Stage: "done", Attempt: 1}
	if err := db.Create(&newer).Error; err != nil {
		t.Fatal(err)
	}
	if r := requestJSON(s, http.MethodPost, base+"retry", workflowTestConfig); r.Code != 200 {
		t.Fatalf("retry=%d", r.Code)
	}
	r := requestJSON(s, http.MethodGet, "/api/datasets/"+id+"/workflows/current", "")
	var current struct {
		Job struct {
			ID string `json:"id"`
		} `json:"job"`
	}
	if err := json.Unmarshal(r.Body.Bytes(), &current); err != nil {
		t.Fatal(err)
	}
	if current.Job.ID != fmt.Sprint(jobID) {
		t.Fatalf("active task hidden: %s", r.Body.String())
	}
	s.HTTPClient = workflowModel(func(stage string) {
		if stage != "report" {
			t.Errorf("manually assigned comment sent to %s", stage)
		}
	}, nil)
	if err := s.RunWorkflow(context.Background(), jobID); err != nil {
		t.Fatal(err)
	}
	var item data.WorkflowItem
	db.Where("jobId = ?", jobID).First(&item)
	if item.Status != "skipped" {
		t.Fatalf("manual correction not skipped: %+v", item)
	}
	var comment data.Comment
	db.First(&comment, rows[0].ID)
	if comment.Analyzed {
		t.Fatal("manual correction analyzed again")
	}
}

func TestWorkflowCreatesProblemBeyondTenAndAssignsPraiseMySQL(t *testing.T) {
	db := workflowTestDB(t)
	s, id := workflowFixture(t, db)
	addWorkflowComments(t, db, id, "问题", "好评")
	for i := range 10 {
		card := data.ProblemCard{DatasetID: id, Title: fmt.Sprintf("类型%d", i), Kind: "problem", Status: "pending", Priority: "medium"}
		if err := db.Create(&card).Error; err != nil {
			t.Fatal(err)
		}
	}
	jobID := startWorkflowForTest(t, s, id)
	s.HTTPClient = workflowModel(nil, nil)
	if err := s.RunWorkflow(context.Background(), jobID); err != nil {
		t.Fatal(err)
	}
	var items []data.WorkflowItem
	if err := db.Where("jobId = ?", jobID).Order("commentId").Find(&items).Error; err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 || items[0].Status != "done" || items[0].Kind != "problem" || items[1].Status != "done" || items[1].Kind != "praise" {
		t.Fatalf("classifications=%+v", items)
	}
	var count int64
	if err := db.Model(&data.ProblemCard{}).Where("datasetId = ? AND kind = ?", id, "problem").Count(&count).Error; err != nil || count != 11 {
		t.Fatalf("problem cards=%d, err=%v", count, err)
	}
}
