package api

import (
	"testing"
	"time"

	"insightscope/go-backend/internal/data"
)

func TestReplayKeywordCooldownDoesNotRepeatOldMatches(t *testing.T) {
	var state replayState
	start := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	rules := []data.AlertRule{
		{Type: "keyword", Keyword: "垃圾"},
		{Type: "keyword", Keyword: "退款"},
	}
	for i, step := range []struct {
		content string
		delay   time.Duration
		want    int
	}{
		{"垃圾", 0, 1},
		{"希望退款", time.Second, 2},
		{"同一关键词冷却中：垃圾", 2 * time.Second, 2},
		{"没有关键词", 2 * time.Minute, 2},
		{"再次退款", 3 * time.Minute, 3},
	} {
		state.advance(replayComment{Content: step.content, Timestamp: start.Add(step.delay)}, rules, nil, i+1, "test")
		if state.AlertCount != step.want {
			t.Fatalf("step %d: got %d alerts, want %d", i, state.AlertCount, step.want)
		}
	}
}
