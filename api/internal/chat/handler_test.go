package chat

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/vasujain275/milo/internal/adapters/postgres"
	"github.com/vasujain275/milo/internal/auth"
)

type failingStreamWriter struct {
	header http.Header
	err    error
}

func (w *failingStreamWriter) Header() http.Header {
	if w.header == nil {
		w.header = make(http.Header)
	}
	return w.header
}

func (w *failingStreamWriter) WriteHeader(int) {}

func (w *failingStreamWriter) Write([]byte) (int, error) {
	return 0, w.err
}

func (w *failingStreamWriter) Flush() {}

func TestChatEndpointsReturnTypedResponses(t *testing.T) {
	store := &fakeChatStore{primaryErr: nil, primaryConversation: postgresConversationForTest(), pendingActions: make(map[string]postgres.ChatPendingAction)}
	service := &Service{store: store}
	handler := NewHandler(service, nil)
	userID := uuid.New()
	userCtx := auth.WithUserID(context.Background(), userID)

	t.Run("send message", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/chat/messages", strings.NewReader(`{"message":"Tell me about this title"}`))
		req.Header.Set("Content-Type", "application/json")
		req = req.WithContext(userCtx)
		w := httptest.NewRecorder()

		handler.SendMessage(w, req)

		if w.Code != http.StatusAccepted {
			t.Fatalf("status = %d, want %d", w.Code, http.StatusAccepted)
		}
		var resp struct {
			Success bool `json:"success"`
			Data    struct {
				RunID          string `json:"run_id"`
				ConversationID string `json:"conversation_id"`
				Status         string `json:"status"`
			} `json:"data"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatalf("json.Unmarshal() error = %v", err)
		}
		if !resp.Success || resp.Data.RunID == "" || resp.Data.ConversationID == "" || resp.Data.Status != "queued" {
			t.Fatalf("response = %+v", resp)
		}
	})

	t.Run("send message with handoff", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/chat/messages", strings.NewReader(`{"message":"Tell me about this title","handoff":{"source_surface":"title","title_id":"title-123","title_name":"Planetes","feed_id":"feed-1","section_id":"section-2","card_id":"card-9","media_type":"anime","prompt":"Open this title in chat","rationale":"user tapped ask milo","context":"title detail surface"}}`))
		req.Header.Set("Content-Type", "application/json")
		req = req.WithContext(userCtx)
		w := httptest.NewRecorder()

		handler.SendMessage(w, req)

		if w.Code != http.StatusAccepted {
			t.Fatalf("status = %d, want %d", w.Code, http.StatusAccepted)
		}
		var resp struct {
			Success bool `json:"success"`
			Data    struct {
				RunID          string `json:"run_id"`
				ConversationID string `json:"conversation_id"`
				Status         string `json:"status"`
			} `json:"data"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatalf("json.Unmarshal() error = %v", err)
		}
		if !resp.Success || resp.Data.RunID == "" || resp.Data.ConversationID == "" || resp.Data.Status != "queued" {
			t.Fatalf("response = %+v", resp)
		}
		run, ok := service.ensureRegistry().GetRun(resp.Data.RunID)
		if !ok || run.handoff == nil || run.handoff.SourceSurface != "title" || run.handoff.TitleID != "title-123" || run.handoff.FeedID != "feed-1" || run.handoff.SectionID != "section-2" {
			t.Fatalf("run.handoff = %+v, want stored handoff", run.handoff)
		}
	})

	t.Run("list messages", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/chat/messages", nil)
		req = req.WithContext(userCtx)
		w := httptest.NewRecorder()

		handler.ListMessages(w, req)

		if w.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d", w.Code, http.StatusOK)
		}
		if body := w.Body.String(); !strings.Contains(body, `"messages"`) || !strings.Contains(body, `"role":"user"`) {
			t.Fatalf("response body = %q", body)
		}
	})

	t.Run("stream run events", func(t *testing.T) {
		sendResp, err := service.SendMessage(userCtx, SendMessageRequest{Message: "Tell me about this title"})
		if err != nil {
			t.Fatalf("SendMessage() error = %v", err)
		}
		req := httptest.NewRequest(http.MethodGet, "/api/v1/chat/runs/"+sendResp.RunID+"/events", nil)
		req = req.WithContext(userCtx)
		w := httptest.NewRecorder()

		handler.StreamRunEvents(w, req)

		if w.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d", w.Code, http.StatusOK)
		}
		if got := w.Header().Get("Content-Type"); got != "text/event-stream" {
			t.Fatalf("Content-Type = %q, want text/event-stream", got)
		}
		body := w.Body.String()
		for _, want := range []string{"event: run.status", "event: message.delta", "event: message.completed", `"status":"running"`, `"status":"streaming"`, `"status":"completed"`} {
			if !strings.Contains(body, want) {
				t.Fatalf("response body missing %q: %q", want, body)
			}
		}
	})

	t.Run("stop run", func(t *testing.T) {
		sendResp, err := service.SendMessage(userCtx, SendMessageRequest{Message: "Stop this run"})
		if err != nil {
			t.Fatalf("SendMessage() error = %v", err)
		}
		req := httptest.NewRequest(http.MethodPost, "/api/v1/chat/runs/"+sendResp.RunID+"/stop", nil)
		req = req.WithContext(userCtx)
		w := httptest.NewRecorder()

		handler.StopRun(w, req)

		if w.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d", w.Code, http.StatusOK)
		}
		if body := w.Body.String(); !strings.Contains(body, `"run_id":"`+sendResp.RunID+`"`) || !strings.Contains(body, `"status":"stopped"`) {
			t.Fatalf("response body = %q", body)
		}
	})

	t.Run("confirm action", func(t *testing.T) {
		actionID := uuid.New()
		store.pendingActions[actionID.String()] = postgres.ChatPendingAction{
			ID:        uuidToPgtype(actionID),
			UserID:    uuidToPgtype(userID),
			Status:    ActionPendingStatus,
			CreatedAt: pgtype.Timestamptz{Time: time.Now(), Valid: true},
			UpdatedAt: pgtype.Timestamptz{Time: time.Now(), Valid: true},
		}
		req := httptest.NewRequest(http.MethodPost, "/api/v1/chat/actions/"+actionID.String()+"/confirm", nil)
		req = req.WithContext(userCtx)
		w := httptest.NewRecorder()

		handler.ConfirmAction(w, req)

		if w.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d", w.Code, http.StatusOK)
		}
		if body := w.Body.String(); !strings.Contains(body, `"action_id":"`+actionID.String()+`"`) || !strings.Contains(body, `"status":"confirmed"`) {
			t.Fatalf("response body = %q", body)
		}
	})

	t.Run("cancel action", func(t *testing.T) {
		actionID := uuid.New()
		store.pendingActions[actionID.String()] = postgres.ChatPendingAction{
			ID:        uuidToPgtype(actionID),
			UserID:    uuidToPgtype(userID),
			Status:    ActionPendingStatus,
			CreatedAt: pgtype.Timestamptz{Time: time.Now(), Valid: true},
			UpdatedAt: pgtype.Timestamptz{Time: time.Now(), Valid: true},
		}
		req := httptest.NewRequest(http.MethodPost, "/api/v1/chat/actions/"+actionID.String()+"/cancel", nil)
		req = req.WithContext(userCtx)
		w := httptest.NewRecorder()

		handler.CancelAction(w, req)

		if w.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d", w.Code, http.StatusOK)
		}
		if body := w.Body.String(); !strings.Contains(body, `"action_id":"`+actionID.String()+`"`) || !strings.Contains(body, `"status":"canceled"`) {
			t.Fatalf("response body = %q", body)
		}
	})
}

func TestStreamRunEventsLogsWriteFailures(t *testing.T) {
	logger, observed := newObservedLogger()
	svc := &Service{store: &fakeChatStore{primaryConversation: postgresConversationForTest()}}
	userCtx := auth.WithUserID(context.Background(), uuid.New())
	sendResp, err := svc.SendMessage(userCtx, SendMessageRequest{Message: "hello"})
	if err != nil {
		t.Fatalf("SendMessage() error = %v", err)
	}
	handler := NewHandler(svc, logger)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/chat/runs/"+sendResp.RunID+"/events", nil)
	req = req.WithContext(userCtx)
	w := &failingStreamWriter{err: errors.New("write failed")}

	handler.StreamRunEvents(w, req)

	entries := observed.All()
	found := false
	for _, entry := range entries {
		if entry.Message != "chat SSE write failed" {
			continue
		}
		fields := entry.ContextMap()
		if fields["event_type"] != RunStatusEventName {
			t.Fatalf("event_type = %v, want %v", fields["event_type"], RunStatusEventName)
		}
		if fields["error"] != "write failed" {
			t.Fatalf("error = %v, want write failed", fields["error"])
		}
		found = true
		break
	}
	if !found {
		t.Fatal("missing SSE write failure log")
	}
}

func TestHandlersRequireAuth(t *testing.T) {
	handler := NewHandler(&Service{}, nil)
	cases := []struct {
		name string
		fn   func(http.ResponseWriter, *http.Request)
		req  *http.Request
	}{
		{name: "send message", fn: handler.SendMessage, req: httptest.NewRequest(http.MethodPost, "/api/v1/chat/messages", strings.NewReader(`{"message":"hi"}`))},
		{name: "list messages", fn: handler.ListMessages, req: httptest.NewRequest(http.MethodGet, "/api/v1/chat/messages", nil)},
		{name: "stream", fn: handler.StreamRunEvents, req: httptest.NewRequest(http.MethodGet, "/api/v1/chat/runs/run-123/events", nil)},
		{name: "stop", fn: handler.StopRun, req: httptest.NewRequest(http.MethodPost, "/api/v1/chat/runs/run-123/stop", nil)},
		{name: "confirm", fn: handler.ConfirmAction, req: httptest.NewRequest(http.MethodPost, "/api/v1/chat/actions/action-123/confirm", nil)},
		{name: "cancel", fn: handler.CancelAction, req: httptest.NewRequest(http.MethodPost, "/api/v1/chat/actions/action-123/cancel", nil)},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			tt.fn(w, tt.req)
			if w.Code != http.StatusUnauthorized {
				t.Fatalf("status = %d, want %d", w.Code, http.StatusUnauthorized)
			}
		})
	}
}

func postgresConversationForTest() postgres.Conversation {
	return postgres.Conversation{ID: uuidToPgtype(uuid.New()), UserID: uuidToPgtype(uuid.New())}
}
