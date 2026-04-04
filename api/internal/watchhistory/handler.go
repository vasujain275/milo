package watchhistory

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/vasujain275/milo/internal/auth"
	"github.com/vasujain275/milo/internal/utils"
)

// Handler handles watch history HTTP requests
type Handler struct {
	service Service
}

// NewHandler creates a new watch history handler
func NewHandler(service Service) *Handler {
	return &Handler{service: service}
}

// LogWatch handles POST /watch/log
func (h *Handler) LogWatch(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	userID, ok := auth.GetUserID(ctx)
	if !ok {
		utils.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	var body LogWatchBody
	if err := utils.DecodeJSON(r, &body); err != nil {
		utils.WriteError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	result, err := h.service.LogWatch(ctx, userID, body)
	if err != nil {
		h.handleError(w, r, err)
		return
	}

	utils.WriteSuccess(w, http.StatusCreated, result)
}

// GetHistory handles GET /watch/history
func (h *Handler) GetHistory(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	userID, ok := auth.GetUserID(ctx)
	if !ok {
		utils.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	// Parse query parameters
	filters := HistoryFilters{
		Limit:  50,
		Offset: 0,
	}

	if status := r.URL.Query().Get("status"); status != "" {
		filters.Status = &status
	}

	if typeParam := r.URL.Query().Get("type"); typeParam != "" {
		filters.Type = &typeParam
	}

	if limitStr := r.URL.Query().Get("limit"); limitStr != "" {
		if limit, err := strconv.ParseInt(limitStr, 10, 32); err == nil {
			filters.Limit = int32(limit)
		}
	}

	if offsetStr := r.URL.Query().Get("offset"); offsetStr != "" {
		if offset, err := strconv.ParseInt(offsetStr, 10, 32); err == nil {
			filters.Offset = int32(offset)
		}
	}

	results, err := h.service.GetHistory(ctx, userID, filters)
	if err != nil {
		h.handleError(w, r, err)
		return
	}

	utils.WriteSuccess(w, http.StatusOK, results)
}

// GetTitleStatus handles GET /watch/history/{title_id}
func (h *Handler) GetTitleStatus(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	userID, ok := auth.GetUserID(ctx)
	if !ok {
		utils.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	titleIDStr := chi.URLParam(r, "title_id")
	titleID, err := uuid.Parse(titleIDStr)
	if err != nil {
		utils.WriteError(w, http.StatusBadRequest, "Invalid title ID")
		return
	}

	result, err := h.service.GetTitleStatus(ctx, userID, titleID)
	if err != nil {
		h.handleError(w, r, err)
		return
	}

	utils.WriteSuccess(w, http.StatusOK, result)
}

// UpdateProgress handles PUT /watch/history/{title_id}
func (h *Handler) UpdateProgress(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	userID, ok := auth.GetUserID(ctx)
	if !ok {
		utils.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	titleIDStr := chi.URLParam(r, "title_id")
	titleID, err := uuid.Parse(titleIDStr)
	if err != nil {
		utils.WriteError(w, http.StatusBadRequest, "Invalid title ID")
		return
	}

	var body UpdateProgressBody
	if err := utils.DecodeJSON(r, &body); err != nil {
		utils.WriteError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	result, err := h.service.UpdateProgress(ctx, userID, titleID, body)
	if err != nil {
		h.handleError(w, r, err)
		return
	}

	utils.WriteSuccess(w, http.StatusOK, result)
}

// RemoveFromHistory handles DELETE /watch/history/{title_id}
func (h *Handler) RemoveFromHistory(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	userID, ok := auth.GetUserID(ctx)
	if !ok {
		utils.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	titleIDStr := chi.URLParam(r, "title_id")
	titleID, err := uuid.Parse(titleIDStr)
	if err != nil {
		utils.WriteError(w, http.StatusBadRequest, "Invalid title ID")
		return
	}

	err = h.service.RemoveFromHistory(ctx, userID, titleID)
	if err != nil {
		h.handleError(w, r, err)
		return
	}

	utils.WriteSuccess(w, http.StatusOK, map[string]bool{"deleted": true})
}

// ImportFromProvider handles POST /watch/import/{provider}
func (h *Handler) ImportFromProvider(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	userID, ok := auth.GetUserID(ctx)
	if !ok {
		utils.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	provider := chi.URLParam(r, "provider")
	if provider == "" {
		utils.WriteError(w, http.StatusBadRequest, "Provider is required")
		return
	}

	result, err := h.service.ImportFromProvider(ctx, userID, provider)
	if err != nil {
		h.handleError(w, r, err)
		return
	}

	utils.WriteSuccess(w, http.StatusAccepted, result)
}

// handleError maps service errors to HTTP responses
func (h *Handler) handleError(w http.ResponseWriter, r *http.Request, err error) {
	ctx := r.Context()

	switch {
	case errors.Is(err, ErrTitleNotFound):
		utils.WriteError(w, http.StatusNotFound, "Title not found")
	case errors.Is(err, ErrEntryNotFound):
		utils.WriteError(w, http.StatusNotFound, "Watch entry not found")
	case errors.Is(err, ErrInvalidProgress):
		utils.WriteError(w, http.StatusBadRequest, "Progress cannot exceed total episodes")
	case errors.Is(err, ErrProviderNotLinked):
		utils.WriteError(w, http.StatusBadRequest, "Provider not linked to your account")
	default:
		slog.ErrorContext(ctx, "Unhandled error", "error", err)
		utils.WriteError(w, http.StatusInternalServerError, "Internal server error")
	}
}
