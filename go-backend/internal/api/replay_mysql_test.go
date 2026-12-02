package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"gorm.io/gorm/clause"
	"insightscope/go-backend/internal/auth"
	"insightscope/go-backend/internal/data"
)

type replayTestState struct {
	Generation     string           `json:"generation"`
	Status         string           `json:"status"`
	Revision       uint64           `json:"revision"`
	Speed          float64          `json:"speed"`
	Total          int              `json:"total"`
	Inflow         int              `json:"inflow"`
	WindowAnalyzed int              `json:"windowAnalyzed"`
	WindowNegRate  *int             `json:"windowNegRate"`
	AlertCount     int              `json:"alertCount"`
	Alerts         []map[string]any `json:"alerts"`
	LiveComments   []map[string]any `json:"liveComments"`
}

func TestReplayLifecycleMySQL(t *testing.T) {
	db := workflowTestDB(t)
	s, dataset := workflowFixture(t, db)
	s.Simulator = &Simulator{DB: db}
	rows := addWorkflowComments(t, db, dataset, "物流很慢", "体验不错", "尚未分析")
	for i := range rows {
		fields := map[string]any{"timestamp": time.Date(2026, 1, 1, 0, 0, i, 0, time.UTC), "analyzed": i < 2, "sentiment": []string{"neg", "pos", "neu"}[i]}
		if err := db.Model(&rows[i]).Updates(fields).Error; err != nil {
			t.Fatal(err)
		}
	}
	rule := data.AlertRule{DatasetID: dataset, Type: "keyword", Keyword: "物流", Enabled: true}
	if err := db.Create(&rule).Error; err != nil {
		t.Fatal(err)
	}
	path := "/api/datasets/" + dataset + "/simulate"
	call := func(method, suffix, body string) replayTestState {
		t.Helper()
		w := requestJSON(s, method, path+suffix, body)
		if w.Code != 200 {
			t.Fatalf("%s %s: %d %s", method, suffix, w.Code, w.Body.String())
		}
		var state replayTestState
		if err := json.Unmarshal(w.Body.Bytes(), &state); err != nil {
			t.Fatal(err)
		}
		return state
	}
	idle := call("GET", "", "")
	if idle.Status != "idle" || idle.Inflow != 0 || idle.WindowNegRate != nil {
		t.Fatalf("idle: %+v", idle)
	}
	started := call("POST", "/start", `{"speed":1}`)
	if started.Status != "playing" || started.Total != 3 || started.Generation == "" {
		t.Fatalf("start: %+v", started)
	}
	body := fmt.Sprintf(`{"generation":%q}`, started.Generation)
	paused := call("POST", "/pause", body)
	if paused.Status != "paused" {
		t.Fatalf("pause: %+v", paused)
	}
	time.Sleep(80 * time.Millisecond)
	if current := call("GET", "", ""); current.Inflow != paused.Inflow {
		t.Fatal("paused replay advanced")
	}
	// New imports and changed analysis results are excluded from this round.
	addWorkflowComments(t, db, dataset, "下一轮的新评论")
	if err := db.Model(&rows[0]).Update("sentiment", "pos").Error; err != nil {
		t.Fatal(err)
	}
	call("POST", "/speed", fmt.Sprintf(`{"generation":%q,"speed":20}`, started.Generation))
	call("POST", "/resume", body)
	var complete replayTestState
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		complete = call("GET", "", "")
		if complete.Status == "completed" {
			break
		}
		time.Sleep(30 * time.Millisecond)
	}
	if complete.Status != "completed" || complete.Inflow != 3 || complete.WindowAnalyzed != 2 || complete.WindowNegRate == nil || *complete.WindowNegRate != 50 || complete.AlertCount == 0 {
		t.Fatalf("completed snapshot: %+v", complete)
	}
	if w := requestJSON(s, "POST", path+"/start", `{"speed":5}`); w.Code != 409 {
		t.Fatalf("start must not silently replace completed round: %d", w.Code)
	}
	other := s
	other.Simulator = &Simulator{DB: db}
	w := requestJSON(other, "GET", path, "")
	var restored replayTestState
	_ = json.Unmarshal(w.Body.Bytes(), &restored)
	if w.Code != 200 || restored.Inflow != 3 || restored.Status != "completed" || restored.AlertCount != complete.AlertCount {
		t.Fatalf("restored: %s", w.Body.String())
	}
	call("POST", "/dismiss", fmt.Sprintf(`{"generation":%q,"alertId":%q}`, complete.Generation, complete.Alerts[0]["id"]))
	if current := call("GET", "", ""); current.AlertCount != complete.AlertCount {
		t.Fatal("dismissing a card changed cumulative count")
	}
	// Replay starts a new generation and resets all counters before its first tick.
	replayed := call("POST", "/replay", fmt.Sprintf(`{"generation":%q,"speed":1}`, complete.Generation))
	if replayed.Generation == complete.Generation || replayed.Inflow != 0 || replayed.AlertCount != 0 || replayed.WindowNegRate != nil || replayed.Total != 4 {
		t.Fatalf("replay: %+v", replayed)
	}
	if w := requestJSON(s, "POST", path+"/pause", body); w.Code != 409 {
		t.Fatalf("old generation changed new round: %d", w.Code)
	}
	body = fmt.Sprintf(`{"generation":%q}`, replayed.Generation)
	call("POST", "/pause", body)
	// Two tabs confirming the same generation must replace it only once.
	var group sync.WaitGroup
	statuses := make(chan int, 2)
	for i := 0; i < 2; i++ {
		group.Add(1)
		go func() { defer group.Done(); statuses <- requestJSON(s, "POST", path+"/replay", body).Code }()
	}
	group.Wait()
	close(statuses)
	counts := map[int]int{}
	for status := range statuses {
		counts[status]++
	}
	if counts[200] != 1 || counts[409] != 1 {
		t.Fatalf("concurrent replay: %+v", counts)
	}
	latest := call("GET", "", "")
	call("POST", "/pause", fmt.Sprintf(`{"generation":%q}`, latest.Generation))
	var alerts int64
	if err := db.Model(&data.Alert{}).Where("datasetId = ?", dataset).Count(&alerts).Error; err != nil || alerts != 0 {
		t.Fatal("replay wrote formal alerts")
	}
}

func TestReplayAccountsRestartAndRevocationMySQL(t *testing.T) {
	db := workflowTestDB(t)
	s, dataset := workflowFixture(t, db)
	addWorkflowComments(t, db, dataset, "保留的评论一", "保留的评论二")
	s.AuthEnabled = true
	s.Simulator = &Simulator{DB: db}
	users := make([]data.User, 2)
	tokens := make([]string, 2)
	for i := range users {
		users[i] = data.User{Username: fmt.Sprintf("replay-%d-%d", time.Now().UnixNano(), i), DisplayName: "回放测试", Role: "member", Active: true, PasswordHash: "unused-session-fixture"}
		if err := db.Create(&users[i]).Error; err != nil {
			t.Fatal(err)
		}
		if err := db.Create(&data.DatasetPermission{UserID: users[i].ID, DatasetID: dataset, Permission: permView}).Error; err != nil {
			t.Fatal(err)
		}
		token, err := auth.CreateSession(context.Background(), db, users[i].ID)
		if err != nil {
			t.Fatal(err)
		}
		tokens[i] = token
	}
	t.Cleanup(func() {
		for _, user := range users {
			db.Where("userId = ?", user.ID).Delete(&data.UserSession{})
			db.Where("userId = ?", user.ID).Delete(&data.DatasetPermission{})
			db.Delete(&user)
		}
	})
	path := "/api/datasets/" + dataset + "/simulate"
	router := s.Router()
	call := func(user int, method, suffix, body string, csrf bool) *httptest.ResponseRecorder {
		request := httptest.NewRequest(method, path+suffix, strings.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
		request.AddCookie(&http.Cookie{Name: auth.CookieName, Value: tokens[user]})
		if csrf {
			request.Header.Set("X-CSRF-Token", auth.CSRFToken(tokens[user]))
		}
		response := httptest.NewRecorder()
		router.ServeHTTP(response, request)
		return response
	}
	if response := call(0, "POST", "/start", `{"speed":1}`, false); response.Code != 403 {
		t.Fatal("missing CSRF accepted")
	}
	started := call(0, "POST", "/start", `{"speed":1}`, true)
	var first replayTestState
	_ = json.Unmarshal(started.Body.Bytes(), &first)
	if started.Code != 200 || first.Generation == "" {
		t.Fatal(started.Body.String())
	}
	if response := call(1, "GET", "", "", false); response.Code != 200 || !strings.Contains(response.Body.String(), `"status":"idle"`) {
		t.Fatalf("account leaked: %s", response.Body.String())
	}
	if response := call(1, "POST", "/pause", fmt.Sprintf(`{"generation":%q,"userId":%d}`, first.Generation, users[0].ID), true); response.Code != 409 {
		t.Fatalf("forged actor affected another account: %s", response.Body.String())
	}
	// Model a process disappearing after committing progress. State reads recover
	// the same snapshot as paused once the previous owner's lease expires.
	var row data.ReplaySession
	if err := db.Where("datasetId = ? AND userId = ?", dataset, users[0].ID).First(&row).Error; err != nil {
		t.Fatal(err)
	}
	oldOwner := row.Owner
	if err := db.Model(&row).Updates(map[string]any{"owner": "lost-process", "leaseUntil": time.Now().UTC().Add(-time.Minute)}).Error; err != nil {
		t.Fatal(err)
	}
	restored := call(0, "GET", "", "", false)
	var paused replayTestState
	_ = json.Unmarshal(restored.Body.Bytes(), &paused)
	if restored.Code != 200 || paused.Status != "paused" || paused.Generation != first.Generation || paused.Total != 2 {
		t.Fatalf("restart lost state: %s", restored.Body.String())
	}
	if _, active, err := s.Simulator.tick(context.Background(), row.ID, row.Generation, oldOwner, true); err != nil || active {
		t.Fatal("old process still owns replay")
	}
	body := fmt.Sprintf(`{"generation":%q}`, first.Generation)
	if response := call(0, "POST", "/resume", body, true); response.Code != 200 {
		t.Fatal(response.Body.String())
	}
	if err := db.First(&row, row.ID).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Where("userId = ? AND datasetId = ?", users[0].ID, dataset).Delete(&data.DatasetPermission{}).Error; err != nil {
		t.Fatal(err)
	}
	if response := call(0, "GET", "", "", false); response.Code != 403 {
		t.Fatal("revoked account still read snapshots")
	}
	if _, active, err := s.Simulator.tick(context.Background(), row.ID, row.Generation, row.Owner, true); err != nil || active {
		t.Fatalf("revoked owner advanced: %v %v", active, err)
	}
	if err := db.First(&row, row.ID).Error; err != nil || row.Status != "paused" {
		t.Fatalf("revoked run not paused: %+v %v", row, err)
	}
}

func TestReplayEmptyAndSpeedValidationMySQL(t *testing.T) {
	db := workflowTestDB(t)
	s, dataset := workflowFixture(t, db)
	s.Simulator = &Simulator{DB: db}
	path := "/api/datasets/" + dataset + "/simulate"
	for _, body := range []string{`{"speed":0}`, `{"speed":21}`, `{"speed":null}`, `{"speed":"NaN"}`, `{"speed":"invalid"}`, `{`} {
		if response := requestJSON(s, "POST", path+"/start", body); response.Code != 400 {
			t.Fatalf("invalid speed accepted: %s %d", body, response.Code)
		}
	}
	if response := requestJSON(s, "POST", path+"/start", `{"speed":5}`); response.Code != 400 {
		t.Fatalf("empty replay: %d %s", response.Code, response.Body.String())
	}
	if response := requestJSON(s, "GET", path, ""); response.Code != 200 || !strings.Contains(response.Body.String(), `"status":"idle"`) {
		t.Fatal("empty start left a running round")
	}
}

func TestReplayAlertResultsIndependentOfSpeedMySQL(t *testing.T) {
	db := workflowTestDB(t)
	s, dataset := workflowFixture(t, db)
	s.Simulator = &Simulator{DB: db}
	rows := make([]data.Comment, 26)
	for i := range rows {
		kind := "pos"
		if i%3 == 0 || i > 14 {
			kind = "neg"
		}
		rows[i] = data.Comment{DatasetID: dataset, Content: "物流反馈", Timestamp: time.Date(2026, 1, 1, 0, 0, i, 0, time.UTC), Analyzed: i != 5, Sentiment: kind}
	}
	if err := db.Create(&rows).Error; err != nil {
		t.Fatal(err)
	}
	rules := []data.AlertRule{{DatasetID: dataset, Type: "keyword", Keyword: "物流", Enabled: true}, {DatasetID: dataset, Type: "volume", WindowMin: 10, Threshold: 5, Enabled: true}, {DatasetID: dataset, Type: "negativity", Threshold: 40, Enabled: true}}
	if err := db.Create(&rules).Error; err != nil {
		t.Fatal(err)
	}
	path := "/api/datasets/" + dataset + "/simulate"
	var previous replayTestState
	var previousState replayState
	for i, speed := range []int{1, 20} {
		action := "start"
		if i > 0 {
			action = "replay"
		}
		response := requestJSON(s, "POST", path+"/"+action, fmt.Sprintf(`{"speed":%d,"generation":%q}`, speed, previous.Generation))
		var current replayTestState
		_ = json.Unmarshal(response.Body.Bytes(), &current)
		if response.Code != 200 {
			t.Fatal(response.Body.String())
		}
		body := fmt.Sprintf(`{"generation":%q}`, current.Generation)
		if response := requestJSON(s, "POST", path+"/pause", body); response.Code != 200 {
			t.Fatal(response.Body.String())
		}
		var row data.ReplaySession
		if err := db.Where("datasetId = ?", dataset).First(&row).Error; err != nil {
			t.Fatal(err)
		}
		owner := fmt.Sprintf("manual-clock-%d", speed)
		if err := db.Model(&row).Updates(map[string]any{"owner": owner, "status": "playing", "leaseUntil": time.Now().Add(time.Minute)}).Error; err != nil {
			t.Fatal(err)
		}
		for j := 0; j < len(rows); j++ {
			if _, _, err := s.Simulator.tick(context.Background(), row.ID, row.Generation, owner, false); err != nil {
				t.Fatal(err)
			}
		}
		response = requestJSON(s, "GET", path, "")
		_ = json.Unmarshal(response.Body.Bytes(), &current)
		if err := db.First(&row, row.ID).Error; err != nil {
			t.Fatal(err)
		}
		var state replayState
		if err := json.Unmarshal([]byte(row.State), &state); err != nil {
			t.Fatal(err)
		}
		if current.Status != "completed" || current.AlertCount < 2 || current.Inflow != len(rows) {
			t.Fatalf("incomplete replay: %+v", current)
		}
		if i > 0 {
			if current.AlertCount != previous.AlertCount || len(state.Alerts) != len(previousState.Alerts) {
				t.Fatal("speed changed alert count")
			}
			for index, alert := range state.Alerts {
				old := previousState.Alerts[index]
				if alert.Message != old.Message || alert.Type != old.Type || !alert.TriggeredAt.Equal(old.TriggeredAt) {
					t.Fatal("speed changed simulated alerts")
				}
			}
		}
		previous = current
		previousState = state
	}
	var count int64
	if err := db.Model(&data.Alert{}).Where("datasetId = ?", dataset).Count(&count).Error; err != nil || count != 0 {
		t.Fatal("simulated alerts leaked to formal alert center")
	}
}

func TestReplayCannotCreateSnapshotDuringDatasetDeletionMySQL(t *testing.T) {
	db := workflowTestDB(t)
	dataset := data.Dataset{Name: "重放删除并发测试", Type: "imported"}
	if err := db.Create(&dataset).Error; err != nil {
		t.Fatal(err)
	}
	id := fmt.Sprint(dataset.ID)
	s := Server{DB: db, Simulator: &Simulator{DB: db}}
	addWorkflowComments(t, db, id, "即将删除的评论")
	t.Cleanup(func() {
		var count int64
		db.Model(&data.Dataset{}).Where("id = ?", dataset.ID).Count(&count)
		if count > 0 {
			requestJSON(s, "DELETE", "/api/datasets/"+id, "")
		}
	})
	tx := db.Begin()
	defer tx.Rollback()
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&dataset, dataset.ID).Error; err != nil {
		t.Fatal(err)
	}
	finished := make(chan *httptest.ResponseRecorder, 1)
	go func() { finished <- requestJSON(s, "POST", "/api/datasets/"+id+"/simulate/start", `{"speed":1}`) }()
	select {
	case response := <-finished:
		t.Fatalf("start bypassed dataset deletion lock: %d %s", response.Code, response.Body.String())
	case <-time.After(120 * time.Millisecond):
	}
	if err := tx.Where("datasetId = ?", id).Delete(&data.Comment{}).Error; err != nil {
		t.Fatal(err)
	}
	if err := tx.Delete(&dataset).Error; err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit().Error; err != nil {
		t.Fatal(err)
	}
	select {
	case response := <-finished:
		if response.Code != 404 {
			t.Fatalf("started a deleted dataset: %d %s", response.Code, response.Body.String())
		}
	case <-time.After(3 * time.Second):
		t.Fatal("start did not recover after deletion")
	}
	var count int64
	if err := db.Model(&data.ReplaySession{}).Where("datasetId = ?", id).Count(&count).Error; err != nil || count != 0 {
		t.Fatalf("orphaned replay snapshot: %d %v", count, err)
	}
}
