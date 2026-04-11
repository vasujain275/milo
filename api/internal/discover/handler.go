package discover

import (
	"errors"
	"net/http"

	"github.com/vasujain275/milo/internal/auth"
	"github.com/vasujain275/milo/internal/utils"
)

type Handler struct {
	service *Service
}

func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

func (h *Handler) GetDiscover(w http.ResponseWriter, r *http.Request) {
	if _, ok := auth.GetUserID(r.Context()); !ok {
		utils.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	feed, err := h.service.GetFeed(r.Context())
	if err != nil {
		utils.WriteError(w, http.StatusInternalServerError, "Failed to load discover feed")
		return
	}

	utils.WriteSuccess(w, http.StatusOK, feed)
}

func (h *Handler) RefreshDiscover(w http.ResponseWriter, r *http.Request) {
	if _, ok := auth.GetUserID(r.Context()); !ok {
		utils.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	feed, err := h.service.RefreshFeed(r.Context())
	if err != nil {
		utils.WriteError(w, http.StatusInternalServerError, "Failed to refresh discover feed")
		return
	}

	utils.WriteSuccess(w, http.StatusOK, feed)
}

func (h *Handler) PostAction(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	userID, ok := auth.GetUserID(ctx)
	if !ok {
		utils.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	var body ActionRequest
	if err := utils.DecodeJSON(r, &body); err != nil {
		utils.WriteError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	result, err := h.service.RecordAction(ctx, userID, body)
	if err != nil {
		switch {
		case errors.Is(err, errInvalidActionRequest):
			utils.WriteError(w, http.StatusBadRequest, err.Error())
		default:
			utils.WriteError(w, http.StatusInternalServerError, "Failed to persist discover action")
		}
		return
	}

	utils.WriteSuccess(w, http.StatusCreated, result)
}
