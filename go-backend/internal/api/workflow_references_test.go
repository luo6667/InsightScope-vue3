package api

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"insightscope/go-backend/internal/analysis"
	"insightscope/go-backend/internal/data"
)

func TestWorkflowReferenceSelection(t *testing.T) {
	items := []data.WorkflowItem{
		{CommentID: 10, Content: "登录闪退，无法登录"},
		{CommentID: 11, Content: "登录闪退，应用退出"},
	}
	cards := []data.ProblemCard{{ID: 1, Kind: "problem"}, {ID: 2, Kind: "problem"}}
	references := []workflowReference{
		{Source: "wiki", ProblemID: "1", Symptoms: "登录闪退", terms: workflowTerms("登录闪退")},
		{Source: "wiki", ProblemID: "2", Symptoms: "配送延迟", terms: workflowTerms("配送延迟")},
		{Source: "wiki", ProblemID: "99", terms: workflowTerms("登录闪退，无法登录")},
		{Source: "reviewed_example", commentID: 10, Kind: "praise", terms: workflowTerms("登录闪退，无法登录")},
		{Source: "reviewed_example", commentID: 99, Kind: "praise", normalized: normalizeWorkflowText(items[1].Content), terms: workflowTerms(items[1].Content)},
		{Source: "reviewed_example", commentID: 20, ProblemID: "1", Kind: "problem", Example: "登录后闪退", terms: workflowTerms("登录后闪退")},
	}
	got := selectWorkflowReferences(items, cards, references)
	if len(got) != 2 || got[0].Source != "wiki" || got[0].ProblemID != "1" || got[1].commentID != 20 {
		t.Fatalf("unexpected references: %+v", got)
	}
	for _, ref := range got {
		if strings.Join(ref.For, ",") != "10,11" {
			t.Fatalf("reference must be shared within the batch: %+v", ref)
		}
	}
	prompt, input := workflowClassificationInput(items, cards, nil)
	if prompt != workflowClassificationPrompt || input["references"] != nil {
		t.Fatal("baseline must keep the existing request")
	}
}

func TestEnrichedWorkflowUsesOneRequestAndReadsReportedUsage(t *testing.T) {
	items := []data.WorkflowItem{{CommentID: 10, Content: "登录闪退"}}
	cards := []data.ProblemCard{{ID: 1, Kind: "problem"}}
	refs := []workflowReference{{Source: "wiki", ProblemID: "1", Symptoms: "登录闪退", terms: workflowTerms("登录闪退")}}
	calls := 0
	server := Server{HTTPClient: &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		calls++
		var payload struct {
			Messages []struct {
				Content string `json:"content"`
			} `json:"messages"`
		}
		if err := json.NewDecoder(req.Body).Decode(&payload); err != nil || len(payload.Messages) != 2 ||
			!strings.Contains(payload.Messages[1].Content, `"forCommentIds":["10"]`) {
			t.Fatalf("missing references in the existing model request: %+v %v", payload, err)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{
			"choices":[{"message":{"content":"[{\"commentId\":\"10\",\"kind\":\"problem\",\"problemId\":\"1\"}]"}}],
			"usage":{"prompt_tokens":40,"completion_tokens":16,"total_tokens":56}
		}`))}, nil
	})}}
	prompt, input := workflowClassificationInput(items, cards, refs)
	raw, usage, err := server.workflowChatWithUsage(context.Background(), analysis.AIConfig{BaseURL: "https://model.example/v1"}, prompt, input, 4000)
	if err != nil || calls != 1 || usage == nil || usage.Prompt != 40 || usage.Total != 56 ||
		parseWorkflowSuggestions(raw, items, cards)["10"].ProblemID != "1" {
		t.Fatalf("calls=%d usage=%+v err=%v response=%s", calls, usage, err, raw)
	}
}
