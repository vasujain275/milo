package chat

// StreamEvent is the SSE payload contract for Milo chat.
// event: delta => assistant text chunk
// event: recommendation_card => structured recommendation card
// event: done => stream finished normally
// event: error => streaming failed
type StreamEvent struct {
	Type           string `json:"type"`
	Text           string `json:"text,omitempty"`
	Message        string `json:"message,omitempty"`
	UnifiedTitleID string `json:"unified_title_id,omitempty"`
	TitleType      string `json:"title_type,omitempty"`
	Title          string `json:"title,omitempty"`
	Metadata       string `json:"metadata,omitempty"`
	Rationale      string `json:"rationale,omitempty"`
}

type StreamRequest struct {
	Message string `json:"message"`
}
