package api

import (
	"context"
	"os"
	"strconv"
	"testing"
	"time"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
	"insightscope/go-backend/internal/ai"
	"insightscope/go-backend/internal/analysis"
	"insightscope/go-backend/internal/data"
)

func TestPortfolioLiveComparison(t *testing.T) {
	dsn, datasetID := os.Getenv("WORKFLOW_COMPARE_DSN"), os.Getenv("WORKFLOW_COMPARE_DATASET_ID")
	key, model := os.Getenv("WORKFLOW_COMPARE_API_KEY"), os.Getenv("WORKFLOW_COMPARE_MODEL")
	planOnly := os.Getenv("PORTFOLIO_COMPARE_PLAN") == "1"
	if !planOnly && os.Getenv("PORTFOLIO_LIVE_COMPARE") != "1" {
		t.Skip("requires explicit portfolio live comparison configuration")
	}
	if dsn == "" || datasetID == "" {
		t.Fatal("missing comparison database or dataset")
	}
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal("cannot open comparison database")
	}
	conn, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	var dataset data.Dataset
	if err := db.Where("id = ? AND type = ? AND name = ?", datasetID, "synthetic", "虚构商城｜作品集演示（合成）").Take(&dataset).Error; err != nil {
		t.Fatal("only the dedicated synthetic portfolio dataset is allowed")
	}
	var cards []data.ProblemCard
	if err := db.Where("datasetId = ? AND kind = 'problem' AND mergedInto IS NULL", datasetID).Find(&cards).Error; err != nil {
		t.Fatal(err)
	}
	titles := make(map[uint64]string)
	for _, card := range cards {
		titles[card.ID] = card.Title
	}
	var reviewed []data.EvaluationPrediction
	if err := workflowReviewedComments(db, datasetID).Where("c.sourceId LIKE ?", "PORT-TEST-%").
		Select("ep.commentId, ep.content, ep.goldKind, ep.goldProblemId, ep.goldTitle").
		Order("c.id ASC, ep.reviewedAt DESC, ep.id DESC").Find(&reviewed).Error; err != nil {
		t.Fatal(err)
	}
	eligible := workflowComparisonEligible(reviewed, titles)
	if len(eligible) != 25 {
		t.Fatalf("expected 25 distinct predeclared holdout rows, got %d", len(eligible))
	}
	var referenceIDs []uint64
	if err := db.Model(&data.Comment{}).Where("datasetId = ? AND sourceId LIKE ?", datasetID, "PORT-REF-%").Pluck("id", &referenceIDs).Error; err != nil {
		t.Fatal(err)
	}
	refIDs := make(map[uint64]bool)
	for _, id := range referenceIDs {
		refIDs[id] = true
	}
	var minHoldout, latestWiki time.Time
	if err := db.Model(&data.Comment{}).Where("datasetId = ? AND sourceId LIKE ?", datasetID, "PORT-TEST-%").
		Select("MIN(createdAt)").Row().Scan(&minHoldout); err != nil {
		t.Fatal(err)
	}
	if err := comparisonWikiPages(db, datasetID).Select("MAX(w.published_at)").Row().Scan(&latestWiki); err != nil || !latestWiki.Before(minHoldout) {
		t.Fatalf("Wiki must predate held-out comments: %v", err)
	}
	refs, err := loadWorkflowReferences(db, datasetID, nil)
	if err != nil {
		t.Fatal(err)
	}
	older := make([]workflowReference, 0, len(refs))
	for _, ref := range refs {
		if ref.Source == "wiki" || refIDs[ref.commentID] {
			older = append(older, ref)
		}
	}
	items, gold := make([]data.WorkflowItem, 0, len(eligible)), make(map[uint64]data.EvaluationPrediction)
	for _, row := range eligible {
		items = append(items, data.WorkflowItem{CommentID: row.CommentID, Content: row.Content})
		gold[row.CommentID] = row
	}
	result := workflowComparison{SampleSize: len(items)}
	var batches []workflowComparisonBatch
	wikiCoverage, exampleCoverage := map[string]bool{}, map[string]bool{}
	for start := 0; start < len(items); start += workflowBatchSize {
		batch := items[start:min(start+workflowBatchSize, len(items))]
		selected := selectWorkflowReferences(batch, cards, older)
		if len(selected) > 0 {
			result.EnrichedBatches++
		}
		for _, ref := range selected {
			for _, id := range ref.For {
				if ref.Source == "wiki" {
					wikiCoverage[id] = true
				} else {
					exampleCoverage[id] = true
				}
			}
		}
		prompt, input := workflowClassificationInputWithReferences(batch, cards, selected)
		batches = append(batches, workflowComparisonBatch{items: batch, enhanced: workflowComparisonRequest{prompt, input}})
	}
	var covered int
	for _, item := range items {
		key := strconv.FormatUint(item.CommentID, 10)
		if wikiCoverage[key] || exampleCoverage[key] {
			covered++
		}
		if planOnly {
			t.Logf("plan %s wiki=%t manual=%t | %s", gold[item.CommentID].GoldTitle, wikiCoverage[key], exampleCoverage[key], item.Content)
		}
	}
	t.Logf("coverage any=%d wiki=%d manual=%d of %d", covered, len(wikiCoverage), len(exampleCoverage), len(items))
	if planOnly {
		return
	}
	base, err := ai.PublicBaseURL(os.Getenv("WORKFLOW_COMPARE_BASE_URL"))
	if err != nil || key == "" || model == "" {
		t.Fatal("invalid or missing comparison model configuration")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	config := analysis.AIConfig{BaseURL: base, APIKey: key, Model: model, Temperature: 0}
	result, err = (Server{DB: db}).executeWorkflowComparison(ctx, config, cards, titles, gold, batches, result, func(done, total int) {
		t.Logf("model request %d/%d", done, total)
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, arm := range []struct {
		name string
		workflowComparisonArm
	}{{"baseline", result.Baseline}, {"enhanced", result.Enhanced}} {
		t.Logf("%s correct=%d/%d valid=%d requests=%d failures=%d tokens=%d elapsed=%dms", arm.name, arm.Correct,
			result.SampleSize, arm.Valid, arm.Requests, arm.FailedRequests, arm.Usage.Total, arm.ElapsedMS)
		totals, correct := map[string]int{}, map[string]int{}
		for _, row := range gold {
			totals[row.GoldTitle]++
		}
		for _, decision := range arm.decisions {
			row := gold[decision.CommentID]
			if decision.Correct {
				correct[row.GoldTitle]++
			} else {
				t.Logf("%s miss %s | expected=%s predicted=%s", arm.name, row.Content, row.GoldTitle, decision.Prediction)
			}
		}
		for _, label := range []string{"配送超时", "退款到账慢", "优惠券无法使用", "好评", "暂不归类"} {
			t.Logf("%s %s %d/%d", arm.name, label, correct[label], totals[label])
		}
		if arm.FailedRequests != 0 {
			t.Errorf("%s had failed requests", arm.name)
		}
	}
}
