package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"insightscope/go-backend/internal/data"
)

// Exercise the existing public write APIs in both review orders used by the unified dialog.
func TestUnifiedAssistConfirmationOrdersMySQL(t *testing.T) {
	for _, order := range []string{"comments-first", "merge-first"} {
		t.Run(order, func(t *testing.T) {
			db := workflowTestDB(t)
			s, datasetID := workflowFixture(t, db)
			rows := addWorkflowComments(t, db, datasetID, "发货慢", "体验很好", "稍后确认")
			assignee := uint64(42)
			source := data.ProblemCard{DatasetID: datasetID, Title: "发货问题", Kind: "problem", Status: "pending", Priority: "medium", Note: "来源备注"}
			target := data.ProblemCard{DatasetID: datasetID, Title: "物流问题", Kind: "problem", Status: "in_progress", Priority: "high", Note: "保留备注", AssigneeID: &assignee}
			for _, card := range []*data.ProblemCard{&source, &target} {
				if err := db.Create(card).Error; err != nil {
					t.Fatal(err)
				}
			}
			event := data.ProblemEvent{ProblemID: source.ID, Kind: "note", Detail: "原始处理记录"}
			if err := db.Create(&event).Error; err != nil {
				t.Fatal(err)
			}
			report := requestJSON(s, http.MethodPost, "/api/datasets/"+datasetID+"/reports", `{"sourceKey":"assist-history","content":"原始报告快照"}`)
			if report.Code != http.StatusCreated {
				t.Fatalf("report=%d %s", report.Code, report.Body.String())
			}
			merge := func() {
				r := requestJSON(s, http.MethodPost, "/api/datasets/"+datasetID+"/problems/merge", fmt.Sprintf(`{"sourceId":"%d","targetId":"%d"}`, source.ID, target.ID))
				if r.Code != http.StatusOK {
					t.Fatalf("merge=%d %s", r.Code, r.Body.String())
				}
			}
			problemID := source.ID
			if order == "merge-first" {
				merge()
				problemID = target.ID
			}
			payload := fmt.Sprintf(`{"items":[{"commentId":"%d","kind":"problem","problemId":"%d","reason":"发货慢"},{"commentId":"%d","kind":"praise"}]}`, rows[0].ID, problemID, rows[1].ID)
			r := requestJSON(s, http.MethodPost, "/api/datasets/"+datasetID+"/problems/suggestions/confirm", payload)
			var result struct {
				Results []struct {
					OK bool `json:"ok"`
				} `json:"results"`
			}
			if err := json.Unmarshal(r.Body.Bytes(), &result); err != nil || r.Code != 200 || len(result.Results) != 2 || !result.Results[0].OK || !result.Results[1].OK {
				t.Fatalf("confirm=%d %s error=%v", r.Code, r.Body.String(), err)
			}
			if order == "comments-first" {
				merge()
			}
			var link data.ProblemCommentLink
			if err := db.Where("commentId = ?", rows[0].ID).First(&link).Error; err != nil || link.ProblemID != target.ID || link.Source != "ai" || link.Evidence != "发货慢" {
				t.Fatalf("link=%+v error=%v", link, err)
			}
			var savedTarget data.ProblemCard
			if err := db.First(&savedTarget, target.ID).Error; err != nil {
				t.Fatal(err)
			}
			if savedTarget.Status != target.Status || savedTarget.Priority != target.Priority || savedTarget.Note != target.Note || savedTarget.AssigneeID == nil || *savedTarget.AssigneeID != assignee {
				t.Fatalf("target metadata overwritten: %+v", savedTarget)
			}
			var savedSource data.ProblemCard
			if err := db.First(&savedSource, source.ID).Error; err != nil || savedSource.MergedInto == nil || *savedSource.MergedInto != target.ID {
				t.Fatalf("source=%+v error=%v", savedSource, err)
			}
			var savedEvent data.ProblemEvent
			if err := db.First(&savedEvent, event.ID).Error; err != nil || savedEvent.Detail != event.Detail {
				t.Fatalf("source history lost: %+v error=%v", savedEvent, err)
			}
			var savedReport data.DatasetReport
			if err := db.Where("datasetId = ? AND sourceKey = ?", datasetID, "assist-history").First(&savedReport).Error; err != nil || savedReport.Content != "原始报告快照" {
				t.Fatalf("history changed: %+v error=%v", savedReport, err)
			}
			var praise data.ProblemCard
			if err := db.Where("datasetId = ? AND kind = ?", datasetID, "praise").First(&praise).Error; err != nil {
				t.Fatal(err)
			}
			invalidMerge := requestJSON(s, http.MethodPost, "/api/datasets/"+datasetID+"/problems/merge", fmt.Sprintf(`{"sourceId":"%d","targetId":"%d"}`, praise.ID, target.ID))
			if invalidMerge.Code != 404 {
				t.Fatalf("praise accepted for merging: %d", invalidMerge.Code)
			}
			stale := requestJSON(s, http.MethodPost, "/api/datasets/"+datasetID+"/problems/suggestions/confirm", fmt.Sprintf(`{"items":[{"commentId":"%d","kind":"problem","problemId":"%d"}]}`, rows[2].ID, source.ID))
			if err := json.Unmarshal(stale.Body.Bytes(), &result); err != nil || len(result.Results) != 1 || result.Results[0].OK {
				t.Fatalf("stale target accepted: %s error=%v", stale.Body.String(), err)
			}
			var count int64
			if err := db.Model(&data.ProblemCommentLink{}).Where("commentId IN ?", []uint64{rows[0].ID, rows[1].ID, rows[2].ID}).Count(&count).Error; err != nil || count != 2 {
				t.Fatalf("links=%d error=%v", count, err)
			}
		})
	}
}
