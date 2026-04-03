package auth

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/vasujain275/milo/internal/utils"
)

// Service defines the authentication service interface
type Service interface {
	GoogleAuth(ctx context.Context, req GoogleAuthRequest) (*AuthResponse, error)
	RefreshTokens(ctx context.Context, refreshToken string) (*AuthResponse, error)
	Logout(ctx context.Context, userID, sessionID uuid.UUID) error
	LogoutAllDevices(ctx context.Context, userID uuid.UUID) error
	GetSessions(ctx context.Context, userID uuid.UUID, currentSessionID uuid.UUID) ([]SessionInfo, error)
	RevokeSession(ctx context.Context, userID, sessionID uuid.UUID) error
}

type Handler struct {
	service Service
}

func NewHandler(service Service) *Handler {
	return &Handler{service: service}
}

// GoogleAuth handles POST /auth/google - PUBLIC
func (h *Handler) GoogleAuth(w http.ResponseWriter, r *http.Request) {
	var body GoogleAuthBody
	if err := utils.DecodeJSON(r, &body); err != nil {
		utils.WriteError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	// Extract device info from headers
	deviceName := r.Header.Get("X-Device-Name")
	if deviceName == "" {
		deviceName = "Unknown Device"
	}

	deviceType := r.Header.Get("X-Device-Type")
	deviceType = normalizeDeviceType(deviceType)

	// Extract IP address
	ipAddress := extractIP(r)

	// User agent
	userAgent := r.Header.Get("User-Agent")

	req := GoogleAuthRequest{
		IDToken:    body.IDToken,
		DeviceName: deviceName,
		DeviceType: deviceType,
		IPAddress:  ipAddress,
		UserAgent:  userAgent,
	}

	resp, err := h.service.GoogleAuth(r.Context(), req)
	if err != nil {
		switch {
		case errors.Is(err, ErrInvalidGoogleToken):
			utils.WriteError(w, http.StatusUnauthorized, "Invalid Google token")
		case errors.Is(err, ErrEmailNotVerified):
			utils.WriteError(w, http.StatusBadRequest, "Email not verified")
		default:
			slog.Error("GoogleAuth failed", "error", err)
			utils.WriteError(w, http.StatusInternalServerError, "Authentication failed")
		}
		return
	}

	utils.WriteSuccess(w, http.StatusOK, resp)
}

// Refresh handles POST /auth/refresh - PUBLIC
func (h *Handler) Refresh(w http.ResponseWriter, r *http.Request) {
	var body RefreshBody
	if err := utils.DecodeJSON(r, &body); err != nil {
		utils.WriteError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	resp, err := h.service.RefreshTokens(r.Context(), body.RefreshToken)
	if err != nil {
		switch {
		case errors.Is(err, ErrTokenReuse):
			slog.Warn("Token reuse detected", "error", err)
			utils.WriteError(w, http.StatusUnauthorized, "Security violation: token reuse detected. All sessions have been revoked.")
		case errors.Is(err, ErrInvalidRefresh):
			utils.WriteError(w, http.StatusUnauthorized, "Invalid refresh token")
		case errors.Is(err, ErrRefreshExpired):
			utils.WriteError(w, http.StatusUnauthorized, "Refresh token expired")
		case errors.Is(err, ErrSessionRevoked):
			utils.WriteError(w, http.StatusUnauthorized, "Session has been revoked")
		default:
			slog.Error("RefreshTokens failed", "error", err)
			utils.WriteError(w, http.StatusInternalServerError, "Token refresh failed")
		}
		return
	}

	utils.WriteSuccess(w, http.StatusOK, resp)
}

// Logout handles POST /auth/logout - PROTECTED
func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {
	userID, ok := GetUserID(r.Context())
	if !ok {
		utils.WriteError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}

	sessionID, ok := GetSessionID(r.Context())
	if !ok {
		utils.WriteError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}

	if err := h.service.Logout(r.Context(), userID, sessionID); err != nil {
		slog.Error("Logout failed", "error", err, "userID", userID, "sessionID", sessionID)
		utils.WriteError(w, http.StatusInternalServerError, "Logout failed")
		return
	}

	utils.WriteSuccess(w, http.StatusOK, map[string]bool{"logged_out": true})
}

// LogoutAll handles POST /auth/logout-all - PROTECTED
func (h *Handler) LogoutAll(w http.ResponseWriter, r *http.Request) {
	userID, ok := GetUserID(r.Context())
	if !ok {
		utils.WriteError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}

	if err := h.service.LogoutAllDevices(r.Context(), userID); err != nil {
		slog.Error("LogoutAllDevices failed", "error", err, "userID", userID)
		utils.WriteError(w, http.StatusInternalServerError, "Logout failed")
		return
	}

	utils.WriteSuccess(w, http.StatusOK, map[string]bool{"logged_out": true})
}

// GetSessions handles GET /auth/sessions - PROTECTED
func (h *Handler) GetSessions(w http.ResponseWriter, r *http.Request) {
	userID, ok := GetUserID(r.Context())
	if !ok {
		utils.WriteError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}

	sessionID, ok := GetSessionID(r.Context())
	if !ok {
		utils.WriteError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}

	sessions, err := h.service.GetSessions(r.Context(), userID, sessionID)
	if err != nil {
		slog.Error("GetSessions failed", "error", err, "userID", userID)
		utils.WriteError(w, http.StatusInternalServerError, "Failed to retrieve sessions")
		return
	}

	utils.WriteSuccess(w, http.StatusOK, sessions)
}

// RevokeSession handles POST /auth/sessions/{id}/revoke - PROTECTED
func (h *Handler) RevokeSession(w http.ResponseWriter, r *http.Request) {
	userID, ok := GetUserID(r.Context())
	if !ok {
		utils.WriteError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}

	sessionIDStr := chi.URLParam(r, "id")
	sessionID, err := uuid.Parse(sessionIDStr)
	if err != nil {
		utils.WriteError(w, http.StatusBadRequest, "Invalid session ID")
		return
	}

	err = h.service.RevokeSession(r.Context(), userID, sessionID)
	if err != nil {
		if errors.Is(err, ErrSessionNotFound) {
			utils.WriteError(w, http.StatusNotFound, "Session not found")
			return
		}
		slog.Error("RevokeSession failed", "error", err, "userID", userID, "sessionID", sessionID)
		utils.WriteError(w, http.StatusInternalServerError, "Failed to revoke session")
		return
	}

	utils.WriteSuccess(w, http.StatusOK, map[string]bool{"revoked": true})
}

// Helper functions

func normalizeDeviceType(dt string) string {
	dt = strings.ToLower(dt)
	switch dt {
	case "android", "ios":
		return dt
	default:
		return "unknown"
	}
}

func extractIP(r *http.Request) string {
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		parts := strings.Split(xff, ",")
		return strings.TrimSpace(parts[0])
	}
	ip := r.RemoteAddr
	if idx := strings.LastIndex(ip, ":"); idx != -1 {
		ip = ip[:idx]
	}
	return ip
}
