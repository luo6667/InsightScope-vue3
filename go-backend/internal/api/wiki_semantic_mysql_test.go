package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"insightscope/go-backend/internal/auth"
	"insightscope/go-backend/internal/data"
	"insightscope/go-backend/internal/wiki"
)

func TestWikiSemanticMySQL(t *testing.T) {
	db := workflowTestDB(t)
	s, dataset := workflowFixture(t, db)
	_, hiddenDataset := workflowFixture(t, db)
	now := time.Now().UTC()
	create := func(dataset, title, status string, offset time.Duration) data.WikiPage {
		t.Helper()
		card := data.ProblemCard{DatasetID: dataset, Title: title, Kind: "problem", Status: "resolved",
			CreatedAt: now.Add(offset), ResolvedAt: &now}
		if err := db.Create(&card).Error; err != nil {
			t.Fatal(err)
		}
		page, err := wiki.DraftForCard(db, card, nil)
		if err != nil {
			t.Fatal(err)
		}
		if err := db.Model(&page).Updates(map[string]any{
			"status": status, "symptoms": "进入页面后退出，联系 test@example.com", "module": "登录",
		}).Error; err != nil {
			t.Fatal(err)
		}
		return page
	}
	target := create(dataset, "历史登录闪退", wiki.Published, -time.Hour)
	source := create(dataset, "再次退出", wiki.Draft, 0)
	later := create(dataset, "之后的故障", wiki.Published, time.Hour)
	hidden := create(hiddenDataset, "其他数据集", wiki.Published, -time.Hour)

	member := data.User{Username: "wiki-semantic-" + dataset, DisplayName: "Wiki viewer", Role: "member", Active: true}
	if err := db.Create(&member).Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		db.Where("userId = ?", member.ID).Delete(&data.DatasetPermission{})
		db.Where("userId = ?", member.ID).Delete(&data.UserSession{})
		db.Delete(&member)
	})
	permission := data.DatasetPermission{UserID: member.ID, DatasetID: dataset, Permission: permView}
	if err := db.Create(&permission).Error; err != nil {
		t.Fatal(err)
	}
	session, err := auth.CreateSession(context.Background(), db, member.ID)
	if err != nil {
		t.Fatal(err)
	}
	s.AuthEnabled = true
	var lastInputs []string
	s.HTTPClient = &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		var input struct {
			Model string
			Input []string
		}
		if err := json.NewDecoder(req.Body).Decode(&input); err != nil {
			return nil, err
		}
		lastInputs = input.Input
		if req.URL.Path != "/v1/embeddings" || input.Model != "wiki-embedding" ||
			req.Header.Get("Authorization") != "Bearer test-secret" ||
			strings.Contains(strings.Join(lastInputs, " "), "test@example.com") ||
			strings.Contains(strings.Join(lastInputs, " "), hidden.Title) {
			t.Errorf("unexpected embedding request")
		}
		result := make([]map[string]any, 0, len(input.Input))
		for i := len(input.Input) - 1; i >= 0; i-- {
			vector := []float64{2, 0}
			if strings.Contains(input.Input[i], later.Title) {
				vector = []float64{0, 5}
			}
			result = append(result, map[string]any{"index": i, "embedding": vector})
		}
		body, _ := json.Marshal(map[string]any{"data": result})
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(string(body)))}, nil
	})}
	router := s.Router()
	request := func(path, payload string, want int) []wikiSemanticMatch {
		t.Helper()
		req := httptest.NewRequest("POST", path, strings.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
		req.AddCookie(&http.Cookie{Name: auth.CookieName, Value: session})
		req.Header.Set("X-CSRF-Token", auth.CSRFToken(session))
		out := httptest.NewRecorder()
		router.ServeHTTP(out, req)
		if out.Code != want {
			t.Fatalf("%s: got %d want %d: %s", path, out.Code, want, out.Body)
		}
		var result struct{ Matches []wikiSemanticMatch }
		if want == 200 && json.Unmarshal(out.Body.Bytes(), &result) != nil {
			t.Fatalf("invalid result: %s", out.Body)
		}
		return result.Matches
	}
	const config = `"config":{"baseUrl":"https://model.example/v1","model":"wiki-embedding","apiKey":"test-secret"}`
	matches := request("/api/wiki/search", `{"query":"打开后崩溃 test@example.com","module":"登录",`+config+`}`, 200)
	if len(matches) != 1 || matches[0].ID != target.ID || len(lastInputs) != 3 {
		t.Fatalf("search scope or vector order incorrect: %+v", matches)
	}
	path := fmt.Sprintf("/api/wiki/pages/%d/match-recurrence", source.ID)
	request(path, "{"+config+"}", 403)
	permission.Permission = permProblems
	if err := db.Create(&permission).Error; err != nil {
		t.Fatal(err)
	}
	matches = request(path, "{"+config+"}", 200)
	if len(matches) != 1 || matches[0].ID != target.ID || len(lastInputs) != 2 {
		t.Fatalf("recurrence scope incorrect: %+v", matches)
	}
	request(fmt.Sprintf("/api/wiki/pages/%d/links", source.ID),
		fmt.Sprintf(`{"to_page_id":"%d","link_type":"recurrence_of"}`, target.ID), 200)
	if matches := request(path, "{"+config+"}", 200); len(matches) != 0 {
		t.Fatalf("already confirmed matches resurfaced: %+v", matches)
	}
	var count int64
	if err := db.Model(&data.WikiPage{}).Where("id = ?", target.ID).Select("recurrence_count").Scan(&count).Error; err != nil || count != 0 {
		t.Fatalf("matching changed recurrence evidence count: %d %v", count, err)
	}
}
