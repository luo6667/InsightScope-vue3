package api

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"math"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"insightscope/go-backend/internal/data"
)

func replayActorAllowed(tx *gorm.DB, row data.ReplaySession, authenticated bool) (bool, error) {
	if row.UserID == 0 {
		return !authenticated, nil
	}
	var user data.User
	err := tx.Where("id = ? AND active = ?", row.UserID, true).First(&user).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if user.Role == "admin" {
		return true, nil
	}
	var n int64
	err = tx.Model(&data.DatasetPermission{}).Where("userId = ? AND datasetId = ? AND permission = ?", row.UserID, row.DatasetID, permView).Count(&n).Error
	return n > 0, err
}

func (s *Simulator) tick(ctx context.Context, id uint64, generation, owner string, authenticated bool) (float64, bool, error) {
	speed, active := 5.0, false
	var committed data.ReplaySession
	var snapshot replaySnapshot
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	err := s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var row data.ReplaySession
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&row, id).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		if row.Status != "playing" || row.Generation != generation || row.Owner != owner {
			return nil
		}
		if row.LeaseUntil == nil || time.Now().After(*row.LeaseUntil) {
			row.Status = "paused"
			row.Owner = ""
			row.LeaseUntil = nil
			row.Revision++
			return tx.Save(&row).Error
		}
		allowed, err := replayActorAllowed(tx, row, authenticated)
		if err != nil {
			return err
		}
		if !allowed {
			row.Status = "paused"
			row.Owner = ""
			row.LeaseUntil = nil
			row.Revision++
			return tx.Save(&row).Error
		}
		var state replayState
		if err := json.Unmarshal([]byte(row.State), &state); err != nil {
			return err
		}
		var rules []data.AlertRule
		if err := json.Unmarshal([]byte(row.Rules), &rules); err != nil {
			return err
		}
		var item data.ReplayItem
		if err := tx.Where("sessionId = ? AND ordinal = ?", id, row.Cursor+1).First(&item).Error; err != nil {
			return err
		}
		var comment replayComment
		if err := json.Unmarshal([]byte(item.Payload), &comment); err != nil {
			return err
		}
		volumes := map[uint64]int{}
		for _, rule := range rules {
			if rule.Type != "volume" {
				continue
			}
			minutes := rule.WindowMin
			if minutes < 1 {
				minutes = 10
			}
			var first data.ReplayItem
			if err := tx.Select("ordinal").Where("sessionId = ? AND timestamp >= ?", id, item.Timestamp.Add(-time.Duration(minutes)*time.Minute)).Order("timestamp ASC, ordinal ASC").First(&first).Error; err != nil {
				return err
			}
			volumes[rule.ID] = item.Ordinal - first.Ordinal + 1
		}
		state.advance(comment, rules, volumes, item.Ordinal, generation)
		row.Cursor++
		row.Revision++
		speed = row.Speed
		encoded, err := json.Marshal(state)
		if err != nil {
			return err
		}
		row.State = string(encoded)
		if row.Cursor >= row.Total {
			row.Status = "completed"
			row.Owner = ""
			row.LeaseUntil = nil
		} else {
			lease := time.Now().UTC().Add(10 * time.Second)
			row.LeaseUntil = &lease
			active = true
		}
		if err := tx.Save(&row).Error; err != nil {
			return err
		}
		committed = row
		snapshot = replayView(row, state)
		return nil
	})
	if err == nil && committed.ID != 0 {
		s.publish(committed, snapshot)
	}
	return speed, active, err
}

func (s *Simulator) run(id uint64, generation, owner string, authenticated bool) {
	// A short initial delay lets the reset response show zero counters and lets
	// another tab pause immediately without losing the first snapshot item.
	time.Sleep(100 * time.Millisecond)
	for {
		speed, active, err := s.tick(context.Background(), id, generation, owner, authenticated)
		if err != nil {
			log.Printf("[replay] session=%d stopped after storage error: %v", id, err)
			return
		}
		if !active {
			return
		}
		time.Sleep(time.Duration(math.Max(30, math.Round(1000/speed))) * time.Millisecond)
	}
}
