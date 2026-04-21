package chat

// StreamEvent is the SSE payload contract for Milo chat.
// event: delta => assistant text chunk
// event: done  => stream finished normally
// event: error => streaming failed
type StreamEvent struct {
	Type    string `json:"type"`
	Text    string `json:"text,omitempty"`
	Message string `json:"message,omitempty"`
}

type StreamRequest struct {
	Message string `json:"message"`
}
