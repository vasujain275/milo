package chat

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"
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

type Service struct {
	sessionMemory SessionMemory
	logger        *logging.Logger
}

func NewService(model, apiKey string, feedProvider ...FeedProvider) *Service {
	return &Service{}
}

func NewServiceWithRegistry(model, apiKey string, registry any, feedProvider ...FeedProvider) *Service {
	return NewService(model, apiKey, feedProvider...)
}

func (s *Service) SetSessionMemory(sessionMemory SessionMemory) {
	s.sessionMemory = sessionMemory
}

func (s *Service) SetLogger(logger *logging.Logger) {
	s.logger = logger
}

func (s *Service) SendMessage(_ context.Context, req SendMessageRequest) (SendMessageResponse, error) {
	message := strings.TrimSpace(req.Message)
	if message == "" {
		return SendMessageResponse{}, fmt.Errorf("message is required")
	}

	runID := uuid.NewString()
	if s.logger != nil {
		s.logger.Info("chat message accepted", "run_id", runID, "message_length", len(message))
	}
	return SendMessageResponse{RunID: runID, Status: "queued"}, nil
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
