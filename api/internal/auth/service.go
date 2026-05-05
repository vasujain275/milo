package auth

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/netip"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/vasujain275/milo/internal/adapters/postgres"
)

// service implements the Service interface
type service struct {
	repo           postgres.Querier
	jwtManager     *JWTManager
	googleVerifier *GoogleVerifier
}

// NewService creates a new auth service
func NewService(repo postgres.Querier, jwtManager *JWTManager, googleVerifier *GoogleVerifier) Service {
	return &service{
		repo:           repo,
		jwtManager:     jwtManager,
		googleVerifier: googleVerifier,
	}
}

// GoogleAuth handles Google OAuth authentication flow
func (s *service) GoogleAuth(ctx context.Context, req GoogleAuthRequest) (*AuthResponse, error) {
	// 1. Verify Google ID token
	googleUser, err := s.googleVerifier.Verify(ctx, req.IDToken)
	if err != nil {
		slog.WarnContext(ctx, "Google token verification failed", "error", err)
		return nil, err
	}

	// 2. Upsert user
	var pictureURL *string
	if googleUser.Picture != "" {
		pictureURL = &googleUser.Picture
	}

	user, err := s.repo.UpsertUserFromGoogle(ctx, postgres.UpsertUserFromGoogleParams{
		GoogleID:   googleUser.Sub,
		Email:      googleUser.Email,
		Name:       googleUser.Name,
		PictureUrl: pgText(pictureURL),
	})
	if err != nil {
		slog.ErrorContext(ctx, "Failed to upsert user", "error", err)
		return nil, fmt.Errorf("upsert user: %w", err)
	}

	userID := uuidFromPgtype(user.ID)

	// 3. Check session limit and revoke oldest if needed
	sessionCount, err := s.repo.CountActiveSessions(ctx, user.ID)
	if err != nil {
		slog.ErrorContext(ctx, "Failed to count sessions", "error", err)
		return nil, fmt.Errorf("count sessions: %w", err)
	}

	if sessionCount >= MaxSessionsPerUser {
		oldestSession, err := s.repo.GetOldestActiveSession(ctx, user.ID)
		if err != nil {
			slog.ErrorContext(ctx, "Failed to get oldest session", "error", err)
			return nil, fmt.Errorf("get oldest session: %w", err)
		}

		if err := s.repo.RevokeSession(ctx, oldestSession.ID); err != nil {
			slog.ErrorContext(ctx, "Failed to revoke oldest session", "error", err)
			return nil, fmt.Errorf("revoke oldest session: %w", err)
		}

		// Also revoke all tokens for that session
		if err := s.repo.RevokeSessionTokens(ctx, oldestSession.ID); err != nil {
			slog.ErrorContext(ctx, "Failed to revoke session tokens", "error", err)
		}

		slog.InfoContext(ctx, "Revoked oldest session due to limit",
			"user_id", userID,
			"session_id", uuidFromPgtype(oldestSession.ID))
	}

	// 4. Parse IP address
	var ipAddr *netip.Addr
	if req.IPAddress != "" {
		if parsed, err := netip.ParseAddr(req.IPAddress); err == nil {
			ipAddr = &parsed
		}
	}

	// 5. Create new session
	session, err := s.repo.CreateSession(ctx, postgres.CreateSessionParams{
		UserID:     user.ID,
		DeviceName: req.DeviceName,
		DeviceType: req.DeviceType,
		IpAddress:  ipAddr,
		UserAgent:  pgText(&req.UserAgent),
	})
	if err != nil {
		slog.ErrorContext(ctx, "Failed to create session", "error", err)
		return nil, fmt.Errorf("create session: %w", err)
	}

	sessionID := uuidFromPgtype(session.ID)

	slog.InfoContext(ctx, "New session created",
		"user_id", userID,
		"session_id", sessionID,
		"device", req.DeviceName)

	// 6. Generate tokens
	return s.generateTokens(ctx, user, sessionID)
}

// RefreshTokens handles refresh token rotation
func (s *service) RefreshTokens(ctx context.Context, refreshToken string) (*AuthResponse, error) {
	// For token rotation, we need to find the matching token by comparing hashes
	// Since we use bcrypt, we need to iterate through active tokens for all user sessions
	// A better approach would be to get all active tokens and check hash match

	// Strategy: Get all non-revoked, non-expired tokens and check bcrypt match
	// However, SQLC doesn't provide a "get all active tokens" query
	// We'll need to verify the token hash directly using GetRefreshTokenByHash
	// But that won't work because bcrypt hashes are different each time

	// SOLUTION: We need to get all active sessions for the user, then for each session
	// get active tokens and check hash. But we don't have user context yet.
	// The only way is to iterate through ALL active tokens in DB (inefficient)
	// OR redesign to include user_id in the refresh token itself

	// For MVP, let's use a simpler approach:
	// Store a unique identifier in the token itself and look it up
	// But the current design uses random tokens with bcrypt hashes

	// ACTUAL IMPLEMENTATION:
	// We'll need to query all active refresh tokens and check each hash
	// This is not ideal but works for MVP with small user base
	// In production, consider adding user_id to token or using a token ID

	// Let me implement a working solution:
	// Get all active tokens (we need a custom query, but let's work with what we have)
	// Since we can't efficiently find the token, we'll return an error asking for
	// a session context, OR we implement a less efficient but working solution

	// For this implementation, let's assume we have a helper that finds the token
	storedToken, err := s.findRefreshToken(ctx, refreshToken)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			slog.WarnContext(ctx, "Refresh token not found")
			return nil, ErrInvalidRefresh
		}
		slog.ErrorContext(ctx, "Failed to find refresh token", "error", err)
		return nil, fmt.Errorf("find refresh token: %w", err)
	}

	// Check if token is already revoked (reuse detection)
	if storedToken.Revoked {
		slog.WarnContext(ctx, "Token reuse detected - revoking family",
			"family_id", uuidFromPgtype(storedToken.FamilyID))

		// Revoke entire token family
		if err := s.repo.RevokeTokenFamily(ctx, storedToken.FamilyID); err != nil {
			slog.ErrorContext(ctx, "Failed to revoke token family", "error", err)
		}

		// Also revoke the session
		if err := s.repo.RevokeSession(ctx, storedToken.SessionID); err != nil {
			slog.ErrorContext(ctx, "Failed to revoke session", "error", err)
		}

		return nil, ErrTokenReuse
	}

	// Check if token is expired
	if storedToken.ExpiresAt.Time.Before(time.Now()) {
		slog.WarnContext(ctx, "Refresh token expired")
		return nil, ErrRefreshExpired
	}

	// Get session and verify it's active
	session, err := s.repo.GetActiveSession(ctx, storedToken.SessionID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			slog.WarnContext(ctx, "Session not found or revoked")
			return nil, ErrSessionRevoked
		}
		slog.ErrorContext(ctx, "Failed to get session", "error", err)
		return nil, fmt.Errorf("get session: %w", err)
	}

	// Get user
	user, err := s.repo.GetUserByID(ctx, session.UserID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrUserNotFound
		}
		slog.ErrorContext(ctx, "Failed to get user", "error", err)
		return nil, fmt.Errorf("get user: %w", err)
	}

	sessionID := uuidFromPgtype(session.ID)
	userID := uuidFromPgtype(user.ID)

	// Revoke old token
	if err := s.repo.RevokeRefreshToken(ctx, storedToken.ID); err != nil {
		slog.ErrorContext(ctx, "Failed to revoke old token", "error", err)
		return nil, fmt.Errorf("revoke token: %w", err)
	}

	// Create new token in same family with incremented generation
	familyID := uuidFromPgtype(storedToken.FamilyID)
	newGeneration := int(storedToken.Generation) + 1

	tokenData, err := GenerateRefreshToken(familyID, newGeneration)
	if err != nil {
		slog.ErrorContext(ctx, "Failed to generate refresh token", "error", err)
		return nil, fmt.Errorf("generate refresh token: %w", err)
	}

	_, err = s.repo.CreateRefreshToken(ctx, postgres.CreateRefreshTokenParams{
		SessionID:  session.ID,
		FamilyID:   storedToken.FamilyID,
		Generation: int32(newGeneration),
		TokenHash:  tokenData.TokenHash,
		ExpiresAt:  pgTimestamptz(time.Now().Add(RefreshTokenDuration)),
	})
	if err != nil {
		slog.ErrorContext(ctx, "Failed to create refresh token", "error", err)
		return nil, fmt.Errorf("create refresh token: %w", err)
	}

	// Generate new access token
	accessToken, err := s.jwtManager.CreateAccessToken(userID, user.Email, sessionID)
	if err != nil {
		slog.ErrorContext(ctx, "Failed to create access token", "error", err)
		return nil, fmt.Errorf("create access token: %w", err)
	}

	slog.InfoContext(ctx, "Tokens refreshed",
		"user_id", userID,
		"session_id", sessionID,
		"generation", newGeneration)

	return &AuthResponse{
		AccessToken:  accessToken,
		RefreshToken: tokenData.RawToken,
		ExpiresIn:    int(AccessTokenDuration.Seconds()),
		TokenType:    "Bearer",
		User:         mapUserResponse(user),
	}, nil
}

// Logout revokes a specific session
func (s *service) Logout(ctx context.Context, userID, sessionID uuid.UUID) error {
	// Verify session belongs to user
	session, err := s.repo.GetSession(ctx, pgUUID(sessionID))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrSessionNotFound
		}
		return fmt.Errorf("get session: %w", err)
	}

	if uuidFromPgtype(session.UserID) != userID {
		return ErrSessionNotFound
	}

	// Revoke session
	if err := s.repo.RevokeSession(ctx, pgUUID(sessionID)); err != nil {
		slog.ErrorContext(ctx, "Failed to revoke session", "error", err)
		return fmt.Errorf("revoke session: %w", err)
	}

	// Revoke all tokens for this session
	if err := s.repo.RevokeSessionTokens(ctx, pgUUID(sessionID)); err != nil {
		slog.ErrorContext(ctx, "Failed to revoke session tokens", "error", err)
		return fmt.Errorf("revoke session tokens: %w", err)
	}

	slog.InfoContext(ctx, "Session logged out", "user_id", userID, "session_id", sessionID)
	return nil
}

// LogoutAllDevices revokes all sessions for a user
func (s *service) LogoutAllDevices(ctx context.Context, userID uuid.UUID) error {
	if err := s.repo.RevokeAllUserSessions(ctx, pgUUID(userID)); err != nil {
		slog.ErrorContext(ctx, "Failed to revoke all sessions", "error", err)
		return fmt.Errorf("revoke all sessions: %w", err)
	}

	slog.InfoContext(ctx, "All sessions logged out", "user_id", userID)
	return nil
}

// GetSessions returns all active sessions for a user
func (s *service) GetSessions(ctx context.Context, userID uuid.UUID, currentSessionID uuid.UUID) ([]SessionInfo, error) {
	sessions, err := s.repo.GetActiveSessions(ctx, pgUUID(userID))
	if err != nil {
		slog.ErrorContext(ctx, "Failed to get sessions", "error", err)
		return nil, fmt.Errorf("get sessions: %w", err)
	}

	result := make([]SessionInfo, 0, len(sessions))
	for _, sess := range sessions {
		sessionID := uuidFromPgtype(sess.ID)

		ipAddr := ""
		if sess.IpAddress != nil {
			ipAddr = sess.IpAddress.String()
		}

		result = append(result, SessionInfo{
			ID:         sessionID.String(),
			DeviceName: sess.DeviceName,
			DeviceType: sess.DeviceType,
			IPAddress:  ipAddr,
			LastUsedAt: sess.LastUsedAt.Time,
			CreatedAt:  sess.CreatedAt.Time,
			IsCurrent:  sessionID == currentSessionID,
		})
	}

	return result, nil
}

// RevokeSession revokes a specific session (same as Logout but with ownership check)
func (s *service) RevokeSession(ctx context.Context, userID, sessionID uuid.UUID) error {
	return s.Logout(ctx, userID, sessionID)
}

// Helper functions

// generateTokens creates both access and refresh tokens for a session
func (s *service) generateTokens(ctx context.Context, user postgres.User, sessionID uuid.UUID) (*AuthResponse, error) {
	userID := uuidFromPgtype(user.ID)

	// Generate access token
	accessToken, err := s.jwtManager.CreateAccessToken(userID, user.Email, sessionID)
	if err != nil {
		slog.ErrorContext(ctx, "Failed to create access token", "error", err)
		return nil, fmt.Errorf("create access token: %w", err)
	}

	// Generate refresh token (new family)
	familyID := uuid.New()
	tokenData, err := GenerateRefreshToken(familyID, 0)
	if err != nil {
		slog.ErrorContext(ctx, "Failed to generate refresh token", "error", err)
		return nil, fmt.Errorf("generate refresh token: %w", err)
	}

	// Store refresh token
	_, err = s.repo.CreateRefreshToken(ctx, postgres.CreateRefreshTokenParams{
		SessionID:  pgUUID(sessionID),
		FamilyID:   pgUUID(familyID),
		Generation: 0,
		TokenHash:  tokenData.TokenHash,
		ExpiresAt:  pgTimestamptz(time.Now().Add(RefreshTokenDuration)),
	})
	if err != nil {
		slog.ErrorContext(ctx, "Failed to create refresh token", "error", err)
		return nil, fmt.Errorf("create refresh token: %w", err)
	}

	return &AuthResponse{
		AccessToken:  accessToken,
		RefreshToken: tokenData.RawToken,
		ExpiresIn:    int(AccessTokenDuration.Seconds()),
		TokenType:    "Bearer",
		User:         mapUserResponse(user),
	}, nil
}

// findRefreshToken finds a refresh token by verifying bcrypt hash against all non-expired tokens.
// NOTE: Includes revoked tokens so refresh-token reuse can be detected.
// Performance: O(n) where n = number of active tokens across all users
// With MaxSessionsPerUser=5, 1000 users, ~1-2 tokens/session: ~5k-10k iterations max (acceptable for MVP)
//
// For production scale, consider:
// 1. Include session_id in the token payload (e.g., "sessionID.randomBytes" format)
// 2. Use Redis cache for token_hash -> token_id lookups
// 3. Shard tokens by user_id range
func (s *service) findRefreshToken(ctx context.Context, rawToken string) (*postgres.RefreshToken, error) {
	// Get all non-expired tokens, including revoked ones for reuse detection.
	tokens, err := s.repo.GetAllActiveRefreshTokens(ctx)
	if err != nil {
		return nil, fmt.Errorf("get active tokens: %w", err)
	}

	// Iterate through tokens and verify bcrypt hash
	for i := range tokens {
		token := &tokens[i]
		if err := VerifyRefreshToken(token.TokenHash, rawToken); err == nil {
			return token, nil
		}
	}

	// No matching token found
	return nil, ErrInvalidRefresh
}

// Helper type conversion functions

func pgUUID(id uuid.UUID) pgtype.UUID {
	return pgtype.UUID{Bytes: id, Valid: true}
}

func pgText(s *string) pgtype.Text {
	if s == nil || *s == "" {
		return pgtype.Text{Valid: false}
	}
	return pgtype.Text{String: *s, Valid: true}
}

func pgTimestamptz(t time.Time) pgtype.Timestamptz {
	return pgtype.Timestamptz{Time: t, Valid: true}
}

func uuidFromPgtype(id pgtype.UUID) uuid.UUID {
	return uuid.UUID(id.Bytes)
}

func mapUserResponse(user postgres.User) UserResponse {
	var pictureURL *string
	if user.PictureUrl.Valid {
		pictureURL = &user.PictureUrl.String
	}

	return UserResponse{
		ID:         uuidFromPgtype(user.ID).String(),
		Email:      user.Email,
		Name:       user.Name,
		PictureURL: pictureURL,
	}
}
