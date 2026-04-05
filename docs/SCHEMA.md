# Milo — Database Schema

**Version:** 0.1 (MVP)  
**Status:** Pre-development  
**Last Updated:** April 2026

---

## Table of Contents

1. [Philosophy](#1-philosophy)
2. [Conventions](#2-conventions)
3. [Schema Overview](#3-schema-overview)
4. [Auth Domain](#4-auth-domain)
   - [users](#41-users)
   - [sessions](#42-sessions)
   - [refresh_tokens](#43-refresh_tokens)
   - [provider_tokens](#44-provider_tokens)
   - [oauth_states](#45-oauth_states)
5. [Core Domain](#5-core-domain)
   - [conversations](#51-conversations)
   - [messages](#52-messages)
   - [watch_history](#53-watch_history)
   - [unified_titles](#54-unified_titles)
   - [title_provider_ids](#55-title_provider_ids)
   - [title_metadata_cache](#56-title_metadata_cache)
   - [user_preferences](#57-user_preferences)
   - [taste_quiz_responses](#58-taste_quiz_responses)
6. [User Features Domain](#6-user-features-domain)
   - [feedback](#61-feedback)
   - [blocked_titles](#62-blocked_titles)
   - [watchlist](#63-watchlist)
   - [notification_preferences](#64-notification_preferences)
7. [Indexes Deep Dive](#7-indexes-deep-dive)
8. [Migration Strategy](#8-migration-strategy)
9. [SQLC Query Patterns](#9-sqlc-query-patterns)
10. [Data Lifecycle](#10-data-lifecycle)

---

## 1. Philosophy

### PostgreSQL as Source of Truth

PostgreSQL is Milo's primary data store for all structured, transactional data. Vector embeddings live in Qdrant, graph relationships in FalkorDB, but the authoritative record of users, conversations, and preferences lives here.

```
┌─────────────────────────────────────────────────────────────────────────────┐
│                          Milo Data Architecture                              │
│                                                                             │
│  ┌─────────────────┐  ┌─────────────────┐  ┌─────────────────┐              │
│  │   PostgreSQL    │  │     Qdrant      │  │    FalkorDB     │              │
│  │                 │  │                 │  │                 │              │
│  │  Source of      │  │  Semantic       │  │  Graph          │              │
│  │  Truth          │──│  Search         │──│  Traversal      │              │
│  │                 │  │                 │  │                 │              │
│  │  Users, Auth,   │  │  Title vectors  │  │  Relationships  │              │
│  │  Conversations, │  │  Preference     │  │  Similar titles │              │
│  │  Messages,      │  │  embeddings     │  │  User → Genre   │              │
│  │  Preferences    │  │                 │  │  preferences    │              │
│  └─────────────────┘  └─────────────────┘  └─────────────────┘              │
│                                                                             │
└─────────────────────────────────────────────────────────────────────────────┘
```

### Design Principles

| Principle | Implementation |
|-----------|----------------|
| **UUID Primary Keys** | All entities use UUIDs for global uniqueness and no information leakage |
| **TIMESTAMPTZ Everywhere** | All timestamps are timezone-aware (stored as UTC) |
| **TEXT Over VARCHAR** | Use `TEXT` unless a specific length constraint is required |
| **JSONB for Flexibility** | Embedded data (message cards) uses JSONB for schema evolution |
| **Explicit Over Implicit** | No magic columns, all behavior is documented |
| **Soft Delete Where Needed** | User-facing data uses `deleted_at`, security data uses hard delete |
| **Audit Trail** | `created_at` and `updated_at` on all tables |

### Why These Choices

**UUID over SERIAL:**
- No enumeration attacks (can't guess user IDs)
- Safe for client exposure (no leaking total user count)
- Works across distributed systems if needed later
- Generated client-side for optimistic inserts

**TIMESTAMPTZ over TIMESTAMP:**
- Stores as UTC internally
- Automatic conversion to client timezone
- No ambiguity during DST transitions
- Required for global user base

**TEXT over VARCHAR(n):**
- PostgreSQL stores them identically
- No artificial truncation
- CHECK constraints for validation when needed
- Avoids migration headaches when limits change

**JSONB for Embedded Data:**
- Message cards are tightly coupled to messages
- Schema can evolve without migrations
- Fast read access (no JOINs)
- GIN indexing when querying needed

---

## 2. Conventions

### Naming Conventions

| Element | Convention | Example |
|---------|------------|---------|
| Tables | `snake_case`, plural | `users`, `provider_tokens` |
| Columns | `snake_case` | `user_id`, `created_at` |
| Primary Keys | `id` | `id UUID PRIMARY KEY` |
| Foreign Keys | `{table_singular}_id` | `user_id`, `conversation_id` |
| Timestamps | `*_at` suffix | `created_at`, `updated_at`, `deleted_at` |
| Booleans | `is_*` or `has_*` prefix | `is_active`, `has_verified` |
| Indexes | `idx_{table}_{columns}` | `idx_sessions_user_id_revoked_at` |
| Unique Constraints | `uq_{table}_{columns}` | `uq_users_google_id` |
| Check Constraints | `chk_{table}_{description}` | `chk_preferences_confidence_range` |
| Foreign Keys | `fk_{table}_{ref_table}` | `fk_sessions_users` |

### Standard Columns

Every table includes these audit columns:

```sql
created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
```

Tables with soft delete also include:

```sql
deleted_at TIMESTAMPTZ NULL
```

### Type Mappings (SQLC)

Configure `sqlc.yaml` type overrides for proper Go type generation:

```yaml
version: "2"
sql:
  - engine: "postgresql"
    queries: "internal/adapters/postgres/queries"
    schema: "internal/adapters/postgres/migrations"
    gen:
      go:
        package: "repo"
        out: "internal/adapters/postgres/sqlc"
        sql_package: "pgx/v5"
        emit_json_tags: true
        emit_empty_slices: true
        overrides:
          - db_type: "uuid"
            go_type:
              import: "github.com/google/uuid"
              type: "UUID"
          - db_type: "timestamptz"
            go_type: "time.Time"
          - db_type: "inet"
            go_type: "string"
          - db_type: "jsonb"
            go_type: "json.RawMessage"
            nullable: true
```

### Enum Strategy: CHECK Constraints

Milo avoids PostgreSQL native ENUMs in favor of TEXT with CHECK constraints:

**Why?**
- Native ENUMs require `ALTER TYPE` which takes ACCESS EXCLUSIVE lock
- Adding values to large tables can cause downtime
- CHECK constraints can be modified with less locking
- SQLC generates clean Go constants from comments

```sql
-- Instead of: CREATE TYPE device_type AS ENUM ('android', 'ios', 'unknown');
-- Use:
device_type TEXT NOT NULL DEFAULT 'unknown',
CONSTRAINT chk_sessions_device_type CHECK (device_type IN ('android', 'ios', 'web', 'unknown'))
```

---

## 3. Schema Overview

### Entity Relationship Diagram (ASCII)

```
┌─────────────────────────────────────────────────────────────────────────────┐
│                              Milo PostgreSQL Schema                          │
├─────────────────────────────────────────────────────────────────────────────┤
│                                                                             │
│  AUTH DOMAIN                                                                │
│  ═══════════                                                                │
│                                                                             │
│  ┌─────────────────┐       ┌─────────────────┐       ┌─────────────────┐   │
│  │     users       │       │    sessions     │       │ refresh_tokens  │   │
│  ├─────────────────┤       ├─────────────────┤       ├─────────────────┤   │
│  │ id (PK)         │◀──┐   │ id (PK)         │       │ id (PK)         │   │
│  │ google_id (UQ)  │   │   │ user_id (FK) ───│───────│ session_id (FK)─│─┐ │
│  │ email (UQ)      │   │   │ device_name     │       │ family_id       │ │ │
│  │ name            │   │   │ device_type     │       │ token_hash      │ │ │
│  │ picture_url     │   │   │ ip_address      │       │ expires_at      │ │ │
│  │ created_at      │   │   │ user_agent      │       │ revoked         │ │ │
│  │ updated_at      │   │   │ last_used_at    │       │ created_at      │ │ │
│  │ deleted_at      │   │   │ created_at      │       └────────┬────────┘ │ │
│  └────────┬────────┘   │   │ revoked_at      │                │          │ │
│           │            │   └────────┬────────┘                └──────────┘ │
│           │            │            │                                      │
│           │            └────────────┴──────────────────────────────────┐   │
│           │                                                            │   │
│           │   ┌─────────────────┐       ┌─────────────────┐            │   │
│           │   │ provider_tokens │       │  oauth_states   │            │   │
│           │   ├─────────────────┤       ├─────────────────┤            │   │
│           └───│ user_id (FK)    │       │ id (PK)         │            │   │
│               │ provider        │       │ user_id (FK) ───│────────────┘   │
│               │ provider_user_id│       │ provider        │                │
│               │ access_token    │       │ state (UQ)      │                │
│               │ refresh_token   │       │ code_verifier   │                │
│               │ expires_at      │       │ redirect_uri    │                │
│               │ created_at      │       │ expires_at      │                │
│               │ updated_at      │       │ created_at      │                │
│               └─────────────────┘       └─────────────────┘                │
│                                                                             │
├─────────────────────────────────────────────────────────────────────────────┤
│                                                                             │
│  CORE DOMAIN                                                                │
│  ═══════════                                                                │
│                                                                             │
│  ┌─────────────────┐       ┌─────────────────┐                             │
│  │  conversations  │       │    messages     │                             │
│  ├─────────────────┤       ├─────────────────┤                             │
│  │ id (PK)         │◀──────│ conversation_id │                             │
│  │ user_id (FK) ───│───┐   │ id (PK)         │                             │
│  │ title           │   │   │ role            │                             │
│  │ created_at      │   │   │ content         │                             │
│  │ updated_at      │   │   │ cards (JSONB)   │                             │
│  │ deleted_at      │   │   │ tokens_used     │                             │
│  └─────────────────┘   │   │ created_at      │                             │
│                        │   │ updated_at      │                             │
│                        │   │ deleted_at      │                             │
│                        │   └─────────────────┘                             │
│                        │                                                   │
│  ┌─────────────────┐   │   ┌─────────────────┐       ┌─────────────────┐   │
│  │  watch_history  │   │   │ unified_titles  │◀──────│title_provider_ids│  │
│  ├─────────────────┤   │   ├─────────────────┤       ├─────────────────┤   │
│  │ id (PK)         │   │   │ id (PK)         │       │ id (PK)         │   │
│  │ user_id (FK) ───│───┘   │ canonical_name  │       │ unified_title_id│   │
│  │ unified_title_id│───────│ title_type      │       │ provider        │   │
│  │ source          │       │ year            │       │ provider_id     │   │
│  │ status          │       │ poster_url      │       │ created_at      │   │
│  │ progress        │       │ created_at      │       └─────────────────┘   │
│  │ rating          │       │ updated_at      │                             │
│  │ watched_at      │       └─────────────────┘                             │
│  │ created_at      │                                                       │
│  │ updated_at      │   ┌─────────────────┐                                 │
│  └─────────────────┘   │ user_preferences│                                 │
│                        ├─────────────────┤                                 │
│                        │ id (PK)         │                                 │
│                        │ user_id (FK) ───│─────────────────────────────┐   │
│                        │ preference_type │                             │   │
│                        │ value           │                             │   │
│                        │ confidence      │                             │   │
│                        │ source          │                             │   │
│                        │ created_at      │                             │   │
│                        │ updated_at      │                             │   │
│                        └─────────────────┘                             │   │
│                                                                         │   │
│                        ┌─────────────────┐                             │   │
│                        │taste_quiz_resp. │                             │   │
│                        ├─────────────────┤                             │   │
│                        │ id (PK)         │                             │   │
│                        │ user_id (FK) ───│─────────────────────────────┘   │
│                        │ question_id     │                                 │
│                        │ answer_value    │                                 │
│                        │ created_at      │                                 │
│                        └─────────────────┘                                 │
│                                                                             │
├─────────────────────────────────────────────────────────────────────────────┤
│                                                                             │
│  USER FEATURES DOMAIN                                                       │
│  ════════════════════                                                       │
│                                                                             │
│  ┌─────────────────┐   ┌─────────────────┐   ┌─────────────────┐           │
│  │    feedback     │   │ blocked_titles  │   │    watchlist    │           │
│  ├─────────────────┤   ├─────────────────┤   ├─────────────────┤           │
│  │ id (PK)         │   │ id (PK)         │   │ id (PK)         │           │
│  │ user_id (FK)    │   │ user_id (FK)    │   │ user_id (FK)    │           │
│  │ message_id (FK) │   │ unified_title_id│   │ unified_title_id│           │
│  │ unified_title_id│   │ reason          │   │ priority        │           │
│  │ feedback_type   │   │ created_at      │   │ notes           │           │
│  │ comment         │   └─────────────────┘   │ added_at        │           │
│  │ created_at      │                         │ created_at      │           │
│  └─────────────────┘   ┌─────────────────┐   │ updated_at      │           │
│                        │notification_prefs│   └─────────────────┘           │
│                        ├─────────────────┤                                 │
│                        │ id (PK)         │                                 │
│                        │ user_id (FK,UQ) │                                 │
│                        │ push_enabled    │                                 │
│                        │ email_enabled   │                                 │
│                        │ digest_frequency│                                 │
│                        │ created_at      │                                 │
│                        │ updated_at      │                                 │
│                        └─────────────────┘                                 │
│                                                                             │
└─────────────────────────────────────────────────────────────────────────────┘
```

### Table Count Summary

| Domain | Tables | Purpose |
|--------|--------|---------|
| **Auth** | 5 | User accounts, sessions, tokens, OAuth |
| **Core** | 7 | Conversations, messages, media entities, preferences, quiz responses |
| **User Features** | 4 | Feedback, watchlist, blocked titles, notifications |
| **Total** | 16 | |

---

## 4. Auth Domain

The authentication domain handles user identity, session management, and OAuth token storage.

### 4.1 users

Primary user account table. One row per Milo user. Created on first Google OAuth sign-in.

#### DDL

```sql
-- Table: users
-- Purpose: Primary user accounts, linked via Google OAuth
-- Soft Delete: Yes (deleted_at)

CREATE TABLE users (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    
    -- Google OAuth identity
    google_id TEXT NOT NULL,
    email TEXT NOT NULL,
    name TEXT NOT NULL,
    picture_url TEXT,
    
    -- Profile customization
    nickname TEXT,
    
    -- Onboarding tracking
    onboarding_completed_at TIMESTAMPTZ NULL,
    provider_connections_shown BOOLEAN DEFAULT FALSE,
    
    -- Feature flags
    anime_enabled BOOLEAN DEFAULT FALSE,
    
    -- Audit timestamps
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at TIMESTAMPTZ NULL,
    
    -- Constraints
    CONSTRAINT uq_users_google_id UNIQUE (google_id),
    CONSTRAINT uq_users_email UNIQUE (email)
);

-- Indexes
CREATE INDEX idx_users_email ON users (email) WHERE deleted_at IS NULL;
CREATE INDEX idx_users_google_id ON users (google_id) WHERE deleted_at IS NULL;
CREATE INDEX idx_users_deleted_at ON users (deleted_at) WHERE deleted_at IS NOT NULL;

-- Comments
COMMENT ON TABLE users IS 'Primary user accounts, linked via Google OAuth';
COMMENT ON COLUMN users.id IS 'Unique user identifier (UUID v4)';
COMMENT ON COLUMN users.google_id IS 'Google OAuth subject claim (sub), stable user identifier';
COMMENT ON COLUMN users.email IS 'User email from Google profile, used for display and notifications';
COMMENT ON COLUMN users.name IS 'Display name from Google profile';
COMMENT ON COLUMN users.picture_url IS 'Profile picture URL from Google, may expire';
COMMENT ON COLUMN users.nickname IS 'User chosen display name for Milo';
COMMENT ON COLUMN users.onboarding_completed_at IS 'When user completed onboarding quiz';
COMMENT ON COLUMN users.provider_connections_shown IS 'Whether user has seen provider connection screen';
COMMENT ON COLUMN users.anime_enabled IS 'Whether user has connected AniList (unlocks anime features)';
COMMENT ON COLUMN users.deleted_at IS 'Soft delete timestamp, NULL if active';
```

#### Column Details

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | UUID | No | `gen_random_uuid()` | Primary key, generated UUID v4 |
| `google_id` | TEXT | No | — | Google's `sub` claim, stable across sessions |
| `email` | TEXT | No | — | Email from Google profile |
| `name` | TEXT | No | — | Display name from Google |
| `picture_url` | TEXT | Yes | NULL | Google profile picture URL |
| `nickname` | TEXT | Yes | NULL | User's chosen display name for Milo |
| `onboarding_completed_at` | TIMESTAMPTZ | Yes | NULL | When user completed onboarding quiz |
| `provider_connections_shown` | BOOLEAN | No | FALSE | Whether user has seen provider connection screen |
| `anime_enabled` | BOOLEAN | No | FALSE | Whether user connected AniList (unlocks anime features) |
| `created_at` | TIMESTAMPTZ | No | `NOW()` | Account creation time |
| `updated_at` | TIMESTAMPTZ | No | `NOW()` | Last profile sync from Google |
| `deleted_at` | TIMESTAMPTZ | Yes | NULL | Soft delete timestamp |

#### Key Behaviors

**On First Login:**
- Row inserted with Google profile data
- `id` generated server-side
- Triggers session and token creation

**On Profile Sync:**
- `name`, `email`, `picture_url` updated from Google
- `updated_at` set to current time

**On Account Deletion:**
- `deleted_at` set to current time
- Sessions revoked
- Provider tokens deleted (hard delete for security)
- Data retained for compliance (GDPR right to erasure handled separately)

#### Example SQLC Queries

```sql
-- name: GetUserByID :one
SELECT * FROM users WHERE id = $1 AND deleted_at IS NULL;

-- name: GetUserByGoogleID :one
SELECT * FROM users WHERE google_id = $1 AND deleted_at IS NULL;

-- name: GetUserByEmail :one
SELECT * FROM users WHERE email = $1 AND deleted_at IS NULL;

-- name: UpsertUserFromGoogle :one
INSERT INTO users (google_id, email, name, picture_url)
VALUES ($1, $2, $3, $4)
ON CONFLICT (google_id) DO UPDATE SET
    email = EXCLUDED.email,
    name = EXCLUDED.name,
    picture_url = EXCLUDED.picture_url,
    updated_at = NOW()
RETURNING *;

-- name: SoftDeleteUser :exec
UPDATE users SET deleted_at = NOW(), updated_at = NOW() WHERE id = $1;

-- name: RestoreUser :exec
UPDATE users SET deleted_at = NULL, updated_at = NOW() WHERE id = $1;

-- name: UpdateUserNickname :exec
UPDATE users SET nickname = $2, updated_at = NOW()
WHERE id = $1 AND deleted_at IS NULL;

-- name: CompleteOnboarding :exec  
UPDATE users SET onboarding_completed_at = $2, updated_at = NOW()
WHERE id = $1 AND deleted_at IS NULL;
```

---

### 4.2 sessions

Tracks active login sessions across devices. Enables "Sign out everywhere" and session management UI.

#### DDL

```sql
-- Table: sessions
-- Purpose: Track active sessions per device for session management
-- Soft Delete: No (uses revoked_at for audit trail)

CREATE TABLE sessions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL,
    
    -- Device identification
    device_name TEXT NOT NULL DEFAULT 'Unknown Device',
    device_type TEXT NOT NULL DEFAULT 'unknown',
    ip_address INET,
    user_agent TEXT,
    
    -- Session lifecycle
    last_used_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    revoked_at TIMESTAMPTZ NULL,
    
    -- Constraints
    CONSTRAINT fk_sessions_users FOREIGN KEY (user_id) 
        REFERENCES users(id) ON DELETE CASCADE,
    CONSTRAINT chk_sessions_device_type 
        CHECK (device_type IN ('android', 'ios', 'web', 'unknown'))
);

-- Indexes
CREATE INDEX idx_sessions_user_id ON sessions (user_id);
CREATE INDEX idx_sessions_user_id_active ON sessions (user_id) 
    WHERE revoked_at IS NULL;
CREATE INDEX idx_sessions_last_used_at ON sessions (last_used_at);

-- Comments
COMMENT ON TABLE sessions IS 'Active login sessions per device';
COMMENT ON COLUMN sessions.device_name IS 'Human-readable device name (e.g., "Pixel 8 Pro")';
COMMENT ON COLUMN sessions.device_type IS 'Device platform: android, ios, web, unknown';
COMMENT ON COLUMN sessions.ip_address IS 'Last known IP address (for security display)';
COMMENT ON COLUMN sessions.last_used_at IS 'Updated on each authenticated API request';
COMMENT ON COLUMN sessions.revoked_at IS 'When session was explicitly revoked, NULL if active';
```

#### Column Details

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | UUID | No | `gen_random_uuid()` | Session identifier, included in JWT |
| `user_id` | UUID | No | — | FK to users, cascades on delete |
| `device_name` | TEXT | No | `'Unknown Device'` | Human-readable device identifier |
| `device_type` | TEXT | No | `'unknown'` | Platform enum: android, ios, web, unknown |
| `ip_address` | INET | Yes | NULL | Last client IP for security display |
| `user_agent` | TEXT | Yes | NULL | Full User-Agent string |
| `last_used_at` | TIMESTAMPTZ | No | `NOW()` | Timestamp of last authenticated request |
| `created_at` | TIMESTAMPTZ | No | `NOW()` | Session creation time |
| `revoked_at` | TIMESTAMPTZ | Yes | NULL | When session was revoked |

#### Key Behaviors

**On Login:**
- New session created with device info extracted from request
- Session ID embedded in access token JWT
- Refresh token linked to session

**On Each Request:**
- `last_used_at` updated (batched/debounced in production)
- `ip_address` updated if changed

**On Logout:**
- `revoked_at` set to current time
- All refresh tokens for session invalidated
- Session retained for audit/security review

**On "Sign Out Everywhere":**
- All user sessions have `revoked_at` set
- All refresh tokens revoked

#### Example SQLC Queries

```sql
-- name: CreateSession :one
INSERT INTO sessions (user_id, device_name, device_type, ip_address, user_agent)
VALUES ($1, $2, $3, $4, $5)
RETURNING *;

-- name: GetSessionByID :one
SELECT * FROM sessions WHERE id = $1 AND revoked_at IS NULL;

-- name: GetActiveSessionsForUser :many
SELECT * FROM sessions 
WHERE user_id = $1 AND revoked_at IS NULL
ORDER BY last_used_at DESC;

-- name: UpdateSessionActivity :exec
UPDATE sessions 
SET last_used_at = NOW(), ip_address = $2
WHERE id = $1 AND revoked_at IS NULL;

-- name: RevokeSession :exec
UPDATE sessions SET revoked_at = NOW() WHERE id = $1;

-- name: RevokeAllUserSessions :exec
UPDATE sessions SET revoked_at = NOW() 
WHERE user_id = $1 AND revoked_at IS NULL;

-- name: RevokeOtherSessions :exec
UPDATE sessions SET revoked_at = NOW() 
WHERE user_id = $1 AND id != $2 AND revoked_at IS NULL;

-- name: CountActiveSessions :one
SELECT COUNT(*) FROM sessions WHERE user_id = $1 AND revoked_at IS NULL;
```

---

### 4.3 refresh_tokens

Stores hashed refresh tokens with family tracking for secure token rotation.

#### DDL

```sql
-- Table: refresh_tokens
-- Purpose: Hashed refresh tokens with rotation and reuse detection
-- Soft Delete: No (security-sensitive, hard delete after rotation)

CREATE TABLE refresh_tokens (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    session_id UUID NOT NULL,
    
    -- Token rotation tracking
    family_id UUID NOT NULL,
    generation INT NOT NULL DEFAULT 1,
    
    -- Security
    token_hash TEXT NOT NULL,
    
    -- Lifecycle
    expires_at TIMESTAMPTZ NOT NULL,
    revoked BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    
    -- Constraints
    CONSTRAINT fk_refresh_tokens_sessions FOREIGN KEY (session_id) 
        REFERENCES sessions(id) ON DELETE CASCADE
);

-- Indexes
CREATE INDEX idx_refresh_tokens_session_id ON refresh_tokens (session_id);
CREATE INDEX idx_refresh_tokens_family_id ON refresh_tokens (family_id);
CREATE INDEX idx_refresh_tokens_token_hash ON refresh_tokens (token_hash);
CREATE INDEX idx_refresh_tokens_expires_at ON refresh_tokens (expires_at) 
    WHERE revoked = FALSE;

-- Comments
COMMENT ON TABLE refresh_tokens IS 'Hashed refresh tokens for session persistence';
COMMENT ON COLUMN refresh_tokens.family_id IS 'Groups tokens in a rotation chain, reuse detection';
COMMENT ON COLUMN refresh_tokens.generation IS 'Token generation in family, increments on rotation';
COMMENT ON COLUMN refresh_tokens.token_hash IS 'bcrypt hash of the raw refresh token';
COMMENT ON COLUMN refresh_tokens.revoked IS 'TRUE if token has been used or explicitly revoked';
```

#### Column Details

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | UUID | No | `gen_random_uuid()` | Token record identifier |
| `session_id` | UUID | No | — | FK to sessions, cascades on delete |
| `family_id` | UUID | No | — | Groups tokens from same rotation chain |
| `generation` | INT | No | `1` | Increments with each rotation |
| `token_hash` | TEXT | No | — | bcrypt hash of raw token |
| `expires_at` | TIMESTAMPTZ | No | — | Absolute expiration (30 days from creation) |
| `revoked` | BOOLEAN | No | `FALSE` | Whether token has been revoked |
| `created_at` | TIMESTAMPTZ | No | `NOW()` | Token creation time |

#### Token Rotation Flow

```
┌─────────────────────────────────────────────────────────────────────────────┐
│                         Token Rotation Flow                                  │
│                                                                             │
│  1. Initial Login                                                           │
│     ┌──────────────────────────────────────────────────────────────────┐   │
│     │ family_id: ABC-123, generation: 1, revoked: false                │   │
│     └──────────────────────────────────────────────────────────────────┘   │
│                                                                             │
│  2. Token Refresh (Normal)                                                  │
│     ┌──────────────────────────────────────────────────────────────────┐   │
│     │ family_id: ABC-123, generation: 1, revoked: TRUE  (old token)    │   │
│     └──────────────────────────────────────────────────────────────────┘   │
│     ┌──────────────────────────────────────────────────────────────────┐   │
│     │ family_id: ABC-123, generation: 2, revoked: false (new token)   │   │
│     └──────────────────────────────────────────────────────────────────┘   │
│                                                                             │
│  3. Reuse Detected (Theft Indicator)                                        │
│     If generation-1 token is reused after rotation:                         │
│     → Revoke ENTIRE family (all generations)                               │
│     → Force re-authentication                                               │
│                                                                             │
└─────────────────────────────────────────────────────────────────────────────┘
```

#### Example SQLC Queries

```sql
-- name: CreateRefreshToken :one
INSERT INTO refresh_tokens (session_id, family_id, generation, token_hash, expires_at)
VALUES ($1, $2, $3, $4, $5)
RETURNING *;

-- name: GetRefreshTokenByHash :one
SELECT * FROM refresh_tokens 
WHERE token_hash = $1 AND revoked = FALSE AND expires_at > NOW();

-- name: GetLatestTokenInFamily :one
SELECT * FROM refresh_tokens 
WHERE family_id = $1 
ORDER BY generation DESC LIMIT 1;

-- name: RevokeRefreshToken :exec
UPDATE refresh_tokens SET revoked = TRUE WHERE id = $1;

-- name: RevokeTokenFamily :exec
UPDATE refresh_tokens SET revoked = TRUE WHERE family_id = $1;

-- name: RevokeAllUserTokens :exec
UPDATE refresh_tokens SET revoked = TRUE 
WHERE session_id IN (SELECT id FROM sessions WHERE user_id = $1);

-- name: CleanupExpiredTokens :execrows
DELETE FROM refresh_tokens WHERE expires_at < NOW() - INTERVAL '7 days';
```

---

### 4.4 provider_tokens

Stores encrypted OAuth tokens for external providers (AniList, Trakt).

#### DDL

```sql
-- Table: provider_tokens
-- Purpose: Encrypted OAuth tokens for external providers
-- Soft Delete: No (security-sensitive, hard delete on disconnect)

CREATE TABLE provider_tokens (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL,
    
    -- Provider identification
    provider TEXT NOT NULL,
    provider_user_id TEXT NOT NULL,
    provider_username TEXT,
    
    -- Encrypted tokens (AES-256-GCM)
    access_token_encrypted TEXT NOT NULL,
    refresh_token_encrypted TEXT,
    token_nonce TEXT NOT NULL,
    
    -- Token lifecycle
    expires_at TIMESTAMPTZ,
    scopes TEXT[],
    
    -- Audit timestamps
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    
    -- Constraints
    CONSTRAINT fk_provider_tokens_users FOREIGN KEY (user_id) 
        REFERENCES users(id) ON DELETE CASCADE,
    CONSTRAINT uq_provider_tokens_user_provider UNIQUE (user_id, provider),
    CONSTRAINT chk_provider_tokens_provider 
        CHECK (provider IN ('anilist', 'trakt', 'mal', 'tmdb'))
);

-- Indexes
CREATE INDEX idx_provider_tokens_user_id ON provider_tokens (user_id);
CREATE INDEX idx_provider_tokens_provider ON provider_tokens (provider);
CREATE INDEX idx_provider_tokens_expires_at ON provider_tokens (expires_at) 
    WHERE expires_at IS NOT NULL;

-- Comments
COMMENT ON TABLE provider_tokens IS 'Encrypted OAuth tokens for external providers';
COMMENT ON COLUMN provider_tokens.provider IS 'Provider identifier: anilist, trakt, mal, tmdb';
COMMENT ON COLUMN provider_tokens.provider_user_id IS 'User ID on the external provider';
COMMENT ON COLUMN provider_tokens.provider_username IS 'Display username on provider (for UI)';
COMMENT ON COLUMN provider_tokens.access_token_encrypted IS 'AES-256-GCM encrypted access token';
COMMENT ON COLUMN provider_tokens.refresh_token_encrypted IS 'AES-256-GCM encrypted refresh token';
COMMENT ON COLUMN provider_tokens.token_nonce IS 'Unique nonce for AES-GCM decryption';
COMMENT ON COLUMN provider_tokens.scopes IS 'OAuth scopes granted by user';
```

#### Column Details

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | UUID | No | `gen_random_uuid()` | Token record identifier |
| `user_id` | UUID | No | — | FK to users, cascades on delete |
| `provider` | TEXT | No | — | Provider enum: anilist, trakt, mal, tmdb |
| `provider_user_id` | TEXT | No | — | User's ID on the provider |
| `provider_username` | TEXT | Yes | NULL | Display username for UI |
| `access_token_encrypted` | TEXT | No | — | Encrypted access token |
| `refresh_token_encrypted` | TEXT | Yes | NULL | Encrypted refresh token (not all providers) |
| `token_nonce` | TEXT | No | — | AES-GCM nonce for decryption |
| `expires_at` | TIMESTAMPTZ | Yes | NULL | Token expiration (NULL = no expiry) |
| `scopes` | TEXT[] | Yes | NULL | OAuth scopes for this connection |
| `created_at` | TIMESTAMPTZ | No | `NOW()` | When connection was established |
| `updated_at` | TIMESTAMPTZ | No | `NOW()` | Last token refresh |

#### Encryption Details

```go
// Token encryption uses AES-256-GCM with per-record nonces
// Key derived from PROVIDER_TOKEN_KEY environment variable

type EncryptedToken struct {
    Ciphertext []byte // AES-256-GCM output
    Nonce      []byte // 12-byte random nonce
}

// Stored as base64 in database
access_token_encrypted = base64(ciphertext)
token_nonce = base64(nonce)
```

#### Example SQLC Queries

```sql
-- name: GetProviderToken :one
SELECT * FROM provider_tokens WHERE user_id = $1 AND provider = $2;

-- name: GetAllProviderTokensForUser :many
SELECT * FROM provider_tokens WHERE user_id = $1;

-- name: UpsertProviderToken :one
INSERT INTO provider_tokens (
    user_id, provider, provider_user_id, provider_username,
    access_token_encrypted, refresh_token_encrypted, token_nonce,
    expires_at, scopes
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
ON CONFLICT (user_id, provider) DO UPDATE SET
    provider_user_id = EXCLUDED.provider_user_id,
    provider_username = EXCLUDED.provider_username,
    access_token_encrypted = EXCLUDED.access_token_encrypted,
    refresh_token_encrypted = EXCLUDED.refresh_token_encrypted,
    token_nonce = EXCLUDED.token_nonce,
    expires_at = EXCLUDED.expires_at,
    scopes = EXCLUDED.scopes,
    updated_at = NOW()
RETURNING *;

-- name: DeleteProviderToken :exec
DELETE FROM provider_tokens WHERE user_id = $1 AND provider = $2;

-- name: GetExpiringTokens :many
SELECT * FROM provider_tokens 
WHERE expires_at IS NOT NULL 
  AND expires_at < NOW() + INTERVAL '1 hour'
  AND refresh_token_encrypted IS NOT NULL;
```

---

### 4.5 oauth_states

Temporary storage for OAuth state parameters (CSRF protection and PKCE).

#### DDL

```sql
-- Table: oauth_states
-- Purpose: Temporary CSRF protection for OAuth flows
-- Soft Delete: No (ephemeral, TTL-based cleanup)

CREATE TABLE oauth_states (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL,
    
    -- OAuth flow parameters
    provider TEXT NOT NULL,
    state TEXT NOT NULL,
    code_verifier TEXT,
    redirect_uri TEXT NOT NULL,
    
    -- Lifecycle
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    
    -- Constraints
    CONSTRAINT fk_oauth_states_users FOREIGN KEY (user_id) 
        REFERENCES users(id) ON DELETE CASCADE,
    CONSTRAINT uq_oauth_states_state UNIQUE (state),
    CONSTRAINT chk_oauth_states_provider 
        CHECK (provider IN ('anilist', 'trakt', 'mal', 'tmdb'))
);

-- Indexes
CREATE INDEX idx_oauth_states_state ON oauth_states (state);
CREATE INDEX idx_oauth_states_expires_at ON oauth_states (expires_at);

-- Comments
COMMENT ON TABLE oauth_states IS 'Temporary OAuth state for CSRF protection (10-minute TTL)';
COMMENT ON COLUMN oauth_states.state IS 'Random state token, sent to provider and verified on callback';
COMMENT ON COLUMN oauth_states.code_verifier IS 'PKCE code verifier (if provider supports PKCE)';
COMMENT ON COLUMN oauth_states.redirect_uri IS 'Expected redirect URI for validation';
COMMENT ON COLUMN oauth_states.expires_at IS 'State expires after 10 minutes';
```

#### Column Details

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | UUID | No | `gen_random_uuid()` | State record identifier |
| `user_id` | UUID | No | — | User initiating OAuth flow |
| `provider` | TEXT | No | — | Target provider |
| `state` | TEXT | No | — | Random state token (cryptographically random) |
| `code_verifier` | TEXT | Yes | NULL | PKCE verifier (43-128 characters) |
| `redirect_uri` | TEXT | No | — | Expected callback URI |
| `expires_at` | TIMESTAMPTZ | No | — | 10 minutes from creation |
| `created_at` | TIMESTAMPTZ | No | `NOW()` | State creation time |

#### Example SQLC Queries

```sql
-- name: CreateOAuthState :one
INSERT INTO oauth_states (user_id, provider, state, code_verifier, redirect_uri, expires_at)
VALUES ($1, $2, $3, $4, $5, NOW() + INTERVAL '10 minutes')
RETURNING *;

-- name: GetOAuthStateByState :one
SELECT * FROM oauth_states WHERE state = $1 AND expires_at > NOW();

-- name: DeleteOAuthState :exec
DELETE FROM oauth_states WHERE id = $1;

-- name: CleanupExpiredOAuthStates :execrows
DELETE FROM oauth_states WHERE expires_at < NOW();
```

---

## 5. Core Domain

The core domain handles conversations, messages, media tracking, and user preferences.

### 5.1 conversations

Chat sessions between users and Milo.

#### DDL

```sql
-- Table: conversations
-- Purpose: Chat sessions, each containing multiple messages
-- Soft Delete: Yes (deleted_at)

CREATE TABLE conversations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL,
    
    -- Conversation metadata
    title TEXT,
    summary TEXT,
    
    -- Audit timestamps
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at TIMESTAMPTZ NULL,
    
    -- Constraints
    CONSTRAINT fk_conversations_users FOREIGN KEY (user_id) 
        REFERENCES users(id) ON DELETE CASCADE
);

-- Indexes
CREATE INDEX idx_conversations_user_id ON conversations (user_id);
CREATE INDEX idx_conversations_user_active ON conversations (user_id, updated_at DESC) 
    WHERE deleted_at IS NULL;
CREATE INDEX idx_conversations_deleted_at ON conversations (deleted_at) 
    WHERE deleted_at IS NOT NULL;

-- Comments
COMMENT ON TABLE conversations IS 'Chat sessions between user and Milo';
COMMENT ON COLUMN conversations.title IS 'Auto-generated or user-edited title (from first message)';
COMMENT ON COLUMN conversations.summary IS 'LLM-generated conversation summary for display';
COMMENT ON COLUMN conversations.deleted_at IS 'Soft delete timestamp, conversation hidden but retained';
```

#### Column Details

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | UUID | No | `gen_random_uuid()` | Conversation identifier |
| `user_id` | UUID | No | — | FK to users, cascades on delete |
| `title` | TEXT | Yes | NULL | Conversation title (auto-generated or edited) |
| `summary` | TEXT | Yes | NULL | LLM-generated summary |
| `created_at` | TIMESTAMPTZ | No | `NOW()` | Conversation start time |
| `updated_at` | TIMESTAMPTZ | No | `NOW()` | Updated when new messages added |
| `deleted_at` | TIMESTAMPTZ | Yes | NULL | Soft delete timestamp |

#### Example SQLC Queries

```sql
-- name: CreateConversation :one
INSERT INTO conversations (user_id, title)
VALUES ($1, $2)
RETURNING *;

-- name: GetConversation :one
SELECT * FROM conversations 
WHERE id = $1 AND user_id = $2 AND deleted_at IS NULL;

-- name: ListConversations :many
SELECT * FROM conversations 
WHERE user_id = $1 AND deleted_at IS NULL
ORDER BY updated_at DESC
LIMIT $2 OFFSET $3;

-- name: UpdateConversationTitle :exec
UPDATE conversations SET title = $2, updated_at = NOW() 
WHERE id = $1 AND deleted_at IS NULL;

-- name: UpdateConversationTimestamp :exec
UPDATE conversations SET updated_at = NOW() WHERE id = $1;

-- name: SoftDeleteConversation :exec
UPDATE conversations SET deleted_at = NOW(), updated_at = NOW() 
WHERE id = $1 AND user_id = $2;

-- name: GetRecentConversationForUser :one
SELECT * FROM conversations 
WHERE user_id = $1 AND deleted_at IS NULL
ORDER BY updated_at DESC LIMIT 1;
```

---

### 5.2 messages

Individual messages within conversations. Supports user and assistant roles with embedded cards.

#### DDL

```sql
-- Table: messages
-- Purpose: Individual messages in conversations (user + assistant)
-- Soft Delete: Yes (deleted_at) - preserves conversation integrity

CREATE TABLE messages (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    conversation_id UUID NOT NULL,
    
    -- Message content
    role TEXT NOT NULL,
    content TEXT NOT NULL,
    
    -- Embedded cards (recommendations, media info)
    cards JSONB,
    
    -- LLM metadata
    tokens_used INT,
    model_used TEXT,
    
    -- Audit timestamps
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at TIMESTAMPTZ NULL,
    
    -- Constraints
    CONSTRAINT fk_messages_conversations FOREIGN KEY (conversation_id) 
        REFERENCES conversations(id) ON DELETE CASCADE,
    CONSTRAINT chk_messages_role CHECK (role IN ('user', 'assistant', 'system'))
);

-- Indexes
CREATE INDEX idx_messages_conversation_id ON messages (conversation_id);
CREATE INDEX idx_messages_conversation_active ON messages (conversation_id, created_at ASC) 
    WHERE deleted_at IS NULL;
CREATE INDEX idx_messages_cards ON messages USING GIN (cards) 
    WHERE cards IS NOT NULL;

-- Comments
COMMENT ON TABLE messages IS 'Individual messages within conversations';
COMMENT ON COLUMN messages.role IS 'Message sender: user, assistant, or system';
COMMENT ON COLUMN messages.content IS 'Message text content';
COMMENT ON COLUMN messages.cards IS 'Embedded rich content (recommendations, media cards) as JSONB';
COMMENT ON COLUMN messages.tokens_used IS 'LLM tokens consumed for assistant messages';
COMMENT ON COLUMN messages.model_used IS 'LLM model identifier used for generation';
```

#### Column Details

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | UUID | No | `gen_random_uuid()` | Message identifier |
| `conversation_id` | UUID | No | — | FK to conversations, cascades |
| `role` | TEXT | No | — | Message role: user, assistant, system |
| `content` | TEXT | No | — | Message text content |
| `cards` | JSONB | Yes | NULL | Embedded rich content |
| `tokens_used` | INT | Yes | NULL | LLM tokens for assistant messages |
| `model_used` | TEXT | Yes | NULL | LLM model identifier |
| `created_at` | TIMESTAMPTZ | No | `NOW()` | Message creation time |
| `updated_at` | TIMESTAMPTZ | No | `NOW()` | Last edit time |
| `deleted_at` | TIMESTAMPTZ | Yes | NULL | Soft delete timestamp |

#### Cards JSONB Structure

```json
{
  "cards": [
    {
      "type": "recommendation",
      "title_id": "550e8400-e29b-41d4-a716-446655440000",
      "title_name": "Vinland Saga",
      "title_type": "anime",
      "poster_url": "https://...",
      "rationale": "Based on your love of historical action and revenge themes...",
      "confidence": 0.92
    },
    {
      "type": "media_info",
      "title_id": "550e8400-e29b-41d4-a716-446655440001",
      "title_name": "Attack on Titan",
      "details": {
        "episodes": 87,
        "status": "completed",
        "rating": 9.1
      }
    }
  ]
}
```

#### Example SQLC Queries

```sql
-- name: CreateMessage :one
INSERT INTO messages (conversation_id, role, content, cards, tokens_used, model_used)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING *;

-- name: GetMessagesForConversation :many
SELECT * FROM messages 
WHERE conversation_id = $1 AND deleted_at IS NULL
ORDER BY created_at ASC;

-- name: GetRecentMessagesForConversation :many
SELECT * FROM messages 
WHERE conversation_id = $1 AND deleted_at IS NULL
ORDER BY created_at DESC
LIMIT $2;

-- name: GetMessageByID :one
SELECT * FROM messages WHERE id = $1 AND deleted_at IS NULL;

-- name: CountMessagesInConversation :one
SELECT COUNT(*) FROM messages 
WHERE conversation_id = $1 AND deleted_at IS NULL;

-- name: GetMessagesWithCards :many
SELECT * FROM messages 
WHERE conversation_id = $1 AND cards IS NOT NULL AND deleted_at IS NULL
ORDER BY created_at ASC;

-- name: SoftDeleteMessage :exec
UPDATE messages SET deleted_at = NOW(), updated_at = NOW() WHERE id = $1;
```

---

### 5.3 watch_history

User's local watch history (source of truth). Entries created via chat, UI, or provider import.

#### DDL

```sql
-- Table: watch_history
-- Purpose: User's local watch history (source of truth)
-- Soft Delete: No (hard delete when user removes entry)

CREATE TABLE watch_history (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL,
    unified_title_id UUID NOT NULL,
    
    -- Source attribution (how this entry was created)
    source TEXT NOT NULL DEFAULT 'manual_ui',
    provider_entry_id TEXT,
    
    -- Watch status
    status TEXT NOT NULL DEFAULT 'unknown',
    progress INT NOT NULL DEFAULT 0,
    total_episodes INT,
    
    -- User rating (normalized 0-100)
    rating INT,
    
    -- Timestamps
    started_at TIMESTAMPTZ,
    completed_at TIMESTAMPTZ,
    last_watched_at TIMESTAMPTZ,
    
    -- Provider sync timestamps (for future write-back, POST-MVP)
    provider_trakt_synced_at TIMESTAMPTZ,
    provider_anilist_synced_at TIMESTAMPTZ,
    
    -- Audit timestamps
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    
    -- Constraints
    CONSTRAINT fk_watch_history_users FOREIGN KEY (user_id) 
        REFERENCES users(id) ON DELETE CASCADE,
    CONSTRAINT fk_watch_history_titles FOREIGN KEY (unified_title_id) 
        REFERENCES unified_titles(id) ON DELETE RESTRICT,
    CONSTRAINT uq_watch_history_user_title UNIQUE (user_id, unified_title_id),
    CONSTRAINT chk_watch_history_status 
        CHECK (status IN ('watching', 'completed', 'on_hold', 'dropped', 'plan_to_watch', 'unknown')),
    CONSTRAINT chk_watch_history_rating 
        CHECK (rating IS NULL OR (rating >= 0 AND rating <= 100)),
    CONSTRAINT chk_watch_history_progress 
        CHECK (progress >= 0),
    CONSTRAINT chk_watch_history_source 
        CHECK (source IN ('manual_chat', 'manual_ui', 'import_trakt', 'import_anilist', 'import_mal'))
);

-- Indexes
CREATE INDEX idx_watch_history_user_id ON watch_history (user_id);
CREATE INDEX idx_watch_history_unified_title_id ON watch_history (unified_title_id);
CREATE INDEX idx_watch_history_user_status ON watch_history (user_id, status);
CREATE INDEX idx_watch_history_user_last_watched ON watch_history (user_id, last_watched_at DESC NULLS LAST);
CREATE INDEX idx_watch_history_user_rating ON watch_history (user_id, rating DESC NULLS LAST) 
    WHERE rating IS NOT NULL;

-- Comments
COMMENT ON TABLE watch_history IS 'User local watch history (source of truth)';
COMMENT ON COLUMN watch_history.source IS 'How entry was created: manual_chat, manual_ui, import_trakt, import_anilist, import_mal';
COMMENT ON COLUMN watch_history.provider_entry_id IS 'Original provider entry ID (for import deduplication)';
COMMENT ON COLUMN watch_history.status IS 'Watch status enum';
COMMENT ON COLUMN watch_history.progress IS 'Number of episodes watched';
COMMENT ON COLUMN watch_history.rating IS 'User rating normalized to 0-100 scale';
COMMENT ON COLUMN watch_history.provider_trakt_synced_at IS 'Last successful sync TO Trakt (POST-MVP)';
COMMENT ON COLUMN watch_history.provider_anilist_synced_at IS 'Last successful sync TO AniList (POST-MVP)';
```

#### Column Details

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | UUID | No | `gen_random_uuid()` | Watch history entry ID |
| `user_id` | UUID | No | — | FK to users |
| `unified_title_id` | UUID | No | — | FK to unified_titles |
| `source` | TEXT | No | `'manual_ui'` | How entry was created: manual_chat, manual_ui, import_trakt, import_anilist, import_mal |
| `provider_entry_id` | TEXT | Yes | NULL | Original provider entry ID (for import deduplication) |
| `status` | TEXT | No | `'unknown'` | Watch status enum |
| `progress` | INT | No | `0` | Episodes watched |
| `total_episodes` | INT | Yes | NULL | Total episodes (if known) |
| `rating` | INT | Yes | NULL | Rating 0-100 |
| `started_at` | TIMESTAMPTZ | Yes | NULL | When user started watching |
| `completed_at` | TIMESTAMPTZ | Yes | NULL | When user finished |
| `last_watched_at` | TIMESTAMPTZ | Yes | NULL | Last watch activity |
| `provider_trakt_synced_at` | TIMESTAMPTZ | Yes | NULL | Last sync TO Trakt (POST-MVP) |
| `provider_anilist_synced_at` | TIMESTAMPTZ | Yes | NULL | Last sync TO AniList (POST-MVP) |
| `created_at` | TIMESTAMPTZ | No | `NOW()` | Record creation |
| `updated_at` | TIMESTAMPTZ | No | `NOW()` | Last update |

#### Example SQLC Queries

```sql
-- name: LogWatch :one
-- Log a new watch entry (from chat or UI)
INSERT INTO watch_history (
    user_id, unified_title_id, source, status, progress, total_episodes, 
    rating, started_at, completed_at, last_watched_at
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
ON CONFLICT (user_id, unified_title_id) DO UPDATE SET
    status = COALESCE(EXCLUDED.status, watch_history.status),
    progress = GREATEST(watch_history.progress, EXCLUDED.progress),
    total_episodes = COALESCE(EXCLUDED.total_episodes, watch_history.total_episodes),
    rating = COALESCE(EXCLUDED.rating, watch_history.rating),
    started_at = COALESCE(watch_history.started_at, EXCLUDED.started_at),
    completed_at = COALESCE(EXCLUDED.completed_at, watch_history.completed_at),
    last_watched_at = COALESCE(EXCLUDED.last_watched_at, watch_history.last_watched_at),
    updated_at = NOW()
RETURNING *;

-- name: ImportFromProvider :one
-- Import watch entry from external provider (preserves provider_entry_id)
INSERT INTO watch_history (
    user_id, unified_title_id, source, provider_entry_id,
    status, progress, total_episodes, rating, started_at, completed_at, last_watched_at
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
ON CONFLICT (user_id, unified_title_id) DO UPDATE SET
    -- Only update if imported data is more complete
    status = CASE 
        WHEN watch_history.status = 'unknown' THEN EXCLUDED.status 
        ELSE watch_history.status 
    END,
    progress = GREATEST(watch_history.progress, EXCLUDED.progress),
    total_episodes = COALESCE(watch_history.total_episodes, EXCLUDED.total_episodes),
    rating = COALESCE(watch_history.rating, EXCLUDED.rating),
    started_at = COALESCE(watch_history.started_at, EXCLUDED.started_at),
    completed_at = COALESCE(watch_history.completed_at, EXCLUDED.completed_at),
    last_watched_at = GREATEST(watch_history.last_watched_at, EXCLUDED.last_watched_at),
    provider_entry_id = COALESCE(watch_history.provider_entry_id, EXCLUDED.provider_entry_id),
    updated_at = NOW()
RETURNING *;

-- name: GetWatchHistoryForUser :many
SELECT wh.*, ut.canonical_name, ut.title_type, ut.poster_url
FROM watch_history wh
JOIN unified_titles ut ON wh.unified_title_id = ut.id
WHERE wh.user_id = $1
ORDER BY wh.last_watched_at DESC NULLS LAST
LIMIT $2 OFFSET $3;

-- name: GetWatchHistoryByStatus :many
SELECT wh.*, ut.canonical_name, ut.title_type, ut.poster_url
FROM watch_history wh
JOIN unified_titles ut ON wh.unified_title_id = ut.id
WHERE wh.user_id = $1 AND wh.status = $2
ORDER BY wh.updated_at DESC;

-- name: GetHighlyRatedTitles :many
SELECT wh.*, ut.canonical_name, ut.title_type
FROM watch_history wh
JOIN unified_titles ut ON wh.unified_title_id = ut.id
WHERE wh.user_id = $1 AND wh.rating >= $2
ORDER BY wh.rating DESC;

-- name: GetWatchHistoryForTitle :one
SELECT * FROM watch_history 
WHERE user_id = $1 AND unified_title_id = $2;

-- name: UpdateWatchProgress :exec
UPDATE watch_history 
SET progress = $3, 
    status = CASE WHEN $3 >= total_episodes AND total_episodes IS NOT NULL THEN 'completed' ELSE status END,
    completed_at = CASE WHEN $3 >= total_episodes AND total_episodes IS NOT NULL THEN NOW() ELSE completed_at END,
    last_watched_at = NOW(),
    updated_at = NOW()
WHERE user_id = $1 AND unified_title_id = $2;

-- name: UpdateWatchRating :exec
UPDATE watch_history SET rating = $3, updated_at = NOW()
WHERE user_id = $1 AND unified_title_id = $2;

-- name: CountWatchedByStatus :many
SELECT status, COUNT(*) as count
FROM watch_history
WHERE user_id = $1
GROUP BY status;

-- name: DeleteWatchEntry :exec
DELETE FROM watch_history WHERE user_id = $1 AND unified_title_id = $2;
```

---

### 5.4 unified_titles

Master table for media titles with entity resolution across providers.

#### DDL

```sql
-- Table: unified_titles
-- Purpose: Master media entity table, resolved across providers
-- Soft Delete: No (shared reference data)

CREATE TABLE unified_titles (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    
    -- Canonical information
    canonical_name TEXT NOT NULL,
    title_type TEXT NOT NULL,
    year INT,
    
    -- Display data
    poster_url TEXT,
    synopsis TEXT,
    
    -- Metadata
    genres TEXT[],
    themes TEXT[],
    
    -- Audit timestamps
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    
    -- Constraints
    CONSTRAINT chk_unified_titles_type 
        CHECK (title_type IN ('anime', 'movie', 'tv_show', 'ova', 'special'))
);

-- Indexes
CREATE INDEX idx_unified_titles_canonical_name ON unified_titles (canonical_name);
CREATE INDEX idx_unified_titles_type ON unified_titles (title_type);
CREATE INDEX idx_unified_titles_year ON unified_titles (year) WHERE year IS NOT NULL;
CREATE INDEX idx_unified_titles_genres ON unified_titles USING GIN (genres);
CREATE INDEX idx_unified_titles_themes ON unified_titles USING GIN (themes);

-- Full-text search index
CREATE INDEX idx_unified_titles_name_fts ON unified_titles 
    USING GIN (to_tsvector('english', canonical_name));

-- Comments
COMMENT ON TABLE unified_titles IS 'Master media entities with cross-provider resolution';
COMMENT ON COLUMN unified_titles.canonical_name IS 'Primary display name (English preferred)';
COMMENT ON COLUMN unified_titles.title_type IS 'Media type: anime, movie, tv_show, ova, special';
COMMENT ON COLUMN unified_titles.genres IS 'Array of genre strings';
COMMENT ON COLUMN unified_titles.themes IS 'Array of theme strings (e.g., revenge, time travel)';
```

#### Column Details

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | UUID | No | `gen_random_uuid()` | Unified title identifier |
| `canonical_name` | TEXT | No | — | Primary display name |
| `title_type` | TEXT | No | — | Media type enum |
| `year` | INT | Yes | NULL | Release year |
| `poster_url` | TEXT | Yes | NULL | Poster image URL |
| `synopsis` | TEXT | Yes | NULL | Title description |
| `genres` | TEXT[] | Yes | NULL | Genre array |
| `themes` | TEXT[] | Yes | NULL | Theme array |
| `created_at` | TIMESTAMPTZ | No | `NOW()` | Record creation |
| `updated_at` | TIMESTAMPTZ | No | `NOW()` | Last update |

#### Example SQLC Queries

```sql
-- name: CreateUnifiedTitle :one
INSERT INTO unified_titles (canonical_name, title_type, year, poster_url, synopsis, genres, themes)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING *;

-- name: GetUnifiedTitleByID :one
SELECT * FROM unified_titles WHERE id = $1;

-- name: SearchUnifiedTitles :many
SELECT * FROM unified_titles 
WHERE to_tsvector('english', canonical_name) @@ plainto_tsquery('english', $1)
ORDER BY ts_rank(to_tsvector('english', canonical_name), plainto_tsquery('english', $1)) DESC
LIMIT $2;

-- name: GetUnifiedTitlesByType :many
SELECT * FROM unified_titles WHERE title_type = $1 ORDER BY canonical_name LIMIT $2 OFFSET $3;

-- name: GetUnifiedTitlesByGenre :many
SELECT * FROM unified_titles WHERE $1 = ANY(genres) ORDER BY canonical_name LIMIT $2 OFFSET $3;

-- name: UpdateUnifiedTitleMetadata :exec
UPDATE unified_titles 
SET synopsis = $2, genres = $3, themes = $4, poster_url = $5, updated_at = NOW()
WHERE id = $1;

-- name: GetUnifiedTitlesNeedingEnrichment :many
SELECT * FROM unified_titles 
WHERE synopsis IS NULL OR genres IS NULL OR array_length(genres, 1) IS NULL
LIMIT $1;
```

---

### 5.5 title_provider_ids

Normalized mapping of provider IDs to unified titles.

#### DDL

```sql
-- Table: title_provider_ids
-- Purpose: Maps provider-specific IDs to unified titles (entity resolution)
-- Soft Delete: No (reference data)

CREATE TABLE title_provider_ids (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    unified_title_id UUID NOT NULL,
    
    -- Provider identification
    provider TEXT NOT NULL,
    provider_id TEXT NOT NULL,
    
    -- Provider-specific metadata
    provider_url TEXT,
    provider_title TEXT,
    
    -- Confidence and audit
    confidence REAL NOT NULL DEFAULT 1.0,
    source TEXT NOT NULL DEFAULT 'api',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    
    -- Constraints
    CONSTRAINT fk_title_provider_ids_titles FOREIGN KEY (unified_title_id) 
        REFERENCES unified_titles(id) ON DELETE CASCADE,
    CONSTRAINT uq_title_provider_ids_provider_id UNIQUE (provider, provider_id),
    CONSTRAINT chk_title_provider_ids_provider 
        CHECK (provider IN ('anilist', 'tmdb', 'trakt', 'mal', 'imdb', 'tvdb')),
    CONSTRAINT chk_title_provider_ids_confidence 
        CHECK (confidence >= 0.0 AND confidence <= 1.0),
    CONSTRAINT chk_title_provider_ids_source 
        CHECK (source IN ('api', 'user', 'fuzzy_match', 'manual'))
);

-- Indexes
CREATE INDEX idx_title_provider_ids_unified ON title_provider_ids (unified_title_id);
CREATE INDEX idx_title_provider_ids_provider ON title_provider_ids (provider);
CREATE INDEX idx_title_provider_ids_lookup ON title_provider_ids (provider, provider_id);

-- Comments
COMMENT ON TABLE title_provider_ids IS 'Maps provider IDs to unified titles for entity resolution';
COMMENT ON COLUMN title_provider_ids.provider IS 'Provider identifier: anilist, tmdb, trakt, mal, imdb, tvdb';
COMMENT ON COLUMN title_provider_ids.provider_id IS 'ID on the provider (may be string or numeric)';
COMMENT ON COLUMN title_provider_ids.confidence IS 'Match confidence 0.0-1.0 (1.0 = exact API match)';
COMMENT ON COLUMN title_provider_ids.source IS 'How this mapping was created: api, user, fuzzy_match, manual';
```

#### Column Details

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | UUID | No | `gen_random_uuid()` | Mapping record ID |
| `unified_title_id` | UUID | No | — | FK to unified_titles |
| `provider` | TEXT | No | — | Provider enum |
| `provider_id` | TEXT | No | — | ID on the provider |
| `provider_url` | TEXT | Yes | NULL | Direct URL on provider |
| `provider_title` | TEXT | Yes | NULL | Title name on provider |
| `confidence` | REAL | No | `1.0` | Match confidence |
| `source` | TEXT | No | `'api'` | How mapping was created |
| `created_at` | TIMESTAMPTZ | No | `NOW()` | Mapping creation time |

#### Example SQLC Queries

```sql
-- name: CreateProviderMapping :one
INSERT INTO title_provider_ids (unified_title_id, provider, provider_id, provider_url, provider_title, confidence, source)
VALUES ($1, $2, $3, $4, $5, $6, $7)
ON CONFLICT (provider, provider_id) DO UPDATE SET
    unified_title_id = EXCLUDED.unified_title_id,
    provider_url = EXCLUDED.provider_url,
    provider_title = EXCLUDED.provider_title,
    confidence = EXCLUDED.confidence
RETURNING *;

-- name: GetUnifiedTitleByProviderID :one
SELECT ut.* 
FROM unified_titles ut
JOIN title_provider_ids tpi ON ut.id = tpi.unified_title_id
WHERE tpi.provider = $1 AND tpi.provider_id = $2;

-- name: GetProviderIDsForTitle :many
SELECT * FROM title_provider_ids WHERE unified_title_id = $1;

-- name: GetProviderID :one
SELECT provider_id FROM title_provider_ids 
WHERE unified_title_id = $1 AND provider = $2;

-- name: FindOrCreateUnifiedTitle :one
-- First try to find existing by provider ID
WITH existing AS (
    SELECT ut.* 
    FROM unified_titles ut
    JOIN title_provider_ids tpi ON ut.id = tpi.unified_title_id
    WHERE tpi.provider = $1 AND tpi.provider_id = $2
)
SELECT * FROM existing
UNION ALL
SELECT * FROM unified_titles WHERE id = $3 AND NOT EXISTS (SELECT 1 FROM existing)
LIMIT 1;
```

---

### 5.6 title_metadata_cache

Three-tier metadata caching table for storing provider responses (TMDb, AniList).

#### DDL

```sql
-- Table: title_metadata_cache
-- Purpose: Cached title metadata from external providers (TMDb, AniList)
-- Soft Delete: No (cache data)

CREATE TABLE title_metadata_cache (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    
    -- Provider identification
    provider TEXT NOT NULL CHECK (provider IN ('tmdb', 'anilist')),
    provider_id TEXT NOT NULL,
    title_type TEXT NOT NULL CHECK (title_type IN ('movie', 'tv', 'anime')),
    
    -- Cached data
    payload JSONB NOT NULL,
    
    -- Status for refresh logic
    status TEXT NOT NULL DEFAULT 'unknown' CHECK (status IN ('released', 'completed', 'airing', 'upcoming', 'unknown')),
    next_airing_at TIMESTAMPTZ,
    
    -- Cache metadata
    fetched_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    
    -- Timestamps
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    
    -- Unique constraint
    UNIQUE (provider, provider_id)
);

-- Indexes
CREATE INDEX idx_metadata_cache_lookup ON title_metadata_cache (provider, provider_id);
CREATE INDEX idx_metadata_cache_status ON title_metadata_cache (status) WHERE status IN ('airing', 'upcoming');
CREATE INDEX idx_metadata_cache_next_airing ON title_metadata_cache (next_airing_at) WHERE next_airing_at IS NOT NULL;

-- Comments
COMMENT ON TABLE title_metadata_cache IS 'Cached title metadata from external providers (three-tier caching)';
COMMENT ON COLUMN title_metadata_cache.provider IS 'Provider: tmdb (western) or anilist (anime)';
COMMENT ON COLUMN title_metadata_cache.provider_id IS 'ID on the provider';
COMMENT ON COLUMN title_metadata_cache.title_type IS 'Media type: movie, tv, anime';
COMMENT ON COLUMN title_metadata_cache.payload IS 'Full metadata JSON response from provider';
COMMENT ON COLUMN title_metadata_cache.status IS 'Content status for refresh logic';
COMMENT ON COLUMN title_metadata_cache.next_airing_at IS 'Next episode air time (for airing content)';
COMMENT ON COLUMN title_metadata_cache.fetched_at IS 'When metadata was fetched from provider';
```

#### Column Details

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | UUID | No | `gen_random_uuid()` | Cache record ID |
| `provider` | TEXT | No | — | Provider enum: tmdb, anilist |
| `provider_id` | TEXT | No | — | ID on the provider |
| `title_type` | TEXT | No | — | Media type: movie, tv, anime |
| `payload` | JSONB | No | — | Full metadata JSON |
| `status` | TEXT | No | `'unknown'` | Content status: released, completed, airing, upcoming, unknown |
| `next_airing_at` | TIMESTAMPTZ | Yes | NULL | Next episode air time |
| `fetched_at` | TIMESTAMPTZ | No | `NOW()` | Provider fetch timestamp |
| `created_at` | TIMESTAMPTZ | No | `NOW()` | Record creation |
| `updated_at` | TIMESTAMPTZ | No | `NOW()` | Last update |

#### Caching Strategy

**Three-Tier Architecture:**
1. **Redis (Layer 1)**: 24-hour TTL, hot cache for frequently accessed titles
2. **PostgreSQL (Layer 2)**: Indefinite storage, serves as fallback when Redis misses
3. **Provider API (Layer 3)**: Fetched only on cache miss

**Refresh Logic:**
- **Completed content**: Never refreshes (metadata stable)
- **Airing content**: Refreshes after `next_airing_at` passes
- **Upcoming content**: Refreshes weekly
- **Unknown status**: Refreshes on every request (rare edge case)

**Provider Routing:**
- `title_type = 'anime'` → AniList
- `title_type = 'movie'` or `'tv'` → TMDb

#### Payload Structure

Example for anime (AniList):
```json
{
  "id": "21",
  "provider_id": "21",
  "provider": "anilist",
  "title": "ONE PUNCH MAN",
  "original_title": "ワンパンマン",
  "synopsis": "Saitama is a hero who...",
  "title_type": "anime",
  "poster_url": "https://...",
  "backdrop_url": "https://...",
  "genres": ["Action", "Comedy", "Sci-Fi"],
  "themes": ["Parody", "Super Power"],
  "year": 2015,
  "status": "completed",
  "episode_count": 12,
  "rating": 8.6,
  "popularity": 150000,
  "next_airing": null,
  "fetched_at": "2026-04-05T12:34:56Z"
}
```

Example for movie (TMDb):
```json
{
  "id": "550",
  "provider_id": "550",
  "provider": "tmdb",
  "title": "Fight Club",
  "original_title": "Fight Club",
  "synopsis": "A ticking-time-bomb insomniac...",
  "title_type": "movie",
  "poster_url": "https://...",
  "backdrop_url": "https://...",
  "genres": ["Drama"],
  "themes": [],
  "year": 1999,
  "status": "released",
  "runtime": 139,
  "rating": 8.4,
  "popularity": 50000,
  "fetched_at": "2026-04-05T12:34:56Z"
}
```

#### Example SQLC Queries

```sql
-- name: GetCachedMetadata :one
SELECT * FROM title_metadata_cache
WHERE provider = $1 AND provider_id = $2;

-- name: UpsertCachedMetadata :one
INSERT INTO title_metadata_cache (
    provider, provider_id, title_type, payload, status, next_airing_at, fetched_at
) VALUES (
    $1, $2, $3, $4, $5, $6, NOW()
)
ON CONFLICT (provider, provider_id) DO UPDATE SET
    payload = EXCLUDED.payload,
    status = EXCLUDED.status,
    next_airing_at = EXCLUDED.next_airing_at,
    fetched_at = NOW(),
    updated_at = NOW()
RETURNING *;

-- name: GetStaleAiringMetadata :many
SELECT * FROM title_metadata_cache
WHERE status IN ('airing', 'upcoming')
  AND (next_airing_at IS NULL OR next_airing_at < NOW())
LIMIT $1;

-- name: DeleteCachedMetadata :exec
DELETE FROM title_metadata_cache
WHERE provider = $1 AND provider_id = $2;

-- name: GetCacheStats :one
SELECT 
    provider,
    COUNT(*) as total_cached,
    COUNT(*) FILTER (WHERE status = 'airing') as airing_count,
    AVG(EXTRACT(EPOCH FROM (NOW() - fetched_at))) as avg_age_seconds
FROM title_metadata_cache
GROUP BY provider;
```

---

### 5.7 user_preferences

Structured storage for user taste preferences extracted from conversations and watch history.

#### DDL

```sql
-- Table: user_preferences
-- Purpose: Extracted user preferences for personalization
-- Soft Delete: No (continuously updated)

CREATE TABLE user_preferences (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL,
    
    -- Preference classification
    preference_type TEXT NOT NULL,
    value TEXT NOT NULL,
    
    -- Strength and source
    confidence REAL NOT NULL DEFAULT 0.5,
    source TEXT NOT NULL DEFAULT 'inferred',
    
    -- Context
    context TEXT,
    
    -- Lifecycle
    first_observed_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    last_reinforced_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    observation_count INT NOT NULL DEFAULT 1,
    
    -- Audit timestamps
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    
    -- Constraints
    CONSTRAINT fk_user_preferences_users FOREIGN KEY (user_id) 
        REFERENCES users(id) ON DELETE CASCADE,
    CONSTRAINT uq_user_preferences_user_type_value UNIQUE (user_id, preference_type, value),
    CONSTRAINT chk_user_preferences_confidence 
        CHECK (confidence >= 0.0 AND confidence <= 1.0),
    CONSTRAINT chk_user_preferences_type 
        CHECK (preference_type IN ('genre', 'theme', 'mood', 'pacing', 'era', 'studio', 'director', 'voice_actor', 'content_warning', 'dislike')),
    CONSTRAINT chk_user_preferences_source 
        CHECK (source IN ('explicit', 'inferred', 'watch_history', 'rating'))
);

-- Indexes
CREATE INDEX idx_user_preferences_user_id ON user_preferences (user_id);
CREATE INDEX idx_user_preferences_user_type ON user_preferences (user_id, preference_type);
CREATE INDEX idx_user_preferences_user_confidence ON user_preferences (user_id, confidence DESC);
CREATE INDEX idx_user_preferences_type_value ON user_preferences (preference_type, value);

-- Comments
COMMENT ON TABLE user_preferences IS 'Extracted user taste preferences for personalization';
COMMENT ON COLUMN user_preferences.preference_type IS 'Category: genre, theme, mood, pacing, era, studio, director, etc.';
COMMENT ON COLUMN user_preferences.value IS 'The preference value (e.g., "action", "revenge", "slow-burn")';
COMMENT ON COLUMN user_preferences.confidence IS 'How confident we are in this preference 0.0-1.0';
COMMENT ON COLUMN user_preferences.source IS 'How preference was determined: explicit, inferred, watch_history, rating';
COMMENT ON COLUMN user_preferences.context IS 'Optional context (e.g., which conversation or title)';
COMMENT ON COLUMN user_preferences.observation_count IS 'Times this preference has been observed/reinforced';
```

#### Column Details

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | UUID | No | `gen_random_uuid()` | Preference record ID |
| `user_id` | UUID | No | — | FK to users |
| `preference_type` | TEXT | No | — | Preference category |
| `value` | TEXT | No | — | Preference value |
| `confidence` | REAL | No | `0.5` | Confidence 0.0-1.0 |
| `source` | TEXT | No | `'inferred'` | How determined |
| `context` | TEXT | Yes | NULL | Optional context info |
| `first_observed_at` | TIMESTAMPTZ | No | `NOW()` | First observation |
| `last_reinforced_at` | TIMESTAMPTZ | No | `NOW()` | Most recent reinforcement |
| `observation_count` | INT | No | `1` | Reinforcement count |
| `created_at` | TIMESTAMPTZ | No | `NOW()` | Record creation |
| `updated_at` | TIMESTAMPTZ | No | `NOW()` | Last update |

#### Example SQLC Queries

```sql
-- name: UpsertPreference :one
INSERT INTO user_preferences (user_id, preference_type, value, confidence, source, context)
VALUES ($1, $2, $3, $4, $5, $6)
ON CONFLICT (user_id, preference_type, value) DO UPDATE SET
    confidence = GREATEST(user_preferences.confidence, EXCLUDED.confidence),
    last_reinforced_at = NOW(),
    observation_count = user_preferences.observation_count + 1,
    updated_at = NOW()
RETURNING *;

-- name: GetPreferencesForUser :many
SELECT * FROM user_preferences 
WHERE user_id = $1 AND preference_type != 'dislike'
ORDER BY confidence DESC, observation_count DESC;

-- name: GetTopPreferencesForUser :many
SELECT * FROM user_preferences 
WHERE user_id = $1 AND preference_type != 'dislike' AND confidence >= $2
ORDER BY confidence DESC
LIMIT $3;

-- name: GetPreferencesByType :many
SELECT * FROM user_preferences 
WHERE user_id = $1 AND preference_type = $2
ORDER BY confidence DESC;

-- name: GetDislikesForUser :many
SELECT * FROM user_preferences 
WHERE user_id = $1 AND preference_type = 'dislike'
ORDER BY confidence DESC;

-- name: DecayPreferenceConfidence :execrows
-- Run periodically to decay unused preferences
UPDATE user_preferences 
SET confidence = confidence * 0.95, updated_at = NOW()
WHERE last_reinforced_at < NOW() - INTERVAL '30 days'
  AND confidence > 0.1;

-- name: DeleteLowConfidencePreferences :execrows
DELETE FROM user_preferences WHERE confidence < 0.1;

-- name: GetPreferenceSummary :many
SELECT preference_type, COUNT(*) as count, AVG(confidence) as avg_confidence
FROM user_preferences
WHERE user_id = $1
GROUP BY preference_type
ORDER BY count DESC;
```

---

### 5.8 taste_quiz_responses

Stores raw quiz answers from the onboarding taste quiz.

#### DDL

```sql
-- Table: taste_quiz_responses
-- Purpose: Store onboarding taste quiz answers for analysis and potential re-processing
-- Soft Delete: No (part of onboarding data)

CREATE TABLE taste_quiz_responses (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    question_id TEXT NOT NULL,
    answer_value TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_taste_quiz_user_question UNIQUE (user_id, question_id)
);

CREATE INDEX idx_taste_quiz_responses_user_id ON taste_quiz_responses (user_id);

COMMENT ON TABLE taste_quiz_responses IS 'Raw onboarding taste quiz responses';
COMMENT ON COLUMN taste_quiz_responses.question_id IS 'Quiz question identifier (e.g., mood, genres, themes)';
COMMENT ON COLUMN taste_quiz_responses.answer_value IS 'JSON-encoded answer value(s)';
```

#### Column Details

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | UUID | No | `gen_random_uuid()` | Response record ID |
| `user_id` | UUID | No | — | FK to users |
| `question_id` | TEXT | No | — | Quiz question identifier |
| `answer_value` | TEXT | No | — | JSON-encoded answer(s) |
| `created_at` | TIMESTAMPTZ | No | `NOW()` | When answer was recorded |

#### Example SQLC Queries

```sql
-- name: UpsertTasteQuizResponse :exec
INSERT INTO taste_quiz_responses (user_id, question_id, answer_value)
VALUES ($1, $2, $3)
ON CONFLICT (user_id, question_id) DO UPDATE SET
    answer_value = EXCLUDED.answer_value,
    created_at = NOW();

-- name: GetTasteQuizResponses :many
SELECT * FROM taste_quiz_responses
WHERE user_id = $1
ORDER BY created_at ASC;

-- name: DeleteTasteQuizResponses :exec
DELETE FROM taste_quiz_responses WHERE user_id = $1;
```

---

## 6. User Features Domain

Additional user-facing features for engagement and personalization.

### 6.1 feedback

User feedback on recommendations (thumbs up/down, comments).

#### DDL

```sql
-- Table: feedback
-- Purpose: User feedback on recommendations and assistant responses
-- Soft Delete: No (analytics data)

CREATE TABLE feedback (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL,
    
    -- What feedback is about
    message_id UUID,
    unified_title_id UUID,
    
    -- Feedback content
    feedback_type TEXT NOT NULL,
    comment TEXT,
    
    -- Audit
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    
    -- Constraints
    CONSTRAINT fk_feedback_users FOREIGN KEY (user_id) 
        REFERENCES users(id) ON DELETE CASCADE,
    CONSTRAINT fk_feedback_messages FOREIGN KEY (message_id) 
        REFERENCES messages(id) ON DELETE SET NULL,
    CONSTRAINT fk_feedback_titles FOREIGN KEY (unified_title_id) 
        REFERENCES unified_titles(id) ON DELETE SET NULL,
    CONSTRAINT chk_feedback_type 
        CHECK (feedback_type IN ('thumbs_up', 'thumbs_down', 'helpful', 'not_helpful', 'wrong', 'offensive')),
    CONSTRAINT chk_feedback_has_target 
        CHECK (message_id IS NOT NULL OR unified_title_id IS NOT NULL)
);

-- Indexes
CREATE INDEX idx_feedback_user_id ON feedback (user_id);
CREATE INDEX idx_feedback_message_id ON feedback (message_id) WHERE message_id IS NOT NULL;
CREATE INDEX idx_feedback_title_id ON feedback (unified_title_id) WHERE unified_title_id IS NOT NULL;
CREATE INDEX idx_feedback_type ON feedback (feedback_type);
CREATE INDEX idx_feedback_created_at ON feedback (created_at);

-- Comments
COMMENT ON TABLE feedback IS 'User feedback on recommendations and responses';
COMMENT ON COLUMN feedback.message_id IS 'Message being rated (if feedback on assistant response)';
COMMENT ON COLUMN feedback.unified_title_id IS 'Title being rated (if feedback on recommendation)';
COMMENT ON COLUMN feedback.feedback_type IS 'Type: thumbs_up, thumbs_down, helpful, not_helpful, wrong, offensive';
COMMENT ON COLUMN feedback.comment IS 'Optional user comment explaining feedback';
```

#### Column Details

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | UUID | No | `gen_random_uuid()` | Feedback record ID |
| `user_id` | UUID | No | — | FK to users |
| `message_id` | UUID | Yes | NULL | FK to messages (if response feedback) |
| `unified_title_id` | UUID | Yes | NULL | FK to titles (if recommendation feedback) |
| `feedback_type` | TEXT | No | — | Feedback type enum |
| `comment` | TEXT | Yes | NULL | Optional user comment |
| `created_at` | TIMESTAMPTZ | No | `NOW()` | Feedback submission time |

#### Example SQLC Queries

```sql
-- name: CreateFeedback :one
INSERT INTO feedback (user_id, message_id, unified_title_id, feedback_type, comment)
VALUES ($1, $2, $3, $4, $5)
RETURNING *;

-- name: GetFeedbackForMessage :many
SELECT * FROM feedback WHERE message_id = $1;

-- name: GetFeedbackForTitle :many
SELECT * FROM feedback WHERE unified_title_id = $1;

-- name: GetUserFeedbackHistory :many
SELECT f.*, m.content as message_content, ut.canonical_name as title_name
FROM feedback f
LEFT JOIN messages m ON f.message_id = m.id
LEFT JOIN unified_titles ut ON f.unified_title_id = ut.id
WHERE f.user_id = $1
ORDER BY f.created_at DESC
LIMIT $2 OFFSET $3;

-- name: GetFeedbackStats :one
SELECT 
    COUNT(*) FILTER (WHERE feedback_type IN ('thumbs_up', 'helpful')) as positive,
    COUNT(*) FILTER (WHERE feedback_type IN ('thumbs_down', 'not_helpful', 'wrong')) as negative
FROM feedback WHERE user_id = $1;
```

---

### 6.2 blocked_titles

Titles user explicitly doesn't want recommended.

#### DDL

```sql
-- Table: blocked_titles
-- Purpose: Titles user explicitly excludes from recommendations
-- Soft Delete: No (hard delete to unblock)

CREATE TABLE blocked_titles (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL,
    unified_title_id UUID NOT NULL,
    
    -- Blocking reason
    reason TEXT,
    
    -- Audit
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    
    -- Constraints
    CONSTRAINT fk_blocked_titles_users FOREIGN KEY (user_id) 
        REFERENCES users(id) ON DELETE CASCADE,
    CONSTRAINT fk_blocked_titles_titles FOREIGN KEY (unified_title_id) 
        REFERENCES unified_titles(id) ON DELETE CASCADE,
    CONSTRAINT uq_blocked_titles_user_title UNIQUE (user_id, unified_title_id)
);

-- Indexes
CREATE INDEX idx_blocked_titles_user_id ON blocked_titles (user_id);

-- Comments
COMMENT ON TABLE blocked_titles IS 'Titles user has explicitly blocked from recommendations';
COMMENT ON COLUMN blocked_titles.reason IS 'Optional reason: already_seen, not_interested, spoiled, etc.';
```

#### Column Details

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | UUID | No | `gen_random_uuid()` | Block record ID |
| `user_id` | UUID | No | — | FK to users |
| `unified_title_id` | UUID | No | — | FK to unified_titles |
| `reason` | TEXT | Yes | NULL | Optional blocking reason |
| `created_at` | TIMESTAMPTZ | No | `NOW()` | When blocked |

#### Example SQLC Queries

```sql
-- name: BlockTitle :one
INSERT INTO blocked_titles (user_id, unified_title_id, reason)
VALUES ($1, $2, $3)
ON CONFLICT (user_id, unified_title_id) DO NOTHING
RETURNING *;

-- name: UnblockTitle :exec
DELETE FROM blocked_titles WHERE user_id = $1 AND unified_title_id = $2;

-- name: GetBlockedTitles :many
SELECT bt.*, ut.canonical_name, ut.poster_url
FROM blocked_titles bt
JOIN unified_titles ut ON bt.unified_title_id = ut.id
WHERE bt.user_id = $1
ORDER BY bt.created_at DESC;

-- name: IsBlocked :one
SELECT EXISTS(
    SELECT 1 FROM blocked_titles 
    WHERE user_id = $1 AND unified_title_id = $2
) as is_blocked;

-- name: GetBlockedTitleIDs :many
SELECT unified_title_id FROM blocked_titles WHERE user_id = $1;
```

---

### 6.3 watchlist

User's "want to watch" list.

#### DDL

```sql
-- Table: watchlist
-- Purpose: User's "want to watch" queue
-- Soft Delete: No (hard delete when removed)

CREATE TABLE watchlist (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL,
    unified_title_id UUID NOT NULL,
    
    -- Organization
    priority INT NOT NULL DEFAULT 0,
    notes TEXT,
    
    -- Source tracking
    source TEXT NOT NULL DEFAULT 'manual',
    source_message_id UUID,
    
    -- Timestamps
    added_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    
    -- Constraints
    CONSTRAINT fk_watchlist_users FOREIGN KEY (user_id) 
        REFERENCES users(id) ON DELETE CASCADE,
    CONSTRAINT fk_watchlist_titles FOREIGN KEY (unified_title_id) 
        REFERENCES unified_titles(id) ON DELETE CASCADE,
    CONSTRAINT fk_watchlist_messages FOREIGN KEY (source_message_id) 
        REFERENCES messages(id) ON DELETE SET NULL,
    CONSTRAINT uq_watchlist_user_title UNIQUE (user_id, unified_title_id),
    CONSTRAINT chk_watchlist_source 
        CHECK (source IN ('manual', 'recommendation', 'import'))
);

-- Indexes
CREATE INDEX idx_watchlist_user_id ON watchlist (user_id);
CREATE INDEX idx_watchlist_user_priority ON watchlist (user_id, priority DESC, added_at ASC);

-- Comments
COMMENT ON TABLE watchlist IS 'User want-to-watch queue';
COMMENT ON COLUMN watchlist.priority IS 'User-defined priority (higher = watch sooner)';
COMMENT ON COLUMN watchlist.notes IS 'User notes about why they want to watch';
COMMENT ON COLUMN watchlist.source IS 'How item was added: manual, recommendation, import';
COMMENT ON COLUMN watchlist.source_message_id IS 'If from recommendation, the message that recommended it';
```

#### Column Details

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | UUID | No | `gen_random_uuid()` | Watchlist entry ID |
| `user_id` | UUID | No | — | FK to users |
| `unified_title_id` | UUID | No | — | FK to unified_titles |
| `priority` | INT | No | `0` | Higher = watch sooner |
| `notes` | TEXT | Yes | NULL | User notes |
| `source` | TEXT | No | `'manual'` | How added |
| `source_message_id` | UUID | Yes | NULL | Recommendation message |
| `added_at` | TIMESTAMPTZ | No | `NOW()` | When added to watchlist |
| `created_at` | TIMESTAMPTZ | No | `NOW()` | Record creation |
| `updated_at` | TIMESTAMPTZ | No | `NOW()` | Last update |

#### Example SQLC Queries

```sql
-- name: AddToWatchlist :one
INSERT INTO watchlist (user_id, unified_title_id, priority, notes, source, source_message_id)
VALUES ($1, $2, $3, $4, $5, $6)
ON CONFLICT (user_id, unified_title_id) DO UPDATE SET
    priority = EXCLUDED.priority,
    notes = COALESCE(EXCLUDED.notes, watchlist.notes),
    updated_at = NOW()
RETURNING *;

-- name: RemoveFromWatchlist :exec
DELETE FROM watchlist WHERE user_id = $1 AND unified_title_id = $2;

-- name: GetWatchlist :many
SELECT w.*, ut.canonical_name, ut.title_type, ut.poster_url, ut.year
FROM watchlist w
JOIN unified_titles ut ON w.unified_title_id = ut.id
WHERE w.user_id = $1
ORDER BY w.priority DESC, w.added_at ASC
LIMIT $2 OFFSET $3;

-- name: UpdateWatchlistPriority :exec
UPDATE watchlist SET priority = $3, updated_at = NOW()
WHERE user_id = $1 AND unified_title_id = $2;

-- name: IsInWatchlist :one
SELECT EXISTS(
    SELECT 1 FROM watchlist 
    WHERE user_id = $1 AND unified_title_id = $2
) as in_watchlist;

-- name: GetWatchlistCount :one
SELECT COUNT(*) FROM watchlist WHERE user_id = $1;

-- name: MoveToWatched :exec
-- Remove from watchlist when user starts watching
DELETE FROM watchlist WHERE user_id = $1 AND unified_title_id = $2;
```

---

### 6.4 notification_preferences

User notification settings.

#### DDL

```sql
-- Table: notification_preferences
-- Purpose: User notification settings
-- Soft Delete: No (one row per user)

CREATE TABLE notification_preferences (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL,
    
    -- Push notifications
    push_enabled BOOLEAN NOT NULL DEFAULT TRUE,
    push_new_recommendations BOOLEAN NOT NULL DEFAULT TRUE,
    push_provider_sync BOOLEAN NOT NULL DEFAULT FALSE,
    
    -- Email notifications
    email_enabled BOOLEAN NOT NULL DEFAULT FALSE,
    email_digest_frequency TEXT NOT NULL DEFAULT 'never',
    
    -- Quiet hours (stored as UTC hour)
    quiet_hours_start INT,
    quiet_hours_end INT,
    
    -- Audit timestamps
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    
    -- Constraints
    CONSTRAINT fk_notification_preferences_users FOREIGN KEY (user_id) 
        REFERENCES users(id) ON DELETE CASCADE,
    CONSTRAINT uq_notification_preferences_user UNIQUE (user_id),
    CONSTRAINT chk_notification_preferences_digest 
        CHECK (email_digest_frequency IN ('never', 'daily', 'weekly', 'monthly')),
    CONSTRAINT chk_notification_preferences_quiet_hours 
        CHECK (
            (quiet_hours_start IS NULL AND quiet_hours_end IS NULL) OR
            (quiet_hours_start >= 0 AND quiet_hours_start <= 23 AND 
             quiet_hours_end >= 0 AND quiet_hours_end <= 23)
        )
);

-- Indexes
CREATE UNIQUE INDEX idx_notification_preferences_user ON notification_preferences (user_id);

-- Comments
COMMENT ON TABLE notification_preferences IS 'User notification settings (one row per user)';
COMMENT ON COLUMN notification_preferences.push_enabled IS 'Master toggle for push notifications';
COMMENT ON COLUMN notification_preferences.email_digest_frequency IS 'Email digest frequency: never, daily, weekly, monthly';
COMMENT ON COLUMN notification_preferences.quiet_hours_start IS 'Quiet hours start (UTC hour 0-23)';
COMMENT ON COLUMN notification_preferences.quiet_hours_end IS 'Quiet hours end (UTC hour 0-23)';
```

#### Column Details

| Column | Type | Nullable | Default | Description |
|--------|------|----------|---------|-------------|
| `id` | UUID | No | `gen_random_uuid()` | Settings record ID |
| `user_id` | UUID | No | — | FK to users (unique) |
| `push_enabled` | BOOLEAN | No | `TRUE` | Master push toggle |
| `push_new_recommendations` | BOOLEAN | No | `TRUE` | Push for new recommendations |
| `push_provider_sync` | BOOLEAN | No | `FALSE` | Push for sync completion |
| `email_enabled` | BOOLEAN | No | `FALSE` | Email notifications enabled |
| `email_digest_frequency` | TEXT | No | `'never'` | Digest frequency |
| `quiet_hours_start` | INT | Yes | NULL | Quiet hours start (UTC) |
| `quiet_hours_end` | INT | Yes | NULL | Quiet hours end (UTC) |
| `created_at` | TIMESTAMPTZ | No | `NOW()` | Record creation |
| `updated_at` | TIMESTAMPTZ | No | `NOW()` | Last update |

#### Example SQLC Queries

```sql
-- name: GetNotificationPreferences :one
SELECT * FROM notification_preferences WHERE user_id = $1;

-- name: UpsertNotificationPreferences :one
INSERT INTO notification_preferences (
    user_id, push_enabled, push_new_recommendations, push_provider_sync,
    email_enabled, email_digest_frequency, quiet_hours_start, quiet_hours_end
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
ON CONFLICT (user_id) DO UPDATE SET
    push_enabled = EXCLUDED.push_enabled,
    push_new_recommendations = EXCLUDED.push_new_recommendations,
    push_provider_sync = EXCLUDED.push_provider_sync,
    email_enabled = EXCLUDED.email_enabled,
    email_digest_frequency = EXCLUDED.email_digest_frequency,
    quiet_hours_start = EXCLUDED.quiet_hours_start,
    quiet_hours_end = EXCLUDED.quiet_hours_end,
    updated_at = NOW()
RETURNING *;

-- name: GetUsersForDigest :many
SELECT np.user_id, u.email, u.name
FROM notification_preferences np
JOIN users u ON np.user_id = u.id
WHERE np.email_enabled = TRUE 
  AND np.email_digest_frequency = $1
  AND u.deleted_at IS NULL;

-- name: UpdatePushEnabled :exec
UPDATE notification_preferences 
SET push_enabled = $2, updated_at = NOW()
WHERE user_id = $1;
```

---

## 7. Indexes Deep Dive

### Index Strategy Overview

| Index Type | Use Case | Example |
|------------|----------|---------|
| **B-tree** (default) | Equality and range queries | `idx_users_email` |
| **Partial** | Filter common queries | `WHERE deleted_at IS NULL` |
| **GIN** | Array and JSONB containment | `idx_messages_cards` |
| **GIN (tsvector)** | Full-text search | `idx_unified_titles_name_fts` |
| **Composite** | Multi-column lookups | `(user_id, status)` |

### Index Inventory by Table

```sql
-- AUTH DOMAIN

-- users
CREATE INDEX idx_users_email ON users (email) WHERE deleted_at IS NULL;
CREATE INDEX idx_users_google_id ON users (google_id) WHERE deleted_at IS NULL;
CREATE INDEX idx_users_deleted_at ON users (deleted_at) WHERE deleted_at IS NOT NULL;

-- sessions
CREATE INDEX idx_sessions_user_id ON sessions (user_id);
CREATE INDEX idx_sessions_user_id_active ON sessions (user_id) WHERE revoked_at IS NULL;
CREATE INDEX idx_sessions_last_used_at ON sessions (last_used_at);

-- refresh_tokens
CREATE INDEX idx_refresh_tokens_session_id ON refresh_tokens (session_id);
CREATE INDEX idx_refresh_tokens_family_id ON refresh_tokens (family_id);
CREATE INDEX idx_refresh_tokens_token_hash ON refresh_tokens (token_hash);
CREATE INDEX idx_refresh_tokens_expires_at ON refresh_tokens (expires_at) WHERE revoked = FALSE;

-- provider_tokens
CREATE INDEX idx_provider_tokens_user_id ON provider_tokens (user_id);
CREATE INDEX idx_provider_tokens_provider ON provider_tokens (provider);
CREATE INDEX idx_provider_tokens_expires_at ON provider_tokens (expires_at) WHERE expires_at IS NOT NULL;

-- oauth_states
CREATE INDEX idx_oauth_states_state ON oauth_states (state);
CREATE INDEX idx_oauth_states_expires_at ON oauth_states (expires_at);

-- CORE DOMAIN

-- conversations
CREATE INDEX idx_conversations_user_id ON conversations (user_id);
CREATE INDEX idx_conversations_user_active ON conversations (user_id, updated_at DESC) WHERE deleted_at IS NULL;
CREATE INDEX idx_conversations_deleted_at ON conversations (deleted_at) WHERE deleted_at IS NOT NULL;

-- messages
CREATE INDEX idx_messages_conversation_id ON messages (conversation_id);
CREATE INDEX idx_messages_conversation_active ON messages (conversation_id, created_at ASC) WHERE deleted_at IS NULL;
CREATE INDEX idx_messages_cards ON messages USING GIN (cards) WHERE cards IS NOT NULL;

-- watch_history
CREATE INDEX idx_watch_history_user_id ON watch_history (user_id);
CREATE INDEX idx_watch_history_unified_title_id ON watch_history (unified_title_id);
CREATE INDEX idx_watch_history_user_status ON watch_history (user_id, status);
CREATE INDEX idx_watch_history_user_last_watched ON watch_history (user_id, last_watched_at DESC NULLS LAST);
CREATE INDEX idx_watch_history_user_rating ON watch_history (user_id, rating DESC NULLS LAST) WHERE rating IS NOT NULL;

-- unified_titles
CREATE INDEX idx_unified_titles_canonical_name ON unified_titles (canonical_name);
CREATE INDEX idx_unified_titles_type ON unified_titles (title_type);
CREATE INDEX idx_unified_titles_year ON unified_titles (year) WHERE year IS NOT NULL;
CREATE INDEX idx_unified_titles_genres ON unified_titles USING GIN (genres);
CREATE INDEX idx_unified_titles_themes ON unified_titles USING GIN (themes);
CREATE INDEX idx_unified_titles_name_fts ON unified_titles USING GIN (to_tsvector('english', canonical_name));

-- title_provider_ids
CREATE INDEX idx_title_provider_ids_unified ON title_provider_ids (unified_title_id);
CREATE INDEX idx_title_provider_ids_provider ON title_provider_ids (provider);
CREATE INDEX idx_title_provider_ids_lookup ON title_provider_ids (provider, provider_id);

-- user_preferences
CREATE INDEX idx_user_preferences_user_id ON user_preferences (user_id);
CREATE INDEX idx_user_preferences_user_type ON user_preferences (user_id, preference_type);
CREATE INDEX idx_user_preferences_user_confidence ON user_preferences (user_id, confidence DESC);
CREATE INDEX idx_user_preferences_type_value ON user_preferences (preference_type, value);

-- USER FEATURES DOMAIN

-- feedback
CREATE INDEX idx_feedback_user_id ON feedback (user_id);
CREATE INDEX idx_feedback_message_id ON feedback (message_id) WHERE message_id IS NOT NULL;
CREATE INDEX idx_feedback_title_id ON feedback (unified_title_id) WHERE unified_title_id IS NOT NULL;
CREATE INDEX idx_feedback_type ON feedback (feedback_type);
CREATE INDEX idx_feedback_created_at ON feedback (created_at);

-- blocked_titles
CREATE INDEX idx_blocked_titles_user_id ON blocked_titles (user_id);

-- watchlist
CREATE INDEX idx_watchlist_user_id ON watchlist (user_id);
CREATE INDEX idx_watchlist_user_priority ON watchlist (user_id, priority DESC, added_at ASC);

-- notification_preferences
CREATE UNIQUE INDEX idx_notification_preferences_user ON notification_preferences (user_id);
```

### Index Maintenance

```sql
-- Periodic maintenance queries (run via cron or pg_cron)

-- Reindex tables with high write activity
REINDEX TABLE CONCURRENTLY messages;
REINDEX TABLE CONCURRENTLY watch_history;
REINDEX TABLE CONCURRENTLY user_preferences;

-- Analyze for query planner statistics
ANALYZE users;
ANALYZE sessions;
ANALYZE conversations;
ANALYZE messages;
ANALYZE watch_history;
ANALYZE unified_titles;
ANALYZE user_preferences;
```

---

## 8. Migration Strategy

### Goose Migration Files

Milo uses [Goose](https://github.com/pressly/goose) for schema migrations with the expand/contract pattern.

#### File Structure

```
internal/adapters/postgres/migrations/
├── 00001_create_users.sql
├── 00002_create_sessions.sql
├── 00003_create_refresh_tokens.sql
├── 00004_create_provider_tokens.sql
├── 00005_create_oauth_states.sql
├── 00006_create_conversations.sql
├── 00007_create_messages.sql
├── 00008_create_unified_titles.sql
├── 00009_create_title_provider_ids.sql
├── 00010_create_watch_history.sql
├── 00011_create_user_preferences.sql
├── 00012_create_feedback.sql
├── 00013_create_blocked_titles.sql
├── 00014_create_watchlist.sql
├── 00015_create_notification_preferences.sql
└── embed.go
```

#### Migration Template

```sql
-- +goose Up
-- +goose StatementBegin
CREATE TABLE example (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    -- columns...
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_example_column ON example (column);

COMMENT ON TABLE example IS 'Description';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS example;
-- +goose StatementEnd
```

#### Embed Pattern

```go
// internal/adapters/postgres/migrations/embed.go
package migrations

import "embed"

//go:embed *.sql
var Migrations embed.FS
```

### Expand/Contract Pattern

For non-breaking schema changes:

```
┌─────────────────────────────────────────────────────────────────────────────┐
│                          Expand/Contract Pattern                             │
│                                                                             │
│  Phase 1: EXPAND (backward compatible)                                      │
│  ┌──────────────────────────────────────────────────────────────────────┐   │
│  │  - Add new column as NULLABLE                                        │   │
│  │  - Add new table                                                     │   │
│  │  - Create new index CONCURRENTLY                                     │   │
│  │  - Deploy app that writes to BOTH old and new                        │   │
│  └──────────────────────────────────────────────────────────────────────┘   │
│                                                                             │
│  Phase 2: MIGRATE                                                           │
│  ┌──────────────────────────────────────────────────────────────────────┐   │
│  │  - Backfill new column/table from old data                           │   │
│  │  - Verify data consistency                                           │   │
│  └──────────────────────────────────────────────────────────────────────┘   │
│                                                                             │
│  Phase 3: CONTRACT (remove old)                                             │
│  ┌──────────────────────────────────────────────────────────────────────┐   │
│  │  - Deploy app that only uses new schema                              │   │
│  │  - Add NOT NULL constraint (if applicable)                           │   │
│  │  - Drop old column/table                                             │   │
│  │  - Drop old indexes                                                  │   │
│  └──────────────────────────────────────────────────────────────────────┘   │
│                                                                             │
└─────────────────────────────────────────────────────────────────────────────┘
```

#### Example: Adding a Column

```sql
-- Migration 00020_add_user_timezone.sql

-- +goose Up
-- +goose StatementBegin
-- EXPAND: Add nullable column
ALTER TABLE users ADD COLUMN timezone TEXT;

-- Set default for new rows via trigger (optional)
CREATE OR REPLACE FUNCTION set_default_timezone()
RETURNS TRIGGER AS $$
BEGIN
    IF NEW.timezone IS NULL THEN
        NEW.timezone := 'UTC';
    END IF;
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER users_default_timezone
    BEFORE INSERT ON users
    FOR EACH ROW
    EXECUTE FUNCTION set_default_timezone();
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TRIGGER IF EXISTS users_default_timezone ON users;
DROP FUNCTION IF EXISTS set_default_timezone();
ALTER TABLE users DROP COLUMN IF EXISTS timezone;
-- +goose StatementEnd
```

```sql
-- Migration 00021_backfill_user_timezone.sql

-- +goose Up
-- +goose StatementBegin
-- MIGRATE: Backfill existing rows
UPDATE users SET timezone = 'UTC' WHERE timezone IS NULL;
-- +goose StatementEnd

-- +goose Down
-- Nothing to undo for backfill
```

```sql
-- Migration 00022_require_user_timezone.sql

-- +goose Up
-- +goose StatementBegin
-- CONTRACT: Make column required
ALTER TABLE users ALTER COLUMN timezone SET NOT NULL;
ALTER TABLE users ALTER COLUMN timezone SET DEFAULT 'UTC';

-- Drop the trigger (default is now on column)
DROP TRIGGER IF EXISTS users_default_timezone ON users;
DROP FUNCTION IF EXISTS set_default_timezone();
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE users ALTER COLUMN timezone DROP NOT NULL;
ALTER TABLE users ALTER COLUMN timezone DROP DEFAULT;
-- +goose StatementEnd
```

### Safe Index Creation

Always create indexes concurrently in production:

```sql
-- +goose Up
-- +goose StatementBegin
-- Create index without blocking writes
CREATE INDEX CONCURRENTLY idx_messages_user_date 
    ON messages (conversation_id, created_at);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP INDEX CONCURRENTLY IF EXISTS idx_messages_user_date;
-- +goose StatementEnd
```

---

## 9. SQLC Query Patterns

### Query Organization

```
internal/adapters/postgres/queries/
├── users.sql           # User CRUD
├── sessions.sql        # Session management
├── refresh_tokens.sql  # Token rotation
├── provider_tokens.sql # Provider OAuth
├── oauth_states.sql    # OAuth flow state
├── conversations.sql   # Chat sessions
├── messages.sql        # Message CRUD
├── watch_history.sql   # Watch tracking
├── unified_titles.sql  # Title entities
├── title_provider_ids.sql  # Provider mappings
├── user_preferences.sql    # Preferences
├── feedback.sql        # User feedback
├── blocked_titles.sql  # Block list
├── watchlist.sql       # Watchlist
└── notification_preferences.sql  # Notifications
```

### Naming Conventions

```sql
-- :one - Returns single row or nil
-- name: GetUserByID :one

-- :many - Returns slice of rows
-- name: ListConversations :many

-- :exec - Returns nothing (INSERT/UPDATE/DELETE without RETURNING)
-- name: DeleteSession :exec

-- :execrows - Returns affected row count
-- name: CleanupExpiredTokens :execrows

-- :execresult - Returns sql.Result (for LastInsertId on MySQL)
-- Not used with PostgreSQL

-- :copyfrom - Bulk insert via COPY
-- name: BulkInsertWatchHistory :copyfrom
```

### Common Patterns

#### Upsert with Conflict Resolution

```sql
-- name: UpsertUserFromGoogle :one
INSERT INTO users (google_id, email, name, picture_url)
VALUES ($1, $2, $3, $4)
ON CONFLICT (google_id) DO UPDATE SET
    email = EXCLUDED.email,
    name = EXCLUDED.name,
    picture_url = EXCLUDED.picture_url,
    updated_at = NOW()
RETURNING *;
```

#### Soft Delete Queries

```sql
-- Always filter out soft-deleted records
-- name: GetUser :one
SELECT * FROM users WHERE id = $1 AND deleted_at IS NULL;

-- Soft delete operation
-- name: SoftDeleteUser :exec
UPDATE users SET deleted_at = NOW(), updated_at = NOW() WHERE id = $1;

-- Admin query to see deleted records
-- name: GetDeletedUsers :many
SELECT * FROM users WHERE deleted_at IS NOT NULL ORDER BY deleted_at DESC;
```

#### Pagination

```sql
-- Offset-based pagination (simple, fine for small datasets)
-- name: ListConversations :many
SELECT * FROM conversations 
WHERE user_id = $1 AND deleted_at IS NULL
ORDER BY updated_at DESC
LIMIT $2 OFFSET $3;

-- Cursor-based pagination (better for large datasets)
-- name: ListConversationsAfter :many
SELECT * FROM conversations 
WHERE user_id = $1 
  AND deleted_at IS NULL
  AND (updated_at, id) < ($2, $3)
ORDER BY updated_at DESC, id DESC
LIMIT $4;
```

#### Batch Operations

```sql
-- Bulk insert using COPY protocol
-- name: BulkInsertWatchHistory :copyfrom
INSERT INTO watch_history (
    user_id, unified_title_id, source_provider, provider_entry_id,
    status, progress, rating, last_watched_at
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8);

-- Batch update
-- name: RevokeTokenFamily :exec
UPDATE refresh_tokens SET revoked = TRUE WHERE family_id = $1;

-- Batch delete
-- name: CleanupExpiredOAuthStates :execrows
DELETE FROM oauth_states WHERE expires_at < NOW();
```

#### Complex Joins

```sql
-- name: GetWatchHistoryWithTitles :many
SELECT 
    wh.id,
    wh.status,
    wh.progress,
    wh.rating,
    wh.last_watched_at,
    ut.id as title_id,
    ut.canonical_name,
    ut.title_type,
    ut.poster_url,
    ut.year
FROM watch_history wh
JOIN unified_titles ut ON wh.unified_title_id = ut.id
WHERE wh.user_id = $1
ORDER BY wh.last_watched_at DESC NULLS LAST
LIMIT $2 OFFSET $3;
```

#### Aggregate Queries

```sql
-- name: GetUserStats :one
SELECT
    (SELECT COUNT(*) FROM watch_history WHERE user_id = $1 AND status = 'completed') as completed_count,
    (SELECT COUNT(*) FROM watch_history WHERE user_id = $1 AND status = 'watching') as watching_count,
    (SELECT COUNT(*) FROM watchlist WHERE user_id = $1) as watchlist_count,
    (SELECT COUNT(*) FROM conversations WHERE user_id = $1 AND deleted_at IS NULL) as conversation_count;
```

### Generated Code Usage

```go
// Example service using generated SQLC queries
package chat

import (
    "context"
    
    "github.com/google/uuid"
    repo "github.com/vasujain275/milo/internal/adapters/postgres/sqlc"
)

type chatService struct {
    repo repo.Querier
}

func (s *chatService) GetConversation(ctx context.Context, userID, convID uuid.UUID) (*ConversationResponse, error) {
    // SQLC generates type-safe method
    conv, err := s.repo.GetConversation(ctx, repo.GetConversationParams{
        ID:     convID,
        UserID: userID,
    })
    if err != nil {
        return nil, err
    }
    
    // Map to response DTO
    return &ConversationResponse{
        ID:        conv.ID.String(),
        Title:     conv.Title.String,
        CreatedAt: conv.CreatedAt.Format(time.RFC3339),
    }, nil
}
```

---

## 10. Data Lifecycle

### Retention Policies

| Data Type | Retention | Reasoning |
|-----------|-----------|-----------|
| Active user data | Indefinite | Core product data |
| Soft-deleted users | 30 days | GDPR compliance window |
| Soft-deleted conversations | 90 days | User recovery option |
| OAuth states | 10 minutes | Security (CSRF protection) |
| Expired refresh tokens | 7 days | Security audit |
| Session history | 1 year | Security and analytics |
| Feedback | Indefinite | Model improvement |
| Watch history | Indefinite | Core feature |

### Cleanup Jobs

```sql
-- Run via pg_cron or external scheduler

-- Purge expired OAuth states (run every 5 minutes)
DELETE FROM oauth_states WHERE expires_at < NOW();

-- Purge old expired refresh tokens (run daily)
DELETE FROM refresh_tokens WHERE expires_at < NOW() - INTERVAL '7 days';

-- Purge permanently deleted users (run daily)
-- This cascades to related data via FK constraints
DELETE FROM users WHERE deleted_at < NOW() - INTERVAL '30 days';

-- Purge old deleted conversations (run weekly)
DELETE FROM conversations WHERE deleted_at < NOW() - INTERVAL '90 days';

-- Decay unused preferences (run weekly)
UPDATE user_preferences 
SET confidence = confidence * 0.95, updated_at = NOW()
WHERE last_reinforced_at < NOW() - INTERVAL '30 days'
  AND confidence > 0.1;

-- Remove very low confidence preferences (run monthly)
DELETE FROM user_preferences WHERE confidence < 0.1;
```

### GDPR Compliance

```sql
-- User data export (right to access)
-- name: ExportUserData :many
SELECT 
    'users' as table_name,
    to_jsonb(u.*) as data
FROM users u WHERE u.id = $1
UNION ALL
SELECT 
    'conversations',
    to_jsonb(c.*)
FROM conversations c WHERE c.user_id = $1
UNION ALL
SELECT 
    'messages',
    to_jsonb(m.*)
FROM messages m 
JOIN conversations c ON m.conversation_id = c.id 
WHERE c.user_id = $1
UNION ALL
SELECT 
    'watch_history',
    to_jsonb(wh.*)
FROM watch_history wh WHERE wh.user_id = $1
UNION ALL
SELECT 
    'user_preferences',
    to_jsonb(up.*)
FROM user_preferences up WHERE up.user_id = $1
UNION ALL
SELECT 
    'taste_quiz_responses',
    to_jsonb(tqr.*)
FROM taste_quiz_responses tqr WHERE tqr.user_id = $1;

-- User data deletion (right to erasure)
-- Handled by soft delete + retention policy + CASCADE
-- name: InitiateUserDeletion :exec
UPDATE users SET 
    deleted_at = NOW(),
    email = 'deleted_' || id::text || '@deleted.local',
    name = 'Deleted User',
    picture_url = NULL,
    updated_at = NOW()
WHERE id = $1;

-- Hard delete after retention period (via cleanup job)
-- CASCADE handles: sessions, refresh_tokens, provider_tokens, oauth_states,
--                  conversations, watch_history, user_preferences, taste_quiz_responses,
--                  feedback, blocked_titles, watchlist, notification_preferences
DELETE FROM users WHERE id = $1;
```

### Cascade Summary

| Parent Table | Child Tables | On Delete |
|--------------|--------------|-----------|
| `users` | sessions, provider_tokens, oauth_states, conversations, watch_history, user_preferences, taste_quiz_responses, feedback, blocked_titles, watchlist, notification_preferences | CASCADE |
| `sessions` | refresh_tokens | CASCADE |
| `conversations` | messages | CASCADE |
| `unified_titles` | title_provider_ids, blocked_titles, watchlist | CASCADE |
| `unified_titles` | watch_history, feedback | RESTRICT |
| `messages` | feedback (message_id), watchlist (source_message_id) | SET NULL |

---

## Appendix: Complete Initial Migration

For reference, here's the complete initial migration that creates all tables:

```sql
-- 00001_initial_schema.sql
-- +goose Up
-- +goose StatementBegin

-- Enable extensions
CREATE EXTENSION IF NOT EXISTS "uuid-ossp";

------------------------------------------------------------
-- AUTH DOMAIN
------------------------------------------------------------

CREATE TABLE users (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    google_id TEXT NOT NULL,
    email TEXT NOT NULL,
    name TEXT NOT NULL,
    picture_url TEXT,
    nickname TEXT,
    onboarding_completed_at TIMESTAMPTZ NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at TIMESTAMPTZ NULL,
    CONSTRAINT uq_users_google_id UNIQUE (google_id),
    CONSTRAINT uq_users_email UNIQUE (email)
);

CREATE INDEX idx_users_email ON users (email) WHERE deleted_at IS NULL;
CREATE INDEX idx_users_google_id ON users (google_id) WHERE deleted_at IS NULL;

CREATE TABLE sessions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    device_name TEXT NOT NULL DEFAULT 'Unknown Device',
    device_type TEXT NOT NULL DEFAULT 'unknown',
    ip_address INET,
    user_agent TEXT,
    last_used_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    revoked_at TIMESTAMPTZ NULL,
    CONSTRAINT chk_sessions_device_type CHECK (device_type IN ('android', 'ios', 'web', 'unknown'))
);

CREATE INDEX idx_sessions_user_id ON sessions (user_id);
CREATE INDEX idx_sessions_user_id_active ON sessions (user_id) WHERE revoked_at IS NULL;

CREATE TABLE refresh_tokens (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    session_id UUID NOT NULL REFERENCES sessions(id) ON DELETE CASCADE,
    family_id UUID NOT NULL,
    generation INT NOT NULL DEFAULT 1,
    token_hash TEXT NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    revoked BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_refresh_tokens_session_id ON refresh_tokens (session_id);
CREATE INDEX idx_refresh_tokens_family_id ON refresh_tokens (family_id);
CREATE INDEX idx_refresh_tokens_token_hash ON refresh_tokens (token_hash);

CREATE TABLE provider_tokens (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    provider TEXT NOT NULL,
    provider_user_id TEXT NOT NULL,
    provider_username TEXT,
    access_token_encrypted TEXT NOT NULL,
    refresh_token_encrypted TEXT,
    token_nonce TEXT NOT NULL,
    expires_at TIMESTAMPTZ,
    scopes TEXT[],
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_provider_tokens_user_provider UNIQUE (user_id, provider),
    CONSTRAINT chk_provider_tokens_provider CHECK (provider IN ('anilist', 'trakt', 'mal', 'tmdb'))
);

CREATE INDEX idx_provider_tokens_user_id ON provider_tokens (user_id);

CREATE TABLE oauth_states (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    provider TEXT NOT NULL,
    state TEXT NOT NULL,
    code_verifier TEXT,
    redirect_uri TEXT NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_oauth_states_state UNIQUE (state),
    CONSTRAINT chk_oauth_states_provider CHECK (provider IN ('anilist', 'trakt', 'mal', 'tmdb'))
);

CREATE INDEX idx_oauth_states_state ON oauth_states (state);
CREATE INDEX idx_oauth_states_expires_at ON oauth_states (expires_at);

------------------------------------------------------------
-- CORE DOMAIN
------------------------------------------------------------

CREATE TABLE conversations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    title TEXT,
    summary TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at TIMESTAMPTZ NULL
);

CREATE INDEX idx_conversations_user_id ON conversations (user_id);
CREATE INDEX idx_conversations_user_active ON conversations (user_id, updated_at DESC) WHERE deleted_at IS NULL;

CREATE TABLE messages (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    conversation_id UUID NOT NULL REFERENCES conversations(id) ON DELETE CASCADE,
    role TEXT NOT NULL,
    content TEXT NOT NULL,
    cards JSONB,
    tokens_used INT,
    model_used TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at TIMESTAMPTZ NULL,
    CONSTRAINT chk_messages_role CHECK (role IN ('user', 'assistant', 'system'))
);

CREATE INDEX idx_messages_conversation_id ON messages (conversation_id);
CREATE INDEX idx_messages_conversation_active ON messages (conversation_id, created_at ASC) WHERE deleted_at IS NULL;
CREATE INDEX idx_messages_cards ON messages USING GIN (cards) WHERE cards IS NOT NULL;

CREATE TABLE unified_titles (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    canonical_name TEXT NOT NULL,
    title_type TEXT NOT NULL,
    year INT,
    poster_url TEXT,
    synopsis TEXT,
    genres TEXT[],
    themes TEXT[],
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_unified_titles_type CHECK (title_type IN ('anime', 'movie', 'tv_show', 'ova', 'special'))
);

CREATE INDEX idx_unified_titles_canonical_name ON unified_titles (canonical_name);
CREATE INDEX idx_unified_titles_type ON unified_titles (title_type);
CREATE INDEX idx_unified_titles_genres ON unified_titles USING GIN (genres);
CREATE INDEX idx_unified_titles_name_fts ON unified_titles USING GIN (to_tsvector('english', canonical_name));

CREATE TABLE title_provider_ids (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    unified_title_id UUID NOT NULL REFERENCES unified_titles(id) ON DELETE CASCADE,
    provider TEXT NOT NULL,
    provider_id TEXT NOT NULL,
    provider_url TEXT,
    provider_title TEXT,
    confidence REAL NOT NULL DEFAULT 1.0,
    source TEXT NOT NULL DEFAULT 'api',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_title_provider_ids_provider_id UNIQUE (provider, provider_id),
    CONSTRAINT chk_title_provider_ids_provider CHECK (provider IN ('anilist', 'tmdb', 'trakt', 'mal', 'imdb', 'tvdb')),
    CONSTRAINT chk_title_provider_ids_confidence CHECK (confidence >= 0.0 AND confidence <= 1.0)
);

CREATE INDEX idx_title_provider_ids_unified ON title_provider_ids (unified_title_id);
CREATE INDEX idx_title_provider_ids_lookup ON title_provider_ids (provider, provider_id);

CREATE TABLE watch_history (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    unified_title_id UUID NOT NULL REFERENCES unified_titles(id) ON DELETE RESTRICT,
    source_provider TEXT NOT NULL,
    provider_entry_id TEXT,
    status TEXT NOT NULL DEFAULT 'unknown',
    progress INT NOT NULL DEFAULT 0,
    total_episodes INT,
    rating INT,
    started_at TIMESTAMPTZ,
    completed_at TIMESTAMPTZ,
    last_watched_at TIMESTAMPTZ,
    synced_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_watch_history_user_title_provider UNIQUE (user_id, unified_title_id, source_provider),
    CONSTRAINT chk_watch_history_status CHECK (status IN ('watching', 'completed', 'on_hold', 'dropped', 'plan_to_watch', 'unknown')),
    CONSTRAINT chk_watch_history_rating CHECK (rating IS NULL OR (rating >= 0 AND rating <= 100)),
    CONSTRAINT chk_watch_history_provider CHECK (source_provider IN ('anilist', 'trakt', 'mal', 'manual'))
);

CREATE INDEX idx_watch_history_user_id ON watch_history (user_id);
CREATE INDEX idx_watch_history_unified_title_id ON watch_history (unified_title_id);
CREATE INDEX idx_watch_history_user_status ON watch_history (user_id, status);

CREATE TABLE user_preferences (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    preference_type TEXT NOT NULL,
    value TEXT NOT NULL,
    confidence REAL NOT NULL DEFAULT 0.5,
    source TEXT NOT NULL DEFAULT 'inferred',
    context TEXT,
    first_observed_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    last_reinforced_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    observation_count INT NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_user_preferences_user_type_value UNIQUE (user_id, preference_type, value),
    CONSTRAINT chk_user_preferences_confidence CHECK (confidence >= 0.0 AND confidence <= 1.0),
    CONSTRAINT chk_user_preferences_type CHECK (preference_type IN ('genre', 'theme', 'mood', 'pacing', 'era', 'studio', 'director', 'voice_actor', 'content_warning', 'dislike'))
);

CREATE INDEX idx_user_preferences_user_id ON user_preferences (user_id);
CREATE INDEX idx_user_preferences_user_type ON user_preferences (user_id, preference_type);

CREATE TABLE taste_quiz_responses (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    question_id TEXT NOT NULL,
    answer_value TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_taste_quiz_user_question UNIQUE (user_id, question_id)
);

CREATE INDEX idx_taste_quiz_responses_user_id ON taste_quiz_responses (user_id);

------------------------------------------------------------
-- USER FEATURES DOMAIN
------------------------------------------------------------

CREATE TABLE feedback (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    message_id UUID REFERENCES messages(id) ON DELETE SET NULL,
    unified_title_id UUID REFERENCES unified_titles(id) ON DELETE SET NULL,
    feedback_type TEXT NOT NULL,
    comment TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_feedback_type CHECK (feedback_type IN ('thumbs_up', 'thumbs_down', 'helpful', 'not_helpful', 'wrong', 'offensive')),
    CONSTRAINT chk_feedback_has_target CHECK (message_id IS NOT NULL OR unified_title_id IS NOT NULL)
);

CREATE INDEX idx_feedback_user_id ON feedback (user_id);
CREATE INDEX idx_feedback_message_id ON feedback (message_id) WHERE message_id IS NOT NULL;

CREATE TABLE blocked_titles (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    unified_title_id UUID NOT NULL REFERENCES unified_titles(id) ON DELETE CASCADE,
    reason TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_blocked_titles_user_title UNIQUE (user_id, unified_title_id)
);

CREATE INDEX idx_blocked_titles_user_id ON blocked_titles (user_id);

CREATE TABLE watchlist (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    unified_title_id UUID NOT NULL REFERENCES unified_titles(id) ON DELETE CASCADE,
    priority INT NOT NULL DEFAULT 0,
    notes TEXT,
    source TEXT NOT NULL DEFAULT 'manual',
    source_message_id UUID REFERENCES messages(id) ON DELETE SET NULL,
    added_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_watchlist_user_title UNIQUE (user_id, unified_title_id),
    CONSTRAINT chk_watchlist_source CHECK (source IN ('manual', 'recommendation', 'import'))
);

CREATE INDEX idx_watchlist_user_id ON watchlist (user_id);
CREATE INDEX idx_watchlist_user_priority ON watchlist (user_id, priority DESC, added_at ASC);

CREATE TABLE notification_preferences (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    push_enabled BOOLEAN NOT NULL DEFAULT TRUE,
    push_new_recommendations BOOLEAN NOT NULL DEFAULT TRUE,
    push_provider_sync BOOLEAN NOT NULL DEFAULT FALSE,
    email_enabled BOOLEAN NOT NULL DEFAULT FALSE,
    email_digest_frequency TEXT NOT NULL DEFAULT 'never',
    quiet_hours_start INT,
    quiet_hours_end INT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_notification_preferences_user UNIQUE (user_id),
    CONSTRAINT chk_notification_preferences_digest CHECK (email_digest_frequency IN ('never', 'daily', 'weekly', 'monthly'))
);

CREATE UNIQUE INDEX idx_notification_preferences_user ON notification_preferences (user_id);

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS notification_preferences;
DROP TABLE IF EXISTS watchlist;
DROP TABLE IF EXISTS blocked_titles;
DROP TABLE IF EXISTS feedback;
DROP TABLE IF EXISTS taste_quiz_responses;
DROP TABLE IF EXISTS user_preferences;
DROP TABLE IF EXISTS watch_history;
DROP TABLE IF EXISTS title_provider_ids;
DROP TABLE IF EXISTS unified_titles;
DROP TABLE IF EXISTS messages;
DROP TABLE IF EXISTS conversations;
DROP TABLE IF EXISTS oauth_states;
DROP TABLE IF EXISTS provider_tokens;
DROP TABLE IF EXISTS refresh_tokens;
DROP TABLE IF EXISTS sessions;
DROP TABLE IF EXISTS users;
-- +goose StatementEnd
```

---

### Migration 00002: Local-First Watch History

This migration updates the `watch_history` table for local-first architecture:

```sql
-- 00002_local_first_watch_history.sql

-- +goose Up
-- +goose StatementBegin

-- 1. Add provider-specific sync columns (for future write-back, POST-MVP)
ALTER TABLE watch_history ADD COLUMN provider_trakt_synced_at TIMESTAMPTZ;
ALTER TABLE watch_history ADD COLUMN provider_anilist_synced_at TIMESTAMPTZ;

-- 2. Rename source_provider to source
ALTER TABLE watch_history RENAME COLUMN source_provider TO source;

-- 3. Drop old unique constraint (allowed multiple entries per title from different providers)
ALTER TABLE watch_history DROP CONSTRAINT uq_watch_history_user_title_provider;

-- 4. Add new unique constraint (one entry per user per title - local-first)
ALTER TABLE watch_history ADD CONSTRAINT uq_watch_history_user_title 
    UNIQUE (user_id, unified_title_id);

-- 5. Update source CHECK constraint for new values
ALTER TABLE watch_history DROP CONSTRAINT chk_watch_history_provider;
ALTER TABLE watch_history ADD CONSTRAINT chk_watch_history_source
    CHECK (source IN ('manual_chat', 'manual_ui', 'import_trakt', 'import_anilist', 'import_mal'));

-- 6. Migrate existing data: convert old source values to new format
UPDATE watch_history SET source = CASE
    WHEN source = 'anilist' THEN 'import_anilist'
    WHEN source = 'trakt' THEN 'import_trakt'
    WHEN source = 'mal' THEN 'import_mal'
    WHEN source = 'manual' THEN 'manual_ui'
    ELSE 'manual_ui'
END;

-- 7. Drop old synced_at column (replaced by provider-specific columns)
ALTER TABLE watch_history DROP COLUMN synced_at;

-- 8. Update table comment
COMMENT ON TABLE watch_history IS 'User local watch history (source of truth)';
COMMENT ON COLUMN watch_history.source IS 'How entry was created: manual_chat, manual_ui, import_trakt, import_anilist, import_mal';
COMMENT ON COLUMN watch_history.provider_trakt_synced_at IS 'Last successful sync TO Trakt (POST-MVP)';
COMMENT ON COLUMN watch_history.provider_anilist_synced_at IS 'Last successful sync TO AniList (POST-MVP)';

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

-- Reverse the changes
ALTER TABLE watch_history ADD COLUMN synced_at TIMESTAMPTZ NOT NULL DEFAULT NOW();

ALTER TABLE watch_history DROP CONSTRAINT chk_watch_history_source;
ALTER TABLE watch_history ADD CONSTRAINT chk_watch_history_provider
    CHECK (source IN ('anilist', 'trakt', 'mal', 'manual'));

UPDATE watch_history SET source = CASE
    WHEN source = 'import_anilist' THEN 'anilist'
    WHEN source = 'import_trakt' THEN 'trakt'
    WHEN source = 'import_mal' THEN 'mal'
    WHEN source IN ('manual_chat', 'manual_ui') THEN 'manual'
    ELSE 'manual'
END;

ALTER TABLE watch_history DROP CONSTRAINT uq_watch_history_user_title;
ALTER TABLE watch_history ADD CONSTRAINT uq_watch_history_user_title_provider 
    UNIQUE (user_id, unified_title_id, source);

ALTER TABLE watch_history RENAME COLUMN source TO source_provider;

ALTER TABLE watch_history DROP COLUMN provider_trakt_synced_at;
ALTER TABLE watch_history DROP COLUMN provider_anilist_synced_at;

COMMENT ON TABLE watch_history IS 'User watch history from providers (title-level tracking)';
COMMENT ON COLUMN watch_history.source_provider IS 'Provider that sourced this entry: anilist, trakt, mal, manual';

-- +goose StatementEnd
```

**Key Changes Explained:**

| Change | Rationale |
|--------|-----------|
| `source_provider` → `source` | Reflects that data originates locally, not from providers |
| New source values | `manual_chat`, `manual_ui` for local entries; `import_*` prefix for provider imports |
| Single entry per title | Users have ONE watch history entry per title (not per provider) |
| Provider sync timestamps | Nullable columns for future write-back feature (POST-MVP) |
| Remove `synced_at` | Replaced by provider-specific timestamps |

---

*This schema document is the authoritative source for Milo's PostgreSQL database structure. All migrations should reference these table definitions, and any schema changes should be reflected here first.*
