package api

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestPageInt(t *testing.T) {
	gin.SetMode(gin.TestMode)
	params := []struct {
		name               string
		key                string
		fallback, min, max int
		parse              func(*gin.Context) (int, bool)
	}{
		{"comment_page", "page", 1, 1, 1_000_000, func(c *gin.Context) (int, bool) {
			return commentPageInt(c, "page", 1)
		}},
		{"comment_limit", "limit", 20, 1, 100, func(c *gin.Context) (int, bool) {
			return commentPageInt(c, "limit", 20)
		}},
		{"alert_limit", "limit", 100, 1, 500, func(c *gin.Context) (int, bool) {
			return alertPageInt(c, "limit", 100, 1, 500)
		}},
		{"alert_skip", "skip", 0, 0, 1_000_000, func(c *gin.Context) (int, bool) {
			return alertPageInt(c, "skip", 0, 0, 1_000_000)
		}},
	}

	for _, param := range params {
		t.Run(param.name, func(t *testing.T) {
			prefix := "/?" + param.key + "="
			tests := []struct {
				name   string
				path   string
				value  int
				status int
			}{
				{"missing", "/", param.fallback, http.StatusOK},
				{"empty", prefix, param.fallback, http.StatusOK},
				{"non_numeric", prefix + "invalid", 0, http.StatusBadRequest},
				{"min", prefix + strconv.Itoa(param.min), param.min, http.StatusOK},
				{"max", prefix + strconv.Itoa(param.max), param.max, http.StatusOK},
				{"below_min", prefix + strconv.Itoa(param.min-1), 0, http.StatusBadRequest},
				{"above_max", prefix + strconv.Itoa(param.max+1), 0, http.StatusBadRequest},
			}
			for _, tt := range tests {
				t.Run(tt.name, func(t *testing.T) {
					w := httptest.NewRecorder()
					c, _ := gin.CreateTestContext(w)
					c.Request = httptest.NewRequest(http.MethodGet, tt.path, nil)

					value, ok := param.parse(c)
					wantOK := tt.status == http.StatusOK
					if value != tt.value || ok != wantOK {
						t.Errorf("page value = (%d, %t), want (%d, %t)", value, ok, tt.value, wantOK)
					}
					wantBody := ""
					if tt.status == http.StatusBadRequest {
						wantBody = `{"error":"参数校验失败"}`
					}
					if w.Code != tt.status || w.Body.String() != wantBody {
						t.Errorf("response = (%d, %q), want (%d, %q)", w.Code, w.Body.String(), tt.status, wantBody)
					}
				})
			}
		})
	}
}
