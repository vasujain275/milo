package profile

import (
	"log/slog"
	"net/http"

	"github.com/vasujain275/milo/internal/auth"
	"github.com/vasujain275/milo/internal/utils"
)

type Handler struct{ service *Service }

func NewHandler(service *Service) *Handler { return &Handler{service: service} }

func (h *Handler) GetProfile(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.GetUserID(r.Context())
	if !ok {
		utils.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	resp, err := h.service.GetProfile(r.Context(), userID)
	if err != nil {
		slog.ErrorContext(r.Context(), "GetProfile failed", "error", err)
		utils.WriteError(w, http.StatusInternalServerError, "Failed to load profile")
		return
	}
	utils.WriteJSON(w, http.StatusOK, utils.Response{Success: true, Data: resp})
}
