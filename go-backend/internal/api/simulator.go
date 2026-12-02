package api

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log"
	"math"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"insightscope/go-backend/internal/data"
)

type replayPublisher interface {
	PublishReplay(context.Context, string, string, any) error
}

type Simulator struct {
	DB     *gorm.DB
	Events replayPublisher
}

func (s *Simulator) publish(row data.ReplaySession, snapshot replaySnapshot) {
	if s.Events == nil || row.UserID == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := s.Events.PublishReplay(ctx, row.DatasetID, strconv.FormatUint(row.UserID, 10), snapshot); err != nil {
		log.Printf("[replay] live update unavailable for session=%d: %v", row.ID, err)
	}
}

var errReplayConflict = errors.New("播放状态已变化，请刷新后重试")
var errReplayEmpty = errors.New("评论集没有评论，无法重放")

func replayToken() (string, error) {
	var value [16]byte
	_, err := rand.Read(value[:])
	return hex.EncodeToString(value[:]), err
}

func parseReplaySpeed(c *gin.Context, raw json.RawMessage) (float64, bool) {
	speed := 5.0
	if string(raw) == "null" {
		c.JSON(400, gin.H{"error": "播放速度不合法"})
		return 0, false
	}
	if len(raw) > 0 {
		if json.Unmarshal(raw, &speed) != nil {
			var text string
			if json.Unmarshal(raw, &text) != nil {
				c.JSON(400, gin.H{"error": "播放速度不合法"})
				return 0, false
			}
			value, err := strconv.ParseFloat(text, 64)
			if err != nil {
				c.JSON(400, gin.H{"error": "播放速度不合法"})
				return 0, false
			}
			speed = value
		}
	}
	if math.IsNaN(speed) || math.IsInf(speed, 0) || speed < 1 || speed > 20 {
		c.JSON(400, gin.H{"error": "播放速度须在 1 到 20 之间"})
		return 0, false
	}
	return speed, true
}

func replayError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, errReplayConflict):
		c.JSON(409, gin.H{"error": err.Error()})
	case errors.Is(err, errReplayEmpty):
		c.JSON(400, gin.H{"error": err.Error()})
	case errors.Is(err, gorm.ErrRecordNotFound):
		c.JSON(404, gin.H{"error": "评论集或重放记录不存在"})
	default:
		c.JSON(500, gin.H{"error": "重放状态保存失败，请重试；升级后请检查数据库迁移"})
	}
}

func (s Server) getSimulation(c *gin.Context)          { s.controlSimulation(c, "get") }
func (s Server) startSimulation(c *gin.Context)        { s.controlSimulation(c, "start") }
func (s Server) stopSimulation(c *gin.Context)         { s.controlSimulation(c, "pause") }
func (s Server) pauseSimulation(c *gin.Context)        { s.controlSimulation(c, "pause") }
func (s Server) resumeSimulation(c *gin.Context)       { s.controlSimulation(c, "resume") }
func (s Server) replaySimulation(c *gin.Context)       { s.controlSimulation(c, "replay") }
func (s Server) dismissSimulationAlert(c *gin.Context) { s.controlSimulation(c, "dismiss") }
func (s Server) changeSimulationSpeed(c *gin.Context)  { s.controlSimulation(c, "speed") }

func (s Server) controlSimulation(c *gin.Context, action string) {
	id, ok := feedID(c)
	if !ok {
		return
	}
	if s.Simulator == nil {
		c.JSON(503, gin.H{"error": "评论重放暂不可用"})
		return
	}
	var body struct {
		Generation string          `json:"generation"`
		Speed      json.RawMessage `json:"speed"`
		AlertID    string          `json:"alertId"`
	}
	if action != "get" && c.ShouldBindJSON(&body) != nil {
		c.JSON(400, gin.H{"error": "重放参数不合法"})
		return
	}
	speed := 5.0
	if len(body.Speed) > 0 {
		var valid bool
		speed, valid = parseReplaySpeed(c, body.Speed)
		if !valid {
			return
		}
	}
	actor, _ := currentUser(c)
	dataset := strconv.FormatUint(id, 10)
	var row data.ReplaySession
	var state replayState
	launch := false
	err := s.DB.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		var datasetRow data.Dataset
		// Keep existence stable until a new snapshot commits. Dataset deletion
		// takes the same row's update lock before removing replay snapshots.
		if err := tx.Clauses(clause.Locking{Strength: "SHARE"}).Select("id").First(&datasetRow, id).Error; err != nil {
			return err
		}
		if actor.ID != 0 {
			var user data.User
			if err := tx.Clauses(clause.Locking{Strength: "SHARE"}).Where("id = ? AND active = ?", actor.ID, true).First(&user).Error; err != nil {
				return err
			}
		}
		if action != "get" {
			initial := data.ReplaySession{DatasetID: dataset, UserID: actor.ID, Status: "idle", Speed: 5, State: "{}", Rules: "[]"}
			if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&initial).Error; err != nil {
				return err
			}
		}
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("datasetId = ? AND userId = ?", dataset, actor.ID).First(&row).Error
		if errors.Is(err, gorm.ErrRecordNotFound) && action == "get" {
			return nil
		}
		if err != nil {
			return err
		}
		if err := json.Unmarshal([]byte(row.State), &state); err != nil {
			return err
		}
		if row.Status == "playing" && (row.LeaseUntil == nil || time.Now().After(*row.LeaseUntil)) {
			row.Status = "paused"
			row.Owner = ""
			row.LeaseUntil = nil
			row.Revision++
			if err := tx.Save(&row).Error; err != nil {
				return err
			}
		}
		if action == "get" {
			return nil
		}
		if action != "start" && !(action == "speed" && row.Status == "idle") && (body.Generation == "" || body.Generation != row.Generation) {
			return errReplayConflict
		}
		switch action {
		case "start", "replay":
			if action == "start" && row.Status != "idle" {
				return errReplayConflict
			}
			if action == "replay" && row.Status == "idle" {
				return errReplayConflict
			}
			if len(body.Speed) == 0 {
				speed = row.Speed
			}
			if err := snapshotReplay(tx, &row, speed); err != nil {
				return err
			}
			state = replayState{}
			launch = true
		case "pause":
			if row.Status == "completed" {
				return nil
			}
			if row.Status != "playing" && row.Status != "paused" {
				return errReplayConflict
			}
			row.Status = "paused"
			row.Owner = ""
			row.LeaseUntil = nil
		case "resume":
			if row.Status == "playing" {
				return nil
			}
			if row.Status != "paused" {
				return errReplayConflict
			}
			token, err := replayToken()
			if err != nil {
				return err
			}
			row.Owner = token
			row.Status = "playing"
			lease := time.Now().UTC().Add(10 * time.Second)
			row.LeaseUntil = &lease
			launch = true
		case "speed":
			row.Speed = speed
		case "dismiss":
			if body.AlertID == "" {
				return errReplayConflict
			}
			kept := make([]replayAlert, 0, len(state.Alerts))
			for _, alert := range state.Alerts {
				if alert.ID != body.AlertID {
					kept = append(kept, alert)
				}
			}
			state.Alerts = kept
		default:
			return errReplayConflict
		}
		encoded, err := json.Marshal(state)
		if err != nil {
			return err
		}
		row.State = string(encoded)
		row.Revision++
		return tx.Save(&row).Error
	})
	if err != nil {
		replayError(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	snapshot := replayView(row, state)
	c.JSON(200, snapshot)
	if action != "get" {
		s.Simulator.publish(row, snapshot)
	}
	if launch {
		go s.Simulator.run(row.ID, row.Generation, row.Owner, s.AuthEnabled)
	}
}

func snapshotReplay(tx *gorm.DB, row *data.ReplaySession, speed float64) error {
	var comments []data.Comment
	if err := tx.Where("datasetId = ?", row.DatasetID).Order("timestamp ASC, id ASC").Find(&comments).Error; err != nil {
		return err
	}
	if len(comments) == 0 {
		return errReplayEmpty
	}
	var rules []data.AlertRule
	if err := tx.Where("datasetId = ? AND enabled = ?", row.DatasetID, true).Order("id ASC").Find(&rules).Error; err != nil {
		return err
	}
	token, err := replayToken()
	if err != nil {
		return err
	}
	owner, err := replayToken()
	if err != nil {
		return err
	}
	if err := tx.Where("sessionId = ?", row.ID).Delete(&data.ReplayItem{}).Error; err != nil {
		return err
	}
	items := make([]data.ReplayItem, 0, len(comments))
	for i, comment := range comments {
		snapshot := replayComment{ID: strconv.FormatUint(comment.ID, 10), Content: comment.Content, Author: comment.Author, Platform: comment.Platform, Timestamp: comment.Timestamp, Sentiment: comment.Sentiment, Analyzed: comment.Analyzed}
		encoded, err := json.Marshal(snapshot)
		if err != nil {
			return err
		}
		items = append(items, data.ReplayItem{SessionID: row.ID, Ordinal: i + 1, Timestamp: comment.Timestamp, Payload: string(encoded)})
	}
	if err := tx.CreateInBatches(items, 100).Error; err != nil {
		return err
	}
	encoded, err := json.Marshal(rules)
	if err != nil {
		return err
	}
	row.Generation = token
	row.Owner = owner
	row.Status = "playing"
	row.Speed = speed
	row.Cursor = 0
	row.Total = len(items)
	row.Rules = string(encoded)
	lease := time.Now().UTC().Add(10 * time.Second)
	row.LeaseUntil = &lease
	return nil
}
