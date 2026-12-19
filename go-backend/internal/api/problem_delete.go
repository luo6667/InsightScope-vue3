package api

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"insightscope/go-backend/internal/data"
)

var errProblemHasWiki = errors.New("此卡片有关联的 Wiki 知识页，无法删除")
var errProblemHasHistory = errors.New("此卡片被历史报告、评估、自动任务或其他卡片引用，无法删除")

func (s Server) deleteProblem(c *gin.Context) {
	id, ok := feedID(c)
	if !ok {
		return
	}
	cardID, ok := problemID(c)
	if !ok {
		return
	}
	datasetID := strconv.FormatUint(id, 10)
	err := s.DB.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		if err := lockProblemDataset(tx, datasetID); err != nil {
			return err
		}
		var card data.ProblemCard
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ? AND datasetId = ? AND kind = 'problem' AND mergedInto IS NULL", cardID, datasetID).
			First(&card).Error; err != nil {
			return err
		}
		var count int64
		if err := tx.Table("wiki_pages").Where("problem_card_id = ?", cardID).Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			return errProblemHasWiki
		}
		for _, reference := range []*gorm.DB{
			tx.Table("problem_cards").Where("mergedInto = ?", cardID),
			tx.Table("workflow_items").Where("problemId = ?", cardID),
			tx.Table("classification_labels").Where("predictedProblemId = ? OR goldProblemId = ?", cardID, cardID),
			tx.Table("evaluation_predictions").Where("problemId = ? OR resolvedProblemId = ? OR goldProblemId = ?", cardID, cardID, cardID),
			tx.Table("problem_reports").Where("datasetId = ? AND JSON_CONTAINS(referencesJson, JSON_OBJECT('problemId', ?))", datasetID, strconv.FormatUint(cardID, 10)),
		} {
			if err := reference.Count(&count).Error; err != nil {
				return err
			}
			if count > 0 {
				return errProblemHasHistory
			}
		}
		// Removing links returns comments to the existing unassigned query.
		if err := tx.Where("problemId = ?", cardID).Delete(&data.ProblemCommentLink{}).Error; err != nil {
			return err
		}
		if err := tx.Where("problemId = ?", cardID).Delete(&data.ProblemEvent{}).Error; err != nil {
			return err
		}
		return tx.Delete(&card).Error
	})
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "问题卡片不存在或已合并"})
	case errors.Is(err, errProblemHasWiki), errors.Is(err, errProblemHasHistory):
		c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
	case err != nil:
		_ = c.Error(err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "删除问题卡片失败，请重试"})
	default:
		c.Status(http.StatusNoContent)
	}
}
