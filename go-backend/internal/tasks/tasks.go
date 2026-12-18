package tasks

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"time"

	"github.com/hibiken/asynq"
)

const AnalysisType = "analysis:run"
const FeedType = "feed:pull"
const ImportType = "import:run"
const WorkflowType = "workflow:run"
const WikiType = "wiki:generate"

type WikiEnqueuer interface {
	EnqueueWiki(context.Context, uint64, uint32) error
}

type WikiPayload struct {
	PageID  uint64 `json:"pageId"`
	Attempt uint32 `json:"attempt"`
}

func (c Client) EnqueueWiki(ctx context.Context, pageID uint64, attempt uint32) error {
	payload, err := json.Marshal(WikiPayload{PageID: pageID, Attempt: attempt})
	if err != nil {
		return err
	}
	id := "wiki-" + strconv.FormatUint(pageID, 10) + "-" + strconv.FormatUint(uint64(attempt), 10)
	_, err = c.Queue.EnqueueContext(ctx, asynq.NewTask(WikiType, payload), asynq.Queue("wiki"), asynq.TaskID(id), asynq.Timeout(4*time.Minute), asynq.MaxRetry(2))
	if errors.Is(err, asynq.ErrTaskIDConflict) {
		return nil
	}
	return err
}

type WorkflowEnqueuer interface {
	EnqueueWorkflow(context.Context, uint64) error
}

func (c Client) EnqueueWorkflow(ctx context.Context, jobID uint64) error {
	if jobID == 0 {
		return errors.New("job ID is required")
	}
	payload, err := json.Marshal(AnalysisPayload{JobID: jobID})
	if err != nil {
		return err
	}
	_, err = c.Queue.EnqueueContext(ctx, asynq.NewTask(WorkflowType, payload), asynq.Queue("workflow"), asynq.TaskID("workflow-"+strconv.FormatUint(jobID, 10)), asynq.Timeout(24*time.Hour), asynq.MaxRetry(3))
	if errors.Is(err, asynq.ErrTaskIDConflict) {
		if c.WorkflowInspector != nil {
			id := "workflow-" + strconv.FormatUint(jobID, 10)
			info, inspectErr := c.WorkflowInspector.GetTaskInfo("workflow", id)
			if inspectErr != nil {
				return inspectErr
			}
			// A persisted pending/running job must also recover after queue retry exhaustion.
			if info.State == asynq.TaskStateArchived {
				return c.WorkflowInspector.RunTask("workflow", id)
			}
		}
		return nil
	}
	return err
}

type AnalysisPayload struct {
	JobID uint64 `json:"jobId"`
}
type FeedPayload struct {
	DatasetID uint64 `json:"datasetId"`
}
type ImportPayload struct {
	JobID uint64 `json:"jobId"`
}

func Analysis(jobID uint64) (*asynq.Task, error) {
	if jobID == 0 {
		return nil, errors.New("job ID is required")
	}
	data, err := json.Marshal(AnalysisPayload{JobID: jobID})
	if err != nil {
		return nil, err
	}
	return asynq.NewTask(AnalysisType, data), nil
}

func Feed(datasetID uint64) (*asynq.Task, error) {
	if datasetID == 0 {
		return nil, errors.New("dataset ID is required")
	}
	data, err := json.Marshal(FeedPayload{DatasetID: datasetID})
	if err != nil {
		return nil, err
	}
	return asynq.NewTask(FeedType, data), nil
}

func Import(jobID uint64) (*asynq.Task, error) {
	if jobID == 0 {
		return nil, errors.New("job ID is required")
	}
	data, err := json.Marshal(ImportPayload{JobID: jobID})
	if err != nil {
		return nil, err
	}
	return asynq.NewTask(ImportType, data), nil
}

type Enqueuer interface {
	EnqueueAnalysis(context.Context, uint64) error
}

type FeedEnqueuer interface {
	EnqueueFeed(context.Context, uint64) error
}
type ImportEnqueuer interface {
	EnqueueImport(context.Context, uint64) error
}

type Client struct {
	Queue             *asynq.Client
	WorkflowInspector *asynq.Inspector
}

func (c Client) EnqueueAnalysis(ctx context.Context, jobID uint64) error {
	task, err := Analysis(jobID)
	if err != nil {
		return err
	}
	_, err = c.Queue.EnqueueContext(ctx, task, asynq.Queue("analysis"), asynq.MaxRetry(3), asynq.TaskID("analysis-"+strconv.FormatUint(jobID, 10)))
	if errors.Is(err, asynq.ErrTaskIDConflict) {
		return nil
	}
	return err
}

func (c Client) EnqueueFeed(ctx context.Context, datasetID uint64) error {
	task, err := Feed(datasetID)
	if err != nil {
		return err
	}
	_, err = c.Queue.EnqueueContext(ctx, task, asynq.Queue("feed"), asynq.MaxRetry(3), asynq.Unique(55*time.Second))
	if errors.Is(err, asynq.ErrDuplicateTask) {
		return nil
	}
	return err
}

func (c Client) EnqueueImport(ctx context.Context, jobID uint64) error {
	task, err := Import(jobID)
	if err != nil {
		return err
	}
	_, err = c.Queue.EnqueueContext(ctx, task, asynq.Queue("import"), asynq.MaxRetry(0))
	return err
}
