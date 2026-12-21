package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/gin-gonic/gin"
	"github.com/hibiken/asynq"

	"insightscope/go-backend/internal/auth"
	"insightscope/go-backend/internal/data"
	"insightscope/go-backend/internal/migrations"
	"insightscope/go-backend/internal/tasks"
	"insightscope/go-backend/internal/wiki"
)

func TestWikiDecodeRejectsUnsupportedClaims(t *testing.T) {
	facts := wikiFactInput{Title: "登录闪退", FixedVersion: "2.1.0", FeedbackCount: 12}
	for _, raw := range []string{
		`{"title":"故障","root_cause":"臆造根因"}`,
		`{"fixed_version":"9.9.0"}`,
		`{"impact":"影响 99 名用户"}`,
		`{"impact":"影响三百人"}`,
		`{"tags":["版本 3.0"]}`,
		`{} {}`, `null`, `[]`,
	} {
		if _, err := decodeWiki(raw, facts, "真实备注"); err == nil {
			t.Fatalf("accepted invalid AI output: %s", raw)
		}
	}
	result, err := decodeWiki(`{"symptoms":"启动后退出","fixed_version":"2.1.0"}`, facts, "真实备注")
	if err != nil || result.RootCause != "真实备注" || result.FixedVersion != "2.1.0" || result.Symptoms != "启动后退出" {
		t.Fatalf("valid AI result: %+v, %v", result, err)
	}
}

func wikiRequest(t *testing.T, s Server, method, path string, body any, want int, result any) {
	t.Helper()
	var payload string
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		payload = string(encoded)
	}
	res := requestJSON(s, method, path, payload)
	if res.Code != want {
		t.Fatalf("%s %s returned %d, want %d: %s", method, path, res.Code, want, res.Body.String())
	}
	if result != nil && json.Unmarshal(res.Body.Bytes(), result) != nil {
		t.Fatalf("invalid response: %s", res.Body.String())
	}
}

func TestWikiLifecycleMySQL(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := workflowTestDB(t)
	ctx := context.Background()
	sqlDB, err := db.DB()
	if err != nil || migrations.Apply(ctx, sqlDB) != nil {
		t.Fatalf("migration must be safe to apply twice: %v", err)
	}
	s, dataset := workflowFixture(t, db)
	_, otherDataset := workflowFixture(t, db)
	redis := miniredis.RunT(t)
	opt := asynq.RedisClientOpt{Addr: redis.Addr()}
	client := asynq.NewClient(opt)
	inspector := asynq.NewInspector(opt)
	t.Cleanup(func() { client.Close(); inspector.Close() })
	s.WikiQueue = tasks.Client{Queue: client}

	resolved := time.Now().UTC().Add(-time.Hour)
	card := data.ProblemCard{DatasetID: dataset, Title: "Login crash", Kind: "problem", Status: "resolved",
		Note: "缺少状态回退。修复版本 2.1.0", ResolvedAt: &resolved, EffectiveAt: &resolved}
	second := card
	second.DatasetID = otherDataset
	third := card
	for _, source := range []*data.ProblemCard{&card, &second, &third} {
		if err := db.Create(source).Error; err != nil {
			t.Fatal(err)
		}
	}
	initial := data.Comment{DatasetID: dataset, Timestamp: resolved.Add(-time.Hour), Content: "启动后退出，邮箱 test@example.com",
		Author: "Do not send this identity", Platform: "演示端", Analyzed: true, Sentiment: "neg"}
	if err := db.Create(&initial).Error; err != nil {
		t.Fatal(err)
	}
	cardPath := fmt.Sprintf("/api/datasets/%s/problems/%d", dataset, card.ID)
	wikiRequest(t, s, "POST", cardPath+"/comments", map[string]string{"commentId": fmt.Sprint(initial.ID)}, 200, nil)

	var first, duplicate, other, failed struct{ ID, Slug, Status string }
	config := map[string]any{"baseUrl": "https://model.example/v1", "apiKey": "test-secret", "model": "wiki", "temperature": 0.2}
	body := func(source data.ProblemCard, cfg any) map[string]any {
		return map[string]any{"problem_card_id": fmt.Sprint(source.ID), "config": cfg}
	}
	wikiRequest(t, s, "POST", "/api/wiki/generate", body(card, config), 202, &first)
	wikiRequest(t, s, "POST", "/api/wiki/generate", body(card, config), 202, &duplicate)
	if first.ID == "" || duplicate.ID != first.ID || first.Status != wiki.Generating {
		t.Fatalf("idempotence failure: %+v %+v", first, duplicate)
	}
	pending, err := inspector.ListPendingTasks("wiki")
	if err != nil || len(pending) != 1 {
		t.Fatalf("expected a single queued job, got %d, %v", len(pending), err)
	}

	calls := 0
	s.HTTPClient = &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		modelRequest, err := io.ReadAll(req.Body)
		if err != nil {
			return nil, err
		}
		if strings.Contains(string(modelRequest), "test@example.com") || strings.Contains(string(modelRequest), initial.Author) ||
			!strings.Contains(string(modelRequest), "启动后退出") || !strings.Contains(string(modelRequest), "2.1.0") {
			t.Errorf("model request did not limit source data as expected")
		}
		calls++
		content := `{"title":"登录闪退","symptoms":"启动后退出","module":"登录","tags":["崩溃"],"fixed_version":"2.1.0"}`
		if calls == 1 {
			content = `{"root_cause":"虚构原因"}`
		}
		payload, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"message": map[string]any{"content": content}}}})
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(string(payload)))}, nil
	})}
	if err := s.HandleWiki(ctx, asynq.NewTask(tasks.WikiType, pending[0].Payload)); err != nil {
		t.Fatal(err)
	}
	var detail struct {
		Page     data.WikiPage            `json:"page"`
		Links    []data.WikiLink          `json:"links"`
		Timeline []data.WikiTimelineEvent `json:"timeline"`
	}
	wikiRequest(t, s, "GET", "/api/wiki/pages/id/"+first.ID, nil, 200, &detail)
	if calls != 2 || detail.Page.GenerationStatus != wiki.Ready || detail.Page.RootCause != card.Note ||
		detail.Page.FeedbackCount != 1 || detail.Page.NegativeRatePeak != nil || detail.Page.DatasetID != dataset ||
		detail.Page.FirstSeenAt == nil || detail.Page.FixedVersion != "2.1.0" {
		t.Fatalf("generated page or snapshot wrong: %+v, attempts %d", detail.Page, calls)
	}
	var stored data.WikiPage
	if err := db.First(&stored, detail.Page.ID).Error; err != nil || len(stored.Ciphertext) != 0 {
		t.Fatalf("stored credentials survived generation: %v", err)
	}
	wikiRequest(t, s, "POST", "/api/wiki/pages/"+first.ID+"/archive", nil, 409, nil)
	fields := detail.Page.WikiFields
	fields.RootCause = "编造的文字"
	wikiRequest(t, s, "PUT", "/api/wiki/pages/"+first.ID, fields, 400, nil)
	fields.RootCause = card.Note
	fields.Title, fields.StandardReply = "启动闪退", "可重新登录后复查。"
	fields.Impact, fields.Workaround, fields.Resolution = "会话被中断", "先清理缓存", "恢复离线状态"
	fields.Module, fields.IntroducedVersion = "账号登录", "1.9.0"
	fields.Tags = append(fields.Tags, "影响100%_!")
	wikiRequest(t, s, "POST", "/api/wiki/pages/"+first.ID+"/preview", fields, 200, nil)
	wikiRequest(t, s, "PUT", "/api/wiki/pages/"+first.ID, fields, 200, nil)
	wikiRequest(t, s, "POST", "/api/wiki/pages/"+first.ID+"/publish", nil, 200, nil)
	wikiRequest(t, s, "GET", "/api/wiki/pages/"+first.Slug, nil, 200, &detail)
	if detail.Page.Slug != first.Slug || !strings.Contains(detail.Page.ContentMD, "可重新登录后复查") || detail.Page.PublishedAt == nil {
		t.Fatalf("published content: %+v", detail.Page)
	}
	var list struct {
		Pages []data.WikiPage
		Total int
	}
	wikiRequest(t, s, "GET", "/api/wiki/pages?keyword=%E9%97%AA%E9%80%80&tag=%E5%B4%A9%E6%BA%83", nil, 200, &list)
	if list.Total != 1 || len(list.Pages) != 1 || list.Pages[0].ID != detail.Page.ID {
		t.Fatalf("incorrect keyword/tag filtering: %+v", list)
	}
	for _, term := range []string{"动闪", "后退出", "会话", "状态回退", "缓存", "离线", "登录后复查", "账号", "1.9", "2.1", "崩", "%_!"} {
		query := url.Values{"keyword": {term}, "tag": {"崩"}, "module": {"账号"}}
		wikiRequest(t, s, "GET", "/api/wiki/pages?"+query.Encode(), nil, 200, &list)
		if list.Total != 1 || len(list.Pages) != 1 || list.Pages[0].ID != detail.Page.ID {
			t.Fatalf("incorrect fuzzy Wiki match for %q: %+v", term, list)
		}
	}
	for _, field := range []string{"keyword", "tag", "module"} {
		wikiRequest(t, s, "GET", "/api/wiki/pages?"+url.Values{field: {"_!_"}}.Encode(), nil, 200, &list)
		if list.Total != 0 || len(list.Pages) != 0 {
			t.Fatalf("wildcards were not escaped for %s: %+v", field, list)
		}
	}

	wikiRequest(t, s, "POST", "/api/wiki/generate", body(second, nil), 202, &other)
	if other.Slug != first.Slug+"-2" {
		t.Fatalf("slug collision = %q, expected numbered suffix for %s", other.Slug, first.Slug)
	}
	fields.Title, fields.RootCause = "另一个登录问题", second.Note
	wikiRequest(t, s, "PUT", "/api/wiki/pages/"+other.ID, fields, 200, nil)
	wikiRequest(t, s, "POST", "/api/wiki/pages/"+other.ID+"/publish", nil, 200, nil)
	var suggested struct {
		Links []data.WikiLink
		Pages []struct{ ID, Title string }
	}
	wikiRequest(t, s, "GET", "/api/wiki/pages/"+first.ID+"/suggest-links", nil, 200, &suggested)
	if len(suggested.Pages) != 0 {
		t.Fatalf("selector included a page from another dataset: %+v", suggested.Pages)
	}
	wikiRequest(t, s, "POST", "/api/wiki/pages/"+first.ID+"/links", map[string]string{"to_page_id": other.ID, "link_type": "manual"}, 400, nil)
	found := false
	for _, row := range suggested.Links {
		if fmt.Sprint(row.ToPageID) == other.ID && row.LinkType == "same_version" {
			found = true
		}
	}
	if !found {
		t.Fatalf("same-version suggestion missing: %+v", suggested.Links)
	}
	link := map[string]string{"to_page_id": other.ID, "link_type": "same_version"}
	wikiRequest(t, s, "POST", "/api/wiki/pages/"+first.ID+"/links", link, 200, nil)
	wikiRequest(t, s, "POST", "/api/wiki/pages/"+first.ID+"/links", link, 200, nil)
	wikiRequest(t, s, "POST", "/api/wiki/pages/"+first.ID+"/links", map[string]string{"to_page_id": first.ID, "link_type": "manual"}, 400, nil)

	recurrent := data.Comment{DatasetID: dataset, Timestamp: time.Now().UTC(), Content: "启动仍然退出", Analyzed: true, Sentiment: "neg"}
	if err := db.Create(&recurrent).Error; err != nil {
		t.Fatal(err)
	}
	for range 2 {
		wikiRequest(t, s, "POST", cardPath+"/comments", map[string]string{"commentId": fmt.Sprint(recurrent.ID)}, 200, nil)
	}
	wikiRequest(t, s, "GET", "/api/wiki/pages/"+first.Slug, nil, 200, &detail)
	if len(detail.Links) != 1 || detail.Page.RecurrenceCount != 1 || detail.Timeline[0].EventType != "recurrence" ||
		!strings.Contains(detail.Page.ContentMD, fields.StandardReply) {
		t.Fatalf("links, recurrence, or body changed unexpectedly: %+v", detail)
	}

	member := data.User{Username: fmt.Sprintf("wiki-member-%s", dataset), DisplayName: "Wiki test", Role: "member", Active: true}
	if err := db.Create(&member).Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		db.Where("userId = ?", member.ID).Delete(&data.DatasetPermission{})
		db.Where("userId = ?", member.ID).Delete(&data.UserSession{})
		db.Delete(&member)
	})
	if err := db.Create(&data.DatasetPermission{UserID: member.ID, DatasetID: dataset, Permission: permView}).Error; err != nil {
		t.Fatal(err)
	}
	raw, err := auth.CreateSession(ctx, db, member.ID)
	if err != nil {
		t.Fatal(err)
	}
	restricted := s
	restricted.AuthEnabled = true
	router := restricted.Router()
	wikiRequest(t, restricted, "GET", "/api/wiki/pages", nil, 401, nil)
	requestAsViewer := func(method, path string, status int) string {
		t.Helper()
		req := httptest.NewRequest(method, path, nil)
		req.AddCookie(&http.Cookie{Name: auth.CookieName, Value: raw})
		req.Header.Set("X-CSRF-Token", auth.CSRFToken(raw))
		out := httptest.NewRecorder()
		router.ServeHTTP(out, req)
		if out.Code != status {
			t.Fatalf("%s %s: %d %s", method, path, out.Code, out.Body.String())
		}
		return out.Body.String()
	}
	view := requestAsViewer("GET", "/api/wiki/pages/"+first.Slug, 200)
	if strings.Contains(view, other.Slug) {
		t.Fatalf("cross-dataset link disclosed")
	}
	requestAsViewer("GET", "/api/wiki/pages/"+other.Slug, 404)
	requestAsViewer("PUT", "/api/wiki/pages/"+first.ID, 403)

	wikiRequest(t, s, "DELETE", fmt.Sprintf("/api/wiki/links/%d", detail.Links[0].ID), nil, 204, nil)
	wikiRequest(t, s, "POST", "/api/wiki/pages/"+first.ID+"/archive", nil, 200, nil)
	wikiRequest(t, s, "GET", "/api/wiki/pages/does-not-exist", nil, 404, nil)
	wikiRequest(t, s, "POST", "/api/wiki/generate", map[string]string{"problem_card_id": "invalid"}, 400, nil)

	wikiRequest(t, s, "POST", "/api/wiki/generate", body(third, config), 202, &failed)
	pending, err = inspector.ListPendingTasks("wiki")
	if err != nil || len(pending) != 2 {
		t.Fatalf("expected second queued generation: %d %v", len(pending), err)
	}
	s.HTTPClient = &http.Client{Transport: roundTripFunc(func(_ *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 401, Body: io.NopCloser(strings.NewReader("invalid key"))}, nil
	})}
	for _, task := range pending {
		if err := s.HandleWiki(ctx, asynq.NewTask(tasks.WikiType, task.Payload)); err != nil {
			t.Fatal(err)
		}
	}
	wikiRequest(t, s, "GET", "/api/wiki/pages/id/"+failed.ID, nil, 200, &detail)
	if detail.Page.Status != wiki.Draft || detail.Page.GenerationStatus != wiki.Failed || detail.Page.GenerationError == "" {
		t.Fatalf("failed generation did not retain an editable draft: %+v", detail.Page)
	}
	fields = detail.Page.WikiFields
	fields.Symptoms = "手动补充症状"
	wikiRequest(t, s, "PUT", "/api/wiki/pages/"+failed.ID, fields, 200, nil)

	wikiRequest(t, s, "GET", "/api/wiki/pages?status=all", nil, 200, &list)
	if list.Total != 3 || len(list.Pages) != 3 ||
		list.Pages[0].Status != wiki.Published || list.Pages[1].Status != wiki.Draft ||
		list.Pages[2].Status != wiki.Archived {
		t.Fatalf("unexpected all-status Wiki order: %+v", list)
	}
	if err := json.Unmarshal([]byte(requestAsViewer("GET", "/api/wiki/pages?status=all", 200)), &list); err != nil {
		t.Fatal(err)
	}
	if list.Total != 0 || len(list.Pages) != 0 {
		t.Fatalf("all-status listing disclosed restricted Wiki pages: %+v", list)
	}
}
