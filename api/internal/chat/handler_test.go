package chat

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/vasujain275/milo/internal/agent"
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

func TestStreamChatLogsSSEWriteFailures(t *testing.T) {
	logger, observed := newObservedLogger()
	runtime := &fakeRuntime{
		stream: func(_ context.Context, _ agent.Request, emit func(agent.Event) error) error {
			return emit(agent.Event{Type: "delta", Text: "Hello"})
		},
	}
	handler := NewHandler(&Service{runtime: runtime}, logger)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/chat/stream", strings.NewReader(`{"message":"Tell me about this title"}`))
	req.Header.Set("Content-Type", "application/json")
	req = req.WithContext(auth.WithUserID(req.Context(), uuid.New()))

	w := &failingStreamWriter{err: errors.New("write failed")}
	handler.StreamChat(w, req)

	if !runtime.called {
		t.Fatal("runtime was not called")
	}
	entries := observed.All()
	found := false
	for _, entry := range entries {
		if entry.Message != "chat SSE write failed" {
			continue
		}
		fields := entry.ContextMap()
		if fields["event_type"] != "delta" {
			t.Fatalf("event_type = %v, want delta", fields["event_type"])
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

func TestStreamChatEmitsErrorEventWithoutDoneOnRuntimeFailure(t *testing.T) {
	runtimeErr := &agent.StreamFailureError{Stage: "stream_err", Err: errors.New("boom")}
	runtime := &fakeRuntime{
		stream: func(_ context.Context, _ agent.Request, emit func(agent.Event) error) error {
			if err := emit(agent.Event{Type: "delta", Text: "partial"}); err != nil {
				return err
			}
			return runtimeErr
		},
	}
	handler := NewHandler(&Service{runtime: runtime}, nil)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/chat/stream", strings.NewReader(`{"message":"Tell me about this title"}`))
	req.Header.Set("Content-Type", "application/json")
	req = req.WithContext(auth.WithUserID(req.Context(), uuid.New()))

	w := httptest.NewRecorder()
	handler.StreamChat(w, req)

	if !runtime.called {
		t.Fatal("runtime was not called")
	}
	body := w.Body.String()
	if !strings.Contains(body, "event: delta") {
		t.Fatalf("response body missing delta event: %q", body)
	}
	if !strings.Contains(body, "event: error") {
		t.Fatalf("response body missing error event: %q", body)
	}
	if strings.Contains(body, "event: done") {
		t.Fatalf("response body unexpectedly contained done event: %q", body)
	}
	if strings.Count(body, "event: error") != 1 {
		t.Fatalf("response body contained duplicate error events: %q", body)
	}
}
