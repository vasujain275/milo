package auth

import (
	"context"

	"github.com/google/uuid"
)

// Context keys for authentication values
type contextKey string

const (
	UserKey    contextKey = "user_id"
	SessionKey contextKey = "session_id"
)

// GetUserID extracts the user ID from context
func GetUserID(ctx context.Context) (uuid.UUID, bool) {
	id, ok := ctx.Value(UserKey).(uuid.UUID)
	return id, ok
}

// GetSessionID extracts the session ID from context
func GetSessionID(ctx context.Context) (uuid.UUID, bool) {
	id, ok := ctx.Value(SessionKey).(uuid.UUID)
	return id, ok
}

// WithUserID adds user ID to context
func WithUserID(ctx context.Context, userID uuid.UUID) context.Context {
	return context.WithValue(ctx, UserKey, userID)
}

// WithSessionID adds session ID to context
func WithSessionID(ctx context.Context, sessionID uuid.UUID) context.Context {
	return context.WithValue(ctx, SessionKey, sessionID)
}
