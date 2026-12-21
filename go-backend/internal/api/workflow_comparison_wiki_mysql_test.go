package api

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"insightscope/go-backend/internal/data"
	"insightscope/go-backend/internal/wiki"
)

func TestSelectedWikiWorkflowComparisonMySQL(t *testing.T) {
	db := workflowTestDB(t)
	s, dataset := workflowFixture(t, db)
	_, otherDataset := workflowFixture(t, db)
	create := func(value any) {
		t.Helper()
		if err := db.Create(value).Error; err != nil {
			t.Fatal(err)
		}
	}
	card := data.ProblemCard{DatasetID: dataset, Title: "登录闪退", Kind: "problem", Status: "resolved"}
	create(&card)
	page := data.WikiPage{ProblemCardID: card.ID, Slug: "comparison-" + dataset, Status: wiki.Published,
		WikiFields: data.WikiFields{Title: "登录闪退 Wiki", Symptoms: "启动时崩溃", Tags: []string{}}}
	create(&page)
	comments := addWorkflowComments(t, db, dataset, "用到一半直接没了", "半天都进不去", "界面不错", "尚未核对", "改判好评")
	for _, i := range []int{0, 3} {
		create(&data.ProblemCommentLink{CommentID: comments[i].ID, ProblemID: card.ID, AssignedAt: time.Now()})
	}
	firstRun := data.EvaluationRun{DatasetID: dataset, Source: "assist", Status: "completed"}
	secondRun := firstRun
	create(&firstRun)
	create(&secondRun)
	now := time.Now().UTC()
	addReview := func(i int, runID uint64, kind string, problem *uint64, at time.Time) {
		create(&data.EvaluationPrediction{RunID: runID, CommentID: comments[i].ID, Content: comments[i].Content,
			Status: "valid", GoldKind: kind, GoldProblemID: problem, ReviewedAt: &at})
	}
	addReview(0, firstRun.ID, "uncertain", nil, now)
	addReview(1, firstRun.ID, "problem", &card.ID, now.Add(time.Minute))
	addReview(2, firstRun.ID, "praise", nil, now)
	addReview(4, firstRun.ID, "problem", &card.ID, now)
	addReview(4, secondRun.ID, "praise", nil, now.Add(time.Minute))

	path := "/api/datasets/" + dataset + "/classification-comparison"
	var options struct{ Pages []struct{ ID, Title string } }
	wikiRequest(t, s, http.MethodGet, path+"/wiki", nil, http.StatusOK, &options)
	if len(options.Pages) != 1 || options.Pages[0].ID != fmt.Sprint(page.ID) || options.Pages[0].Title != page.Title {
		t.Fatalf("unexpected Wiki options: %+v", options)
	}

	calls := 0
	s.HTTPClient = &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		calls++
		var payload struct{ Messages []struct{ Content string } }
		if err := json.NewDecoder(req.Body).Decode(&payload); err != nil {
			return nil, err
		}
		var input struct {
			Comments   []struct{ CommentID string }
			References []workflowReference
		}
		if err := json.Unmarshal([]byte(payload.Messages[1].Content), &input); err != nil {
			return nil, err
		}
		want := []string{fmt.Sprint(comments[0].ID), fmt.Sprint(comments[1].ID)}
		if len(input.Comments) != 2 || input.Comments[0].CommentID != want[0] || input.Comments[1].CommentID != want[1] {
			t.Errorf("request %d did not use the same linked-first, human-reviewed comments: %+v", calls, input.Comments)
		}
		if calls == 1 && len(input.References) != 0 || calls == 2 && (len(input.References) != 1 ||
			input.References[0].Title != page.Title || !slices.Equal(input.References[0].For, want)) {
			t.Errorf("unexpected references for request %d: %+v", calls, input.References)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"choices":[{"message":{"content":"[]"}}]}`))}, nil
	})}
	selection := fmt.Sprintf("?wikiId=%d", page.ID)
	r := requestJSON(s, http.MethodPost, path+selection, workflowTestConfig)
	if r.Code != http.StatusOK || calls != 2 || !strings.Contains(r.Body.String(), `"sampleSize":2`) || !strings.Contains(r.Body.String(), page.Title) {
		t.Fatalf("status=%d calls=%d response=%s", r.Code, calls, r.Body)
	}
	otherPath := "/api/datasets/" + otherDataset + "/classification-comparison"
	r = requestJSON(s, http.MethodPost, otherPath+selection, workflowTestConfig)
	if calls != 2 || !strings.Contains(r.Body.String(), errComparisonWiki.Error()) {
		t.Fatalf("cross-dataset Wiki should be rejected before model calls: status=%d calls=%d response=%s", r.Code, calls, r.Body)
	}
}
