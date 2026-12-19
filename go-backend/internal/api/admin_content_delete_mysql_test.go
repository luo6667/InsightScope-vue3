package api

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"insightscope/go-backend/internal/auth"
	"insightscope/go-backend/internal/data"
	"insightscope/go-backend/internal/wiki"
)

func TestAdminContentDeletionMySQL(t *testing.T) {
	db := workflowTestDB(t)
	s, dataset := workflowFixture(t, db)
	_, other := workflowFixture(t, db)
	s.AuthEnabled = true
	router := s.Router()
	create := func(row any) {
		t.Helper()
		if err := db.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}

	sessions := map[string]string{}
	for _, role := range []string{"admin", "member"} {
		user := data.User{Username: "content-delete-" + role + "-" + dataset, Role: role, Active: true}
		create(&user)
		t.Cleanup(func() {
			db.Where("userId = ?", user.ID).Delete(&data.DatasetPermission{})
			db.Where("userId = ?", user.ID).Delete(&data.UserSession{})
			db.Delete(&user)
		})
		if role == "member" {
			for _, permission := range []string{permView, permProblems, permReports} {
				create(&data.DatasetPermission{UserID: user.ID, DatasetID: dataset, Permission: permission})
			}
		}
		token, err := auth.CreateSession(context.Background(), db, user.ID)
		if err != nil {
			t.Fatal(err)
		}
		sessions[role] = token
	}
	checkDelete := func(role, path string, want int) {
		t.Helper()
		token := sessions[role]
		request := httptest.NewRequest(http.MethodDelete, path, nil)
		request.AddCookie(&http.Cookie{Name: auth.CookieName, Value: token})
		request.Header.Set("X-CSRF-Token", auth.CSRFToken(token))
		response := httptest.NewRecorder()
		router.ServeHTTP(response, request)
		if response.Code != want {
			t.Fatalf("DELETE %s as %s returned %d, want %d: %s", path, role, response.Code, want, response.Body)
		}
	}
	checkCount := func(row any, want int64, where string, args ...any) {
		t.Helper()
		var count int64
		if err := db.Model(row).Where(where, args...).Count(&count).Error; err != nil || count != want {
			t.Fatalf("count of %T = %d, want %d: %v", row, count, want, err)
		}
	}

	card := data.ProblemCard{DatasetID: dataset, Kind: "problem", Status: "resolved", Title: "Source card"}
	otherCard := data.ProblemCard{DatasetID: dataset, Kind: "problem", Status: "resolved", Title: "Linked card"}
	create(&card)
	create(&otherCard)
	page, err := wiki.DraftForCard(db, card, nil)
	if err != nil {
		t.Fatal(err)
	}
	linked, err := wiki.DraftForCard(db, otherCard, nil)
	if err != nil {
		t.Fatal(err)
	}
	create(&data.WikiLink{FromPageID: linked.ID, ToPageID: page.ID, LinkType: "manual"})
	weekly := data.DatasetReport{DatasetID: dataset, SourceKey: "delete-test", Metrics: "{}", Content: "Weekly report"}
	processing := data.ProblemReport{DatasetID: dataset, Metrics: "{}", ReferencesJSON: "[]", Content: "Processing report"}
	create(&weekly)
	create(&processing)
	job := data.WorkflowJob{DatasetID: dataset, Status: "completed", Stage: "done", ReportID: &weekly.ID}
	create(&job)

	pagePath := fmt.Sprintf("/api/wiki/pages/%d", page.ID)
	weeklyPath := fmt.Sprintf("/api/datasets/%s/reports/%d", dataset, weekly.ID)
	processingPath := fmt.Sprintf("/api/datasets/%s/problem-reports/%d", dataset, processing.ID)
	for _, path := range []string{pagePath, weeklyPath, processingPath} {
		checkDelete("member", path, http.StatusForbidden)
	}
	checkDelete("admin", fmt.Sprintf("/api/datasets/%s/reports/%d", other, weekly.ID), http.StatusNotFound)
	checkDelete("admin", fmt.Sprintf("/api/datasets/%s/problem-reports/%d", other, processing.ID), http.StatusNotFound)
	checkDelete("admin", pagePath, http.StatusNoContent)
	checkDelete("admin", pagePath, http.StatusNotFound)
	checkDelete("admin", processingPath, http.StatusOK)
	checkDelete("admin", weeklyPath, http.StatusOK)

	checkCount(&data.WikiPage{}, 0, "id = ?", page.ID)
	checkCount(&data.WikiPage{}, 1, "id = ?", linked.ID)
	checkCount(&data.WikiLink{}, 0, "from_page_id = ? OR to_page_id = ?", page.ID, page.ID)
	checkCount(&data.WikiTimelineEvent{}, 0, "page_id = ?", page.ID)
	checkCount(&data.ProblemCard{}, 1, "id = ?", card.ID)
	checkCount(&data.ProblemReport{}, 0, "id = ?", processing.ID)
	checkCount(&data.DatasetReport{}, 0, "id = ?", weekly.ID)
	checkCount(&data.WorkflowJob{}, 1, "id = ? AND status = 'completed' AND reportId IS NULL", job.ID)
}
