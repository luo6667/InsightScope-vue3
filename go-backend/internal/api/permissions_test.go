package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"
	"insightscope/go-backend/internal/data"
)

func TestReplayAdminRestrictionHasAccurateMessage(t *testing.T) {
	for _, role := range []string{"admin", "member"} {
		for _, action := range []string{"start", "stop", "speed"} {
			t.Run(role+"_"+action, func(t *testing.T) {
				server, mock := writeTestServer(t)
				server.AuthEnabled = true
				r := gin.New()
				r.Use(func(c *gin.Context) { c.Set(currentUserKey, data.User{ID: 17, Role: role}) }, server.authorizeDatasetRoute)
				r.POST("/api/datasets/:id/simulate/"+action, func(c *gin.Context) { c.Status(204) })
				w := httptest.NewRecorder()
				r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/datasets/9/simulate/"+action, nil))
				if role == "admin" && w.Code != 204 {
					t.Fatalf("admin status=%d body=%s", w.Code, w.Body.String())
				}
				if role == "member" && (w.Code != 403 || !strings.Contains(w.Body.String(), "此操作仅管理员可执行") || strings.Contains(w.Body.String(), "管理账号")) {
					t.Fatalf("member status=%d body=%s", w.Code, w.Body.String())
				}
				if err := mock.ExpectationsWereMet(); err != nil {
					t.Fatal(err)
				}
			})
		}
	}
}

func TestDatasetPermissionRouteMatrix(t *testing.T) {
	gin.SetMode(gin.TestMode)
	cases := []struct{ name, method, route, permission string }{
		{"view", http.MethodGet, "/api/datasets/:id", permView},
		{"edit", http.MethodPatch, "/api/datasets/:id/comments/:cid", permEdit},
		{"problems", http.MethodPatch, "/api/datasets/:id/problems/:problemId", permProblems},
		{"suggestions", http.MethodPost, "/api/datasets/:id/problems/suggestions/confirm", permProblems},
		{"batch", http.MethodPost, "/api/datasets/:id/problems/:problemId/comments/batch", permProblems},
		{"import", http.MethodPost, "/api/datasets/:id/import-batches", permImport},
		{"analysis", http.MethodPost, "/api/datasets/:id/analysis", permAnalysis},
		{"reports", http.MethodPost, "/api/datasets/:id/reports", permReports},
	}
	for _, tc := range cases {
		t.Run(tc.name+"_denied", func(t *testing.T) {
			server, mock := writeTestServer(t)
			server.AuthEnabled = true
			mock.ExpectQuery("SELECT count\\(\\*\\) FROM `dataset_permissions`").WithArgs(uint64(17), "9", permView).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
			r := gin.New()
			r.Use(func(c *gin.Context) { c.Set(currentUserKey, data.User{ID: 17, Role: "member"}) }, server.authorizeDatasetRoute)
			r.Handle(tc.method, tc.route, func(c *gin.Context) { c.Status(204) })
			w := httptest.NewRecorder()
			r.ServeHTTP(w, httptest.NewRequest(tc.method, "/api/datasets/9"+testRouteSuffix(tc.route), nil))
			if w.Code != 403 {
				t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
		t.Run(tc.name+"_allowed", func(t *testing.T) {
			server, mock := writeTestServer(t)
			server.AuthEnabled = true
			mock.ExpectQuery("SELECT count\\(\\*\\) FROM `dataset_permissions`").WithArgs(uint64(17), "9", permView).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
			if tc.permission != permView {
				mock.ExpectQuery("SELECT count\\(\\*\\) FROM `dataset_permissions`").WithArgs(uint64(17), "9", tc.permission).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
			}
			r := gin.New()
			r.Use(func(c *gin.Context) { c.Set(currentUserKey, data.User{ID: 17, Role: "member"}) }, server.authorizeDatasetRoute)
			r.Handle(tc.method, tc.route, func(c *gin.Context) { c.Status(204) })
			w := httptest.NewRecorder()
			r.ServeHTTP(w, httptest.NewRequest(tc.method, "/api/datasets/9"+testRouteSuffix(tc.route), nil))
			if w.Code != 204 {
				t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func testRouteSuffix(route string) string {
	switch route {
	case "/api/datasets/:id/comments/:cid":
		return "/comments/1"
	case "/api/datasets/:id/problems/:problemId":
		return "/problems/1"
	case "/api/datasets/:id/problems/suggestions/confirm":
		return "/problems/suggestions/confirm"
	case "/api/datasets/:id/problems/:problemId/comments/batch":
		return "/problems/1/comments/batch"
	case "/api/datasets/:id/import-batches":
		return "/import-batches"
	case "/api/datasets/:id/analysis":
		return "/analysis"
	case "/api/datasets/:id/reports":
		return "/reports"
	default:
		return ""
	}
}
