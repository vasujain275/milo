package agent

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/zendev-sh/goai"
	"github.com/zendev-sh/goai/provider"
)

type fakeStream struct {
	chunks []provider.StreamChunk
	err    error
}

func (s fakeStream) Stream() <-chan provider.StreamChunk {
	ch := make(chan provider.StreamChunk, len(s.chunks))
	go func() {
		defer close(ch)
		for _, chunk := range s.chunks {
			ch <- chunk
		}
	}()
	return ch
}

func (s fakeStream) Err() error { return s.err }

func TestRuntimeStreamEmitsToolChunks(t *testing.T) {
	wantInput := json.RawMessage(`{"title":"Inception"}`)
	r := &Runtime{
		model:  "gpt-5-mini",
		apiKey: "test-key",
		streamText: func(context.Context, provider.LanguageModel, ...goai.Option) (streamHandle, error) {
			return fakeStream{
				chunks: []provider.StreamChunk{
					{Type: provider.ChunkToolCall, ToolCallID: "call-1", ToolName: "lookup_title", ToolInput: string(wantInput)},
					{Type: provider.ChunkToolResult, ToolCallID: "call-1", ToolName: "lookup_title"},
				},
			}, nil
		},
	}

	var events []Event
	err := r.Stream(context.Background(), Request{Message: "Tell me something"}, func(event Event) error {
		events = append(events, event)
		return nil
	})
	if err != nil {
		t.Fatalf("Stream() error = %v", err)
	}
	if got := len(events); got != 3 {
		t.Fatalf("len(events) = %d, want 3", got)
	}
	if events[0].Type != "tool_call" || events[0].ToolCall == nil {
		t.Fatalf("events[0] = %+v, want tool_call event with payload", events[0])
	}
	if events[0].ToolCall.ID != "call-1" || events[0].ToolCall.Name != "lookup_title" || string(events[0].ToolCall.Input) != string(wantInput) {
		t.Fatalf("events[0].ToolCall = %+v, want id/name/input copied", events[0].ToolCall)
	}
	if events[1].Type != "tool_result" || events[1].ToolResult == nil {
		t.Fatalf("events[1] = %+v, want tool_result event with payload", events[1])
	}
	if events[1].ToolResult.ID != "call-1" || events[1].ToolResult.Name != "lookup_title" {
		t.Fatalf("events[1].ToolResult = %+v, want id/name copied", events[1].ToolResult)
	}
	if events[2].Type != "done" {
		t.Fatalf("events[2].Type = %q, want done", events[2].Type)
	}
}

func TestRuntimeStreamFallsBackOnStreamError(t *testing.T) {
	wantErr := errors.New("boom")
	r := &Runtime{
		model:  "gpt-5-mini",
		apiKey: "test-key",
		streamText: func(context.Context, provider.LanguageModel, ...goai.Option) (streamHandle, error) {
			return fakeStream{
				chunks: []provider.StreamChunk{{Type: provider.ChunkText, Text: "partial"}, {Type: provider.ChunkError, Error: wantErr}},
				err:    wantErr,
			}, nil
		},
	}

	var events []Event
	err := r.Stream(context.Background(), Request{Message: "Tell me something"}, func(event Event) error {
		events = append(events, event)
		return nil
	})
	if err != nil {
		t.Fatalf("Stream() error = %v, want nil", err)
	}
	if got := len(events); got != 3 {
		t.Fatalf("len(events) = %d, want 3", got)
	}
	if events[0].Type != "delta" || events[0].Text != "partial" {
		t.Fatalf("events[0] = %+v, want emitted text before fallback", events[0])
	}
	if events[1].Type != "delta" || events[1].Text != streamFailureFallbackText {
		t.Fatalf("events[1] = %+v, want fallback delta", events[1])
	}
	if events[2].Type != "done" {
		t.Fatalf("events[2].Type = %q, want done", events[2].Type)
	}
}

func TestRuntimeStreamMissingApiKeyError(t *testing.T) {
	r := &Runtime{}
	err := r.Stream(context.Background(), Request{Message: "Tell me something"}, func(Event) error { return nil })
	if err == nil || err.Error() != "chat provider not configured: OPENAI_API_KEY is missing" {
		t.Fatalf("Stream() error = %v, want missing api key error", err)
	}
}
