package api

import (
	"insightscope/go-backend/internal/data"
	"testing"
	"time"
)

func TestReplayWindowExcludesUnknownAndKeepsTwentyComments(t *testing.T) {
	var state replayState
	state.advance(replayComment{Sentiment: "neu", Analyzed: false}, nil, nil, 1, "round")
	if view := replayView(data.ReplaySession{}, state); view.WindowNegRate != nil || view.WindowAnalyzed != 0 {
		t.Fatal(view)
	}
	state.advance(replayComment{Sentiment: "neg", Analyzed: true}, nil, nil, 2, "round")
	state.advance(replayComment{Sentiment: "pos", Analyzed: true}, nil, nil, 3, "round")
	if view := replayView(data.ReplaySession{}, state); view.WindowNegRate == nil || *view.WindowNegRate != 50 || view.WindowAnalyzed != 2 || view.WindowCount != 3 {
		t.Fatal(view)
	}
	for i := 4; i <= 23; i++ {
		state.advance(replayComment{Sentiment: "", Analyzed: true}, nil, nil, i, "round")
	}
	if view := replayView(data.ReplaySession{}, state); view.WindowNegRate != nil || view.WindowCount != 20 || len(view.LiveComments) != 6 {
		t.Fatal(view)
	}
}

func TestReplayAlertsUseReplayTimeAndKeepCumulativeCount(t *testing.T) {
	rule := data.AlertRule{ID: 1, Type: "keyword", Keyword: "慢"}
	var state replayState
	for i := 0; i < 5; i++ {
		state.advance(replayComment{Content: "慢", Timestamp: time.Unix(int64(i*61), 0)}, []data.AlertRule{rule}, nil, i+1, "round")
	}
	if state.AlertCount != 5 || len(state.Alerts) != 3 {
		t.Fatalf("alerts=%d visible=%d", state.AlertCount, len(state.Alerts))
	}
	count := state.AlertCount
	state.advance(replayComment{Content: "慢", Timestamp: time.Unix(4*61+1, 0)}, []data.AlertRule{rule}, nil, 6, "round")
	if state.AlertCount != count {
		t.Fatal("virtual cooldown ignored")
	}
}
