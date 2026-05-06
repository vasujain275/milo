package chat

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/vasujain275/milo/internal/adapters/postgres"
	"github.com/vasujain275/milo/internal/auth"
	"github.com/vasujain275/milo/internal/discover"
	"github.com/vasujain275/milo/internal/logging"
	"github.com/vasujain275/milo/internal/memory"
)

type FeedProvider interface {
	GetFeed(ctx context.Context) (*discover.FeedResponse, error)
}

type SessionMemory interface {
	GetSessionState(ctx context.Context, userID, conversationID uuid.UUID) (memory.SessionState, error)
	UpsertSessionState(ctx context.Context, userID, conversationID uuid.UUID, input memory.SessionStateInput) (memory.SessionState, error)
	CompactSessionStateForConversation(ctx context.Context, userID, conversationID uuid.UUID, query string, limit int) (memory.SessionCompactionResult, error)
	GetMemoryContext(ctx context.Context, userID uuid.UUID, query string, limit int) (memory.RetrievalResult, error)
}

type Store interface {
	GetPrimaryConversationByUser(ctx context.Context, userID pgtype.UUID) (postgres.Conversation, error)
	CreateConversation(ctx context.Context, arg postgres.CreateConversationParams) (postgres.Conversation, error)
	CreateMessage(ctx context.Context, arg postgres.CreateMessageParams) (postgres.CreateMessageRow, error)
	ListMessages(ctx context.Context, arg postgres.ListMessagesParams) ([]postgres.Message, error)
}

type Service struct {
	store         Store
	sessionMemory SessionMemory
	logger        *logging.Logger
}

func NewService(model, apiKey string, feedProvider ...FeedProvider) *Service {
	return &Service{}
}

func NewServiceWithRegistry(model, apiKey string, registry any, feedProvider ...FeedProvider) *Service {
	return NewService(model, apiKey, feedProvider...)
}

func (s *Service) SetStore(store Store) {
	s.store = store
}

func (s *Service) SetSessionMemory(sessionMemory SessionMemory) {
	s.sessionMemory = sessionMemory
}

func (s *Service) SetLogger(logger *logging.Logger) {
	s.logger = logger
}

func (s *Service) SendMessage(ctx context.Context, req SendMessageRequest) (SendMessageResponse, error) {
	userID, err := authenticatedUserID(ctx)
	if err != nil {
		return SendMessageResponse{}, err
	}
	if s.store == nil {
		return SendMessageResponse{}, fmt.Errorf("chat store is not configured")
	}

	message := strings.TrimSpace(req.Message)
	if message == "" {
		return SendMessageResponse{}, fmt.Errorf("message is required")
	}

	conversation, err := s.ensurePrimaryConversation(ctx, userID)
	if err != nil {
		return SendMessageResponse{}, err
	}

	if _, err := s.store.CreateMessage(ctx, postgres.CreateMessageParams{
		ConversationID: conversation.ID,
		Role:           "user",
		Content:        message,
	}); err != nil {
		return SendMessageResponse{}, err
	}

	runID := uuid.NewString()
	conversationID := pgUUIDString(conversation.ID)
	if s.logger != nil {
		s.logger.Info("chat message accepted", "run_id", runID, "conversation_id", conversationID, "message_length", len(message))
	}
	return SendMessageResponse{RunID: runID, ConversationID: conversationID, Status: "queued"}, nil
}

func (s *Service) ListMessages(ctx context.Context, req ListMessagesRequest) (ListMessagesResponse, error) {
	userID, err := authenticatedUserID(ctx)
	if err != nil {
		return ListMessagesResponse{}, err
	}
	if s.store == nil {
		return ListMessagesResponse{}, fmt.Errorf("chat store is not configured")
	}

	conversationID := strings.TrimSpace(req.ConversationID)
	if conversationID == "" {
		conversation, err := s.ensurePrimaryConversation(ctx, userID)
		if err != nil {
			return ListMessagesResponse{}, err
		}
		conversationID = pgUUIDString(conversation.ID)
	}

	parsedConversationID, err := uuid.Parse(conversationID)
	if err != nil {
		return ListMessagesResponse{}, fmt.Errorf("conversation id is invalid")
	}

	limit := req.Limit
	if limit <= 0 {
		limit = 50
	}
	if limit > 100 {
		limit = 100
	}
	if req.Offset < 0 {
		req.Offset = 0
	}

	rows, err := s.store.ListMessages(ctx, postgres.ListMessagesParams{
		UserID:         uuidToPgtype(userID),
		ConversationID: uuidToPgtype(parsedConversationID),
		Limit:          limit,
		Offset:         req.Offset,
	})
	if err != nil {
		return ListMessagesResponse{}, err
	}

	messages := make([]ThreadMessage, 0, len(rows))
	for _, row := range rows {
		messages = append(messages, ThreadMessage{
			ID:             pgUUIDString(row.ID),
			ConversationID: pgUUIDString(row.ConversationID),
			Role:           row.Role,
			Content:        row.Content,
			CreatedAt:      row.CreatedAt.Time,
		})
	}

	return ListMessagesResponse{ConversationID: conversationID, Messages: messages}, nil
}

func (s *Service) StreamRunEvents(ctx context.Context, runID string, emit func(string, any) error) error {
	runID = strings.TrimSpace(runID)
	if runID == "" {
		return fmt.Errorf("run id is required")
	}

	if s.logger != nil {
		s.logger.Info("chat run stream started", "run_id", runID)
	}

	placeholderText := "Placeholder response from the chat skeleton."

	steps := []struct {
		event string
		data  any
	}{
		{RunStatusEventName, NewRunStatusEvent(runID, "running")},
		{MessageDeltaEventName, NewMessageDeltaEvent(runID, placeholderText)},
		{MessageCompletedName, NewMessageCompletedEvent(runID, TextPart(placeholderText))},
		{RunStatusEventName, NewRunStatusEvent(runID, "completed")},
	}

	for _, step := range steps {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := emit(step.event, step.data); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) StopRun(_ context.Context, runID string) (RunControlResponse, error) {
	runID = strings.TrimSpace(runID)
	if runID == "" {
		return RunControlResponse{}, fmt.Errorf("run id is required")
	}
	return RunControlResponse{RunID: runID, Status: "stopped"}, nil
}

func (s *Service) ConfirmAction(_ context.Context, actionID string) (ActionControlResponse, error) {
	actionID = strings.TrimSpace(actionID)
	if actionID == "" {
		return ActionControlResponse{}, fmt.Errorf("action id is required")
	}
	return ActionControlResponse{ActionID: actionID, Status: "confirmed"}, nil
}

func (s *Service) CancelAction(_ context.Context, actionID string) (ActionControlResponse, error) {
	actionID = strings.TrimSpace(actionID)
	if actionID == "" {
		return ActionControlResponse{}, fmt.Errorf("action id is required")
	}
	return ActionControlResponse{ActionID: actionID, Status: "canceled"}, nil
}

func (s *Service) ensurePrimaryConversation(ctx context.Context, userID uuid.UUID) (postgres.Conversation, error) {
	if s.store == nil {
		return postgres.Conversation{}, fmt.Errorf("chat store is not configured")
	}

	conversation, err := s.store.GetPrimaryConversationByUser(ctx, uuidToPgtype(userID))
	if err == nil {
		return conversation, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return postgres.Conversation{}, err
	}

	return s.store.CreateConversation(ctx, postgres.CreateConversationParams{
		ID:     uuidToPgtype(uuid.New()),
		UserID: uuidToPgtype(userID),
	})
}

func authenticatedUserID(ctx context.Context) (uuid.UUID, error) {
	userID, ok := auth.GetUserID(ctx)
	if !ok {
		return uuid.Nil, fmt.Errorf("unauthorized")
	}
	return userID, nil
}

func uuidToPgtype(id uuid.UUID) pgtype.UUID {
	return pgtype.UUID{Bytes: id, Valid: true}
}

func pgUUIDString(id pgtype.UUID) string {
	if !id.Valid {
		return ""
	}
	return uuid.UUID(id.Bytes).String()
}
