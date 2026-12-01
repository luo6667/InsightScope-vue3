package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"
	"insightscope/go-backend/internal/auth"
)

func TestAccountSessionRequiresCSRFForWrites(t *testing.T) {
	gin.SetMode(gin.TestMode)
	server, mock := writeTestServer(t)
	server.AuthEnabled = true
	var disconnected uint64
	server.DisconnectUser = func(id uint64) { disconnected = id }
	unauthorized := httptest.NewRecorder()
	server.Router().ServeHTTP(unauthorized, httptest.NewRequest(http.MethodGet, "/api/datasets", nil))
	if unauthorized.Code != 401 {
		t.Fatalf("without session: %d", unauthorized.Code)
	}

	mock.ExpectBegin()
	mock.ExpectExec("INSERT INTO `user_sessions`").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	raw, err := auth.CreateSession(context.Background(), server.DB, 7)
	if err != nil {
		t.Fatal(err)
	}
	mock.ExpectQuery("SELECT count\\(\\*\\) FROM `users`").WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
	mock.ExpectQuery("SELECT .* FROM `user_sessions`").WillReturnRows(sqlmock.NewRows([]string{"tokenHash", "userId", "expiresAt", "createdAt"}).AddRow("stored", 7, time.Now().Add(time.Hour), time.Now()))
	mock.ExpectQuery("SELECT .* FROM `users`").WillReturnRows(sqlmock.NewRows([]string{"id", "username", "displayName", "role", "active"}).AddRow(7, "operator", "处理人", "member", true))
	statusRequest := httptest.NewRequest(http.MethodGet, "/api/auth/status", nil)
	statusRequest.AddCookie(&http.Cookie{Name: auth.CookieName, Value: raw})
	status := httptest.NewRecorder()
	server.Router().ServeHTTP(status, statusRequest)
	if status.Code != 200 || !strings.Contains(status.Body.String(), `"csrfToken"`) || !strings.Contains(status.Body.String(), `"username":"operator"`) {
		t.Fatalf("session status: %d %s", status.Code, status.Body.String())
	}

	authenticatedRequest := func(method, path, csrf string, logout bool) *httptest.ResponseRecorder {
		mock.ExpectQuery("SELECT .* FROM `user_sessions`").WillReturnRows(sqlmock.NewRows([]string{"tokenHash", "userId", "expiresAt", "createdAt"}).AddRow("stored", 7, time.Now().Add(time.Hour), time.Now()))
		mock.ExpectQuery("SELECT .* FROM `users`").WillReturnRows(sqlmock.NewRows([]string{"id", "username", "displayName", "role", "active"}).AddRow(7, "operator", "处理人", "member", true))
		if logout {
			mock.ExpectBegin()
			mock.ExpectExec("DELETE FROM `user_sessions`").WillReturnResult(sqlmock.NewResult(0, 1))
			mock.ExpectCommit()
		}
		request := httptest.NewRequest(method, path, nil)
		request.AddCookie(&http.Cookie{Name: auth.CookieName, Value: raw})
		if csrf != "" {
			request.Header.Set("X-CSRF-Token", csrf)
		}
		response := httptest.NewRecorder()
		server.Router().ServeHTTP(response, request)
		return response
	}
	if got := authenticatedRequest(http.MethodGet, "/api/auth/me", "", false); got.Code != 200 {
		t.Fatalf("me: %d %s", got.Code, got.Body.String())
	}
	if got := authenticatedRequest(http.MethodPost, "/api/auth/logout", "", false); got.Code != 403 {
		t.Fatalf("missing CSRF: %d %s", got.Code, got.Body.String())
	}
	if got := authenticatedRequest(http.MethodPost, "/api/auth/logout", auth.CSRFToken(raw), true); got.Code != 204 {
		t.Fatalf("logout: %d %s", got.Code, got.Body.String())
	}
	if disconnected != 7 {
		t.Fatalf("logout disconnected user %d, want 7", disconnected)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
