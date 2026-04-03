package providers

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/vasujain275/milo/internal/adapters/postgres"
	"github.com/vasujain275/milo/internal/crypto"
)

// service implements the Service interface
type service struct {
	repo       postgres.Querier
	encryptor  *crypto.TokenEncryptor
	configs    map[string]ProviderConfig
	httpClient *http.Client
}

// NewService creates a new provider service
func NewService(
	repo postgres.Querier,
	encryptor *crypto.TokenEncryptor,
	configs map[string]ProviderConfig,
) Service {
	return &service{
		repo:      repo,
		encryptor: encryptor,
		configs:   configs,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

// GetAuthURL generates OAuth URL for a provider
func (s *service) GetAuthURL(ctx context.Context, userID uuid.UUID, provider string) (*AuthURLResponse, error) {
	if !ValidProvider(provider) {
		return nil, ErrInvalidProvider
	}

	cfg, ok := s.configs[provider]
	if !ok || cfg.ClientID == "" {
		return nil, ErrMissingConfig
	}

	// Generate cryptographically secure state token
	state, err := generateState()
	if err != nil {
		return nil, fmt.Errorf("generate state: %w", err)
	}

	// Store state for validation on callback
	_, err = s.repo.CreateOAuthState(ctx, postgres.CreateOAuthStateParams{
		UserID:      pgUUID(userID),
		Provider:    provider,
		State:       state,
		RedirectUri: cfg.RedirectURI,
		ExpiresAt:   pgTimestamptz(time.Now().Add(StateExpiration)),
	})
	if err != nil {
		return nil, fmt.Errorf("store oauth state: %w", err)
	}

	// Build auth URL based on provider
	var authURL string
	switch provider {
	case ProviderAniList:
		authURL = buildAniListAuthURL(cfg, state)
	case ProviderTrakt:
		authURL = buildTraktAuthURL(cfg, state)
	default:
		return nil, ErrInvalidProvider
	}

	slog.InfoContext(ctx, "Generated OAuth URL",
		"provider", provider,
		"user_id", userID)

	return &AuthURLResponse{
		AuthURL: authURL,
		State:   state,
	}, nil
}

// HandleCallback processes OAuth callback from provider
func (s *service) HandleCallback(ctx context.Context, userID uuid.UUID, provider, code, state string) (*ProviderConnection, error) {
	if !ValidProvider(provider) {
		return nil, ErrInvalidProvider
	}

	cfg, ok := s.configs[provider]
	if !ok || cfg.ClientID == "" {
		return nil, ErrMissingConfig
	}

	// Validate state (atomic get-and-delete)
	oauthState, err := s.repo.GetAndDeleteOAuthState(ctx, postgres.GetAndDeleteOAuthStateParams{
		UserID:   pgUUID(userID),
		Provider: provider,
		State:    state,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			slog.WarnContext(ctx, "Invalid OAuth state",
				"provider", provider,
				"user_id", userID)
			return nil, ErrInvalidState
		}
		return nil, fmt.Errorf("validate state: %w", err)
	}

	// Check expiration
	if oauthState.ExpiresAt.Time.Before(time.Now()) {
		slog.WarnContext(ctx, "Expired OAuth state",
			"provider", provider,
			"user_id", userID)
		return nil, ErrExpiredState
	}

	// Exchange code for tokens based on provider
	var tokenData *TokenData
	switch provider {
	case ProviderAniList:
		tokenData, err = exchangeAniListCode(ctx, s.httpClient, cfg, code)
	case ProviderTrakt:
		tokenData, err = exchangeTraktCode(ctx, s.httpClient, cfg, code)
	default:
		return nil, ErrInvalidProvider
	}

	if err != nil {
		slog.ErrorContext(ctx, "Token exchange failed",
			"provider", provider,
			"user_id", userID,
			"error", err)
		return nil, fmt.Errorf("%w: %v", ErrTokenExchange, err)
	}

	// Fetch user profile from provider
	var profile *ProviderProfile
	switch provider {
	case ProviderAniList:
		profile, err = fetchAniListProfile(ctx, s.httpClient, tokenData.AccessToken)
	case ProviderTrakt:
		profile, err = fetchTraktProfile(ctx, s.httpClient, cfg, tokenData.AccessToken)
	}

	if err != nil {
		slog.ErrorContext(ctx, "Profile fetch failed",
			"provider", provider,
			"user_id", userID,
			"error", err)
		return nil, fmt.Errorf("%w: %v", ErrProfileFetch, err)
	}

	// Encrypt tokens for storage
	accessEncrypted, nonce, err := s.encryptor.Encrypt(tokenData.AccessToken)
	if err != nil {
		return nil, fmt.Errorf("encrypt access token: %w", err)
	}

	var refreshEncrypted pgtype.Text
	if tokenData.RefreshToken != nil && *tokenData.RefreshToken != "" {
		encrypted, err := s.encryptor.EncryptWithNonce(*tokenData.RefreshToken, nonce)
		if err != nil {
			return nil, fmt.Errorf("encrypt refresh token: %w", err)
		}
		refreshEncrypted = pgtype.Text{String: encrypted, Valid: true}
	}

	// Upsert provider token
	_, err = s.repo.UpsertProviderToken(ctx, postgres.UpsertProviderTokenParams{
		UserID:                pgUUID(userID),
		Provider:              provider,
		ProviderUserID:        profile.ID,
		ProviderUsername:      pgtype.Text{String: profile.Username, Valid: true},
		AccessTokenEncrypted:  accessEncrypted,
		RefreshTokenEncrypted: refreshEncrypted,
		TokenNonce:            nonce,
		ExpiresAt:             pgTimestamptz(tokenData.ExpiresAt),
		Scopes:                cfg.Scopes,
	})
	if err != nil {
		return nil, fmt.Errorf("store provider token: %w", err)
	}

	slog.InfoContext(ctx, "Provider connected",
		"provider", provider,
		"user_id", userID,
		"provider_username", profile.Username)

	return &ProviderConnection{
		Provider:    provider,
		Username:    profile.Username,
		ConnectedAt: time.Now(),
		ExpiresAt:   &tokenData.ExpiresAt,
	}, nil
}

// GetValidToken returns a valid access token, refreshing if needed
func (s *service) GetValidToken(ctx context.Context, userID uuid.UUID, provider string) (string, error) {
	if !ValidProvider(provider) {
		return "", ErrInvalidProvider
	}

	// Get stored token
	token, err := s.repo.GetProviderToken(ctx, postgres.GetProviderTokenParams{
		UserID:   pgUUID(userID),
		Provider: provider,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", ErrProviderNotFound
		}
		return "", fmt.Errorf("get provider token: %w", err)
	}

	// Decrypt access token
	accessToken, err := s.encryptor.Decrypt(token.AccessTokenEncrypted)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrTokenDecrypt, err)
	}

	// Check if token is still valid (with 5 minute buffer)
	if token.ExpiresAt.Time.After(time.Now().Add(5 * time.Minute)) {
		return accessToken, nil
	}

	// Token expired or expiring soon - try to refresh
	if !token.RefreshTokenEncrypted.Valid {
		// No refresh token (AniList) - user must re-authenticate
		return "", ErrProviderNotFound
	}

	// Refresh the token
	if err := s.RefreshToken(ctx, userID, provider); err != nil {
		return "", err
	}

	// Get the new token
	token, err = s.repo.GetProviderToken(ctx, postgres.GetProviderTokenParams{
		UserID:   pgUUID(userID),
		Provider: provider,
	})
	if err != nil {
		return "", fmt.Errorf("get refreshed token: %w", err)
	}

	return s.encryptor.Decrypt(token.AccessTokenEncrypted)
}

// RefreshToken manually refreshes a provider token
func (s *service) RefreshToken(ctx context.Context, userID uuid.UUID, provider string) error {
	if provider != ProviderTrakt {
		// Only Trakt supports refresh tokens
		return ErrTokenRefresh
	}

	cfg, ok := s.configs[provider]
	if !ok || cfg.ClientID == "" {
		return ErrMissingConfig
	}

	// Get stored token
	token, err := s.repo.GetProviderToken(ctx, postgres.GetProviderTokenParams{
		UserID:   pgUUID(userID),
		Provider: provider,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrProviderNotFound
		}
		return fmt.Errorf("get provider token: %w", err)
	}

	if !token.RefreshTokenEncrypted.Valid {
		return ErrTokenRefresh
	}

	// Decrypt refresh token
	refreshToken, err := s.encryptor.Decrypt(token.RefreshTokenEncrypted.String)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrTokenDecrypt, err)
	}

	// Refresh with provider
	tokenData, err := refreshTraktToken(ctx, s.httpClient, cfg, refreshToken)
	if err != nil {
		slog.ErrorContext(ctx, "Token refresh failed",
			"provider", provider,
			"user_id", userID,
			"error", err)
		return fmt.Errorf("%w: %v", ErrTokenRefresh, err)
	}

	// Encrypt new tokens
	accessEncrypted, nonce, err := s.encryptor.Encrypt(tokenData.AccessToken)
	if err != nil {
		return fmt.Errorf("encrypt access token: %w", err)
	}

	var refreshEncrypted pgtype.Text
	if tokenData.RefreshToken != nil && *tokenData.RefreshToken != "" {
		encrypted, err := s.encryptor.EncryptWithNonce(*tokenData.RefreshToken, nonce)
		if err != nil {
			return fmt.Errorf("encrypt refresh token: %w", err)
		}
		refreshEncrypted = pgtype.Text{String: encrypted, Valid: true}
	}

	// Update stored tokens
	err = s.repo.UpdateProviderTokens(ctx, postgres.UpdateProviderTokensParams{
		UserID:                pgUUID(userID),
		Provider:              provider,
		AccessTokenEncrypted:  accessEncrypted,
		RefreshTokenEncrypted: refreshEncrypted,
		TokenNonce:            nonce,
		ExpiresAt:             pgTimestamptz(tokenData.ExpiresAt),
	})
	if err != nil {
		return fmt.Errorf("update provider tokens: %w", err)
	}

	slog.InfoContext(ctx, "Token refreshed",
		"provider", provider,
		"user_id", userID)

	return nil
}

// DisconnectProvider removes a provider connection
func (s *service) DisconnectProvider(ctx context.Context, userID uuid.UUID, provider string) error {
	if !ValidProvider(provider) {
		return ErrInvalidProvider
	}

	err := s.repo.DeleteProviderToken(ctx, postgres.DeleteProviderTokenParams{
		UserID:   pgUUID(userID),
		Provider: provider,
	})
	if err != nil {
		return fmt.Errorf("delete provider token: %w", err)
	}

	slog.InfoContext(ctx, "Provider disconnected",
		"provider", provider,
		"user_id", userID)

	return nil
}

// ListConnections returns all provider connections for a user
func (s *service) ListConnections(ctx context.Context, userID uuid.UUID) ([]ProviderConnection, error) {
	tokens, err := s.repo.GetUserProviders(ctx, pgUUID(userID))
	if err != nil {
		return nil, fmt.Errorf("get user providers: %w", err)
	}

	connections := make([]ProviderConnection, 0, len(tokens))
	for _, token := range tokens {
		var expiresAt *time.Time
		if token.ExpiresAt.Valid {
			t := token.ExpiresAt.Time
			expiresAt = &t
		}

		username := token.ProviderUsername.String
		if !token.ProviderUsername.Valid {
			username = token.ProviderUserID
		}

		connections = append(connections, ProviderConnection{
			Provider:    token.Provider,
			Username:    username,
			ConnectedAt: token.CreatedAt.Time,
			ExpiresAt:   expiresAt,
		})
	}

	return connections, nil
}

// Helper functions

func generateState() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func pgUUID(id uuid.UUID) pgtype.UUID {
	return pgtype.UUID{Bytes: id, Valid: true}
}

func pgTimestamptz(t time.Time) pgtype.Timestamptz {
	return pgtype.Timestamptz{Time: t, Valid: true}
}
