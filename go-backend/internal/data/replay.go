package data

import "time"

// Each account retains only its latest round for a dataset. The generation
// protects a new round from delayed controls or ticks belonging to an old one.
type ReplaySession struct {
	ID         uint64     `gorm:"column:id;primaryKey"`
	DatasetID  string     `gorm:"column:datasetId"`
	UserID     uint64     `gorm:"column:userId"`
	Generation string     `gorm:"column:generation"`
	Status     string     `gorm:"column:status"`
	Speed      float64    `gorm:"column:speed"`
	Cursor     int        `gorm:"column:cursor"`
	Total      int        `gorm:"column:total"`
	Revision   uint64     `gorm:"column:revision"`
	Owner      string     `gorm:"column:owner"`
	LeaseUntil *time.Time `gorm:"column:leaseUntil"`
	Rules      string     `gorm:"column:rules"`
	State      string     `gorm:"column:state"`
	CreatedAt  time.Time  `gorm:"column:createdAt"`
	UpdatedAt  time.Time  `gorm:"column:updatedAt"`
}

func (ReplaySession) TableName() string { return "replay_sessions" }

type ReplayItem struct {
	SessionID uint64    `gorm:"column:sessionId;primaryKey"`
	Ordinal   int       `gorm:"column:ordinal;primaryKey"`
	Timestamp time.Time `gorm:"column:timestamp"`
	Payload   string    `gorm:"column:payload"`
}

func (ReplayItem) TableName() string { return "replay_items" }
