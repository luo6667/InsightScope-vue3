package api

import (
	"context"
	"os"
	"strconv"
	"testing"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
	"insightscope/go-backend/internal/ai"
	"insightscope/go-backend/internal/analysis"
)

// Both arms read the same reviewed comments and use the production request builder.
// This test never starts a job or writes to the source dataset.
func TestWorkflowClassificationComparison(t *testing.T) {
	dsn, datasetID := os.Getenv("WORKFLOW_COMPARE_DSN"), os.Getenv("WORKFLOW_COMPARE_DATASET_ID")
	cfg := analysis.AIConfig{
		BaseURL: os.Getenv("WORKFLOW_COMPARE_BASE_URL"),
		APIKey:  os.Getenv("WORKFLOW_COMPARE_API_KEY"),
		Model:   os.Getenv("WORKFLOW_COMPARE_MODEL"),
	}
	if dsn == "" || datasetID == "" || cfg.BaseURL == "" || cfg.APIKey == "" || cfg.Model == "" {
		t.Skip("set WORKFLOW_COMPARE_DSN, WORKFLOW_COMPARE_DATASET_ID and WORKFLOW_COMPARE_{BASE_URL,API_KEY,MODEL} to run the live comparison")
	}
	if id, err := strconv.ParseUint(datasetID, 10, 64); err != nil || id == 0 {
		t.Fatal("invalid WORKFLOW_COMPARE_DATASET_ID")
	}
	base, err := ai.PublicBaseURL(cfg.BaseURL)
	if err != nil {
		t.Fatal("invalid WORKFLOW_COMPARE_BASE_URL")
	}
	cfg.BaseURL = base
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal("could not connect to comparison database")
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal("could not get comparison database connection")
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	result, err := (Server{DB: db}).runWorkflowComparison(context.Background(), datasetID, 0, cfg, 100, func(_, _ int) {})
	if err != nil {
		t.Fatal(err)
	}
	for _, arm := range []struct {
		name string
		workflowComparisonArm
	}{{"baseline", result.Baseline}, {"with references", result.Enhanced}} {
		t.Logf("%s: elapsed=%dms requests=%d failures=%d valid=%d accuracy=%d/%d (%.1f%%) tokens(prompt/completion/total)=%d/%d/%d reported by %d/%d requests",
			arm.name, arm.ElapsedMS, arm.Requests, arm.FailedRequests, arm.Valid, arm.Correct, result.SampleSize, 100*float64(arm.Correct)/float64(result.SampleSize),
			arm.Usage.Prompt, arm.Usage.Completion, arm.Usage.Total, arm.UsageRequests, arm.Requests)
	}
	t.Logf("reference context used in %d/%d enhanced batches", result.EnrichedBatches, result.Enhanced.Requests)
}
