package analysis

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestNormalizeSentimentDimensions(t *testing.T) {
	const input = `{"sentiment":"neg","sentimentScore":-0.4,"sentimentDimensions":{"quality":"pos","delivery":"neg","price":"mixed","service":"neu","usability":99,"functionality":"invalid","unknown":"pos"}}`
	var raw map[string]any
	if err := json.Unmarshal([]byte(input), &raw); err != nil {
		t.Fatal(err)
	}
	got := normalizeResult(raw)
	want := map[string]string{"quality": "pos", "delivery": "neg", "price": "mixed", "service": "neu"}
	if got.Sentiment != "neg" || got.Score != -0.4 || !reflect.DeepEqual(got.Dimensions, want) {
		t.Fatalf("unexpected result: %+v", got)
	}
	for _, invalid := range []any{nil, []string{"pos"}, "neg"} {
		if updates := normalizeResult(map[string]any{"sentimentDimensions": invalid}).CommentUpdates(); updates["sentimentDimensions"] != nil {
			t.Fatalf("expected unset dimensions for %v", invalid)
		}
	}
}
