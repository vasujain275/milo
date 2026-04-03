package auth

import (
	"errors"
	"time"
)

// Domain errors
var (
	ErrInvalidGoogleToken = errors.New("invalid or expired Google token")
	ErrEmailNotVerified   = errors.New("Google email not verified")
	ErrUserNotFound       = errors.New("user not found")
	ErrInvalidRefresh     = errors.New("invalid refresh token")
	ErrRefreshExpired     = errors.New("refresh token expired")
	ErrTokenReuse         = errors.New("refresh token reuse detected")
	ErrSessionRevoked     = errors.New("session has been revoked")
	ErrSessionNotFound    = errors.New("session not found")
	ErrInvalidToken       = errors.New("invalid access token")
	ErrTokenExpired       = errors.New("access token expired")
)

// Token durations
const (
	AccessTokenDuration  = 15 * time.Minute
	RefreshTokenDuration = 30 * 24 * time.Hour
	AbsoluteSessionLimit = 90 * 24 * time.Hour
	MaxSessionsPerUser   = 5
)

// GoogleAuthRequest contains the request data for Google authentication
type GoogleAuthRequest struct {
	IDToken    string
	DeviceName string
	DeviceType string
	IPAddress  string
	UserAgent  string
}

// GoogleAuthBody is the HTTP request body for POST /auth/google
type GoogleAuthBody struct {
	IDToken string `json:"id_token" validate:"required"`
}

// RefreshBody is the HTTP request body for POST /auth/refresh
type RefreshBody struct {
	RefreshToken string `json:"refresh_token" validate:"required"`
}

// AuthResponse is returned after successful authentication
type AuthResponse struct {
	AccessToken  string       `json:"access_token"`
	RefreshToken string       `json:"refresh_token"`
	ExpiresIn    int          `json:"expires_in"`
	TokenType    string       `json:"token_type"`
	User         UserResponse `json:"user"`
}

// UserResponse is the user data returned in auth responses
type UserResponse struct {
	ID         string  `json:"id"`
	Email      string  `json:"email"`
	Name       string  `json:"name"`
	PictureURL *string `json:"picture_url,omitempty"`
}

// SessionInfo represents a user session for display
type SessionInfo struct {
	ID         string    `json:"id"`
	DeviceName string    `json:"device_name"`
	DeviceType string    `json:"device_type"`
	IPAddress  string    `json:"ip_address,omitempty"`
	LastUsedAt time.Time `json:"last_used_at"`
	CreatedAt  time.Time `json:"created_at"`
	IsCurrent  bool      `json:"is_current"`
}

// GoogleUser contains verified claims from Google ID token
type GoogleUser struct {
	Sub           string `json:"sub"`
	Email         string `json:"email"`
	EmailVerified bool   `json:"email_verified"`
	Name          string `json:"name"`
	Picture       string `json:"picture"`
	GivenName     string `json:"given_name"`
	FamilyName    string `json:"family_name"`
}
