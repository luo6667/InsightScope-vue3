package data

import "time"

type WorkflowJob struct {
	EvaluationRunID *uint64   `gorm:"column:evaluationRunId"`
	ID              uint64    `gorm:"column:id;primaryKey"`
	DatasetID       string    `gorm:"column:datasetId"`
	ActorID         *uint64   `gorm:"column:actorId"`
	Status          string    `gorm:"column:status"`
	Stage           string    `gorm:"column:stage"`
	Total           int       `gorm:"column:total"`
	Attempt         uint32    `gorm:"column:attempt"`
	ErrorMessage    string    `gorm:"column:errorMessage"`
	ReportID        *uint64   `gorm:"column:reportId"`
	Nonce           []byte    `gorm:"column:nonce"`
	Ciphertext      []byte    `gorm:"column:ciphertext"`
	CreatedAt       time.Time `gorm:"column:createdAt"`
	UpdatedAt       time.Time `gorm:"column:updatedAt"`
}

func (WorkflowJob) TableName() string { return "workflow_jobs" }

type WorkflowItem struct {
	JobID          uint64    `gorm:"column:jobId;primaryKey" json:"-"`
	CommentID      uint64    `gorm:"column:commentId;primaryKey" json:"commentId,string"`
	Content        string    `gorm:"column:content" json:"content"`
	AnalysisStatus string    `gorm:"column:analysisStatus" json:"analysisStatus"`
	Status         string    `gorm:"column:status" json:"status"`
	Kind           string    `gorm:"column:kind" json:"kind"`
	ProblemID      *uint64   `gorm:"column:problemId" json:"problemId"`
	Reason         string    `gorm:"column:reason" json:"reason"`
	ErrorMessage   string    `gorm:"column:errorMessage" json:"error"`
	UpdatedAt      time.Time `gorm:"column:updatedAt" json:"updatedAt"`
}

func (WorkflowItem) TableName() string { return "workflow_items" }
