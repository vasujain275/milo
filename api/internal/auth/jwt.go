package auth

import (
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

// AccessClaims defines the JWT payload for access tokens
type AccessClaims struct {
	Email     string `json:"email"`
	SessionID string `json:"sid"`
	jwt.RegisteredClaims
}

// RefreshTokenData contains the raw token and its hash
type RefreshTokenData struct {
	RawToken   string
	TokenHash  string
	FamilyID   uuid.UUID
	Generation int
}

// JWTManager handles JWT operations
type JWTManager struct {
	secret []byte
}

// NewJWTManager creates a new JWT manager
func NewJWTManager(secret string) *JWTManager {
	return &JWTManager{secret: []byte(secret)}
}

// CreateAccessToken generates a signed JWT access token
func (m *JWTManager) CreateAccessToken(userID uuid.UUID, email string, sessionID uuid.UUID) (string, error) {
	now := time.Now()
	claims := AccessClaims{
		Email:     email,
		SessionID: sessionID.String(),
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    "milo",
			Subject:   userID.String(),
			Audience:  jwt.ClaimStrings{"milo-api"},
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(AccessTokenDuration)),
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString(m.secret)
}

// ValidateAccessToken parses and validates an access token
func (m *JWTManager) ValidateAccessToken(tokenString string) (*AccessClaims, error) {
	parser := jwt.NewParser(
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithIssuer("milo"),
		jwt.WithAudience("milo-api"),
		jwt.WithExpirationRequired(),
	)

	claims := &AccessClaims{}
	token, err := parser.ParseWithClaims(tokenString, claims, func(t *jwt.Token) (interface{}, error) {
		return m.secret, nil
	})

	if err != nil {
		return nil, fmt.Errorf("parse token: %w", err)
	}

	if !token.Valid {
		return nil, ErrInvalidToken
	}

	return claims, nil
}

// GenerateRefreshToken creates a new refresh token with hash
func GenerateRefreshToken(familyID uuid.UUID, generation int) (*RefreshTokenData, error) {
	// Generate 32 bytes of random data
	tokenBytes := make([]byte, 32)
	if _, err := rand.Read(tokenBytes); err != nil {
		return nil, fmt.Errorf("generate random bytes: %w", err)
	}

	rawToken := base64.RawURLEncoding.EncodeToString(tokenBytes)

	// Hash for storage (bcrypt includes salt)
	hash, err := bcrypt.GenerateFromPassword([]byte(rawToken), bcrypt.DefaultCost)
	if err != nil {
		return nil, fmt.Errorf("hash token: %w", err)
	}

	return &RefreshTokenData{
		RawToken:   rawToken,
		TokenHash:  string(hash),
		FamilyID:   familyID,
		Generation: generation,
	}, nil
}

// VerifyRefreshToken compares a raw token against its hash
func VerifyRefreshToken(hash, rawToken string) error {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(rawToken))
}
