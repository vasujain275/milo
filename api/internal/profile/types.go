package profile

import (
	"encoding/json"
	"time"
)

type UserProfile struct {
	ID                    string     `json:"id"`
	Email                 string     `json:"email"`
	Name                  string     `json:"name"`
	Nickname              *string    `json:"nickname,omitempty"`
	DisplayName           *string    `json:"display_name,omitempty"`
	PictureURL            *string    `json:"picture_url,omitempty"`
	ContentIntent         *string    `json:"content_intent,omitempty"`
	OnboardingCompletedAt *time.Time `json:"onboarding_completed_at,omitempty"`
}

type TasteMemoryItem struct {
	Type  string  `json:"type"`
	Value string  `json:"value"`
	Count int     `json:"count"`
	Score float32 `json:"score,omitempty"`
}

type TasteMemory struct {
	Categories map[string][]TasteMemoryItem `json:"categories"`
}

type ProviderConnection struct {
	Connected    bool       `json:"connected"`
	Username     *string    `json:"username,omitempty"`
	ConnectedAt  *time.Time `json:"connected_at,omitempty"`
	ExpiresAt    *time.Time `json:"expires_at,omitempty"`
	ProviderUser *string    `json:"provider_user_id,omitempty"`
}

type ProfileMemoryFact struct {
	ID               string          `json:"id"`
	Category         string          `json:"category"`
	TypedKey         *string         `json:"typed_key,omitempty"`
	NormalizedValue  *string         `json:"normalized_value,omitempty"`
	Subject          *string         `json:"subject,omitempty"`
	Predicate        *string         `json:"predicate,omitempty"`
	Object           *string         `json:"object,omitempty"`
	Details          json.RawMessage `json:"details,omitempty"`
	Sensitivity      string          `json:"sensitivity"`
	SourceType       string          `json:"source_type"`
	SourceIDs        []string        `json:"source_ids,omitempty"`
	Confidence       float32         `json:"confidence"`
	Importance       float32         `json:"importance"`
	EvidenceQuote    *string         `json:"evidence_quote,omitempty"`
	FirstObservedAt  time.Time       `json:"first_observed_at"`
	LastReinforcedAt time.Time       `json:"last_reinforced_at"`
	CreatedAt        time.Time       `json:"created_at"`
	UpdatedAt        time.Time       `json:"updated_at"`
}

type ProfileMemoryFactGroup struct {
	Sensitivity string              `json:"sensitivity"`
	Facts       []ProfileMemoryFact `json:"facts"`
}

type ProfileMemorySummary struct {
	ID                 string     `json:"id"`
	SummaryType        string     `json:"summary_type"`
	SummaryText        string     `json:"summary_text"`
	FactIDs            []string   `json:"fact_ids,omitempty"`
	Version            int32      `json:"version"`
	QualityScore       float32    `json:"quality_score"`
	GeneratedAt        time.Time  `json:"generated_at"`
	RefreshScheduledAt *time.Time `json:"refresh_scheduled_at,omitempty"`
	RefreshedAt        *time.Time `json:"refreshed_at,omitempty"`
	CreatedAt          time.Time  `json:"created_at"`
	UpdatedAt          time.Time  `json:"updated_at"`
}

type ProfileMemorySummaryGroup struct {
	SummaryType string                 `json:"summary_type"`
	Summaries   []ProfileMemorySummary `json:"summaries"`
}

type ProfileMemory struct {
	FactGroups    []ProfileMemoryFactGroup    `json:"fact_groups"`
	SummaryGroups []ProfileMemorySummaryGroup `json:"summary_groups"`
}

type ProfileResponse struct {
	User        UserProfile                   `json:"user"`
	TasteMemory TasteMemory                   `json:"taste_memory"`
	Memory      *ProfileMemory                `json:"memory,omitempty"`
	Providers   map[string]ProviderConnection `json:"providers"`
	WatchStats  map[string]int64              `json:"watch_stats,omitempty"`
}
