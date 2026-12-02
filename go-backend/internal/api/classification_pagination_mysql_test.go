package api

import (
	"encoding/json"
	"fmt"
	"testing"

	"insightscope/go-backend/internal/data"
)

func TestClassificationPaginationMySQL(t *testing.T) {
	db := workflowTestDB(t)
	s, datasetID := workflowFixture(t, db)
	for i := 0; i < 23; i++ {
		rows := addWorkflowComments(t, db, datasetID, fmt.Sprintf("核对反馈%02d", i+1))
		if err := db.Create(&data.ClassificationLabel{DatasetID: datasetID, CommentID: rows[0].ID}).Error; err != nil {
			t.Fatal(err)
		}
	}
	for page, count := range []int{10, 10, 3} {
		w := requestJSON(s, "GET", fmt.Sprintf("/api/datasets/%s/classification-labels?page=%d&limit=10", datasetID, page+1), "")
		var result struct {
			Total, Page, Limit int
			Items              []struct{ Content string }
		}
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &result) != nil || result.Total != 23 || result.Page != page+1 || result.Limit != 10 || len(result.Items) != count {
			t.Fatalf("page %d: %d %s", page+1, w.Code, w.Body.String())
		}
		if result.Items[0].Content != fmt.Sprintf("核对反馈%02d", page*10+1) {
			t.Fatalf("wrong page offset: %+v", result)
		}
	}
	if w := requestJSON(s, "GET", "/api/datasets/"+datasetID+"/classification-labels?limit=0", ""); w.Code != 400 {
		t.Fatalf("invalid limit: %d", w.Code)
	}
}
