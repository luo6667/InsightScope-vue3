package api

import (
	"testing"

	"insightscope/go-backend/internal/data"
)

func TestProblemCandidateRequiresUsefulFeedback(t *testing.T) {
	for _, content := range []string{"", "  ", "此用户未填写评价内容", "用户未填写评价内容"} {
		if actionableFeedback(content) {
			t.Fatalf("placeholder %q should not become a problem", content)
		}
	}
	if !actionableFeedback("收到的商品已经破损") {
		t.Fatal("real complaint was rejected")
	}
	positive := []data.Comment{{Sentiment: "pos", Analyzed: true}, {Sentiment: "pos", Analyzed: true}}
	if enoughEvidenceForProblem(positive) {
		t.Fatal("repeated praise should not become a problem")
	}
	if enoughEvidenceForProblem([]data.Comment{{Content: "挺好", Sentiment: "pos", Analyzed: true}, {Content: "挺好", Sentiment: "neg", Analyzed: true}}) {
		t.Fatal("a noisy negative label on generic praise should not create a problem")
	}
	if !enoughEvidenceForProblem([]data.Comment{{Content: "发货很快", Sentiment: "pos", Analyzed: true}, {Content: "物流太慢，要求退款", Sentiment: "neg", Analyzed: true}}) {
		t.Fatal("a complaint among related feedback should create a candidate")
	}
	if !enoughEvidenceForProblem([]data.Comment{{}, {}}) {
		t.Fatal("unlabeled imported feedback should retain the existing grouping behavior")
	}
}
