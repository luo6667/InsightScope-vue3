package realtime

import (
	"encoding/json"
	"testing"
)

func TestRealtimeEventEnvelopeRejectsUnknownEventsAndRooms(t *testing.T) {
	valid := Event{DatasetID: "12", Name: "analysis:progress", Payload: json.RawMessage(`{"processed":5}`)}
	if !valid.valid() {
		t.Fatal("valid existing client event rejected")
	}
	for _, bad := range []Event{
		{DatasetID: "dataset:12", Name: valid.Name, Payload: valid.Payload},
		{DatasetID: "12", Name: "api-key", Payload: valid.Payload},
		{DatasetID: "12", Name: valid.Name, Payload: json.RawMessage(`{"broken":`)},
		{DatasetID: "12", Name: "replay:update", Payload: valid.Payload},
		{DatasetID: "12", UserID: "0", Name: "replay:update", Payload: valid.Payload},
		{DatasetID: "12", UserID: "user:7", Name: "replay:update", Payload: valid.Payload},
		{DatasetID: "12", UserID: "7", Name: "comment:stream", Payload: valid.Payload},
	} {
		if bad.valid() {
			t.Fatalf("accepted invalid realtime event: %+v", bad)
		}
	}
}

func TestReplayEventRequiresPrivateUserRoom(t *testing.T) {
	event := Event{DatasetID: "12", UserID: "7", Name: "replay:update", Payload: json.RawMessage(`{"inflow":1}`)}
	if !event.valid() {
		t.Fatal("private replay event rejected")
	}
	if err := (Publisher{}).Publish(t.Context(), "12", "replay:update", map[string]int{"inflow": 1}); err == nil {
		t.Fatal("replay was allowed in a public dataset room")
	}
	if err := (Publisher{}).PublishReplay(t.Context(), "12", "0", map[string]int{"inflow": 1}); err == nil {
		t.Fatal("anonymous private replay accepted")
	}
}

func TestPublisherRejectsInvalidEventBeforeRedis(t *testing.T) {
	err := (Publisher{}).Publish(t.Context(), "not-an-id", "analysis:progress", map[string]int{"processed": 5})
	if err == nil {
		t.Fatal("invalid dataset room should not be published")
	}
}
