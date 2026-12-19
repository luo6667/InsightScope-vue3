package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"insightscope/go-backend/internal/data"
)

func TestProblemCreationBeyondTenMySQL(t *testing.T) {
	db := workflowTestDB(t)
	s, dataset := workflowFixture(t, db)
	path := "/api/datasets/" + dataset + "/problems"
	for i := range 11 {
		response := requestJSON(s, http.MethodPost, path, fmt.Sprintf(`{"title":"手动问题 %d"}`, i+1))
		if response.Code != http.StatusCreated {
			t.Fatalf("create problem %d: %d %s", i+1, response.Code, response.Body)
		}
	}

	comments := addWorkflowComments(t, db, dataset, "AI 建议来源", "聚类来源一", "聚类来源二")
	suggestion := fmt.Sprintf(`{"items":[{"commentId":"%d","kind":"problem","newTitle":"AI 问题"}]}`, comments[0].ID)
	response := requestJSON(s, http.MethodPost, path+"/suggestions/confirm", suggestion)
	var confirmation struct {
		Results []struct{ OK bool }
	}
	if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &confirmation) != nil || len(confirmation.Results) != 1 || !confirmation.Results[0].OK {
		t.Fatalf("confirm suggestion: %d %s", response.Code, response.Body)
	}

	if err := db.Model(&data.Comment{}).Where("id IN ?", []uint64{comments[1].ID, comments[2].ID}).
		Updates(map[string]any{"analyzed": true, "sentiment": "neg"}).Error; err != nil {
		t.Fatal(err)
	}
	cluster := fmt.Sprintf(`{"title":"聚类问题","commentIds":["%d","%d"]}`, comments[1].ID, comments[2].ID)
	response = requestJSON(s, http.MethodPost, path+"/semantic-clusters/confirm", cluster)
	if response.Code != http.StatusOK {
		t.Fatalf("confirm cluster: %d %s", response.Code, response.Body)
	}

	response = requestJSON(s, http.MethodGet, path, "")
	var list struct {
		Problems []struct{ Title string }
	}
	if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &list) != nil || len(list.Problems) != 13 {
		t.Fatalf("list problems: %d %s", response.Code, response.Body)
	}
}
