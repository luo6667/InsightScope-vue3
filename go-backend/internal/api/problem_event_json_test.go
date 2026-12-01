package api

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"insightscope/go-backend/internal/data"
)

func TestProblemEventJSONMatchesBrowserContract(t *testing.T) {
	actor := uint64(7)
	event := data.ProblemEvent{ID: 3, ProblemID: 2, Kind: "update", Detail: "已指派处理", ActorID: &actor, CreatedAt: time.Date(2026, 12, 1, 1, 0, 0, 0, time.UTC)}
	encoded, err := json.Marshal(event)
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{`"id":3`, `"problemId":2`, `"kind":"update"`, `"detail":"已指派处理"`, `"actorId":7`, `"createdAt":"2026-12-01T01:00:00Z"`} {
		if !strings.Contains(string(encoded), field) {
			t.Fatalf("missing %s in %s", field, encoded)
		}
	}
}
