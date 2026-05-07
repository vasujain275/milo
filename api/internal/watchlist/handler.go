package watchlist

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/vasujain275/milo/internal/auth"
	"github.com/vasujain275/milo/internal/utils"
)

// Handler handles watchlist HTTP requests.
type Handler struct {
	service Service
}

// NewHandler creates a new watchlist handler.
func NewHandler(service Service) *Handler {
	return &Handler{service: service}
}

// GetWatchlist handles GET /api/v1/watchlist.
func (h *Handler) GetWatchlist(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	userID, ok := auth.GetUserID(ctx)
	if !ok {
		utils.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	items, err := h.service.GetWatchlist(ctx, userID)
	if err != nil {
		h.handleError(w, err)
		return
	}

	utils.WriteSuccess(w, http.StatusOK, items)
}

// RemoveWatchlistItem handles DELETE /api/v1/watchlist/{titleId}.
func (h *Handler) RemoveWatchlistItem(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	userID, ok := auth.GetUserID(ctx)
	if !ok {
		utils.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	titleIDStr := chi.URLParam(r, "titleId")
	titleID, err := uuid.Parse(titleIDStr)
	if err != nil {
		utils.WriteError(w, http.StatusBadRequest, "Invalid title ID")
		return
	}

	if err := h.service.RemoveFromWatchlist(ctx, userID, titleID); err != nil {
		h.handleError(w, err)
		return
	}

	utils.WriteSuccess(w, http.StatusOK, map[string]bool{"deleted": true})
}

func (h *Handler) handleError(w http.ResponseWriter, err error) {
	utils.WriteError(w, http.StatusInternalServerError, "Internal server error")
}
