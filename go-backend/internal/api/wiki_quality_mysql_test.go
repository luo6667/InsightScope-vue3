package api

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/hibiken/asynq"

	"insightscope/go-backend/internal/analysis"
	"insightscope/go-backend/internal/data"
	"insightscope/go-backend/internal/tasks"
)

type wikiQualityQueue struct{ payload tasks.WikiPayload }

func (queue *wikiQualityQueue) EnqueueWiki(_ context.Context, id uint64, attempt uint32) error {
	queue.payload = tasks.WikiPayload{PageID: id, Attempt: attempt}
	return nil
}

type wikiQualitySample struct {
	title    string
	note     string
	comments [][]string
}

func wikiQualitySamples(t *testing.T) []wikiQualitySample {
	t.Helper()
	themes := []string{"支付与退款", "物流与配送", "客服与售后", "价格与促销"}
	var samples []wikiQualitySample
	for index, file := range []string{"before.csv", "after.csv"} {
		input, err := os.Open(filepath.Join("..", "..", "demo-data", "after-sales", file))
		if err != nil {
			t.Fatal(err)
		}
		rows, err := csv.NewReader(input).ReadAll()
		input.Close()
		if err != nil {
			t.Fatal(err)
		}
		for theme, title := range themes {
			prefix := fmt.Sprintf("DEMO-%d-%d-", theme+1, index+1)
			sample := wikiQualitySample{title: title + []string{"（调整前）", "（调整后）"}[index]}
			for _, row := range rows[1:] {
				if len(row) == 6 && strings.HasPrefix(row[4], prefix) {
					sample.comments = append(sample.comments, row)
				}
			}
			if len(sample.comments) == 0 {
				t.Fatalf("missing demo cohort %s", prefix)
			}
			samples = append(samples, sample)
		}
	}
	for _, theme := range []int{0, 2} {
		samples = append(samples, wikiQualitySample{
			title:    themes[theme] + "（调整前后）",
			note:     "演示：虚构售后流程调整于 2026-11-20 生效",
			comments: append(append([][]string{}, samples[theme].comments...), samples[theme+4].comments...),
		})
	}
	return samples
}

// TestWikiDemoQualityMySQL is opt-in. It sends only synthetic comments from the
// checked-in demo CSVs, using a caller-supplied BYOK model. The report preserves
// the evidence and output for human scoring.
func TestWikiDemoQualityMySQL(t *testing.T) {
	samples := wikiQualitySamples(t)
	if len(samples) != 10 {
		t.Fatalf("expected ten samples, found %d", len(samples))
	}
	if os.Getenv("WIKI_DEMO_REAL_MODEL") != "1" {
		t.Skip("requires explicit opt-in to call a BYOK model for ten synthetic drafts")
	}
	cfg := analysis.AIConfig{
		BaseURL: os.Getenv("WIKI_DEMO_BASE_URL"), APIKey: os.Getenv("WIKI_DEMO_API_KEY"),
		Model: os.Getenv("WIKI_DEMO_MODEL"), Temperature: 0.2,
	}
	if cfg.BaseURL == "" || cfg.APIKey == "" || cfg.Model == "" {
		t.Fatal("missing opt-in Wiki demo model configuration")
	}
	db := workflowTestDB(t)
	s, dataset := workflowFixture(t, db)
	queue := &wikiQualityQueue{}
	s.WikiQueue = queue
	if err := db.Model(&data.Dataset{}).Where("id = ?", dataset).Update("type", "synthetic").Error; err != nil {
		t.Fatal(err)
	}

	type record struct {
		Case          string        `json:"case"`
		ExpectedCount int           `json:"expected_feedback_count"`
		SourceNote    string        `json:"source_note"`
		ModelInput    wikiFactInput `json:"model_input"`
		BlankFields   []string      `json:"blank_fields"`
		CountsMatch   bool          `json:"counts_match"`
		RootMatches   bool          `json:"root_matches"`
		EditCount     *int          `json:"edits_needed_to_publish"`
		Page          data.WikiPage `json:"page"`
	}
	report := make([]record, 0, len(samples))
	resolved := time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)
	for _, sample := range samples {
		card := data.ProblemCard{DatasetID: dataset, Title: sample.title, Note: sample.note, Kind: "problem", Status: "resolved", ResolvedAt: &resolved}
		if err := db.Create(&card).Error; err != nil {
			t.Fatal(err)
		}
		comments := make([]data.Comment, 0, len(sample.comments))
		for _, row := range sample.comments {
			timestamp, err := time.Parse(time.RFC3339, row[5])
			if err != nil {
				t.Fatal(err)
			}
			comments = append(comments, data.Comment{DatasetID: dataset, Content: row[0], Platform: row[2],
				Sentiment: row[3], SourceID: row[4] + "-" + strconv.FormatUint(card.ID, 10), Timestamp: timestamp, Analyzed: true})
		}
		if err := db.CreateInBatches(comments, 100).Error; err != nil {
			t.Fatal(err)
		}
		links := make([]data.ProblemCommentLink, 0, len(comments))
		for _, comment := range comments {
			links = append(links, data.ProblemCommentLink{ProblemID: card.ID, CommentID: comment.ID, AssignedAt: resolved, Source: "manual"})
		}
		if err := db.CreateInBatches(links, 100).Error; err != nil {
			t.Fatal(err)
		}
		var generated struct{ ID string }
		wikiRequest(t, s, "POST", "/api/wiki/generate", map[string]any{"problem_card_id": fmt.Sprint(card.ID), "config": cfg}, 202, &generated)
		payload, err := json.Marshal(queue.payload)
		if err != nil {
			t.Fatal(err)
		}
		if err := s.HandleWiki(context.Background(), asynq.NewTask(tasks.WikiType, payload)); err != nil {
			t.Fatal(err)
		}
		var result struct{ Page data.WikiPage }
		wikiRequest(t, s, "GET", "/api/wiki/pages/id/"+generated.ID, nil, 200, &result)
		previous := result.Page
		facts, err := wikiFacts(db, previous, card)
		if err != nil {
			t.Fatal(err)
		}
		row := record{Case: sample.title, ExpectedCount: len(comments), SourceNote: sample.note, ModelInput: facts,
			CountsMatch: previous.FeedbackCount == int64(len(comments)) && previous.NegativeRatePeak == nil,
			RootMatches: previous.RootCause == sample.note, Page: previous, BlankFields: []string{}}
		for _, field := range []struct{ name, value string }{
			{"title", previous.Title}, {"symptoms", previous.Symptoms}, {"impact", previous.Impact},
			{"root_cause", previous.RootCause}, {"workaround", previous.Workaround}, {"resolution", previous.Resolution},
			{"standard_reply", previous.StandardReply}, {"module", previous.Module},
			{"introduced_version", previous.IntroducedVersion}, {"fixed_version", previous.FixedVersion},
			{"tags", strings.Join(previous.Tags, ",")},
		} {
			if strings.TrimSpace(field.value) == "" {
				row.BlankFields = append(row.BlankFields, field.name)
			}
		}
		report = append(report, row)
		if !row.CountsMatch || !row.RootMatches {
			t.Errorf("evidence mismatch: %s", sample.title)
		}
	}
	output := filepath.Join("..", "..", ".local", "wiki-demo-quality.json")
	if err := os.MkdirAll(filepath.Dir(output), 0755); err != nil {
		t.Fatal(err)
	}
	jsonReport, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(output, jsonReport, 0600); err != nil {
		t.Fatal(err)
	}
	t.Log("ten drafts recorded in .local/wiki-demo-quality.json, with edit counts awaiting human review")
}
