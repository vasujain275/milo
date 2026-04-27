package agent

import (
	"context"
	"encoding/json"
)

// Request is the runtime input for a one-turn Milo interaction.
type Request struct {
	Message string
	Context string
}

// Event is the runtime SSE payload contract.
type Event struct {
	Type       string      `json:"type"`
	Text       string      `json:"text,omitempty"`
	Message    string      `json:"message,omitempty"`
	ToolCall   *ToolCall   `json:"tool_call,omitempty"`
	ToolResult *ToolResult `json:"tool_result,omitempty"`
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
	ID      string `json:"id,omitempty"`
	Name    string `json:"name,omitempty"`
	Step    int    `json:"step,omitempty"`
	Output  string `json:"output,omitempty"`
	Error   string `json:"error,omitempty"`
	Skipped bool   `json:"skipped,omitempty"`
}

// Runner streams assistant events.
type Runner interface {
	Stream(ctx context.Context, req Request, emit func(Event) error) error
}
