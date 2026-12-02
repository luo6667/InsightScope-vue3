package api

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"

	"insightscope/go-backend/internal/data"
)

func TestProblemComparisonMySQL(t *testing.T) {
	db := workflowTestDB(t)
	s, datasetID := workflowFixture(t, db)
	base := "/api/datasets/" + datasetID
	card := data.ProblemCard{DatasetID: datasetID, Kind: "problem", Title: "登录问题", Status: "pending", Priority: "medium"}
	other := data.ProblemCard{DatasetID: datasetID, Kind: "problem", Title: "其他问题", Status: "pending", Priority: "medium"}
	praise := data.ProblemCard{DatasetID: datasetID, Kind: "praise", Title: "好评", Status: "pending", Priority: "medium"}
	for _, row := range []*data.ProblemCard{&card, &other, &praise} {
		if err := db.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	start := time.Date(2026, 8, 1, 0, 0, 0, 0, time.UTC)
	end := start.Add(24 * time.Hour)
	for i := 0; i < 7; i++ {
		stamp := start.Add(time.Duration(i) * time.Hour)
		if i == 1 {
			stamp = end
		}
		if i >= 5 {
			stamp = end.Add(24 * time.Hour)
		}
		comment := data.Comment{DatasetID: datasetID, Content: fmt.Sprintf("反馈%d", i), Timestamp: stamp, CreatedAt: time.Now().UTC(), Sentiment: "neu", Topics: []string{}, Keywords: []string{}}
		if i == 0 {
			comment.Sentiment = "pos"
		}
		if err := db.Create(&comment).Error; err != nil {
			t.Fatal(err)
		}
		if i < 4 {
			target := card.ID
			if i == 2 {
				target = praise.ID
			}
			if i == 3 {
				target = other.ID
			}
			if err := db.Create(&data.ProblemCommentLink{ProblemID: target, CommentID: comment.ID, AssignedAt: time.Now().UTC()}).Error; err != nil {
				t.Fatal(err)
			}
		}
	}
	params := url.Values{"fromA": {start.Format(time.RFC3339)}, "toA": {end.Format(time.RFC3339)}, "fromB": {end.Add(time.Hour).Format(time.RFC3339)}, "toB": {end.Add(48 * time.Hour).Format(time.RFC3339)}}
	path := fmt.Sprintf("%s/problems/%d/comparison", base, card.ID)
	check := func(want int, unassigned int) {
		t.Helper()
		w := requestJSON(s, "GET", path+"?"+params.Encode(), "")
		var result struct {
			A struct {
				Total, ProblemCount, UnassignedCount int
				Share                                *float64
			}
			B struct {
				Total, ProblemCount, UnassignedCount int
				Share                                *float64
			}
		}
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &result) != nil {
			t.Fatalf("comparison: %d %s", w.Code, w.Body.String())
		}
		if result.A.Total != 5 || result.A.ProblemCount != want || result.A.UnassignedCount != unassigned || result.A.Share == nil || *result.A.Share != float64(want)/5 {
			t.Fatalf("wrong A: %s", w.Body.String())
		}
		if result.B.Total != 2 || result.B.ProblemCount != 0 || result.B.UnassignedCount != 2 || result.B.Share == nil || *result.B.Share != 0 {
			t.Fatalf("zero matches must be 0%%: %s", w.Body.String())
		}
	}
	check(2, 1)
	params.Set("fromA", start.In(time.FixedZone("browser", 8*3600)).Format(time.RFC3339))
	params.Set("toA", end.In(time.FixedZone("browser", 8*3600)).Format(time.RFC3339))
	check(2, 1)
	feedbackParams := url.Values{"problemId": {fmt.Sprint(card.ID)}, "from": {params.Get("fromA")}, "to": {params.Get("toA")}}
	w := requestJSON(s, "GET", base+"/comments?"+feedbackParams.Encode(), "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"total":2`) || !strings.Contains(w.Body.String(), "反馈0") || !strings.Contains(w.Body.String(), "反馈1") || strings.Contains(w.Body.String(), "反馈2") {
		t.Fatalf("feedback scope: %d %s", w.Code, w.Body.String())
	}
	var link data.ProblemCommentLink
	if err := db.Where("problemId = ?", card.ID).First(&link).Error; err != nil {
		t.Fatal(err)
	}
	removed := requestJSON(s, "DELETE", fmt.Sprintf("%s/problems/%d/comments/%d", base, card.ID, link.CommentID), "")
	if removed.Code != 200 {
		t.Fatal(removed.Body.String())
	}
	check(1, 2)
	merged := requestJSON(s, "POST", base+"/problems/merge", fmt.Sprintf(`{"sourceId":"%d","targetId":"%d"}`, other.ID, card.ID))
	if merged.Code != 200 {
		t.Fatal(merged.Body.String())
	}
	check(2, 2)
	_, foreignDataset := workflowFixture(t, db)
	if w := requestJSON(s, "GET", fmt.Sprintf("/api/datasets/%s/problems/%d/comparison?%s", foreignDataset, card.ID, params.Encode()), ""); w.Code != 404 {
		t.Fatalf("cross-dataset problem: %d", w.Code)
	}
	if w := requestJSON(s, "GET", "/api/datasets/"+foreignDataset+"/comments?"+feedbackParams.Encode(), ""); w.Code != 404 {
		t.Fatalf("cross-dataset feedback: %d", w.Code)
	}
	for _, id := range []uint64{praise.ID, other.ID, card.ID + 999999} {
		w := requestJSON(s, "GET", fmt.Sprintf("%s/problems/%d/comparison?%s", base, id, params.Encode()), "")
		if w.Code != 404 {
			t.Fatalf("invalid type %d: %d %s", id, w.Code, w.Body.String())
		}
	}
	params.Set("fromA", "2026-09-01T00:00:00Z")
	if w := requestJSON(s, "GET", path+"?"+params.Encode(), ""); w.Code != 400 {
		t.Fatalf("reversed range: %d", w.Code)
	}
	params.Set("toA", "2026-09-02T00:00:00Z")
	if w := requestJSON(s, "GET", path+"?"+params.Encode(), ""); w.Code != 200 || !strings.Contains(w.Body.String(), `"share":null`) {
		t.Fatalf("empty period: %d %s", w.Code, w.Body.String())
	}
	if w := requestJSON(s, "GET", path, ""); w.Code != 400 {
		t.Fatalf("missing dates: %d", w.Code)
	}
	for i := 0; i < 21; i++ {
		comment := data.Comment{DatasetID: datasetID, Content: fmt.Sprintf("分页反馈%d", i), Timestamp: start, Topics: []string{}, Keywords: []string{}}
		if err := db.Create(&comment).Error; err != nil {
			t.Fatal(err)
		}
		if err := db.Create(&data.ProblemCommentLink{ProblemID: card.ID, CommentID: comment.ID, AssignedAt: time.Now().UTC()}).Error; err != nil {
			t.Fatal(err)
		}
	}
	feedbackParams.Set("page", "2")
	page := requestJSON(s, "GET", base+"/comments?"+feedbackParams.Encode(), "")
	var listed struct {
		Total    int
		Comments []json.RawMessage
	}
	if page.Code != 200 || json.Unmarshal(page.Body.Bytes(), &listed) != nil || listed.Total != 23 || len(listed.Comments) != 3 {
		t.Fatalf("filtered pagination: %d %s", page.Code, page.Body.String())
	}
}
