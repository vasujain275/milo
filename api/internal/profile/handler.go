package profile

import (
	"encoding/json"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/vasujain275/milo/internal/auth"
	"github.com/vasujain275/milo/internal/memory"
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

func (h *Handler) GetMemory(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.GetUserID(r.Context())
	if !ok {
		utils.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	resp, err := h.service.GetMemoryProfile(r.Context(), userID)
	if err != nil {
		slog.ErrorContext(r.Context(), "GetMemory failed", "error", err)
		utils.WriteError(w, http.StatusInternalServerError, "Failed to load memory")
		return
	}
	utils.WriteJSON(w, http.StatusOK, utils.Response{Success: true, Data: resp})
}

func (h *Handler) UpdateMemoryFact(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.GetUserID(r.Context())
	if !ok {
		utils.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	factID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		utils.WriteError(w, http.StatusBadRequest, "invalid fact id")
		return
	}
	var input memory.FactUpdate
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		utils.WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	updated, err := h.service.UpdateMemoryFact(r.Context(), userID, factID, input)
	if err != nil {
		slog.ErrorContext(r.Context(), "UpdateMemoryFact failed", "error", err)
		utils.WriteError(w, http.StatusInternalServerError, "Failed to update memory fact")
		return
	}
	utils.WriteJSON(w, http.StatusOK, utils.Response{Success: true, Data: mapMemoryFact(updated)})
}

func (h *Handler) DeleteMemoryFact(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.GetUserID(r.Context())
	if !ok {
		utils.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	factID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		utils.WriteError(w, http.StatusBadRequest, "invalid fact id")
		return
	}
	var request struct {
		Confirmed bool `json:"confirmed"`
	}
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		utils.WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if !request.Confirmed {
		utils.WriteError(w, http.StatusBadRequest, "confirmed=true is required")
		return
	}
	if err := h.service.DeleteMemoryFact(r.Context(), userID, factID, true); err != nil {
		slog.ErrorContext(r.Context(), "DeleteMemoryFact failed", "error", err)
		utils.WriteError(w, http.StatusInternalServerError, "Failed to delete memory fact")
		return
	}
	utils.WriteJSON(w, http.StatusOK, utils.Response{Success: true})
}

func (h *Handler) ConfirmMemoryProposal(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.GetUserID(r.Context())
	if !ok {
		utils.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	proposalID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		utils.WriteError(w, http.StatusBadRequest, "invalid proposal id")
		return
	}
	fact, err := h.service.ConfirmMemoryProposal(r.Context(), userID, proposalID)
	if err != nil {
		slog.ErrorContext(r.Context(), "ConfirmMemoryProposal failed", "error", err)
		utils.WriteError(w, http.StatusInternalServerError, "Failed to confirm memory proposal")
		return
	}
	utils.WriteJSON(w, http.StatusOK, utils.Response{Success: true, Data: mapMemoryFact(fact)})
}

func (h *Handler) DismissMemoryProposal(w http.ResponseWriter, r *http.Request) {
	userID, ok := auth.GetUserID(r.Context())
	if !ok {
		utils.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	proposalID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		utils.WriteError(w, http.StatusBadRequest, "invalid proposal id")
		return
	}
	if err := h.service.DismissMemoryProposal(r.Context(), userID, proposalID); err != nil {
		slog.ErrorContext(r.Context(), "DismissMemoryProposal failed", "error", err)
		utils.WriteError(w, http.StatusInternalServerError, "Failed to dismiss memory proposal")
		return
	}
	utils.WriteJSON(w, http.StatusOK, utils.Response{Success: true})
}
