package tasks

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/hibiken/asynq"
)

func TestQueuePayloadContainsOnlyIdentifier(t *testing.T) {
	task, err := Analysis(42)
	if err != nil {
		t.Fatal(err)
	}
	if task.Type() != AnalysisType || string(task.Payload()) != `{"jobId":42}` {
		t.Fatalf("analysis task: %s %s", task.Type(), task.Payload())
	}
	var payload map[string]any
	if err := json.Unmarshal(task.Payload(), &payload); err != nil {
		t.Fatal(err)
	}
	if len(payload) != 1 {
		t.Fatalf("unexpected queue payload: %+v", payload)
	}
	if _, err := Analysis(0); err == nil {
		t.Fatal("zero job ID accepted")
	}
}

func TestWorkflowQueueRecoversArchivedTaskWithoutDuplicatingPendingTask(t *testing.T) {
	redis := miniredis.RunT(t)
	options := asynq.RedisClientOpt{Addr: redis.Addr()}
	queue := asynq.NewClient(options)
	defer queue.Close()
	inspector := asynq.NewInspector(options)
	defer inspector.Close()
	client := Client{Queue: queue, WorkflowInspector: inspector}
	for range 2 {
		if err := client.EnqueueWorkflow(context.Background(), 42); err != nil {
			t.Fatal(err)
		}
	}
	rows, err := inspector.ListPendingTasks("workflow")
	if err != nil || len(rows) != 1 || string(rows[0].Payload) != `{"jobId":42}` {
		t.Fatalf("pending=%v error=%v", rows, err)
	}
	if err := inspector.ArchiveTask("workflow", "workflow-42"); err != nil {
		t.Fatal(err)
	}
	if err := client.EnqueueWorkflow(context.Background(), 42); err != nil {
		t.Fatal(err)
	}
	info, err := inspector.GetTaskInfo("workflow", "workflow-42")
	if err != nil || info.State != asynq.TaskStatePending {
		t.Fatalf("recovery info=%+v error=%v", info, err)
	}
}
