package api

import (
	"net/http"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"
	mysqlDriver "github.com/go-sql-driver/mysql"
)

func TestSuggestionConfirmationDoesNotOverwriteExistingLink(t *testing.T) {
	gin.SetMode(gin.TestMode)
	server, mock := writeTestServer(t)
	mock.ExpectBegin()
	mock.ExpectQuery("SELECT .* FROM `comments`").WillReturnRows(sqlmock.NewRows([]string{"id", "datasetId"}).AddRow(10, "7"))
	mock.ExpectQuery("SELECT .* FROM `problem_comment_links`").WillReturnRows(sqlmock.NewRows([]string{"commentId", "problemId"}).AddRow(10, 9))
	mock.ExpectRollback()
	w := requestJSON(server, http.MethodPost, "/api/datasets/7/problems/suggestions/confirm", `{"items":[{"commentId":"10","problemId":"12"},{"commentId":"invalid","problemId":"12"}]}`)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "评论已归类") || !strings.Contains(w.Body.String(), "建议参数不合法") {
		t.Fatalf("status %d: %s", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestSuggestionConfirmationReportsMissingMigration(t *testing.T) {
	server, mock := writeTestServer(t)
	mock.ExpectBegin()
	mock.ExpectQuery("SELECT .* FROM `comments`").WillReturnRows(sqlmock.NewRows([]string{"id", "datasetId"}).AddRow(10, "7"))
	mock.ExpectQuery("SELECT .* FROM `problem_comment_links`").WillReturnError(&mysqlDriver.MySQLError{Number: 1054, Message: "unknown column"})
	mock.ExpectRollback()
	w := requestJSON(server, http.MethodPost, "/api/datasets/7/problems/suggestions/confirm", `{"items":[{"commentId":"10","problemId":"12"}]}`)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "数据库结构与当前版本不匹配") {
		t.Fatalf("status %d: %s", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
