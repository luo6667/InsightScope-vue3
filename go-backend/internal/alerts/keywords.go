package alerts

import (
	"context"
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"insightscope/go-backend/internal/data"
)

// CheckImport scans only the raw comments in the batch. Historical CSV timestamps
// do not represent live traffic for comment volume or sentiment alerts.
func (e Engine) CheckImport(ctx context.Context, datasetID string, batchID uint64) error {
	var rules []data.AlertRule
	if err := e.DB.WithContext(ctx).Where("datasetId = ? AND enabled = ? AND type = ?", datasetID, true, "keyword").Find(&rules).Error; err != nil {
		return err
	}
	return e.checkKeywords(ctx, datasetID, rules, nil, batchID)
}

func (e Engine) checkKeywords(ctx context.Context, datasetID string, rules []data.AlertRule, cutoff *time.Time, batchID uint64) error {
	var keywords []string
	for _, rule := range rules {
		if rule.Type == "keyword" && rule.Keyword != "" {
			keywords = append(keywords, rule.Keyword)
		}
	}
	if len(keywords) == 0 {
		return nil
	}
	var created []data.Alert
	err := e.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Serialize detection across the import, feed and analysis workers.
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id").First(&data.Dataset{}, "id = ?", datasetID).Error; err != nil {
			return err
		}
		now := time.Now().UTC()
		for _, keyword := range keywords {
			prefix := fmt.Sprintf("检测到敏感关键词「%s」：", keyword)
			// The existing message prefix identifies the keyword in historical alerts.
			history := tx.Model(&data.Alert{}).Where("alerts.datasetId = ? AND alerts.type = ? AND alerts.message LIKE ?", datasetID, "keyword", escapeLike(prefix)+"%").Session(&gorm.Session{})
			var count int64
			if err := history.Where("alerts.triggeredAt >= ?", now.Add(-cooldown)).Count(&count).Error; err != nil {
				return err
			}
			if count > 0 {
				continue
			}
			hits := tx.Where("comments.datasetId = ? AND comments.content LIKE ?", datasetID, "%"+escapeLike(keyword)+"%")
			if cutoff != nil {
				hits = hits.Where("comments.timestamp <= ?", *cutoff)
			}
			if batchID != 0 {
				hits = hits.Joins("JOIN comment_origins co ON co.commentId = comments.id AND co.datasetId = comments.datasetId").Where("co.batchId = ?", batchID)
			}
			var hit data.Comment
			err := hits.Select("comments.id", "comments.content").Order("comments.timestamp DESC, comments.id DESC").First(&hit).Error
			if errors.Is(err, gorm.ErrRecordNotFound) {
				continue
			}
			if err != nil {
				return err
			}
			if err := history.Joins("JOIN alert_evidence ae ON ae.alertId = alerts.id").Where("ae.commentId = ?", hit.ID).Count(&count).Error; err != nil {
				return err
			}
			if count > 0 {
				continue
			}
			alert := data.Alert{DatasetID: datasetID, Type: "keyword", Severity: "info", Message: prefix + truncate(hit.Content, 40) + "…", Value: 1, TriggeredAt: now}
			if err := saveAlert(tx, &alert, []uint64{hit.ID}); err != nil {
				return err
			}
			created = append(created, alert)
		}
		return nil
	})
	if err != nil {
		return err
	}
	for _, alert := range created {
		e.publishAlert(ctx, alert)
	}
	return nil
}
