package api

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"insightscope/go-backend/internal/auth"
	"insightscope/go-backend/internal/data"
	"insightscope/go-backend/internal/migrations"
)

func TestAccountAndProblemWorkflowMySQL(t *testing.T) {
	dsn := os.Getenv("GO_INTEGRATION_DSN")
	if dsn == "" {
		t.Skip("set GO_INTEGRATION_DSN for isolated MySQL workflow test")
	}
	if !strings.Contains(dsn, "/plfx_go_it?") {
		t.Fatal("integration DSN must target plfx_go_it")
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
	if err := migrations.Apply(context.Background(), sqlDB); err != nil {
		t.Fatal(err)
	}
	hash, err := auth.HashPassword("TestPassword123!")
	if err != nil {
		t.Fatal(err)
	}
	admin := data.User{Username: fmt.Sprintf("admin%d", time.Now().UnixNano()), DisplayName: "测试管理员", PasswordHash: hash, Role: "admin", Active: true}
	if err := db.Create(&admin).Error; err != nil {
		t.Fatal(err)
	}
	var memberID uint64
	defer func() {
		_ = db.Where("userId IN ?", []uint64{admin.ID, memberID}).Delete(&data.UserSession{}).Error
		if memberID != 0 {
			_ = db.Delete(&data.User{}, memberID).Error
		}
		_ = db.Delete(&admin).Error
	}()
	server := Server{DB: db, AuthEnabled: true}
	call := func(method, path, body string, cookie *http.Cookie, csrf string) *httptest.ResponseRecorder {
		request := httptest.NewRequest(method, path, strings.NewReader(body))
		if body != "" {
			request.Header.Set("Content-Type", "application/json")
		}
		if cookie != nil {
			request.AddCookie(cookie)
		}
		if csrf != "" {
			request.Header.Set("X-CSRF-Token", csrf)
		}
		response := httptest.NewRecorder()
		server.Router().ServeHTTP(response, request)
		return response
	}
	login := call(http.MethodPost, "/api/auth/login", fmt.Sprintf(`{"username":%q,"password":"TestPassword123!"}`, admin.Username), nil, "")
	if login.Code != 200 {
		t.Fatalf("admin login: %d %s", login.Code, login.Body.String())
	}
	var adminCookie *http.Cookie
	for _, cookie := range login.Result().Cookies() {
		if cookie.Name == auth.CookieName {
			adminCookie = cookie
		}
	}
	if adminCookie == nil || !adminCookie.HttpOnly {
		t.Fatal("session cookie missing or not HttpOnly")
	}
	adminCSRF := auth.CSRFToken(adminCookie.Value)
	memberName := fmt.Sprintf("member%d", time.Now().UnixNano())
	created := call(http.MethodPost, "/api/users", fmt.Sprintf(`{"username":%q,"displayName":"测试处理人","password":"TestPassword123!","role":"member"}`, memberName), adminCookie, adminCSRF)
	if created.Code != 201 {
		t.Fatalf("create member: %d %s", created.Code, created.Body.String())
	}
	var member data.User
	if err := db.Where("username = ?", memberName).First(&member).Error; err != nil {
		t.Fatal(err)
	}
	memberID = member.ID
	memberLogin := call(http.MethodPost, "/api/auth/login", fmt.Sprintf(`{"username":%q,"password":"TestPassword123!"}`, memberName), nil, "")
	if memberLogin.Code != 200 {
		t.Fatalf("member login: %d %s", memberLogin.Code, memberLogin.Body.String())
	}
	var memberCookie *http.Cookie
	for _, cookie := range memberLogin.Result().Cookies() {
		if cookie.Name == auth.CookieName {
			memberCookie = cookie
		}
	}
	if memberCookie == nil {
		t.Fatal("member session cookie missing")
	}
	memberCSRF := auth.CSRFToken(memberCookie.Value)
	dataset := data.Dataset{Name: fmt.Sprintf("account-it-%d", time.Now().UnixNano()), Platform: "测试", Type: "imported"}
	if err := db.Create(&dataset).Error; err != nil {
		t.Fatal(err)
	}
	datasetID := fmt.Sprint(dataset.ID)
	defer func() {
		_ = db.Where("userId = ?", memberID).Delete(&data.DatasetPermission{}).Error
		response := requestJSON(Server{DB: db}, http.MethodDelete, "/api/datasets/"+datasetID, "")
		if response.Code != 200 {
			t.Errorf("cleanup dataset: %d %s", response.Code, response.Body.String())
		}
	}()
	card := data.ProblemCard{DatasetID: datasetID, Title: "物流问题", Status: "pending", Priority: "medium"}
	if err := db.Create(&card).Error; err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("/api/datasets/%s/problems/%d", datasetID, card.ID)
	if result := call(http.MethodGet, "/api/datasets", "", memberCookie, ""); result.Code != 200 || strings.Contains(result.Body.String(), dataset.Name) {
		t.Fatalf("ungranted dataset visible: %d %s", result.Code, result.Body.String())
	}
	if result := call(http.MethodGet, path, "", memberCookie, ""); result.Code != 403 {
		t.Fatalf("ungranted problem visible: %d %s", result.Code, result.Body.String())
	}
	invalidGrant := fmt.Sprintf(`{"grants":[{"datasetId":%q,"permissions":["manage_problems"]}]}`, datasetID)
	if result := call(http.MethodPut, "/api/users/"+fmt.Sprint(memberID)+"/dataset-permissions", invalidGrant, adminCookie, adminCSRF); result.Code != 400 {
		t.Fatalf("operation without view accepted: %d %s", result.Code, result.Body.String())
	}
	grantBody := fmt.Sprintf(`{"grants":[{"datasetId":%q,"permissions":["view","manage_problems","generate_reports"]}]}`, datasetID)
	if result := call(http.MethodPut, "/api/users/"+fmt.Sprint(memberID)+"/dataset-permissions", grantBody, adminCookie, adminCSRF); result.Code != 204 {
		t.Fatalf("grant: %d %s", result.Code, result.Body.String())
	}
	other := data.Dataset{Name: fmt.Sprintf("private-it-%d", time.Now().UnixNano()), Platform: "测试", Type: "imported"}
	if err := db.Create(&other).Error; err != nil {
		t.Fatal(err)
	}
	defer func() {
		if response := requestJSON(Server{DB: db}, http.MethodDelete, "/api/datasets/"+fmt.Sprint(other.ID), ""); response.Code != 200 {
			t.Errorf("cleanup other dataset: %d %s", response.Code, response.Body.String())
		}
	}()
	visibleAlert := data.Alert{DatasetID: datasetID, Type: "volume", Severity: "warning", Message: "authorized alert", TriggeredAt: time.Now().UTC()}
	privateAlert := data.Alert{DatasetID: fmt.Sprint(other.ID), Type: "volume", Severity: "warning", Message: "private alert", TriggeredAt: time.Now().UTC()}
	if err := db.Create(&visibleAlert).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&privateAlert).Error; err != nil {
		t.Fatal(err)
	}
	if response := call(http.MethodGet, "/api/alerts", "", memberCookie, ""); response.Code != 200 || !strings.Contains(response.Body.String(), "authorized alert") || strings.Contains(response.Body.String(), "private alert") {
		t.Fatalf("global alert scope: %d %s", response.Code, response.Body.String())
	}
	if response := call(http.MethodGet, "/api/alerts/"+fmt.Sprint(privateAlert.ID)+"/context", "", memberCookie, ""); response.Code != 403 {
		t.Fatalf("private alert context: %d %s", response.Code, response.Body.String())
	}
	if response := call(http.MethodPatch, "/api/alerts/"+fmt.Sprint(visibleAlert.ID)+"/ack", "{}", memberCookie, memberCSRF); response.Code != 403 {
		t.Fatalf("ack without alert grant: %d %s", response.Code, response.Body.String())
	}
	if response := call(http.MethodPatch, "/api/datasets/"+datasetID+"/comments/1", `{"sentiment":"neg"}`, memberCookie, memberCSRF); response.Code != 403 {
		t.Fatalf("edit without comment grant: %d %s", response.Code, response.Body.String())
	}
	job := data.ImportJob{PreviewID: fmt.Sprintf("grant-test-%d", time.Now().UnixNano()), DatasetID: datasetID, Status: "succeeded", ErrorMessage: ""}
	if err := db.Create(&job).Error; err != nil {
		t.Fatal(err)
	}
	if response := call(http.MethodGet, "/api/import-jobs/"+fmt.Sprint(job.ID), "", memberCookie, ""); response.Code != 403 {
		t.Fatalf("import job without import grant: %d %s", response.Code, response.Body.String())
	}
	due := time.Now().UTC().Add(24 * time.Hour).Truncate(time.Second)
	update := fmt.Sprintf(`{"title":"物流问题","status":"in_progress","priority":"high","note":"已指派处理","assigneeId":%q,"dueAt":%q}`, fmt.Sprint(memberID), due.Format(time.RFC3339))
	result := call(http.MethodPatch, path, update, memberCookie, memberCSRF)
	if result.Code != 200 {
		t.Fatalf("update problem: %d %s", result.Code, result.Body.String())
	}
	var events []data.ProblemEvent
	if err := db.Where("problemId = ?", card.ID).Find(&events).Error; err != nil || len(events) != 1 || events[0].ActorID == nil || *events[0].ActorID != memberID || !strings.Contains(events[0].Detail, "负责人") {
		t.Fatalf("actor history = %+v, err=%v", events, err)
	}
	noChange := fmt.Sprintf(`{"title":"物流问题","status":"in_progress","priority":"high","note":"","assigneeId":%q,"dueAt":%q}`, fmt.Sprint(memberID), due.Format(time.RFC3339))
	if result := call(http.MethodPatch, path, noChange, memberCookie, memberCSRF); result.Code != 200 {
		t.Fatalf("no-op update: %d %s", result.Code, result.Body.String())
	}
	var eventCount int64
	if err := db.Model(&data.ProblemEvent{}).Where("problemId = ?", card.ID).Count(&eventCount).Error; err != nil || eventCount != 1 {
		t.Fatalf("no-op created event: count=%d err=%v", eventCount, err)
	}
	report := call(http.MethodPost, "/api/datasets/"+datasetID+"/problem-reports", "{}", memberCookie, memberCSRF)
	if report.Code != 201 || !strings.Contains(report.Body.String(), "负责人：测试处理人") || !strings.Contains(report.Body.String(), "最近处理历史") || !strings.Contains(report.Body.String(), "已指派处理") {
		t.Fatalf("report lost processing context: %d %s", report.Code, report.Body.String())
	}
	resolved := fmt.Sprintf(`{"title":"物流问题","status":"resolved","priority":"high","note":"上线修复","assigneeId":%q,"dueAt":%q,"effectiveAt":%q}`, fmt.Sprint(memberID), due.Format(time.RFC3339), time.Now().UTC().Add(-time.Hour).Format(time.RFC3339))
	if result := call(http.MethodPatch, path, resolved, memberCookie, memberCSRF); result.Code != 200 {
		t.Fatalf("resolve problem: %d %s", result.Code, result.Body.String())
	}
	if result := call(http.MethodGet, path+"/trend", "", memberCookie, ""); result.Code != 404 {
		t.Fatalf("removed trend route: %d %s", result.Code, result.Body.String())
	}
	viewGrant := fmt.Sprintf(`{"grants":[{"datasetId":%q,"permissions":["view"]}]}`, datasetID)
	if result := call(http.MethodPut, "/api/users/"+fmt.Sprint(memberID)+"/dataset-permissions", viewGrant, adminCookie, adminCSRF); result.Code != 204 {
		t.Fatalf("view grant: %d %s", result.Code, result.Body.String())
	}
	evalPath := "/api/datasets/" + datasetID + "/classification-runs"
	if result := call(http.MethodGet, evalPath, "", memberCookie, ""); result.Code != 200 {
		t.Fatalf("view-only evaluation: %d %s", result.Code, result.Body.String())
	}
	for _, endpoint := range []string{evalPath, evalPath + "/1/sample", evalPath + "/1/close"} {
		if result := call(http.MethodPost, endpoint, "{}", memberCookie, memberCSRF); result.Code != 403 {
			t.Fatalf("view-only evaluation mutation: %d %s", result.Code, result.Body.String())
		}
	}
	if result := call(http.MethodPatch, evalPath+"/1/predictions/1", `{"acceptPrediction":true}`, memberCookie, memberCSRF); result.Code != 403 {
		t.Fatalf("view-only evaluation review: %d", result.Code)
	}
	if result := call(http.MethodGet, "/api/datasets/"+fmt.Sprint(other.ID)+"/classification-runs", "", memberCookie, ""); result.Code != 403 {
		t.Fatalf("private evaluations: %d", result.Code)
	}
	comparisonPath := path + "/comparison?fromA=2026-01-01&toA=2026-12-31&fromB=2025-01-01&toB=2025-12-31"
	if result := call(http.MethodGet, comparisonPath, "", memberCookie, ""); result.Code != 200 {
		t.Fatalf("view-only comparison: %d %s", result.Code, result.Body.String())
	}
	if result := call(http.MethodGet, "/api/datasets/"+datasetID+"/comments?problemId="+fmt.Sprint(card.ID), "", memberCookie, ""); result.Code != 200 {
		t.Fatalf("view-only feedback: %d %s", result.Code, result.Body.String())
	}
	if result := call(http.MethodPatch, path, resolved, memberCookie, memberCSRF); result.Code != 403 {
		t.Fatalf("view-only write: %d", result.Code)
	}
	if result := call(http.MethodPut, "/api/users/"+fmt.Sprint(memberID)+"/dataset-permissions", `{"grants":[]}`, adminCookie, adminCSRF); result.Code != 204 {
		t.Fatalf("revoke: %d %s", result.Code, result.Body.String())
	}
	if result := call(http.MethodGet, path, "", memberCookie, ""); result.Code != 403 {
		t.Fatalf("revoked problem visible: %d %s", result.Code, result.Body.String())
	}
	if result := call(http.MethodGet, comparisonPath, "", memberCookie, ""); result.Code != 403 {
		t.Fatalf("revoked comparison: %d", result.Code)
	}
	deactivate := call(http.MethodPatch, "/api/users/"+fmt.Sprint(memberID), `{"displayName":"测试处理人","active":false}`, adminCookie, adminCSRF)
	if deactivate.Code != 200 {
		t.Fatalf("deactivate member: %d %s", deactivate.Code, deactivate.Body.String())
	}
	if result := call(http.MethodGet, "/api/auth/me", "", memberCookie, ""); result.Code != 401 {
		t.Fatalf("deactivated member still authorized: %d", result.Code)
	}
}
