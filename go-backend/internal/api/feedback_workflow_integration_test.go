package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"insightscope/go-backend/internal/data"
	"insightscope/go-backend/internal/migrations"
)

func TestFeedbackWorkflowMySQL(t *testing.T) {
	dsn := os.Getenv("GO_INTEGRATION_DSN")
	if dsn == "" {
		t.Skip("set GO_INTEGRATION_DSN for isolated MySQL workflow test")
	}
	if !strings.Contains(dsn, "/plfx_go_it?") {
		t.Fatal("integration DSN must target plfx_go_it")
	}
	gin.SetMode(gin.TestMode)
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
	if err := migrations.Apply(context.Background(), sqlDB); err != nil {
		t.Fatal(err)
	}
	s := Server{DB: db}
	name := fmt.Sprintf("feedback-it-%d", time.Now().UnixNano())
	first := requestJSON(s, http.MethodPost, "/api/datasets/import-batches", fmt.Sprintf(`{"name":%q,"platform":"测试来源","fileName":"first.csv","comments":[{"content":"登录后闪退","sourceId":"a","sourceUrl":"https://example.com/a"},{"content":"登录页面无法进入","sourceId":"b"},{"content":"无效来源","sourceId":"bad","sourceUrl":"javascript:bad"},{"content":"重复","sourceId":"a"}]}`, name))
	if first.Code != 201 {
		t.Fatalf("first import: %d %s", first.Code, first.Body.String())
	}
	var created struct {
		DatasetID string `json:"datasetId"`
		Batch     struct {
			AddedCount   int `json:"addedCount"`
			SkippedCount int `json:"skippedCount"`
			FailedCount  int `json:"failedCount"`
		} `json:"batch"`
	}
	if err := json.Unmarshal(first.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if created.Batch.AddedCount != 2 || created.Batch.SkippedCount != 1 || created.Batch.FailedCount != 1 {
		t.Fatalf("unexpected first batch: %+v", created.Batch)
	}
	defer func() {
		deleted := requestJSON(s, http.MethodDelete, "/api/datasets/"+created.DatasetID, "")
		if deleted.Code != 200 {
			t.Errorf("cleanup: %d %s", deleted.Code, deleted.Body.String())
		}
	}()
	base := "/api/datasets/" + created.DatasetID
	second := requestJSON(s, http.MethodPost, base+"/import-batches", `{"fileName":"second.csv","comments":[{"content":"原评论改文案仍应去重","sourceId":"a"},{"content":"登录按钮点了没反应","sourceId":"c"}]}`)
	if second.Code != 200 || !strings.Contains(second.Body.String(), `"addedCount":1`) || !strings.Contains(second.Body.String(), `"skippedCount":1`) {
		t.Fatalf("second import: %d %s", second.Code, second.Body.String())
	}
	var count int64
	if err := db.Model(&data.Comment{}).Where("datasetId = ?", created.DatasetID).Count(&count).Error; err != nil || count != 3 {
		t.Fatalf("comment count = %d, %v", count, err)
	}
	problems := requestJSON(s, http.MethodGet, base+"/problems", "")
	if problems.Code != 200 {
		t.Fatalf("list problems: %d %s", problems.Code, problems.Body.String())
	}
	var listed struct {
		Problems []struct {
			ID           string `json:"id"`
			CommentCount int    `json:"commentCount"`
		} `json:"problems"`
	}
	if err := json.Unmarshal(problems.Body.Bytes(), &listed); err != nil {
		t.Fatal(err)
	}
	if len(listed.Problems) != 0 {
		t.Fatalf("import should leave feedback unassigned: %s", problems.Body.String())
	}
	createdProblem := requestJSON(s, http.MethodPost, base+"/problems", `{"title":"登录问题"}`)
	var card struct {
		Problem struct {
			ID string `json:"id"`
		} `json:"problem"`
	}
	if createdProblem.Code != 201 || json.Unmarshal(createdProblem.Body.Bytes(), &card) != nil || card.Problem.ID == "" {
		t.Fatalf("create problem: %d %s", createdProblem.Code, createdProblem.Body.String())
	}
	problemID := card.Problem.ID
	assignUnassigned := func() {
		var rows []data.Comment
		if err := db.Where("datasetId = ? AND id NOT IN (SELECT commentId FROM problem_comment_links)", created.DatasetID).Find(&rows).Error; err != nil {
			t.Fatal(err)
		}
		ids := make([]string, 0, len(rows))
		for _, row := range rows {
			ids = append(ids, fmt.Sprint(row.ID))
		}
		payload, _ := json.Marshal(map[string]any{"action": "assign", "commentIds": ids})
		result := requestJSON(s, http.MethodPost, base+"/problems/"+problemID+"/comments/batch", string(payload))
		if result.Code != 200 || strings.Contains(result.Body.String(), `"ok":false`) {
			t.Fatalf("assign comments: %d %s", result.Code, result.Body.String())
		}
	}
	assignUnassigned()
	updated := requestJSON(s, http.MethodPatch, base+"/problems/"+problemID, `{"title":"登录问题","status":"in_progress","priority":"high","note":"已复现，准备修复"}`)
	if updated.Code != 200 {
		t.Fatalf("update: %d %s", updated.Code, updated.Body.String())
	}
	third := requestJSON(s, http.MethodPost, base+"/import-batches", `{"fileName":"third.csv","comments":[{"content":"登录一直提示密码错误","sourceId":"d"}]}`)
	if third.Code != 200 || !strings.Contains(third.Body.String(), `"addedCount":1`) {
		t.Fatalf("third import: %d %s", third.Code, third.Body.String())
	}
	assignUnassigned()
	regrouped := requestJSON(s, http.MethodGet, base+"/problems", "")
	if regrouped.Code != 200 {
		t.Fatalf("regrouped: %d %s", regrouped.Code, regrouped.Body.String())
	}
	var afterRename struct {
		Problems []struct {
			ID           string `json:"id"`
			CommentCount int    `json:"commentCount"`
		} `json:"problems"`
	}
	if err := json.Unmarshal(regrouped.Body.Bytes(), &afterRename); err != nil {
		t.Fatal(err)
	}
	if len(afterRename.Problems) != 1 || afterRename.Problems[0].ID != problemID || afterRename.Problems[0].CommentCount != 4 {
		t.Fatalf("renamed card should keep receiving matching feedback: %s", regrouped.Body.String())
	}
	var persistedCard data.ProblemCard
	if err := db.First(&persistedCard, problemID).Error; err != nil {
		t.Fatal(err)
	}
	var latestUpdate data.ProblemEvent
	if err := db.Where("problemId = ? AND kind = ?", problemID, "update").First(&latestUpdate).Error; err != nil {
		t.Fatal(err)
	}
	if latestUpdate.Detail != "待研判 → 处理中；优先级 中 → 高；已复现，准备修复" {
		t.Fatalf("new event not Chinese: %s", latestUpdate.Detail)
	}
	legacy := data.ProblemEvent{ProblemID: persistedCard.ID, Kind: "update", Detail: "pending → resolved；优先级 medium → high；备注 medium 保留原文"}
	if err := db.Create(&legacy).Error; err != nil {
		t.Fatal(err)
	}
	detail := requestJSON(s, http.MethodGet, base+"/problems/"+problemID, "")
	if detail.Code != 200 || !strings.Contains(detail.Body.String(), "已复现") || !strings.Contains(detail.Body.String(), `"events"`) {
		t.Fatalf("detail: %d %s", detail.Code, detail.Body.String())
	}
	if !strings.Contains(detail.Body.String(), "待研判 → 已解决；优先级 中 → 高；备注 medium 保留原文") {
		t.Fatalf("legacy detail not translated: %s", detail.Body.String())
	}
	var unchanged data.ProblemEvent
	if err := db.First(&unchanged, legacy.ID).Error; err != nil || unchanged.Detail != legacy.Detail {
		t.Fatalf("historical event was rewritten: %+v %v", unchanged, err)
	}
	report := requestJSON(s, http.MethodPost, base+"/problem-reports", "{}")
	if report.Code != 201 || !strings.Contains(report.Body.String(), `"inProgress":1`) || !strings.Contains(report.Body.String(), "https://example.com/a") {
		t.Fatalf("report: %d %s", report.Code, report.Body.String())
	}
	if !strings.Contains(report.Body.String(), "处理中 / 高") || !strings.Contains(report.Body.String(), "待研判 → 已解决；优先级 中 → 高") {
		t.Fatalf("report labels not Chinese: %s", report.Body.String())
	}
	history := requestJSON(s, http.MethodGet, base+"/problem-reports", "")
	if history.Code != 200 || !strings.Contains(history.Body.String(), "登录问题") {
		t.Fatalf("history: %d %s", history.Code, history.Body.String())
	}
	batchHistory := requestJSON(s, http.MethodGet, base+"/import-batches", "")
	if batchHistory.Code != 200 || !strings.Contains(batchHistory.Body.String(), "second.csv") {
		t.Fatalf("batch history: %d %s", batchHistory.Code, batchHistory.Body.String())
	}
	bulkComments := make([]map[string]string, 21)
	for i := range bulkComments {
		bulkComments[i] = map[string]string{"content": "登录按钮再次失效", "sourceId": fmt.Sprintf("bulk-%d", i)}
	}
	bulkBody, err := json.Marshal(map[string]any{"fileName": "bulk.csv", "comments": bulkComments})
	if err != nil {
		t.Fatal(err)
	}
	bulk := requestJSON(s, http.MethodPost, base+"/import-batches", string(bulkBody))
	if bulk.Code != 200 || !strings.Contains(bulk.Body.String(), `"addedCount":21`) {
		t.Fatalf("bulk import: %d %s", bulk.Code, bulk.Body.String())
	}
	assignUnassigned()
	secondPage := requestJSON(s, http.MethodGet, base+"/problems/"+problemID+"?page=2", "")
	var paged struct {
		Problem struct {
			CommentCount int `json:"commentCount"`
		} `json:"problem"`
		Comments []json.RawMessage `json:"comments"`
		Page     int               `json:"page"`
	}
	if secondPage.Code != 200 || json.Unmarshal(secondPage.Body.Bytes(), &paged) != nil || paged.Page != 2 || paged.Problem.CommentCount != 25 || len(paged.Comments) != 5 {
		t.Fatalf("problem pagination: %d %s", secondPage.Code, secondPage.Body.String())
	}
	historyAfterBulk := requestJSON(s, http.MethodGet, base+"/problem-reports", "")
	if historyAfterBulk.Code != 200 || !strings.Contains(historyAfterBulk.Body.String(), `"comments":4`) {
		t.Fatalf("report snapshot changed after import: %d %s", historyAfterBulk.Code, historyAfterBulk.Body.String())
	}
	singleton := requestJSON(s, http.MethodPost, base+"/import-batches", `{"fileName":"other.csv","comments":[{"content":"物流信息不更新","sourceId":"other"}]}`)
	if singleton.Code != 200 {
		t.Fatalf("singleton: %d %s", singleton.Code, singleton.Body.String())
	}
	var other data.Comment
	if err := db.Where("datasetId = ? AND sourceId = ?", created.DatasetID, "other").First(&other).Error; err != nil {
		t.Fatal(err)
	}
	manual := requestJSON(s, http.MethodPost, base+"/problems", `{"title":"物流问题","priority":"medium"}`)
	if manual.Code != 201 {
		t.Fatalf("manual card: %d %s", manual.Code, manual.Body.String())
	}
	var newCard struct {
		Problem struct {
			ID string `json:"id"`
		} `json:"problem"`
	}
	if err := json.Unmarshal(manual.Body.Bytes(), &newCard); err != nil {
		t.Fatal(err)
	}
	assignURL := base + "/problems/" + newCard.Problem.ID + "/comments"
	assign := requestJSON(s, http.MethodPost, assignURL, fmt.Sprintf(`{"commentId":%q}`, fmt.Sprint(other.ID)))
	if assign.Code != 200 {
		t.Fatalf("assign: %d %s", assign.Code, assign.Body.String())
	}
	unassign := requestJSON(s, http.MethodDelete, assignURL+"/"+fmt.Sprint(other.ID), "")
	if unassign.Code != 200 {
		t.Fatalf("unassign: %d %s", unassign.Code, unassign.Body.String())
	}
	reassign := requestJSON(s, http.MethodPost, assignURL, fmt.Sprintf(`{"commentId":%q}`, fmt.Sprint(other.ID)))
	if reassign.Code != 200 {
		t.Fatalf("reassign: %d %s", reassign.Code, reassign.Body.String())
	}
	alert := data.Alert{DatasetID: created.DatasetID, Type: "keyword", Severity: "warning", Message: "物流问题", Value: 1, TriggeredAt: time.Now().UTC()}
	if err := db.Create(&alert).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&data.AlertEvidence{AlertID: alert.ID, CommentID: other.ID}).Error; err != nil {
		t.Fatal(err)
	}
	context := requestJSON(s, http.MethodGet, "/api/alerts/"+fmt.Sprint(alert.ID)+"/context", "")
	if context.Code != 200 || !strings.Contains(context.Body.String(), `"sampled":false`) || !strings.Contains(context.Body.String(), `"problemId":"`+newCard.Problem.ID+`"`) {
		t.Fatalf("alert context: %d %s", context.Code, context.Body.String())
	}
}
