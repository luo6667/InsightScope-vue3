package api

import (
	"fmt"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"insightscope/go-backend/internal/auth"
	"insightscope/go-backend/internal/data"
)

func TestDeleteMemberMySQL(t *testing.T) {
	db := workflowTestDB(t)
	_, datasetID := workflowFixture(t, db)
	hash, err := auth.HashPassword("TestPassword123!")
	if err != nil {
		t.Fatal(err)
	}
	admin := data.User{Username: fmt.Sprintf("delete-admin-%d", time.Now().UnixNano()), DisplayName: "管理员", Role: "admin", Active: true, PasswordHash: hash}
	member := data.User{Username: fmt.Sprintf("delete-member-%d", time.Now().UnixNano()), DisplayName: "待删除成员", Role: "member", Active: true, PasswordHash: hash}
	for _, user := range []*data.User{&admin, &member} {
		if err := db.Create(user).Error; err != nil {
			t.Fatal(err)
		}
	}
	userIDs := []uint64{admin.ID, member.ID}
	replay := data.ReplaySession{DatasetID: datasetID, UserID: member.ID, Status: "paused", State: "{}", Rules: "[]"}
	if err := db.Create(&replay).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&data.ReplayItem{SessionID: replay.ID, Ordinal: 1, Timestamp: time.Now().UTC(), Payload: "{}"}).Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		db.Where("userId IN ?", userIDs).Delete(&data.UserSession{})
		db.Where("userId IN ?", userIDs).Delete(&data.DatasetPermission{})
		db.Where("id IN ?", userIDs).Delete(&data.User{})
	})
	disconnected := uint64(0)
	s := Server{DB: db, AuthEnabled: true, DisconnectUser: func(id uint64) { disconnected = id }}
	router := s.Router()
	login := func(user data.User) (string, string) {
		t.Helper()
		w := httptest.NewRecorder()
		r := httptest.NewRequest("POST", "/api/auth/login", strings.NewReader(fmt.Sprintf(`{"username":%q,"password":"TestPassword123!"}`, user.Username)))
		r.Header.Set("Content-Type", "application/json")
		router.ServeHTTP(w, r)
		if w.Code != 200 {
			t.Fatalf("login: %d %s", w.Code, w.Body.String())
		}
		for _, cookie := range w.Result().Cookies() {
			if cookie.Name == auth.CookieName {
				return cookie.Value, auth.CSRFToken(cookie.Value)
			}
		}
		t.Fatal("missing session")
		return "", ""
	}
	adminToken, adminCSRF := login(admin)
	memberToken, memberCSRF := login(member)
	call := func(method, path, token, csrf string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(method, path, nil)
		if token != "" {
			r.Header.Set("Cookie", auth.CookieName+"="+token)
		}
		if csrf != "" {
			r.Header.Set("X-CSRF-Token", csrf)
		}
		router.ServeHTTP(w, r)
		return w
	}
	path := fmt.Sprintf("/api/users/%d", member.ID)
	for _, check := range []struct {
		path, token, csrf string
		want              int
	}{
		{path, "", "", 401}, {path, memberToken, memberCSRF, 403}, {path, adminToken, "", 403},
		{fmt.Sprintf("/api/users/%d", admin.ID), adminToken, adminCSRF, 400},
		{"/api/users/invalid", adminToken, adminCSRF, 400},
	} {
		if w := call("DELETE", check.path, check.token, check.csrf); w.Code != check.want {
			t.Fatalf("delete guard: %d want %d: %s", w.Code, check.want, w.Body.String())
		}
	}
	card := data.ProblemCard{DatasetID: datasetID, Title: "原问题", Kind: "problem", Status: "in_progress", Priority: "medium", AssigneeID: &member.ID}
	if err := db.Create(&card).Error; err != nil {
		t.Fatal(err)
	}
	event := data.ProblemEvent{ProblemID: card.ID, Kind: "update", Detail: "原处理记录", ActorID: &member.ID}
	if err := db.Create(&event).Error; err != nil {
		t.Fatal(err)
	}
	grant := data.DatasetPermission{UserID: member.ID, DatasetID: datasetID, Permission: "view"}
	if err := db.Create(&grant).Error; err != nil {
		t.Fatal(err)
	}
	if w := call("DELETE", path, adminToken, adminCSRF); w.Code != 204 {
		t.Fatalf("delete: %d %s", w.Code, w.Body.String())
	}
	for _, check := range []struct {
		model any
		where string
		id    uint64
	}{
		{&data.User{}, "id = ?", member.ID}, {&data.UserSession{}, "userId = ?", member.ID}, {&data.DatasetPermission{}, "userId = ?", member.ID},
		{&data.ReplaySession{}, "userId = ?", member.ID}, {&data.ReplayItem{}, "sessionId = ?", replay.ID},
	} {
		var count int64
		if err := db.Model(check.model).Where(check.where, check.id).Count(&count).Error; err != nil || count != 0 {
			t.Fatalf("account resource remains: %T %d %v", check.model, count, err)
		}
	}
	if err := db.First(&card, card.ID).Error; err != nil || card.AssigneeID != nil || card.Status != "in_progress" {
		t.Fatalf("card changed: %+v %v", card, err)
	}
	var original data.ProblemEvent
	if err := db.First(&original, event.ID).Error; err != nil || original.Detail != event.Detail || original.ActorID == nil || *original.ActorID != member.ID {
		t.Fatalf("history lost: %+v %v", original, err)
	}
	if disconnected != member.ID {
		t.Fatal("realtime session not disconnected")
	}
	if w := call("GET", "/api/auth/me", memberToken, ""); w.Code != 401 {
		t.Fatalf("deleted session still valid: %d", w.Code)
	}
	if w := call("DELETE", path, adminToken, adminCSRF); w.Code != 404 {
		t.Fatalf("repeat delete: %d", w.Code)
	}
	t.Run("administrators cannot both delete each other", func(t *testing.T) {
		pair := []data.User{
			{Username: fmt.Sprintf("pair-a-%d", time.Now().UnixNano()), DisplayName: "管理员甲", Role: "admin", Active: true, PasswordHash: hash},
			{Username: fmt.Sprintf("pair-b-%d", time.Now().UnixNano()), DisplayName: "管理员乙", Role: "admin", Active: true, PasswordHash: hash},
		}
		for i := range pair {
			if err := db.Create(&pair[i]).Error; err != nil {
				t.Fatal(err)
			}
			userIDs = append(userIDs, pair[i].ID)
		}
		aToken, aCSRF := login(pair[0])
		bToken, bCSRF := login(pair[1])
		var group sync.WaitGroup
		codes := make(chan int, 2)
		group.Go(func() { codes <- call("DELETE", fmt.Sprintf("/api/users/%d", pair[1].ID), aToken, aCSRF).Code })
		group.Go(func() { codes <- call("DELETE", fmt.Sprintf("/api/users/%d", pair[0].ID), bToken, bCSRF).Code })
		group.Wait()
		close(codes)
		succeeded := 0
		for code := range codes {
			if code == 204 {
				succeeded++
			} else if code != 401 && code != 403 {
				t.Errorf("unexpected concurrent deletion: %d", code)
			}
		}
		if succeeded != 1 {
			t.Fatalf("expected one deletion, got %d", succeeded)
		}
	})
}
