package chat

import "github.com/vasujain275/milo/internal/agent"

// StreamEvent is the SSE payload contract for Milo chat.
// event: delta => assistant text chunk
// event: tool_call => tool invocation request
// event: tool_result => tool invocation result
// event: recommendation_card => structured recommendation card
// event: memory_proposal_card => structured memory proposal card
// event: done => stream finished normally
// event: error => stream failed explicitly
type StreamEvent struct {
	Type               string              `json:"type"`
	Text               string              `json:"text,omitempty"`
	Message            string              `json:"message,omitempty"`
	Card               *RecommendationCard `json:"card,omitempty"`
	MemoryProposalCard *MemoryProposalCard `json:"memory_proposal_card,omitempty"`
	FeedID             string              `json:"feed_id,omitempty"`
	SectionID          string              `json:"section_id,omitempty"`
	SectionNarration   string              `json:"section_narration,omitempty"`
	ToolCall           *agent.ToolCall     `json:"tool_call,omitempty"`
	ToolResult         *agent.ToolResult   `json:"tool_result,omitempty"`
}

type RecommendationCard struct {
	UnifiedTitleID   string   `json:"unified_title_id"`
	TitleType        string   `json:"title_type"`
	CanonicalName    string   `json:"canonical_name"`
	PosterURL        string   `json:"poster_url,omitempty"`
	Year             int      `json:"year,omitempty"`
	ShortRationale   string   `json:"short_rationale,omitempty"`
	MatchedSignals   []string `json:"matched_signals,omitempty"`
	AvailableActions []string `json:"available_actions,omitempty"`
}

type MemoryProposalCard struct {
	ProposalID    string   `json:"proposal_id"`
	Status        string   `json:"status"`
	DisplayText   string   `json:"display_text"`
	Category      string   `json:"category"`
	Sensitivity   string   `json:"sensitivity"`
	EvidenceQuote string   `json:"evidence_quote,omitempty"`
	Reasoning     string   `json:"reasoning,omitempty"`
	SourceIDs     []string `json:"source_ids,omitempty"`
}

type StreamRequest struct {
	Message        string `json:"message"`
	ConversationID string `json:"conversation_id,omitempty"`
}
