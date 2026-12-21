package main

import (
	"crypto/sha256"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"
	"insightscope/go-backend/internal/data"
	"insightscope/go-backend/internal/wiki"
)

const portfolioName = "虚构商城｜作品集演示（合成）"

var portfolioCategories = []string{"配送超时", "退款到账慢", "优惠券无法使用", "好评", "暂不归类"}
var portfolioPublishedAt = time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)

type portfolioCorpus struct {
	Reference map[string][]string
	Holdout   map[string][]string
}

func readPortfolio() (portfolioCorpus, error) {
	var corpus portfolioCorpus
	raw, err := os.ReadFile(filepath.Join("..", "docs", "yanshi", "data", "corpus.json"))
	if err != nil {
		return corpus, err
	}
	if err := json.Unmarshal(raw, &corpus); err != nil {
		return corpus, err
	}
	seen := make(map[string]bool)
	for _, group := range []map[string][]string{corpus.Reference, corpus.Holdout} {
		for _, kind := range portfolioCategories {
			if len(group[kind]) == 0 {
				return corpus, fmt.Errorf("缺少演示类别 %s", kind)
			}
			for _, text := range group[kind] {
				key := strings.ToLower(strings.Join(strings.Fields(text), ""))
				if key == "" || seen[key] {
					return corpus, fmt.Errorf("演示语料包含空文本或重复原文")
				}
				seen[key] = true
			}
		}
	}
	return corpus, nil
}

type portfolioRow struct {
	group, source, content, label, sentiment string
	at                                       time.Time
}

func portfolioRows(group string, contents map[string][]string, start time.Time) []portfolioRow {
	var rows []portfolioRow
	for _, label := range portfolioCategories {
		sentiment := "neg"
		if label == "好评" {
			sentiment = "pos"
		} else if label == "暂不归类" {
			sentiment = "neu"
		}
		for _, content := range contents[label] {
			n := len(rows) + 1
			rows = append(rows, portfolioRow{group, fmt.Sprintf("PORT-%s-%02d", group, n), content, label, sentiment, start.Add(time.Duration(n) * time.Minute)})
		}
	}
	return rows
}

func writePortfolio(directory string) error {
	corpus, err := readPortfolio()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(directory, 0755); err != nil {
		return err
	}
	write := func(name string, rows []portfolioRow) error {
		file, err := os.Create(filepath.Join(directory, name+".csv"))
		if err != nil {
			return err
		}
		records := [][]string{{"content", "author", "platform", "sentiment", "sourceId", "timestamp", "goldLabel"}}
		for _, row := range rows {
			records = append(records, []string{row.content, "合成演示用户", "虚构商城", row.sentiment, row.source, row.at.Format(time.RFC3339), row.label})
		}
		err = csv.NewWriter(file).WriteAll(records)
		closeErr := file.Close()
		if err != nil {
			return err
		}
		return closeErr
	}
	if err := write("reference", portfolioRows("REF", corpus.Reference, portfolioPublishedAt.Add(-24*time.Hour))); err != nil {
		return err
	}
	return write("holdout", portfolioRows("TEST", corpus.Holdout, portfolioPublishedAt.Add(24*time.Hour)))
}

func seedPortfolio(db *gorm.DB) (string, error) {
	corpus, err := readPortfolio()
	if err != nil {
		return "", err
	}
	var existing data.Dataset
	result := db.Where("name = ? AND type = ?", portfolioName, "synthetic").Limit(1).Find(&existing)
	if result.Error != nil {
		return "", result.Error
	}
	if existing.ID != 0 {
		return strconv.FormatUint(existing.ID, 10), nil
	}
	var datasetID string
	err = db.Transaction(func(tx *gorm.DB) error {
		product := data.Dataset{Name: portfolioName, Platform: "虚构商城", Type: "synthetic"}
		if err := tx.Create(&product).Error; err != nil {
			return err
		}
		datasetID = strconv.FormatUint(product.ID, 10)
		cards := make(map[string]data.ProblemCard)
		pages := make(map[string]data.WikiPage)
		for index, label := range portfolioCategories[:3] {
			card := data.ProblemCard{
				DatasetID: datasetID, Title: label, GroupKey: label, Kind: "problem", Status: "resolved", Priority: "medium",
				Note:       "合成处置记录：已核对" + label + "的处理流程，安排持续观察。",
				ResolvedAt: &portfolioPublishedAt, EffectiveAt: &portfolioPublishedAt,
			}
			if err := tx.Create(&card).Error; err != nil {
				return err
			}
			if err := tx.Create(&data.ProblemEvent{ProblemID: card.ID, Kind: "seed", Detail: card.Note, CreatedAt: portfolioPublishedAt}).Error; err != nil {
				return err
			}
			fields := data.WikiFields{Title: label, Symptoms: strings.Join(corpus.Reference[label], " "), Impact: "影响订单交付或结算体验。",
				Workaround: "核对订单记录后，再确认处理进度。", Resolution: card.Note, StandardReply: "请提供订单号，我们会核对记录并回复进展。",
				Tags: []string{"合成演示", label}, Module: "商城售后"}
			page := data.WikiPage{ProblemCardID: card.ID, Slug: fmt.Sprintf("portfolio-%s-%d", datasetID, index+1),
				Status: wiki.Published, WikiFields: fields, ContentMD: wiki.Render(fields), GenerationStatus: wiki.Ready,
				FeedbackCount: int64(len(corpus.Reference[label])), PublishedAt: &portfolioPublishedAt, ResolvedAt: &portfolioPublishedAt,
				CreatedAt: portfolioPublishedAt, UpdatedAt: portfolioPublishedAt}
			cards[label], pages[label] = card, page
		}
		run := data.EvaluationRun{DatasetID: datasetID, Source: "automation", Status: "completed", Model: "合成预置答案 · 非真实 AI 推理"}
		if err := tx.Create(&run).Error; err != nil {
			return err
		}
		references := portfolioRows("REF", corpus.Reference, portfolioPublishedAt.Add(-24*time.Hour))
		if _, err := seedPortfolioBatch(tx, datasetID, run.ID, cards, "reference.csv", references); err != nil {
			return err
		}
		for _, label := range portfolioCategories[:3] {
			page := pages[label]
			if err := tx.Create(&page).Error; err != nil {
				return err
			}
			pages[label] = page
		}
		testRows := portfolioRows("TEST", corpus.Holdout, portfolioPublishedAt.Add(24*time.Hour))
		comments, err := seedPortfolioBatch(tx, datasetID, run.ID, cards, "holdout.csv", testRows)
		if err != nil {
			return err
		}
		return seedPortfolioRecurrence(tx, datasetID, cards["配送超时"], pages["配送超时"], comments[0])
	})
	return datasetID, err
}

func seedPortfolioBatch(tx *gorm.DB, datasetID string, runID uint64, cards map[string]data.ProblemCard, filename string, rows []portfolioRow) ([]data.Comment, error) {
	batch := data.ImportBatch{DatasetID: datasetID, FileName: filename, TotalCount: len(rows), AddedCount: len(rows), ErrorsJSON: "[]", CreatedAt: rows[0].at}
	if err := tx.Create(&batch).Error; err != nil {
		return nil, err
	}
	comments := make([]data.Comment, 0, len(rows))
	for index, row := range rows {
		comment := data.Comment{DatasetID: datasetID, Author: "合成演示用户", Platform: "虚构商城", Content: row.content,
			SourceID: row.source, Sentiment: row.sentiment, Analyzed: true, Timestamp: row.at, CreatedAt: row.at,
			Topics: []string{row.label}, Keywords: []string{}}
		if err := tx.Create(&comment).Error; err != nil {
			return nil, err
		}
		comments = append(comments, comment)
		hash := sha256.Sum256([]byte("id:" + row.source))
		if err := tx.Create(&data.CommentOrigin{CommentID: comment.ID, DatasetID: datasetID, BatchID: batch.ID, SourceID: row.source,
			DedupHash: fmt.Sprintf("%x", hash), CreatedAt: row.at}).Error; err != nil {
			return nil, err
		}
		goldKind, goldID := "uncertain", (*uint64)(nil)
		if card, ok := cards[row.label]; ok {
			goldKind, goldID = "problem", &card.ID
			if err := tx.Create(&data.ProblemCommentLink{CommentID: comment.ID, ProblemID: card.ID, AssignedAt: row.at, Source: "manual"}).Error; err != nil {
				return nil, err
			}
		} else if row.label == "好评" {
			goldKind = "praise"
		}
		kind, predictedID, predictionTitle := goldKind, goldID, row.label
		if row.group == "TEST" && index%7 == 0 && goldKind == "problem" {
			kind, predictedID, predictionTitle = "uncertain", nil, "暂不归类"
		}
		correct := goldKind == kind
		reviewedAt := row.at.Add(time.Hour)
		item := data.EvaluationPrediction{RunID: runID, CommentID: comment.ID, Content: row.content, Status: "valid", Kind: kind,
			PredictionTitle: predictionTitle, ProblemID: predictedID, SampleRank: fmt.Sprintf("%032d", index), Sampled: true,
			GoldKind: goldKind, GoldProblemID: goldID, GoldTitle: row.label, Correct: &correct, ReviewedAt: &reviewedAt}
		if err := tx.Create(&item).Error; err != nil {
			return nil, err
		}
	}
	return comments, nil
}

func seedPortfolioRecurrence(tx *gorm.DB, datasetID string, card data.ProblemCard, page data.WikiPage, evidence data.Comment) error {
	note := "合成演示：修复生效后收到相同问题的新反馈，待人工核查。"
	if err := tx.Model(&card).Updates(map[string]any{"recurrenceAt": evidence.CreatedAt, "recurrenceCommentId": evidence.ID}).Error; err != nil {
		return err
	}
	if err := tx.Create(&data.ProblemEvent{ProblemID: card.ID, Kind: "recurrence", Detail: note, CreatedAt: evidence.CreatedAt}).Error; err != nil {
		return err
	}
	if err := tx.Model(&page).Update("recurrence_count", 1).Error; err != nil {
		return err
	}
	if err := tx.Create(&data.WikiTimelineEvent{PageID: page.ID, EventType: "recurrence", Note: note, CreatedAt: evidence.CreatedAt}).Error; err != nil {
		return err
	}
	alert := data.Alert{DatasetID: datasetID, Type: "keyword", Severity: "warning", Message: note, TriggeredAt: evidence.CreatedAt}
	if err := tx.Create(&alert).Error; err != nil {
		return err
	}
	if err := tx.Create(&data.AlertEvidence{AlertID: alert.ID, CommentID: evidence.ID}).Error; err != nil {
		return err
	}
	return data.BumpDataVersion(tx, datasetID)
}
