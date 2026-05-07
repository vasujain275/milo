package chat

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/vasujain275/milo/internal/adapters/postgres"
	"github.com/vasujain275/milo/internal/agent"
	"github.com/vasujain275/milo/internal/auth"
	"github.com/vasujain275/milo/internal/discover"
	"github.com/vasujain275/milo/internal/logging"
	"github.com/vasujain275/milo/internal/memory"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

type fakeChatStore struct {
	primaryConversation postgres.Conversation
	primaryErr          error

	titlesByID              map[string]postgres.UnifiedTitle
	titleProviderIDs        map[string][]postgres.TitleProviderID
	getTitleByIDArgs        []pgtype.UUID
	getProviderIDArgs       []pgtype.UUID
	createConversationArgs  []postgres.CreateConversationParams
	createMessageArgs       []postgres.CreateMessageParams
	listMessages            []postgres.Message
	listMessagesArgs        []postgres.ListMessagesParams
	createPendingActionArgs []postgres.CreateChatPendingActionParams
	updatePendingActionArgs []postgres.UpdateChatPendingActionStatusParams
	pendingActions          map[string]postgres.ChatPendingAction
}

type fakeAgentRunner struct {
	req    agent.Request
	events []agent.Event
	err    error
}

type recordedDiscoverAction struct {
	userID uuid.UUID
	req    discoverActionRequest
}

type discoverActionRequest struct {
	ActionType     string
	UnifiedTitleID string
	FeedID         string
	SectionID      string
}

type fakeDiscoverActionRecorder struct {
	calls []recordedDiscoverAction
	err   error
}

type fakeSessionMemory struct {
	state       memory.SessionState
	hasState    bool
	getErr      error
	upserts     []memory.SessionStateInput
	compactions []fakeCompactionCall
	memoryCtx   []fakeMemoryContextCall
}

type fakeCompactionCall struct {
	userID         uuid.UUID
	conversationID uuid.UUID
	query          string
	limit          int
}

type fakeMemoryContextCall struct {
	userID uuid.UUID
	query  string
	limit  int
}

func (f *fakeSessionMemory) GetSessionState(_ context.Context, _userID, _conversationID uuid.UUID) (memory.SessionState, error) {
	if !f.hasState {
		if f.getErr != nil {
			return memory.SessionState{}, f.getErr
		}
		return memory.SessionState{}, pgx.ErrNoRows
	}
	return f.state, nil
}

func (f *fakeSessionMemory) UpsertSessionState(_ context.Context, _userID, _conversationID uuid.UUID, input memory.SessionStateInput) (memory.SessionState, error) {
	f.upserts = append(f.upserts, input)
	f.state = memory.SessionState{
		CurrentIntent:           input.CurrentIntent,
		ActiveConstraints:       append([]string(nil), input.ActiveConstraints...),
		SourceHandoff:           input.SourceHandoff,
		RecentTitleDecisionIDs:  append([]uuid.UUID(nil), input.RecentTitleDecisionIDs...),
		PendingConfirmActions:   append([]memory.SessionActionRef(nil), input.PendingConfirmActions...),
		UnresolvedUserQuestions: append([]string(nil), input.UnresolvedUserQuestions...),
		CurrentMoodContext:      input.CurrentMoodContext,
		ToolResultRefs:          append([]memory.SessionRef(nil), input.ToolResultRefs...),
		CandidatePoolRefs:       append([]memory.SessionRef(nil), input.CandidatePoolRefs...),
		LastResponseSummary:     input.LastResponseSummary,
		RawTurnWindow:           append([]memory.SessionTurn(nil), input.RawTurnWindow...),
		CompactionMetadata:      cloneAnyMap(input.CompactionMetadata),
		PromptBudgetPct:         input.PromptBudgetPct,
		LastCompactedAt:         input.LastCompactedAt,
	}
	f.hasState = true
	return f.state, nil
}

func (f *fakeSessionMemory) CompactSessionStateForConversation(_ context.Context, userID, conversationID uuid.UUID, query string, limit int) (memory.SessionCompactionResult, error) {
	f.compactions = append(f.compactions, fakeCompactionCall{userID: userID, conversationID: conversationID, query: query, limit: limit})
	return memory.SessionCompactionResult{UserID: userID, Query: query, Limit: limit, Summary: "compact summary"}, nil
}

func (f *fakeSessionMemory) GetMemoryContext(_ context.Context, userID uuid.UUID, query string, limit int) (memory.RetrievalResult, error) {
	f.memoryCtx = append(f.memoryCtx, fakeMemoryContextCall{userID: userID, query: query, limit: limit})
	return memory.RetrievalResult{}, nil
}

func (f *fakeDiscoverActionRecorder) RecordAction(_ context.Context, userID uuid.UUID, req discover.ActionRequest) (*discover.ActionResponse, error) {
	f.calls = append(f.calls, recordedDiscoverAction{
		userID: userID,
		req: discoverActionRequest{
			ActionType:     req.ActionType,
			UnifiedTitleID: req.UnifiedTitleID,
			FeedID:         req.FeedID,
			SectionID:      req.SectionID,
		},
	})
	if f.err != nil {
		return nil, f.err
	}
	return &discover.ActionResponse{Persisted: true, ActionType: req.ActionType, UnifiedTitleID: req.UnifiedTitleID, FeedID: req.FeedID, SectionID: req.SectionID}, nil
}

func (f *fakeAgentRunner) Stream(_ context.Context, req agent.Request, emit func(agent.Event) error) error {
	f.req = req
	for _, event := range f.events {
		if err := emit(event); err != nil {
			return err
		}
	}
	return f.err
}

func (f *fakeChatStore) GetPrimaryConversationByUser(_ context.Context, _ pgtype.UUID) (postgres.Conversation, error) {
	if f.primaryErr != nil {
		if f.primaryErr == pgx.ErrNoRows && f.primaryConversation.ID.Valid {
			return f.primaryConversation, nil
		}
		return postgres.Conversation{}, f.primaryErr
	}
	return f.primaryConversation, nil
}

func (f *fakeChatStore) GetUnifiedTitleByID(_ context.Context, id pgtype.UUID) (postgres.UnifiedTitle, error) {
	f.getTitleByIDArgs = append(f.getTitleByIDArgs, id)
	if f.titlesByID != nil {
		if title, ok := f.titlesByID[uuid.UUID(id.Bytes).String()]; ok {
			return title, nil
		}
	}
	return postgres.UnifiedTitle{}, pgx.ErrNoRows
}

func (f *fakeChatStore) GetTitleProviderIDs(_ context.Context, id pgtype.UUID) ([]postgres.TitleProviderID, error) {
	f.getProviderIDArgs = append(f.getProviderIDArgs, id)
	if f.titleProviderIDs != nil {
		if rows, ok := f.titleProviderIDs[uuid.UUID(id.Bytes).String()]; ok {
			return rows, nil
		}
	}
	return nil, pgx.ErrNoRows
}

func (f *fakeChatStore) CreateConversation(_ context.Context, arg postgres.CreateConversationParams) (postgres.Conversation, error) {
	f.createConversationArgs = append(f.createConversationArgs, arg)
	conv := postgres.Conversation{ID: arg.ID, UserID: arg.UserID}
	f.primaryConversation = conv
	return conv, nil
}

func (f *fakeChatStore) CreateMessage(_ context.Context, arg postgres.CreateMessageParams) (postgres.CreateMessageRow, error) {
	f.createMessageArgs = append(f.createMessageArgs, arg)
	return postgres.CreateMessageRow{
		ID:             uuidToPgtype(uuid.New()),
		ConversationID: arg.ConversationID,
		Role:           arg.Role,
		Content:        arg.Content,
		CreatedAt:      pgtype.Timestamptz{Time: time.Now(), Valid: true},
	}, nil
}

func (f *fakeChatStore) ListMessages(_ context.Context, arg postgres.ListMessagesParams) ([]postgres.Message, error) {
	f.listMessagesArgs = append(f.listMessagesArgs, arg)
	if f.listMessages != nil {
		return f.listMessages, nil
	}
	return []postgres.Message{
		{
			ID:             uuidToPgtype(uuid.New()),
			ConversationID: arg.ConversationID,
			Role:           "user",
			Content:        "hi",
			CreatedAt:      pgtype.Timestamptz{Time: time.Unix(1, 0), Valid: true},
		},
	}, nil
}

func (f *fakeChatStore) CreateChatPendingAction(_ context.Context, arg postgres.CreateChatPendingActionParams) (postgres.ChatPendingAction, error) {
	f.createPendingActionArgs = append(f.createPendingActionArgs, arg)
	if f.pendingActions == nil {
		f.pendingActions = make(map[string]postgres.ChatPendingAction)
	}
	id := uuid.New()
	action := postgres.ChatPendingAction{
		ID:             uuidToPgtype(id),
		UserID:         arg.UserID,
		ConversationID: arg.ConversationID,
		Kind:           arg.Kind,
		TitleID:        arg.TitleID,
		Payload:        arg.Payload,
		Status:         arg.Status,
		CreatedAt:      pgtype.Timestamptz{Time: time.Now(), Valid: true},
		UpdatedAt:      pgtype.Timestamptz{Time: time.Now(), Valid: true},
	}
	f.pendingActions[id.String()] = action
	return action, nil
}

func (f *fakeChatStore) GetChatPendingActionByIDAndUser(_ context.Context, arg postgres.GetChatPendingActionByIDAndUserParams) (postgres.ChatPendingAction, error) {
	if f.pendingActions == nil {
		return postgres.ChatPendingAction{}, pgx.ErrNoRows
	}
	action, ok := f.pendingActions[uuid.UUID(arg.ID.Bytes).String()]
	if !ok || action.UserID != arg.UserID {
		return postgres.ChatPendingAction{}, pgx.ErrNoRows
	}
	return action, nil
}

func (f *fakeChatStore) UpdateChatPendingActionStatus(_ context.Context, arg postgres.UpdateChatPendingActionStatusParams) (postgres.ChatPendingAction, error) {
	f.updatePendingActionArgs = append(f.updatePendingActionArgs, arg)
	if f.pendingActions == nil {
		return postgres.ChatPendingAction{}, pgx.ErrNoRows
	}
	key := uuid.UUID(arg.ID.Bytes).String()
	action, ok := f.pendingActions[key]
	if !ok || action.UserID != arg.UserID || action.Status != ActionPendingStatus {
		return postgres.ChatPendingAction{}, pgx.ErrNoRows
	}
	action.Status = arg.Status
	action.UpdatedAt = pgtype.Timestamptz{Time: time.Now(), Valid: true}
	if arg.Status != ActionPendingStatus {
		action.ResolvedAt = pgtype.Timestamptz{Time: time.Now(), Valid: true}
	} else {
		action.ResolvedAt = pgtype.Timestamptz{}
	}
	f.pendingActions[key] = action
	return action, nil
}

func TestSendMessageReturnsQueuedRun(t *testing.T) {
	store := &fakeChatStore{primaryErr: pgx.ErrNoRows}
	svc := &Service{store: store}
	ctx := auth.WithUserID(context.Background(), uuid.New())

	resp, err := svc.SendMessage(ctx, SendMessageRequest{Message: " Tell me something "})
	if err != nil {
		t.Fatalf("SendMessage() error = %v", err)
	}
	if resp.RunID == "" {
		t.Fatal("SendMessage() RunID = empty, want non-empty")
	}
	if resp.ConversationID == "" {
		t.Fatal("SendMessage() ConversationID = empty, want non-empty")
	}
	if resp.Status != "queued" {
		t.Fatalf("SendMessage() Status = %q, want queued", resp.Status)
	}
	if got := len(store.createConversationArgs); got != 1 {
		t.Fatalf("CreateConversation calls = %d, want 1", got)
	}
	if got := len(store.createMessageArgs); got != 1 {
		t.Fatalf("CreateMessage calls = %d, want 1", got)
	}
	if got := store.createMessageArgs[0].Role; got != "user" {
		t.Fatalf("CreateMessage role = %q, want user", got)
	}
	if got := store.createMessageArgs[0].Content; got != "Tell me something" {
		t.Fatalf("CreateMessage content = %q, want trimmed message", got)
	}
}

func TestSendMessageStoresHandoffAndStreamsItToRunnerContext(t *testing.T) {
	store := &fakeChatStore{primaryErr: pgx.ErrNoRows}
	runner := &fakeAgentRunner{}
	svc := &Service{store: store, runner: runner}
	ctx := auth.WithUserID(context.Background(), uuid.New())
	handoff := &SendMessageHandoff{
		SourceSurface: "title",
		Prompt:        "Open this title in chat",
		TitleID:       "title-123",
		TitleName:     "Planetes",
		MediaType:     "anime",
		FeedID:        "feed-1",
		SectionID:     "section-2",
		CardID:        "card-9",
		Rationale:     "user tapped ask milo",
		Context:       "title detail surface",
	}

	resp, err := svc.SendMessage(ctx, SendMessageRequest{Message: "Tell me something", Handoff: handoff})
	if err != nil {
		t.Fatalf("SendMessage() error = %v", err)
	}

	run, ok := svc.ensureRegistry().GetRun(resp.RunID)
	if !ok {
		t.Fatal("GetRun() = not found, want queued run")
	}
	if run.handoff == nil || run.handoff.SourceSurface != "title" || run.handoff.TitleID != "title-123" || run.handoff.FeedID != "feed-1" || run.handoff.SectionID != "section-2" {
		t.Fatalf("run.handoff = %+v, want stored handoff", run.handoff)
	}

	if err := svc.StreamRunEvents(ctx, resp.RunID, func(string, any) error { return nil }); err != nil {
		t.Fatalf("StreamRunEvents() error = %v", err)
	}
	for _, want := range []string{`"source_surface":"title"`, `"title_id":"title-123"`, `"feed_id":"feed-1"`, `"section_id":"section-2"`} {
		if !strings.Contains(runner.req.Context, want) {
			t.Fatalf("runner context missing %q: %q", want, runner.req.Context)
		}
	}
}

func TestSendMessageRejectsInvalidHandoffSourceSurface(t *testing.T) {
	store := &fakeChatStore{primaryErr: pgx.ErrNoRows}
	svc := &Service{store: store}
	ctx := auth.WithUserID(context.Background(), uuid.New())

	_, err := svc.SendMessage(ctx, SendMessageRequest{
		Message: "Tell me something",
		Handoff: &SendMessageHandoff{SourceSurface: "movie", Prompt: "Open this title in chat"},
	})
	if err == nil {
		t.Fatal("SendMessage() error = nil, want invalid handoff source_surface error")
	}
	if !strings.Contains(err.Error(), "source_surface") {
		t.Fatalf("SendMessage() error = %v, want source_surface validation error", err)
	}
	if got := len(store.createConversationArgs); got != 0 {
		t.Fatalf("CreateConversation calls = %d, want 0", got)
	}
	if got := len(store.createMessageArgs); got != 0 {
		t.Fatalf("CreateMessage calls = %d, want 0", got)
	}
}

func TestSendMessageRejectsBlankMessage(t *testing.T) {
	svc := &Service{store: &fakeChatStore{primaryErr: pgx.ErrNoRows}}
	ctx := auth.WithUserID(context.Background(), uuid.New())
	if _, err := svc.SendMessage(ctx, SendMessageRequest{}); err == nil {
		t.Fatal("SendMessage() error = nil, want validation error")
	}
}

func TestListMessagesReturnsThreadHistory(t *testing.T) {
	store := &fakeChatStore{primaryErr: pgx.ErrNoRows}
	svc := &Service{store: store}
	ctx := auth.WithUserID(context.Background(), uuid.New())

	resp, err := svc.ListMessages(ctx, ListMessagesRequest{})
	if err != nil {
		t.Fatalf("ListMessages() error = %v", err)
	}
	if resp.ConversationID == "" {
		t.Fatal("ListMessages() ConversationID = empty, want non-empty")
	}
	if got := len(resp.Messages); got != 1 {
		t.Fatalf("len(Messages) = %d, want 1", got)
	}
	if got := len(store.createConversationArgs); got != 1 {
		t.Fatalf("CreateConversation calls = %d, want 1", got)
	}
	if got := len(store.listMessagesArgs); got != 1 {
		t.Fatalf("ListMessages calls = %d, want 1", got)
	}
}

func TestListMessagesReturnsPersistedAssistantParts(t *testing.T) {
	conversationID := uuid.New()
	titleID := uuid.NewString()
	stored, err := json.Marshal(MessageCompletedData{Parts: []MessagePart{
		TextPart("Try this."),
		TitleCardsPart(TitleCardItem{TitleID: titleID, MediaType: "movie", Title: "Inception", Year: 2010}),
	}})
	if err != nil {
		t.Fatalf("marshal stored parts: %v", err)
	}
	store := &fakeChatStore{
		primaryConversation: postgres.Conversation{ID: uuidToPgtype(conversationID), UserID: uuidToPgtype(uuid.New())},
		listMessages: []postgres.Message{
			{ID: uuidToPgtype(uuid.New()), ConversationID: uuidToPgtype(conversationID), Role: "assistant", Content: string(stored), CreatedAt: pgtype.Timestamptz{Time: time.Unix(2, 0), Valid: true}},
		},
	}
	svc := &Service{store: store}
	ctx := auth.WithUserID(context.Background(), uuid.New())

	resp, err := svc.ListMessages(ctx, ListMessagesRequest{ConversationID: conversationID.String()})
	if err != nil {
		t.Fatalf("ListMessages() error = %v", err)
	}
	if got := len(resp.Messages); got != 1 {
		t.Fatalf("len(Messages) = %d, want 1", got)
	}
	message := resp.Messages[0]
	if message.Role != "assistant" || message.Content != "Try this." {
		t.Fatalf("assistant message = %+v, want text content", message)
	}
	if len(message.Parts) != 2 || message.Parts[1].Type != MessagePartTitleCardsType || len(message.Parts[1].Items) != 1 || message.Parts[1].Items[0].TitleID != titleID {
		t.Fatalf("assistant parts = %+v, want text + title card", message.Parts)
	}
}

func TestMessageCompletedEventSupportsTextAndTitleCardsParts(t *testing.T) {
	event := NewMessageCompletedEvent(
		"run-123",
		TextPart("here are some picks"),
		TitleCardsPart(TitleCardItem{
			TitleID:     "title-123",
			MediaType:   "anime",
			Title:       "Planetes",
			Year:        2003,
			PosterURL:   "https://example.com/poster.jpg",
			QuickReason: "Grounded workplace sci-fi with mature pacing.",
			ProviderIDs: map[string]string{"anilist": "329"},
		}),
	)

	if event.Type != MessageCompletedName || event.RunID != "run-123" {
		t.Fatalf("event = %+v, want typed completed event", event)
	}
	if got := len(event.Data.Parts); got != 2 {
		t.Fatalf("len(Parts) = %d, want 2", got)
	}
	if got := event.Data.Parts[0]; got.Type != MessagePartTextType || got.Text != "here are some picks" {
		t.Fatalf("text part = %+v, want text payload", got)
	}
	if got := event.Data.Parts[1]; got.Type != MessagePartTitleCardsType || len(got.Items) != 1 {
		t.Fatalf("title cards part = %+v, want one title card", got)
	}
	card := event.Data.Parts[1].Items[0]
	if card.TitleID != "title-123" || card.MediaType != "anime" || card.Title != "Planetes" || card.Year != 2003 || card.PosterURL != "https://example.com/poster.jpg" || card.QuickReason != "Grounded workplace sci-fi with mature pacing." {
		t.Fatalf("title card = %+v, want canonical title card fields", card)
	}
	if got := card.ProviderIDs["anilist"]; got != "329" {
		t.Fatalf("provider_ids[anilist] = %q, want 329", got)
	}

	payload, err := json.Marshal(event)
	if err != nil {
		t.Fatalf("json.Marshal() error = %v", err)
	}
	var decoded struct {
		Type  string `json:"type"`
		RunID string `json:"run_id"`
		Data  struct {
			Parts []struct {
				Type  string `json:"type"`
				Text  string `json:"text,omitempty"`
				Items []struct {
					TitleID     string            `json:"title_id"`
					MediaType   string            `json:"media_type"`
					Title       string            `json:"title"`
					Year        int               `json:"year"`
					PosterURL   string            `json:"poster_url,omitempty"`
					QuickReason string            `json:"quick_reason,omitempty"`
					ProviderIDs map[string]string `json:"provider_ids,omitempty"`
				} `json:"items,omitempty"`
			} `json:"parts"`
		} `json:"data"`
	}
	if err := json.Unmarshal(payload, &decoded); err != nil {
		t.Fatalf("json.Unmarshal() error = %v", err)
	}
	if decoded.Type != MessageCompletedName || decoded.RunID != "run-123" {
		t.Fatalf("decoded event = %+v, want typed completed event", decoded)
	}
	if got := decoded.Data.Parts[1].Items[0]; got.TitleID != "title-123" || got.MediaType != "anime" || got.Title != "Planetes" || got.Year != 2003 || got.ProviderIDs["anilist"] != "329" {
		t.Fatalf("decoded title card = %+v, want canonical title card json", got)
	}
}

func TestMessageCompletedEventSupportsConfirmActionPart(t *testing.T) {
	event := NewMessageCompletedEvent(
		"run-456",
		TextPart("Should I add this to your watchlist?"),
		ConfirmActionPart("action-123", ActionWatchlistAddKind, "title-123", "Add Planetes to your watchlist?", "Add", "Cancel"),
	)

	if got := len(event.Data.Parts); got != 2 {
		t.Fatalf("len(Parts) = %d, want 2", got)
	}
	part := event.Data.Parts[1]
	if part.Type != MessagePartConfirmActionType || part.ActionID != "action-123" || part.Kind != ActionWatchlistAddKind || part.TitleID != "title-123" || part.Label != "Add Planetes to your watchlist?" || part.ConfirmText != "Add" || part.CancelText != "Cancel" {
		t.Fatalf("confirm action part = %+v, want canonical confirm action fields", part)
	}

	payload, err := json.Marshal(event)
	if err != nil {
		t.Fatalf("json.Marshal() error = %v", err)
	}
	var decoded struct {
		Data struct {
			Parts []struct {
				Type        string `json:"type"`
				Text        string `json:"text,omitempty"`
				ActionID    string `json:"action_id,omitempty"`
				Kind        string `json:"kind,omitempty"`
				TitleID     string `json:"title_id,omitempty"`
				Label       string `json:"label,omitempty"`
				ConfirmText string `json:"confirm_text,omitempty"`
				CancelText  string `json:"cancel_text,omitempty"`
				Status      string `json:"status,omitempty"`
			} `json:"parts"`
		} `json:"data"`
	}
	if err := json.Unmarshal(payload, &decoded); err != nil {
		t.Fatalf("json.Unmarshal() error = %v", err)
	}
	got := decoded.Data.Parts[1]
	if got.Type != MessagePartConfirmActionType || got.ActionID != "action-123" || got.Kind != ActionWatchlistAddKind || got.TitleID != "title-123" || got.Label != "Add Planetes to your watchlist?" || got.ConfirmText != "Add" || got.CancelText != "Cancel" {
		t.Fatalf("decoded confirm action part = %+v, want snake_case confirm action json", got)
	}
}

func TestStreamRunEventsEmitsTypedEvents(t *testing.T) {
	userID := uuid.New()
	titleID := uuid.New()
	runner := &fakeAgentRunner{events: []agent.Event{
		{Type: "delta", Text: "Hello "},
		{Type: "tool_result", ToolResult: &agent.ToolResult{TitleRefs: []agent.TitleReference{{TitleID: "legacy-1", UnifiedTitleID: titleID.String(), MediaType: "anime", Title: "Planetes", Year: 2003, QuickReason: "Grounded workplace sci-fi.", ProviderIDs: map[string]string{"anilist": "329", "mal": "4524"}}, {TitleID: titleID.String(), UnifiedTitleID: titleID.String(), MediaType: "anime", Title: "Planetes (duplicate)", ProviderIDs: map[string]string{"anilist": "999"}}}}},
		{Type: "delta", Text: "world"},
		{Type: "done"},
	}}
	store := &fakeChatStore{
		titlesByID: map[string]postgres.UnifiedTitle{
			titleID.String(): {
				ID:            uuidToPgtype(titleID),
				CanonicalName: "Planetes",
				TitleType:     "anime",
				Year:          pgtype.Int4{Int32: 2003, Valid: true},
				PosterUrl:     pgtype.Text{String: "https://catalog.example.com/poster.jpg", Valid: true},
			},
		},
		titleProviderIDs: map[string][]postgres.TitleProviderID{
			titleID.String(): {
				{Provider: "anilist", ProviderID: "329"},
			},
		},
	}
	svc := &Service{store: store, runner: runner}
	conversationID := uuid.NewString()
	svc.ensureRegistry().QueueRun(userID, conversationID, "run-123", "Tell me something", nil)
	ctx := auth.WithUserID(context.Background(), userID)
	var events []struct {
		name string
		data any
	}

	err := svc.StreamRunEvents(ctx, "run-123", func(name string, data any) error {
		events = append(events, struct {
			name string
			data any
		}{name: name, data: data})
		return nil
	})
	if err != nil {
		t.Fatalf("StreamRunEvents() error = %v", err)
	}
	if got := len(events); got != 6 {
		t.Fatalf("len(events) = %d, want 6", got)
	}
	if runner.req.Message != "Tell me something" {
		t.Fatalf("runner request message = %q, want queued prompt", runner.req.Message)
	}
	if runner.req.Context != "" {
		t.Fatalf("runner request context = %q, want empty without handoff or memory", runner.req.Context)
	}

	if events[0].name != RunStatusEventName {
		t.Fatalf("events[0].name = %q, want %q", events[0].name, RunStatusEventName)
	}
	if got := events[0].data.(RunStatusEvent); got.Status != RunRunningStatus || got.RunID != "run-123" {
		t.Fatalf("events[0].data = %+v, want running status", got)
	}

	if events[1].name != RunStatusEventName {
		t.Fatalf("events[1].name = %q, want %q", events[1].name, RunStatusEventName)
	}
	if got := events[1].data.(RunStatusEvent); got.Status != RunStreamingStatus || got.RunID != "run-123" {
		t.Fatalf("events[1].data = %+v, want streaming status", got)
	}

	for i := 2; i <= 3; i++ {
		if events[i].name != MessageDeltaEventName {
			t.Fatalf("events[%d].name = %q, want %q", i, events[i].name, MessageDeltaEventName)
		}
		if got := events[i].data.(MessageDeltaEvent); got.Text == "" || got.RunID != "run-123" {
			t.Fatalf("events[%d].data = %+v, want delta text", i, got)
		}
	}

	if events[4].name != MessageCompletedName {
		t.Fatalf("events[5].name = %q, want %q", events[5].name, MessageCompletedName)
	}
	completed := events[4].data.(MessageCompletedEvent)
	if completed.RunID != "run-123" || len(completed.Data.Parts) != 2 || completed.Data.Parts[0].Type != "text" {
		t.Fatalf("events[4].data = %+v, want completed text + title cards", completed)
	}
	if completed.Data.Parts[0].Text != "Hello world" {
		t.Fatalf("completed text = %q, want concatenated deltas", completed.Data.Parts[0].Text)
	}
	if got := completed.Data.Parts[1]; got.Type != MessagePartTitleCardsType || len(got.Items) != 1 {
		t.Fatalf("completed title cards part = %+v, want one deduped card", got)
	}
	card := completed.Data.Parts[1].Items[0]
	if card.TitleID != titleID.String() || card.MediaType != "anime" || card.Title != "Planetes" || card.Year != 2003 || card.PosterURL != "https://catalog.example.com/poster.jpg" || card.QuickReason != "Grounded workplace sci-fi." {
		t.Fatalf("completed card = %+v, want catalog-first title card", card)
	}
	if card.ProviderIDs["anilist"] != "329" {
		t.Fatalf("completed card provider_ids = %+v, want anilist mapping", card.ProviderIDs)
	}
	if card.ProviderIDs["mal"] != "4524" {
		t.Fatalf("completed card provider_ids = %+v, want merged agent provider ids for missing providers", card.ProviderIDs)
	}
	if got := len(store.createMessageArgs); got != 1 {
		t.Fatalf("CreateMessage calls = %d, want persisted assistant message", got)
	}
	stored := store.createMessageArgs[0]
	if stored.Role != "assistant" {
		t.Fatalf("persisted role = %q, want assistant", stored.Role)
	}
	var storedData MessageCompletedData
	if err := json.Unmarshal([]byte(stored.Content), &storedData); err != nil {
		t.Fatalf("persisted assistant content is not message parts json: %v", err)
	}
	if len(storedData.Parts) != 2 || storedData.Parts[0].Text != "Hello world" || len(storedData.Parts[1].Items) != 1 {
		t.Fatalf("persisted assistant parts = %+v, want completed parts", storedData.Parts)
	}
	if got := len(store.getTitleByIDArgs); got == 0 {
		t.Fatal("GetUnifiedTitleByID calls = 0, want catalog lookup")
	}
	if got := len(store.getProviderIDArgs); got == 0 {
		t.Fatal("GetTitleProviderIDs calls = 0, want catalog provider hydration")
	}

	if events[5].name != RunStatusEventName {
		t.Fatalf("events[5].name = %q, want %q", events[5].name, RunStatusEventName)
	}
	if got := events[5].data.(RunStatusEvent); got.Status != RunCompletedStatus || got.RunID != "run-123" {
		t.Fatalf("events[5].data = %+v, want completed status", got)
	}
}

func TestStreamRunEventsFallsBackToAgentTitleCardWhenCatalogMissing(t *testing.T) {
	userID := uuid.New()
	titleID := uuid.New()
	runner := &fakeAgentRunner{events: []agent.Event{
		{Type: "delta", Text: "Hello "},
		{Type: "tool_result", ToolResult: &agent.ToolResult{TitleRefs: []agent.TitleReference{{TitleID: "legacy-title-1", UnifiedTitleID: titleID.String(), MediaType: "manga", Title: "Agent Title", Year: 1998, PosterURL: "https://agent.example.com/poster.jpg", QuickReason: "agent rationale", ProviderIDs: map[string]string{"anilist": "111", "mal": "222"}}}}},
		{Type: "delta", Text: "world"},
		{Type: "done"},
	}}
	store := &fakeChatStore{}
	svc := &Service{store: store, runner: runner}
	conversationID := uuid.NewString()
	svc.ensureRegistry().QueueRun(userID, conversationID, "run-123", "Tell me something", nil)
	ctx := auth.WithUserID(context.Background(), userID)

	var events []struct {
		name string
		data any
	}
	if err := svc.StreamRunEvents(ctx, "run-123", func(name string, data any) error {
		events = append(events, struct {
			name string
			data any
		}{name: name, data: data})
		return nil
	}); err != nil {
		t.Fatalf("StreamRunEvents() error = %v", err)
	}

	completed := events[4].data.(MessageCompletedEvent)
	card := completed.Data.Parts[1].Items[0]
	if card.TitleID != titleID.String() || card.MediaType != "manga" || card.Title != "Agent Title" || card.Year != 1998 || card.PosterURL != "https://agent.example.com/poster.jpg" || card.QuickReason != "agent rationale" {
		t.Fatalf("fallback card = %+v, want agent title card values", card)
	}
	if card.ProviderIDs["anilist"] != "111" || card.ProviderIDs["mal"] != "222" {
		t.Fatalf("fallback card provider_ids = %+v, want agent provider ids", card.ProviderIDs)
	}
	if got := len(store.getTitleByIDArgs); got != 1 {
		t.Fatalf("GetUnifiedTitleByID calls = %d, want 1 lookup attempt", got)
	}
	if got := len(store.getProviderIDArgs); got != 0 {
		t.Fatalf("GetTitleProviderIDs calls = %d, want 0 when title lookup misses", got)
	}
}

func TestStreamRunEventsUpdatesCompletedSessionState(t *testing.T) {
	userID := uuid.New()
	titleID := uuid.New()
	runner := &fakeAgentRunner{events: []agent.Event{
		{Type: "delta", Text: "Hello "},
		{Type: "tool_result", ToolResult: &agent.ToolResult{TitleRefs: []agent.TitleReference{{TitleID: "legacy-1", UnifiedTitleID: titleID.String(), MediaType: "anime", Title: "Planetes", Year: 2003, QuickReason: "Grounded workplace sci-fi."}}}},
		{Type: "delta", Text: "world"},
		{Type: "done"},
	}}
	mem := &fakeSessionMemory{hasState: true, state: memory.SessionState{RawTurnWindow: []memory.SessionTurn{
		{Role: "user", Content: "u1"},
		{Role: "assistant", Content: "a1"},
		{Role: "user", Content: "u2"},
		{Role: "assistant", Content: "a2"},
		{Role: "user", Content: "u3"},
		{Role: "assistant", Content: "a3"},
		{Role: "user", Content: "u4"},
		{Role: "assistant", Content: "a4"},
		{Role: "user", Content: "u5"},
		{Role: "assistant", Content: "a5"},
	}}}
	store := &fakeChatStore{primaryErr: pgx.ErrNoRows}
	svc := &Service{store: store, runner: runner, sessionMemory: mem}
	ctx := auth.WithUserID(context.Background(), userID)
	handoff := &SendMessageHandoff{SourceSurface: "title", Prompt: "Open this title in chat", TitleID: "title-42", TitleName: "Planetes", MediaType: "anime", FeedID: "feed-1", SectionID: "section-2", CardID: "card-9", Rationale: "user tapped ask milo", Context: "title detail surface"}
	resp, err := svc.SendMessage(ctx, SendMessageRequest{Message: "Tell me something", Handoff: handoff})
	if err != nil {
		t.Fatalf("SendMessage() error = %v", err)
	}
	if err := svc.StreamRunEvents(ctx, resp.RunID, func(string, any) error { return nil }); err != nil {
		t.Fatalf("StreamRunEvents() error = %v", err)
	}
	if got := len(mem.upserts); got != 1 {
		t.Fatalf("UpsertSessionState calls = %d, want 1", got)
	}
	input := mem.upserts[0]
	if got := len(input.RawTurnWindow); got != 12 {
		t.Fatalf("raw turn window = %d, want 12", got)
	}
	if input.LastResponseSummary == nil || *input.LastResponseSummary != "Hello world" {
		t.Fatalf("last response summary = %+v, want compact assistant response", input.LastResponseSummary)
	}
	if input.SourceHandoff == nil || input.SourceHandoff.Source != "title" || input.SourceHandoff.Target != "title-42" || input.SourceHandoff.Notes != "Open this title in chat" {
		t.Fatalf("source handoff = %+v, want mapped run handoff", input.SourceHandoff)
	}
	if got := len(input.RecentTitleDecisionIDs); got != 1 || input.RecentTitleDecisionIDs[0] != titleID {
		t.Fatalf("recent title decision ids = %+v, want emitted title ref", input.RecentTitleDecisionIDs)
	}
	if got := len(mem.compactions); got != 1 {
		t.Fatalf("CompactSessionStateForConversation calls = %d, want 1", got)
	}
	if got := mem.compactions[0].query; got != "Tell me something" {
		t.Fatalf("compaction query = %q, want prompt", got)
	}
	if got := mem.compactions[0].limit; got != 10 {
		t.Fatalf("compaction limit = %d, want 10", got)
	}
}

func TestStreamRunEventsStoppedRunDoesNotWriteSessionState(t *testing.T) {
	userID := uuid.New()
	runner := &fakeAgentRunner{events: []agent.Event{
		{Type: "delta", Text: "Hello "},
		{Type: "delta", Text: "world"},
		{Type: "done"},
	}}
	mem := &fakeSessionMemory{}
	store := &fakeChatStore{primaryErr: pgx.ErrNoRows}
	svc := &Service{store: store, runner: runner, sessionMemory: mem}
	ctx := auth.WithUserID(context.Background(), userID)
	resp, err := svc.SendMessage(ctx, SendMessageRequest{Message: "hello"})
	if err != nil {
		t.Fatalf("SendMessage() error = %v", err)
	}

	err = svc.StreamRunEvents(ctx, resp.RunID, func(name string, data any) error {
		if name == MessageDeltaEventName {
			_, stopErr := svc.StopRun(ctx, resp.RunID)
			return stopErr
		}
		return nil
	})
	if err != nil {
		t.Fatalf("StreamRunEvents() error = %v", err)
	}
	if got := len(mem.upserts); got != 0 {
		t.Fatalf("UpsertSessionState calls = %d, want 0", got)
	}
	if got := len(mem.compactions); got != 0 {
		t.Fatalf("CompactSessionStateForConversation calls = %d, want 0", got)
	}
}

func TestStopRunPreventsCompletionAndEmitsStopped(t *testing.T) {
	store := &fakeChatStore{primaryErr: pgx.ErrNoRows}
	svc := &Service{store: store}
	ctx := auth.WithUserID(context.Background(), uuid.New())
	resp, err := svc.SendMessage(ctx, SendMessageRequest{Message: "hello"})
	if err != nil {
		t.Fatalf("SendMessage() error = %v", err)
	}

	var events []struct {
		name string
		data any
	}
	err = svc.StreamRunEvents(ctx, resp.RunID, func(name string, data any) error {
		events = append(events, struct {
			name string
			data any
		}{name: name, data: data})
		if name == MessageDeltaEventName {
			_, stopErr := svc.StopRun(ctx, resp.RunID)
			return stopErr
		}
		return nil
	})
	if err != nil {
		t.Fatalf("StreamRunEvents() error = %v", err)
	}
	if got := len(events); got != 4 {
		t.Fatalf("len(events) = %d, want 4", got)
	}
	if got := events[len(events)-1].data.(RunStatusEvent); got.Status != RunStoppedStatus {
		t.Fatalf("final event = %+v, want stopped", got)
	}
	for _, ev := range events {
		if ev.name == MessageCompletedName {
			t.Fatal("message.completed emitted after stop")
		}
	}
}

func TestSendMessageSupersedesPreviousActiveRun(t *testing.T) {
	store := &fakeChatStore{primaryErr: pgx.ErrNoRows}
	svc := &Service{store: store}
	ctx := auth.WithUserID(context.Background(), uuid.New())
	first, err := svc.SendMessage(ctx, SendMessageRequest{Message: "first"})
	if err != nil {
		t.Fatalf("first SendMessage() error = %v", err)
	}

	var events []struct {
		name string
		data any
	}
	err = svc.StreamRunEvents(ctx, first.RunID, func(name string, data any) error {
		events = append(events, struct {
			name string
			data any
		}{name: name, data: data})
		if name == MessageDeltaEventName {
			_, sendErr := svc.SendMessage(ctx, SendMessageRequest{Message: "second"})
			return sendErr
		}
		return nil
	})
	if err != nil {
		t.Fatalf("StreamRunEvents() error = %v", err)
	}
	if got := len(events); got != 4 {
		t.Fatalf("len(events) = %d, want 4", got)
	}
	if got := events[len(events)-1].data.(RunStatusEvent); got.Status != RunStoppedStatus {
		t.Fatalf("final event = %+v, want stopped", got)
	}
	for _, ev := range events {
		if ev.name == MessageCompletedName {
			t.Fatal("message.completed emitted for superseded run")
		}
	}
	if run, ok := svc.ensureRegistry().GetRun(first.RunID); !ok || run.status != RunStoppedStatus {
		t.Fatalf("first run state = %+v, want stopped", run)
	}
}

func TestWrongUserCannotStreamOrStopRun(t *testing.T) {
	store := &fakeChatStore{primaryErr: pgx.ErrNoRows}
	svc := &Service{store: store}
	ownerCtx := auth.WithUserID(context.Background(), uuid.New())
	resp, err := svc.SendMessage(ownerCtx, SendMessageRequest{Message: "hello"})
	if err != nil {
		t.Fatalf("SendMessage() error = %v", err)
	}

	otherCtx := auth.WithUserID(context.Background(), uuid.New())
	if err := svc.StreamRunEvents(otherCtx, resp.RunID, func(string, any) error { return nil }); err == nil {
		t.Fatal("StreamRunEvents() error = nil, want forbidden")
	}
	if _, err := svc.StopRun(otherCtx, resp.RunID); err == nil {
		t.Fatal("StopRun() error = nil, want forbidden")
	}
}

func TestRunAndActionControlsValidateIDs(t *testing.T) {
	svc := &Service{}
	ctx := auth.WithUserID(context.Background(), uuid.New())
	tests := []struct {
		name string
		fn   func() error
	}{
		{name: "stop run", fn: func() error { _, err := svc.StopRun(ctx, " "); return err }},
		{name: "confirm action", fn: func() error { _, err := svc.ConfirmAction(ctx, " "); return err }},
		{name: "cancel action", fn: func() error { _, err := svc.CancelAction(ctx, " "); return err }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := tt.fn(); err == nil {
				t.Fatal("validation error = nil, want error")
			}
		})
	}
}

func TestConfirmPendingActionTransitionsToConfirmed(t *testing.T) {
	store := &fakeChatStore{pendingActions: make(map[string]postgres.ChatPendingAction)}
	recorder := &fakeDiscoverActionRecorder{}
	svc := &Service{store: store, discoverActionRecorder: recorder}
	userID := uuid.New()
	ctx := auth.WithUserID(context.Background(), userID)
	actionID := uuid.New()
	titleID := uuid.New()
	store.pendingActions[actionID.String()] = postgres.ChatPendingAction{
		ID:        uuidToPgtype(actionID),
		UserID:    uuidToPgtype(userID),
		Kind:      ActionWatchlistAddKind,
		TitleID:   uuidToPgtype(titleID),
		Status:    ActionPendingStatus,
		CreatedAt: pgtype.Timestamptz{Time: time.Now(), Valid: true},
		UpdatedAt: pgtype.Timestamptz{Time: time.Now(), Valid: true},
	}

	resp, err := svc.ConfirmAction(ctx, actionID.String())
	if err != nil {
		t.Fatalf("ConfirmAction() error = %v", err)
	}
	if resp.ActionID != actionID.String() || resp.Status != ActionConfirmedStatus {
		t.Fatalf("ConfirmAction() response = %+v, want confirmed", resp)
	}
	if got := len(recorder.calls); got != 1 {
		t.Fatalf("recorded actions = %d, want 1", got)
	}
	call := recorder.calls[0]
	if call.userID != userID {
		t.Fatalf("recorded user = %v, want %v", call.userID, userID)
	}
	if call.req.ActionType != discover.ActionAddToWatchlist || call.req.UnifiedTitleID != titleID.String() || call.req.FeedID != "chat" || call.req.SectionID != discover.ActionAddToWatchlist {
		t.Fatalf("recorded request = %+v, want mapped watchlist action", call.req)
	}

	repeatResp, err := svc.ConfirmAction(ctx, actionID.String())
	if err != nil {
		t.Fatalf("ConfirmAction() repeat error = %v", err)
	}
	if repeatResp.Status != ActionConfirmedStatus {
		t.Fatalf("ConfirmAction() repeat status = %q, want confirmed", repeatResp.Status)
	}
	if got := len(recorder.calls); got != 1 {
		t.Fatalf("recorded actions after repeat = %d, want 1", got)
	}
}

func TestCancelPendingActionTransitionsToCanceled(t *testing.T) {
	store := &fakeChatStore{pendingActions: make(map[string]postgres.ChatPendingAction)}
	recorder := &fakeDiscoverActionRecorder{}
	svc := &Service{store: store, discoverActionRecorder: recorder}
	userID := uuid.New()
	ctx := auth.WithUserID(context.Background(), userID)
	actionID := uuid.New()
	store.pendingActions[actionID.String()] = postgres.ChatPendingAction{
		ID:        uuidToPgtype(actionID),
		UserID:    uuidToPgtype(userID),
		Status:    ActionPendingStatus,
		CreatedAt: pgtype.Timestamptz{Time: time.Now(), Valid: true},
		UpdatedAt: pgtype.Timestamptz{Time: time.Now(), Valid: true},
	}

	resp, err := svc.CancelAction(ctx, actionID.String())
	if err != nil {
		t.Fatalf("CancelAction() error = %v", err)
	}
	if resp.ActionID != actionID.String() || resp.Status != ActionCanceledStatus {
		t.Fatalf("CancelAction() response = %+v, want canceled", resp)
	}
	if got := len(recorder.calls); got != 0 {
		t.Fatalf("recorded actions = %d, want 0", got)
	}
}

func TestActionControlsRejectWrongUserOrMissingAction(t *testing.T) {
	store := &fakeChatStore{pendingActions: make(map[string]postgres.ChatPendingAction)}
	svc := &Service{store: store}
	ownerID := uuid.New()
	actionID := uuid.New()
	store.pendingActions[actionID.String()] = postgres.ChatPendingAction{
		ID:        uuidToPgtype(actionID),
		UserID:    uuidToPgtype(ownerID),
		Status:    ActionPendingStatus,
		CreatedAt: pgtype.Timestamptz{Time: time.Now(), Valid: true},
		UpdatedAt: pgtype.Timestamptz{Time: time.Now(), Valid: true},
	}

	otherCtx := auth.WithUserID(context.Background(), uuid.New())
	if _, err := svc.ConfirmAction(otherCtx, actionID.String()); err == nil {
		t.Fatal("ConfirmAction() error = nil, want forbidden/not found")
	}

	ownerCtx := auth.WithUserID(context.Background(), ownerID)
	if _, err := svc.CancelAction(ownerCtx, uuid.NewString()); err == nil {
		t.Fatal("CancelAction() error = nil, want not found")
	}
}

func TestConfirmPendingActionSupportsNativeAndChatKinds(t *testing.T) {
	tests := []struct {
		name     string
		kind     string
		wantType string
	}{
		{name: "chat kind", kind: ActionWatchedMarkKind, wantType: discover.ActionMarkWatched},
		{name: "native kind", kind: discover.ActionAddToWatchlist, wantType: discover.ActionAddToWatchlist},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := &fakeChatStore{pendingActions: make(map[string]postgres.ChatPendingAction)}
			recorder := &fakeDiscoverActionRecorder{}
			svc := &Service{store: store, discoverActionRecorder: recorder}
			userID := uuid.New()
			ctx := auth.WithUserID(context.Background(), userID)
			actionID := uuid.New()
			titleID := uuid.New()
			store.pendingActions[actionID.String()] = postgres.ChatPendingAction{
				ID:        uuidToPgtype(actionID),
				UserID:    uuidToPgtype(userID),
				Kind:      tt.kind,
				TitleID:   uuidToPgtype(titleID),
				Payload:   json.RawMessage(`{"feed_id":"feed-1","section_id":"section-1"}`),
				Status:    ActionPendingStatus,
				CreatedAt: pgtype.Timestamptz{Time: time.Now(), Valid: true},
				UpdatedAt: pgtype.Timestamptz{Time: time.Now(), Valid: true},
			}

			resp, err := svc.ConfirmAction(ctx, actionID.String())
			if err != nil {
				t.Fatalf("ConfirmAction() error = %v", err)
			}
			if resp.Status != ActionConfirmedStatus {
				t.Fatalf("status = %q, want confirmed", resp.Status)
			}
			if got := len(recorder.calls); got != 1 {
				t.Fatalf("recorded actions = %d, want 1", got)
			}
			call := recorder.calls[0]
			if call.req.ActionType != tt.wantType || call.req.UnifiedTitleID != titleID.String() || call.req.FeedID != "feed-1" || call.req.SectionID != "section-1" {
				t.Fatalf("recorded request = %+v, want mapped durable write", call.req)
			}
		})
	}
}

func TestConfirmPendingActionSkipsUnsupportedKind(t *testing.T) {
	store := &fakeChatStore{pendingActions: make(map[string]postgres.ChatPendingAction)}
	recorder := &fakeDiscoverActionRecorder{}
	svc := &Service{store: store, discoverActionRecorder: recorder}
	userID := uuid.New()
	ctx := auth.WithUserID(context.Background(), userID)
	actionID := uuid.New()
	store.pendingActions[actionID.String()] = postgres.ChatPendingAction{
		ID:        uuidToPgtype(actionID),
		UserID:    uuidToPgtype(userID),
		Kind:      "something_else",
		Status:    ActionPendingStatus,
		CreatedAt: pgtype.Timestamptz{Time: time.Now(), Valid: true},
		UpdatedAt: pgtype.Timestamptz{Time: time.Now(), Valid: true},
	}

	resp, err := svc.ConfirmAction(ctx, actionID.String())
	if err != nil {
		t.Fatalf("ConfirmAction() error = %v", err)
	}
	if resp.Status != ActionConfirmedStatus {
		t.Fatalf("status = %q, want confirmed", resp.Status)
	}
	if got := len(recorder.calls); got != 0 {
		t.Fatalf("recorded actions = %d, want 0", got)
	}
}

func TestConfirmPendingActionReturnsErrorWhenRecorderFails(t *testing.T) {
	store := &fakeChatStore{pendingActions: make(map[string]postgres.ChatPendingAction)}
	recorder := &fakeDiscoverActionRecorder{err: errors.New("durable write failed")}
	svc := &Service{store: store, discoverActionRecorder: recorder}
	userID := uuid.New()
	ctx := auth.WithUserID(context.Background(), userID)
	actionID := uuid.New()
	store.pendingActions[actionID.String()] = postgres.ChatPendingAction{
		ID:        uuidToPgtype(actionID),
		UserID:    uuidToPgtype(userID),
		Kind:      ActionWatchlistAddKind,
		TitleID:   uuidToPgtype(uuid.New()),
		Status:    ActionPendingStatus,
		CreatedAt: pgtype.Timestamptz{Time: time.Now(), Valid: true},
		UpdatedAt: pgtype.Timestamptz{Time: time.Now(), Valid: true},
	}

	if _, err := svc.ConfirmAction(ctx, actionID.String()); err == nil {
		t.Fatal("ConfirmAction() error = nil, want durable write failure")
	}
	if got := store.pendingActions[actionID.String()].Status; got != ActionConfirmedStatus {
		t.Fatalf("action status = %q, want confirmed", got)
	}
}

func TestStopRunIsIdempotent(t *testing.T) {
	svc := &Service{}
	userID := uuid.New()
	ctx := auth.WithUserID(context.Background(), userID)
	runID := uuid.NewString()
	svc.ensureRegistry().QueueRun(userID, "conv-1", runID, "hello", nil)

	for i := 0; i < 2; i++ {
		resp, err := svc.StopRun(ctx, runID)
		if err != nil {
			t.Fatalf("StopRun() call %d error = %v", i+1, err)
		}
		if resp.Status != "stopped" {
			t.Fatalf("StopRun() call %d status = %q, want stopped", i+1, resp.Status)
		}
	}
}

func TestStreamRunEventsRejectsEmptyRunID(t *testing.T) {
	svc := &Service{}
	if err := svc.StreamRunEvents(context.Background(), " ", func(string, any) error { return nil }); err == nil {
		t.Fatal("StreamRunEvents() error = nil, want validation error")
	}
}

func TestStreamRunEventsStopsOnEmitterError(t *testing.T) {
	userID := uuid.New()
	svc := &Service{}
	svc.ensureRegistry().QueueRun(userID, "conv-1", "run-123", "hello", nil)
	ctx := auth.WithUserID(context.Background(), userID)
	wantErr := errors.New("boom")
	count := 0
	err := svc.StreamRunEvents(ctx, "run-123", func(string, any) error {
		count++
		if count == 2 {
			return wantErr
		}
		return nil
	})
	if !errors.Is(err, wantErr) {
		t.Fatalf("StreamRunEvents() error = %v, want %v", err, wantErr)
	}
	if count != 2 {
		t.Fatalf("emits = %d, want 2", count)
	}
}

func newObservedLogger() (*logging.Logger, *observer.ObservedLogs) {
	core, observed := observer.New(zap.DebugLevel)
	return &logging.Logger{SugaredLogger: zap.New(core).Sugar()}, observed
}
