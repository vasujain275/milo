# Milo — Authentication Architecture

**Version:** 0.1 (MVP)  
**Status:** Pre-development  
**Last Updated:** April 2026

---

## Table of Contents

1. [Overview & Principles](#1-overview--principles)
2. [Auth Schema Summary](#2-auth-schema-summary)
3. [Token Strategy](#3-token-strategy)
4. [Security Architecture](#4-security-architecture)
5. [Google OAuth (Go Backend)](#5-google-oauth-go-backend)
6. [Google OAuth (Flutter Mobile)](#6-google-oauth-flutter-mobile)
7. [Provider OAuth Architecture](#7-provider-oauth-architecture)
8. [AniList OAuth Implementation](#8-anilist-oauth-implementation)
9. [Trakt OAuth Implementation](#9-trakt-oauth-implementation)
10. [Session Management](#10-session-management)
11. [Auth Middleware & Guards](#11-auth-middleware--guards)
12. [Error Handling](#12-error-handling)
13. [Implementation Checklist](#13-implementation-checklist)

---

## 1. Overview & Principles

### Authentication Philosophy

Milo is a **mobile-first** application where authentication must balance security with user experience. The auth system is designed around these principles:

| Principle | Implementation |
|-----------|----------------|
| **Mobile-native OAuth** | Google Sign-In SDK on device, ID token verified on backend |
| **Stateless access** | Short-lived JWTs for API authentication |
| **Secure refresh** | Refresh tokens hashed in DB with rotation |
| **Multi-device support** | Full session tracking per device |
| **Provider flexibility** | Pluggable OAuth for AniList, Trakt |
| **Offline resilience** | Tokens cached securely on device |

### Authentication Types

Milo supports two distinct authentication flows:

```
┌─────────────────────────────────────────────────────────────────────────────┐
│                        Authentication Types                                  │
├─────────────────────────────────────────────────────────────────────────────┤
│                                                                             │
│  ┌─────────────────────────────────┐  ┌─────────────────────────────────┐  │
│  │     Primary Authentication      │  │    Provider Authentication       │  │
│  │                                 │  │                                  │  │
│  │  Google OAuth                   │  │  AniList OAuth                   │  │
│  │  ─────────────                  │  │  Trakt OAuth                     │  │
│  │  • User identity & login        │  │  ─────────────                   │  │
│  │  • Creates Milo account         │  │  • Optional integrations         │  │
│  │  • Issues Milo JWT tokens       │  │  • Syncs watchlists/ratings      │  │
│  │  • Native SDK on mobile         │  │  • WebView-based OAuth           │  │
│  │                                 │  │  • Tokens stored encrypted       │  │
│  └─────────────────────────────────┘  └─────────────────────────────────┘  │
│                                                                             │
└─────────────────────────────────────────────────────────────────────────────┘
```

### High-Level Authentication Flow

```
┌───────────────┐      ┌───────────────┐      ┌───────────────┐
│  Flutter App  │      │   Go Backend  │      │    Google     │
└───────┬───────┘      └───────┬───────┘      └───────┬───────┘
        │                      │                      │
        │  1. google_sign_in   │                      │
        │      SDK             │                      │
        │─────────────────────────────────────────────▶
        │                      │                      │
        │  2. User signs in    │                      │
        │◀─────────────────────────────────────────────
        │                      │                      │
        │  3. Receive ID Token │                      │
        │◀─────────────────────────────────────────────
        │                      │                      │
        │  4. POST /auth/google {id_token}            │
        │─────────────────────▶│                      │
        │                      │                      │
        │                      │  5. Verify via OIDC  │
        │                      │─────────────────────▶│
        │                      │                      │
        │                      │  6. Token + claims   │
        │                      │◀─────────────────────│
        │                      │                      │
        │                      │  7. Upsert user      │
        │                      │  8. Create session   │
        │                      │  9. Generate tokens  │
        │                      │                      │
        │  10. {access_token, refresh_token, user}    │
        │◀─────────────────────│                      │
        │                      │                      │
        │  11. Store securely  │                      │
        │  12. Use for API     │                      │
        │                      │                      │
```

### Token Types

| Token | Purpose | Lifetime | Storage Location |
|-------|---------|----------|------------------|
| **Google ID Token** | Prove identity from Google | ~1 hour | Transient (not stored) |
| **Milo Access Token** | Authenticate API requests | 15 minutes | Memory + Secure Storage |
| **Milo Refresh Token** | Obtain new access tokens | 30 days | Secure Storage (device) + Hashed (DB) |
| **Provider Access Token** | Call AniList/Trakt APIs | Varies | Encrypted in DB |
| **Provider Refresh Token** | Refresh provider tokens | Varies | Encrypted in DB |

---

## 2. Auth Schema Summary

### Database Tables Overview

The authentication system uses four primary tables. Full DDL will be in `SCHEMA.md`.

```
┌─────────────────────────────────────────────────────────────────────────────┐
│                           Auth Database Schema                               │
├─────────────────────────────────────────────────────────────────────────────┤
│                                                                             │
│  ┌─────────────────┐      ┌─────────────────┐      ┌─────────────────┐     │
│  │     users       │      │    sessions     │      │ refresh_tokens  │     │
│  ├─────────────────┤      ├─────────────────┤      ├─────────────────┤     │
│  │ id              │◀────┐│ id              │      │ id              │     │
│  │ google_id       │     ││ user_id ────────│──────│ session_id ─────│─┐   │
│  │ email           │     │└─────────────────┘      │ family_id       │ │   │
│  │ name            │     │                         │ token_hash      │ │   │
│  │ picture_url     │     │                         │ expires_at      │ │   │
│  │ created_at      │     │                         │ revoked         │ │   │
│  │ updated_at      │     │                         └─────────────────┘ │   │
│  └─────────────────┘     │                                             │   │
│                          │  ┌─────────────────┐                        │   │
│                          │  │ provider_tokens │                        │   │
│                          │  ├─────────────────┤                        │   │
│                          └──│ user_id         │                        │   │
│                             │ provider        │                        │   │
│                             │ provider_user_id│◀───────────────────────┘   │
│                             │ access_token    │  (encrypted)               │
│                             │ refresh_token   │  (encrypted)               │
│                             │ expires_at      │                            │
│                             └─────────────────┘                            │
│                                                                             │
│  ┌─────────────────┐                                                       │
│  │  oauth_states   │  (temporary, for CSRF protection)                     │
│  ├─────────────────┤                                                       │
│  │ id              │                                                       │
│  │ user_id         │                                                       │
│  │ provider        │                                                       │
│  │ state           │                                                       │
│  │ expires_at      │                                                       │
│  └─────────────────┘                                                       │
│                                                                             │
└─────────────────────────────────────────────────────────────────────────────┘
```

### Table: users

Primary user account table. One row per Milo user.

| Column | Type | Description |
|--------|------|-------------|
| `id` | UUID | Primary key, internal user ID |
| `google_id` | VARCHAR(255) | Google's `sub` claim (stable identifier) |
| `email` | VARCHAR(255) | User's email from Google |
| `name` | VARCHAR(255) | Display name from Google |
| `picture_url` | TEXT | Profile picture URL |
| `created_at` | TIMESTAMPTZ | Account creation time |
| `updated_at` | TIMESTAMPTZ | Last profile update |

**Key constraints:**
- `google_id` is UNIQUE (one Google account per user)
- `email` is UNIQUE (prevents duplicate accounts)

### Table: sessions

Tracks active sessions across devices. Enables remote logout and session management.

| Column | Type | Description |
|--------|------|-------------|
| `id` | UUID | Primary key, session ID |
| `user_id` | UUID | FK to users.id |
| `device_name` | VARCHAR(255) | Human-readable device identifier |
| `device_type` | VARCHAR(50) | `android`, `ios`, `unknown` |
| `ip_address` | INET | Last known IP address |
| `user_agent` | TEXT | Device user agent string |
| `last_used_at` | TIMESTAMPTZ | Last API request timestamp |
| `created_at` | TIMESTAMPTZ | Session creation time |
| `revoked_at` | TIMESTAMPTZ | When session was revoked (NULL if active) |

**Key constraints:**
- Index on `(user_id, revoked_at)` for active session lookups
- Soft-delete via `revoked_at` for audit trail

### Table: refresh_tokens

Stores hashed refresh tokens with family tracking for rotation.

| Column | Type | Description |
|--------|------|-------------|
| `id` | UUID | Primary key |
| `session_id` | UUID | FK to sessions.id |
| `family_id` | UUID | Token family for reuse detection |
| `token_hash` | VARCHAR(255) | bcrypt hash of refresh token |
| `expires_at` | TIMESTAMPTZ | Absolute expiration time |
| `revoked` | BOOLEAN | Whether token has been revoked |
| `created_at` | TIMESTAMPTZ | Token creation time |

**Key constraints:**
- Index on `session_id` for session-based queries
- Index on `family_id` for family invalidation

### Table: provider_tokens

Stores encrypted OAuth tokens for external providers (AniList, Trakt).

| Column | Type | Description |
|--------|------|-------------|
| `id` | UUID | Primary key |
| `user_id` | UUID | FK to users.id |
| `provider` | VARCHAR(50) | `anilist`, `trakt` |
| `provider_user_id` | VARCHAR(255) | User ID on the provider |
| `provider_username` | VARCHAR(255) | Username on the provider |
| `access_token` | TEXT | AES-256-GCM encrypted token |
| `refresh_token` | TEXT | AES-256-GCM encrypted token (nullable) |
| `expires_at` | TIMESTAMPTZ | Token expiration |
| `created_at` | TIMESTAMPTZ | Connection time |
| `updated_at` | TIMESTAMPTZ | Last token refresh |

**Key constraints:**
- UNIQUE on `(user_id, provider)` (one connection per provider per user)
- Index on `provider` for provider-specific queries

### Table: oauth_states

Temporary storage for OAuth state parameters (CSRF protection).

| Column | Type | Description |
|--------|------|-------------|
| `id` | UUID | Primary key |
| `user_id` | UUID | FK to users.id |
| `provider` | VARCHAR(50) | Target provider |
| `state` | VARCHAR(255) | Random state token |
| `code_verifier` | VARCHAR(255) | PKCE verifier (if supported) |
| `expires_at` | TIMESTAMPTZ | State expiration (10 minutes) |
| `created_at` | TIMESTAMPTZ | Creation time |

**Key constraints:**
- UNIQUE on `state` for lookup
- TTL-based cleanup (delete expired rows)

---

## 3. Token Strategy

### JWT Access Token Design

Access tokens are short-lived JWTs that authenticate API requests.

```
┌─────────────────────────────────────────────────────────────────────────────┐
│                         Access Token Structure                               │
├─────────────────────────────────────────────────────────────────────────────┤
│                                                                             │
│  Header (JOSE)                                                              │
│  ┌─────────────────────────────────────────────────────────────────────┐   │
│  │  {                                                                   │   │
│  │    "alg": "HS256",                                                   │   │
│  │    "typ": "JWT"                                                      │   │
│  │  }                                                                   │   │
│  └─────────────────────────────────────────────────────────────────────┘   │
│                                                                             │
│  Payload (Claims)                                                           │
│  ┌─────────────────────────────────────────────────────────────────────┐   │
│  │  {                                                                   │   │
│  │    "iss": "milo",                    // Issuer                       │   │
│  │    "sub": "550e8400-e29b-41d4...",   // User ID (UUID)               │   │
│  │    "aud": ["milo-api"],              // Audience                     │   │
│  │    "exp": 1712345678,                // Expires (15 min from iat)    │   │
│  │    "iat": 1712344778,                // Issued at                    │   │
│  │    "sid": "660e8400-e29b-41d4...",   // Session ID                   │   │
│  │    "email": "user@example.com"       // User email (convenience)     │   │
│  │  }                                                                   │   │
│  └─────────────────────────────────────────────────────────────────────┘   │
│                                                                             │
│  Signature                                                                  │
│  ┌─────────────────────────────────────────────────────────────────────┐   │
│  │  HMACSHA256(base64(header) + "." + base64(payload), JWT_SECRET)      │   │
│  └─────────────────────────────────────────────────────────────────────┘   │
│                                                                             │
└─────────────────────────────────────────────────────────────────────────────┘
```

### Token Lifetimes

| Token Type | Lifetime | Rationale |
|------------|----------|-----------|
| Access Token | 15 minutes | Short enough to limit exposure if stolen |
| Refresh Token | 30 days | Long enough for mobile UX, rotated on use |
| Absolute Session | 90 days | Maximum session lifetime regardless of activity |

### Refresh Token Rotation (RTR)

Milo implements **Refresh Token Rotation with Family Tracking** for security:

```
┌─────────────────────────────────────────────────────────────────────────────┐
│                    Refresh Token Rotation Flow                               │
├─────────────────────────────────────────────────────────────────────────────┤
│                                                                             │
│  Normal Rotation:                                                           │
│                                                                             │
│  ┌──────────────┐     ┌──────────────┐     ┌──────────────┐               │
│  │ RT-1 (v1)    │────▶│ RT-1 (v2)    │────▶│ RT-1 (v3)    │               │
│  │ family: abc  │     │ family: abc  │     │ family: abc  │               │
│  │ valid        │     │ valid        │     │ valid        │               │
│  └──────────────┘     └──────────────┘     └──────────────┘               │
│         │                    │                    │                        │
│         ▼                    ▼                    ▼                        │
│     [revoked]            [revoked]           [current]                     │
│                                                                             │
│  Reuse Detection (Attack):                                                  │
│                                                                             │
│  ┌──────────────┐                                                          │
│  │ RT-1 (v1)    │◀─── Attacker steals v1                                   │
│  │ family: abc  │                                                          │
│  │ revoked      │                                                          │
│  └──────────────┘                                                          │
│         │                                                                   │
│         ▼                                                                   │
│  ┌──────────────────────────────────────────────────────────────────────┐  │
│  │  REUSE DETECTED! Revoke ALL tokens in family "abc"                    │  │
│  │  Force re-authentication for legitimate user                          │  │
│  └──────────────────────────────────────────────────────────────────────┘  │
│                                                                             │
└─────────────────────────────────────────────────────────────────────────────┘
```

### Token Claims (Go Implementation)

```go
package auth

import (
    "time"

    "github.com/golang-jwt/jwt/v5"
    "github.com/google/uuid"
)

const (
    accessTokenDuration  = 15 * time.Minute
    refreshTokenDuration = 30 * 24 * time.Hour
    absoluteSessionLimit = 90 * 24 * time.Hour
)

// AccessClaims defines the JWT payload for access tokens
type AccessClaims struct {
    Email     string `json:"email"`
    SessionID string `json:"sid"`
    jwt.RegisteredClaims
}

func (s *authService) createAccessToken(user User, sessionID uuid.UUID) (string, error) {
    now := time.Now()
    
    claims := AccessClaims{
        Email:     user.Email,
        SessionID: sessionID.String(),
        RegisteredClaims: jwt.RegisteredClaims{
            Issuer:    "milo",
            Subject:   user.ID.String(),
            Audience:  jwt.ClaimStrings{"milo-api"},
            IssuedAt:  jwt.NewNumericDate(now),
            ExpiresAt: jwt.NewNumericDate(now.Add(accessTokenDuration)),
        },
    }

    token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
    return token.SignedString(s.jwtSecret)
}
```

### Refresh Token Generation

```go
package auth

import (
    "crypto/rand"
    "encoding/base64"

    "golang.org/x/crypto/bcrypt"
    "github.com/google/uuid"
)

// RefreshTokenData contains the raw token and its hash
type RefreshTokenData struct {
    RawToken  string    // Send to client
    TokenHash string    // Store in DB
    FamilyID  uuid.UUID // Token family for rotation tracking
}

func generateRefreshToken(familyID uuid.UUID) (*RefreshTokenData, error) {
    // Generate 32 bytes of random data
    tokenBytes := make([]byte, 32)
    if _, err := rand.Read(tokenBytes); err != nil {
        return nil, err
    }
    
    rawToken := base64.RawURLEncoding.EncodeToString(tokenBytes)
    
    // Hash for storage (bcrypt includes salt)
    hash, err := bcrypt.GenerateFromPassword([]byte(rawToken), bcrypt.DefaultCost)
    if err != nil {
        return nil, err
    }
    
    return &RefreshTokenData{
        RawToken:  rawToken,
        TokenHash: string(hash),
        FamilyID:  familyID,
    }, nil
}

func verifyRefreshToken(hash, rawToken string) error {
    return bcrypt.CompareHashAndPassword([]byte(hash), []byte(rawToken))
}
```

### Token Refresh Flow

```go
func (s *authService) RefreshTokens(ctx context.Context, rawRefreshToken string) (*AuthResponse, error) {
    // 1. Find all non-revoked tokens for comparison
    //    (We don't know which session this token belongs to yet)
    tokens, err := s.repo.GetActiveRefreshTokens(ctx)
    if err != nil {
        return nil, ErrInvalidRefresh
    }
    
    // 2. Find matching token by comparing hashes
    var matchedToken *RefreshToken
    for _, t := range tokens {
        if err := verifyRefreshToken(t.TokenHash, rawRefreshToken); err == nil {
            matchedToken = &t
            break
        }
    }
    
    if matchedToken == nil {
        return nil, ErrInvalidRefresh
    }
    
    // 3. Check if token was already used (reuse detection)
    if matchedToken.Revoked {
        // SECURITY: Token reuse detected! Revoke entire family
        slog.WarnContext(ctx, "refresh token reuse detected",
            "family_id", matchedToken.FamilyID,
            "session_id", matchedToken.SessionID,
        )
        _ = s.repo.RevokeTokenFamily(ctx, matchedToken.FamilyID)
        return nil, ErrTokenReuse
    }
    
    // 4. Check expiration
    if time.Now().After(matchedToken.ExpiresAt) {
        return nil, ErrRefreshExpired
    }
    
    // 5. Get session and user
    session, err := s.repo.GetSession(ctx, matchedToken.SessionID)
    if err != nil || session.RevokedAt.Valid {
        return nil, ErrSessionRevoked
    }
    
    user, err := s.repo.GetUserByID(ctx, session.UserID)
    if err != nil {
        return nil, ErrUserNotFound
    }
    
    // 6. Revoke old token (mark as used)
    if err := s.repo.RevokeRefreshToken(ctx, matchedToken.ID); err != nil {
        return nil, err
    }
    
    // 7. Generate new token pair (same family)
    return s.generateTokens(ctx, user, session.ID, matchedToken.FamilyID)
}
```

---

## 4. Security Architecture

### Threat Model

```
┌─────────────────────────────────────────────────────────────────────────────┐
│                           Threat Model                                       │
├─────────────────────────────────────────────────────────────────────────────┤
│                                                                             │
│  Attack Vector          │ Mitigation                                        │
│  ───────────────────────┼─────────────────────────────────────────────────  │
│                         │                                                   │
│  Token theft            │ • Short access token lifetime (15 min)            │
│  (network/device)       │ • Refresh token rotation                          │
│                         │ • Secure storage (Keychain/Keystore)              │
│                         │ • TLS everywhere                                  │
│                         │                                                   │
│  Token replay           │ • Family-based reuse detection                    │
│                         │ • Session binding                                 │
│                         │ • IP/device tracking for anomaly detection        │
│                         │                                                   │
│  CSRF (OAuth)           │ • State parameter with expiration                 │
│                         │ • PKCE where supported                            │
│                         │ • Atomic state validation                         │
│                         │                                                   │
│  Session hijacking      │ • Per-device session tracking                     │
│                         │ • Remote logout capability                        │
│                         │ • Absolute session limits                         │
│                         │                                                   │
│  Provider token leak    │ • AES-256-GCM encryption at rest                  │
│                         │ • Key from environment (not in code)              │
│                         │ • Minimal token scope                             │
│                         │                                                   │
│  Brute force            │ • Rate limiting on auth endpoints                 │
│                         │ • Account lockout (future)                        │
│                         │                                                   │
│  Google ID token spoof  │ • OIDC verification via Google's JWKS             │
│                         │ • Audience validation                             │
│                         │ • Issuer validation                               │
│                         │                                                   │
└─────────────────────────────────────────────────────────────────────────────┘
```

### CSRF Protection (OAuth State)

For provider OAuth (AniList, Trakt), we use state tokens:

```go
package providers

import (
    "crypto/rand"
    "encoding/base64"
    "errors"
    "time"

    "github.com/google/uuid"
)

const stateExpiration = 10 * time.Minute

var (
    ErrInvalidState = errors.New("invalid oauth state")
    ErrExpiredState = errors.New("oauth state expired")
)

// GenerateState creates a cryptographically secure state token
func GenerateState() (string, error) {
    b := make([]byte, 32)
    if _, err := rand.Read(b); err != nil {
        return "", err
    }
    return base64.RawURLEncoding.EncodeToString(b), nil
}

// CreateOAuthState stores state for later validation
func (s *providerService) CreateOAuthState(
    ctx context.Context,
    userID uuid.UUID,
    provider string,
) (string, error) {
    state, err := GenerateState()
    if err != nil {
        return "", err
    }

    if err := s.repo.CreateOAuthState(ctx, CreateOAuthStateParams{
        UserID:    userID,
        Provider:  provider,
        State:     state,
        ExpiresAt: time.Now().Add(stateExpiration),
    }); err != nil {
        return "", err
    }

    return state, nil
}

// ValidateOAuthState performs atomic get-and-delete validation
func (s *providerService) ValidateOAuthState(
    ctx context.Context,
    userID uuid.UUID,
    provider string,
    state string,
) error {
    // Atomic: get and delete in one operation
    oauthState, err := s.repo.GetAndDeleteOAuthState(ctx, GetAndDeleteOAuthStateParams{
        UserID:   userID,
        Provider: provider,
        State:    state,
    })
    if err != nil {
        return ErrInvalidState
    }

    if time.Now().After(oauthState.ExpiresAt) {
        return ErrExpiredState
    }

    return nil
}
```

### Provider Token Encryption

External provider tokens (AniList, Trakt) are encrypted at rest using AES-256-GCM:

```go
package crypto

import (
    "crypto/aes"
    "crypto/cipher"
    "crypto/rand"
    "crypto/sha256"
    "encoding/base64"
    "errors"
    "fmt"
    "io"
    "os"
)

var ErrDecryptionFailed = errors.New("decryption failed: data may be tampered")

// TokenEncryptor handles AES-256-GCM encryption for provider tokens
type TokenEncryptor struct {
    aead cipher.AEAD
}

// NewTokenEncryptor creates an encryptor from environment variable
func NewTokenEncryptor(envName string) (*TokenEncryptor, error) {
    secret := os.Getenv(envName)
    if secret == "" {
        return nil, fmt.Errorf("%s environment variable is required", envName)
    }

    // Derive 32-byte key using SHA-256
    key := sha256.Sum256([]byte(secret))

    block, err := aes.NewCipher(key[:])
    if err != nil {
        return nil, fmt.Errorf("create cipher: %w", err)
    }

    aead, err := cipher.NewGCM(block)
    if err != nil {
        return nil, fmt.Errorf("create GCM: %w", err)
    }

    return &TokenEncryptor{aead: aead}, nil
}

// Encrypt returns base64(nonce || ciphertext || tag)
func (e *TokenEncryptor) Encrypt(plaintext string) (string, error) {
    if plaintext == "" {
        return "", nil
    }

    nonce := make([]byte, e.aead.NonceSize())
    if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
        return "", fmt.Errorf("generate nonce: %w", err)
    }

    ciphertext := e.aead.Seal(nil, nonce, []byte(plaintext), nil)
    
    // Prepend nonce to ciphertext
    combined := append(nonce, ciphertext...)
    return base64.StdEncoding.EncodeToString(combined), nil
}

// Decrypt expects base64(nonce || ciphertext || tag)
func (e *TokenEncryptor) Decrypt(encoded string) (string, error) {
    if encoded == "" {
        return "", nil
    }

    combined, err := base64.StdEncoding.DecodeString(encoded)
    if err != nil {
        return "", fmt.Errorf("decode base64: %w", err)
    }

    nonceSize := e.aead.NonceSize()
    if len(combined) < nonceSize {
        return "", ErrDecryptionFailed
    }

    nonce := combined[:nonceSize]
    ciphertext := combined[nonceSize:]

    plaintext, err := e.aead.Open(nil, nonce, ciphertext, nil)
    if err != nil {
        return "", ErrDecryptionFailed
    }

    return string(plaintext), nil
}
```

### Secure Token Storage (Flutter)

```dart
import 'package:flutter_secure_storage/flutter_secure_storage.dart';

/// Secure storage wrapper for authentication tokens
class SecureTokenStorage {
  static const _accessTokenKey = 'milo_access_token';
  static const _refreshTokenKey = 'milo_refresh_token';
  static const _accessExpiryKey = 'milo_access_expiry';

  final FlutterSecureStorage _storage;

  SecureTokenStorage()
      : _storage = const FlutterSecureStorage(
          aOptions: AndroidOptions(
            encryptedSharedPreferences: true,
          ),
          iOptions: IOSOptions(
            accessibility: KeychainAccessibility.first_unlock,
          ),
        );

  /// Store token pair after successful authentication
  Future<void> storeTokens({
    required String accessToken,
    required String refreshToken,
    required DateTime accessExpiry,
  }) async {
    await Future.wait([
      _storage.write(key: _accessTokenKey, value: accessToken),
      _storage.write(key: _refreshTokenKey, value: refreshToken),
      _storage.write(
        key: _accessExpiryKey,
        value: accessExpiry.toIso8601String(),
      ),
    ]);
  }

  /// Read access token (returns null if not found or expired)
  Future<String?> readAccessToken() async {
    final token = await _storage.read(key: _accessTokenKey);
    if (token == null) return null;

    final expiryStr = await _storage.read(key: _accessExpiryKey);
    if (expiryStr == null) return null;

    final expiry = DateTime.tryParse(expiryStr);
    if (expiry == null || DateTime.now().isAfter(expiry)) {
      return null; // Expired
    }

    return token;
  }

  /// Read refresh token for token refresh flow
  Future<String?> readRefreshToken() async {
    return _storage.read(key: _refreshTokenKey);
  }

  /// Clear all tokens on logout
  Future<void> clearTokens() async {
    await Future.wait([
      _storage.delete(key: _accessTokenKey),
      _storage.delete(key: _refreshTokenKey),
      _storage.delete(key: _accessExpiryKey),
    ]);
  }

  /// Check if user has stored credentials
  Future<bool> hasCredentials() async {
    final refresh = await _storage.read(key: _refreshTokenKey);
    return refresh != null;
  }
}
```

### Rate Limiting

Auth endpoints have stricter rate limits:

| Endpoint | Rate Limit | Window |
|----------|------------|--------|
| `POST /auth/google` | 10 requests | 1 minute |
| `POST /auth/refresh` | 30 requests | 1 minute |
| `GET /providers/*/auth` | 5 requests | 1 minute |
| `POST /providers/*/callback` | 5 requests | 1 minute |

---

## 5. Google OAuth (Go Backend)

### Configuration

```go
package config

type AuthConfig struct {
    JWTSecret        string        // HS256 signing key (min 32 bytes)
    GoogleClientID   string        // From Google Cloud Console
    TokenEncryptKey  string        // For provider token encryption
}

func LoadAuthConfig() (*AuthConfig, error) {
    jwtSecret := os.Getenv("JWT_SECRET")
    if jwtSecret == "" || len(jwtSecret) < 32 {
        return nil, errors.New("JWT_SECRET must be at least 32 characters")
    }

    googleClientID := os.Getenv("GOOGLE_CLIENT_ID")
    if googleClientID == "" {
        return nil, errors.New("GOOGLE_CLIENT_ID is required")
    }

    tokenEncryptKey := os.Getenv("TOKEN_ENCRYPT_KEY")
    if tokenEncryptKey == "" {
        return nil, errors.New("TOKEN_ENCRYPT_KEY is required")
    }

    return &AuthConfig{
        JWTSecret:       jwtSecret,
        GoogleClientID:  googleClientID,
        TokenEncryptKey: tokenEncryptKey,
    }, nil
}
```

### Google ID Token Verifier

```go
package auth

import (
    "context"
    "errors"

    "github.com/coreos/go-oidc/v3/oidc"
)

var (
    ErrInvalidGoogleToken = errors.New("invalid or expired Google token")
    ErrEmailNotVerified   = errors.New("Google email not verified")
)

// GoogleUser contains verified claims from Google ID token
type GoogleUser struct {
    Sub           string `json:"sub"`            // Stable Google user ID
    Email         string `json:"email"`
    EmailVerified bool   `json:"email_verified"`
    Name          string `json:"name"`
    Picture       string `json:"picture"`
    GivenName     string `json:"given_name"`
    FamilyName    string `json:"family_name"`
}

// GoogleVerifier wraps OIDC verification for Google ID tokens
type GoogleVerifier struct {
    verifier *oidc.IDTokenVerifier
}

// NewGoogleVerifier creates a verifier for Google ID tokens
// NOTE: Create once at startup and reuse (caches JWKS)
func NewGoogleVerifier(ctx context.Context, clientID string) (*GoogleVerifier, error) {
    provider, err := oidc.NewProvider(ctx, "https://accounts.google.com")
    if err != nil {
        return nil, err
    }

    verifier := provider.Verifier(&oidc.Config{
        ClientID: clientID,
    })

    return &GoogleVerifier{verifier: verifier}, nil
}

// Verify validates a Google ID token and extracts user claims
func (v *GoogleVerifier) Verify(ctx context.Context, rawIDToken string) (*GoogleUser, error) {
    idToken, err := v.verifier.Verify(ctx, rawIDToken)
    if err != nil {
        return nil, ErrInvalidGoogleToken
    }

    var user GoogleUser
    if err := idToken.Claims(&user); err != nil {
        return nil, ErrInvalidGoogleToken
    }

    // IMPORTANT: Require verified email
    if !user.EmailVerified {
        return nil, ErrEmailNotVerified
    }

    return &user, nil
}
```

### Auth Service

```go
package auth

import (
    "context"
    "errors"
    "fmt"
    "log/slog"
    "time"

    "github.com/google/uuid"
    repo "github.com/vasujain275/milo/internal/adapters/postgres/sqlc"
)

var (
    ErrUserNotFound   = errors.New("user not found")
    ErrInvalidRefresh = errors.New("invalid refresh token")
    ErrRefreshExpired = errors.New("refresh token expired")
    ErrTokenReuse     = errors.New("refresh token reuse detected")
    ErrSessionRevoked = errors.New("session has been revoked")
)

// Service defines the auth service interface
type Service interface {
    GoogleAuth(ctx context.Context, req GoogleAuthRequest) (*AuthResponse, error)
    RefreshTokens(ctx context.Context, refreshToken string) (*AuthResponse, error)
    Logout(ctx context.Context, userID, sessionID uuid.UUID) error
    LogoutAllDevices(ctx context.Context, userID uuid.UUID) error
}

type authService struct {
    repo           repo.Querier
    jwtSecret      []byte
    googleVerifier *GoogleVerifier
}

// NewService creates a new auth service
func NewService(
    repo repo.Querier,
    jwtSecret string,
    googleVerifier *GoogleVerifier,
) Service {
    return &authService{
        repo:           repo,
        jwtSecret:      []byte(jwtSecret),
        googleVerifier: googleVerifier,
    }
}

// GoogleAuthRequest contains the request data for Google authentication
type GoogleAuthRequest struct {
    IDToken    string
    DeviceName string
    DeviceType string
    IPAddress  string
    UserAgent  string
}

// AuthResponse is returned after successful authentication
type AuthResponse struct {
    AccessToken  string       `json:"access_token"`
    RefreshToken string       `json:"refresh_token"`
    ExpiresIn    int          `json:"expires_in"` // seconds until access token expires
    User         UserResponse `json:"user"`
}

type UserResponse struct {
    ID         string  `json:"id"`
    Email      string  `json:"email"`
    Name       string  `json:"name"`
    PictureURL *string `json:"picture_url,omitempty"`
}

// GoogleAuth handles Google Sign-In authentication
func (s *authService) GoogleAuth(ctx context.Context, req GoogleAuthRequest) (*AuthResponse, error) {
    // 1. Verify Google ID token
    googleUser, err := s.googleVerifier.Verify(ctx, req.IDToken)
    if err != nil {
        return nil, err
    }

    // 2. Upsert user (create or update from Google profile)
    user, err := s.repo.UpsertUserFromGoogle(ctx, repo.UpsertUserFromGoogleParams{
        GoogleID:   googleUser.Sub,
        Email:      googleUser.Email,
        Name:       googleUser.Name,
        PictureURL: pgText(&googleUser.Picture),
    })
    if err != nil {
        return nil, fmt.Errorf("upsert user: %w", err)
    }

    // 3. Create session for this device
    session, err := s.repo.CreateSession(ctx, repo.CreateSessionParams{
        ID:         uuid.New(),
        UserID:     user.ID,
        DeviceName: req.DeviceName,
        DeviceType: req.DeviceType,
        IpAddress:  pgInet(req.IPAddress),
        UserAgent:  pgText(&req.UserAgent),
        LastUsedAt: time.Now(),
    })
    if err != nil {
        return nil, fmt.Errorf("create session: %w", err)
    }

    // 4. Generate token pair
    familyID := uuid.New() // New family for new session
    return s.generateTokens(ctx, user, session.ID, familyID)
}

func (s *authService) generateTokens(
    ctx context.Context,
    user repo.User,
    sessionID uuid.UUID,
    familyID uuid.UUID,
) (*AuthResponse, error) {
    // Generate access token
    accessToken, err := s.createAccessToken(user, sessionID)
    if err != nil {
        return nil, fmt.Errorf("create access token: %w", err)
    }

    // Generate refresh token
    refreshData, err := generateRefreshToken(familyID)
    if err != nil {
        return nil, fmt.Errorf("generate refresh token: %w", err)
    }

    // Store hashed refresh token
    if err := s.repo.CreateRefreshToken(ctx, repo.CreateRefreshTokenParams{
        ID:        uuid.New(),
        SessionID: sessionID,
        FamilyID:  familyID,
        TokenHash: refreshData.TokenHash,
        ExpiresAt: time.Now().Add(refreshTokenDuration),
        Revoked:   false,
    }); err != nil {
        return nil, fmt.Errorf("store refresh token: %w", err)
    }

    var pictureURL *string
    if user.PictureURL.Valid {
        pictureURL = &user.PictureURL.String
    }

    return &AuthResponse{
        AccessToken:  accessToken,
        RefreshToken: refreshData.RawToken,
        ExpiresIn:    int(accessTokenDuration.Seconds()),
        User: UserResponse{
            ID:         user.ID.String(),
            Email:      user.Email,
            Name:       user.Name,
            PictureURL: pictureURL,
        },
    }, nil
}

// Logout revokes a specific session
func (s *authService) Logout(ctx context.Context, userID, sessionID uuid.UUID) error {
    // Verify session belongs to user
    session, err := s.repo.GetSession(ctx, sessionID)
    if err != nil {
        return ErrSessionRevoked
    }
    if session.UserID != userID {
        return ErrSessionRevoked
    }

    // Revoke session
    return s.repo.RevokeSession(ctx, sessionID)
}

// LogoutAllDevices revokes all sessions for a user
func (s *authService) LogoutAllDevices(ctx context.Context, userID uuid.UUID) error {
    return s.repo.RevokeAllUserSessions(ctx, userID)
}
```

### Auth Handler

```go
package auth

import (
    "errors"
    "log/slog"
    "net/http"
    "strings"

    "github.com/vasujain275/milo/internal/utils"
)

type Handler struct {
    service Service
}

func NewHandler(service Service) *Handler {
    return &Handler{service: service}
}

// GoogleAuthBody is the request body for POST /auth/google
type GoogleAuthBody struct {
    IDToken string `json:"id_token" validate:"required"`
}

// RefreshBody is the request body for POST /auth/refresh
type RefreshBody struct {
    RefreshToken string `json:"refresh_token" validate:"required"`
}

// GoogleAuth handles POST /auth/google
func (h *Handler) GoogleAuth(w http.ResponseWriter, r *http.Request) {
    defer r.Body.Close()

    var body GoogleAuthBody
    if err := utils.Read(r, &body); err != nil {
        utils.BadRequest(w, "Invalid request body", nil)
        return
    }

    // Extract device info from headers
    req := GoogleAuthRequest{
        IDToken:    body.IDToken,
        DeviceName: r.Header.Get("X-Device-Name"),
        DeviceType: normalizeDeviceType(r.Header.Get("X-Device-Type")),
        IPAddress:  extractIP(r),
        UserAgent:  r.UserAgent(),
    }

    result, err := h.service.GoogleAuth(r.Context(), req)
    if err != nil {
        switch {
        case errors.Is(err, ErrInvalidGoogleToken):
            utils.Unauthorized(w, "Invalid or expired Google token")
        case errors.Is(err, ErrEmailNotVerified):
            utils.BadRequest(w, "Google email must be verified", nil)
        default:
            slog.ErrorContext(r.Context(), "google auth failed", "error", err)
            utils.InternalServerError(w, "Authentication failed")
        }
        return
    }

    utils.WriteSuccess(w, http.StatusOK, result)
}

// Refresh handles POST /auth/refresh
func (h *Handler) Refresh(w http.ResponseWriter, r *http.Request) {
    defer r.Body.Close()

    var body RefreshBody
    if err := utils.Read(r, &body); err != nil {
        utils.BadRequest(w, "Invalid request body", nil)
        return
    }

    result, err := h.service.RefreshTokens(r.Context(), body.RefreshToken)
    if err != nil {
        switch {
        case errors.Is(err, ErrTokenReuse):
            // Log security event
            slog.WarnContext(r.Context(), "refresh token reuse detected",
                "ip", extractIP(r),
            )
            utils.Unauthorized(w, "Session compromised. Please sign in again.")
        case errors.Is(err, ErrInvalidRefresh), errors.Is(err, ErrRefreshExpired):
            utils.Unauthorized(w, "Invalid or expired refresh token")
        case errors.Is(err, ErrSessionRevoked):
            utils.Unauthorized(w, "Session has been revoked")
        default:
            slog.ErrorContext(r.Context(), "refresh failed", "error", err)
            utils.InternalServerError(w, "Token refresh failed")
        }
        return
    }

    utils.WriteSuccess(w, http.StatusOK, result)
}

// Logout handles POST /auth/logout (requires auth)
func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {
    userID := r.Context().Value(UserKey).(uuid.UUID)
    sessionID := r.Context().Value(SessionKey).(uuid.UUID)

    if err := h.service.Logout(r.Context(), userID, sessionID); err != nil {
        slog.ErrorContext(r.Context(), "logout failed", "error", err)
        utils.InternalServerError(w, "Logout failed")
        return
    }

    utils.WriteSuccess(w, http.StatusOK, map[string]bool{"logged_out": true})
}

// LogoutAll handles POST /auth/logout-all (requires auth)
func (h *Handler) LogoutAll(w http.ResponseWriter, r *http.Request) {
    userID := r.Context().Value(UserKey).(uuid.UUID)

    if err := h.service.LogoutAllDevices(r.Context(), userID); err != nil {
        slog.ErrorContext(r.Context(), "logout all failed", "error", err)
        utils.InternalServerError(w, "Logout failed")
        return
    }

    utils.WriteSuccess(w, http.StatusOK, map[string]bool{"logged_out": true})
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
    // Check X-Forwarded-For first (when behind proxy)
    if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
        parts := strings.Split(xff, ",")
        return strings.TrimSpace(parts[0])
    }
    // Fall back to RemoteAddr
    ip := r.RemoteAddr
    if idx := strings.LastIndex(ip, ":"); idx != -1 {
        ip = ip[:idx]
    }
    return ip
}
```

### SQLC Queries

```sql
-- queries/users.sql

-- name: UpsertUserFromGoogle :one
INSERT INTO users (id, google_id, email, name, picture_url, created_at, updated_at)
VALUES (gen_random_uuid(), $1, $2, $3, $4, NOW(), NOW())
ON CONFLICT (google_id) DO UPDATE SET
    email = EXCLUDED.email,
    name = EXCLUDED.name,
    picture_url = EXCLUDED.picture_url,
    updated_at = NOW()
RETURNING *;

-- name: GetUserByID :one
SELECT * FROM users WHERE id = $1;

-- name: GetUserByGoogleID :one
SELECT * FROM users WHERE google_id = $1;
```

```sql
-- queries/sessions.sql

-- name: CreateSession :one
INSERT INTO sessions (id, user_id, device_name, device_type, ip_address, user_agent, last_used_at, created_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, NOW())
RETURNING *;

-- name: GetSession :one
SELECT * FROM sessions WHERE id = $1;

-- name: UpdateSessionLastUsed :exec
UPDATE sessions SET last_used_at = NOW(), ip_address = $2 WHERE id = $1;

-- name: RevokeSession :exec
UPDATE sessions SET revoked_at = NOW() WHERE id = $1;

-- name: RevokeAllUserSessions :exec
UPDATE sessions SET revoked_at = NOW() WHERE user_id = $1 AND revoked_at IS NULL;

-- name: GetActiveSessions :many
SELECT * FROM sessions 
WHERE user_id = $1 AND revoked_at IS NULL 
ORDER BY last_used_at DESC;
```

```sql
-- queries/refresh_tokens.sql

-- name: CreateRefreshToken :exec
INSERT INTO refresh_tokens (id, session_id, family_id, token_hash, expires_at, revoked, created_at)
VALUES ($1, $2, $3, $4, $5, $6, NOW());

-- name: GetActiveRefreshTokens :many
SELECT * FROM refresh_tokens 
WHERE revoked = false AND expires_at > NOW();

-- name: RevokeRefreshToken :exec
UPDATE refresh_tokens SET revoked = true WHERE id = $1;

-- name: RevokeTokenFamily :exec
UPDATE refresh_tokens SET revoked = true WHERE family_id = $1;
```

---

## 6. Google OAuth (Flutter Mobile)

### Platform Setup

#### Android Configuration

1. **Google Cloud Console Setup:**
   - Create OAuth 2.0 Client ID for Android
   - Add SHA-1 fingerprints (debug and release)
   - Package name must match `applicationId` in `build.gradle`

2. **Get SHA-1 fingerprints:**
   ```bash
   # Debug
   keytool -list -v -keystore ~/.android/debug.keystore -alias androiddebugkey -storepass android -keypass android
   
   # Release
   keytool -list -v -keystore your-release-key.keystore -alias your-alias
   ```

3. **No `google-services.json` required** for basic Google Sign-In (only needed for Firebase).

#### iOS Configuration

1. **Google Cloud Console Setup:**
   - Create OAuth 2.0 Client ID for iOS
   - Bundle ID must match your app

2. **Add URL Scheme to `Info.plist`:**
   ```xml
   <key>CFBundleURLTypes</key>
   <array>
     <dict>
       <key>CFBundleURLSchemes</key>
       <array>
         <!-- Reversed client ID -->
         <string>com.googleusercontent.apps.YOUR_CLIENT_ID</string>
       </array>
     </dict>
   </array>
   <key>GIDClientID</key>
   <string>YOUR_CLIENT_ID.apps.googleusercontent.com</string>
   ```

### Auth Service

```dart
import 'package:google_sign_in/google_sign_in.dart';

/// Service for Google Sign-In authentication
class GoogleAuthService {
  final GoogleSignIn _googleSignIn = GoogleSignIn.instance;
  
  /// Server client ID for backend verification
  final String _serverClientId;
  
  GoogleAuthService({required String serverClientId})
      : _serverClientId = serverClientId;

  /// Initialize Google Sign-In
  /// Call once at app startup
  Future<void> initialize() async {
    await _googleSignIn.initialize(
      serverClientId: _serverClientId,
      scopes: const ['email', 'profile'],
    );
  }

  /// Stream of authentication events
  Stream<GoogleSignInAuthenticationEvent> get authEvents =>
      _googleSignIn.authenticationEvents;

  /// Attempt silent sign-in (session restore)
  Future<void> attemptSilentSignIn() async {
    await _googleSignIn.attemptLightweightAuthentication();
  }

  /// Interactive sign-in
  Future<GoogleSignInResult?> signIn() async {
    try {
      await _googleSignIn.authenticate();
      // Result comes via authEvents stream
      return null;
    } on GoogleSignInException catch (e) {
      if (e.code == GoogleSignInExceptionCode.canceled) {
        return GoogleSignInResult.cancelled();
      }
      return GoogleSignInResult.error(e.toString());
    }
  }

  /// Sign out (keeps Google account linked)
  Future<void> signOut() async {
    await _googleSignIn.signOut();
  }

  /// Disconnect (revokes app access)
  Future<void> disconnect() async {
    await _googleSignIn.disconnect();
  }

  /// Check if sign-in is supported on this device
  bool get supportsSignIn => _googleSignIn.supportsAuthenticate();
}

/// Result of a sign-in attempt
sealed class GoogleSignInResult {
  const GoogleSignInResult();
  
  factory GoogleSignInResult.cancelled() = GoogleSignInCancelled;
  factory GoogleSignInResult.error(String message) = GoogleSignInError;
}

class GoogleSignInCancelled extends GoogleSignInResult {
  const GoogleSignInCancelled();
}

class GoogleSignInError extends GoogleSignInResult {
  final String message;
  const GoogleSignInError(this.message);
}
```

### Auth Controller (Riverpod)

```dart
import 'dart:async';
import 'package:riverpod_annotation/riverpod_annotation.dart';

part 'auth_controller.g.dart';

/// Authentication state
sealed class AuthState {
  const AuthState();
}

class AuthInitial extends AuthState {
  const AuthInitial();
}

class AuthLoading extends AuthState {
  const AuthLoading();
}

class AuthAuthenticated extends AuthState {
  final User user;
  final String accessToken;
  final DateTime expiresAt;
  
  const AuthAuthenticated({
    required this.user,
    required this.accessToken,
    required this.expiresAt,
  });
}

class AuthUnauthenticated extends AuthState {
  const AuthUnauthenticated();
}

class AuthError extends AuthState {
  final String message;
  const AuthError(this.message);
}

/// User model
class User {
  final String id;
  final String email;
  final String name;
  final String? pictureUrl;
  
  const User({
    required this.id,
    required this.email,
    required this.name,
    this.pictureUrl,
  });
  
  factory User.fromJson(Map<String, dynamic> json) => User(
    id: json['id'] as String,
    email: json['email'] as String,
    name: json['name'] as String,
    pictureUrl: json['picture_url'] as String?,
  );
}

@riverpod
class AuthController extends _$AuthController {
  StreamSubscription? _googleAuthSub;

  @override
  Future<AuthState> build() async {
    // Clean up on dispose
    ref.onDispose(() {
      _googleAuthSub?.cancel();
    });

    // Listen to Google Sign-In events
    _listenToGoogleAuth();

    // Try to restore session from secure storage
    return _restoreSession();
  }

  void _listenToGoogleAuth() {
    final googleAuth = ref.read(googleAuthServiceProvider);
    
    _googleAuthSub = googleAuth.authEvents.listen((event) async {
      switch (event) {
        case GoogleSignInAuthenticationEventSignIn(:final user):
          await _handleGoogleSignIn(user);
        case GoogleSignInAuthenticationEventSignOut():
          await _handleSignOut();
      }
    });
  }

  Future<AuthState> _restoreSession() async {
    final storage = ref.read(secureTokenStorageProvider);
    
    // Check for stored refresh token
    final refreshToken = await storage.readRefreshToken();
    if (refreshToken == null) {
      return const AuthUnauthenticated();
    }

    // Try to refresh tokens
    try {
      final api = ref.read(authApiProvider);
      final response = await api.refreshTokens(refreshToken);
      
      await storage.storeTokens(
        accessToken: response.accessToken,
        refreshToken: response.refreshToken,
        accessExpiry: DateTime.now().add(
          Duration(seconds: response.expiresIn),
        ),
      );

      return AuthAuthenticated(
        user: User.fromJson(response.user),
        accessToken: response.accessToken,
        expiresAt: DateTime.now().add(Duration(seconds: response.expiresIn)),
      );
    } catch (e) {
      // Refresh failed, try silent Google sign-in
      final googleAuth = ref.read(googleAuthServiceProvider);
      await googleAuth.attemptSilentSignIn();
      
      // If silent sign-in succeeds, _handleGoogleSignIn will be called
      // For now, return unauthenticated
      return const AuthUnauthenticated();
    }
  }

  Future<void> _handleGoogleSignIn(GoogleSignInUser user) async {
    state = const AsyncData(AuthLoading());

    try {
      final idToken = user.authentication.idToken;
      if (idToken == null) {
        state = const AsyncData(AuthError('Failed to get Google ID token'));
        return;
      }

      // Exchange ID token with backend
      final api = ref.read(authApiProvider);
      final response = await api.googleAuth(idToken);

      // Store tokens securely
      final storage = ref.read(secureTokenStorageProvider);
      await storage.storeTokens(
        accessToken: response.accessToken,
        refreshToken: response.refreshToken,
        accessExpiry: DateTime.now().add(
          Duration(seconds: response.expiresIn),
        ),
      );

      state = AsyncData(AuthAuthenticated(
        user: User.fromJson(response.user),
        accessToken: response.accessToken,
        expiresAt: DateTime.now().add(Duration(seconds: response.expiresIn)),
      ));
    } catch (e) {
      state = AsyncData(AuthError(e.toString()));
    }
  }

  Future<void> _handleSignOut() async {
    final storage = ref.read(secureTokenStorageProvider);
    await storage.clearTokens();
    state = const AsyncData(AuthUnauthenticated());
  }

  /// Trigger interactive Google sign-in
  Future<void> signIn() async {
    final googleAuth = ref.read(googleAuthServiceProvider);
    
    if (!googleAuth.supportsSignIn) {
      state = const AsyncData(AuthError('Google Sign-In not supported'));
      return;
    }

    state = const AsyncData(AuthLoading());
    
    final result = await googleAuth.signIn();
    if (result != null) {
      switch (result) {
        case GoogleSignInCancelled():
          state = const AsyncData(AuthUnauthenticated());
        case GoogleSignInError(:final message):
          state = AsyncData(AuthError(message));
      }
    }
    // Success is handled via authEvents stream
  }

  /// Sign out from Milo and Google
  Future<void> signOut() async {
    try {
      // Call backend logout
      final api = ref.read(authApiProvider);
      final storage = ref.read(secureTokenStorageProvider);
      final accessToken = await storage.readAccessToken();
      
      if (accessToken != null) {
        await api.logout(accessToken);
      }
    } catch (e) {
      // Continue with local logout even if backend fails
    }

    // Clear local tokens
    final storage = ref.read(secureTokenStorageProvider);
    await storage.clearTokens();

    // Sign out from Google
    final googleAuth = ref.read(googleAuthServiceProvider);
    await googleAuth.signOut();

    state = const AsyncData(AuthUnauthenticated());
  }
}

/// Provider for current access token (convenience)
@riverpod
String? accessToken(Ref ref) {
  final auth = ref.watch(authControllerProvider).valueOrNull;
  if (auth is AuthAuthenticated) {
    return auth.accessToken;
  }
  return null;
}

/// Provider to check if user is authenticated
@riverpod
bool isAuthenticated(Ref ref) {
  final auth = ref.watch(authControllerProvider).valueOrNull;
  return auth is AuthAuthenticated;
}
```

### Auth API Client

```dart
import 'package:dio/dio.dart';

/// API client for authentication endpoints
class AuthApi {
  final Dio _dio;

  AuthApi(this._dio);

  /// Exchange Google ID token for Milo tokens
  Future<AuthResponse> googleAuth(String idToken) async {
    final response = await _dio.post(
      '/auth/google',
      data: {'id_token': idToken},
    );
    
    return AuthResponse.fromJson(response.data['data']);
  }

  /// Refresh tokens using refresh token
  Future<AuthResponse> refreshTokens(String refreshToken) async {
    final response = await _dio.post(
      '/auth/refresh',
      data: {'refresh_token': refreshToken},
    );
    
    return AuthResponse.fromJson(response.data['data']);
  }

  /// Logout current session
  Future<void> logout(String accessToken) async {
    await _dio.post(
      '/auth/logout',
      options: Options(
        headers: {'Authorization': 'Bearer $accessToken'},
      ),
    );
  }
}

class AuthResponse {
  final String accessToken;
  final String refreshToken;
  final int expiresIn;
  final Map<String, dynamic> user;

  AuthResponse({
    required this.accessToken,
    required this.refreshToken,
    required this.expiresIn,
    required this.user,
  });

  factory AuthResponse.fromJson(Map<String, dynamic> json) => AuthResponse(
    accessToken: json['access_token'] as String,
    refreshToken: json['refresh_token'] as String,
    expiresIn: json['expires_in'] as int,
    user: json['user'] as Map<String, dynamic>,
  );
}
```

---

## 7. Provider OAuth Architecture

### Provider OAuth vs Google OAuth

| Aspect | Google OAuth | Provider OAuth (AniList/Trakt) |
|--------|--------------|-------------------------------|
| **SDK** | Native SDK (google_sign_in) | WebView (flutter_web_auth_2) |
| **Token recipient** | Backend verifies ID token | Backend exchanges code |
| **Token storage** | Milo JWT only | Provider tokens encrypted in DB |
| **Refresh** | Google handles on device | Backend refreshes provider tokens |
| **Purpose** | User identity | Data sync integration |

### Provider OAuth Flow

```
┌─────────────────────────────────────────────────────────────────────────────┐
│                       Provider OAuth Flow                                    │
├─────────────────────────────────────────────────────────────────────────────┤
│                                                                             │
│  ┌─────────────┐    ┌─────────────┐    ┌─────────────┐                     │
│  │   Flutter   │    │  Go Backend │    │  Provider   │                     │
│  │     App     │    │             │    │  (AniList)  │                     │
│  └──────┬──────┘    └──────┬──────┘    └──────┬──────┘                     │
│         │                  │                  │                            │
│         │ 1. GET /providers/anilist/auth      │                            │
│         │    (with Bearer token)              │                            │
│         │─────────────────▶│                  │                            │
│         │                  │                  │                            │
│         │                  │ 2. Generate state│                            │
│         │                  │    Store in DB   │                            │
│         │                  │                  │                            │
│         │ 3. {auth_url, state}                │                            │
│         │◀─────────────────│                  │                            │
│         │                  │                  │                            │
│         │ 4. flutter_web_auth_2               │                            │
│         │    (Chrome Custom Tab)              │                            │
│         │─────────────────────────────────────▶                            │
│         │                  │                  │                            │
│         │ 5. User authorizes                  │                            │
│         │◀────────────────────────────────────│                            │
│         │                  │                  │                            │
│         │ 6. Redirect: milo://oauth/anilist?code=...&state=...             │
│         │◀─────────────────────────────────────                            │
│         │                  │                  │                            │
│         │ 7. POST /providers/anilist/callback │                            │
│         │    {code, state}                    │                            │
│         │─────────────────▶│                  │                            │
│         │                  │                  │                            │
│         │                  │ 8. Validate state│                            │
│         │                  │    (get & delete)│                            │
│         │                  │                  │                            │
│         │                  │ 9. Exchange code │                            │
│         │                  │─────────────────▶│                            │
│         │                  │                  │                            │
│         │                  │ 10. Tokens       │                            │
│         │                  │◀─────────────────│                            │
│         │                  │                  │                            │
│         │                  │ 11. Fetch profile│                            │
│         │                  │─────────────────▶│                            │
│         │                  │                  │                            │
│         │                  │ 12. Profile data │                            │
│         │                  │◀─────────────────│                            │
│         │                  │                  │                            │
│         │                  │ 13. Encrypt &    │                            │
│         │                  │     store tokens │                            │
│         │                  │                  │                            │
│         │ 14. {connected: true, username}     │                            │
│         │◀─────────────────│                  │                            │
│         │                  │                  │                            │
└─────────────────────────────────────────────────────────────────────────────┘
```

### Provider Service Interface

```go
package providers

import (
    "context"

    "github.com/google/uuid"
)

// Service defines the provider OAuth interface
type Service interface {
    // Auth URL generation
    GetAuthURL(ctx context.Context, userID uuid.UUID, provider string) (*AuthURLResponse, error)

    // Callback handling
    HandleCallback(ctx context.Context, userID uuid.UUID, provider, code, state string) (*ProviderConnection, error)

    // Token management
    GetValidToken(ctx context.Context, userID uuid.UUID, provider string) (string, error)
    RefreshToken(ctx context.Context, userID uuid.UUID, provider string) error
    
    // Connection management
    DisconnectProvider(ctx context.Context, userID uuid.UUID, provider string) error
    ListConnections(ctx context.Context, userID uuid.UUID) ([]ProviderConnection, error)
}

type AuthURLResponse struct {
    AuthURL string `json:"auth_url"`
    State   string `json:"state"`
}

type ProviderConnection struct {
    Provider    string  `json:"provider"`
    Username    string  `json:"username"`
    ConnectedAt string  `json:"connected_at"`
    ExpiresAt   *string `json:"expires_at,omitempty"`
}
```

### Provider Configuration

```go
package providers

type ProviderConfig struct {
    ClientID     string
    ClientSecret string
    AuthURL      string
    TokenURL     string
    RedirectURI  string
    Scopes       []string
    UsesJSON     bool   // Token endpoint uses JSON vs form-encoded
}

func LoadProviderConfigs() map[string]ProviderConfig {
    return map[string]ProviderConfig{
        "anilist": {
            ClientID:     os.Getenv("ANILIST_CLIENT_ID"),
            ClientSecret: os.Getenv("ANILIST_CLIENT_SECRET"),
            AuthURL:      "https://anilist.co/api/v2/oauth/authorize",
            TokenURL:     "https://anilist.co/api/v2/oauth/token",
            RedirectURI:  "milo://oauth/anilist",
            Scopes:       []string{}, // AniList has no scopes
            UsesJSON:     true,
        },
        "trakt": {
            ClientID:     os.Getenv("TRAKT_CLIENT_ID"),
            ClientSecret: os.Getenv("TRAKT_CLIENT_SECRET"),
            AuthURL:      "https://trakt.tv/oauth/authorize",
            TokenURL:     "https://api.trakt.tv/oauth/token",
            RedirectURI:  "milo://oauth/trakt",
            Scopes:       []string{},
            UsesJSON:     true, // Trakt accepts JSON body
        },
    }
}
```

---

## 8. AniList OAuth Implementation

### AniList OAuth Characteristics

| Aspect | Value |
|--------|-------|
| **Auth URL** | `https://anilist.co/api/v2/oauth/authorize` |
| **Token URL** | `https://anilist.co/api/v2/oauth/token` |
| **Token format** | JSON request/response |
| **Access token lifetime** | ~1 year |
| **Refresh tokens** | Not supported |
| **Scopes** | None (full access) |
| **PKCE** | Not supported |
| **API** | GraphQL at `https://graphql.anilist.co` |

### Go Implementation

```go
package providers

import (
    "bytes"
    "context"
    "encoding/json"
    "fmt"
    "net/http"
    "net/url"
    "time"

    "github.com/google/uuid"
)

// AniList token exchange request (JSON body)
type anilistTokenRequest struct {
    GrantType    string `json:"grant_type"`
    ClientID     string `json:"client_id"`
    ClientSecret string `json:"client_secret"`
    RedirectURI  string `json:"redirect_uri"`
    Code         string `json:"code"`
}

// AniList token response
type anilistTokenResponse struct {
    TokenType   string `json:"token_type"`
    ExpiresIn   int    `json:"expires_in"`
    AccessToken string `json:"access_token"`
}

func (s *providerService) exchangeAniListCode(ctx context.Context, code string) (*TokenData, error) {
    cfg := s.configs["anilist"]

    reqBody := anilistTokenRequest{
        GrantType:    "authorization_code",
        ClientID:     cfg.ClientID,
        ClientSecret: cfg.ClientSecret,
        RedirectURI:  cfg.RedirectURI,
        Code:         code,
    }

    jsonBody, err := json.Marshal(reqBody)
    if err != nil {
        return nil, err
    }

    req, err := http.NewRequestWithContext(ctx, "POST", cfg.TokenURL, bytes.NewReader(jsonBody))
    if err != nil {
        return nil, err
    }
    req.Header.Set("Content-Type", "application/json")
    req.Header.Set("Accept", "application/json")

    resp, err := s.httpClient.Do(req)
    if err != nil {
        return nil, fmt.Errorf("token request failed: %w", err)
    }
    defer resp.Body.Close()

    if resp.StatusCode != http.StatusOK {
        return nil, fmt.Errorf("token request failed: status %d", resp.StatusCode)
    }

    var tokenResp anilistTokenResponse
    if err := json.NewDecoder(resp.Body).Decode(&tokenResp); err != nil {
        return nil, fmt.Errorf("decode token response: %w", err)
    }

    return &TokenData{
        AccessToken:  tokenResp.AccessToken,
        RefreshToken: nil, // AniList doesn't provide refresh tokens
        ExpiresAt:    time.Now().Add(time.Duration(tokenResp.ExpiresIn) * time.Second),
    }, nil
}

// AniList GraphQL query for user profile
const anilistViewerQuery = `
query {
    Viewer {
        id
        name
        avatar {
            large
        }
    }
}
`

type anilistViewerResponse struct {
    Data struct {
        Viewer struct {
            ID     int    `json:"id"`
            Name   string `json:"name"`
            Avatar struct {
                Large string `json:"large"`
            } `json:"avatar"`
        } `json:"Viewer"`
    } `json:"data"`
}

func (s *providerService) fetchAniListProfile(ctx context.Context, accessToken string) (*ProviderProfile, error) {
    reqBody, _ := json.Marshal(map[string]string{"query": anilistViewerQuery})

    req, err := http.NewRequestWithContext(ctx, "POST", "https://graphql.anilist.co", bytes.NewReader(reqBody))
    if err != nil {
        return nil, err
    }
    req.Header.Set("Authorization", "Bearer "+accessToken)
    req.Header.Set("Content-Type", "application/json")
    req.Header.Set("Accept", "application/json")

    resp, err := s.httpClient.Do(req)
    if err != nil {
        return nil, err
    }
    defer resp.Body.Close()

    if resp.StatusCode != http.StatusOK {
        return nil, fmt.Errorf("profile request failed: status %d", resp.StatusCode)
    }

    var viewerResp anilistViewerResponse
    if err := json.NewDecoder(resp.Body).Decode(&viewerResp); err != nil {
        return nil, err
    }

    return &ProviderProfile{
        ID:       fmt.Sprintf("%d", viewerResp.Data.Viewer.ID),
        Username: viewerResp.Data.Viewer.Name,
        Avatar:   viewerResp.Data.Viewer.Avatar.Large,
    }, nil
}
```

### Flutter Implementation

```dart
import 'package:flutter_web_auth_2/flutter_web_auth_2.dart';

class AniListAuthService {
  final String _baseUrl;
  final Dio _dio;

  AniListAuthService({
    required String baseUrl,
    required Dio dio,
  })  : _baseUrl = baseUrl,
        _dio = dio;

  /// Start AniList OAuth flow
  Future<ProviderConnectionResult> connect() async {
    try {
      // 1. Get auth URL from backend
      final authResponse = await _dio.get('/providers/anilist/auth');
      final authUrl = authResponse.data['data']['auth_url'] as String;
      final state = authResponse.data['data']['state'] as String;

      // 2. Open OAuth in browser
      final callbackUrl = await FlutterWebAuth2.authenticate(
        url: authUrl,
        callbackUrlScheme: 'milo',
        options: const FlutterWebAuth2Options(
          preferEphemeral: true,
        ),
      );

      // 3. Parse callback
      final uri = Uri.parse(callbackUrl);
      final code = uri.queryParameters['code'];
      final returnedState = uri.queryParameters['state'];

      if (code == null) {
        return ProviderConnectionResult.error('No authorization code received');
      }

      // 4. Validate state matches
      if (returnedState != state) {
        return ProviderConnectionResult.error('Invalid OAuth state');
      }

      // 5. Send to backend for token exchange
      final callbackResponse = await _dio.post(
        '/providers/anilist/callback',
        data: {
          'code': code,
          'state': state,
        },
      );

      final connection = ProviderConnection.fromJson(
        callbackResponse.data['data'],
      );

      return ProviderConnectionResult.success(connection);
    } on DioException catch (e) {
      return ProviderConnectionResult.error(
        e.response?.data?['error']?['message'] ?? 'Connection failed',
      );
    } catch (e) {
      if (e.toString().contains('CANCELED')) {
        return ProviderConnectionResult.cancelled();
      }
      return ProviderConnectionResult.error(e.toString());
    }
  }
}

/// Result of provider connection attempt
sealed class ProviderConnectionResult {
  const ProviderConnectionResult();
  
  factory ProviderConnectionResult.success(ProviderConnection connection) = 
      ProviderConnectionSuccess;
  factory ProviderConnectionResult.cancelled() = ProviderConnectionCancelled;
  factory ProviderConnectionResult.error(String message) = 
      ProviderConnectionError;
}

class ProviderConnectionSuccess extends ProviderConnectionResult {
  final ProviderConnection connection;
  const ProviderConnectionSuccess(this.connection);
}

class ProviderConnectionCancelled extends ProviderConnectionResult {
  const ProviderConnectionCancelled();
}

class ProviderConnectionError extends ProviderConnectionResult {
  final String message;
  const ProviderConnectionError(this.message);
}

class ProviderConnection {
  final String provider;
  final String username;
  final DateTime connectedAt;
  final DateTime? expiresAt;

  const ProviderConnection({
    required this.provider,
    required this.username,
    required this.connectedAt,
    this.expiresAt,
  });

  factory ProviderConnection.fromJson(Map<String, dynamic> json) =>
      ProviderConnection(
        provider: json['provider'] as String,
        username: json['username'] as String,
        connectedAt: DateTime.parse(json['connected_at'] as String),
        expiresAt: json['expires_at'] != null
            ? DateTime.parse(json['expires_at'] as String)
            : null,
      );
}
```

### Android Manifest for AniList Callback

```xml
<!-- android/app/src/main/AndroidManifest.xml -->
<activity
    android:name="com.linusu.flutter_web_auth_2.CallbackActivity"
    android:exported="true"
    android:taskAffinity="">
    <intent-filter android:label="flutter_web_auth_2">
        <action android:name="android.intent.action.VIEW" />
        <category android:name="android.intent.category.DEFAULT" />
        <category android:name="android.intent.category.BROWSABLE" />
        <data android:scheme="milo" android:host="oauth" android:path="/anilist" />
    </intent-filter>
</activity>
```

---

## 9. Trakt OAuth Implementation

### Trakt OAuth Characteristics

| Aspect | Value |
|--------|-------|
| **Auth URL** | `https://trakt.tv/oauth/authorize` |
| **Token URL** | `https://api.trakt.tv/oauth/token` |
| **Token format** | JSON request/response |
| **Access token lifetime** | ~90 days |
| **Refresh tokens** | Supported |
| **Scopes** | None required |
| **PKCE** | Not confirmed |
| **API headers** | `trakt-api-key`, `trakt-api-version: 2` |

### Go Implementation

```go
package providers

import (
    "bytes"
    "context"
    "encoding/json"
    "fmt"
    "net/http"
    "time"
)

// Trakt token response
type traktTokenResponse struct {
    AccessToken  string `json:"access_token"`
    TokenType    string `json:"token_type"`
    ExpiresIn    int    `json:"expires_in"`
    RefreshToken string `json:"refresh_token"`
    Scope        string `json:"scope"`
    CreatedAt    int64  `json:"created_at"`
}

func (s *providerService) exchangeTraktCode(ctx context.Context, code string) (*TokenData, error) {
    cfg := s.configs["trakt"]

    // Trakt accepts JSON body
    payload := map[string]string{
        "code":          code,
        "client_id":     cfg.ClientID,
        "client_secret": cfg.ClientSecret,
        "redirect_uri":  cfg.RedirectURI,
        "grant_type":    "authorization_code",
    }

    body, err := json.Marshal(payload)
    if err != nil {
        return nil, err
    }

    req, err := http.NewRequestWithContext(ctx, "POST", cfg.TokenURL, bytes.NewReader(body))
    if err != nil {
        return nil, err
    }
    req.Header.Set("Content-Type", "application/json")
    req.Header.Set("Accept", "application/json")

    resp, err := s.httpClient.Do(req)
    if err != nil {
        return nil, fmt.Errorf("token request failed: %w", err)
    }
    defer resp.Body.Close()

    if resp.StatusCode != http.StatusOK {
        return nil, fmt.Errorf("token request failed: status %d", resp.StatusCode)
    }

    var tokenResp traktTokenResponse
    if err := json.NewDecoder(resp.Body).Decode(&tokenResp); err != nil {
        return nil, fmt.Errorf("decode token response: %w", err)
    }

    refreshToken := &tokenResp.RefreshToken

    return &TokenData{
        AccessToken:  tokenResp.AccessToken,
        RefreshToken: refreshToken,
        ExpiresAt:    time.Unix(tokenResp.CreatedAt, 0).Add(time.Duration(tokenResp.ExpiresIn) * time.Second),
    }, nil
}

func (s *providerService) refreshTraktToken(ctx context.Context, refreshToken string) (*TokenData, error) {
    cfg := s.configs["trakt"]

    payload := map[string]string{
        "refresh_token": refreshToken,
        "client_id":     cfg.ClientID,
        "client_secret": cfg.ClientSecret,
        "redirect_uri":  cfg.RedirectURI,
        "grant_type":    "refresh_token",
    }

    body, err := json.Marshal(payload)
    if err != nil {
        return nil, err
    }

    req, err := http.NewRequestWithContext(ctx, "POST", cfg.TokenURL, bytes.NewReader(body))
    if err != nil {
        return nil, err
    }
    req.Header.Set("Content-Type", "application/json")
    req.Header.Set("Accept", "application/json")

    resp, err := s.httpClient.Do(req)
    if err != nil {
        return nil, err
    }
    defer resp.Body.Close()

    if resp.StatusCode != http.StatusOK {
        return nil, fmt.Errorf("refresh failed: status %d", resp.StatusCode)
    }

    var tokenResp traktTokenResponse
    if err := json.NewDecoder(resp.Body).Decode(&tokenResp); err != nil {
        return nil, err
    }

    newRefreshToken := &tokenResp.RefreshToken

    return &TokenData{
        AccessToken:  tokenResp.AccessToken,
        RefreshToken: newRefreshToken,
        ExpiresAt:    time.Unix(tokenResp.CreatedAt, 0).Add(time.Duration(tokenResp.ExpiresIn) * time.Second),
    }, nil
}

// Trakt user settings response
type traktSettingsResponse struct {
    User struct {
        Username string `json:"username"`
        IDs      struct {
            Slug string `json:"slug"`
            UUID string `json:"uuid"`
        } `json:"ids"`
        Images struct {
            Avatar struct {
                Full string `json:"full"`
            } `json:"avatar"`
        } `json:"images"`
    } `json:"user"`
}

func (s *providerService) fetchTraktProfile(ctx context.Context, accessToken string) (*ProviderProfile, error) {
    cfg := s.configs["trakt"]

    req, err := http.NewRequestWithContext(ctx, "GET", "https://api.trakt.tv/users/settings", nil)
    if err != nil {
        return nil, err
    }
    
    // Trakt requires these headers
    req.Header.Set("Authorization", "Bearer "+accessToken)
    req.Header.Set("trakt-api-key", cfg.ClientID)
    req.Header.Set("trakt-api-version", "2")
    req.Header.Set("Content-Type", "application/json")

    resp, err := s.httpClient.Do(req)
    if err != nil {
        return nil, err
    }
    defer resp.Body.Close()

    if resp.StatusCode != http.StatusOK {
        return nil, fmt.Errorf("profile request failed: status %d", resp.StatusCode)
    }

    var settings traktSettingsResponse
    if err := json.NewDecoder(resp.Body).Decode(&settings); err != nil {
        return nil, err
    }

    return &ProviderProfile{
        ID:       settings.User.IDs.UUID,
        Username: settings.User.Username,
        Avatar:   settings.User.Images.Avatar.Full,
    }, nil
}
```

### Flutter Implementation

```dart
class TraktAuthService {
  final Dio _dio;

  TraktAuthService({required Dio dio}) : _dio = dio;

  /// Start Trakt OAuth flow
  Future<ProviderConnectionResult> connect() async {
    try {
      // 1. Get auth URL from backend
      final authResponse = await _dio.get('/providers/trakt/auth');
      final authUrl = authResponse.data['data']['auth_url'] as String;
      final state = authResponse.data['data']['state'] as String;

      // 2. Open OAuth in browser
      final callbackUrl = await FlutterWebAuth2.authenticate(
        url: authUrl,
        callbackUrlScheme: 'milo',
        options: const FlutterWebAuth2Options(
          preferEphemeral: true,
        ),
      );

      // 3. Parse callback
      final uri = Uri.parse(callbackUrl);
      final code = uri.queryParameters['code'];
      final returnedState = uri.queryParameters['state'];

      if (code == null) {
        return ProviderConnectionResult.error('No authorization code received');
      }

      if (returnedState != state) {
        return ProviderConnectionResult.error('Invalid OAuth state');
      }

      // 4. Send to backend
      final callbackResponse = await _dio.post(
        '/providers/trakt/callback',
        data: {
          'code': code,
          'state': state,
        },
      );

      final connection = ProviderConnection.fromJson(
        callbackResponse.data['data'],
      );

      return ProviderConnectionResult.success(connection);
    } on DioException catch (e) {
      return ProviderConnectionResult.error(
        e.response?.data?['error']?['message'] ?? 'Connection failed',
      );
    } catch (e) {
      if (e.toString().contains('CANCELED')) {
        return ProviderConnectionResult.cancelled();
      }
      return ProviderConnectionResult.error(e.toString());
    }
  }
}
```

### Trakt Manifest Entry

```xml
<!-- android/app/src/main/AndroidManifest.xml -->
<activity
    android:name="com.linusu.flutter_web_auth_2.CallbackActivity"
    android:exported="true"
    android:taskAffinity="">
    <intent-filter android:label="flutter_web_auth_2">
        <action android:name="android.intent.action.VIEW" />
        <category android:name="android.intent.category.DEFAULT" />
        <category android:name="android.intent.category.BROWSABLE" />
        <data android:scheme="milo" android:host="oauth" android:path="/trakt" />
    </intent-filter>
</activity>
```

---

## 10. Session Management

### Session Architecture

```
┌─────────────────────────────────────────────────────────────────────────────┐
│                        Session Management                                    │
├─────────────────────────────────────────────────────────────────────────────┤
│                                                                             │
│  User "Alice"                                                               │
│  ┌────────────────────────────────────────────────────────────────────┐    │
│  │                                                                    │    │
│  │  Session 1 (Android Phone)                                        │    │
│  │  ├─ created: 2026-03-15 10:00                                     │    │
│  │  ├─ last_used: 2026-04-03 14:30                                   │    │
│  │  ├─ ip: 192.168.1.100                                             │    │
│  │  └─ Refresh Tokens (family: abc-123)                              │    │
│  │      ├─ RT v1 [revoked]                                           │    │
│  │      ├─ RT v2 [revoked]                                           │    │
│  │      └─ RT v3 [active] expires: 2026-05-03                        │    │
│  │                                                                    │    │
│  │  Session 2 (Android Tablet)                                       │    │
│  │  ├─ created: 2026-03-20 09:00                                     │    │
│  │  ├─ last_used: 2026-04-01 11:00                                   │    │
│  │  ├─ ip: 192.168.1.101                                             │    │
│  │  └─ Refresh Tokens (family: def-456)                              │    │
│  │      └─ RT v1 [active] expires: 2026-05-01                        │    │
│  │                                                                    │    │
│  └────────────────────────────────────────────────────────────────────┘    │
│                                                                             │
│  Operations:                                                                │
│  ─────────────────────────────────────────────────────────────────────     │
│  • View active sessions: GET /auth/sessions                                 │
│  • Logout current: POST /auth/logout                                        │
│  • Logout specific: POST /auth/sessions/{id}/revoke                        │
│  • Logout all: POST /auth/logout-all                                        │
│                                                                             │
└─────────────────────────────────────────────────────────────────────────────┘
```

### Session Service

```go
package auth

import (
    "context"
    "time"

    "github.com/google/uuid"
)

// SessionInfo represents a user session for display
type SessionInfo struct {
    ID         string    `json:"id"`
    DeviceName string    `json:"device_name"`
    DeviceType string    `json:"device_type"`
    IPAddress  string    `json:"ip_address"`
    LastUsedAt time.Time `json:"last_used_at"`
    CreatedAt  time.Time `json:"created_at"`
    IsCurrent  bool      `json:"is_current"`
}

// GetActiveSessions returns all active sessions for a user
func (s *authService) GetActiveSessions(ctx context.Context, userID, currentSessionID uuid.UUID) ([]SessionInfo, error) {
    sessions, err := s.repo.GetActiveSessions(ctx, userID)
    if err != nil {
        return nil, err
    }

    result := make([]SessionInfo, len(sessions))
    for i, sess := range sessions {
        result[i] = SessionInfo{
            ID:         sess.ID.String(),
            DeviceName: sess.DeviceName,
            DeviceType: sess.DeviceType,
            IPAddress:  sess.IpAddress.String(),
            LastUsedAt: sess.LastUsedAt,
            CreatedAt:  sess.CreatedAt,
            IsCurrent:  sess.ID == currentSessionID,
        }
    }

    return result, nil
}

// RevokeSession revokes a specific session (logout from device)
func (s *authService) RevokeSession(ctx context.Context, userID, sessionID uuid.UUID) error {
    // Verify session belongs to user
    session, err := s.repo.GetSession(ctx, sessionID)
    if err != nil {
        return ErrSessionNotFound
    }
    if session.UserID != userID {
        return ErrSessionNotFound
    }

    // Revoke session and all its refresh tokens
    if err := s.repo.RevokeSession(ctx, sessionID); err != nil {
        return err
    }

    // Revoke all tokens in the session's families
    return s.repo.RevokeSessionTokens(ctx, sessionID)
}
```

### Session SQLC Queries

```sql
-- queries/sessions.sql

-- name: GetActiveSessions :many
SELECT * FROM sessions 
WHERE user_id = $1 AND revoked_at IS NULL 
ORDER BY last_used_at DESC
LIMIT 10;

-- name: RevokeSessionTokens :exec
UPDATE refresh_tokens 
SET revoked = true 
WHERE session_id = $1;

-- name: CountActiveSessions :one
SELECT COUNT(*) FROM sessions 
WHERE user_id = $1 AND revoked_at IS NULL;

-- name: GetOldestSession :one
SELECT * FROM sessions 
WHERE user_id = $1 AND revoked_at IS NULL 
ORDER BY created_at ASC 
LIMIT 1;
```

### Session Limits

```go
const maxSessionsPerUser = 5

func (s *authService) enforceSessionLimit(ctx context.Context, userID uuid.UUID) error {
    count, err := s.repo.CountActiveSessions(ctx, userID)
    if err != nil {
        return err
    }

    if count >= maxSessionsPerUser {
        // Revoke oldest session
        oldest, err := s.repo.GetOldestSession(ctx, userID)
        if err != nil {
            return err
        }
        
        slog.InfoContext(ctx, "revoking oldest session due to limit",
            "user_id", userID,
            "session_id", oldest.ID,
        )
        
        return s.RevokeSession(ctx, userID, oldest.ID)
    }

    return nil
}
```

### Session Endpoints

```go
// Routes
r.Route("/auth", func(r chi.Router) {
    // Public
    r.Post("/google", authHandler.GoogleAuth)
    r.Post("/refresh", authHandler.Refresh)

    // Protected
    r.Group(func(r chi.Router) {
        r.Use(app.AuthMiddleware)
        r.Post("/logout", authHandler.Logout)
        r.Post("/logout-all", authHandler.LogoutAll)
        r.Get("/sessions", authHandler.ListSessions)
        r.Post("/sessions/{id}/revoke", authHandler.RevokeSession)
    })
})
```

---

## 11. Auth Middleware & Guards

### Go Auth Middleware

```go
package main

import (
    "context"
    "errors"
    "net/http"
    "strings"

    "github.com/golang-jwt/jwt/v5"
    "github.com/google/uuid"
    "github.com/vasujain275/milo/internal/auth"
    "github.com/vasujain275/milo/internal/logging"
    "github.com/vasujain275/milo/internal/utils"
)

func (app *application) AuthMiddleware(next http.Handler) http.Handler {
    return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        // 1. Extract Bearer token
        authHeader := r.Header.Get("Authorization")
        if authHeader == "" {
            utils.Unauthorized(w, "Authorization header required")
            return
        }

        parts := strings.SplitN(authHeader, " ", 2)
        if len(parts) != 2 || parts[0] != "Bearer" {
            utils.Unauthorized(w, "Invalid authorization format")
            return
        }

        tokenString := parts[1]

        // 2. Parse and validate JWT
        parser := jwt.NewParser(
            jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
            jwt.WithIssuer("milo"),
            jwt.WithAudience("milo-api"),
            jwt.WithExpirationRequired(),
        )

        claims := &auth.AccessClaims{}
        token, err := parser.ParseWithClaims(tokenString, claims, func(t *jwt.Token) (interface{}, error) {
            return []byte(app.config.auth.jwtSecret), nil
        })

        if err != nil || !token.Valid {
            switch {
            case errors.Is(err, jwt.ErrTokenExpired):
                utils.Unauthorized(w, "Token expired")
            case errors.Is(err, jwt.ErrTokenMalformed):
                utils.Unauthorized(w, "Invalid token format")
            default:
                utils.Unauthorized(w, "Invalid token")
            }
            return
        }

        // 3. Parse user and session IDs
        userID, err := uuid.Parse(claims.Subject)
        if err != nil {
            utils.Unauthorized(w, "Invalid user ID in token")
            return
        }

        sessionID, err := uuid.Parse(claims.SessionID)
        if err != nil {
            utils.Unauthorized(w, "Invalid session ID in token")
            return
        }

        // 4. Add to context
        ctx := context.WithValue(r.Context(), auth.UserKey, userID)
        ctx = context.WithValue(ctx, auth.SessionKey, sessionID)

        // 5. Enrich logging context
        ctx = logging.With(ctx, "user_id", userID.String())
        ctx = logging.With(ctx, "session_id", sessionID.String())

        // 6. Update session last_used (fire and forget)
        go func() {
            _ = app.authService.UpdateSessionActivity(
                context.Background(),
                sessionID,
                extractIP(r),
            )
        }()

        next.ServeHTTP(w, r.WithContext(ctx))
    })
}
```

### Flutter Auth Interceptor

```dart
import 'dart:async';
import 'package:dio/dio.dart';
import 'package:riverpod/riverpod.dart';

/// Dio interceptor that handles authentication
class AuthInterceptor extends QueuedInterceptor {
  final Ref _ref;
  final Dio _dio;
  
  bool _isRefreshing = false;
  final _refreshCompleter = <Completer<void>>[];

  AuthInterceptor(this._ref, this._dio);

  @override
  void onRequest(RequestOptions options, RequestInterceptorHandler handler) {
    // Skip auth header for auth endpoints
    final isAuthEndpoint = options.path.startsWith('/auth/');
    if (isAuthEndpoint && !options.path.contains('logout')) {
      return handler.next(options);
    }

    // Add Bearer token
    final token = _ref.read(accessTokenProvider);
    if (token != null) {
      options.headers['Authorization'] = 'Bearer $token';
    }

    handler.next(options);
  }

  @override
  void onError(DioException err, ErrorInterceptorHandler handler) async {
    final response = err.response;
    final isUnauthorized = response?.statusCode == 401;
    final alreadyRetried = err.requestOptions.extra['_retried'] == true;

    if (!isUnauthorized || alreadyRetried) {
      return handler.next(err);
    }

    // Token expired, try to refresh
    try {
      await _refreshTokens();

      // Retry original request with new token
      final token = _ref.read(accessTokenProvider);
      if (token == null) {
        return handler.next(err);
      }

      final retryOptions = err.requestOptions;
      retryOptions.extra['_retried'] = true;
      retryOptions.headers['Authorization'] = 'Bearer $token';

      final retryResponse = await _dio.fetch(retryOptions);
      return handler.resolve(retryResponse);
    } catch (e) {
      // Refresh failed, force logout
      await _ref.read(authControllerProvider.notifier).signOut();
      return handler.next(err);
    }
  }

  Future<void> _refreshTokens() async {
    if (_isRefreshing) {
      // Wait for ongoing refresh
      final completer = Completer<void>();
      _refreshCompleter.add(completer);
      return completer.future;
    }

    _isRefreshing = true;

    try {
      final storage = _ref.read(secureTokenStorageProvider);
      final refreshToken = await storage.readRefreshToken();
      
      if (refreshToken == null) {
        throw Exception('No refresh token');
      }

      final api = _ref.read(authApiProvider);
      final response = await api.refreshTokens(refreshToken);

      await storage.storeTokens(
        accessToken: response.accessToken,
        refreshToken: response.refreshToken,
        accessExpiry: DateTime.now().add(
          Duration(seconds: response.expiresIn),
        ),
      );

      // Notify auth controller
      _ref.invalidate(authControllerProvider);

      // Complete all waiting requests
      for (final completer in _refreshCompleter) {
        completer.complete();
      }
      _refreshCompleter.clear();
    } catch (e) {
      // Fail all waiting requests
      for (final completer in _refreshCompleter) {
        completer.completeError(e);
      }
      _refreshCompleter.clear();
      rethrow;
    } finally {
      _isRefreshing = false;
    }
  }
}
```

### Flutter Route Guard (go_router)

```dart
import 'package:go_router/go_router.dart';
import 'package:riverpod/riverpod.dart';

final routerProvider = Provider<GoRouter>((ref) {
  final authState = ref.watch(authControllerProvider);

  return GoRouter(
    initialLocation: '/splash',
    refreshListenable: RouterRefreshStream(
      ref.watch(authControllerProvider.stream),
    ),
    redirect: (context, state) {
      final isLoading = authState.isLoading;
      final auth = authState.valueOrNull;

      final isLoggedIn = auth is AuthAuthenticated;
      final location = state.matchedLocation;

      // Routes that don't require auth
      final publicRoutes = ['/splash', '/login'];
      final isPublicRoute = publicRoutes.contains(location);

      // Still loading, stay on splash
      if (isLoading || auth == null || auth is AuthInitial) {
        return location == '/splash' ? null : '/splash';
      }

      // Not logged in, redirect to login (unless already there)
      if (!isLoggedIn) {
        return isPublicRoute ? null : '/login';
      }

      // Logged in, redirect away from public routes
      if (isLoggedIn && isPublicRoute) {
        return '/home';
      }

      return null;
    },
    routes: [
      GoRoute(
        path: '/splash',
        builder: (_, __) => const SplashScreen(),
      ),
      GoRoute(
        path: '/login',
        builder: (_, __) => const LoginScreen(),
      ),
      ShellRoute(
        builder: (_, __, child) => MainShell(child: child),
        routes: [
          GoRoute(
            path: '/home',
            builder: (_, __) => const HomeScreen(),
          ),
          GoRoute(
            path: '/profile',
            builder: (_, __) => const ProfileScreen(),
            routes: [
              GoRoute(
                path: 'providers',
                builder: (_, __) => const ProvidersScreen(),
              ),
              GoRoute(
                path: 'sessions',
                builder: (_, __) => const SessionsScreen(),
              ),
            ],
          ),
        ],
      ),
    ],
  );
});

/// Converts an async stream to a Listenable for go_router refresh
class RouterRefreshStream extends ChangeNotifier {
  RouterRefreshStream(Stream<AsyncValue<AuthState>> stream) {
    stream.listen((_) => notifyListeners());
  }
}
```

---

## 12. Error Handling

### Auth Error Codes

```go
package auth

// Error codes for auth-related failures
const (
    ErrCodeInvalidToken       = "INVALID_TOKEN"
    ErrCodeTokenExpired       = "TOKEN_EXPIRED"
    ErrCodeTokenReuse         = "TOKEN_REUSE"
    ErrCodeInvalidRefresh     = "INVALID_REFRESH"
    ErrCodeSessionRevoked     = "SESSION_REVOKED"
    ErrCodeInvalidGoogleToken = "INVALID_GOOGLE_TOKEN"
    ErrCodeEmailNotVerified   = "EMAIL_NOT_VERIFIED"
    ErrCodeProviderError      = "PROVIDER_ERROR"
    ErrCodeInvalidState       = "INVALID_OAUTH_STATE"
    ErrCodeStateExpired       = "OAUTH_STATE_EXPIRED"
)
```

### Error Response Format

All auth errors follow the standard API error format:

```json
{
  "success": false,
  "error": {
    "code": "TOKEN_EXPIRED",
    "message": "Access token has expired. Please refresh."
  }
}
```

### Go Error Mapping

```go
func mapAuthError(err error) (int, string, string) {
    switch {
    case errors.Is(err, ErrInvalidGoogleToken):
        return http.StatusUnauthorized, ErrCodeInvalidGoogleToken, "Invalid or expired Google token"
    case errors.Is(err, ErrEmailNotVerified):
        return http.StatusBadRequest, ErrCodeEmailNotVerified, "Google email must be verified"
    case errors.Is(err, ErrInvalidRefresh):
        return http.StatusUnauthorized, ErrCodeInvalidRefresh, "Invalid refresh token"
    case errors.Is(err, ErrRefreshExpired):
        return http.StatusUnauthorized, ErrCodeTokenExpired, "Refresh token has expired"
    case errors.Is(err, ErrTokenReuse):
        return http.StatusUnauthorized, ErrCodeTokenReuse, "Session compromised. Please sign in again."
    case errors.Is(err, ErrSessionRevoked):
        return http.StatusUnauthorized, ErrCodeSessionRevoked, "Session has been revoked"
    case errors.Is(err, ErrInvalidState):
        return http.StatusBadRequest, ErrCodeInvalidState, "Invalid OAuth state"
    case errors.Is(err, ErrExpiredState):
        return http.StatusBadRequest, ErrCodeStateExpired, "OAuth state expired. Please try again."
    default:
        return http.StatusInternalServerError, "INTERNAL_ERROR", "An error occurred"
    }
}
```

### Flutter Error Handling

```dart
/// Auth-specific exception types
sealed class AuthException implements Exception {
  String get message;
}

class TokenExpiredException extends AuthException {
  @override
  final String message = 'Session expired. Please sign in again.';
}

class TokenReuseException extends AuthException {
  @override
  final String message = 'Security issue detected. Please sign in again.';
}

class SessionRevokedException extends AuthException {
  @override
  final String message = 'Session ended. Please sign in again.';
}

class ProviderConnectionException extends AuthException {
  @override
  final String message;
  ProviderConnectionException(this.message);
}

/// Parse API error response to typed exception
AuthException? parseAuthError(DioException e) {
  final code = e.response?.data?['error']?['code'] as String?;
  
  return switch (code) {
    'TOKEN_EXPIRED' => TokenExpiredException(),
    'TOKEN_REUSE' => TokenReuseException(),
    'SESSION_REVOKED' => SessionRevokedException(),
    'INVALID_REFRESH' => TokenExpiredException(),
    _ => null,
  };
}
```

### Graceful Degradation

```dart
/// Handle auth errors gracefully in UI
class AuthErrorHandler {
  final Ref ref;

  AuthErrorHandler(this.ref);

  Future<void> handle(AuthException error) async {
    switch (error) {
      case TokenExpiredException():
      case TokenReuseException():
      case SessionRevokedException():
        // Clear local state and redirect to login
        await ref.read(authControllerProvider.notifier).signOut();
        // Show snackbar
        ref.read(snackbarProvider).show(error.message);
        
      case ProviderConnectionException(:final message):
        // Just show error, don't log out
        ref.read(snackbarProvider).show(message);
    }
  }
}
```

---

## 13. Implementation Checklist

### Phase 1: Core Auth Infrastructure

- [ ] **Database**
  - [ ] Create `users` table migration
  - [ ] Create `sessions` table migration
  - [ ] Create `refresh_tokens` table migration
  - [ ] Create `oauth_states` table migration
  - [ ] Create `provider_tokens` table migration
  - [ ] Write SQLC queries

- [ ] **Go Backend**
  - [ ] Implement Google ID token verifier
  - [ ] Implement JWT generation and validation
  - [ ] Implement refresh token rotation with family tracking
  - [ ] Create auth service
  - [ ] Create auth handler
  - [ ] Create auth middleware
  - [ ] Add auth routes to router

### Phase 2: Flutter Auth

- [ ] **Platform Setup**
  - [ ] Configure Android SHA-1 fingerprints
  - [ ] Configure iOS URL schemes
  - [ ] Add `google_sign_in` and `flutter_secure_storage` packages

- [ ] **Implementation**
  - [ ] Create `SecureTokenStorage` wrapper
  - [ ] Create `GoogleAuthService`
  - [ ] Create `AuthController` (Riverpod)
  - [ ] Create `AuthApi` client
  - [ ] Create `AuthInterceptor` for Dio
  - [ ] Implement route guards in go_router

### Phase 3: Provider OAuth

- [ ] **Go Backend**
  - [ ] Implement token encryption (AES-256-GCM)
  - [ ] Create provider service
  - [ ] Implement AniList OAuth flow
  - [ ] Implement Trakt OAuth flow
  - [ ] Add provider routes

- [ ] **Flutter**
  - [ ] Configure `flutter_web_auth_2`
  - [ ] Add Android manifest entries for callbacks
  - [ ] Create `AniListAuthService`
  - [ ] Create `TraktAuthService`
  - [ ] Create provider connection UI

### Phase 4: Session Management

- [ ] **Go Backend**
  - [ ] Implement session listing
  - [ ] Implement session revocation
  - [ ] Implement session limits
  - [ ] Add session activity tracking

- [ ] **Flutter**
  - [ ] Create sessions list screen
  - [ ] Implement remote logout

### Configuration Requirements

```bash
# Required environment variables

# JWT signing (min 32 chars)
JWT_SECRET=your-secure-jwt-secret-min-32-chars

# Google OAuth (from Google Cloud Console)
GOOGLE_CLIENT_ID=your-google-client-id.apps.googleusercontent.com

# Provider token encryption (min 32 chars)
TOKEN_ENCRYPT_KEY=your-secure-encryption-key-32ch

# AniList OAuth (from anilist.co/settings/developer)
# Only needed for user account linking; public metadata/search uses anonymous GraphQL
ANILIST_CLIENT_ID=your-anilist-client-id
ANILIST_CLIENT_SECRET=your-anilist-client-secret
ANILIST_REDIRECT_URI=milo://auth/callback

# Trakt OAuth (from trakt.tv/oauth/applications)
TRAKT_CLIENT_ID=your-trakt-client-id
TRAKT_CLIENT_SECRET=your-trakt-client-secret
```

### Testing Notes

1. **Google OAuth Testing**
   - Use debug SHA-1 for development
   - Test silent sign-in restoration
   - Test sign-out and disconnect

2. **Token Rotation Testing**
   - Verify old tokens are rejected after rotation
   - Test reuse detection (use same token twice)
   - Test family invalidation on reuse

3. **Provider OAuth Testing**
   - Test state validation (tamper with state)
   - Test expired state handling
   - Test token encryption/decryption

4. **Session Management Testing**
   - Test concurrent device limits
   - Test remote logout
   - Test session activity updates

---

## Related Documentation

- **API_IMPLEMENTATION.md** — References AUTH.md for auth details
- **SCHEMA.md** — Full database DDL (coming soon)
- **ARCHITECTURE.md** — System overview and tech stack
- **MOBILE.md** — Flutter architecture details
