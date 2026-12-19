package data

import "time"

type User struct {
	ID           uint64    `gorm:"column:id;primaryKey"`
	Username     string    `gorm:"column:username"`
	DisplayName  string    `gorm:"column:displayName"`
	PasswordHash string    `gorm:"column:passwordHash"`
	Role         string    `gorm:"column:role"`
	Active       bool      `gorm:"column:active"`
	CreatedAt    time.Time `gorm:"column:createdAt"`
	UpdatedAt    time.Time `gorm:"column:updatedAt"`
}

func (User) TableName() string { return "users" }

type DatasetPermission struct {
	UserID     uint64 `gorm:"column:userId;primaryKey"`
	DatasetID  string `gorm:"column:datasetId;primaryKey"`
	Permission string `gorm:"column:permission;primaryKey"`
}

func (DatasetPermission) TableName() string { return "dataset_permissions" }

type UserSession struct {
	TokenHash string    `gorm:"column:tokenHash;primaryKey"`
	UserID    uint64    `gorm:"column:userId"`
	ExpiresAt time.Time `gorm:"column:expiresAt"`
	CreatedAt time.Time `gorm:"column:createdAt"`
}

func (UserSession) TableName() string { return "user_sessions" }

// Explicit column mappings preserve Sequelize's camelCase MySQL columns.
type Dataset struct {
	ID              uint64     `gorm:"column:id;primaryKey"`
	Name            string     `gorm:"column:name"`
	Platform        string     `gorm:"column:platform"`
	Type            string     `gorm:"column:type"`
	ScenarioID      string     `gorm:"column:scenarioId"`
	FeedURL         string     `gorm:"column:feedUrl"`
	FeedIntervalMin int        `gorm:"column:feedIntervalMin"`
	FeedRunning     bool       `gorm:"column:feedRunning"`
	FeedLastAt      *time.Time `gorm:"column:feedLastAt"`
	FeedLastCount   int        `gorm:"column:feedLastCount"`
	FeedLastError   string     `gorm:"column:feedLastError"`
	CreatedAt       time.Time  `gorm:"column:createdAt"`
	UpdatedAt       time.Time  `gorm:"column:updatedAt"`
}

func (Dataset) TableName() string { return "datasets" }

type Comment struct {
	ID             uint64    `gorm:"column:id;primaryKey"`
	DatasetID      string    `gorm:"column:datasetId"`
	Content        string    `gorm:"column:content"`
	Author         string    `gorm:"column:author"`
	Platform       string    `gorm:"column:platform"`
	Timestamp      time.Time `gorm:"column:timestamp"`
	Sentiment      string    `gorm:"column:sentiment"`
	SentimentScore float64   `gorm:"column:sentimentScore"`
	Topics         []string  `gorm:"column:topics;serializer:json"`
	Keywords       []string  `gorm:"column:keywords;serializer:json"`
	Analyzed       bool      `gorm:"column:analyzed"`
	SourceID       string    `gorm:"column:sourceId"`
	CreatedAt      time.Time `gorm:"column:createdAt"`
	UpdatedAt      time.Time `gorm:"column:updatedAt"`

	SentimentDimensions map[string]string `gorm:"column:sentimentDimensions;serializer:json;-:migration"`
}

func (Comment) TableName() string { return "comments" }

type AnalysisJob struct {
	ID          uint64    `gorm:"column:id;primaryKey"`
	DatasetID   string    `gorm:"column:datasetId"`
	Status      string    `gorm:"column:status"`
	Total       int       `gorm:"column:total"`
	Processed   int       `gorm:"column:processed"`
	Failed      int       `gorm:"column:failed"`
	Concurrency int       `gorm:"column:concurrency"`
	CreatedAt   time.Time `gorm:"column:createdAt"`
	UpdatedAt   time.Time `gorm:"column:updatedAt"`
}

func (AnalysisJob) TableName() string { return "analysis_jobs" }

type AnalysisJobSecret struct {
	JobID      uint64    `gorm:"column:jobId;primaryKey"`
	Nonce      []byte    `gorm:"column:nonce"`
	Ciphertext []byte    `gorm:"column:ciphertext"`
	CreatedAt  time.Time `gorm:"column:createdAt"`
}

func (AnalysisJobSecret) TableName() string { return "analysis_job_secrets" }

type AlertRule struct {
	ID        uint64    `gorm:"column:id;primaryKey"`
	DatasetID string    `gorm:"column:datasetId"`
	Type      string    `gorm:"column:type"`
	Threshold float64   `gorm:"column:threshold"`
	Keyword   string    `gorm:"column:keyword"`
	WindowMin int       `gorm:"column:windowMin"`
	Enabled   bool      `gorm:"column:enabled"`
	CreatedAt time.Time `gorm:"column:createdAt"`
	UpdatedAt time.Time `gorm:"column:updatedAt"`
}

func (AlertRule) TableName() string { return "alert_rules" }

type Alert struct {
	ID           uint64    `gorm:"column:id;primaryKey"`
	DatasetID    string    `gorm:"column:datasetId"`
	Type         string    `gorm:"column:type"`
	Severity     string    `gorm:"column:severity"`
	Message      string    `gorm:"column:message"`
	Value        float64   `gorm:"column:value"`
	TriggeredAt  time.Time `gorm:"column:triggeredAt"`
	Acknowledged bool      `gorm:"column:acknowledged"`
	CreatedAt    time.Time `gorm:"column:createdAt"`
	UpdatedAt    time.Time `gorm:"column:updatedAt"`
}

func (Alert) TableName() string { return "alerts" }

type GitHubRepository struct {
	ID             uint64     `gorm:"column:id;primaryKey" json:"id"`
	DatasetID      string     `gorm:"column:datasetId" json:"datasetId"`
	Owner          string     `gorm:"column:owner" json:"owner"`
	Repo           string     `gorm:"column:repo" json:"repo"`
	LastSuccessAt  *time.Time `gorm:"column:lastSuccessAt" json:"lastSuccessAt"`
	LastError      string     `gorm:"column:lastError" json:"lastError"`
	LastCount      int        `gorm:"column:lastCount" json:"lastCount"`
	SyncLeaseUntil *time.Time `gorm:"column:syncLeaseUntil" json:"-"`
	CreatedAt      time.Time  `gorm:"column:createdAt" json:"createdAt"`
	UpdatedAt      time.Time  `gorm:"column:updatedAt" json:"updatedAt"`
}

func (GitHubRepository) TableName() string { return "github_repositories" }

type GitHubIssue struct {
	ID              uint64    `gorm:"column:id;primaryKey" json:"id"`
	RepositoryID    uint64    `gorm:"column:repositoryId" json:"repositoryId"`
	ExternalID      uint64    `gorm:"column:externalId" json:"externalId"`
	Number          int       `gorm:"column:number" json:"number"`
	CommentID       *uint64   `gorm:"column:commentId" json:"commentId"`
	Title           string    `gorm:"column:title" json:"title"`
	Body            string    `gorm:"column:body" json:"body"`
	Author          string    `gorm:"column:author" json:"author"`
	HTMLURL         string    `gorm:"column:htmlUrl" json:"htmlUrl"`
	GitHubState     string    `gorm:"column:githubState" json:"githubState"`
	Labels          []string  `gorm:"column:labels;serializer:json" json:"labels"`
	IssueType       string    `gorm:"column:issueType" json:"issueType"`
	LocalStatus     string    `gorm:"column:localStatus" json:"localStatus"`
	Priority        string    `gorm:"column:priority" json:"priority"`
	GitHubCreatedAt time.Time `gorm:"column:githubCreatedAt" json:"githubCreatedAt"`
	GitHubUpdatedAt time.Time `gorm:"column:githubUpdatedAt" json:"githubUpdatedAt"`
	SyncedAt        time.Time `gorm:"column:syncedAt" json:"syncedAt"`
	CreatedAt       time.Time `gorm:"column:createdAt" json:"createdAt"`
	UpdatedAt       time.Time `gorm:"column:updatedAt" json:"updatedAt"`
}

func (GitHubIssue) TableName() string { return "github_issues" }

type GitHubIssueComment struct {
	ID              uint64    `gorm:"column:id;primaryKey" json:"id"`
	IssueID         uint64    `gorm:"column:issueId" json:"issueId"`
	ExternalID      uint64    `gorm:"column:externalId" json:"externalId"`
	Body            string    `gorm:"column:body" json:"body"`
	Author          string    `gorm:"column:author" json:"author"`
	HTMLURL         string    `gorm:"column:htmlUrl" json:"htmlUrl"`
	GitHubCreatedAt time.Time `gorm:"column:githubCreatedAt" json:"githubCreatedAt"`
	GitHubUpdatedAt time.Time `gorm:"column:githubUpdatedAt" json:"githubUpdatedAt"`
}

func (GitHubIssueComment) TableName() string { return "github_issue_comments" }

type TriageEvent struct {
	ID          uint64    `gorm:"column:id;primaryKey" json:"id"`
	IssueID     uint64    `gorm:"column:issueId" json:"issueId"`
	OldStatus   string    `gorm:"column:oldStatus" json:"oldStatus"`
	NewStatus   string    `gorm:"column:newStatus" json:"newStatus"`
	OldPriority string    `gorm:"column:oldPriority" json:"oldPriority"`
	NewPriority string    `gorm:"column:newPriority" json:"newPriority"`
	Note        string    `gorm:"column:note" json:"note"`
	CreatedAt   time.Time `gorm:"column:createdAt" json:"createdAt"`
}

func (TriageEvent) TableName() string { return "triage_events" }

type FeedbackReport struct {
	ID             uint64    `gorm:"column:id;primaryKey" json:"id"`
	RepositoryID   uint64    `gorm:"column:repositoryId" json:"repositoryId"`
	Content        string    `gorm:"column:content" json:"content"`
	Metrics        string    `gorm:"column:metrics" json:"metrics"`
	ReferencesJSON string    `gorm:"column:referencesJson" json:"referencesJson"`
	CreatedAt      time.Time `gorm:"column:createdAt" json:"createdAt"`
}

func (FeedbackReport) TableName() string { return "feedback_reports" }

type DatasetReport struct {
	ID          uint64    `gorm:"column:id;primaryKey" json:"id"`
	DatasetID   string    `gorm:"column:datasetId" json:"datasetId"`
	SourceKey   string    `gorm:"column:sourceKey" json:"sourceKey"`
	DatasetName string    `gorm:"column:datasetName" json:"datasetName"`
	Content     string    `gorm:"column:content" json:"content"`
	Metrics     string    `gorm:"column:metrics" json:"metrics"`
	CreatedAt   time.Time `gorm:"column:createdAt" json:"createdAt"`
}

func (DatasetReport) TableName() string { return "dataset_reports" }

type ImportBatch struct {
	ID           uint64    `gorm:"column:id;primaryKey"`
	DatasetID    string    `gorm:"column:datasetId"`
	FileName     string    `gorm:"column:fileName"`
	TotalCount   int       `gorm:"column:totalCount"`
	AddedCount   int       `gorm:"column:addedCount"`
	SkippedCount int       `gorm:"column:skippedCount"`
	FailedCount  int       `gorm:"column:failedCount"`
	ErrorsJSON   string    `gorm:"column:errorsJson"`
	CreatedAt    time.Time `gorm:"column:createdAt"`
}

func (ImportBatch) TableName() string { return "import_batches" }

type ImportPreview struct {
	ID           string    `gorm:"column:id;primaryKey"`
	DatasetID    string    `gorm:"column:datasetId"`
	CreatedBy    uint64    `gorm:"column:createdBy"`
	FileName     string    `gorm:"column:fileName"`
	FilePath     string    `gorm:"column:filePath"`
	MappingJSON  string    `gorm:"column:mappingJson"`
	TotalCount   int       `gorm:"column:totalCount"`
	ValidCount   int       `gorm:"column:validCount"`
	InvalidCount int       `gorm:"column:invalidCount"`
	ErrorsJSON   string    `gorm:"column:errorsJson"`
	CreatedAt    time.Time `gorm:"column:createdAt"`
	ExpiresAt    time.Time `gorm:"column:expiresAt"`
}

func (ImportPreview) TableName() string { return "import_previews" }

type ImportJob struct {
	ID             uint64    `gorm:"column:id;primaryKey"`
	PreviewID      string    `gorm:"column:previewId"`
	DatasetID      string    `gorm:"column:datasetId"`
	BatchID        uint64    `gorm:"column:batchId"`
	Status         string    `gorm:"column:status"`
	TotalCount     int       `gorm:"column:totalCount"`
	ProcessedCount int       `gorm:"column:processedCount"`
	AddedCount     int       `gorm:"column:addedCount"`
	SkippedCount   int       `gorm:"column:skippedCount"`
	FailedCount    int       `gorm:"column:failedCount"`
	ErrorMessage   string    `gorm:"column:errorMessage"`
	CreatedAt      time.Time `gorm:"column:createdAt"`
	UpdatedAt      time.Time `gorm:"column:updatedAt"`
}

func (ImportJob) TableName() string { return "import_jobs" }

type CommentOrigin struct {
	CommentID uint64    `gorm:"column:commentId;primaryKey"`
	DatasetID string    `gorm:"column:datasetId"`
	DedupHash string    `gorm:"column:dedupHash"`
	BatchID   uint64    `gorm:"column:batchId"`
	SourceID  string    `gorm:"column:sourceId"`
	SourceURL string    `gorm:"column:sourceUrl"`
	CreatedAt time.Time `gorm:"column:createdAt"`
}

func (CommentOrigin) TableName() string { return "comment_origins" }

type ProblemCard struct {
	ID                  uint64     `gorm:"column:id;primaryKey"`
	Kind                string     `gorm:"column:kind;default:problem"`
	MergedInto          *uint64    `gorm:"column:mergedInto"`
	DatasetID           string     `gorm:"column:datasetId"`
	Title               string     `gorm:"column:title"`
	GroupKey            string     `gorm:"column:groupKey"`
	Status              string     `gorm:"column:status"`
	Priority            string     `gorm:"column:priority"`
	Note                string     `gorm:"column:note"`
	AssigneeID          *uint64    `gorm:"column:assigneeId"`
	DueAt               *time.Time `gorm:"column:dueAt"`
	ResolvedAt          *time.Time `gorm:"column:resolvedAt"`
	EffectiveAt         *time.Time `gorm:"column:effectiveAt"`
	RecurrenceAt        *time.Time `gorm:"column:recurrenceAt"`
	RecurrenceCommentID *uint64    `gorm:"column:recurrenceCommentId"`
	CreatedAt           time.Time  `gorm:"column:createdAt"`
	UpdatedAt           time.Time  `gorm:"column:updatedAt"`
}

func (ProblemCard) TableName() string { return "problem_cards" }

type ProblemCommentLink struct {
	CommentID  uint64    `gorm:"column:commentId;primaryKey"`
	ProblemID  uint64    `gorm:"column:problemId"`
	AssignedAt time.Time `gorm:"column:assignedAt"`
	Source     string    `gorm:"column:source"`
	Evidence   string    `gorm:"column:evidence"`
}

func (ProblemCommentLink) TableName() string { return "problem_comment_links" }

type ProblemEvent struct {
	ID        uint64    `gorm:"column:id;primaryKey" json:"id"`
	ProblemID uint64    `gorm:"column:problemId" json:"problemId"`
	Kind      string    `gorm:"column:kind" json:"kind"`
	Detail    string    `gorm:"column:detail" json:"detail"`
	ActorID   *uint64   `gorm:"column:actorId" json:"actorId"`
	CreatedAt time.Time `gorm:"column:createdAt" json:"createdAt"`
}

func (ProblemEvent) TableName() string { return "problem_events" }

type ProblemReport struct {
	ID             uint64    `gorm:"column:id;primaryKey"`
	DatasetID      string    `gorm:"column:datasetId"`
	Content        string    `gorm:"column:content"`
	Metrics        string    `gorm:"column:metrics"`
	ReferencesJSON string    `gorm:"column:referencesJson"`
	CreatedAt      time.Time `gorm:"column:createdAt"`
}

func (ProblemReport) TableName() string { return "problem_reports" }

type ClassificationLabel struct {
	ID                 uint64     `gorm:"column:id;primaryKey"`
	DatasetID          string     `gorm:"column:datasetId"`
	CommentID          uint64     `gorm:"column:commentId"`
	PredictedProblemID *uint64    `gorm:"column:predictedProblemId"`
	GoldProblemID      *uint64    `gorm:"column:goldProblemId"`
	ReviewerID         *uint64    `gorm:"column:reviewerId"`
	ReviewedAt         *time.Time `gorm:"column:reviewedAt"`
	CreatedAt          time.Time  `gorm:"column:createdAt"`
}

func (ClassificationLabel) TableName() string { return "classification_labels" }

type AlertEvidence struct {
	AlertID   uint64 `gorm:"column:alertId;primaryKey"`
	CommentID uint64 `gorm:"column:commentId;primaryKey"`
}

func (AlertEvidence) TableName() string { return "alert_evidence" }
