package memory

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"github.com/vasujain275/milo/internal/adapters/postgres"
)

type Category string

const (
	CategoryAnimeTaste             Category = "anime_taste"
	CategoryWesternTaste           Category = "western_taste"
	CategoryAvoidances             Category = "avoidances"
	CategoryCurrentContext         Category = "current_context"
	CategoryGlobalTaste            Category = "global_taste"
	CategoryBroadPersonalContext   Category = "broad_personal_context"
	CategoryRecommendationBehavior Category = "recommendation_behavior"
	CategoryEntertainmentTaste     Category = "entertainment_taste"
)

type Sensitivity = postgres.MemorySensitivity

type SourceType = postgres.MemorySourceType

type EventType = postgres.MemoryEventType

type SummaryType = postgres.MemorySummaryType

type ProposalStatus = postgres.MemoryProposalStatus

const (
	SensitivityNormal    = postgres.MemorySensitivityNormal
	SensitivityPrivate   = postgres.MemorySensitivityPrivate
	SensitivitySensitive = postgres.MemorySensitivitySensitive
)

const (
	SourceTypeExplicit   = postgres.MemorySourceTypeExplicit
	SourceTypeCorrection = postgres.MemorySourceTypeCorrection
	SourceTypeInferred   = postgres.MemorySourceTypeInferred
	SourceTypeImport     = postgres.MemorySourceTypeImport
	SourceTypeSystem     = postgres.MemorySourceTypeSystem
)

const (
	EventTypeCreate         = postgres.MemoryEventTypeCreate
	EventTypeUpdate         = postgres.MemoryEventTypeUpdate
	EventTypeReinforce      = postgres.MemoryEventTypeReinforce
	EventTypePropose        = postgres.MemoryEventTypePropose
	EventTypeConfirm        = postgres.MemoryEventTypeConfirm
	EventTypeDelete         = postgres.MemoryEventTypeDelete
	EventTypeReindex        = postgres.MemoryEventTypeReindex
	EventTypeSummarize      = postgres.MemoryEventTypeSummarize
	EventTypeCompactSession = postgres.MemoryEventTypeCompactSession
)

const (
	SummaryTypeGlobalTaste    = postgres.MemorySummaryTypeGlobalTaste
	SummaryTypeAnimeTaste     = postgres.MemorySummaryTypeAnimeTaste
	SummaryTypeWesternTaste   = postgres.MemorySummaryTypeWesternTaste
	SummaryTypeAvoidances     = postgres.MemorySummaryTypeAvoidances
	SummaryTypeCurrentContext = postgres.MemorySummaryTypeCurrentContext
)

const (
	ProposalStatusPending   = postgres.MemoryProposalStatusPending
	ProposalStatusConfirmed = postgres.MemoryProposalStatusConfirmed
	ProposalStatusDismissed = postgres.MemoryProposalStatusDismissed
	ProposalStatusExpired   = postgres.MemoryProposalStatusExpired
)

type Fact struct {
	ID               uuid.UUID       `json:"id"`
	UserID           uuid.UUID       `json:"user_id"`
	Category         Category        `json:"category"`
	TypedKey         *string         `json:"typed_key,omitempty"`
	NormalizedValue  *string         `json:"normalized_value,omitempty"`
	Subject          *string         `json:"subject,omitempty"`
	Predicate        *string         `json:"predicate,omitempty"`
	Object           *string         `json:"object,omitempty"`
	Details          json.RawMessage `json:"details,omitempty"`
	Sensitivity      Sensitivity     `json:"sensitivity"`
	SourceType       SourceType      `json:"source_type"`
	SourceIDs        []string        `json:"source_ids,omitempty"`
	Confidence       float32         `json:"confidence"`
	Importance       float32         `json:"importance"`
	EvidenceQuote    *string         `json:"evidence_quote,omitempty"`
	FirstObservedAt  time.Time       `json:"first_observed_at"`
	LastReinforcedAt time.Time       `json:"last_reinforced_at"`
	CreatedAt        time.Time       `json:"created_at"`
	UpdatedAt        time.Time       `json:"updated_at"`
}

type FactInput struct {
	Category        Category        `json:"category"`
	TypedKey        *string         `json:"typed_key,omitempty"`
	NormalizedValue *string         `json:"normalized_value,omitempty"`
	Subject         *string         `json:"subject,omitempty"`
	Predicate       *string         `json:"predicate,omitempty"`
	Object          *string         `json:"object,omitempty"`
	Details         json.RawMessage `json:"details,omitempty"`
	Sensitivity     Sensitivity     `json:"sensitivity"`
	SourceType      SourceType      `json:"source_type"`
	SourceIDs       []string        `json:"source_ids,omitempty"`
	Confidence      float32         `json:"confidence"`
	Importance      float32         `json:"importance"`
	EvidenceQuote   *string         `json:"evidence_quote,omitempty"`
}

type FactUpdate struct {
	Category        *Category        `json:"category,omitempty"`
	TypedKey        *string          `json:"typed_key,omitempty"`
	NormalizedValue *string          `json:"normalized_value,omitempty"`
	Subject         *string          `json:"subject,omitempty"`
	Predicate       *string          `json:"predicate,omitempty"`
	Object          *string          `json:"object,omitempty"`
	Details         *json.RawMessage `json:"details,omitempty"`
	Sensitivity     *Sensitivity     `json:"sensitivity,omitempty"`
	SourceType      *SourceType      `json:"source_type,omitempty"`
	SourceIDs       *[]string        `json:"source_ids,omitempty"`
	Confidence      *float32         `json:"confidence,omitempty"`
	Importance      *float32         `json:"importance,omitempty"`
	EvidenceQuote   *string          `json:"evidence_quote,omitempty"`
}

type FactListFilter struct {
	Categories  []Category   `json:"categories,omitempty"`
	Sensitivity *Sensitivity `json:"sensitivity,omitempty"`
	SourceType  *SourceType  `json:"source_type,omitempty"`
	Limit       int          `json:"limit,omitempty"`
	Offset      int          `json:"offset,omitempty"`
}

type Proposal struct {
	ID                 uuid.UUID       `json:"id"`
	UserID             uuid.UUID       `json:"user_id"`
	Fact               FactInput       `json:"fact"`
	Reasoning          json.RawMessage `json:"reasoning,omitempty"`
	EvidenceMessageIDs []string        `json:"evidence_message_ids,omitempty"`
	Status             ProposalStatus  `json:"status"`
	CreatedAt          time.Time       `json:"created_at"`
	ExpiresAt          *time.Time      `json:"expires_at,omitempty"`
	ResolvedAt         *time.Time      `json:"resolved_at,omitempty"`
}

type ProposalInput struct {
	Fact               FactInput       `json:"fact"`
	Reasoning          json.RawMessage `json:"reasoning,omitempty"`
	EvidenceMessageIDs []string        `json:"evidence_message_ids,omitempty"`
	ExpiresAt          *time.Time      `json:"expires_at,omitempty"`
}

type ProposalResult struct {
	Proposal Proposal `json:"proposal"`
	Fact     *Fact    `json:"fact,omitempty"`
}

type Summary struct {
	ID                 uuid.UUID   `json:"id"`
	UserID             uuid.UUID   `json:"user_id"`
	SummaryType        SummaryType `json:"summary_type"`
	SummaryText        string      `json:"summary_text"`
	FactIDs            []uuid.UUID `json:"fact_ids"`
	Version            int32       `json:"version"`
	QualityScore       float32     `json:"quality_score"`
	GeneratedAt        time.Time   `json:"generated_at"`
	RefreshScheduledAt *time.Time  `json:"refresh_scheduled_at,omitempty"`
	RefreshedAt        *time.Time  `json:"refreshed_at,omitempty"`
	CreatedAt          time.Time   `json:"created_at"`
	UpdatedAt          time.Time   `json:"updated_at"`
}

type SummaryRefreshRequest struct {
	Types []SummaryType `json:"types,omitempty"`
}

type SummaryGenerateRequest struct {
	UserID      uuid.UUID   `json:"user_id"`
	SummaryType SummaryType `json:"summary_type"`
	Facts       []Fact      `json:"facts"`
}

type GeneratedSummary struct {
	SummaryType  SummaryType `json:"summary_type"`
	SummaryText  string      `json:"summary_text"`
	CitedFactIDs []uuid.UUID `json:"cited_fact_ids"`
	QualityScore float32     `json:"quality_score"`
}

type SessionHandoff struct {
	Source string `json:"source,omitempty"`
	Target string `json:"target,omitempty"`
	Notes  string `json:"notes,omitempty"`
}

type SessionActionRef struct {
	ID    string `json:"id"`
	Kind  string `json:"kind,omitempty"`
	Label string `json:"label,omitempty"`
}

type SessionMoodContext struct {
	Mood  string `json:"mood,omitempty"`
	Tone  string `json:"tone,omitempty"`
	Notes string `json:"notes,omitempty"`
}

type SessionRef struct {
	ID    string `json:"id"`
	Type  string `json:"type,omitempty"`
	Label string `json:"label,omitempty"`
}

type SessionTurn struct {
	Role      string    `json:"role"`
	Content   string    `json:"content"`
	CreatedAt time.Time `json:"created_at,omitempty"`
}

type SessionState struct {
	ID                      uuid.UUID           `json:"id"`
	UserID                  uuid.UUID           `json:"user_id"`
	ConversationID          uuid.UUID           `json:"conversation_id"`
	CurrentIntent           *string             `json:"current_intent,omitempty"`
	ActiveConstraints       []string            `json:"active_constraints,omitempty"`
	SourceHandoff           *SessionHandoff     `json:"source_handoff,omitempty"`
	RecentTitleDecisionIDs  []uuid.UUID         `json:"recent_title_decision_ids,omitempty"`
	PendingConfirmActions   []SessionActionRef  `json:"pending_confirm_actions,omitempty"`
	UnresolvedUserQuestions []string            `json:"unresolved_user_questions,omitempty"`
	CurrentMoodContext      *SessionMoodContext `json:"current_mood_context,omitempty"`
	ToolResultRefs          []SessionRef        `json:"tool_result_refs,omitempty"`
	CandidatePoolRefs       []SessionRef        `json:"candidate_pool_refs,omitempty"`
	LastResponseSummary     *string             `json:"last_response_summary,omitempty"`
	RawTurnWindow           []SessionTurn       `json:"raw_turn_window,omitempty"`
	CompactionMetadata      map[string]any      `json:"compaction_metadata,omitempty"`
	PromptBudgetPct         float32             `json:"prompt_budget_pct"`
	LastCompactedAt         *time.Time          `json:"last_compacted_at,omitempty"`
	CreatedAt               time.Time           `json:"created_at"`
	UpdatedAt               time.Time           `json:"updated_at"`
}

type SessionStateInput struct {
	CurrentIntent           *string             `json:"current_intent,omitempty"`
	ActiveConstraints       []string            `json:"active_constraints,omitempty"`
	SourceHandoff           *SessionHandoff     `json:"source_handoff,omitempty"`
	RecentTitleDecisionIDs  []uuid.UUID         `json:"recent_title_decision_ids,omitempty"`
	PendingConfirmActions   []SessionActionRef  `json:"pending_confirm_actions,omitempty"`
	UnresolvedUserQuestions []string            `json:"unresolved_user_questions,omitempty"`
	CurrentMoodContext      *SessionMoodContext `json:"current_mood_context,omitempty"`
	ToolResultRefs          []SessionRef        `json:"tool_result_refs,omitempty"`
	CandidatePoolRefs       []SessionRef        `json:"candidate_pool_refs,omitempty"`
	LastResponseSummary     *string             `json:"last_response_summary,omitempty"`
	RawTurnWindow           []SessionTurn       `json:"raw_turn_window,omitempty"`
	CompactionMetadata      map[string]any      `json:"compaction_metadata,omitempty"`
	PromptBudgetPct         float32             `json:"prompt_budget_pct"`
	LastCompactedAt         *time.Time          `json:"last_compacted_at,omitempty"`
}

type SessionStateUpdate struct {
	CurrentIntent           *string             `json:"current_intent,omitempty"`
	ActiveConstraints       *[]string           `json:"active_constraints,omitempty"`
	SourceHandoff           *SessionHandoff     `json:"source_handoff,omitempty"`
	RecentTitleDecisionIDs  *[]uuid.UUID        `json:"recent_title_decision_ids,omitempty"`
	PendingConfirmActions   *[]SessionActionRef `json:"pending_confirm_actions,omitempty"`
	UnresolvedUserQuestions *[]string           `json:"unresolved_user_questions,omitempty"`
	CurrentMoodContext      *SessionMoodContext `json:"current_mood_context,omitempty"`
	ToolResultRefs          *[]SessionRef       `json:"tool_result_refs,omitempty"`
	CandidatePoolRefs       *[]SessionRef       `json:"candidate_pool_refs,omitempty"`
	LastResponseSummary     *string             `json:"last_response_summary,omitempty"`
	RawTurnWindow           *[]SessionTurn      `json:"raw_turn_window,omitempty"`
	CompactionMetadata      map[string]any      `json:"compaction_metadata,omitempty"`
	PromptBudgetPct         *float32            `json:"prompt_budget_pct,omitempty"`
	LastCompactedAt         *time.Time          `json:"last_compacted_at,omitempty"`
}
