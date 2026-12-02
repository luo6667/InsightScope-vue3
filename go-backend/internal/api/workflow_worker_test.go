package api

import (
	"net/http"
	"testing"

	"insightscope/go-backend/internal/data"
)

func TestWorkflowSuggestionsRejectDuplicatesAndForeignTargets(t *testing.T) {
	items := []data.WorkflowItem{{CommentID: 1}, {CommentID: 2}, {CommentID: 3}, {CommentID: 4}}
	cards := []data.ProblemCard{{ID: 10, Kind: "problem"}, {ID: 11, Kind: "praise"}}
	for _, test := range []struct {
		name, raw string
		want      int
	}{
		{"valid", `[{"commentId":"1","kind":"problem","problemId":"10"},{"commentId":"2","kind":"praise"},{"commentId":"3","kind":"uncertain"}]`, 3},
		{"foreign", `[{"commentId":"1","kind":"problem","problemId":"99"}]`, 0},
		{"praise as problem", `[{"commentId":"1","kind":"problem","problemId":"11"}]`, 0},
		{"duplicate", `[{"commentId":"1","kind":"praise"},{"commentId":"1","kind":"uncertain"}]`, 0},
		{"unexpected", `[{"commentId":"999","kind":"praise"}]`, 0},
		{"bad json", `{"broken":true}`, 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			result := parseWorkflowSuggestions(test.raw, items, cards)
			if len(result) != test.want {
				t.Fatalf("result=%v", result)
			}
		})
	}
}

func TestIndependentReportsCannotClaimWorkflowSource(t *testing.T) {
	s, mock := writeTestServer(t)
	r := requestJSON(s, http.MethodPost, "/api/datasets/7/reports", `{"sourceKey":"workflow:7:1","content":"伪造自动任务报告"}`)
	if r.Code != 400 {
		t.Fatalf("reserved workflow source accepted: %d %s", r.Code, r.Body.String())
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
