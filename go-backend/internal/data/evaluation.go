package data

import "time"

type EvaluationRun struct {
	ID          uint64    `gorm:"column:id;primaryKey" json:"id,string"`
	DatasetID   string    `gorm:"column:datasetId" json:"datasetId"`
	Source      string    `gorm:"column:source" json:"source"`
	ActorID     *uint64   `gorm:"column:actorId" json:"-"`
	JobID       *uint64   `gorm:"column:jobId" json:"-"`
	Model       string    `gorm:"column:model" json:"model"`
	BaseURL     string    `gorm:"column:baseUrl" json:"-"`
	Temperature float64   `gorm:"column:temperature" json:"temperature"`
	ConfigHash  string    `gorm:"column:configHash" json:"-"`
	Status      string    `gorm:"column:status" json:"status"`
	CreatedAt   time.Time `gorm:"column:createdAt" json:"createdAt"`
	UpdatedAt   time.Time `gorm:"column:updatedAt" json:"-"`
}

func (EvaluationRun) TableName() string { return "evaluation_runs" }

type EvaluationPrediction struct {
	ID                uint64     `gorm:"column:id;primaryKey" json:"id,string"`
	RunID             uint64     `gorm:"column:runId" json:"runId,string"`
	CommentID         uint64     `gorm:"column:commentId" json:"commentId,string"`
	Content           string     `gorm:"column:content" json:"content"`
	Status            string     `gorm:"column:status" json:"status"`
	Kind              string     `gorm:"column:kind" json:"kind"`
	ProblemID         *uint64    `gorm:"column:problemId" json:"problemId"`
	ResolvedProblemID *uint64    `gorm:"column:resolvedProblemId" json:"-"`
	NewTitle          string     `gorm:"column:newTitle" json:"newTitle"`
	PredictionTitle   string     `gorm:"column:predictionTitle" json:"predictionTitle"`
	Reason            string     `gorm:"column:reason" json:"reason"`
	RequestToken      string     `gorm:"column:requestToken" json:"-"`
	SampleRank        string     `gorm:"column:sampleRank" json:"-"`
	Sampled           bool       `gorm:"column:sampled" json:"sampled"`
	GoldKind          string     `gorm:"column:goldKind" json:"goldKind"`
	GoldProblemID     *uint64    `gorm:"column:goldProblemId" json:"goldProblemId"`
	GoldTitle         string     `gorm:"column:goldTitle" json:"goldTitle"`
	Correct           *bool      `gorm:"column:correct" json:"correct"`
	ReviewerID        *uint64    `gorm:"column:reviewerId" json:"reviewerId"`
	ReviewedAt        *time.Time `gorm:"column:reviewedAt" json:"reviewedAt"`
}

func (EvaluationPrediction) TableName() string { return "evaluation_predictions" }
