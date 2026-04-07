# Milo — API Implementation Guide

**Version:** 0.1 (MVP)  
**Status:** Pre-development  
**Last Updated:** April 2026

---

## Table of Contents

1. [Philosophy & Conventions](#1-philosophy--conventions)
2. [Project Structure](#2-project-structure)
3. [Configuration & Bootstrap](#3-configuration--bootstrap)
4. [Database Layer](#4-database-layer)
5. [Service Layer](#5-service-layer)
6. [HTTP Layer](#6-http-layer)
7. [Authentication](#7-authentication)
8. [External Provider OAuth](#8-external-provider-oauth)
9. [SSE Streaming](#9-sse-streaming)
10. [Redis Streams (Async Jobs)](#10-redis-streams-async-jobs)
11. [Logging & Observability](#11-logging--observability)
12. [Implementation Checklist](#12-implementation-checklist)

---

## 1. Philosophy & Conventions

### Reforge-Inspired Patterns

Milo's Go backend follows the same battle-tested patterns established in Reforge — a clean, feature-based architecture that prioritizes:

| Principle | Implementation |
|-----------|----------------|
| **Feature-based organization** | Each domain owns its handler, service, and types |
| **Thin HTTP handlers** | Parse → validate → call service → format response |
| **Fat services** | Business logic, orchestration, and validation live here |
| **SQLC as the persistence boundary** | Generated `Querier` interface is the only DB abstraction |
| **Manual dependency injection** | No frameworks — explicit wiring in `cmd/app.go` |
| **Standardized responses** | Every endpoint returns `{ success, data?, error? }` |

### Naming Conventions

```
Feature package:   internal/chat/
  handler.go       HTTP handlers (methods on handler struct)
  service.go       Business logic (interface + private implementation)
  types.go         Request bodies, response DTOs, domain errors

Database layer:    internal/adapters/postgres/
  queries/*.sql    SQLC query definitions
  sqlc/*           Generated code (DO NOT EDIT)
  migrations/*.sql Goose migration files
```

### Import Aliases

```go
// Standard alias for generated repository code
import repo "github.com/vasujain275/milo/internal/adapters/postgres/sqlc"

// Context keys from auth package
import "github.com/vasujain275/milo/internal/auth"
// Usage: r.Context().Value(auth.UserKey).(uuid.UUID)
```

---

## 2. Project Structure

### Directory Layout

```
api/
├── cmd/
│   ├── main.go              # Entry point, env loading, migrations, server start
│   ├── app.go               # Application struct, DI wiring, route mounting
│   └── middleware.go        # Auth middleware definitions
│
├── internal/
│   ├── adapters/
│   │   └── postgres/
│   │       ├── migrations/  # Goose SQL migrations
│   │       │   ├── embed.go # go:embed for migrations
│   │       │   └── *.sql    # Migration files
│   │       ├── queries/     # SQLC query definitions
│   │       │   ├── users.sql
│   │       │   ├── conversations.sql
│   │       │   ├── messages.sql
│   │       │   └── ...
│   │       └── sqlc/        # Generated code (gitignored pattern: !*.go)
│   │           ├── db.go
│   │           ├── models.go
│   │           └── querier.go
│   │
│   ├── auth/                # Authentication (Google OAuth, JWT)
│   │   ├── handler.go
│   │   ├── service.go
│   │   ├── types.go
│   │   └── context.go       # Context keys
│   │
│   ├── users/               # User management
│   ├── chat/                # Chat/conversation handling
│   ├── providers/           # External provider OAuth (AniList, Trakt, MAL)
│   ├── discover/            # Discovery/recommendation endpoints
│   ├── entities/            # Media entity management
│   ├── watchhistory/        # Watch history management (local-first)
│
│   ├── cache/               # Redis cache abstraction
│   ├── env/                 # Environment variable helpers
│   ├── logging/             # Structured logging (slog wrapper)
│   ├── ratelimit/           # Rate limiting
│   ├── stream/              # Redis Streams job producer
│   └── utils/               # JSON helpers, response utilities
│
├── sqlc.yaml                # SQLC configuration
├── go.mod
└── go.sum
```

### Feature Module Anatomy

Each feature module follows a consistent three-file pattern:

```
internal/chat/
├── handler.go    # HTTP layer
├── service.go    # Business logic
└── types.go      # Data structures
```

**handler.go** — Thin HTTP adapter:
```go
package chat

type handler struct {
    service Service
}

func NewHandler(service Service) *handler {
    return &handler{service: service}
}

func (h *handler) SendMessage(w http.ResponseWriter, r *http.Request) {
    // 1. Parse request
    // 2. Validate
    // 3. Call service
    // 4. Format response
}
```

**service.go** — Business logic with interface:
```go
package chat

type Service interface {
    SendMessage(ctx context.Context, userID uuid.UUID, body SendMessageBody) (*MessageResponse, error)
    GetConversation(ctx context.Context, userID uuid.UUID, convID uuid.UUID) (*ConversationResponse, error)
    // ...
}

type chatService struct {
    repo   repo.Querier
    stream stream.Producer  // Redis streams for AI service
}

func NewService(repo repo.Querier, stream stream.Producer) Service {
    return &chatService{repo: repo, stream: stream}
}
```

**types.go** — Request/response shapes:
```go
package chat

// Request bodies
type SendMessageBody struct {
    ConversationID string `json:"conversation_id" validate:"omitempty,uuid"`
    Content        string `json:"content" validate:"required,min=1,max=4000"`
}

// Response DTOs
type MessageResponse struct {
    ID             string  `json:"id"`
    ConversationID string  `json:"conversation_id"`
    Role           string  `json:"role"`
    Content        string  `json:"content"`
    CreatedAt      string  `json:"created_at"`
}

// Domain errors
var (
    ErrConversationNotFound = errors.New("conversation not found")
    ErrMessageTooLong       = errors.New("message exceeds maximum length")
)
```

---

## 3. Configuration & Bootstrap

### Environment Variables

Milo uses environment variables exclusively for configuration — no config files:

```bash
# Required
GOOGLE_CLIENT_ID=your-google-oauth-client-id
JWT_SECRET=your-256-bit-secret
DATABASE_URL=postgres://milo:password@localhost:5432/milo?sslmode=disable

# Optional with defaults
ENV=dev                           # dev | prod
ADDR=0.0.0.0:8080                 # Server address
REDIS_URL=redis://localhost:6379  # Empty = in-memory fallback
LOG_LEVEL=info                    # debug | info | warn | error
LOG_FORMAT=                       # json | text (auto-detect from ENV)

# AI Service
AI_SERVICE_URL=http://localhost:8000

# External Providers
# AniList OAuth is only needed for user account linking; public metadata/search uses anonymous GraphQL
ANILIST_CLIENT_ID=
ANILIST_CLIENT_SECRET=
ANILIST_REDIRECT_URI=milo://auth/callback
TRAKT_CLIENT_ID=
TRAKT_CLIENT_SECRET=
MAL_CLIENT_ID=
MAL_CLIENT_SECRET=
```

### Config Struct Pattern

```go
// cmd/main.go
type config struct {
    addr string
    env  string
    db   dbConfig
    auth authConfig
    redis redisConfig
    ai    aiConfig
    providers providerConfig
}

type dbConfig struct {
    dsn string
}

type authConfig struct {
    jwtSecret      string
    googleClientID string
}

type redisConfig struct {
    url string
}

type aiConfig struct {
    serviceURL string
}

type providerConfig struct {
    anilist providerCredentials
    trakt   providerCredentials
    mal     providerCredentials
}

type providerCredentials struct {
    clientID     string
    clientSecret string
}
```

### Application Bootstrap (main.go)

```go
func main() {
    ctx := context.Background()

    // 1. Load mandatory environment variables
    jwtSecret := os.Getenv("JWT_SECRET")
    if jwtSecret == "" {
        slog.Error("JWT_SECRET environment variable is not set")
        os.Exit(1)
    }

    googleClientID := os.Getenv("GOOGLE_CLIENT_ID")
    if googleClientID == "" {
        slog.Error("GOOGLE_CLIENT_ID environment variable is not set")
        os.Exit(1)
    }

    // 2. Build config from env vars
    appEnv := env.GetString("ENV", "dev")
    cfg := config{
        addr: env.GetString("ADDR", "0.0.0.0:8080"),
        env:  appEnv,
        db: dbConfig{
            dsn: env.GetString("DATABASE_URL", "postgres://milo:password@localhost:5432/milo?sslmode=disable"),
        },
        auth: authConfig{
            jwtSecret:      jwtSecret,
            googleClientID: googleClientID,
        },
        // ... more config
    }

    // 3. Initialize structured logger
    logger := logging.New(logging.Config{
        Level:   env.GetString("LOG_LEVEL", "info"),
        Format:  env.GetString("LOG_FORMAT", ""),
        Env:     appEnv,
        Version: Version,
    })
    slog.SetDefault(logger)

    // 4. Create database pool
    pool, err := pgxpool.New(ctx, cfg.db.dsn)
    if err != nil {
        slog.Error("Failed to create connection pool", "error", err)
        os.Exit(1)
    }
    defer pool.Close()

    // 5. Run migrations
    if err := runMigrations(cfg.db.dsn); err != nil {
        slog.Error("Failed to run migrations", "error", err)
        os.Exit(1)
    }

    // 6. Create application and start server
    app := &application{config: cfg, pool: pool}

    ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
    defer stop()

    if err := app.run(ctx, app.mount()); err != nil && err != http.ErrServerClosed {
        slog.Error("Server failed", "error", err)
        os.Exit(1)
    }
}
```

### Dependency Wiring (app.go)

```go
type application struct {
    config config
    pool   *pgxpool.Pool
}

func (app *application) mount() http.Handler {
    r := chi.NewRouter()

    // Global middleware
    r.Use(middleware.RequestID)
    r.Use(middleware.RealIP)
    r.Use(logging.RequestLogger)
    r.Use(logging.RecoveryLogger)
    // Note: No global timeout — SSE endpoints need long connections

    // Create shared repository instance
    repoInstance := repo.New(app.pool)

    // Initialize infrastructure
    var redisClient *redis.Client
    var cacheInstance cache.Cache
    var streamProducer stream.Producer

    if app.config.redis.url != "" {
        opt, _ := redis.ParseURL(app.config.redis.url)
        redisClient = redis.NewClient(opt)
        cacheInstance = cache.NewRedisCache(redisClient)
        streamProducer = stream.NewRedisProducer(redisClient)
    } else {
        cacheInstance = cache.NewNoopCache()
        streamProducer = stream.NewNoopProducer() // Will fail on AI calls
    }

    // Wire services
    authService := auth.NewService(repoInstance, app.config.auth)
    userService := users.NewService(repoInstance)
    chatService := chat.NewService(repoInstance, streamProducer, cacheInstance)
    providerService := providers.NewService(repoInstance, app.config.providers)

    // Wire handlers
    authHandler := auth.NewHandler(authService)
    userHandler := users.NewHandler(userService)
    chatHandler := chat.NewHandler(chatService)
    providerHandler := providers.NewHandler(providerService)

    // Mount routes
    r.Route("/api/v1", func(r chi.Router) {
        r.Get("/health", healthHandler)

        // Public routes
        r.Route("/auth", func(r chi.Router) {
            r.Post("/google", authHandler.GoogleAuth)
            r.Post("/refresh", authHandler.Refresh)
            r.Post("/logout", authHandler.Logout)
        })

        // Protected routes
        r.Group(func(r chi.Router) {
            r.Use(app.AuthMiddleware)

            r.Route("/users", func(r chi.Router) {
                r.Get("/me", userHandler.GetCurrentUser)
                r.Delete("/me", userHandler.DeleteAccount)
            })

            r.Route("/chat", func(r chi.Router) {
                r.Post("/", chatHandler.SendMessage)
                r.Get("/stream", chatHandler.StreamResponse) // SSE
                r.Get("/conversations", chatHandler.ListConversations)
                r.Get("/conversations/{id}", chatHandler.GetConversation)
            })

            r.Route("/providers", func(r chi.Router) {
                r.Get("/", providerHandler.ListConnected)
                r.Get("/anilist/auth", providerHandler.AniListAuthURL)
                r.Post("/anilist/callback", providerHandler.AniListCallback)
                // ... more providers
            })
        })
    })

    return r
}
```

---

## 4. Database Layer

### 4.1 SQLC Configuration

**sqlc.yaml:**
```yaml
version: "2"
sql:
  - schema: "internal/adapters/postgres/migrations"
    queries: "internal/adapters/postgres/queries"
    engine: "postgresql"
    gen:
      go:
        package: "repo"
        out: "internal/adapters/postgres/sqlc"
        sql_package: "pgx/v5"
        emit_interface: true
        emit_json_tags: true
        emit_empty_slices: true
        emit_exported_queries: false
        emit_result_struct_pointers: false
        emit_params_struct_pointers: false
        emit_methods_with_db_argument: false
        emit_pointers_for_null_types: false
        emit_enum_valid_method: true
        emit_all_enum_values: true
        overrides:
          - db_type: "uuid"
            go_type: "github.com/google/uuid.UUID"
          - db_type: "timestamptz"
            go_type: "time.Time"
```

Key configuration choices:

| Option | Value | Rationale |
|--------|-------|-----------|
| `emit_interface: true` | Generates `Querier` interface for mocking |
| `emit_json_tags: true` | JSON serialization on generated structs |
| `emit_empty_slices: true` | Returns `[]` instead of `null` for empty results |
| `sql_package: pgx/v5` | Native pgx for best performance |
| UUID/timestamptz overrides | Clean Go types instead of pgtype wrappers |

### 4.2 Query File Organization

Queries are organized by domain in `internal/adapters/postgres/queries/`:

```
queries/
├── users.sql              # User CRUD
├── conversations.sql      # Conversation management
├── messages.sql           # Message storage
├── provider_tokens.sql    # OAuth token storage
├── user_preferences.sql   # User media preferences
├── entities.sql           # Media entities (anime, shows, movies)
└── refresh_tokens.sql     # JWT refresh token storage
```

### Query Naming Conventions

```sql
-- name: CreateUser :one
-- name: GetUserByID :one
-- name: GetUserByGoogleID :one
-- name: ListUsersWithPagination :many
-- name: UpdateUserProfile :exec
-- name: DeleteUser :exec
-- name: CountActiveUsers :one
-- name: SearchUsers :many
```

Pattern: `{Verb}{Entity}{Qualifier}` where:
- **Verb**: Create, Get, List, Update, Delete, Count, Search, Upsert
- **Entity**: User, Conversation, Message, etc.
- **Qualifier**: ByID, ByEmail, ForUser, WithPagination, etc.

### Example Query File

**queries/conversations.sql:**
```sql
-- name: CreateConversation :one
INSERT INTO conversations (user_id, title)
VALUES ($1, $2)
RETURNING *;

-- name: GetConversation :one
SELECT * FROM conversations
WHERE id = $1 AND user_id = $2;

-- name: ListConversationsForUser :many
SELECT * FROM conversations
WHERE user_id = $1
ORDER BY updated_at DESC
LIMIT $2 OFFSET $3;

-- name: UpdateConversationTitle :exec
UPDATE conversations
SET title = $2, updated_at = NOW()
WHERE id = $1 AND user_id = $3;

-- name: DeleteConversation :exec
DELETE FROM conversations
WHERE id = $1 AND user_id = $2;

-- name: GetConversationWithMessageCount :one
SELECT 
    c.*,
    COUNT(m.id) as message_count
FROM conversations c
LEFT JOIN messages m ON m.conversation_id = c.id
WHERE c.id = $1 AND c.user_id = $2
GROUP BY c.id;
```

### 4.3 Goose Migrations

**Embedded migrations pattern:**

```go
// internal/adapters/postgres/migrations/embed.go
package migrations

import "embed"

//go:embed *.sql
var EmbeddedMigrations embed.FS
```

**Migration file structure:**
```sql
-- 00001_initial_schema.sql

-- +goose Up
CREATE EXTENSION IF NOT EXISTS "uuid-ossp";

CREATE TABLE users (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    google_id VARCHAR(255) UNIQUE NOT NULL,
    email VARCHAR(255) UNIQUE NOT NULL,
    name VARCHAR(255) NOT NULL,
    picture_url TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE conversations (
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    title VARCHAR(255),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_conversations_user_id ON conversations(user_id);
CREATE INDEX idx_conversations_updated_at ON conversations(updated_at DESC);

-- +goose Down
DROP TABLE IF EXISTS conversations;
DROP TABLE IF EXISTS users;
```

**Running migrations at startup:**
```go
func runMigrations(dsn string) error {
    // Goose requires database/sql, not pgxpool
    db, err := sql.Open("pgx", dsn)
    if err != nil {
        return fmt.Errorf("open db for migrations: %w", err)
    }
    defer db.Close()

    goose.SetBaseFS(migrations.EmbeddedMigrations)
    if err := goose.SetDialect("postgres"); err != nil {
        return fmt.Errorf("set dialect: %w", err)
    }
    if err := goose.Up(db, "."); err != nil {
        return fmt.Errorf("run migrations: %w", err)
    }

    slog.Info("Database migrations completed")
    return nil
}
```

### 4.4 Query Usage Patterns

**Basic CRUD:**
```go
func (s *userService) GetUser(ctx context.Context, id uuid.UUID) (*UserResponse, error) {
    user, err := s.repo.GetUserByID(ctx, id)
    if err != nil {
        if errors.Is(err, pgx.ErrNoRows) {
            return nil, ErrUserNotFound
        }
        return nil, fmt.Errorf("get user: %w", err)
    }
    return toUserResponse(user), nil
}
```

**Nullable field handling:**
```go
// Convert pgtype to Go types for JSON responses
func toConversationResponse(c repo.Conversation) *ConversationResponse {
    return &ConversationResponse{
        ID:        c.ID.String(),
        UserID:    c.UserID.String(),
        Title:     pgTextToPtr(c.Title),  // *string
        CreatedAt: c.CreatedAt.Format(time.RFC3339),
        UpdatedAt: c.UpdatedAt.Format(time.RFC3339),
    }
}

// Helper for nullable text fields
func pgTextToPtr(t pgtype.Text) *string {
    if !t.Valid {
        return nil
    }
    return &t.String
}

// Helper to create nullable text for inserts
func pgText(s *string) pgtype.Text {
    if s == nil {
        return pgtype.Text{Valid: false}
    }
    return pgtype.Text{String: *s, Valid: true}
}
```

**Transaction pattern (when needed):**
```go
func (s *chatService) DeleteConversationWithMessages(ctx context.Context, userID, convID uuid.UUID) error {
    tx, err := s.pool.Begin(ctx)
    if err != nil {
        return fmt.Errorf("begin tx: %w", err)
    }
    defer tx.Rollback(ctx)

    qtx := s.repo.WithTx(tx)

    // Delete messages first (or rely on CASCADE)
    if err := qtx.DeleteMessagesForConversation(ctx, convID); err != nil {
        return fmt.Errorf("delete messages: %w", err)
    }

    if err := qtx.DeleteConversation(ctx, repo.DeleteConversationParams{
        ID:     convID,
        UserID: userID,
    }); err != nil {
        return fmt.Errorf("delete conversation: %w", err)
    }

    if err := tx.Commit(ctx); err != nil {
        return fmt.Errorf("commit: %w", err)
    }

    return nil
}
```

---

## 5. Service Layer

### Interface + Implementation Pattern

Every service defines a public interface and a private implementation:

```go
package chat

import (
    "context"
    "errors"
    "fmt"

    "github.com/google/uuid"
    repo "github.com/vasujain275/milo/internal/adapters/postgres/sqlc"
    "github.com/vasujain275/milo/internal/stream"
)

// Domain errors
var (
    ErrConversationNotFound = errors.New("conversation not found")
    ErrNotOwner             = errors.New("user does not own this resource")
    ErrAIServiceUnavailable = errors.New("AI service unavailable")
)

// Service defines the chat business operations
type Service interface {
    SendMessage(ctx context.Context, userID uuid.UUID, body SendMessageBody) (*MessageResponse, error)
    GetConversation(ctx context.Context, userID uuid.UUID, convID uuid.UUID) (*ConversationResponse, error)
    ListConversations(ctx context.Context, userID uuid.UUID, limit, offset int32) ([]ConversationListItem, error)
    DeleteConversation(ctx context.Context, userID uuid.UUID, convID uuid.UUID) error
}

// chatService is the private implementation
type chatService struct {
    repo   repo.Querier
    stream stream.Producer
}

// NewService creates a chat service with its dependencies
func NewService(repo repo.Querier, stream stream.Producer) Service {
    return &chatService{
        repo:   repo,
        stream: stream,
    }
}
```

### Constructor Conventions

Constructors always:
1. Are named `NewService`
2. Accept dependencies as parameters
3. Return the interface type (not the concrete struct)

```go
// Good
func NewService(repo repo.Querier, cache cache.Cache) Service {
    return &myService{repo: repo, cache: cache}
}

// Bad - returns concrete type
func NewService(repo repo.Querier) *myService { ... }

// Bad - creates own dependencies
func NewService(pool *pgxpool.Pool) Service {
    return &myService{repo: repo.New(pool)} // Don't do this
}
```

### Business Logic Implementation

```go
func (s *chatService) SendMessage(ctx context.Context, userID uuid.UUID, body SendMessageBody) (*MessageResponse, error) {
    var convID uuid.UUID

    // Get or create conversation
    if body.ConversationID != "" {
        id, err := uuid.Parse(body.ConversationID)
        if err != nil {
            return nil, fmt.Errorf("invalid conversation ID: %w", err)
        }

        // Verify ownership
        conv, err := s.repo.GetConversation(ctx, repo.GetConversationParams{
            ID:     id,
            UserID: userID,
        })
        if err != nil {
            if errors.Is(err, pgx.ErrNoRows) {
                return nil, ErrConversationNotFound
            }
            return nil, fmt.Errorf("get conversation: %w", err)
        }
        convID = conv.ID
    } else {
        // Create new conversation
        conv, err := s.repo.CreateConversation(ctx, repo.CreateConversationParams{
            UserID: userID,
            Title:  pgtype.Text{Valid: false}, // Will be set by AI
        })
        if err != nil {
            return nil, fmt.Errorf("create conversation: %w", err)
        }
        convID = conv.ID
    }

    // Store user message
    msg, err := s.repo.CreateMessage(ctx, repo.CreateMessageParams{
        ConversationID: convID,
        Role:          "user",
        Content:       body.Content,
    })
    if err != nil {
        return nil, fmt.Errorf("create message: %w", err)
    }

    // Enqueue AI processing job
    if err := s.stream.Enqueue(ctx, stream.Job{
        Type: "chat.respond",
        Data: map[string]any{
            "conversation_id": convID.String(),
            "message_id":      msg.ID.String(),
            "user_id":         userID.String(),
        },
    }); err != nil {
        slog.ErrorContext(ctx, "Failed to enqueue AI job", "error", err)
        // Don't fail the request - message is saved
    }

    return toMessageResponse(msg), nil
}
```

### Error Handling Patterns

```go
// Domain errors are package-level variables
var (
    ErrNotFound    = errors.New("resource not found")
    ErrForbidden   = errors.New("access denied")
    ErrInvalidData = errors.New("invalid data")
)

// Wrap technical errors with context
if err != nil {
    return nil, fmt.Errorf("failed to create message: %w", err)
}

// Check for specific database errors
if errors.Is(err, pgx.ErrNoRows) {
    return nil, ErrNotFound
}

// Check for constraint violations
var pgErr *pgconn.PgError
if errors.As(err, &pgErr) && pgErr.Code == "23505" {
    return nil, ErrAlreadyExists
}
```

### DTO Transformation Helpers

```go
// types.go

// Response DTO
type MessageResponse struct {
    ID             string `json:"id"`
    ConversationID string `json:"conversation_id"`
    Role           string `json:"role"`
    Content        string `json:"content"`
    CreatedAt      string `json:"created_at"`
}

// service.go

func toMessageResponse(m repo.Message) *MessageResponse {
    return &MessageResponse{
        ID:             m.ID.String(),
        ConversationID: m.ConversationID.String(),
        Role:           m.Role,
        Content:        m.Content,
        CreatedAt:      m.CreatedAt.Format(time.RFC3339),
    }
}

func toMessageResponses(msgs []repo.Message) []MessageResponse {
    result := make([]MessageResponse, len(msgs))
    for i, m := range msgs {
        result[i] = *toMessageResponse(m)
    }
    return result
}
```

---

## 6. HTTP Layer

### 6.1 Router Setup

```go
func (app *application) mount() http.Handler {
    r := chi.NewRouter()

    // Middleware stack (order matters)
    r.Use(middleware.RequestID)     // Adds X-Request-ID
    r.Use(middleware.RealIP)        // Extracts real IP from proxy headers
    r.Use(logging.RequestLogger)    // Logs request/response
    r.Use(logging.RecoveryLogger)   // Catches panics, returns 500

    // Note: No global Timeout middleware
    // SSE endpoints need unlimited time
    // Apply timeout selectively to route groups

    r.Route("/api/v1", func(r chi.Router) {
        // Health check (no auth, no timeout)
        r.Get("/health", healthHandler)

        // Auth routes (public, with rate limiting)
        r.Route("/auth", func(r chi.Router) {
            r.Use(middleware.Timeout(30 * time.Second))
            r.Post("/google", authHandler.GoogleAuth)
            r.Post("/refresh", authHandler.Refresh)
            r.Post("/logout", authHandler.Logout)
        })

        // Protected routes
        r.Group(func(r chi.Router) {
            r.Use(app.AuthMiddleware)

            // Standard CRUD routes (with timeout)
            r.Group(func(r chi.Router) {
                r.Use(middleware.Timeout(30 * time.Second))
                r.Route("/users", userRoutes(userHandler))
                r.Route("/conversations", conversationRoutes(chatHandler))
            })

            // Streaming routes (no timeout)
            r.Get("/chat/stream", chatHandler.StreamResponse)
        })
    })

    return r
}

// Route group helpers for cleaner organization
func userRoutes(h *users.Handler) func(r chi.Router) {
    return func(r chi.Router) {
        r.Get("/me", h.GetCurrentUser)
        r.Put("/me", h.UpdateProfile)
        r.Delete("/me", h.DeleteAccount)
    }
}
```

### 6.2 Handler Patterns

**Standard handler structure:**

```go
package chat

import (
    "log/slog"
    "net/http"

    "github.com/go-chi/chi/v5"
    "github.com/google/uuid"
    "github.com/vasujain275/milo/internal/auth"
    "github.com/vasujain275/milo/internal/utils"
)

type handler struct {
    service Service
}

func NewHandler(service Service) *handler {
    return &handler{service: service}
}

func (h *handler) SendMessage(w http.ResponseWriter, r *http.Request) {
    defer r.Body.Close()

    // 1. Extract user from context (set by auth middleware)
    userID, ok := r.Context().Value(auth.UserKey).(uuid.UUID)
    if !ok {
        utils.InternalServerError(w, "User ID missing from context")
        return
    }

    // 2. Parse request body
    var body SendMessageBody
    if err := utils.Read(r, &body); err != nil {
        slog.ErrorContext(r.Context(), "Failed to parse request", "error", err)
        utils.BadRequest(w, "Invalid request body", nil)
        return
    }

    // 3. Validate request
    if err := utils.Validate(body); err != nil {
        utils.ValidationError(w, "Validation failed", err.Error())
        return
    }

    // 4. Call service
    result, err := h.service.SendMessage(r.Context(), userID, body)
    if err != nil {
        h.handleError(w, r, err)
        return
    }

    // 5. Return success response
    utils.WriteSuccess(w, http.StatusCreated, result)
}

func (h *handler) GetConversation(w http.ResponseWriter, r *http.Request) {
    userID, _ := r.Context().Value(auth.UserKey).(uuid.UUID)

    // Extract path parameter
    convIDStr := chi.URLParam(r, "id")
    convID, err := uuid.Parse(convIDStr)
    if err != nil {
        utils.BadRequest(w, "Invalid conversation ID", nil)
        return
    }

    result, err := h.service.GetConversation(r.Context(), userID, convID)
    if err != nil {
        h.handleError(w, r, err)
        return
    }

    utils.WriteSuccess(w, http.StatusOK, result)
}

// Centralized error mapping
func (h *handler) handleError(w http.ResponseWriter, r *http.Request, err error) {
    switch {
    case errors.Is(err, ErrConversationNotFound):
        utils.NotFound(w, "Conversation not found")
    case errors.Is(err, ErrNotOwner):
        utils.Forbidden(w, "Access denied")
    default:
        slog.ErrorContext(r.Context(), "Unhandled error", "error", err)
        utils.InternalServerError(w, "Internal server error")
    }
}
```

### 6.3 Request/Response Utilities

**utils/jsonUtil.go:**
```go
package utils

import (
    "encoding/json"
    "net/http"

    "github.com/go-playground/validator/v10"
)

var validate = validator.New()

// Read parses JSON body into target struct
func Read(r *http.Request, data any) error {
    decoder := json.NewDecoder(r.Body)
    decoder.DisallowUnknownFields() // Reject extra fields
    return decoder.Decode(data)
}

// Validate runs struct tag validation
func Validate(data any) error {
    return validate.Struct(data)
}
```

**utils/response.go:**
```go
package utils

import (
    "encoding/json"
    "log/slog"
    "net/http"
)

// APIResponse is the standard envelope for all responses
type APIResponse struct {
    Success bool   `json:"success"`
    Data    any    `json:"data,omitempty"`
    Error   *Error `json:"error,omitempty"`
}

type Error struct {
    Code    string `json:"code"`
    Message string `json:"message"`
    Details any    `json:"details,omitempty"`
}

// Error codes
const (
    ErrCodeBadRequest         = "BAD_REQUEST"
    ErrCodeUnauthorized       = "UNAUTHORIZED"
    ErrCodeForbidden          = "FORBIDDEN"
    ErrCodeNotFound           = "NOT_FOUND"
    ErrCodeConflict           = "CONFLICT"
    ErrCodeValidation         = "VALIDATION_ERROR"
    ErrCodeInternalServer     = "INTERNAL_SERVER_ERROR"
    ErrCodeServiceUnavailable = "SERVICE_UNAVAILABLE"
)

func WriteJSON(w http.ResponseWriter, status int, data any) {
    w.Header().Set("Content-Type", "application/json")
    w.WriteHeader(status)
    if err := json.NewEncoder(w).Encode(data); err != nil {
        slog.Error("Failed to encode response", "error", err)
    }
}

func WriteSuccess(w http.ResponseWriter, status int, data any) {
    WriteJSON(w, status, APIResponse{Success: true, Data: data})
}

func WriteError(w http.ResponseWriter, status int, code, message string, details any) {
    WriteJSON(w, status, APIResponse{
        Success: false,
        Error:   &Error{Code: code, Message: message, Details: details},
    })
}

// Convenience helpers
func BadRequest(w http.ResponseWriter, message string, details any) {
    WriteError(w, http.StatusBadRequest, ErrCodeBadRequest, message, details)
}

func Unauthorized(w http.ResponseWriter, message string) {
    WriteError(w, http.StatusUnauthorized, ErrCodeUnauthorized, message, nil)
}

func Forbidden(w http.ResponseWriter, message string) {
    WriteError(w, http.StatusForbidden, ErrCodeForbidden, message, nil)
}

func NotFound(w http.ResponseWriter, message string) {
    WriteError(w, http.StatusNotFound, ErrCodeNotFound, message, nil)
}

func Conflict(w http.ResponseWriter, message string, details any) {
    WriteError(w, http.StatusConflict, ErrCodeConflict, message, details)
}

func ValidationError(w http.ResponseWriter, message string, details any) {
    WriteError(w, http.StatusUnprocessableEntity, ErrCodeValidation, message, details)
}

func InternalServerError(w http.ResponseWriter, message string) {
    WriteError(w, http.StatusInternalServerError, ErrCodeInternalServer, message, nil)
}

func ServiceUnavailable(w http.ResponseWriter, message string) {
    WriteError(w, http.StatusServiceUnavailable, ErrCodeServiceUnavailable, message, nil)
}
```

### 6.4 Middleware

**Request logging middleware:**
```go
package logging

func RequestLogger(next http.Handler) http.Handler {
    return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        // Skip health check spam
        if r.URL.Path == "/api/v1/health" {
            next.ServeHTTP(w, r)
            return
        }

        start := time.Now()
        ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)

        // Add request context for logging
        ctx := With(r.Context(),
            "request_id", middleware.GetReqID(r.Context()),
            "method", r.Method,
            "path", r.URL.Path,
            "remote_addr", r.RemoteAddr,
        )

        defer func() {
            slog.InfoContext(ctx, "Request completed",
                "status", ww.Status(),
                "bytes", ww.BytesWritten(),
                "duration_ms", time.Since(start).Milliseconds(),
            )
        }()

        next.ServeHTTP(ww, r.WithContext(ctx))
    })
}
```

**Panic recovery middleware:**
```go
func RecoveryLogger(next http.Handler) http.Handler {
    return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        defer func() {
            if err := recover(); err != nil {
                slog.ErrorContext(r.Context(), "Panic recovered",
                    "error", err,
                    "stack", string(debug.Stack()),
                )

                utils.WriteError(w, http.StatusInternalServerError,
                    utils.ErrCodeInternalServer,
                    "Internal server error",
                    nil,
                )
            }
        }()

        next.ServeHTTP(w, r)
    })
}
```

---

## 7. Authentication

> **Comprehensive Documentation:** See **[AUTH.md](./AUTH.md)** for complete authentication architecture, implementation details, and security considerations.

Milo uses a secure, multi-layered authentication system:

| Component | Description |
|-----------|-------------|
| **Primary Auth** | Google OAuth via mobile SDK with backend ID token verification |
| **Token Strategy** | JWT access tokens (15min) + opaque refresh tokens (30 days) with RTR |
| **Session Management** | Per-device sessions with limits, remote logout, last-used tracking |
| **Provider OAuth** | AniList and Trakt integration for list sync |

### Key Endpoints

```
POST /auth/google          # Exchange Google ID token for app tokens
POST /auth/refresh         # Rotate refresh token, get new access token
POST /auth/logout          # Invalidate current session
DELETE /auth/sessions/{id} # Remote logout specific device
```

### Implementation Files

```
internal/auth/
├── handler.go      # HTTP handlers for auth endpoints
├── service.go      # Token generation, verification, session management
├── google.go       # Google ID token verification (go-oidc/v3)
├── jwt.go          # JWT creation and validation (golang-jwt/v5)
├── context.go      # Context keys for user ID extraction
└── types.go        # Request/response DTOs, domain errors
```

---

## 8. External Provider OAuth

> **Comprehensive Documentation:** See **[AUTH.md](./AUTH.md)** sections on AniList and Trakt OAuth for complete implementation details.

External providers use a server-mediated OAuth flow since mobile apps can't securely store client secrets.

> **MVP Scope:** Providers are **import-only** for MVP. Users can import existing watch history from Trakt/AniList into their local `watch_history`. Write-back (syncing local changes to providers) is planned POST-MVP.

| Provider | Token Lifetime | Refresh Support | Notes |
|----------|---------------|-----------------|-------|
| **AniList** | ~1 year | No | No scopes, simple flow |
| **Trakt** | ~90 days | Yes | Requires `trakt-api-key` header |

### Key Endpoints

```
GET  /providers/{provider}/auth      # Get OAuth URL + state
POST /providers/{provider}/callback  # Exchange code for tokens
GET  /providers                      # List connected providers
DELETE /providers/{provider}         # Disconnect provider
```

### Implementation Files

```
internal/providers/
├── handler.go      # HTTP handlers for provider endpoints
├── service.go      # OAuth flow orchestration, token management
├── anilist.go      # AniList-specific token exchange, profile fetch
├── trakt.go        # Trakt-specific flow with refresh token support
├── crypto.go       # AES-256-GCM encryption for stored tokens
└── types.go        # Request/response DTOs, provider errors
```

---

## 8.5. Watch History & Title Resolution

> **Related Schema:** See **[SCHEMA.md](./SCHEMA.md)** Section 5.3 for `watch_history` table definition.

Milo uses a **local-first watch tracking** architecture where PostgreSQL is the source of truth for user watch history. Entries can be created via:

1. **Chat** — User says "I watched Attack on Titan" → AI extracts intent → creates watch entry
2. **UI** — User manually logs via app interface
3. **Import** — User imports existing history from Trakt/AniList (optional)

### Key Endpoints

| Method | Path | Description |
|--------|------|-------------|
| `POST` | `/watch/log` | Log a watch (from UI) |
| `GET` | `/watch/history` | Get user's watch history (paginated) |
| `GET` | `/watch/history/:title_id` | Get specific title's watch status |
| `PUT` | `/watch/history/:title_id` | Update watch status/progress/rating |
| `DELETE` | `/watch/history/:title_id` | Remove entry from history |
| `POST` | `/watch/import/:provider` | Trigger import from provider |

### Implementation Files

```
internal/watchhistory/
├── handler.go      # HTTP handlers for watch endpoints
├── service.go      # Business logic, entity resolution coordination
└── types.go        # Request/response DTOs, domain errors

internal/entities/
├── handler.go      # Title search/lookup endpoints
├── service.go      # Entity resolution, unified title management
├── resolver.go     # Cross-provider ID resolution
└── types.go        # Title DTOs
```

### Service Interface

```go
package watchhistory

type Service interface {
    // LogWatch creates or updates a watch history entry
    LogWatch(ctx context.Context, userID uuid.UUID, body LogWatchBody) (*WatchEntry, error)
    
    // GetHistory returns paginated watch history
    GetHistory(ctx context.Context, userID uuid.UUID, filters HistoryFilters) ([]WatchEntry, error)
    
    // GetTitleStatus returns watch status for a specific title
    GetTitleStatus(ctx context.Context, userID uuid.UUID, titleID uuid.UUID) (*WatchEntry, error)
    
    // UpdateProgress updates watch progress/status
    UpdateProgress(ctx context.Context, userID uuid.UUID, titleID uuid.UUID, body UpdateProgressBody) (*WatchEntry, error)
    
    // UpdateRating sets user rating for a title
    UpdateRating(ctx context.Context, userID uuid.UUID, titleID uuid.UUID, rating int) (*WatchEntry, error)
    
    // RemoveFromHistory deletes a watch entry
    RemoveFromHistory(ctx context.Context, userID uuid.UUID, titleID uuid.UUID) error
    
    // ImportFromProvider imports watch history from external provider
    ImportFromProvider(ctx context.Context, userID uuid.UUID, provider string) (*ImportResult, error)
}

type watchHistoryService struct {
    repo     repo.Querier
    entities entities.Service  // For title resolution
    stream   stream.Producer   // For async import jobs
}

func NewService(repo repo.Querier, entities entities.Service, stream stream.Producer) Service {
    return &watchHistoryService{
        repo:     repo,
        entities: entities,
        stream:   stream,
    }
}
```

### Request/Response Types

```go
package watchhistory

// LogWatchBody - request to log a watch
type LogWatchBody struct {
    TitleID       string `json:"title_id" validate:"required,uuid"`
    Status        string `json:"status" validate:"omitempty,oneof=watching completed on_hold dropped plan_to_watch"`
    Progress      *int   `json:"progress" validate:"omitempty,min=0"`
    TotalEpisodes *int   `json:"total_episodes" validate:"omitempty,min=1"`
    Rating        *int   `json:"rating" validate:"omitempty,min=0,max=100"`
}

// UpdateProgressBody - request to update progress
type UpdateProgressBody struct {
    Progress int     `json:"progress" validate:"min=0"`
    Status   *string `json:"status" validate:"omitempty,oneof=watching completed on_hold dropped"`
}

// HistoryFilters - query filters for history
type HistoryFilters struct {
    Status  *string `json:"status"`
    Type    *string `json:"type"`    // anime, movie, tv_show
    Limit   int32   `json:"limit"`
    Offset  int32   `json:"offset"`
}

// WatchEntry - response DTO
type WatchEntry struct {
    ID            string  `json:"id"`
    TitleID       string  `json:"title_id"`
    TitleName     string  `json:"title_name"`
    TitleType     string  `json:"title_type"`
    PosterURL     *string `json:"poster_url,omitempty"`
    Status        string  `json:"status"`
    Progress      int     `json:"progress"`
    TotalEpisodes *int    `json:"total_episodes,omitempty"`
    Rating        *int    `json:"rating,omitempty"`
    Source        string  `json:"source"`
    LastWatchedAt *string `json:"last_watched_at,omitempty"`
    CreatedAt     string  `json:"created_at"`
    UpdatedAt     string  `json:"updated_at"`
}

// ImportResult - result of provider import
type ImportResult struct {
    Provider      string `json:"provider"`
    TotalFound    int    `json:"total_found"`
    NewEntries    int    `json:"new_entries"`
    UpdatedEntries int   `json:"updated_entries"`
    Errors        int    `json:"errors"`
}

// Domain errors
var (
    ErrTitleNotFound     = errors.New("title not found")
    ErrEntryNotFound     = errors.New("watch entry not found")
    ErrInvalidProgress   = errors.New("progress cannot exceed total episodes")
    ErrProviderNotLinked = errors.New("provider not linked to account")
)
```

### Entity Resolution Flow

When a user logs a watch (especially via chat), the system must resolve the title:

```
┌─────────────────────────────────────────────────────────────────────────────┐
│                        Entity Resolution Flow                                │
│                                                                             │
│  User Input: "I just finished watching Attack on Titan"                     │
│                                                                             │
│  1. AI Service extracts: title="Attack on Titan", status="completed"       │
│                                                                             │
│  2. Entity Resolution:                                                       │
│     ┌─────────────────────────────────────────────────────────────────┐     │
│     │  a. Search unified_titles (full-text)                           │     │
│     │     → Found? Use existing unified_title_id                      │     │
│     │                                                                 │     │
│     │  b. Not found? Search external APIs (AniList, TMDB)             │     │
│     │     → Create new unified_titles entry                           │     │
│     │     → Create title_provider_ids mappings                        │     │
│     │                                                                 │     │
│     │  c. Return unified_title_id                                     │     │
│     └─────────────────────────────────────────────────────────────────┘     │
│                                                                             │
│  3. Create/Update watch_history entry with unified_title_id                 │
│     source = 'manual_chat'                                                  │
│                                                                             │
│  4. Return confirmation to user with title details                          │
│                                                                             │
└─────────────────────────────────────────────────────────────────────────────┘
```

### Handler Implementation

```go
package watchhistory

func (h *handler) LogWatch(w http.ResponseWriter, r *http.Request) {
    defer r.Body.Close()

    userID, ok := r.Context().Value(auth.UserKey).(uuid.UUID)
    if !ok {
        utils.InternalServerError(w, "User ID missing from context")
        return
    }

    var body LogWatchBody
    if err := utils.Read(r, &body); err != nil {
        utils.BadRequest(w, "Invalid request body", nil)
        return
    }

    if err := utils.Validate(body); err != nil {
        utils.ValidationError(w, "Validation failed", err.Error())
        return
    }

    result, err := h.service.LogWatch(r.Context(), userID, body)
    if err != nil {
        h.handleError(w, r, err)
        return
    }

    utils.WriteSuccess(w, http.StatusCreated, result)
}

func (h *handler) GetHistory(w http.ResponseWriter, r *http.Request) {
    userID, _ := r.Context().Value(auth.UserKey).(uuid.UUID)

    filters := HistoryFilters{
        Status: utils.QueryParamPtr(r, "status"),
        Type:   utils.QueryParamPtr(r, "type"),
        Limit:  utils.QueryParamInt32(r, "limit", 50),
        Offset: utils.QueryParamInt32(r, "offset", 0),
    }

    results, err := h.service.GetHistory(r.Context(), userID, filters)
    if err != nil {
        h.handleError(w, r, err)
        return
    }

    utils.WriteSuccess(w, http.StatusOK, results)
}

func (h *handler) handleError(w http.ResponseWriter, r *http.Request, err error) {
    switch {
    case errors.Is(err, ErrTitleNotFound):
        utils.NotFound(w, "Title not found")
    case errors.Is(err, ErrEntryNotFound):
        utils.NotFound(w, "Watch entry not found")
    case errors.Is(err, ErrProviderNotLinked):
        utils.BadRequest(w, "Provider not linked to your account", nil)
    default:
        slog.ErrorContext(r.Context(), "Unhandled error", "error", err)
        utils.InternalServerError(w, "Internal server error")
    }
}
```

### Provider Import Flow

Import is **one-way** (provider → local) for MVP:

```go
func (s *watchHistoryService) ImportFromProvider(ctx context.Context, userID uuid.UUID, provider string) (*ImportResult, error) {
    // 1. Verify provider is linked
    token, err := s.repo.GetProviderToken(ctx, repo.GetProviderTokenParams{
        UserID:   userID,
        Provider: provider,
    })
    if err != nil {
        if errors.Is(err, pgx.ErrNoRows) {
            return nil, ErrProviderNotLinked
        }
        return nil, fmt.Errorf("get provider token: %w", err)
    }

    // 2. Enqueue async import job (can be long-running)
    err = s.stream.Enqueue(ctx, stream.Job{
        Type: stream.JobTypeProviderImport,
        Data: map[string]any{
            "user_id":  userID.String(),
            "provider": provider,
        },
    })
    if err != nil {
        return nil, fmt.Errorf("enqueue import job: %w", err)
    }

    // 3. Return immediately - import runs in background
    return &ImportResult{
        Provider: provider,
        // Actual counts populated via webhook/polling
    }, nil
}
```

### Route Mounting

```go
// In app.go mount() function
r.Route("/watch", func(r chi.Router) {
    r.Use(app.AuthMiddleware)
    r.Post("/log", watchHistoryHandler.LogWatch)
    r.Get("/history", watchHistoryHandler.GetHistory)
    r.Get("/history/{title_id}", watchHistoryHandler.GetTitleStatus)
    r.Put("/history/{title_id}", watchHistoryHandler.UpdateProgress)
    r.Delete("/history/{title_id}", watchHistoryHandler.RemoveFromHistory)
    r.Post("/import/{provider}", watchHistoryHandler.ImportFromProvider)
})
```

---

## 9. SSE Streaming

### SSE Handler Pattern

Server-Sent Events are used for streaming AI responses to the mobile client:

```go
package chat

func (h *handler) StreamResponse(w http.ResponseWriter, r *http.Request) {
    ctx := r.Context()
    userID := ctx.Value(auth.UserKey).(uuid.UUID)

    // Parse conversation ID from query
    convIDStr := r.URL.Query().Get("conversation_id")
    convID, err := uuid.Parse(convIDStr)
    if err != nil {
        utils.BadRequest(w, "Invalid conversation ID", nil)
        return
    }

    // Set SSE headers
    w.Header().Set("Content-Type", "text/event-stream")
    w.Header().Set("Cache-Control", "no-cache")
    w.Header().Set("Connection", "keep-alive")
    w.Header().Set("X-Accel-Buffering", "no") // Disable nginx buffering

    // Get flusher for streaming
    flusher, ok := w.(http.Flusher)
    if !ok {
        slog.ErrorContext(ctx, "Streaming not supported")
        http.Error(w, "Streaming not supported", http.StatusInternalServerError)
        return
    }

    // Write initial response to establish connection
    w.WriteHeader(http.StatusOK)
    flusher.Flush()

    // Create channel for AI response chunks
    chunks := make(chan StreamChunk, 100)
    errCh := make(chan error, 1)

    // Start AI response generation
    go func() {
        defer close(chunks)
        if err := h.service.GenerateResponse(ctx, userID, convID, chunks); err != nil {
            errCh <- err
        }
    }()

    // Stream chunks to client
    for {
        select {
        case <-ctx.Done():
            // Client disconnected
            slog.InfoContext(ctx, "Client disconnected from SSE")
            return

        case err := <-errCh:
            slog.ErrorContext(ctx, "AI generation error", "error", err)
            writeSSEEvent(w, flusher, "error", "", map[string]string{
                "message": "Failed to generate response",
            })
            return

        case chunk, ok := <-chunks:
            if !ok {
                // Stream complete
                writeSSEEvent(w, flusher, "done", "", map[string]string{
                    "message_id": chunk.MessageID,
                })
                return
            }

            // Send chunk to client
            if err := writeSSEEvent(w, flusher, "chunk", "", chunk); err != nil {
                slog.ErrorContext(ctx, "Failed to write SSE", "error", err)
                return
            }
        }
    }
}
```

### SSE Helper Functions

```go
package chat

import (
    "encoding/json"
    "fmt"
    "net/http"
    "strings"
)

// writeSSEEvent writes a formatted SSE event
func writeSSEEvent(w http.ResponseWriter, flusher http.Flusher, event, id string, data any) error {
    // Write event ID if provided
    if id != "" {
        if _, err := fmt.Fprintf(w, "id: %s\n", id); err != nil {
            return err
        }
    }

    // Write event type
    if event != "" {
        if _, err := fmt.Fprintf(w, "event: %s\n", event); err != nil {
            return err
        }
    }

    // Write data (JSON encoded)
    jsonData, err := json.Marshal(data)
    if err != nil {
        return err
    }

    // Handle multi-line data
    for _, line := range strings.Split(string(jsonData), "\n") {
        if _, err := fmt.Fprintf(w, "data: %s\n", line); err != nil {
            return err
        }
    }

    // End event with blank line
    if _, err := fmt.Fprint(w, "\n"); err != nil {
        return err
    }

    flusher.Flush()
    return nil
}

// StreamChunk represents a piece of the AI response
type StreamChunk struct {
    MessageID string `json:"message_id,omitempty"`
    Content   string `json:"content"`
    Done      bool   `json:"done"`
}
```

### SSE Event Format

The client receives events in this format:

```
event: chunk
data: {"content":"Hello","done":false}

event: chunk  
data: {"content":", I'm Milo!","done":false}

event: chunk
data: {"content":" How can I help you today?","done":false}

event: done
data: {"message_id":"550e8400-e29b-41d4-a716-446655440000"}

```

Error event:
```
event: error
data: {"message":"Failed to generate response"}

```

---

## 10. Redis Streams (Async Jobs)

### Job Producer

The Go backend enqueues jobs for the Python AI service:

```go
package stream

import (
    "context"
    "encoding/json"
    "fmt"
    "time"

    "github.com/google/uuid"
    "github.com/redis/go-redis/v9"
)

const (
    JobStreamKey    = "milo:jobs"
    ReplyStreamKey  = "milo:replies"
)

type Job struct {
    ID        string         `json:"id"`
    Type      string         `json:"type"`
    Data      map[string]any `json:"data"`
    CreatedAt time.Time      `json:"created_at"`
}

type Producer interface {
    Enqueue(ctx context.Context, job Job) error
    EnqueueAndWait(ctx context.Context, job Job, timeout time.Duration) (*JobResult, error)
}

type redisProducer struct {
    client *redis.Client
}

func NewRedisProducer(client *redis.Client) Producer {
    return &redisProducer{client: client}
}

func (p *redisProducer) Enqueue(ctx context.Context, job Job) error {
    if job.ID == "" {
        job.ID = uuid.NewString()
    }
    job.CreatedAt = time.Now()

    data, err := json.Marshal(job)
    if err != nil {
        return fmt.Errorf("marshal job: %w", err)
    }

    _, err = p.client.XAdd(ctx, &redis.XAddArgs{
        Stream: JobStreamKey,
        ID:     "*",
        Values: map[string]any{
            "job_id":   job.ID,
            "type":     job.Type,
            "payload":  string(data),
            "reply_to": ReplyStreamKey,
        },
    }).Result()

    if err != nil {
        return fmt.Errorf("xadd: %w", err)
    }

    return nil
}
```

### Waiting for Responses

```go
type JobResult struct {
    JobID   string         `json:"job_id"`
    Success bool           `json:"success"`
    Data    map[string]any `json:"data,omitempty"`
    Error   string         `json:"error,omitempty"`
}

func (p *redisProducer) EnqueueAndWait(ctx context.Context, job Job, timeout time.Duration) (*JobResult, error) {
    if job.ID == "" {
        job.ID = uuid.NewString()
    }

    // Enqueue the job
    if err := p.Enqueue(ctx, job); err != nil {
        return nil, err
    }

    // Wait for reply
    deadline := time.Now().Add(timeout)
    lastID := "0-0"

    for time.Now().Before(deadline) {
        // Check for cancellation
        select {
        case <-ctx.Done():
            return nil, ctx.Err()
        default:
        }

        // Poll for replies
        results, err := p.client.XRead(ctx, &redis.XReadArgs{
            Streams: []string{ReplyStreamKey, lastID},
            Block:   2 * time.Second,
            Count:   10,
        }).Result()

        if err == redis.Nil {
            continue
        }
        if err != nil {
            return nil, fmt.Errorf("xread: %w", err)
        }

        // Check results for our job
        for _, stream := range results {
            for _, msg := range stream.Messages {
                lastID = msg.ID

                msgJobID, _ := msg.Values["job_id"].(string)
                if msgJobID != job.ID {
                    continue
                }

                // Found our reply
                var result JobResult
                if payload, ok := msg.Values["payload"].(string); ok {
                    json.Unmarshal([]byte(payload), &result)
                }
                result.JobID = job.ID

                return &result, nil
            }
        }
    }

    return nil, fmt.Errorf("timeout waiting for job %s", job.ID)
}
```

### Noop Producer (for testing/fallback)

```go
type noopProducer struct{}

func NewNoopProducer() Producer {
    return &noopProducer{}
}

func (p *noopProducer) Enqueue(ctx context.Context, job Job) error {
    slog.WarnContext(ctx, "NoopProducer: job not enqueued", "type", job.Type)
    return nil
}

func (p *noopProducer) EnqueueAndWait(ctx context.Context, job Job, timeout time.Duration) (*JobResult, error) {
    return nil, fmt.Errorf("AI service not available (noop producer)")
}
```

### Job Types

```go
// Job type constants
const (
    JobTypeChatRespond       = "chat.respond"
    JobTypeExtractMemory     = "memory.extract"
    JobTypeGenerateEmbedding = "embedding.generate"
    JobTypeProviderImport    = "provider.import"   // Import watch history FROM provider
    JobTypeWatchLog          = "watch.log"         // Log watch entry (from AI chat extraction)
)

// Usage in service
func (s *chatService) SendMessage(ctx context.Context, userID uuid.UUID, body SendMessageBody) (*MessageResponse, error) {
    // ... save message ...

    // Enqueue AI processing
    err := s.stream.Enqueue(ctx, stream.Job{
        Type: stream.JobTypeChatRespond,
        Data: map[string]any{
            "conversation_id": convID.String(),
            "message_id":      msg.ID.String(),
            "user_id":         userID.String(),
            "content":         body.Content,
        },
    })
    if err != nil {
        slog.ErrorContext(ctx, "Failed to enqueue AI job", "error", err)
        // Don't fail - message is saved, AI will process later
    }

    return toMessageResponse(msg), nil
}
```

---

## 11. Logging & Observability

### Logger Configuration

```go
package logging

import (
    "log/slog"
    "os"
    "strings"
)

type Config struct {
    Level   string // debug, info, warn, error
    Format  string // json, text (auto-detect if empty)
    Env     string // dev, prod
    Version string // Build version
}

func New(cfg Config) *slog.Logger {
    level := parseLevel(cfg.Level)
    useJSON := cfg.Format == "json" || (cfg.Format == "" && cfg.Env == "prod")

    opts := &slog.HandlerOptions{
        Level:     level,
        AddSource: useJSON, // Source info in production only
    }

    var base slog.Handler
    if useJSON {
        base = slog.NewJSONHandler(os.Stdout, opts)
    } else {
        base = slog.NewTextHandler(os.Stdout, opts)
    }

    // Layer: PII sanitizer → context injector → base
    safe := newSanitizingHandler(base)
    ctx := newContextHandler(safe)

    return slog.New(ctx).With(
        "app", "milo-api",
        "env", cfg.Env,
        "version", cfg.Version,
    )
}

func parseLevel(s string) slog.Level {
    switch strings.ToLower(strings.TrimSpace(s)) {
    case "debug":
        return slog.LevelDebug
    case "warn", "warning":
        return slog.LevelWarn
    case "error":
        return slog.LevelError
    default:
        return slog.LevelInfo
    }
}
```

### Context-Scoped Logging

```go
package logging

import (
    "context"
    "log/slog"
)

type ctxKey struct{}

// With adds attributes to the context for later logging
func With(ctx context.Context, args ...any) context.Context {
    existing, _ := ctx.Value(ctxKey{}).([]any)
    return context.WithValue(ctx, ctxKey{}, append(existing, args...))
}

// contextHandler injects context attributes into every log record
type contextHandler struct {
    handler slog.Handler
}

func newContextHandler(h slog.Handler) *contextHandler {
    return &contextHandler{handler: h}
}

func (h *contextHandler) Enabled(ctx context.Context, level slog.Level) bool {
    return h.handler.Enabled(ctx, level)
}

func (h *contextHandler) Handle(ctx context.Context, r slog.Record) error {
    if attrs, ok := ctx.Value(ctxKey{}).([]any); ok {
        r.Add(attrs...)
    }
    return h.handler.Handle(ctx, r)
}

func (h *contextHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
    return &contextHandler{handler: h.handler.WithAttrs(attrs)}
}

func (h *contextHandler) WithGroup(name string) slog.Handler {
    return &contextHandler{handler: h.handler.WithGroup(name)}
}
```

### PII Sanitization

```go
package logging

import (
    "log/slog"
    "strings"
)

var sensitiveKeys = map[string]bool{
    "password":      true,
    "token":         true,
    "secret":        true,
    "authorization": true,
    "cookie":        true,
    "api_key":       true,
    "apikey":        true,
    "access_token":  true,
    "refresh_token": true,
    "id_token":      true,
}

type sanitizingHandler struct {
    handler slog.Handler
}

func newSanitizingHandler(h slog.Handler) *sanitizingHandler {
    return &sanitizingHandler{handler: h}
}

func (h *sanitizingHandler) Enabled(ctx context.Context, level slog.Level) bool {
    return h.handler.Enabled(ctx, level)
}

func (h *sanitizingHandler) Handle(ctx context.Context, r slog.Record) error {
    sanitized := slog.NewRecord(r.Time, r.Level, r.Message, r.PC)
    r.Attrs(func(a slog.Attr) bool {
        sanitized.AddAttrs(h.sanitizeAttr(a))
        return true
    })
    return h.handler.Handle(ctx, sanitized)
}

func (h *sanitizingHandler) sanitizeAttr(a slog.Attr) slog.Attr {
    key := strings.ToLower(a.Key)
    if sensitiveKeys[key] || strings.Contains(key, "secret") || strings.Contains(key, "password") {
        return slog.String(a.Key, "[REDACTED]")
    }
    return a
}

func (h *sanitizingHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
    sanitized := make([]slog.Attr, len(attrs))
    for i, a := range attrs {
        sanitized[i] = h.sanitizeAttr(a)
    }
    return &sanitizingHandler{handler: h.handler.WithAttrs(sanitized)}
}

func (h *sanitizingHandler) WithGroup(name string) slog.Handler {
    return &sanitizingHandler{handler: h.handler.WithGroup(name)}
}
```

### Logging Patterns

```go
// In handlers - always use context
func (h *handler) SendMessage(w http.ResponseWriter, r *http.Request) {
    ctx := r.Context()

    // Error logging with context
    if err := utils.Read(r, &body); err != nil {
        slog.ErrorContext(ctx, "Failed to parse request", "error", err)
        utils.BadRequest(w, "Invalid request body", nil)
        return
    }

    // Info logging
    slog.InfoContext(ctx, "Message sent", 
        "conversation_id", convID,
        "message_length", len(body.Content),
    )
}

// In services - accept and use context
func (s *chatService) SendMessage(ctx context.Context, userID uuid.UUID, body SendMessageBody) (*MessageResponse, error) {
    // Debug logging
    slog.DebugContext(ctx, "Creating message",
        "user_id", userID,
        "has_conversation", body.ConversationID != "",
    )

    // Warning for non-fatal issues
    if err := s.stream.Enqueue(ctx, job); err != nil {
        slog.WarnContext(ctx, "Failed to enqueue AI job, will retry",
            "error", err,
            "job_type", job.Type,
        )
    }
}
```

---

## 12. Implementation Checklist

### Bootstrap Sequence

When starting the Milo API from scratch:

1. **Initialize Go module**
   ```bash
   mkdir -p api && cd api
   go mod init github.com/vasujain275/milo
   ```

2. **Install core dependencies**
   ```bash
   go get github.com/go-chi/chi/v5
   go get github.com/jackc/pgx/v5
   go get github.com/pressly/goose/v3
   go get github.com/sqlc-dev/sqlc/cmd/sqlc
   go get github.com/golang-jwt/jwt/v5
   go get github.com/coreos/go-oidc/v3/oidc
   go get github.com/redis/go-redis/v9
   go get github.com/go-playground/validator/v10
   go get github.com/google/uuid
   go get golang.org/x/crypto
   ```

3. **Create directory structure**
   ```bash
   mkdir -p cmd
   mkdir -p internal/adapters/postgres/{migrations,queries,sqlc}
   mkdir -p internal/{auth,users,chat,providers,entities,discover}
   mkdir -p internal/{cache,env,logging,ratelimit,stream,utils}
   ```

4. **Create sqlc.yaml** (copy from Section 4.1)

5. **Create initial migration**
   ```bash
   touch internal/adapters/postgres/migrations/00001_initial_schema.sql
   touch internal/adapters/postgres/migrations/embed.go
   ```

6. **Generate SQLC code**
   ```bash
   sqlc generate
   ```

7. **Create utility packages** (utils, env, logging)

8. **Create auth package** (Google OAuth, JWT)

9. **Create main.go and app.go**

10. **Wire first feature** (users)

### Watch History Implementation

Core watch tracking module (local-first architecture):

- [ ] Create `internal/watchhistory/` module
  - [ ] `types.go` — LogWatchBody, WatchEntry, HistoryFilters, ImportResult
  - [ ] `service.go` — WatchHistoryService interface and implementation
  - [ ] `handler.go` — HTTP handlers for `/watch/*` routes
- [ ] Create `internal/entities/` module (if not exists)
  - [ ] `resolver.go` — Title resolution across providers
  - [ ] Full-text search integration with `unified_titles`
- [ ] Add SQLC queries in `queries/watch_history.sql`
  - [ ] LogWatch, ImportFromProvider, GetWatchHistoryForUser, etc.
- [ ] Add `watch.log` job type for AI-triggered watch logging
- [ ] Add `provider.import` job type for async provider imports
- [ ] Mount `/watch/*` routes in `app.go`
- [ ] Update provider service to use import-only flow

### Adding a New Feature Module

1. **Create package directory**
   ```bash
   mkdir internal/newfeature
   ```

2. **Create types.go**
   - Request body structs with validation tags
   - Response DTO structs
   - Domain error variables

3. **Create SQL queries**
   ```bash
   touch internal/adapters/postgres/queries/newfeature.sql
   sqlc generate
   ```

4. **Create service.go**
   - Define `Service` interface
   - Implement private `newfeatureService` struct
   - Add `NewService` constructor

5. **Create handler.go**
   - Define `handler` struct
   - Add `NewHandler` constructor
   - Implement HTTP handler methods

6. **Wire in app.go**
   - Create service instance
   - Create handler instance
   - Mount routes

### Pre-Flight Checks

Before deploying:

- [ ] All environment variables documented in `.env.example`
- [ ] Migrations are idempotent (re-runnable)
- [ ] SQLC generated code committed
- [ ] No sensitive data in logs (check sanitizer)
- [ ] Health endpoint returns 200
- [ ] Auth middleware rejects invalid tokens
- [ ] Rate limiting configured for auth endpoints
- [ ] SSE endpoints excluded from timeout middleware
- [ ] Redis connection has fallback behavior
- [ ] Graceful shutdown handles in-flight requests

### Common Gotchas

| Issue | Solution |
|-------|----------|
| SQLC not finding queries | Check `sqlc.yaml` paths match actual directories |
| JWT validation fails | Ensure signing method matches (HS256) |
| SSE not streaming | Check `X-Accel-Buffering: no` header for nginx |
| Context values nil | Check middleware order — auth before handlers |
| pgx.ErrNoRows panic | Always check with `errors.Is()` before using result |
| Nullable fields wrong | Use `pgtype.Text` helpers, not raw strings |

---

## Appendix: Import Reference

```go
// Standard library
import (
    "context"
    "encoding/json"
    "errors"
    "fmt"
    "log/slog"
    "net/http"
    "time"
)

// Router
import "github.com/go-chi/chi/v5"
import "github.com/go-chi/chi/v5/middleware"

// Database
import "github.com/jackc/pgx/v5"
import "github.com/jackc/pgx/v5/pgxpool"
import "github.com/jackc/pgx/v5/pgtype"

// SQLC generated
import repo "github.com/vasujain275/milo/internal/adapters/postgres/sqlc"

// Auth
import "github.com/golang-jwt/jwt/v5"
import "github.com/coreos/go-oidc/v3/oidc"
import "golang.org/x/crypto/bcrypt"

// Redis
import "github.com/redis/go-redis/v9"

// Validation
import "github.com/go-playground/validator/v10"

// UUID
import "github.com/google/uuid"
```
