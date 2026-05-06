package agent

import (
	"context"
	"encoding/json"
	"fmt"
)

// Request is the runtime input for a one-turn Milo interaction.
type Request struct {
	Message string
	Context string
}

// Event is the runtime SSE payload contract.
// Emitted types: delta, tool_call, tool_result, done.
type Event struct {
	Type       string      `json:"type"`
	Text       string      `json:"text,omitempty"`
	Message    string      `json:"message,omitempty"`
	ToolCall   *ToolCall   `json:"tool_call,omitempty"`
	ToolResult *ToolResult `json:"tool_result,omitempty"`
}

// StreamFailureError reports a provider/runtime streaming failure stage.
type StreamFailureError struct {
	Stage string
	Err   error
}

func (e *StreamFailureError) Error() string {
	if e == nil {
		return ""
	}
	if e.Stage == "" {
		return e.Err.Error()
	}
	return fmt.Sprintf("chat stream failed at %s: %v", e.Stage, e.Err)
}

func (e *StreamFailureError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

// ToolCall captures an LLM-requested tool invocation.
type ToolCall struct {
	ID    string          `json:"id,omitempty"`
	Name  string          `json:"name,omitempty"`
	Step  int             `json:"step,omitempty"`
	Input json.RawMessage `json:"input,omitempty"`
}

// ToolResult captures the outcome of a tool invocation.
type ToolResult struct {
	ID        string           `json:"id,omitempty"`
	Name      string           `json:"name,omitempty"`
	Step      int              `json:"step,omitempty"`
	Output    string           `json:"output,omitempty"`
	Error     string           `json:"error,omitempty"`
	Skipped   bool             `json:"skipped,omitempty"`
	TitleRefs []TitleReference `json:"title_refs,omitempty"`
}

// TitleReference is structured title metadata surfaced from tool results.
type TitleReference struct {
	TitleID        string            `json:"title_id,omitempty"`
	UnifiedTitleID string            `json:"unified_title_id,omitempty"`
	MediaType      string            `json:"media_type,omitempty"`
	Title          string            `json:"title,omitempty"`
	Year           int               `json:"year,omitempty"`
	PosterURL      string            `json:"poster_url,omitempty"`
	QuickReason    string            `json:"quick_reason,omitempty"`
	ProviderIDs    map[string]string `json:"provider_ids,omitempty"`
}

// Runner streams assistant events.
type Runner interface {
	Stream(ctx context.Context, req Request, emit func(Event) error) error
}
