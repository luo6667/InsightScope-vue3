package api

import (
	"errors"
	"net/http"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"
)

func TestDeleteDatasetRemovesRelatedRecordsAtomically(t *testing.T) {
	gin.SetMode(gin.TestMode)
	server, mock := writeTestServer(t)
	mock.ExpectBegin()
	mock.ExpectQuery("SELECT .* FROM `datasets` .* FOR UPDATE").WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(8))
	for _, table := range []string{"replay_items", "replay_sessions", "evaluation_predictions", "evaluation_runs"} {
		mock.ExpectExec("DELETE FROM `" + table + "`").WillReturnResult(sqlmock.NewResult(0, 0))
	}
	mock.ExpectQuery("SELECT count\\(\\*\\) FROM `import_jobs`").WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
	mock.ExpectQuery("SELECT .*filePath.* FROM `import_previews`").WillReturnRows(sqlmock.NewRows([]string{"filePath"}))
	for _, table := range []string{"import_previews", "import_jobs", "classification_labels"} {
		mock.ExpectExec("DELETE FROM `" + table + "`").WillReturnResult(sqlmock.NewResult(0, 0))
	}
	mock.ExpectQuery("SELECT .* FROM `github_repositories`").WillReturnRows(sqlmock.NewRows([]string{"id"}))
	mock.ExpectExec("DELETE FROM `analysis_job_secrets`").WillReturnResult(sqlmock.NewResult(0, 1))
	for _, table := range []string{"alert_evidence", "problem_events", "problem_comment_links", "problem_comment_links", "comment_origins", "import_batches", "problem_reports", "problem_cards"} {
		mock.ExpectExec("DELETE FROM `" + table + "`").WillReturnResult(sqlmock.NewResult(0, 1))
	}
	for _, table := range []string{"comments", "analysis_jobs", "alerts", "alert_rules", "dataset_reports", "datasets"} {
		mock.ExpectExec("DELETE FROM `" + table + "`").WillReturnResult(sqlmock.NewResult(0, 1))
	}
	mock.ExpectCommit()
	w := requestJSON(server, http.MethodDelete, "/api/datasets/8", "")
	if w.Code != http.StatusOK || w.Body.String() != `{"ok":true}` {
		t.Fatalf("status %d: %s", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestDeleteDatasetRollsBackOnFailure(t *testing.T) {
	gin.SetMode(gin.TestMode)
	server, mock := writeTestServer(t)
	mock.ExpectBegin()
	mock.ExpectQuery("SELECT .* FROM `datasets` .* FOR UPDATE").WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(8))
	for _, table := range []string{"replay_items", "replay_sessions", "evaluation_predictions", "evaluation_runs"} {
		mock.ExpectExec("DELETE FROM `" + table + "`").WillReturnResult(sqlmock.NewResult(0, 0))
	}
	mock.ExpectQuery("SELECT count\\(\\*\\) FROM `import_jobs`").WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
	mock.ExpectQuery("SELECT .*filePath.* FROM `import_previews`").WillReturnRows(sqlmock.NewRows([]string{"filePath"}))
	for _, table := range []string{"import_previews", "import_jobs", "classification_labels"} {
		mock.ExpectExec("DELETE FROM `" + table + "`").WillReturnResult(sqlmock.NewResult(0, 0))
	}
	mock.ExpectQuery("SELECT .* FROM `github_repositories`").WillReturnRows(sqlmock.NewRows([]string{"id"}))
	mock.ExpectExec("DELETE FROM `analysis_job_secrets`").WillReturnResult(sqlmock.NewResult(0, 1))
	for _, table := range []string{"alert_evidence", "problem_events", "problem_comment_links", "problem_comment_links", "comment_origins", "import_batches", "problem_reports", "problem_cards"} {
		mock.ExpectExec("DELETE FROM `" + table + "`").WillReturnResult(sqlmock.NewResult(0, 1))
	}
	mock.ExpectExec("DELETE FROM `comments`").WillReturnError(errors.New("write failed"))
	mock.ExpectRollback()
	w := requestJSON(server, http.MethodDelete, "/api/datasets/8", "")
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("status %d: %s", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestDeleteMissingDatasetReturns404(t *testing.T) {
	gin.SetMode(gin.TestMode)
	server, mock := writeTestServer(t)
	mock.ExpectBegin()
	mock.ExpectQuery("SELECT .* FROM `datasets` .* FOR UPDATE").WillReturnRows(sqlmock.NewRows([]string{"id"}))
	mock.ExpectRollback()
	w := requestJSON(server, http.MethodDelete, "/api/datasets/8", "")
	if w.Code != http.StatusNotFound {
		t.Fatalf("status %d: %s", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
