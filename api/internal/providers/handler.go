package providers

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/vasujain275/milo/internal/auth"
	"github.com/vasujain275/milo/internal/utils"
)

// Handler handles provider OAuth HTTP requests
type Handler struct {
	service Service
}

// NewHandler creates a new provider handler
func NewHandler(service Service) *Handler {
	return &Handler{service: service}
}

// GetAuthURL handles GET /providers/{provider}/auth
func (h *Handler) GetAuthURL(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	provider := chi.URLParam(r, "provider")

	userID, ok := auth.GetUserID(ctx)
	if !ok {
		utils.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	result, err := h.service.GetAuthURL(ctx, userID, provider)
	if err != nil {
		switch {
		case errors.Is(err, ErrInvalidProvider):
			utils.WriteError(w, http.StatusBadRequest, "Invalid provider")
		case errors.Is(err, ErrMissingConfig):
			utils.WriteError(w, http.StatusServiceUnavailable, "Provider not configured")
		default:
			slog.ErrorContext(ctx, "GetAuthURL failed", "error", err)
			utils.WriteError(w, http.StatusInternalServerError, "Failed to generate auth URL")
		}
		return
	}

	utils.WriteJSON(w, http.StatusOK, utils.Response{
		Success: true,
		Data:    result,
	})
}

// Callback handles POST /providers/{provider}/callback
func (h *Handler) Callback(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	provider := chi.URLParam(r, "provider")

	userID, ok := auth.GetUserID(ctx)
	if !ok {
		utils.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	var req CallbackRequest
	if err := utils.DecodeJSON(r, &req); err != nil {
		utils.WriteError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	if req.Code == "" || req.State == "" {
		utils.WriteError(w, http.StatusBadRequest, "Code and state are required")
		return
	}

	result, err := h.service.HandleCallback(ctx, userID, provider, req.Code, req.State)
	if err != nil {
		switch {
		case errors.Is(err, ErrInvalidProvider):
			utils.WriteError(w, http.StatusBadRequest, "Invalid provider")
		case errors.Is(err, ErrMissingConfig):
			utils.WriteError(w, http.StatusServiceUnavailable, "Provider not configured")
		case errors.Is(err, ErrInvalidState):
			utils.WriteError(w, http.StatusBadRequest, "Invalid OAuth state")
		case errors.Is(err, ErrExpiredState):
			utils.WriteError(w, http.StatusBadRequest, "OAuth state expired")
		case errors.Is(err, ErrTokenExchange):
			utils.WriteError(w, http.StatusBadGateway, "Failed to exchange authorization code")
		case errors.Is(err, ErrProfileFetch):
			utils.WriteError(w, http.StatusBadGateway, "Failed to fetch provider profile")
		default:
			slog.ErrorContext(ctx, "Callback failed", "error", err)
			utils.WriteError(w, http.StatusInternalServerError, "Failed to complete OAuth")
		}
		return
	}

	utils.WriteJSON(w, http.StatusOK, utils.Response{
		Success: true,
		Data:    result,
	})
}

// ListConnections handles GET /providers
func (h *Handler) ListConnections(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	userID, ok := auth.GetUserID(ctx)
	if !ok {
		utils.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	connections, err := h.service.ListConnections(ctx, userID)
	if err != nil {
		slog.ErrorContext(ctx, "ListConnections failed", "error", err)
		utils.WriteError(w, http.StatusInternalServerError, "Failed to list connections")
		return
	}

	utils.WriteJSON(w, http.StatusOK, utils.Response{
		Success: true,
		Data:    connections,
	})
}

// Disconnect handles DELETE /providers/{provider}
func (h *Handler) Disconnect(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	provider := chi.URLParam(r, "provider")

	userID, ok := auth.GetUserID(ctx)
	if !ok {
		utils.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	err := h.service.DisconnectProvider(ctx, userID, provider)
	if err != nil {
		switch {
		case errors.Is(err, ErrInvalidProvider):
			utils.WriteError(w, http.StatusBadRequest, "Invalid provider")
		default:
			slog.ErrorContext(ctx, "Disconnect failed", "error", err)
			utils.WriteError(w, http.StatusInternalServerError, "Failed to disconnect provider")
		}
		return
	}

	utils.WriteJSON(w, http.StatusOK, utils.Response{
		Success: true,
		Data: map[string]bool{
			"disconnected": true,
		},
	})
}

// GetToken handles GET /providers/{provider}/token (internal use)
func (h *Handler) GetToken(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	provider := chi.URLParam(r, "provider")

	userID, ok := auth.GetUserID(ctx)
	if !ok {
		utils.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	token, err := h.service.GetValidToken(ctx, userID, provider)
	if err != nil {
		switch {
		case errors.Is(err, ErrInvalidProvider):
			utils.WriteError(w, http.StatusBadRequest, "Invalid provider")
		case errors.Is(err, ErrProviderNotFound):
			utils.WriteError(w, http.StatusNotFound, "Provider not connected")
		case errors.Is(err, ErrTokenRefresh):
			utils.WriteError(w, http.StatusUnauthorized, "Token expired, please reconnect")
		default:
			slog.ErrorContext(ctx, "GetToken failed", "error", err)
			utils.WriteError(w, http.StatusInternalServerError, "Failed to get token")
		}
		return
	}

	utils.WriteJSON(w, http.StatusOK, utils.Response{
		Success: true,
		Data: map[string]string{
			"access_token": token,
		},
	})
}

// RefreshToken handles POST /providers/{provider}/refresh
func (h *Handler) RefreshToken(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	provider := chi.URLParam(r, "provider")

	userID, ok := auth.GetUserID(ctx)
	if !ok {
		utils.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	err := h.service.RefreshToken(ctx, userID, provider)
	if err != nil {
		switch {
		case errors.Is(err, ErrInvalidProvider):
			utils.WriteError(w, http.StatusBadRequest, "Invalid provider")
		case errors.Is(err, ErrProviderNotFound):
			utils.WriteError(w, http.StatusNotFound, "Provider not connected")
		case errors.Is(err, ErrTokenRefresh):
			utils.WriteError(w, http.StatusBadRequest, "Provider does not support token refresh")
		default:
			slog.ErrorContext(ctx, "RefreshToken failed", "error", err)
			utils.WriteError(w, http.StatusInternalServerError, "Failed to refresh token")
		}
		return
	}

	utils.WriteJSON(w, http.StatusOK, utils.Response{
		Success: true,
		Data: map[string]bool{
			"refreshed": true,
		},
	})
}

// Unused but required for compilation
var _ uuid.UUID
