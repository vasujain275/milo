package chat

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/vasujain275/milo/internal/auth"
	"github.com/vasujain275/milo/internal/utils"
)

type Handler struct {
	service *Service
}

func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

// StreamChat is the authenticated SSE endpoint for one-turn chat.
// SSE contract:
// - event: delta => {"type":"delta","text":"..."}
// - event: recommendation_card => {"type":"recommendation_card","card":{...}}
// - event: done  => {"type":"done"}
// - event: error => {"type":"error","message":"..."}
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

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.WriteHeader(http.StatusOK)
	flusher.Flush()

	emit := func(event StreamEvent) error {
		return writeSSE(w, flusher, event.Type, event)
	}

	if err := h.service.Stream(r.Context(), req, emit); err != nil {
		_ = writeSSE(w, flusher, "error", StreamEvent{Type: "error", Message: err.Error()})
	}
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
