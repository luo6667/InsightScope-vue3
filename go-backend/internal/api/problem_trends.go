package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"insightscope/go-backend/internal/data"
)

type trendWindow struct {
	Total        int64   `json:"total"`
	Negative     int64   `json:"negative"`
	NegativeRate float64 `json:"negativeRate"`
}

func problemTrendCounts(ctx context.Context, db *gorm.DB, card data.ProblemCard) (trendWindow, trendWindow, string, error) {
	if card.EffectiveAt == nil || card.ResolvedAt == nil || card.Status != "resolved" {
		return trendWindow{}, trendWindow{}, "not_resolved", nil
	}
	window := 7 * 24 * time.Hour
	count := func(from, to time.Time, post bool) (trendWindow, error) {
		query := db.WithContext(ctx).Model(&data.Comment{}).Joins("JOIN problem_comment_links pcl ON pcl.commentId = comments.id").
			Where("pcl.problemId = ? AND comments.timestamp >= ? AND comments.timestamp < ?", card.ID, from, to)
		if post {
			query = query.Where("comments.createdAt > ?", *card.ResolvedAt)
		}
		var rows struct {
			Total    int64
			Negative int64
		}
		if err := query.Select("COUNT(*) AS total, COALESCE(SUM(CASE WHEN comments.sentiment = 'neg' THEN 1 ELSE 0 END), 0) AS negative").Scan(&rows).Error; err != nil {
			return trendWindow{}, err
		}
		result := trendWindow{Total: rows.Total, Negative: rows.Negative}
		if rows.Total > 0 {
			result.NegativeRate = float64(rows.Negative) / float64(rows.Total)
		}
		return result, nil
	}
	before, err := count(card.EffectiveAt.Add(-window), *card.EffectiveAt, false)
	if err != nil {
		return trendWindow{}, trendWindow{}, "", err
	}
	after, err := count(*card.EffectiveAt, card.EffectiveAt.Add(window), true)
	if err != nil {
		return trendWindow{}, trendWindow{}, "", err
	}
	state := "complete"
	if time.Now().UTC().Before(card.EffectiveAt.Add(window)) || time.Now().UTC().Before(card.ResolvedAt.Add(window)) {
		state = "observing"
	}
	if before.Total == 0 || after.Total == 0 {
		state = "insufficient_data"
	}
	return before, after, state, nil
}

func (s Server) problemTrend(c *gin.Context) {
	datasetID, ok := feedID(c)
	if !ok {
		return
	}
	id, ok := problemID(c)
	if !ok {
		return
	}
	var card data.ProblemCard
	if err := s.DB.WithContext(c).Where("id = ? AND datasetId = ?", id, strconv.FormatUint(datasetID, 10)).First(&card).Error; err != nil {
		c.JSON(404, gin.H{"error": "问题不存在"})
		return
	}
	before, after, state, err := problemTrendCounts(c.Request.Context(), s.DB, card)
	if err != nil {
		c.JSON(500, gin.H{"error": "趋势查询失败"})
		return
	}
	c.JSON(200, gin.H{"state": state, "effectiveAt": card.EffectiveAt, "resolvedAt": card.ResolvedAt,
		"windowDays": 7, "before": before, "after": after,
		"note": "仅显示观察到的反馈变化，不代表修复动作与变化存在因果关系"})
}

func (s Server) dismissRecurrence(c *gin.Context) {
	datasetID, ok := feedID(c)
	if !ok {
		return
	}
	id, ok := problemID(c)
	if !ok {
		return
	}
	var body struct {
		Reason string `json:"reason"`
	}
	if c.ShouldBindJSON(&body) != nil || len([]rune(body.Reason)) < 2 || len([]rune(body.Reason)) > 500 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请填写 2–500 字的判断依据"})
		return
	}
	err := s.DB.WithContext(c).Transaction(func(tx *gorm.DB) error {
		var card data.ProblemCard
		if err := tx.Where("id = ? AND datasetId = ?", id, strconv.FormatUint(datasetID, 10)).First(&card).Error; err != nil {
			return err
		}
		if card.RecurrenceAt == nil {
			return errors.New("没有待确认的复发提示")
		}
		if err := tx.Model(&card).Updates(map[string]any{"recurrenceAt": nil, "recurrenceCommentId": nil}).Error; err != nil {
			return err
		}
		return tx.Create(&data.ProblemEvent{ProblemID: id, Kind: "dismiss", Detail: fmt.Sprintf("排除疑似复发：%s", body.Reason), ActorID: problemActor(c)}).Error
	})
	if err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	c.JSON(200, gin.H{"ok": true})
}
