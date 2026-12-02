package api

import (
	"errors"
	"fmt"
	"strconv"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"insightscope/go-backend/internal/data"
)

func (s Server) mergeProblems(c *gin.Context) {
	id, ok := feedID(c)
	if !ok {
		return
	}
	var body struct {
		TargetID string `json:"targetId"`
		SourceID string `json:"sourceId"`
	}
	if c.ShouldBindJSON(&body) != nil {
		c.JSON(400, gin.H{"error": "合并参数不合法"})
		return
	}
	target, e1 := strconv.ParseUint(body.TargetID, 10, 64)
	source, e2 := strconv.ParseUint(body.SourceID, 10, 64)
	if e1 != nil || e2 != nil || target == 0 || source == 0 || target == source {
		c.JSON(400, gin.H{"error": "请选择两个不同的问题类型"})
		return
	}
	datasetID := strconv.FormatUint(id, 10)
	err := s.DB.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		var dataset data.Dataset
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", id).First(&dataset).Error; err != nil {
			return err
		}
		var cards []data.ProblemCard
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("datasetId = ? AND mergedInto IS NULL AND kind = ? AND id IN ?", datasetID, "problem", []uint64{target, source}).Find(&cards).Error; err != nil {
			return err
		}
		if len(cards) != 2 {
			return gorm.ErrRecordNotFound
		}
		var from data.ProblemCard
		for _, card := range cards {
			if card.ID == source {
				from = card
			}
		}
		if err := tx.Model(&data.ProblemCommentLink{}).Where("problemId = ?", source).Update("problemId", target).Error; err != nil {
			return err
		}
		if err := tx.Model(&data.ProblemCard{}).Where("mergedInto = ? AND datasetId = ?", source, datasetID).Update("mergedInto", target).Error; err != nil {
			return err
		}
		if err := tx.Model(&data.ProblemCard{}).Where("id = ?", source).Updates(map[string]any{"mergedInto": target, "recurrenceAt": nil, "recurrenceCommentId": nil}).Error; err != nil {
			return err
		}
		assignee := "未指定"
		if from.AssigneeID != nil {
			assignee = fmt.Sprintf("#%d", *from.AssigneeID)
		}
		return tx.Create(&data.ProblemEvent{ProblemID: target, Kind: "merge", Detail: fmt.Sprintf("合并问题 #%d：%s；原状态：%s，原负责人：%s，原备注：%s。原卡片及其处理记录已保留", source, from.Title, problemStatusLabel(from.Status), assignee, from.Note), ActorID: problemActor(c)}).Error
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		c.JSON(404, gin.H{"error": "问题类型不存在或已合并"})
		return
	}
	if err != nil {
		c.JSON(500, gin.H{"error": "合并失败，请刷新后重试"})
		return
	}
	c.JSON(200, gin.H{"ok": true})
}
