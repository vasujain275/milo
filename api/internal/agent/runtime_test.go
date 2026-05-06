package agent

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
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

func applyGoaiOptions(t *testing.T, opts []goai.Option) reflect.Value {
	t.Helper()
	if len(opts) == 0 {
		t.Fatal("expected runtime options")
	}
	configPtrType := reflect.TypeOf(opts[0]).In(0)
	configPtr := reflect.New(configPtrType.Elem())
	for _, opt := range opts {
		reflect.ValueOf(opt).Call([]reflect.Value{configPtr})
	}
	return configPtr.Elem()
}

func invokeToolCallbacks(t *testing.T, opts []goai.Option, start goai.ToolCallStartInfo, result goai.ToolCallInfo) {
	t.Helper()
	config := applyGoaiOptions(t, opts)
	for _, field := range []struct {
		name string
		arg  any
	}{
		{name: "OnToolCallStart", arg: start},
		{name: "OnToolCall", arg: result},
	} {
		callbacks := config.FieldByName(field.name)
		if !callbacks.IsValid() {
			t.Fatalf("missing %s callbacks", field.name)
		}
		for i := 0; i < callbacks.Len(); i++ {
			callbacks.Index(i).Call([]reflect.Value{reflect.ValueOf(field.arg)})
		}
	}
}

func goaiToolsFromOptions(t *testing.T, opts []goai.Option) []goai.Tool {
	t.Helper()
	config := applyGoaiOptions(t, opts)
	toolsField := config.FieldByName("Tools")
	if !toolsField.IsValid() {
		t.Fatal("missing Tools field")
	}
	tools := make([]goai.Tool, toolsField.Len())
	for i := 0; i < toolsField.Len(); i++ {
		tools[i] = toolsField.Index(i).Interface().(goai.Tool)
	}
	return tools
}

func TestNewRuntimeDefaultsGeminiModel(t *testing.T) {
	r := NewRuntime("", "test-key")
	if r.model != "gemini-2.5-flash" {
		t.Fatalf("NewRuntime() model = %q, want gemini-2.5-flash", r.model)
	}
}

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

func TestRuntimeStreamEmitsTitleRefsFromToolOutput(t *testing.T) {
	output, err := marshalToolResultYAML(recommendationFeedOutput{Sections: []recommendationFeedSection{{
		SectionID: "section-1",
		Title:     "Top Picks",
		Cards: []recommendationFeedCard{{
			UnifiedTitleID: "title-1",
			TitleType:      "movie",
			CanonicalName:  "Inception",
			PosterURL:      "https://example.com/poster.jpg",
			Year:           2010,
			ShortRationale: "Mind-bending sci-fi thriller.",
		}},
	}}})
	if err != nil {
		t.Fatalf("marshalToolResultYAML() error = %v", err)
	}
	r := &Runtime{
		model:  "gpt-5-mini",
		apiKey: "test-key",
		streamText: func(_ context.Context, _ provider.LanguageModel, opts ...goai.Option) (streamHandle, error) {
			invokeToolCallbacks(t, opts,
				goai.ToolCallStartInfo{ToolCallID: "call-1", ToolName: "get_recommendation_feed", Step: 1, Input: json.RawMessage(`{}`)},
				goai.ToolCallInfo{ToolCallID: "call-1", ToolName: "get_recommendation_feed", Step: 1, Input: json.RawMessage(`{}`), Output: output},
			)
			return fakeStream{
				chunks: []provider.StreamChunk{{Type: provider.ChunkToolResult, ToolCallID: "call-1", ToolName: "get_recommendation_feed"}},
			}, nil
		},
	}

	var events []Event
	if err := r.Stream(context.Background(), Request{Message: "Tell me something"}, func(event Event) error {
		events = append(events, event)
		return nil
	}); err != nil {
		t.Fatalf("Stream() error = %v", err)
	}
	if got := len(events); got != 3 {
		t.Fatalf("len(events) = %d, want 3", got)
	}
	if events[1].ToolResult == nil {
		t.Fatalf("events[1] = %+v, want tool_result", events[1])
	}
	if got := events[1].ToolResult.TitleRefs; len(got) != 1 {
		t.Fatalf("events[1].ToolResult.TitleRefs = %+v, want 1 ref", got)
	} else {
		if got[0].TitleID != "title-1" || got[0].UnifiedTitleID != "title-1" || got[0].MediaType != "movie" || got[0].Title != "Inception" {
			t.Fatalf("title ref = %+v, want canonical card metadata", got[0])
		}
		if got[0].Year != 2010 || got[0].PosterURL != "https://example.com/poster.jpg" || got[0].QuickReason != "Mind-bending sci-fi thriller." {
			t.Fatalf("title ref = %+v, want year/poster/quick reason", got[0])
		}
	}
}

func TestToolEventDeduperDedupesDuplicateSources(t *testing.T) {
	deduper := newToolEventDeduper()
	wantInput := json.RawMessage(`{"title":"Inception"}`)

	callFromCallback := Event{Type: "tool_call", ToolCall: &ToolCall{ID: "call-1", Name: "lookup_title", Step: 1, Input: wantInput}}
	callFromChunk := Event{Type: "tool_call", ToolCall: &ToolCall{ID: "call-1", Name: "lookup_title", Input: wantInput}}
	if !deduper.Allow(callFromCallback) {
		t.Fatal("first tool_call should be allowed")
	}
	if deduper.Allow(callFromChunk) {
		t.Fatal("duplicate tool_call from chunk source should be dropped")
	}

	resultFromChunk := Event{Type: "tool_result", ToolResult: &ToolResult{ID: "call-1", Name: "lookup_title"}}
	resultFromCallback := Event{Type: "tool_result", ToolResult: &ToolResult{ID: "call-1", Name: "lookup_title", Step: 1, Output: "found"}}
	if !deduper.Allow(resultFromChunk) {
		t.Fatal("first tool_result should be allowed")
	}
	if deduper.Allow(resultFromCallback) {
		t.Fatal("duplicate tool_result from callback source should be dropped")
	}
}

func TestRuntimeStreamDedupesCallbackAndChunkToolEvents(t *testing.T) {
	wantInput := json.RawMessage(`{"title":"Inception"}`)
	r := &Runtime{
		model:  "gpt-5-mini",
		apiKey: "test-key",
		streamText: func(_ context.Context, _ provider.LanguageModel, opts ...goai.Option) (streamHandle, error) {
			invokeToolCallbacks(t, opts,
				goai.ToolCallStartInfo{ToolCallID: "call-1", ToolName: "lookup_title", Step: 1, Input: wantInput},
				goai.ToolCallInfo{ToolCallID: "call-1", ToolName: "lookup_title", Step: 1, Input: wantInput, Output: "found"},
			)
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
	if events[0].Type != "tool_call" || events[0].ToolCall == nil || events[0].ToolCall.ID != "call-1" {
		t.Fatalf("events[0] = %+v, want one deduped tool_call", events[0])
	}
	if events[1].Type != "tool_result" || events[1].ToolResult == nil || events[1].ToolResult.ID != "call-1" {
		t.Fatalf("events[1] = %+v, want one deduped tool_result", events[1])
	}
	if events[2].Type != "done" {
		t.Fatalf("events[2].Type = %q, want done", events[2].Type)
	}
}

func TestRuntimeStreamMemoizesEquivalentToolCalls(t *testing.T) {
	var calls int
	reg := NewRegistry()
	if err := reg.Register(Tool{
		Name:        "lookup_title",
		InputSchema: json.RawMessage(`{"type":"object"}`),
		Execute: func(_ context.Context, _ json.RawMessage) (string, error) {
			calls++
			return "memoized-result", nil
		},
	}); err != nil {
		t.Fatalf("Register() error = %v", err)
	}

	r := &Runtime{
		model:    "gpt-5-mini",
		apiKey:   "test-key",
		registry: reg,
		streamText: func(_ context.Context, _ provider.LanguageModel, opts ...goai.Option) (streamHandle, error) {
			tools := goaiToolsFromOptions(t, opts)
			if len(tools) != 1 {
				t.Fatalf("len(tools) = %d, want 1", len(tools))
			}
			inputA := json.RawMessage(`{ "year": 2010, "title": "Inception" }`)
			inputB := json.RawMessage(`{"title":"Inception","year":2010}`)
			gotA, err := tools[0].Execute(context.Background(), inputA)
			if err != nil {
				t.Fatalf("first Execute() error = %v", err)
			}
			gotB, err := tools[0].Execute(context.Background(), inputB)
			if err != nil {
				t.Fatalf("second Execute() error = %v", err)
			}
			if gotA != gotB {
				t.Fatalf("memoized outputs differ: %q vs %q", gotA, gotB)
			}
			if calls != 1 {
				t.Fatalf("tool Execute called %d times, want 1", calls)
			}
			return fakeStream{}, nil
		},
	}

	if err := r.Stream(context.Background(), Request{Message: "Tell me something"}, func(Event) error { return nil }); err != nil {
		t.Fatalf("Stream() error = %v", err)
	}
}

func TestRuntimeStreamDoesNotMemoizeDifferentToolCalls(t *testing.T) {
	var calls int
	reg := NewRegistry()
	if err := reg.Register(Tool{
		Name:        "lookup_title",
		InputSchema: json.RawMessage(`{"type":"object"}`),
		Execute: func(_ context.Context, _ json.RawMessage) (string, error) {
			calls++
			return "result", nil
		},
	}); err != nil {
		t.Fatalf("Register() error = %v", err)
	}

	r := &Runtime{
		model:    "gpt-5-mini",
		apiKey:   "test-key",
		registry: reg,
		streamText: func(_ context.Context, _ provider.LanguageModel, opts ...goai.Option) (streamHandle, error) {
			tools := goaiToolsFromOptions(t, opts)
			if len(tools) != 1 {
				t.Fatalf("len(tools) = %d, want 1", len(tools))
			}
			_, err := tools[0].Execute(context.Background(), json.RawMessage(`{"title":"Inception"}`))
			if err != nil {
				t.Fatalf("first Execute() error = %v", err)
			}
			_, err = tools[0].Execute(context.Background(), json.RawMessage(`{"title":"Interstellar"}`))
			if err != nil {
				t.Fatalf("second Execute() error = %v", err)
			}
			if calls != 2 {
				t.Fatalf("tool Execute called %d times, want 2", calls)
			}
			return fakeStream{}, nil
		},
	}

	if err := r.Stream(context.Background(), Request{Message: "Tell me something"}, func(Event) error { return nil }); err != nil {
		t.Fatalf("Stream() error = %v", err)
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
	if err == nil || err.Error() != "chat provider not configured: GOOGLE_GENERATIVE_AI_API_KEY or GEMINI_API_KEY is missing" {
		t.Fatalf("Stream() error = %v, want missing api key error", err)
	}
}
