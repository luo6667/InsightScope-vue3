package api

import (
	"database/sql"
	"errors"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"insightscope/go-backend/internal/data"
)

type problemPeriodCounts struct {
	Total           int64    `json:"total"`
	ProblemCount    int64    `json:"problemCount"`
	UnassignedCount int64    `json:"unassignedCount"`
	Share           *float64 `json:"share"`
}

func activeComparisonProblem(db *gorm.DB, datasetID string, id uint64) (data.ProblemCard, error) {
	var card data.ProblemCard
	err := db.Where("id = ? AND datasetId = ? AND kind = ? AND mergedInto IS NULL", id, datasetID, "problem").First(&card).Error
	return card, err
}

func (s Server) problemComparison(c *gin.Context) {
	datasetID, ok := feedID(c)
	if !ok {
		return
	}
	id, ok := problemID(c)
	if !ok {
		return
	}
	var ranges [2][2]time.Time
	for i, names := range [][2]string{{"fromA", "toA"}, {"fromB", "toB"}} {
		from, hasFrom, ok := parseCommentDate(c, names[0])
		if !ok {
			return
		}
		to, hasTo, ok := parseCommentDate(c, names[1])
		if !ok {
			return
		}
		if !hasFrom || !hasTo || from.After(to) {
			c.JSON(400, gin.H{"error": "请填写合法的时段起止时间"})
			return
		}
		ranges[i] = [2]time.Time{from, to}
	}
	var card data.ProblemCard
	var counts [2]problemPeriodCounts
	err := s.DB.WithContext(c).Transaction(func(tx *gorm.DB) error {
		var err error
		card, err = activeComparisonProblem(tx, strconv.FormatUint(datasetID, 10), id)
		if err != nil {
			return err
		}
		for i, window := range ranges {
			err := tx.Model(&data.Comment{}).
				Joins("LEFT JOIN problem_comment_links pcl ON pcl.commentId = comments.id").
				Where("comments.datasetId = ? AND comments.timestamp >= ? AND comments.timestamp <= ?", card.DatasetID, window[0], window[1]).
				Select("COUNT(*) AS total, COALESCE(SUM(CASE WHEN pcl.problemId = ? THEN 1 ELSE 0 END), 0) AS problem_count, COALESCE(SUM(CASE WHEN pcl.commentId IS NULL THEN 1 ELSE 0 END), 0) AS unassigned_count", id).
				Scan(&counts[i]).Error
			if err != nil {
				return err
			}
			if counts[i].Total > 0 {
				share := float64(counts[i].ProblemCount) / float64(counts[i].Total)
				counts[i].Share = &share
			}
		}
		return nil
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		c.JSON(404, gin.H{"error": "问题类型不存在或已合并，请重新选择"})
		return
	}
	if err != nil {
		c.JSON(500, gin.H{"error": "问题时段对比查询失败，请重试"})
		return
	}
	// Current links may change without changing sentiment statistics: do not use
	// the dataset statistics cache for this live view of classification results.
	c.Header("Cache-Control", "no-store")
	c.JSON(200, gin.H{"problem": gin.H{"id": strconv.FormatUint(card.ID, 10), "title": card.Title, "effectiveAt": card.EffectiveAt}, "a": counts[0], "b": counts[1]})
}
