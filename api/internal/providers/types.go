package providers

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
)

// Supported providers
const (
	ProviderAniList = "anilist"
	ProviderTrakt   = "trakt"
)

// OAuth state expiration
const StateExpiration = 10 * time.Minute

// Domain errors
var (
	ErrInvalidProvider  = errors.New("invalid provider")
	ErrInvalidState     = errors.New("invalid oauth state")
	ErrExpiredState     = errors.New("oauth state expired")
	ErrProviderNotFound = errors.New("provider connection not found")
	ErrTokenExchange    = errors.New("failed to exchange authorization code")
	ErrProfileFetch     = errors.New("failed to fetch user profile")
	ErrTokenRefresh     = errors.New("failed to refresh token")
	ErrTokenDecrypt     = errors.New("failed to decrypt token")
	ErrMissingConfig    = errors.New("missing provider configuration")
)

// ProviderConfig holds OAuth configuration for a provider
type ProviderConfig struct {
	ClientID     string
	ClientSecret string
	AuthURL      string
	TokenURL     string
	RedirectURI  string
	Scopes       []string
}

// AuthURLResponse returned when requesting OAuth URL
type AuthURLResponse struct {
	AuthURL string `json:"auth_url"`
	State   string `json:"state"`
}

// CallbackRequest from mobile app after OAuth
type CallbackRequest struct {
	Code  string `json:"code" validate:"required"`
	State string `json:"state" validate:"required"`
}

// ProviderConnection represents a connected provider account
type ProviderConnection struct {
	Provider    string     `json:"provider"`
	Username    string     `json:"username"`
	ConnectedAt time.Time  `json:"connected_at"`
	ExpiresAt   *time.Time `json:"expires_at,omitempty"`
}

// ProviderProfile contains user info from a provider
type ProviderProfile struct {
	ID       string
	Username string
	Avatar   string
}

// TokenData holds OAuth tokens from a provider
type TokenData struct {
	AccessToken  string
	RefreshToken *string
	ExpiresAt    time.Time
}

// Service defines the provider OAuth interface
type Service interface {
	// GetAuthURL generates OAuth URL for a provider
	GetAuthURL(ctx context.Context, userID uuid.UUID, provider string) (*AuthURLResponse, error)

	// HandleCallback processes OAuth callback
	HandleCallback(ctx context.Context, userID uuid.UUID, provider, code, state string) (*ProviderConnection, error)

	// GetValidToken returns a valid access token, refreshing if needed
	GetValidToken(ctx context.Context, userID uuid.UUID, provider string) (string, error)

	// RefreshToken manually refreshes a provider token
	RefreshToken(ctx context.Context, userID uuid.UUID, provider string) error

	// DisconnectProvider removes a provider connection
	DisconnectProvider(ctx context.Context, userID uuid.UUID, provider string) error

	// ListConnections returns all provider connections for a user
	ListConnections(ctx context.Context, userID uuid.UUID) ([]ProviderConnection, error)
}

// ValidProvider checks if a provider name is supported
func ValidProvider(provider string) bool {
	return provider == ProviderAniList || provider == ProviderTrakt
}
