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

func (s Server) deleteUser(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("userId"), 10, 64)
	if err != nil || id == 0 {
		c.JSON(400, gin.H{"error": "账号 ID 不合法"})
		return
	}
	actor, ok := currentUser(c)
	if !ok || actor.Role != "admin" {
		c.JSON(403, gin.H{"error": "仅管理员可以删除成员"})
		return
	}
	if actor.ID == id {
		c.JSON(400, gin.H{"error": "不能删除自己的账号"})
		return
	}
	actorUnavailable := errors.New("管理员账号已失效，请重新登录")
	err = s.DB.WithContext(c).Transaction(func(tx *gorm.DB) error {
		// Lock in ID order so two administrators cannot concurrently delete each other.
		var users []data.User
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id IN ?", []uint64{actor.ID, id}).Order("id ASC").Find(&users).Error; err != nil {
			return err
		}
		var target data.User
		actorValid := false
		for _, user := range users {
			if user.ID == actor.ID {
				actorValid = user.Active && user.Role == "admin"
			}
			if user.ID == id {
				target = user
			}
		}
		if !actorValid {
			return actorUnavailable
		}
		if target.ID == 0 {
			return gorm.ErrRecordNotFound
		}
		var cards []data.ProblemCard
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("assigneeId = ?", id).Find(&cards).Error; err != nil {
			return err
		}
		for _, card := range cards {
			if err := tx.Model(&card).Update("assigneeId", nil).Error; err != nil {
				return err
			}
			if err := tx.Create(&data.ProblemEvent{ProblemID: card.ID, Kind: "update", Detail: fmt.Sprintf("删除成员“%s”（#%d），取消负责人指派；原处理状态保留", target.DisplayName, id), ActorID: &actor.ID}).Error; err != nil {
				return err
			}
		}
		replayIDs := tx.Model(&data.ReplaySession{}).Select("id").Where("userId = ?", id)
		if err := tx.Where("sessionId IN (?)", replayIDs).Delete(&data.ReplayItem{}).Error; err != nil {
			return err
		}
		if err := tx.Where("userId = ?", id).Delete(&data.ReplaySession{}).Error; err != nil {
			return err
		}
		if err := tx.Where("userId = ?", id).Delete(&data.UserSession{}).Error; err != nil {
			return err
		}
		if err := tx.Where("userId = ?", id).Delete(&data.DatasetPermission{}).Error; err != nil {
			return err
		}
		return tx.Delete(&target).Error
	})
	if err != nil {
		switch {
		case errors.Is(err, gorm.ErrRecordNotFound):
			c.JSON(404, gin.H{"error": "账号不存在或已删除"})
		case errors.Is(err, actorUnavailable):
			c.JSON(403, gin.H{"error": actorUnavailable.Error()})
		default:
			c.JSON(500, gin.H{"error": "删除成员失败，请稍后重试"})
		}
		return
	}
	if s.DisconnectUser != nil {
		s.DisconnectUser(id)
	}
	c.Status(204)
}
