package chat

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/vasujain275/milo/internal/auth"
	"github.com/vasujain275/milo/internal/logging"
	"github.com/vasujain275/milo/internal/utils"
)

type Handler struct {
	service *Service
	logger  *logging.Logger
}

func NewHandler(service *Service, logger *logging.Logger) *Handler {
	return &Handler{service: service, logger: logger}
}

// StreamChat is the authenticated SSE endpoint for one-turn chat.
// SSE contract:
// - event: delta => {"type":"delta","text":"..."}
// - event: tool_call => {"type":"tool_call","tool_call":{...}}
// - event: tool_result => {"type":"tool_result","tool_result":{...}}
// - event: recommendation_card => {"type":"recommendation_card","card":{...}}
// - event: memory_proposal_card => {"type":"memory_proposal_card","memory_proposal_card":{...}}
// - event: done => {"type":"done"} on success only
// - event: error => {"type":"error","message":"..."} on failure only
func (h *Handler) StreamChat(w http.ResponseWriter, r *http.Request) {
	if _, ok := auth.GetUserID(r.Context()); !ok {
		utils.WriteError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}

	flusher, ok := w.(http.Flusher)
	if !ok {
		utils.WriteError(w, http.StatusInternalServerError, "Streaming not supported")
		return
	}

	var req StreamRequest
	if err := utils.DecodeJSON(r, &req); err != nil {
		utils.WriteError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	if strings.TrimSpace(req.Message) == "" {
		utils.WriteError(w, http.StatusBadRequest, "message is required")
		return
	}

	userID, hasUserID := auth.GetUserID(r.Context())
	conversationID, hasConversationID := parseStreamConversationID(req.ConversationID)
	messageLength := len(strings.TrimSpace(req.Message))
	streamFields := []any{"message_length", messageLength}
	if hasUserID {
		streamFields = append(streamFields, "user_id", userID.String())
	}
	if hasConversationID {
		streamFields = append(streamFields, "conversation_id", conversationID.String())
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.WriteHeader(http.StatusOK)
	flusher.Flush()

	emit := func(event StreamEvent) error {
		if err := writeSSE(w, flusher, event.Type, event); err != nil {
			if h.logger != nil {
				h.logger.Warn("chat SSE write failed", append(streamFields, "event_type", event.Type, "error", err)...)
			}
			return err
		}
		return nil
	}

	if err := h.service.Stream(r.Context(), req, emit); err != nil {
		if h.logger != nil {
			h.logger.Warn("chat stream failed", append(streamFields, "error", err)...)
		}
		_ = emit(StreamEvent{Type: "error", Message: err.Error()})
	}
}

func parseStreamConversationID(raw string) (uuid.UUID, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return uuid.Nil, false
	}
	conversationID, err := uuid.Parse(trimmed)
	if err != nil {
		return uuid.Nil, false
	}
	return conversationID, true
}

func writeSSE(w http.ResponseWriter, flusher http.Flusher, event string, payload any) error {
	data, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	if _, err := w.Write([]byte("event: " + event + "\n")); err != nil {
		return err
	}
	if _, err := w.Write([]byte("data: " + string(data) + "\n\n")); err != nil {
		return err
	}
	flusher.Flush()
	return nil
}
