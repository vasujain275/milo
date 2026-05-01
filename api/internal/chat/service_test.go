package chat

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/vasujain275/milo/internal/agent"
	"github.com/vasujain275/milo/internal/auth"
	"github.com/vasujain275/milo/internal/discover"
	"github.com/vasujain275/milo/internal/logging"
	"github.com/vasujain275/milo/internal/memory"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

type stubFeedProvider struct {
	feed *discover.FeedResponse
	err  error
}

func (s stubFeedProvider) GetFeed(context.Context) (*discover.FeedResponse, error) {
	return s.feed, s.err
}

type fakeRuntime struct {
	called bool
	req    agent.Request
	err    error
	stream func(context.Context, agent.Request, func(agent.Event) error) error
	setReg *agent.Registry
}

func (f *fakeRuntime) Stream(ctx context.Context, req agent.Request, emit func(agent.Event) error) error {
	f.called = true
	f.req = req
	if f.stream != nil {
		return f.stream(ctx, req, emit)
	}
	return f.err
}

func (f *fakeRuntime) SetRegistry(registry *agent.Registry) {
	f.setReg = registry
}

func TestIsRecommendationRequest(t *testing.T) {
	tests := []struct {
		name    string
		message string
		want    bool
	}{
		{name: "recommend", message: "Recommend something good", want: true},
		{name: "watch next", message: "What should I watch next?", want: true},
		{name: "generic movie mention", message: "movie", want: false},
		{name: "generic show mention", message: "show", want: false},
		{name: "generic anime mention", message: "anime", want: false},
		{name: "generic series mention", message: "series", want: false},
		{name: "plain chat", message: "Tell me about this title", want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := isRecommendationRequest(tt.message); got != tt.want {
				t.Fatalf("isRecommendationRequest() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestNewServiceDefaultsGeminiModel(t *testing.T) {
	oldFactory := runtimeFactory
	defer func() { runtimeFactory = oldFactory }()

	var gotModel string
	runtimeFactory = func(model, apiKey string) runtimeStreamer {
		gotModel = model
		return &fakeRuntime{}
	}

	svc := NewService("", "secret")
	if svc.runtime == nil {
		t.Fatal("NewService() runtime = nil, want runtime when api key exists")
	}
	if gotModel != "gemini-2.5-flash" {
		t.Fatalf("NewService() model = %q, want gemini-2.5-flash", gotModel)
	}
}

func TestNewServiceWithRegistryAttachesRegistry(t *testing.T) {
	oldFactory := runtimeFactory
	defer func() { runtimeFactory = oldFactory }()

	fake := &fakeRuntime{}
	runtimeFactory = func(string, string) runtimeStreamer { return fake }

	reg := agent.NewRegistry()
	svc := NewServiceWithRegistry("", "secret", reg)
	if svc.runtime == nil {
		t.Fatal("NewServiceWithRegistry() runtime = nil, want runtime")
	}
	if fake.setReg != reg {
		t.Fatal("NewServiceWithRegistry() did not attach registry")
	}
}

type fakeSessionMemory struct {
	state            memory.SessionState
	stateErr         error
	memoryContext    memory.RetrievalResult
	memoryContextErr error
	upserts          []memory.SessionStateInput
	compactCalls     int
	compactQuery     string
	conversationID   uuid.UUID
}

func (f *fakeSessionMemory) GetSessionState(_ context.Context, _ uuid.UUID, conversationID uuid.UUID) (memory.SessionState, error) {
	f.conversationID = conversationID
	return f.state, f.stateErr
}

func (f *fakeSessionMemory) UpsertSessionState(_ context.Context, _ uuid.UUID, conversationID uuid.UUID, input memory.SessionStateInput) (memory.SessionState, error) {
	f.conversationID = conversationID
	f.upserts = append(f.upserts, input)
	f.state.RawTurnWindow = input.RawTurnWindow
	f.state.ToolResultRefs = input.ToolResultRefs
	f.state.PromptBudgetPct = input.PromptBudgetPct
	f.state.LastResponseSummary = input.LastResponseSummary
	return f.state, nil
}

func (f *fakeSessionMemory) CompactSessionStateForConversation(_ context.Context, _ uuid.UUID, conversationID uuid.UUID, query string, _ int) (memory.SessionCompactionResult, error) {
	f.conversationID = conversationID
	f.compactCalls++
	f.compactQuery = query
	return memory.SessionCompactionResult{Summary: "compact"}, nil
}

func (f *fakeSessionMemory) GetMemoryContext(_ context.Context, _ uuid.UUID, _ string, _ int) (memory.RetrievalResult, error) {
	return f.memoryContext, f.memoryContextErr
}

func newObservedLogger() (*logging.Logger, *observer.ObservedLogs) {
	core, observed := observer.New(zap.DebugLevel)
	return &logging.Logger{SugaredLogger: zap.New(core).Sugar()}, observed
}

func TestStreamDelegatesToRuntimeForNonRecommendationPrompt(t *testing.T) {
	runtime := &fakeRuntime{}
	svc := &Service{runtime: runtime}

	if err := svc.Stream(context.Background(), StreamRequest{Message: "Tell me about this title"}, func(StreamEvent) error { return nil }); err != nil {
		t.Fatalf("Stream() error = %v", err)
	}
	if !runtime.called {
		t.Fatal("runtime was not called")
	}
	if runtime.req.Message != "Tell me about this title" {
		t.Fatalf("runtime.req.Message = %q, want trimmed message", runtime.req.Message)
	}
}

func TestStreamUpdatesSessionStateWhenConversationIDPresent(t *testing.T) {
	conversationID := uuid.New()
	userID := uuid.New()
	session := &fakeSessionMemory{state: memory.SessionState{RawTurnWindow: []memory.SessionTurn{}, PromptBudgetPct: 0.7}}
	runtime := &fakeRuntime{stream: func(_ context.Context, _ agent.Request, emit func(agent.Event) error) error {
		if err := emit(agent.Event{Type: "delta", Text: "Hello"}); err != nil {
			return err
		}
		if err := emit(agent.Event{Type: "tool_result", ToolResult: &agent.ToolResult{Name: "get_memory_context"}}); err != nil {
			return err
		}
		return emit(agent.Event{Type: "done"})
	}}
	svc := &Service{runtime: runtime, sessionMemory: session}
	ctx := auth.WithUserID(context.Background(), userID)
	message := "Tell me something " + strings.Repeat("long context ", 900)
	if err := svc.Stream(ctx, StreamRequest{Message: message, ConversationID: conversationID.String()}, func(StreamEvent) error { return nil }); err != nil {
		t.Fatalf("Stream() error = %v", err)
	}
	if session.conversationID != conversationID {
		t.Fatalf("conversation id = %s, want %s", session.conversationID, conversationID)
	}
	if len(session.upserts) < 3 {
		t.Fatalf("upserts = %d, want user/tool/assistant state writes", len(session.upserts))
	}
	if !strings.Contains(runtime.req.Context, "milo_context:") {
		t.Fatalf("runtime context missing memory/session block: %q", runtime.req.Context)
	}
	if session.compactCalls == 0 || session.compactQuery != strings.TrimSpace(message) {
		t.Fatalf("compact = %d/%q, want call with query", session.compactCalls, session.compactQuery)
	}
}

func TestStreamMapsToolEventsForNonRecommendationPrompt(t *testing.T) {
	runtime := &fakeRuntime{
		stream: func(_ context.Context, _ agent.Request, emit func(agent.Event) error) error {
			if err := emit(agent.Event{Type: "tool_call", ToolCall: &agent.ToolCall{ID: "call-1", Name: "lookup_title", Input: json.RawMessage(`{"title":"Inception"}`)}}); err != nil {
				return err
			}
			if err := emit(agent.Event{Type: "tool_result", ToolResult: &agent.ToolResult{ID: "call-1", Name: "lookup_title", Output: "found"}}); err != nil {
				return err
			}
			return nil
		},
	}
	svc := &Service{runtime: runtime}

	var events []StreamEvent
	if err := svc.Stream(context.Background(), StreamRequest{Message: "Tell me about this title"}, func(event StreamEvent) error {
		events = append(events, event)
		return nil
	}); err != nil {
		t.Fatalf("Stream() error = %v", err)
	}
	if !runtime.called {
		t.Fatal("runtime was not called")
	}
	if got := len(events); got != 2 {
		t.Fatalf("len(events) = %d, want 2", got)
	}
	if events[0].Type != "tool_call" || events[0].ToolCall == nil {
		t.Fatalf("events[0] = %+v, want tool_call event with payload", events[0])
	}
	if events[0].ToolCall.ID != "call-1" || events[0].ToolCall.Name != "lookup_title" || string(events[0].ToolCall.Input) != `{"title":"Inception"}` {
		t.Fatalf("events[0].ToolCall = %+v, want id/name/input copied", events[0].ToolCall)
	}
	if events[1].Type != "tool_result" || events[1].ToolResult == nil {
		t.Fatalf("events[1] = %+v, want tool_result event with payload", events[1])
	}
	if events[1].ToolResult.ID != "call-1" || events[1].ToolResult.Name != "lookup_title" || events[1].ToolResult.Output != "found" {
		t.Fatalf("events[1].ToolResult = %+v, want id/name/output copied", events[1].ToolResult)
	}
}

func TestStreamRecordsToolResultRefsWithInvocationIdentity(t *testing.T) {
	tests := []struct {
		name           string
		toolResultID   string
		toolResultName string
		wantID         string
		wantLabel      string
	}{
		{name: "uses tool result id", toolResultID: "call-1", toolResultName: "lookup_title", wantID: "call-1", wantLabel: "lookup_title"},
		{name: "falls back to tool name", toolResultName: "lookup_title", wantID: "lookup_title", wantLabel: "lookup_title"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			conversationID := uuid.New()
			session := &fakeSessionMemory{state: memory.SessionState{RawTurnWindow: []memory.SessionTurn{}, PromptBudgetPct: 0.7}}
			runtime := &fakeRuntime{stream: func(_ context.Context, _ agent.Request, emit func(agent.Event) error) error {
				if err := emit(agent.Event{Type: "tool_result", ToolResult: &agent.ToolResult{ID: tt.toolResultID, Name: tt.toolResultName}}); err != nil {
					return err
				}
				return emit(agent.Event{Type: "done"})
			}}
			svc := &Service{runtime: runtime, sessionMemory: session}
			ctx := auth.WithUserID(context.Background(), uuid.New())

			if err := svc.Stream(ctx, StreamRequest{Message: "Tell me something", ConversationID: conversationID.String()}, func(StreamEvent) error { return nil }); err != nil {
				t.Fatalf("Stream() error = %v", err)
			}
			if len(session.upserts) == 0 {
				t.Fatal("expected session upsert")
			}
			refs := session.upserts[len(session.upserts)-1].ToolResultRefs
			if len(refs) == 0 {
				t.Fatal("tool result refs were not recorded")
			}
			got := refs[len(refs)-1]
			if got.ID != tt.wantID || got.Type != "tool_result" || got.Label != tt.wantLabel {
				t.Fatalf("tool ref = %+v, want id=%q type=tool_result label=%q", got, tt.wantID, tt.wantLabel)
			}
		})
	}
}

func TestStreamLogsLifecycleAndToolErrors(t *testing.T) {
	logger, observed := newObservedLogger()
	userID := uuid.New()
	conversationID := uuid.New()
	runtime := &fakeRuntime{
		stream: func(_ context.Context, _ agent.Request, emit func(agent.Event) error) error {
			if err := emit(agent.Event{Type: "tool_result", ToolResult: &agent.ToolResult{ID: "call-1", Name: "lookup_title", Step: 2, Error: "tool failed"}}); err != nil {
				return err
			}
			return emit(agent.Event{Type: "done"})
		},
	}
	svc := &Service{runtime: runtime, logger: logger}
	ctx := auth.WithUserID(context.Background(), userID)
	if err := svc.Stream(ctx, StreamRequest{Message: "Tell me about this title", ConversationID: conversationID.String()}, func(StreamEvent) error { return nil }); err != nil {
		t.Fatalf("Stream() error = %v", err)
	}
	if !runtime.called {
		t.Fatal("runtime was not called")
	}
	entries := observed.All()
	if len(entries) < 3 {
		t.Fatalf("logs = %d, want at least 3", len(entries))
	}
	if entries[0].Message != "chat stream started" {
		t.Fatalf("entries[0].Message = %q, want chat stream started", entries[0].Message)
	}
	if got := fmt.Sprint(entries[0].ContextMap()["message_length"]); got != fmt.Sprint(len("Tell me about this title")) {
		t.Fatalf("message_length = %v, want %d", got, len("Tell me about this title"))
	}
	foundPath := false
	foundToolError := false
	for _, entry := range entries {
		switch entry.Message {
		case "chat runtime path selected":
			fields := entry.ContextMap()
			if fields["runtime_path"] != "agent_runtime" {
				t.Fatalf("runtime_path = %v, want agent_runtime", fields["runtime_path"])
			}
			if fields["recommendation_short_circuit_used"] != false {
				t.Fatalf("recommendation_short_circuit_used = %v, want false", fields["recommendation_short_circuit_used"])
			}
			foundPath = true
		case "chat tool error":
			fields := entry.ContextMap()
			if fields["tool_name"] != "lookup_title" || fields["tool_id"] != "call-1" {
				t.Fatalf("tool log fields = %+v, want lookup_title/call-1", fields)
			}
			if fields["error"] != "tool failed" {
				t.Fatalf("tool error = %v, want tool failed", fields["error"])
			}
			foundToolError = true
		}
	}
	if !foundPath {
		t.Fatal("missing runtime path log")
	}
	if !foundToolError {
		t.Fatal("missing tool error log")
	}
}

func TestStreamRecommendationPromptShortCircuitsRuntime(t *testing.T) {
	runtime := &fakeRuntime{err: errors.New("should not be used")}
	logger, observed := newObservedLogger()
	svc := &Service{
		runtime: runtime,
		logger:  logger,
		feedProvider: stubFeedProvider{feed: &discover.FeedResponse{
			FeedID: "feed-123",
			Sections: []discover.Section{{
				SectionID: "section-1",
				Title:     "Top Picks",
				Cards:     []discover.Card{{UnifiedTitleID: "1", TitleType: "movie", CanonicalName: "First"}},
			}},
		}},
	}

	var events []StreamEvent
	if err := svc.Stream(context.Background(), StreamRequest{Message: "Recommend something"}, func(event StreamEvent) error {
		events = append(events, event)
		return nil
	}); err != nil {
		t.Fatalf("Stream() error = %v", err)
	}
	if runtime.called {
		t.Fatal("runtime should not be called for recommendation prompt")
	}
	if len(events) == 0 || events[0].Type != "delta" {
		t.Fatalf("events[0] = %+v, want recommendation intro", events)
	}
	entries := observed.All()
	if len(entries) == 0 {
		t.Fatal("expected recommendation short-circuit log")
	}
	if entries[0].Message != "chat stream started" {
		t.Fatalf("first log = %q, want chat stream started", entries[0].Message)
	}
	foundShortCircuit := false
	for _, entry := range entries {
		if entry.Message != "chat recommendation short-circuit used" {
			continue
		}
		foundShortCircuit = true
		fields := entry.ContextMap()
		if got := fields["runtime_path"]; got != "recommendation_short_circuit" {
			t.Fatalf("runtime_path = %v, want recommendation_short_circuit", got)
		}
		if got := fields["recommendation_short_circuit_used"]; got != true {
			t.Fatalf("recommendation_short_circuit_used = %v, want true", got)
		}
		break
	}
	if !foundShortCircuit {
		t.Fatal("missing recommendation short-circuit log")
	}
}

func TestStreamGenericMentionsUseRuntimePath(t *testing.T) {
	tests := []struct {
		name    string
		message string
	}{
		{name: "movie", message: "movie"},
		{name: "show", message: "show"},
		{name: "anime", message: "anime"},
		{name: "series", message: "series"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			runtime := &fakeRuntime{stream: func(_ context.Context, _ agent.Request, emit func(agent.Event) error) error {
				if err := emit(agent.Event{Type: "delta", Text: "runtime"}); err != nil {
					return err
				}
				return emit(agent.Event{Type: "done"})
			}}
			svc := &Service{
				runtime: runtime,
				feedProvider: stubFeedProvider{feed: &discover.FeedResponse{
					FeedID: "feed-123",
					Sections: []discover.Section{{
						SectionID: "section-1",
						Title:     "Top Picks",
						Cards:     []discover.Card{{UnifiedTitleID: "1", TitleType: "movie", CanonicalName: "First"}},
					}},
				}},
			}

			var events []StreamEvent
			if err := svc.Stream(context.Background(), StreamRequest{Message: tt.message}, func(event StreamEvent) error {
				events = append(events, event)
				return nil
			}); err != nil {
				t.Fatalf("Stream() error = %v", err)
			}
			if !runtime.called {
				t.Fatal("runtime was not called")
			}
			if got := len(events); got != 2 {
				t.Fatalf("len(events) = %d, want 2", got)
			}
			if events[0].Type != "delta" || events[0].Text != "runtime" {
				t.Fatalf("events[0] = %+v, want runtime delta", events[0])
			}
			if events[1].Type != "done" {
				t.Fatalf("events[1] = %+v, want done", events[1])
			}
		})
	}
}

func TestStreamEmitsMemoryProposalCardFromToolResultYAML(t *testing.T) {
	proposalID := uuid.New()
	runtime := &fakeRuntime{
		stream: func(_ context.Context, _ agent.Request, emit func(agent.Event) error) error {
			output := "id: " + proposalID.String() + "\nstatus: pending\nfact:\n  category: anime_taste\n  sensitivity: private\n  source_type: inferred\n  confidence: 0.8\n  importance: 0.6\n  normalized_value: Gintama\n  evidence_quote: you mentioned Gintama\nreasoning: because it matches your taste\nsource_ids:\n  - msg-1\n"
			if err := emit(agent.Event{Type: "tool_result", ToolResult: &agent.ToolResult{Name: "propose_inferred_memory", Output: output}}); err != nil {
				return err
			}
			return emit(agent.Event{Type: "done"})
		},
	}
	svc := &Service{runtime: runtime}

	var events []StreamEvent
	if err := svc.Stream(context.Background(), StreamRequest{Message: "Tell me something"}, func(event StreamEvent) error {
		events = append(events, event)
		return nil
	}); err != nil {
		t.Fatalf("Stream() error = %v", err)
	}
	if got := len(events); got != 3 {
		t.Fatalf("len(events) = %d, want 3", got)
	}
	if events[1].Type != "memory_proposal_card" || events[1].MemoryProposalCard == nil {
		t.Fatalf("events[1] = %+v, want memory proposal card", events[1])
	}
	card := events[1].MemoryProposalCard
	if card.ProposalID != proposalID.String() || card.Status != "pending" {
		t.Fatalf("card identifiers/status = %+v", card)
	}
	if card.Category != "anime_taste" || card.Sensitivity != "private" || card.DisplayText != "Gintama" {
		t.Fatalf("card content = %+v", card)
	}
	if card.EvidenceQuote != "you mentioned Gintama" {
		t.Fatalf("card evidence = %+v", card)
	}
}

func TestBuildPromptContextAddsEarlierChatLookup(t *testing.T) {
	userID := uuid.New()
	conversationID := uuid.New()
	session := &fakeSessionMemory{state: memory.SessionState{RawTurnWindow: []memory.SessionTurn{{Role: "user", Content: "I liked Gintama"}, {Role: "assistant", Content: "Noted"}}}}
	svc := &Service{sessionMemory: session}
	ctx := auth.WithUserID(context.Background(), userID)
	contextText := svc.buildPromptContext(ctx, conversationID, "What did I say earlier in this chat?")
	if !strings.Contains(contextText, "earlier_chat_lookup:") {
		t.Fatalf("prompt context missing earlier chat lookup: %q", contextText)
	}
	if !strings.Contains(contextText, "I liked Gintama") {
		t.Fatalf("prompt context missing recent turn content: %q", contextText)
	}
}

func TestBuildPromptContextLogsRetrievalFailuresSafely(t *testing.T) {
	userID := uuid.New()
	conversationID := uuid.New()
	query := "What did I say earlier in this chat?"
	state := memory.SessionState{RawTurnWindow: []memory.SessionTurn{{Role: "user", Content: "I liked Gintama"}, {Role: "assistant", Content: "Noted"}}}
	tests := []struct {
		name           string
		stateErr       error
		memoryErr      error
		wantContext    string
		wantLogMessage string
	}{
		{name: "session state retrieval failure", stateErr: errors.New("session lookup failed"), wantLogMessage: "failed to retrieve chat session context"},
		{name: "memory context retrieval failure", memoryErr: errors.New("memory lookup failed"), wantContext: "earlier_chat_lookup:", wantLogMessage: "failed to retrieve chat memory context"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			logger, observed := newObservedLogger()
			session := &fakeSessionMemory{state: state, stateErr: tt.stateErr, memoryContextErr: tt.memoryErr, memoryContext: memory.RetrievalResult{Summaries: []memory.RetrievedSummary{{Summary: memory.Summary{SummaryType: memory.SummaryTypeAnimeTaste, SummaryText: "anime taste"}}}}}
			svc := &Service{sessionMemory: session, logger: logger}
			ctx := auth.WithUserID(context.Background(), userID)
			contextText := svc.buildPromptContext(ctx, conversationID, query)
			if tt.wantContext != "" && !strings.Contains(contextText, tt.wantContext) {
				t.Fatalf("prompt context = %q, want substring %q", contextText, tt.wantContext)
			}
			if strings.Contains(contextText, query) {
				t.Fatalf("prompt context leaked query text: %q", contextText)
			}
			entries := observed.All()
			found := false
			for _, entry := range entries {
				if entry.Message != tt.wantLogMessage {
					continue
				}
				found = true
				fields := entry.ContextMap()
				if fields["user_id"] != userID.String() || fields["conversation_id"] != conversationID.String() {
					t.Fatalf("log fields = %+v, want user and conversation ids", fields)
				}
				if got := fmt.Sprint(fields["query_length"]); got != fmt.Sprint(len(query)) {
					t.Fatalf("query_length = %v, want %d", fields["query_length"], len(query))
				}
				if tt.stateErr != nil {
					if fields["context_kind"] != "session_state" {
						t.Fatalf("context_kind = %v, want session_state", fields["context_kind"])
					}
				}
				if tt.memoryErr != nil {
					if fields["context_kind"] != "memory_context" {
						t.Fatalf("context_kind = %v, want memory_context", fields["context_kind"])
					}
				}
				for key, value := range fields {
					if strings.Contains(fmt.Sprint(value), query) {
						t.Fatalf("log field %q leaked query text: %v", key, value)
					}
				}
				break
			}
			if !found {
				t.Fatalf("missing log message %q in %+v", tt.wantLogMessage, entries)
			}
		})
	}
}

func TestStreamRuntimeErrorPropagates(t *testing.T) {
	wantErr := errors.New("boom")
	runtimeErr := &agent.StreamFailureError{Stage: "stream_err", Err: wantErr}
	svc := &Service{runtime: &fakeRuntime{err: runtimeErr}}
	err := svc.Stream(context.Background(), StreamRequest{Message: "Tell me about this title"}, func(StreamEvent) error { return nil })
	if !errors.Is(err, wantErr) {
		t.Fatalf("Stream() error = %v, want %v", err, wantErr)
	}
	var streamErr *agent.StreamFailureError
	if !errors.As(err, &streamErr) {
		t.Fatalf("Stream() error = %T, want StreamFailureError", err)
	}
	if streamErr.Stage != "stream_err" {
		t.Fatalf("streamErr.Stage = %q, want stream_err", streamErr.Stage)
	}
}

func TestStreamMissingProviderErrorUnchanged(t *testing.T) {
	svc := NewService("", "")
	err := svc.Stream(context.Background(), StreamRequest{Message: "Tell me about this title"}, func(StreamEvent) error { return nil })
	if err == nil || err.Error() != "chat provider not configured: GOOGLE_GENERATIVE_AI_API_KEY or GEMINI_API_KEY is missing" {
		t.Fatalf("Stream() error = %v, want missing provider error", err)
	}
}

func TestStreamRecommendationFeedEmitsCards(t *testing.T) {
	svc := &Service{feedProvider: stubFeedProvider{feed: &discover.FeedResponse{
		FeedID: "feed-123",
		Sections: []discover.Section{
			{Title: "Empty", Cards: nil},
			{
				SectionID: "section-1",
				Title:     "Top Picks",
				Narration: "A few strong matches from the shared feed.",
				Cards: []discover.Card{
					{UnifiedTitleID: "1", TitleType: "movie", CanonicalName: "First", PosterURL: "https://example.com/first.jpg", Year: 2024, ShortRationale: "Fast-paced and stylish.", MatchedSignals: []string{"pace", "style"}, AvailableActions: []string{discover.ActionAddToWatchlist, discover.ActionMoreLikeThis}},
					{UnifiedTitleID: "2", TitleType: "series", CanonicalName: "Second", Year: 2023, ShortRationale: "A great character arc."},
					{UnifiedTitleID: "3", TitleType: "anime", CanonicalName: "Third", Year: 2022, ShortRationale: "A sharp pick for this week."},
					{UnifiedTitleID: "4", TitleType: "movie", CanonicalName: "Fourth"},
				},
			},
		},
	}}}

	var events []StreamEvent
	ok, err := svc.streamRecommendationFeed(context.Background(), uuid.Nil, uuid.Nil, 0, func(event StreamEvent) error {
		events = append(events, event)
		return nil
	})
	if err != nil {
		t.Fatalf("streamRecommendationFeed() error = %v", err)
	}
	if !ok {
		t.Fatalf("streamRecommendationFeed() = false, want true")
	}
	if got := len(events); got != 5 {
		t.Fatalf("len(events) = %d, want 5", got)
	}
	if events[0].Type != "delta" {
		t.Fatalf("events[0].Type = %q, want delta", events[0].Type)
	}
	if events[1].Type != "recommendation_card" || events[1].Card == nil {
		t.Fatalf("events[1] = %+v, want first recommendation card with nested payload", events[1])
	}
	if card := events[1].Card; card.UnifiedTitleID != "1" || card.TitleType != "movie" || card.CanonicalName != "First" {
		t.Fatalf("events[1].Card = %+v, want canonical card copied", card)
	}
	if card := events[1].Card; card.PosterURL != "https://example.com/first.jpg" || card.Year != 2024 || card.ShortRationale != "Fast-paced and stylish." {
		t.Fatalf("events[1].Card media = %+v, want poster/year/rationale copied", card)
	}
	if got, want := events[1].Card.MatchedSignals, []string{"pace", "style"}; len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("events[1].Card.MatchedSignals = %#v, want %#v", got, want)
	}
	if got, want := events[1].Card.AvailableActions, []string{discover.ActionAddToWatchlist, discover.ActionMoreLikeThis}; len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("events[1].Card.AvailableActions = %#v, want %#v", got, want)
	}
	if events[1].FeedID != "feed-123" || events[1].SectionID != "section-1" || events[1].SectionNarration != "A few strong matches from the shared feed." {
		t.Fatalf("events[1] feed/section payload = %+v, want feed/section copied", events[1])
	}
	if events[4].Type != "done" {
		t.Fatalf("events[4].Type = %q, want done", events[4].Type)
	}
}

func TestStreamRecommendationFeedFallsBackWhenFeedMissing(t *testing.T) {
	svc := &Service{feedProvider: stubFeedProvider{err: errors.New("boom")}}
	var events []StreamEvent
	ok, err := svc.streamRecommendationFeed(context.Background(), uuid.Nil, uuid.Nil, 12, func(event StreamEvent) error {
		events = append(events, event)
		return nil
	})
	if err == nil {
		t.Fatal("streamRecommendationFeed() error = nil, want provider error")
	}
	if ok {
		t.Fatalf("streamRecommendationFeed() = true, want false")
	}
	if len(events) != 0 {
		t.Fatalf("expected no events, got %d", len(events))
	}
}
