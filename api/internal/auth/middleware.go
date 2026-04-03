package auth

import (
	"context"
	"net/http"
	"net/netip"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/vasujain275/milo/internal/adapters/postgres"
	"github.com/vasujain275/milo/internal/utils"
)

// Middleware provides authentication middleware
type Middleware struct {
	jwtManager *JWTManager
	repo       postgres.Querier
}

// NewMiddleware creates a new authentication middleware
func NewMiddleware(jwtManager *JWTManager, repo postgres.Querier) *Middleware {
	return &Middleware{
		jwtManager: jwtManager,
		repo:       repo,
	}
}

// RequireAuth is a middleware that requires a valid JWT token
func (m *Middleware) RequireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tokenString := extractBearerToken(r)
		if tokenString == "" {
			utils.WriteError(w, http.StatusUnauthorized, "Authorization header required")
			return
		}

		// Validate JWT
		claims, err := m.jwtManager.ValidateAccessToken(tokenString)
		if err != nil {
			utils.WriteError(w, http.StatusUnauthorized, "Invalid or expired token")
			return
		}

		// Parse user ID from claims.Subject
		userID, err := uuid.Parse(claims.Subject)
		if err != nil {
			utils.WriteError(w, http.StatusUnauthorized, "Invalid or expired token")
			return
		}

		// Parse session ID from claims.SessionID
		sessionID, err := uuid.Parse(claims.SessionID)
		if err != nil {
			utils.WriteError(w, http.StatusUnauthorized, "Invalid or expired token")
			return
		}

		// Verify session is still active
		_, err = m.repo.GetActiveSession(r.Context(), pgUUID(sessionID))
		if err != nil {
			utils.WriteError(w, http.StatusUnauthorized, "Session revoked")
			return
		}

		// Update session last_used_at in background
		go m.updateSessionLastUsed(sessionID, r)

		// Add userID and sessionID to context
		ctx := WithUserID(r.Context(), userID)
		ctx = WithSessionID(ctx, sessionID)

		// Call next handler
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// OptionalAuth is a middleware that optionally validates a JWT token
// If no token is present or token is invalid, it still calls next without adding context values
func (m *Middleware) OptionalAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tokenString := extractBearerToken(r)
		if tokenString == "" {
			// No token present, just continue without auth context
			next.ServeHTTP(w, r)
			return
		}

		// Validate JWT
		claims, err := m.jwtManager.ValidateAccessToken(tokenString)
		if err != nil {
			// Invalid token, just continue without auth context
			next.ServeHTTP(w, r)
			return
		}

		// Parse user ID from claims.Subject
		userID, err := uuid.Parse(claims.Subject)
		if err != nil {
			// Invalid user ID, just continue without auth context
			next.ServeHTTP(w, r)
			return
		}

		// Parse session ID from claims.SessionID
		sessionID, err := uuid.Parse(claims.SessionID)
		if err != nil {
			// Invalid session ID, just continue without auth context
			next.ServeHTTP(w, r)
			return
		}

		// Verify session is still active
		_, err = m.repo.GetActiveSession(r.Context(), pgUUID(sessionID))
		if err != nil {
			// Session not active, just continue without auth context
			next.ServeHTTP(w, r)
			return
		}

		// Update session last_used_at in background
		go m.updateSessionLastUsed(sessionID, r)

		// Add userID and sessionID to context
		ctx := WithUserID(r.Context(), userID)
		ctx = WithSessionID(ctx, sessionID)

		// Call next handler
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// Helper functions

// extractBearerToken extracts the Bearer token from the Authorization header
func extractBearerToken(r *http.Request) string {
	auth := r.Header.Get("Authorization")
	if auth == "" {
		return ""
	}
	parts := strings.SplitN(auth, " ", 2)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
		return ""
	}
	return parts[1]
}

// updateSessionLastUsed updates the session's last_used_at timestamp in the background
func (m *Middleware) updateSessionLastUsed(sessionID uuid.UUID, r *http.Request) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	// Extract IP address from request
	var ipAddr *netip.Addr
	if ipStr := extractIPFromRequest(r); ipStr != "" {
		if addr, err := netip.ParseAddr(ipStr); err == nil {
			ipAddr = &addr
		}
	}

	_ = m.repo.UpdateSessionLastUsed(ctx, postgres.UpdateSessionLastUsedParams{
		ID:        pgUUID(sessionID),
		IpAddress: ipAddr,
	})
}

// extractIPFromRequest extracts the IP address from the request
func extractIPFromRequest(r *http.Request) string {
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
