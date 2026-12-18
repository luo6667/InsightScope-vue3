package data

import "time"

// WikiFields are edited as structured data and rendered to Markdown on write.
type WikiFields struct {
	Title    string `json:"title"`
	Symptoms string `json:"symptoms"`
	Impact   string `json:"impact"`
	// RootCause must come from the original handling notes. AI must never generate it.
	RootCause         string   `json:"root_cause"`
	Workaround        string   `json:"workaround"`
	Resolution        string   `json:"resolution"`
	StandardReply     string   `json:"standard_reply"`
	Tags              []string `gorm:"serializer:json" json:"tags"`
	Module            string   `json:"module"`
	IntroducedVersion string   `json:"introduced_version"`
	FixedVersion      string   `json:"fixed_version"`
}

type WikiPage struct {
	ID            uint64 `json:"id,string"`
	ProblemCardID uint64 `json:"problem_card_id,string"`
	Slug          string `json:"slug"`
	Status        string `json:"status"`
	WikiFields    `gorm:"embedded"`
	ContentMD     string `gorm:"column:content_md" json:"content_md"`
	FeedbackCount int64  `json:"feedback_count"`
	// Nil means no measured peak is available.
	NegativeRatePeak    *float64   `json:"negative_rate_peak"`
	FirstSeenAt         *time.Time `json:"first_seen_at"`
	ResolvedAt          *time.Time `json:"resolved_at"`
	RecurrenceCount     int64      `json:"recurrence_count"`
	CreatedBy           *uint64    `json:"-"`
	ReviewedBy          *uint64    `json:"-"`
	PublishedAt         *time.Time `json:"published_at"`
	GenerationStatus    string     `json:"generation_status"`
	GenerationError     string     `json:"generation_error"`
	GenerationAttempt   uint32     `json:"-"`
	GenerationStartedAt *time.Time `json:"-"`
	Nonce               []byte     `json:"-"`
	Ciphertext          []byte     `json:"-"`
	CreatedAt           time.Time  `json:"created_at"`
	UpdatedAt           time.Time  `json:"updated_at"`
	DatasetID           string     `gorm:"->;-:migration;column:dataset_id" json:"dataset_id"`
}

type WikiLink struct {
	ID         uint64 `json:"id,string"`
	FromPageID uint64 `json:"from_page_id,string"`
	ToPageID   uint64 `json:"to_page_id,string"`
	LinkType   string `json:"link_type"`
	Title      string `gorm:"->;-:migration" json:"title"`
	Slug       string `gorm:"->;-:migration" json:"slug"`
}

type WikiTimelineEvent struct {
	ID        uint64    `json:"id,string"`
	PageID    uint64    `json:"-"`
	EventType string    `json:"event_type"`
	Note      string    `json:"note"`
	CreatedAt time.Time `json:"created_at"`
}

func (WikiTimelineEvent) TableName() string { return "wiki_timeline" }
