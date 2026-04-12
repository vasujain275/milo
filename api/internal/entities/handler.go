package entities

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/vasujain275/milo/internal/utils"
)

type Handler struct {
	service Service
}

func NewHandler(service Service) *Handler {
	return &Handler{service: service}
}

// GetTitleByID handles GET /entities/titles/{id}
func (h *Handler) GetTitleByID(w http.ResponseWriter, r *http.Request) {
	// Parse title ID from URL
	titleIDStr := chi.URLParam(r, "id")
	titleID, err := uuid.Parse(titleIDStr)
	if err != nil {
		utils.WriteError(w, http.StatusBadRequest, "Invalid title ID")
		return
	}

	// Get title
	title, err := h.service.GetTitleByID(r.Context(), titleID)
	if err != nil {
		h.handleError(w, r, err)
		return
	}

	utils.WriteSuccess(w, http.StatusOK, title)
}

// GetTitleDetailByID handles GET /entities/titles/{id}/detail
func (h *Handler) GetTitleDetailByID(w http.ResponseWriter, r *http.Request) {
	titleIDStr := chi.URLParam(r, "id")
	titleID, err := uuid.Parse(titleIDStr)
	if err != nil {
		utils.WriteError(w, http.StatusBadRequest, "Invalid title ID")
		return
	}

	title, err := h.service.GetTitleDetailByID(r.Context(), titleID)
	if err != nil {
		h.handleError(w, r, err)
		return
	}

	utils.WriteSuccess(w, http.StatusOK, title)
}

// SearchTitles handles GET /entities/titles/search
func (h *Handler) SearchTitles(w http.ResponseWriter, r *http.Request) {
	// Parse query parameters
	query := r.URL.Query().Get("q")
	if query == "" {
		utils.WriteError(w, http.StatusBadRequest, "Missing query parameter 'q'")
		return
	}

	// Optional title type filter
	var titleType *string
	if tt := r.URL.Query().Get("type"); tt != "" {
		titleType = &tt
	}

	// Parse limit (default 50, max 100)
	limit := int32(50)
	if limitStr := r.URL.Query().Get("limit"); limitStr != "" {
		if parsedLimit, err := strconv.ParseInt(limitStr, 10, 32); err == nil {
			limit = int32(parsedLimit)
		}
	}

	// Search titles
	titles, err := h.service.SearchTitles(r.Context(), query, titleType, limit)
	if err != nil {
		h.handleError(w, r, err)
		return
	}

	utils.WriteSuccess(w, http.StatusOK, titles)
}

// CreateTitle handles POST /entities/titles
func (h *Handler) CreateTitle(w http.ResponseWriter, r *http.Request) {
	var body CreateTitleBody
	if err := utils.DecodeJSON(r, &body); err != nil {
		utils.WriteError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	// TODO: Add validation using validator package if available
	// For now, basic validation is done in the service layer

	title, err := h.service.CreateTitle(r.Context(), body)
	if err != nil {
		h.handleError(w, r, err)
		return
	}

	utils.WriteSuccess(w, http.StatusCreated, title)
}

// GetOrCreateByProviderID handles GET /entities/titles/provider/{provider}/{id}
func (h *Handler) GetOrCreateByProviderID(w http.ResponseWriter, r *http.Request) {
	provider := chi.URLParam(r, "provider")
	providerID := chi.URLParam(r, "provider_id")
	titleTypeParam := r.URL.Query().Get("type")
	if titleTypeParam == "" {
		titleTypeParam = r.URL.Query().Get("title_type")
	}

	if provider == "" || providerID == "" {
		utils.WriteError(w, http.StatusBadRequest, "Missing provider or provider ID")
		return
	}

	var titleType *string
	if titleTypeParam != "" {
		titleType = &titleTypeParam
	}

	title, err := h.service.GetOrCreateTitleByProviderID(r.Context(), provider, providerID, titleType)
	if err != nil {
		h.handleError(w, r, err)
		return
	}

	utils.WriteSuccess(w, http.StatusOK, title)
}

// handleError maps domain errors to HTTP responses
func (h *Handler) handleError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, ErrTitleNotFound):
		utils.WriteError(w, http.StatusNotFound, "Title not found")
	case errors.Is(err, ErrInvalidTitleType):
		utils.WriteError(w, http.StatusBadRequest, "Invalid title type. Must be 'anime', 'movie', or 'series'")
	case errors.Is(err, ErrTitleTypeRequired):
		utils.WriteError(w, http.StatusBadRequest, "Title type is required for this provider lookup")
	case errors.Is(err, ErrAmbiguousProviderID):
		utils.WriteError(w, http.StatusBadRequest, "Provider ID is ambiguous without a title type")
	case errors.Is(err, ErrProviderIDNotFound):
		utils.WriteError(w, http.StatusNotFound, "Provider ID not found")
	case errors.Is(err, ErrExternalAPINotImplemented):
		utils.WriteError(w, http.StatusNotImplemented, "External API resolution not implemented yet")
	case errors.Is(err, ErrExternalAPIFailed):
		utils.WriteError(w, http.StatusServiceUnavailable, "External API request failed")
	case errors.Is(err, ErrInsufficientTitleData):
		utils.WriteError(w, http.StatusBadRequest, "Insufficient title data provided")
	default:
		slog.ErrorContext(r.Context(), "Unhandled error in entities handler", "error", err)
		utils.WriteError(w, http.StatusInternalServerError, "Internal server error")
	}
}
