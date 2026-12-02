package api

import (
	"context"
	"fmt"
	"gorm.io/gorm"
	"sync"
	"testing"
	"time"

	"insightscope/go-backend/internal/data"
)

type replayStreamRecorder struct {
	mu        sync.Mutex
	snapshots []replaySnapshot
	owners    []string
}

func (r *replayStreamRecorder) PublishReplay(_ context.Context, _ string, owner string, payload any) error {
	view, ok := payload.(replaySnapshot)
	if !ok {
		return fmt.Errorf("unexpected replay payload")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.snapshots = append(r.snapshots, view)
	r.owners = append(r.owners, owner)
	return nil
}

func TestReplayPublishesEveryCommittedCommentMySQL(t *testing.T) {
	db := workflowTestDB(t)
	_, dataset := workflowFixture(t, db)
	addWorkflowComments(t, db, dataset, "第一条", "第二条", "第三条")
	user := data.User{Username: fmt.Sprintf("stream-%d", time.Now().UnixNano()), Role: "admin", Active: true, PasswordHash: "unused-fixture"}
	if err := db.Create(&user).Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Delete(&user) })
	recorder := &replayStreamRecorder{}
	player := &Simulator{DB: db, Events: recorder}
	row := data.ReplaySession{DatasetID: dataset, UserID: user.ID, State: "{}", Rules: "[]"}
	if err := db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&row).Error; err != nil {
			return err
		}
		if err := snapshotReplay(tx, &row, 1); err != nil {
			return err
		}
		row.Owner = "manual-stream"
		return tx.Save(&row).Error
	}); err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 3; i++ {
		if _, _, err := player.tick(context.Background(), row.ID, row.Generation, "manual-stream", true); err != nil {
			t.Fatal(err)
		}
	}
	recorder.mu.Lock()
	defer recorder.mu.Unlock()
	if len(recorder.snapshots) != 3 {
		t.Fatalf("got %d streamed updates", len(recorder.snapshots))
	}
	for i, view := range recorder.snapshots {
		if view.Inflow != i+1 || recorder.owners[i] != fmt.Sprint(user.ID) || len(view.LiveComments) != i+1 {
			t.Fatalf("stream skipped a comment: %+v", view)
		}
		if i > 0 && view.Revision <= recorder.snapshots[i-1].Revision {
			t.Fatal("stream revision did not advance")
		}
	}
	if recorder.snapshots[2].Status != "completed" {
		t.Fatal("last streamed update lost completion")
	}
}
