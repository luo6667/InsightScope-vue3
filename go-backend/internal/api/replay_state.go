package api

import (
	"fmt"
	"math"
	"strings"
	"time"

	"insightscope/go-backend/internal/data"
)

type replayComment struct {
	ID        string    `json:"id"`
	Content   string    `json:"content"`
	Author    string    `json:"author"`
	Platform  string    `json:"platform"`
	Timestamp time.Time `json:"timestamp"`
	Sentiment string    `json:"sentiment"`
	Analyzed  bool      `json:"analyzed"`
}

type replayAlert struct {
	ID          string    `json:"id"`
	Type        string    `json:"type"`
	Severity    string    `json:"severity"`
	Message     string    `json:"message"`
	TriggeredAt time.Time `json:"triggeredAt"`
}

type replayState struct {
	Window        []string             `json:"window"`
	AnomalyWindow []string             `json:"anomalyWindow"`
	Samples       int                  `json:"samples"`
	Mean          float64              `json:"mean"`
	M2            float64              `json:"m2"`
	Cooldowns     map[string]time.Time `json:"cooldowns"`
	Keywords      map[uint64]string    `json:"keywords"`
	AlertCount    int                  `json:"alertCount"`
	Alerts        []replayAlert        `json:"alerts"`
	Comments      []replayComment      `json:"comments"`
}

type replaySnapshot struct {
	Generation     string          `json:"generation"`
	Revision       uint64          `json:"revision"`
	Status         string          `json:"status"`
	Speed          float64         `json:"speed"`
	Total          int             `json:"total"`
	Inflow         int             `json:"inflow"`
	WindowCount    int             `json:"windowCount"`
	WindowAnalyzed int             `json:"windowAnalyzed"`
	WindowNegRate  *int            `json:"windowNegRate"`
	AlertCount     int             `json:"alertCount"`
	Alerts         []replayAlert   `json:"alerts"`
	LiveComments   []replayComment `json:"liveComments"`
}

func replayRate(window []string) (valid, negative int) {
	for _, sentiment := range window {
		if sentiment == "pos" || sentiment == "neu" || sentiment == "neg" {
			valid++
			if sentiment == "neg" {
				negative++
			}
		}
	}
	return
}

func replayView(row data.ReplaySession, state replayState) replaySnapshot {
	view := replaySnapshot{Generation: row.Generation, Revision: row.Revision, Status: row.Status, Speed: row.Speed, Total: row.Total, Inflow: row.Cursor, WindowCount: len(state.Window), AlertCount: state.AlertCount, Alerts: state.Alerts, LiveComments: state.Comments}
	if view.Status == "" {
		view.Status = "idle"
		view.Speed = 5
	}
	if view.Alerts == nil {
		view.Alerts = []replayAlert{}
	}
	if view.LiveComments == nil {
		view.LiveComments = []replayComment{}
	}
	valid, negative := replayRate(state.Window)
	view.WindowAnalyzed = valid
	if valid > 0 {
		rate := int(math.Round(float64(negative) * 100 / float64(valid)))
		view.WindowNegRate = &rate
	}
	return view
}

// Everything here is computed from the round's immutable snapshots. Neither
// wall-clock speed nor formal alert history participates in simulation results.
func (state *replayState) advance(comment replayComment, rules []data.AlertRule, volumes map[uint64]int, ordinal int, generation string) {
	sentiment := ""
	if comment.Analyzed {
		sentiment = comment.Sentiment
	}
	valid, _ := replayRate([]string{sentiment})
	if valid == 0 {
		comment.Analyzed = false
		comment.Sentiment = ""
		sentiment = ""
	}
	state.Window = append(state.Window, sentiment)
	if len(state.Window) > 20 {
		state.Window = state.Window[len(state.Window)-20:]
	}
	state.AnomalyWindow = append(state.AnomalyWindow, sentiment)
	if len(state.AnomalyWindow) > 21 {
		state.AnomalyWindow = state.AnomalyWindow[len(state.AnomalyWindow)-21:]
	}
	state.Comments = append([]replayComment{comment}, state.Comments...)
	if len(state.Comments) > 6 {
		state.Comments = state.Comments[:6]
	}
	if state.Cooldowns == nil {
		state.Cooldowns = map[string]time.Time{}
	}
	if state.Keywords == nil {
		state.Keywords = map[uint64]string{}
	}
	emit := func(kind, severity, message string) {
		if previous, ok := state.Cooldowns[kind]; ok && comment.Timestamp.Sub(previous) < time.Minute {
			return
		}
		state.Cooldowns[kind] = comment.Timestamp
		state.AlertCount++
		alert := replayAlert{ID: fmt.Sprintf("%s-%d", generation, state.AlertCount), Type: kind, Severity: severity, Message: message, TriggeredAt: comment.Timestamp}
		state.Alerts = append([]replayAlert{alert}, state.Alerts...)
		if len(state.Alerts) > 3 {
			state.Alerts = state.Alerts[:3]
		}
	}
	if (ordinal-1)%5 == 0 {
		valid, negative := replayRate(state.AnomalyWindow)
		if valid > 0 {
			value := math.Round(float64(negative)*100/float64(valid)) / 100
			if len(rules) > 0 && ordinal >= 21 && state.Samples >= 4 {
				deviation := math.Sqrt(state.M2 / float64(state.Samples))
				if deviation > 1e-6 && value > state.Mean && (value-state.Mean)/deviation >= 2 {
					emit("negativity", "critical", fmt.Sprintf("模拟负面率异常突增：当前 %.0f%%，基线 %.0f%%", value*100, state.Mean*100))
				}
			}
			state.Samples++
			delta := value - state.Mean
			state.Mean += delta / float64(state.Samples)
			state.M2 += delta * (value - state.Mean)
		}
	}
	valid, negative := replayRate(state.Window)
	for _, rule := range rules {
		switch rule.Type {
		case "negativity":
			if valid >= 5 && float64(negative)/float64(valid) >= rule.Threshold/100 {
				emit("negativity", "warning", fmt.Sprintf("模拟负面率超过阈值 %.0f%%：当前 %.0f%%", rule.Threshold, float64(negative)*100/float64(valid)))
			}
		case "keyword":
			if rule.Keyword == "" {
				continue
			}
			if strings.Contains(comment.Content, rule.Keyword) {
				text := []rune(comment.Content)
				if len(text) > 40 {
					text = text[:40]
				}
				state.Keywords[rule.ID] = string(text)
			}
			if hit, ok := state.Keywords[rule.ID]; ok {
				emit("keyword", "info", fmt.Sprintf("模拟检测到敏感关键词「%s」：%s", rule.Keyword, hit))
			}
		case "volume":
			count := volumes[rule.ID]
			minutes := rule.WindowMin
			if minutes < 1 {
				minutes = 10
			}
			if float64(count) >= rule.Threshold {
				emit("volume", "warning", fmt.Sprintf("模拟最近 %d 分钟流入 %d 条（阈值 %.0f）", minutes, count, rule.Threshold))
			}
		}
	}
}
