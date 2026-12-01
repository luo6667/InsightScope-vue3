package api

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestQualitySeparatesPraiseProblemAndUnassigned(t *testing.T) {
	server, mock := writeTestServer(t)
	mock.ExpectQuery("SELECT .* FROM `classification_labels`").WillReturnRows(sqlmock.NewRows([]string{"id", "commentId", "predictedProblemId", "goldProblemId", "reviewedAt"}).AddRow(1, 10, 1, 2, time.Now()).AddRow(2, 11, nil, nil, time.Now()))
	mock.ExpectQuery("SELECT .* FROM `problem_cards`").WillReturnRows(sqlmock.NewRows([]string{"id", "kind"}).AddRow(1, "praise").AddRow(2, "problem"))
	mock.ExpectQuery("SELECT .* FROM `comments`").WillReturnRows(sqlmock.NewRows([]string{"content"}).AddRow("反馈"))
	w := requestJSON(server, http.MethodGet, "/api/datasets/7/classification-quality", "")
	if w.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
	var result struct {
		Confusion map[string]map[string]int `json:"confusion"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.Confusion["problem"]["praise"] != 1 || result.Confusion["unassigned"]["unassigned"] != 1 {
		t.Fatalf("confusion=%v", result.Confusion)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
