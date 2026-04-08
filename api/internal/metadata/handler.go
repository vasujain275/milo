package metadata

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/vasujain275/milo/internal/logging"
)

type Handler struct {
	service *Service
	logger  *logging.Logger
}

func NewHandler(service *Service, logger *logging.Logger) *Handler {
	return &Handler{
		service: service,
		logger:  logger,
	}
}

// GetMetadata handles GET /api/v1/metadata/{provider}/{id}
func (h *Handler) GetMetadata(w http.ResponseWriter, r *http.Request) {
	provider := chi.URLParam(r, "provider")
	id := chi.URLParam(r, "id")

	titleType := r.URL.Query().Get("title_type")

	metadata, err := h.service.GetMetadata(r.Context(), provider, id, titleType)
	if err != nil {
		if errors.Is(err, ErrInvalidProvider) || errors.Is(err, ErrInvalidTitleType) {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		h.logger.Error("Failed to get metadata", "error", err)
		http.Error(w, "Failed to get metadata", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(metadata)
}

// RegisterRoutes registers metadata routes
func (h *Handler) RegisterRoutes(r chi.Router) {
	r.Get("/metadata/{provider}/{id}", h.GetMetadata)
}
