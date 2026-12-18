package api

import (
	"reflect"
	"testing"

	"insightscope/go-backend/internal/data"
)

func TestWorkflowEvidenceQuotas(t *testing.T) {
	for _, tc := range []struct {
		name      string
		counts    []int
		exception bool
		want      []int
	}{
		{"all groups represented", []int{100, 70, 1}, false, []int{18, 1, 1}},
		{"reserve exception", []int{100, 70, 1}, true, []int{17, 1, 1}},
		{"small groups", []int{4, 2}, true, []int{4, 2}},
		{"only exception", []int{}, true, []int{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := workflowEvidenceQuotas(tc.counts, tc.exception); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("quotas = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestWorkflowEvidenceLinks(t *testing.T) {
	summary := "发货慢 [[评论:12]]，需核实 [[评论:99]]"
	got := linkWorkflowCitations(summary, "7", []data.WorkflowItem{{CommentID: 12}})
	want := "发货慢 [评论 #12](/comments?dataset=7&comment=12)，需核实 （引用无法核实）"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}
