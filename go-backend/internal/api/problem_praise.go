package api

import (
	"errors"
	"strconv"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"insightscope/go-backend/internal/data"
)

func praiseCard(tx *gorm.DB, datasetID string) (data.ProblemCard, error) {
	var dataset data.Dataset
	var card data.ProblemCard
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", datasetID).First(&dataset).Error; err != nil {
		return card, err
	}
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("datasetId = ? AND kind = ? AND mergedInto IS NULL", datasetID, "praise").First(&card).Error
	if err == nil {
		return card, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return card, err
	}
	card = data.ProblemCard{DatasetID: datasetID, Kind: "praise", Title: "好评", Status: "pending", Priority: "medium"}
	if err := tx.Create(&card).Error; err != nil {
		return card, err
	}
	return card, nil
}

func (s Server) ensurePraise(c *gin.Context) {
	id, ok := feedID(c)
	if !ok {
		return
	}
	var card data.ProblemCard
	err := s.DB.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		var err error
		card, err = praiseCard(tx, strconv.FormatUint(id, 10))
		return err
	})
	if err != nil {
		c.JSON(500, gin.H{"error": "无法创建好评分类"})
		return
	}
	c.JSON(200, gin.H{"problem": problemJSON(card, 0, 0)})
}
