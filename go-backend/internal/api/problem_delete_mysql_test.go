package api

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"insightscope/go-backend/internal/auth"
	"insightscope/go-backend/internal/data"
	"insightscope/go-backend/internal/wiki"
)

func TestDeleteProblemMySQL(t *testing.T) {
	db := workflowTestDB(t)
	server, dataset := workflowFixture(t, db)
	_, other := workflowFixture(t, db)
	server.AuthEnabled = true
	router := server.Router()
	sessions := map[string]string{}
	for _, role := range []string{"admin", "member"} {
		user := data.User{Username: "delete-" + role + "-" + dataset, Role: role, Active: true}
		if err := db.Create(&user).Error; err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			db.Where("userId = ?", user.ID).Delete(&data.DatasetPermission{})
			db.Where("userId = ?", user.ID).Delete(&data.UserSession{})
			db.Delete(&user)
		})
		if role == "member" {
			grants := []data.DatasetPermission{
				{UserID: user.ID, DatasetID: dataset, Permission: permView},
				{UserID: user.ID, DatasetID: dataset, Permission: permProblems},
			}
			if err := db.Create(&grants).Error; err != nil {
				t.Fatal(err)
			}
		}
		token, err := auth.CreateSession(context.Background(), db, user.ID)
		if err != nil {
			t.Fatal(err)
		}
		sessions[role] = token
	}
	checkDelete := func(role, scope string, id uint64, want int) {
		t.Helper()
		req := httptest.NewRequest(http.MethodDelete, fmt.Sprintf("/api/datasets/%s/problems/%d", scope, id), nil)
		token := sessions[role]
		req.AddCookie(&http.Cookie{Name: auth.CookieName, Value: token})
		req.Header.Set("X-CSRF-Token", auth.CSRFToken(token))
		out := httptest.NewRecorder()
		router.ServeHTTP(out, req)
		if out.Code != want {
			t.Fatalf("DELETE as %s: got %d want %d: %s", role, out.Code, want, out.Body)
		}
	}
	cards := []data.ProblemCard{
		{Title: "普通问题", DatasetID: dataset, Kind: "problem", Status: "pending"},
		{Title: "保留知识页", DatasetID: dataset, Kind: "problem", Status: "resolved"},
		{Title: "保留报告引用", DatasetID: dataset, Kind: "problem", Status: "pending"},
	}
	if err := db.Create(&cards).Error; err != nil {
		t.Fatal(err)
	}
	comment := addWorkflowComments(t, db, dataset, "原始评论保留")[0]
	if err := db.Model(&comment).Updates(map[string]any{"analyzed": true, "sentiment": "neg"}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&data.ProblemCommentLink{
		ProblemID: cards[0].ID, CommentID: comment.ID, AssignedAt: time.Now().UTC(), Source: "manual",
	}).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := wiki.DraftForCard(db, cards[1], nil); err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&data.ProblemReport{DatasetID: dataset, Metrics: "{}", ReferencesJSON: fmt.Sprintf(`[{"problemId":"%d"}]`, cards[2].ID)}).Error; err != nil {
		t.Fatal(err)
	}
	checkDelete("member", dataset, cards[0].ID, 403)
	checkDelete("admin", other, cards[0].ID, 404)
	checkDelete("admin", dataset, cards[1].ID, 409)
	checkDelete("admin", dataset, cards[2].ID, 409)
	checkDelete("admin", dataset, cards[0].ID, 204)
	checkDelete("admin", dataset, cards[0].ID, 404)
	var unassigned int64
	if err := db.Model(&data.Comment{}).Where("id = ? AND analyzed = 1 AND sentiment = 'neg' AND NOT EXISTS (SELECT 1 FROM problem_comment_links WHERE commentId = comments.id)", comment.ID).Count(&unassigned).Error; err != nil || unassigned != 1 {
		t.Fatalf("comment or analysis was lost: %d, %v", unassigned, err)
	}
}
