package api

import (
	"net/http"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestSampleRespectsTotalLimitWithLegacyImbalance(t *testing.T) {
	server, mock := writeTestServer(t)
	mock.ExpectQuery("SELECT count\\(\\*\\) FROM `classification_labels`").WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(100))
	mock.ExpectQuery("SELECT count\\(\\*\\) FROM `classification_labels`").WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(100))
	mock.ExpectQuery("SELECT count\\(\\*\\) FROM `classification_labels`").WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
	mock.ExpectQuery("SELECT .* FROM `comments`.*LIMIT \\?").WithArgs("7", 50).WillReturnRows(sqlmock.NewRows([]string{"commentId", "predictedProblemId"}))
	w := requestJSON(server, http.MethodPost, "/api/datasets/7/classification-labels/sample", `{}`)
	if w.Code != http.StatusOK {
		t.Fatalf("status %d: %s", w.Code, w.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
