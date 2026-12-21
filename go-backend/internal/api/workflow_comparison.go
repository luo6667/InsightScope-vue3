package api

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"insightscope/go-backend/internal/analysis"
	"insightscope/go-backend/internal/data"
	"insightscope/go-backend/internal/wiki"
)

const pageComparisonLimit = 20

var errComparisonSamples = errors.New("至少需要 5 条不同的人工已评估评论才能抽取对照样本")
var errComparisonReferences = errors.New("没有找到适合归类对照的参考资料")
var errComparisonWiki = errors.New("所选 Wiki 当前不可用于对照，请重新选择当前数据集的已发布 Wiki")

type workflowComparisonArm struct {
	ElapsedMS      int64              `json:"elapsedMs"`
	Requests       int                `json:"requests"`
	FailedRequests int                `json:"failedRequests"`
	Valid          int                `json:"valid"`
	Correct        int                `json:"correct"`
	UsageRequests  int                `json:"usageRequests"`
	Usage          workflowTokenUsage `json:"usage"`
	decisions      []workflowComparisonDecision
}

type workflowComparisonDecision struct {
	CommentID  uint64
	Prediction string
	Correct    bool
}

type workflowComparison struct {
	SampleSize      int                   `json:"sampleSize"`
	EnrichedBatches int                   `json:"enrichedBatches"`
	AlternateSample bool                  `json:"alternateSample,omitempty"`
	WikiTitle       string                `json:"wikiTitle,omitempty"`
	Baseline        workflowComparisonArm `json:"baseline"`
	Enhanced        workflowComparisonArm `json:"enhanced"`
}

type workflowComparisonEvent struct {
	Total     int                 `json:"total,omitempty"`
	Completed int                 `json:"completed"`
	Result    *workflowComparison `json:"result,omitempty"`
	Error     string              `json:"error,omitempty"`
}

type workflowComparisonRequest struct {
	prompt string
	input  map[string]any
}

type workflowComparisonBatch struct {
	items    []data.WorkflowItem
	enhanced workflowComparisonRequest
}

// Compare against held-out human decisions without persisting predictions or changing assignments.
func (s Server) runWorkflowComparison(ctx context.Context, datasetID string, wikiID uint64, cfg analysis.AIConfig, limit int, progress func(completed, total int)) (workflowComparison, error) {
	db := s.DB.WithContext(ctx)
	var result workflowComparison
	var cards []data.ProblemCard
	if err := db.Where("datasetId = ? AND mergedInto IS NULL", datasetID).Find(&cards).Error; err != nil {
		return result, err
	}
	titles := make(map[uint64]string)
	for _, card := range cards {
		if card.Kind == "problem" {
			titles[card.ID] = card.Title
		}
	}
	if wikiID != 0 {
		batches, labels, result, err := prepareWikiComparison(db, datasetID, wikiID, cards, titles, limit)
		if err != nil {
			return result, err
		}
		return s.executeWorkflowComparison(ctx, cfg, cards, titles, labels, batches, result, progress)
	}
	var reviewed []data.EvaluationPrediction
	if err := workflowReviewedComments(db, datasetID).
		Select("ep.commentId, ep.content, ep.goldKind, ep.goldProblemId, ep.goldTitle").
		Order("ep.reviewedAt DESC, ep.id DESC").Limit(1000).Find(&reviewed).Error; err != nil {
		return result, err
	}
	eligible := workflowComparisonEligible(reviewed, titles)
	if len(eligible) < 5 {
		return result, errComparisonSamples
	}
	loadStart := time.Now()
	references, err := loadWorkflowReferences(db, datasetID, nil)
	if err != nil {
		return result, err
	}
	result.Enhanced.ElapsedMS = time.Since(loadStart).Milliseconds()
	var batches []workflowComparisonBatch
	var labels map[uint64]data.EvaluationPrediction
	// Try another fixed partition only when the first has no reference coverage.
	// Choose before calling the model, without using any prediction or accuracy result.
	for partition := 0; partition < 3; partition++ {
		if ctx.Err() != nil {
			return result, ctx.Err()
		}
		start := time.Now()
		items, heldOut := workflowComparisonHoldout(eligible, limit, partition)
		if len(items) < 2 {
			continue
		}
		texts := make(map[string]bool, len(items))
		for _, item := range items {
			texts[normalizeWorkflowText(item.Content)] = true
		}
		kept := make([]workflowReference, 0, len(references))
		for _, ref := range references {
			if _, sampled := heldOut[ref.commentID]; ref.Source != "reviewed_example" || (!sampled && !texts[ref.normalized]) {
				kept = append(kept, ref)
			}
		}
		batches = batches[:0]
		for offset := 0; offset < len(items); offset += workflowBatchSize {
			b := workflowComparisonBatch{items: items[offset:min(offset+workflowBatchSize, len(items))]}
			prompt, input := workflowClassificationInput(b.items, cards, kept)
			b.enhanced = workflowComparisonRequest{prompt, input}
			if input["references"] != nil {
				result.EnrichedBatches++
			}
			batches = append(batches, b)
		}
		result.Enhanced.ElapsedMS += time.Since(start).Milliseconds()
		if result.EnrichedBatches > 0 {
			result.SampleSize, labels = len(items), heldOut
			result.AlternateSample = partition != 0
			break
		}
	}
	if result.EnrichedBatches == 0 {
		wikiCount := 0
		for _, ref := range references {
			if ref.Source == "wiki" {
				wikiCount++
			}
		}
		if wikiCount == 0 {
			return result, fmt.Errorf("%w。当前数据集没有可作为参考的已发布问题 Wiki，抽样评论也没有匹配到其他人工确认样例。本次未调用模型", errComparisonReferences)
		}
		return result, fmt.Errorf("%w。当前数据集有 %d 篇已发布问题 Wiki，但抽样评论没有匹配到相关 Wiki 或其他人工确认样例。请先核对几条与 Wiki 问题相关的不同评论，再运行对照。本次未调用模型", errComparisonReferences, wikiCount)
	}
	return s.executeWorkflowComparison(ctx, cfg, cards, titles, labels, batches, result, progress)
}

func (s Server) executeWorkflowComparison(ctx context.Context, cfg analysis.AIConfig, cards []data.ProblemCard, titles map[uint64]string, labels map[uint64]data.EvaluationPrediction, batches []workflowComparisonBatch, result workflowComparison, progress func(completed, total int)) (workflowComparison, error) {
	arms := [2]*workflowComparisonArm{&result.Baseline, &result.Enhanced}
	total := len(batches) * len(arms)
	completed := 0
	progress(completed, total)
	for batchIndex, b := range batches {
		start := time.Now()
		prompt, input := workflowClassificationInput(b.items, cards, nil)
		requests := [2]workflowComparisonRequest{{prompt, input}, b.enhanced}
		result.Baseline.ElapsedMS += time.Since(start).Milliseconds()
		// Alternate the order to reduce warm-up and rate-limit bias.
		for n := range arms {
			if ctx.Err() != nil {
				return result, ctx.Err()
			}
			i := (n + batchIndex) % len(arms)
			arm, req := arms[i], requests[i]
			start := time.Now()
			raw, usage, modelErr := s.workflowChatWithUsage(ctx, cfg, req.prompt, req.input, 4000)
			arm.ElapsedMS += time.Since(start).Milliseconds()
			arm.Requests++
			if usage != nil && (usage.Prompt > 0 || usage.Completion > 0 || usage.Total > 0) {
				arm.UsageRequests++
				arm.Usage.Prompt += usage.Prompt
				arm.Usage.Completion += usage.Completion
				if usage.Total > 0 {
					arm.Usage.Total += usage.Total
				} else {
					arm.Usage.Total += usage.Prompt + usage.Completion
				}
			}
			if modelErr != nil {
				arm.FailedRequests++
			} else {
				predictions := parseWorkflowSuggestions(raw, b.items, cards)
				arm.Valid += len(predictions)
				for _, item := range b.items {
					suggestion := predictions[fmt.Sprint(item.CommentID)]
					correct := workflowComparisonCorrect(suggestion, labels[item.CommentID], titles)
					if correct {
						arm.Correct++
					}
					prediction := suggestion.Kind
					if id, err := strconv.ParseUint(suggestion.ProblemID, 10, 64); err == nil && titles[id] != "" {
						prediction = titles[id]
					} else if suggestion.NewTitle != "" {
						prediction = suggestion.NewTitle
					}
					arm.decisions = append(arm.decisions, workflowComparisonDecision{item.CommentID, prediction, correct})
				}
			}
			completed++
			progress(completed, total)
		}
	}
	return result, nil
}

func comparisonWikiPages(db *gorm.DB, datasetID string) *gorm.DB {
	return db.Table("wiki_pages AS w").
		Joins("JOIN problem_cards p ON p.id = w.problem_card_id").
		Where("p.datasetId = ? AND p.mergedInto IS NULL AND p.kind = ? AND w.status = ?", datasetID, "problem", wiki.Published)
}

func prepareWikiComparison(db *gorm.DB, datasetID string, wikiID uint64, cards []data.ProblemCard, titles map[uint64]string, limit int) ([]workflowComparisonBatch, map[uint64]data.EvaluationPrediction, workflowComparison, error) {
	start := time.Now()
	var result workflowComparison
	var page data.WikiPage
	err := comparisonWikiPages(db, datasetID).Select("w.id, w.problem_card_id, w.title, w.symptoms, w.impact").
		Where("w.id = ?", wikiID).Take(&page).Error
	if errors.Is(err, gorm.ErrRecordNotFound) || (err == nil && titles[page.ProblemCardID] == "") {
		return nil, nil, result, errComparisonWiki
	}
	if err != nil {
		return nil, nil, result, err
	}

	eligible, err := wikiComparisonCandidates(db, datasetID, page.ProblemCardID, titles)
	if err != nil {
		return nil, nil, result, err
	}
	if len(eligible) < 2 {
		return nil, nil, result, fmt.Errorf("%w。该 Wiki 对应的问题目前有 %d 条可用评论，至少需要 2 条不同的人工已评估评论。本次未调用模型", errComparisonWiki, len(eligible))
	}
	eligible = eligible[:min(limit, len(eligible))]
	labels := make(map[uint64]data.EvaluationPrediction, len(eligible))
	items := make([]data.WorkflowItem, 0, len(eligible))
	for _, row := range eligible {
		labels[row.CommentID] = row
		items = append(items, data.WorkflowItem{CommentID: row.CommentID, Content: row.Content})
	}

	var batches []workflowComparisonBatch
	for offset := 0; offset < len(items); offset += workflowBatchSize {
		batchItems := items[offset:min(offset+workflowBatchSize, len(items))]
		ref := workflowWikiReference(page)
		for _, item := range batchItems {
			ref.For = append(ref.For, fmt.Sprint(item.CommentID))
		}
		prompt, input := workflowClassificationInputWithReferences(batchItems, cards, []workflowReference{ref})
		batches = append(batches, workflowComparisonBatch{batchItems, workflowComparisonRequest{prompt, input}})
	}
	result.SampleSize = len(items)
	result.EnrichedBatches = len(batches)
	result.WikiTitle = page.Title
	result.Enhanced.ElapsedMS = time.Since(start).Milliseconds()
	return batches, labels, result, nil
}

func workflowComparisonEligible(reviewed []data.EvaluationPrediction, titles map[uint64]string) []data.EvaluationPrediction {
	seen := make(map[uint64]bool)
	seenText := make(map[string]bool)
	var eligible []data.EvaluationPrediction
	for _, row := range reviewed {
		if seen[row.CommentID] {
			continue
		}
		seen[row.CommentID] = true
		normalized := normalizeWorkflowText(row.Content)
		if normalized == "" || seenText[normalized] {
			continue
		}
		if row.GoldKind == "problem" && (row.GoldProblemID != nil && titles[*row.GoldProblemID] == "" ||
			row.GoldProblemID == nil && strings.TrimSpace(row.GoldTitle) == "") {
			continue
		}
		seenText[normalized] = true
		eligible = append(eligible, row)
	}
	return eligible
}

func workflowComparisonHoldout(eligible []data.EvaluationPrediction, limit, partition int) ([]data.WorkflowItem, map[uint64]data.EvaluationPrediction) {
	var items []data.WorkflowItem
	labels := make(map[uint64]data.EvaluationPrediction)
	for i := range min(limit, (len(eligible)+2)/3) {
		row := eligible[(partition+i*3)%len(eligible)]
		items = append(items, data.WorkflowItem{CommentID: row.CommentID, Content: row.Content})
		labels[row.CommentID] = row
	}
	return items, labels
}

func workflowComparisonCorrect(prediction workflowSuggestion, gold data.EvaluationPrediction, titles map[uint64]string) bool {
	if prediction.Kind == "" || prediction.Kind != gold.GoldKind {
		return false
	}
	if gold.GoldKind != "problem" {
		return true
	}
	if gold.GoldProblemID != nil {
		return prediction.ProblemID == fmt.Sprint(*gold.GoldProblemID) || strings.EqualFold(prediction.NewTitle, titles[*gold.GoldProblemID])
	}
	if prediction.ProblemID != "" {
		id, err := strconv.ParseUint(prediction.ProblemID, 10, 64)
		return err == nil && strings.EqualFold(titles[id], gold.GoldTitle)
	}
	return strings.EqualFold(prediction.NewTitle, gold.GoldTitle)
}

func (s Server) comparisonDataset(c *gin.Context) (string, bool) {
	id, ok := feedID(c)
	if !ok {
		return "", false
	}
	datasetID := fmt.Sprint(id)
	for _, permission := range []string{permView, permAnalysis, permProblems} {
		if s.permissionDenied(c, datasetID, permission) {
			return "", false
		}
	}
	return datasetID, true
}

func (s Server) listComparisonWiki(c *gin.Context) {
	datasetID, ok := s.comparisonDataset(c)
	if !ok {
		return
	}
	pages := []struct {
		ID    uint64 `json:"id,string"`
		Title string `json:"title"`
	}{}
	if err := comparisonWikiPages(s.DB.WithContext(c.Request.Context()), datasetID).Select("w.id, w.title").
		Order("w.title ASC, w.id ASC").Scan(&pages).Error; err != nil {
		wikiError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"pages": pages})
}

func (s Server) compareWorkflowClassification(c *gin.Context) {
	datasetID, ok := s.comparisonDataset(c)
	if !ok {
		return
	}
	var wikiID uint64
	if raw := c.Query("wikiId"); raw != "" {
		var err error
		wikiID, err = strconv.ParseUint(raw, 10, 64)
		if err != nil || wikiID == 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Wiki ID 不合法"})
			return
		}
	}
	cfg, ok := workflowConfig(c)
	if !ok {
		return
	}
	ctx := c.Request.Context()
	events := make(chan workflowComparisonEvent)
	send := func(event workflowComparisonEvent) {
		select {
		case events <- event:
		case <-ctx.Done():
		}
	}
	go func() {
		defer close(events)
		result, err := s.runWorkflowComparison(ctx, datasetID, wikiID, cfg, pageComparisonLimit, func(completed, total int) {
			send(workflowComparisonEvent{Completed: completed, Total: total})
		})
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			message := "归类对照未能完成，请重试"
			if errors.Is(err, errComparisonSamples) || errors.Is(err, errComparisonReferences) || errors.Is(err, errComparisonWiki) {
				message = err.Error()
			} else {
				log.Printf("[workflow] comparison for dataset %s: %v", datasetID, err)
			}
			send(workflowComparisonEvent{Error: message})
			return
		}
		send(workflowComparisonEvent{Result: &result})
	}()

	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-store")
	c.Header("X-Accel-Buffering", "no")
	c.Status(http.StatusOK)
	c.Writer.Flush()
	heartbeat := time.NewTicker(10 * time.Second)
	defer heartbeat.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case event, open := <-events:
			if !open {
				return
			}
			c.SSEvent("message", event)
			c.Writer.Flush()
		case <-heartbeat.C:
			if _, err := io.WriteString(c.Writer, ": keepalive\n\n"); err != nil {
				return
			}
			c.Writer.Flush()
		}
	}
}
