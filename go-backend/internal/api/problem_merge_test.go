package api

import (
	"net/http"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestCreateProblemRejectsTypeLimit(t *testing.T) {
	server, mock := writeTestServer(t)
	mock.ExpectQuery("SELECT .* FROM `datasets`").WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(7))
	mock.ExpectBegin()
	mock.ExpectQuery("SELECT .* FROM `datasets` .* FOR UPDATE").WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(7))
	mock.ExpectQuery("SELECT count\\(\\*\\) FROM `problem_cards`").WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(10))
	mock.ExpectRollback()
	w := requestJSON(server, http.MethodPost, "/api/datasets/7/problems", `{"title":"其他问题"}`)
	if w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), "10") {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestMergeProblemsRejectsSameType(t *testing.T) {
	server, _ := writeTestServer(t)
	w := requestJSON(server, http.MethodPost, "/api/datasets/7/problems/merge", `{"sourceId":"4","targetId":"4"}`)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
}

func TestMergeProblemsMovesCommentsAndPreservesSource(t *testing.T) {
	server, mock := writeTestServer(t)
	mock.ExpectBegin()
	mock.ExpectQuery("SELECT .* FROM `datasets` .* FOR UPDATE").WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(7))
	mock.ExpectQuery("SELECT .* FROM `problem_cards` .* FOR UPDATE").WillReturnRows(sqlmock.NewRows([]string{"id", "datasetId", "title"}).AddRow(4, "7", "贵").AddRow(5, "7", "价格"))
	mock.ExpectExec("UPDATE `problem_comment_links`").WillReturnResult(sqlmock.NewResult(0, 3))
	mock.ExpectExec("UPDATE `problem_cards`").WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectExec("UPDATE `problem_cards`").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("INSERT INTO `problem_events`").WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()
	w := requestJSON(server, http.MethodPost, "/api/datasets/7/problems/merge", `{"sourceId":"4","targetId":"5"}`)
	if w.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
