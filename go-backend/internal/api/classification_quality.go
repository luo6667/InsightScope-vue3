package api

import (
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"insightscope/go-backend/internal/data"
)

func (s Server) sampleClassification(c *gin.Context) {
	id, ok := feedID(c)
	if !ok {
		return
	}
	datasetID := strconv.FormatUint(id, 10)
	added := 0
	var total int64
	err := s.DB.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		var dataset data.Dataset
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", datasetID).First(&dataset).Error; err != nil {
			return err
		}
		var count int64
		if err := tx.Model(&data.ClassificationLabel{}).Where("datasetId = ?", datasetID).Count(&count).Error; err != nil {
			return err
		}
		if count >= 150 {
			total = count
			return nil
		}
		var candidates []struct {
			CommentID          uint64  `gorm:"column:commentId"`
			PredictedProblemID *uint64 `gorm:"column:predictedProblemId"`
		}
		for _, assigned := range []bool{true, false} {
			var existing int64
			q := tx.Model(&data.ClassificationLabel{}).Where("datasetId = ?", datasetID)
			condition := "predictedProblemId IS NULL"
			linkCondition := "pcl.problemId IS NULL"
			if assigned {
				condition = "predictedProblemId IS NOT NULL"
				linkCondition = "pcl.problemId IS NOT NULL"
			}
			if err := q.Where(condition).Count(&existing).Error; err != nil {
				return err
			}
			needed := 75 - int(existing)
			remaining := 150 - int(count) - len(candidates)
			if needed > remaining {
				needed = remaining
			}
			if needed <= 0 {
				continue
			}
			var group []struct {
				CommentID          uint64  `gorm:"column:commentId"`
				PredictedProblemID *uint64 `gorm:"column:predictedProblemId"`
			}
			err := tx.Table("comments").Select("comments.id AS commentId, pcl.problemId AS predictedProblemId").Joins("LEFT JOIN problem_comment_links pcl ON pcl.commentId = comments.id").
				Where("comments.datasetId = ? AND comments.id NOT IN (SELECT commentId FROM classification_labels)", datasetID).Where(linkCondition).
				Order("CRC32(CONCAT(CAST(comments.id AS CHAR), 'quality-sample'))").Limit(needed).Scan(&group).Error
			if err != nil {
				return err
			}
			candidates = append(candidates, group...)
		}
		added = 0
		for _, row := range candidates {
			label := data.ClassificationLabel{DatasetID: datasetID, CommentID: row.CommentID, PredictedProblemID: row.PredictedProblemID}
			if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&label).Error; err != nil {
				return err
			}
			if label.ID != 0 {
				added++
			}
		}
		total = count + int64(added)
		return nil
	})
	if err != nil {
		c.JSON(500, gin.H{"error": "抽样失败"})
		return
	}
	c.JSON(200, gin.H{"sampled": added, "total": total})
}

func (s Server) listClassificationLabels(c *gin.Context) {
	id, ok := feedID(c)
	if !ok {
		return
	}
	page, ok := commentPageInt(c, "page", 1)
	if !ok {
		return
	}
	limit, ok := commentPageInt(c, "limit", 20)
	if !ok {
		return
	}
	datasetID := strconv.FormatUint(id, 10)
	var total int64
	if err := s.DB.WithContext(c).Model(&data.ClassificationLabel{}).Where("datasetId = ?", datasetID).Count(&total).Error; err != nil {
		c.JSON(500, gin.H{"error": "查询失败"})
		return
	}
	var rows []data.ClassificationLabel
	if err := s.DB.WithContext(c).Where("datasetId = ?", datasetID).Order("reviewedAt IS NOT NULL, id ASC").Offset((page - 1) * limit).Limit(limit).Find(&rows).Error; err != nil {
		c.JSON(500, gin.H{"error": "查询失败"})
		return
	}
	items := make([]gin.H, 0, len(rows))
	ids := make([]uint64, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.CommentID)
	}
	var comments []data.Comment
	if len(ids) > 0 {
		if err := s.DB.WithContext(c).Select("id", "content").Where("id IN ?", ids).Find(&comments).Error; err != nil {
			c.JSON(500, gin.H{"error": "查询失败"})
			return
		}
	}
	byID := make(map[uint64]string, len(comments))
	for _, comment := range comments {
		byID[comment.ID] = comment.Content
	}
	for _, row := range rows {
		content, found := byID[row.CommentID]
		if !found {
			c.JSON(500, gin.H{"error": "查询失败"})
			return
		}
		items = append(items, gin.H{"id": strconv.FormatUint(row.ID, 10), "commentId": strconv.FormatUint(row.CommentID, 10),
			"content": content, "predictedProblemId": row.PredictedProblemID, "goldProblemId": row.GoldProblemID,
			"reviewedAt": row.ReviewedAt})
	}
	c.JSON(200, gin.H{"items": items, "total": total, "page": page, "limit": limit})
}

func (s Server) reviewClassificationLabel(c *gin.Context) {
	id, ok := feedID(c)
	if !ok {
		return
	}
	labelID, err := strconv.ParseUint(c.Param("labelId"), 10, 64)
	if err != nil || labelID == 0 {
		c.JSON(400, gin.H{"error": "标注 ID 不合法"})
		return
	}
	var body struct {
		GoldProblemID *string `json:"goldProblemId"`
	}
	if c.ShouldBindJSON(&body) != nil {
		c.JSON(400, gin.H{"error": "标注结果不合法"})
		return
	}
	var gold *uint64
	if body.GoldProblemID != nil && *body.GoldProblemID != "" {
		value, err := strconv.ParseUint(*body.GoldProblemID, 10, 64)
		if err != nil || value == 0 {
			c.JSON(400, gin.H{"error": "问题 ID 不合法"})
			return
		}
		var card data.ProblemCard
		if err := s.DB.WithContext(c).Where("id = ? AND datasetId = ?", value, strconv.FormatUint(id, 10)).First(&card).Error; err != nil {
			c.JSON(400, gin.H{"error": "问题不属于当前数据集"})
			return
		}
		gold = &value
	}
	actor := problemActor(c)
	now := time.Now().UTC()
	result := s.DB.WithContext(c).Model(&data.ClassificationLabel{}).Where("id = ? AND datasetId = ?", labelID, strconv.FormatUint(id, 10)).Updates(map[string]any{"goldProblemId": gold, "reviewerId": actor, "reviewedAt": now})
	if result.Error != nil {
		c.JSON(500, gin.H{"error": "保存标注失败"})
		return
	}
	if result.RowsAffected == 0 {
		c.JSON(404, gin.H{"error": "标注不存在"})
		return
	}
	c.Status(http.StatusNoContent)
}

func sameOptionalID(a, b *uint64) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

func (s Server) classificationQuality(c *gin.Context) {
	id, ok := feedID(c)
	if !ok {
		return
	}
	var rows []data.ClassificationLabel
	if err := s.DB.WithContext(c).Where("datasetId = ? AND reviewedAt IS NOT NULL", strconv.FormatUint(id, 10)).Find(&rows).Error; err != nil {
		c.JSON(500, gin.H{"error": "评估失败"})
		return
	}
	var cards []data.ProblemCard
	if err := s.DB.WithContext(c).Where("datasetId = ?", strconv.FormatUint(id, 10)).Find(&cards).Error; err != nil {
		c.JSON(500, gin.H{"error": "评估失败"})
		return
	}
	kinds := make(map[uint64]string, len(cards))
	for _, card := range cards {
		kinds[card.ID] = card.Kind
	}
	category := func(id *uint64) string {
		if id == nil {
			return "unassigned"
		}
		kind, ok := kinds[*id]
		if !ok {
			return "unknown"
		}
		if kind == "praise" {
			return "praise"
		}
		return "problem"
	}
	confusion := map[string]map[string]int{}
	for _, key := range []string{"problem", "praise", "unassigned", "unknown"} {
		confusion[key] = map[string]int{"problem": 0, "praise": 0, "unassigned": 0, "unknown": 0}
	}
	correct, positive, missed, wrong := 0, 0, 0, 0
	type stratum struct {
		Labeled int `json:"labeled"`
		Correct int `json:"correct"`
		Wrong   int `json:"wrong"`
		Missed  int `json:"missed"`
	}
	assigned, unassigned := stratum{}, stratum{}
	examples := make([]gin.H, 0, 20)
	for _, row := range rows {
		confusion[category(row.GoldProblemID)][category(row.PredictedProblemID)]++
		group := &unassigned
		if row.PredictedProblemID != nil {
			group = &assigned
		}
		group.Labeled++
		if row.GoldProblemID != nil {
			positive++
		}
		if row.GoldProblemID != nil && row.PredictedProblemID == nil {
			missed++
			group.Missed++
		}
		if sameOptionalID(row.GoldProblemID, row.PredictedProblemID) {
			correct++
			group.Correct++
		} else {
			wrong++
			group.Wrong++
			if len(examples) < 20 {
				var comment data.Comment
				_ = s.DB.WithContext(c).Select("content").First(&comment, row.CommentID).Error
				examples = append(examples, gin.H{"commentId": strconv.FormatUint(row.CommentID, 10), "content": comment.Content,
					"predictedProblemId": row.PredictedProblemID, "goldProblemId": row.GoldProblemID})
			}
		}
	}
	var accuracy, missRate any
	// 分层样本的未加权比例不能代表总体准确率。
	c.JSON(200, gin.H{"labeled": len(rows), "correct": correct, "wrong": wrong, "positive": positive,
		"missed": missed, "accuracy": accuracy, "missRate": missRate, "examples": examples, "method": "分层样本；未计算总体准确率", "strata": gin.H{"assigned": assigned, "unassigned": unassigned}, "confusion": confusion})
}
