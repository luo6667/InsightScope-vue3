package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"insightscope/go-backend/internal/auth"
	"insightscope/go-backend/internal/data"
)

func TestGroupSimilarCommentsRejectsChaining(t *testing.T) {
	vectors := [][]float64{{1, 0}, {.8, .6}, {.5, math.Sqrt(.75)}, {-1, 0}}
	want := [][]int{{1, 2}}
	if got := groupSimilarComments(vectors, .73); !reflect.DeepEqual(got, want) {
		t.Fatalf("groups = %v, want %v", got, want)
	}
}

func TestProblemClustersMySQL(t *testing.T) {
	db := workflowTestDB(t)
	server, dataset := workflowFixture(t, db)
	_, otherDataset := workflowFixture(t, db)
	comments := addWorkflowComments(t, db, dataset,
		"启动后退出 test@example.com", "版本升级后启动崩溃", "退款没到账", "评论尚未分析")
	hidden := addWorkflowComments(t, db, otherDataset, "禁止发送的其他数据集评论")[0]
	for _, id := range []uint64{comments[0].ID, comments[1].ID, comments[2].ID, hidden.ID} {
		if err := db.Model(&data.Comment{}).Where("id = ?", id).Updates(map[string]any{"analyzed": true, "sentiment": "neg"}).Error; err != nil {
			t.Fatal(err)
		}
	}
	user := data.User{Role: "member", Active: true, Username: "cluster-" + dataset, DisplayName: "聚类归类员"}
	if err := db.Create(&user).Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		db.Where("userId = ?", user.ID).Delete(&data.UserSession{})
		db.Where("userId = ?", user.ID).Delete(&data.DatasetPermission{})
		db.Delete(&user)
	})
	grant := data.DatasetPermission{UserID: user.ID, DatasetID: dataset, Permission: permView}
	if err := db.Create(&grant).Error; err != nil {
		t.Fatal(err)
	}
	token, err := auth.CreateSession(context.Background(), db, user.ID)
	if err != nil {
		t.Fatal(err)
	}
	server.AuthEnabled = true
	calls := 0
	server.HTTPClient = &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		calls++
		var body struct{ Input []string }
		if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
			return nil, err
		}
		joined := strings.Join(body.Input, " ")
		if len(body.Input) != 3 || strings.Contains(joined, "test@example.com") ||
			strings.Contains(joined, hidden.Content) || strings.Contains(joined, comments[3].Content) {
			t.Errorf("unexpected vector input: %s", joined)
		}
		if calls == 1 {
			return &http.Response{StatusCode: 503, Body: io.NopCloser(strings.NewReader("provider detail"))}, nil
		}
		var rows []map[string]any
		for i, text := range body.Input {
			vector := []float64{1, 0}
			if text == "退款没到账" {
				vector = []float64{0, 1}
			}
			rows = append(rows, map[string]any{"index": i, "embedding": vector})
		}
		response, _ := json.Marshal(map[string]any{"data": rows})
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(string(response)))}, nil
	})}
	router := server.Router()
	clusterPath := func(id, action string) string {
		return "/api/datasets/" + id + "/problems/semantic-clusters/" + action
	}
	request := func(path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-CSRF-Token", auth.CSRFToken(token))
		req.AddCookie(&http.Cookie{Name: auth.CookieName, Value: token})
		out := httptest.NewRecorder()
		router.ServeHTTP(out, req)
		return out
	}
	assertStatus := func(out *httptest.ResponseRecorder, want int) {
		t.Helper()
		if out.Code != want {
			t.Fatalf("got %d, want %d: %s", out.Code, want, out.Body)
		}
	}
	preview, confirm := clusterPath(dataset, "preview"), clusterPath(dataset, "confirm")
	config := fmt.Sprintf(`{"config":%s}`, workflowTestConfig)
	payload := func(a, b uint64, title string) string {
		return fmt.Sprintf(`{"title":%q,"commentIds":["%d","%d"]}`, title, a, b)
	}
	valid := payload(comments[0].ID, comments[1].ID, "启动崩溃")
	assertStatus(request(preview, config), 403)
	assertStatus(request(confirm, valid), 403)
	grant.Permission = permProblems
	if err := db.Create(&grant).Error; err != nil {
		t.Fatal(err)
	}
	assertStatus(request(clusterPath(otherDataset, "preview"), config), 403)
	failed := request(preview, config)
	assertStatus(failed, 502)
	if strings.Contains(failed.Body.String(), "provider detail") {
		t.Fatal("provider details leaked")
	}
	shown := request(preview, config)
	assertStatus(shown, 200)
	var result struct{ Clusters []problemCluster }
	if err := json.Unmarshal(shown.Body.Bytes(), &result); err != nil || len(result.Clusters) != 1 || len(result.Clusters[0].Comments) != 2 {
		t.Fatalf("preview mismatch: %s, %v", shown.Body, err)
	}
	assertStatus(request(confirm, payload(comments[0].ID, hidden.ID, "跨数据集")), 409)
	assertStatus(request(confirm, payload(comments[0].ID, comments[0].ID, "重复评论")), 400)
	results := make(chan *httptest.ResponseRecorder, 2)
	go func() { results <- request(confirm, valid) }()
	go func() { results <- request(confirm, valid) }()
	first, second := <-results, <-results
	if first.Code == 409 {
		first, second = second, first
	}
	assertStatus(first, 200)
	assertStatus(second, 409)
	assertStatus(request(confirm, payload(comments[0].ID, comments[2].ID, "错误拆分")), 409)
	var cards []data.ProblemCard
	if err := db.Where("datasetId = ?", dataset).Find(&cards).Error; err != nil || len(cards) != 1 || cards[0].Title != "启动崩溃" || cards[0].Status != "pending" {
		t.Fatalf("unexpected tickets: %+v, %v", cards, err)
	}
	var links int64
	if err := db.Model(&data.ProblemCommentLink{}).Where("problemId = ? AND source = ?", cards[0].ID, "semantic_cluster").Count(&links).Error; err != nil || links != 2 {
		t.Fatalf("unexpected links: %d, %v", links, err)
	}
	empty := request(preview, config)
	assertStatus(empty, 200)
	if !strings.Contains(empty.Body.String(), `"clusters":[]`) || calls != 2 {
		t.Fatalf("assigned comments reappeared or singleton reached provider: %s", empty.Body)
	}
}
