package chat

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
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

func (h *Handler) SendMessage(w http.ResponseWriter, r *http.Request) {
	if _, ok := auth.GetUserID(r.Context()); !ok {
		utils.WriteError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}

	req, err := decodeSendMessageRequest(r)
	if err != nil {
		utils.WriteError(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	if strings.TrimSpace(req.Message) == "" {
		utils.WriteError(w, http.StatusBadRequest, "message is required")
		return
	}

	resp, err := h.service.SendMessage(r.Context(), req)
	if err != nil {
		utils.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	utils.WriteSuccess(w, http.StatusAccepted, resp)
}

func (h *Handler) ListMessages(w http.ResponseWriter, r *http.Request) {
	if _, ok := auth.GetUserID(r.Context()); !ok {
		utils.WriteError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}

	req, err := decodeListMessagesRequest(r)
	if err != nil {
		utils.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	resp, err := h.service.ListMessages(r.Context(), req)
	if err != nil {
		utils.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	utils.WriteSuccess(w, http.StatusOK, resp)
}

func (h *Handler) StreamRunEvents(w http.ResponseWriter, r *http.Request) {
	if _, ok := auth.GetUserID(r.Context()); !ok {
		utils.WriteError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}

	flusher, ok := w.(http.Flusher)
	if !ok {
		utils.WriteError(w, http.StatusInternalServerError, "Streaming not supported")
		return
	}

	runID := routeParam(r, "runId")
	if runID == "" {
		utils.WriteError(w, http.StatusBadRequest, "run id is required")
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.WriteHeader(http.StatusOK)
	flusher.Flush()

	emit := func(eventName string, payload any) error {
		if err := writeSSE(w, flusher, eventName, payload); err != nil {
			if h.logger != nil {
				h.logger.Warn("chat SSE write failed", "run_id", runID, "event_type", eventName, "error", err)
			}
			return err
		}
		return nil
	}

	if err := h.service.StreamRunEvents(r.Context(), runID, emit); err != nil {
		if h.logger != nil {
			h.logger.Warn("chat run stream failed", "run_id", runID, "error", err)
		}
		_ = emit(RunErrorEventName, NewRunErrorEvent(runID, err.Error()))
	}
}

func (h *Handler) StopRun(w http.ResponseWriter, r *http.Request) {
	if _, ok := auth.GetUserID(r.Context()); !ok {
		utils.WriteError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}

	runID := routeParam(r, "runId")
	resp, err := h.service.StopRun(r.Context(), runID)
	if err != nil {
		utils.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	utils.WriteSuccess(w, http.StatusOK, resp)
}

func (h *Handler) ConfirmAction(w http.ResponseWriter, r *http.Request) {
	if _, ok := auth.GetUserID(r.Context()); !ok {
		utils.WriteError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}

	actionID := routeParam(r, "actionId")
	resp, err := h.service.ConfirmAction(r.Context(), actionID)
	if err != nil {
		utils.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	utils.WriteSuccess(w, http.StatusOK, resp)
}

func (h *Handler) CancelAction(w http.ResponseWriter, r *http.Request) {
	if _, ok := auth.GetUserID(r.Context()); !ok {
		utils.WriteError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}

	actionID := routeParam(r, "actionId")
	resp, err := h.service.CancelAction(r.Context(), actionID)
	if err != nil {
		utils.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	utils.WriteSuccess(w, http.StatusOK, resp)
}

func decodeSendMessageRequest(r *http.Request) (SendMessageRequest, error) {
	var req SendMessageRequest
	if err := utils.DecodeJSON(r, &req); err != nil {
		return SendMessageRequest{}, err
	}
	req.Message = strings.TrimSpace(req.Message)
	req.ConversationID = strings.TrimSpace(req.ConversationID)
	return req, nil
}

func decodeListMessagesRequest(r *http.Request) (ListMessagesRequest, error) {
	limit := int32(50)
	if raw := strings.TrimSpace(r.URL.Query().Get("limit")); raw != "" {
		value, err := strconv.Atoi(raw)
		if err != nil || value < 0 {
			return ListMessagesRequest{}, fmt.Errorf("limit must be a non-negative integer")
		}
		limit = int32(value)
	}

	offset := int32(0)
	if raw := strings.TrimSpace(r.URL.Query().Get("offset")); raw != "" {
		value, err := strconv.Atoi(raw)
		if err != nil || value < 0 {
			return ListMessagesRequest{}, fmt.Errorf("offset must be a non-negative integer")
		}
		offset = int32(value)
	}

	return ListMessagesRequest{
		ConversationID: strings.TrimSpace(r.URL.Query().Get("conversation_id")),
		Limit:          limit,
		Offset:         offset,
	}, nil
}

func routeParam(r *http.Request, key string) string {
	if value := strings.TrimSpace(chi.URLParam(r, key)); value != "" {
		return value
	}
	parts := strings.Split(strings.Trim(strings.TrimSpace(r.URL.Path), "/"), "/")
	switch key {
	case "runId":
		for i := 0; i+1 < len(parts); i++ {
			if parts[i] == "runs" {
				return strings.TrimSpace(parts[i+1])
			}
		}
	case "actionId":
		for i := 0; i+1 < len(parts); i++ {
			if parts[i] == "actions" {
				return strings.TrimSpace(parts[i+1])
			}
		}
	}
	return ""
}

func writeSSE(w http.ResponseWriter, flusher http.Flusher, eventName string, payload any) error {
	data, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("marshal sse payload: %w", err)
	}
	if _, err := w.Write([]byte("event: " + eventName + "\n")); err != nil {
		return err
	}
	if _, err := w.Write([]byte("data: " + string(data) + "\n\n")); err != nil {
		return err
	}
	flusher.Flush()
	return nil
}
