package api

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestListProblemsIncludesAggregatedCounts(t *testing.T) {
	server, mock := writeTestServer(t)
	mock.ExpectQuery("SELECT .* FROM `problem_cards`").WillReturnRows(sqlmock.NewRows([]string{"id", "datasetId", "title", "kind"}).AddRow(1, "7", "物流", "problem").AddRow(2, "7", "好评", "praise"))
	mock.ExpectQuery("SELECT pcl.problemId, COUNT\\(\\*\\) AS total").WillReturnRows(sqlmock.NewRows([]string{"problemId", "total", "recent"}).AddRow(1, 5, 2))
	w := requestJSON(server, http.MethodGet, "/api/datasets/7/problems", "")
	if w.Code != 200 {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
	var result struct {
		Problems []struct {
			CommentCount int `json:"commentCount"`
			RecentCount  int `json:"recentCount"`
		} `json:"problems"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if len(result.Problems) != 2 || result.Problems[0].CommentCount != 5 || result.Problems[0].RecentCount != 2 || result.Problems[1].CommentCount != 0 {
		t.Fatalf("problems=%+v", result.Problems)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
