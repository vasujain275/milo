package agent

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/vasujain275/milo/internal/logging"
	"github.com/zendev-sh/goai"
	"github.com/zendev-sh/goai/provider"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

type fakeStream struct {
	chunks []provider.StreamChunk
	err    error
}

func newObservedLogger() (*logging.Logger, *observer.ObservedLogs) {
	core, observed := observer.New(zap.DebugLevel)
	return &logging.Logger{SugaredLogger: zap.New(core).Sugar()}, observed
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

func TestRuntimeStreamReturnsErrorOnChunkError(t *testing.T) {
	wantErr := errors.New("boom")
	logger, observed := newObservedLogger()
	r := &Runtime{
		model:  "gpt-5-mini",
		apiKey: "test-key",
		logger: logger,
		streamText: func(context.Context, provider.LanguageModel, ...goai.Option) (streamHandle, error) {
			return fakeStream{
				chunks: []provider.StreamChunk{
					{Type: provider.ChunkText, Text: "partial"},
					{Type: provider.ChunkError, Error: wantErr},
				},
			}, nil
		},
	}

	var events []Event
	err := r.Stream(context.Background(), Request{Message: "Tell me something"}, func(event Event) error {
		events = append(events, event)
		return nil
	})
	if !errors.Is(err, wantErr) {
		t.Fatalf("Stream() error = %v, want %v", err, wantErr)
	}
	var streamErr *StreamFailureError
	if !errors.As(err, &streamErr) {
		t.Fatalf("Stream() error = %T, want StreamFailureError", err)
	}
	if streamErr.Stage != "chunk_error" {
		t.Fatalf("streamErr.Stage = %q, want chunk_error", streamErr.Stage)
	}
	if got := len(events); got != 1 {
		t.Fatalf("len(events) = %d, want 1", got)
	}
	if events[0].Type != "delta" || events[0].Text != "partial" {
		t.Fatalf("events[0] = %+v, want emitted text before failure", events[0])
	}
	entries := observed.All()
	foundStage := false
	for _, entry := range entries {
		if entry.Message != "chat provider stream failed" {
			continue
		}
		if entry.ContextMap()["stage"] != "chunk_error" {
			t.Fatalf("stage = %v, want chunk_error", entry.ContextMap()["stage"])
		}
		if entry.ContextMap()["error"] != wantErr.Error() {
			t.Fatalf("error = %v, want %v", entry.ContextMap()["error"], wantErr)
		}
		foundStage = true
		break
	}
	if !foundStage {
		t.Fatal("missing provider stream failure log")
	}
}

func TestRuntimeStreamReturnsErrorOnStreamErr(t *testing.T) {
	wantErr := errors.New("stream end failed")
	logger, observed := newObservedLogger()
	r := &Runtime{
		model:  "gpt-5-mini",
		apiKey: "test-key",
		logger: logger,
		streamText: func(context.Context, provider.LanguageModel, ...goai.Option) (streamHandle, error) {
			return fakeStream{
				chunks: []provider.StreamChunk{{Type: provider.ChunkText, Text: "partial"}},
				err:    wantErr,
			}, nil
		},
	}

	var events []Event
	err := r.Stream(context.Background(), Request{Message: "Tell me something"}, func(event Event) error {
		events = append(events, event)
		return nil
	})
	if !errors.Is(err, wantErr) {
		t.Fatalf("Stream() error = %v, want %v", err, wantErr)
	}
	var streamErr *StreamFailureError
	if !errors.As(err, &streamErr) {
		t.Fatalf("Stream() error = %T, want StreamFailureError", err)
	}
	if streamErr.Stage != "stream_err" {
		t.Fatalf("streamErr.Stage = %q, want stream_err", streamErr.Stage)
	}
	if got := len(events); got != 1 {
		t.Fatalf("len(events) = %d, want 1", got)
	}
	if events[0].Type != "delta" || events[0].Text != "partial" {
		t.Fatalf("events[0] = %+v, want emitted text before failure", events[0])
	}
	entries := observed.All()
	foundStage := false
	for _, entry := range entries {
		if entry.Message != "chat provider stream failed" {
			continue
		}
		if entry.ContextMap()["stage"] != "stream_err" {
			t.Fatalf("stage = %v, want stream_err", entry.ContextMap()["stage"])
		}
		if entry.ContextMap()["error"] != wantErr.Error() {
			t.Fatalf("error = %v, want %v", entry.ContextMap()["error"], wantErr)
		}
		foundStage = true
		break
	}
	if !foundStage {
		t.Fatal("missing stream end failure log")
	}
}

func TestRuntimeStreamReturnsErrorOnStreamCreationFailure(t *testing.T) {
	wantErr := errors.New("create failed")
	logger, observed := newObservedLogger()
	r := &Runtime{
		model:  "gpt-5-mini",
		apiKey: "test-key",
		logger: logger,
		streamText: func(context.Context, provider.LanguageModel, ...goai.Option) (streamHandle, error) {
			return nil, wantErr
		},
	}

	err := r.Stream(context.Background(), Request{Message: "Tell me something"}, func(Event) error { return nil })
	if !errors.Is(err, wantErr) {
		t.Fatalf("Stream() error = %v, want %v", err, wantErr)
	}
	var streamErr *StreamFailureError
	if !errors.As(err, &streamErr) {
		t.Fatalf("Stream() error = %T, want StreamFailureError", err)
	}
	if streamErr.Stage != "stream_create" {
		t.Fatalf("streamErr.Stage = %q, want stream_create", streamErr.Stage)
	}
	entries := observed.All()
	found := false
	for _, entry := range entries {
		if entry.Message != "chat provider stream failed" {
			continue
		}
		if entry.ContextMap()["stage"] != "stream_create" {
			t.Fatalf("stage = %v, want stream_create", entry.ContextMap()["stage"])
		}
		if entry.ContextMap()["error"] != wantErr.Error() {
			t.Fatalf("error = %v, want %v", entry.ContextMap()["error"], wantErr)
		}
		found = true
		break
	}
	if !found {
		t.Fatal("missing stream creation failure log")
	}
}

func TestRuntimeStreamMissingApiKeyError(t *testing.T) {
	r := &Runtime{}
	err := r.Stream(context.Background(), Request{Message: "Tell me something"}, func(Event) error { return nil })
	if err == nil || err.Error() != "chat provider not configured: OPENAI_API_KEY is missing" {
		t.Fatalf("Stream() error = %v, want missing api key error", err)
	}
}
