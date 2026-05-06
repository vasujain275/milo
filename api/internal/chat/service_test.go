package chat

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/vasujain275/milo/internal/adapters/postgres"
	"github.com/vasujain275/milo/internal/auth"
	"github.com/vasujain275/milo/internal/logging"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

type fakeChatStore struct {
	primaryConversation postgres.Conversation
	primaryErr          error

	createConversationArgs []postgres.CreateConversationParams
	createMessageArgs      []postgres.CreateMessageParams
	listMessagesArgs       []postgres.ListMessagesParams
}

func (f *fakeChatStore) GetPrimaryConversationByUser(_ context.Context, _ pgtype.UUID) (postgres.Conversation, error) {
	if f.primaryErr != nil {
		return postgres.Conversation{}, f.primaryErr
	}
	return f.primaryConversation, nil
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

func TestStreamRunEventsEmitsTypedEvents(t *testing.T) {
	svc := &Service{}
	var events []struct {
		name string
		data any
	}

	err := svc.StreamRunEvents(context.Background(), "run-123", func(name string, data any) error {
		events = append(events, struct {
			name string
			data any
		}{name: name, data: data})
		return nil
	})
	if err != nil {
		t.Fatalf("StreamRunEvents() error = %v", err)
	}
	if got := len(events); got != 4 {
		t.Fatalf("len(events) = %d, want 4", got)
	}

	if events[0].name != RunStatusEventName {
		t.Fatalf("events[0].name = %q, want %q", events[0].name, RunStatusEventName)
	}
	if got := events[0].data.(RunStatusEvent); got.Status != "running" || got.RunID != "run-123" {
		t.Fatalf("events[0].data = %+v, want running status", got)
	}

	if events[1].name != MessageDeltaEventName {
		t.Fatalf("events[1].name = %q, want %q", events[1].name, MessageDeltaEventName)
	}
	if got := events[1].data.(MessageDeltaEvent); got.Text == "" || got.RunID != "run-123" {
		t.Fatalf("events[1].data = %+v, want delta text", got)
	}

	if events[2].name != MessageCompletedName {
		t.Fatalf("events[2].name = %q, want %q", events[2].name, MessageCompletedName)
	}
	completed := events[2].data.(MessageCompletedEvent)
	if completed.RunID != "run-123" || len(completed.Data.Parts) != 1 || completed.Data.Parts[0].Type != "text" {
		t.Fatalf("events[2].data = %+v, want completed text part", completed)
	}

	if events[3].name != RunStatusEventName {
		t.Fatalf("events[3].name = %q, want %q", events[3].name, RunStatusEventName)
	}
	if got := events[3].data.(RunStatusEvent); got.Status != "completed" || got.RunID != "run-123" {
		t.Fatalf("events[3].data = %+v, want completed status", got)
	}
}

func TestRunAndActionControlsValidateIDs(t *testing.T) {
	svc := &Service{}
	tests := []struct {
		name string
		fn   func() error
	}{
		{name: "stop run", fn: func() error { _, err := svc.StopRun(context.Background(), " "); return err }},
		{name: "confirm action", fn: func() error { _, err := svc.ConfirmAction(context.Background(), " "); return err }},
		{name: "cancel action", fn: func() error { _, err := svc.CancelAction(context.Background(), " "); return err }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := tt.fn(); err == nil {
				t.Fatal("validation error = nil, want error")
			}
		})
	}
}

func TestRunAndActionControlsReturnTypedStatuses(t *testing.T) {
	svc := &Service{}

	runResp, err := svc.StopRun(context.Background(), uuid.NewString())
	if err != nil {
		t.Fatalf("StopRun() error = %v", err)
	}
	if runResp.Status != "stopped" {
		t.Fatalf("StopRun() status = %q, want stopped", runResp.Status)
	}

	confirmResp, err := svc.ConfirmAction(context.Background(), uuid.NewString())
	if err != nil {
		t.Fatalf("ConfirmAction() error = %v", err)
	}
	if confirmResp.Status != "confirmed" {
		t.Fatalf("ConfirmAction() status = %q, want confirmed", confirmResp.Status)
	}

	cancelResp, err := svc.CancelAction(context.Background(), uuid.NewString())
	if err != nil {
		t.Fatalf("CancelAction() error = %v", err)
	}
	if cancelResp.Status != "canceled" {
		t.Fatalf("CancelAction() status = %q, want canceled", cancelResp.Status)
	}
}

func TestStreamRunEventsRejectsEmptyRunID(t *testing.T) {
	svc := &Service{}
	if err := svc.StreamRunEvents(context.Background(), " ", func(string, any) error { return nil }); err == nil {
		t.Fatal("StreamRunEvents() error = nil, want validation error")
	}
}

func TestStreamRunEventsStopsOnEmitterError(t *testing.T) {
	svc := &Service{}
	wantErr := errors.New("boom")
	count := 0
	err := svc.StreamRunEvents(context.Background(), "run-123", func(string, any) error {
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
