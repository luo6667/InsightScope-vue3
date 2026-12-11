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
	mock.ExpectQuery("SELECT `id` FROM `datasets` .* FOR UPDATE").WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(7))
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
	mock.ExpectQuery("SELECT `id` FROM `datasets` .* FOR UPDATE").WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(7))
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

func TestSuggestionConfirmationCreatesPraise(t *testing.T) {
	server, mock := writeTestServer(t)
	mock.ExpectBegin()
	mock.ExpectQuery("SELECT `id` FROM `datasets` .* FOR UPDATE").WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(7))
	mock.ExpectQuery("SELECT .* FROM `comments`").WillReturnRows(sqlmock.NewRows([]string{"id", "datasetId"}).AddRow(10, "7"))
	mock.ExpectQuery("SELECT .* FROM `problem_comment_links`").WillReturnRows(sqlmock.NewRows([]string{"commentId", "problemId"}))
	mock.ExpectQuery("SELECT .* FROM `datasets` .* FOR UPDATE").WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(7))
	mock.ExpectQuery("SELECT .* FROM `problem_cards` .* FOR UPDATE").WillReturnRows(sqlmock.NewRows([]string{"id"}))
	mock.ExpectExec("INSERT INTO `problem_cards`").WillReturnResult(sqlmock.NewResult(31, 1))
	mock.ExpectExec("INSERT INTO `problem_comment_links`").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("INSERT INTO `problem_events`").WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()
	w := requestJSON(server, http.MethodPost, "/api/datasets/7/problems/suggestions/confirm", `{"items":[{"commentId":"10","kind":"praise","reason":"体验很好"}]}`)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"ok":true`) {
		t.Fatalf("status %d: %s", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
