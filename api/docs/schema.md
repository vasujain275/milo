# Database layer — migrations, sqlc queries, and generated access code

> The database layer is the Postgres adapter under `api/internal/adapters/postgres/`: six goose migrations that define the entire schema (25 live tables, 5 enum types, 2 extensions), 17 sqlc query files, and the sqlc-generated Go code (per-table `Querier` methods, model structs, a `Querier` interface) that every service uses to talk to Postgres via pgx. It sits at the bottom of the stack: `cmd/main.go` applies the migrations on startup and hands a `*postgres.Queries` to every service (auth, entities, watch history, onboarding, metadata, discover, chat, profile, providers).
> Status note: actively used by every API module; the sole data-access layer for Postgres.

## 1. Overview

Postgres is Milo's canonical durable store (docs/ARCHITECTURE.md:42). The database layer is intentionally boring: plain goose migrations, plain SQL files annotated with `-- name:` comments, and sqlc v1.30.0 generating Go from them. There is no ORM, no hand-written repository layer — services receive `*postgres.Queries` (or the `postgres.Querier` interface) directly.

The schema is organized in four domains: **auth** (`users`, `sessions`, `refresh_tokens`, `provider_tokens`, `oauth_states`), **core media/chat** (`conversations`, `messages`, `unified_titles`, `title_provider_ids`, `watch_history`, `taste_quiz_responses`, `title_metadata_cache`), **user features** (`feedback`, `blocked_titles`, `watchlist`, `notification_preferences`, `discover_actions`), and **memory/agent** (`memory_facts`, `memory_summaries`, `memory_embeddings`, `memory_events`, `chat_session_states`, `memory_proposals`, `chat_pending_actions`, `provider_api_cache`). The auth and memory domains carry most of the subtlety: token families with reuse detection, encrypted provider tokens, a `vector(1536)` embedding column with a partial-unique upsert key, and an event log for memory mutations.

Design conventions worth knowing before reading the tables: UUID PKs generated in-db via `gen_random_uuid()` (pgcrypto), `TIMESTAMPTZ` everywhere, soft delete only where meaningful (`users`, `conversations`, `messages` — all with `deleted_at`), and `TEXT` + `CHECK` constraints instead of Postgres enums for most domains (the memory foundation in 00004 breaks this convention with five real ENUM types — see [Gotchas](#7-gotchas--design-decisions)).

The layer is generated-code heavy but conceptually small: 6 migrations → 25 tables → 17 query files → 116 generated methods on `Queries`, all listed in the `Querier` interface (querier.go:1-135). The mapping from query file to generated function is spelled out per file in [§5](#5-queries).

## 2. Files

| File | Lines | Purpose |
|------|-------|---------|
| `internal/adapters/postgres/migrations/00001_initial_schema.sql` | 343 | Baseline: extensions + auth/core/user-features domains (17 tables), `Down` drops everything (00001_initial_schema.sql:326-342) |
| `internal/adapters/postgres/migrations/00002_discover_actions.sql` | 30 | Adds `discover_actions` action log (00002_discover_actions.sql:5-23) |
| `internal/adapters/postgres/migrations/00003_provider_api_cache.sql` | 29 | Adds `provider_api_cache` raw request/response cache (00003_provider_api_cache.sql:5-22) |
| `internal/adapters/postgres/migrations/00004_memory_foundation.sql` | 188 | Adds pgvector extension, 5 enum types, 6 memory tables (00004_memory_foundation.sql:5-168) |
| `internal/adapters/postgres/migrations/00005_drop_user_preferences.sql` | 6 | Drops legacy `user_preferences` (00005_drop_user_preferences.sql:5) |
| `internal/adapters/postgres/migrations/00006_chat_pending_actions.sql` | 24 | Adds `chat_pending_actions` durable confirm/cancel queue (00006_chat_pending_actions.sql:5-22) |
| `internal/adapters/postgres/migrations/embed.go` | 6 | `//go:embed *.sql` → `migrations.Migrations embed.FS` handed to goose (embed.go:1-6) |
| `internal/adapters/postgres/queries/*.sql` | 17 files, 891 lines total | sqlc input: named queries, one file per table group |
| `internal/adapters/postgres/db.go` | 32 | Generated: `DBTX` interface, `New()`, `Queries` struct, `WithTx` (db.go:11-32) |
| `internal/adapters/postgres/models.go` | 577 | Generated: model structs (25, one per live table), enum string types (5) + `Null*` wrappers |
| `internal/adapters/postgres/querier.go` | 135 | Generated: `Querier` interface with all 116 method signatures |
| `internal/adapters/postgres/<table>.sql.go` | 17 files | Generated: one per query file — query constants, `XxxParams`/`XxxRow` structs, method implementations |
| `sqlc.yaml` | 15 | sqlc config: engine, query/schema dirs, Go codegen options (sqlc.yaml:1-15) |

Generated code (`*.sql.go`, `models.go`, `querier.go`, `db.go`) is produced by sqlc from `internal/adapters/postgres/queries/*.sql` and the migrations — do not edit. `embed.go` is also generated-once glue (go:embed of the migration files).

## 3. Migrations

Applied by goose v3 on startup: `goose.SetBaseFS(migrations.Migrations)`, `goose.SetDialect("postgres")`, `goose.Up(sqlDB, ".")` (api/cmd/main.go:436-442), with a CLI path (`up`/`down`/`status`) at api/cmd/main.go:470-489. Migration files embed their SQL between `-- +goose Up` / `-- +goose Down` markers.

### 00001_initial_schema.sql — baseline (auth, core, user features)

Purpose: create the entire baseline schema — the extension needed for UUID generation, and 17 tables across the auth, core-media, and user-features domains. This is the "reality" baseline the rest of the schema grew from (docs/SCHEMA.md:13-16).

Adds:
- `CREATE EXTENSION IF NOT EXISTS "pgcrypto"` — powers `gen_random_uuid()` on every PK (00001_initial_schema.sql:5)
- Auth domain: `users`, `sessions`, `refresh_tokens`, `provider_tokens`, `oauth_states` (00001_initial_schema.sql:11-97)
- Core domain: `conversations`, `messages`, `unified_titles`, `title_provider_ids`, `watch_history`, `user_preferences`, `taste_quiz_responses`, `title_metadata_cache` (00001_initial_schema.sql:103-254)
- User features: `feedback`, `blocked_titles`, `watchlist`, `notification_preferences` (00001_initial_schema.sql:260-320)
- 36 indexes, including GIN indexes on `messages.cards`, `unified_titles.genres`, and an expression GIN index `to_tsvector('english', canonical_name)` (00001_initial_schema.sql:132,150-151)

Down: drops all 17 tables in reverse dependency order (00001_initial_schema.sql:326-342).

### 00002_discover_actions.sql — discover action log

Purpose: per-user interaction log for the Discover feed, kept separate from `feedback` so Discover has its own lightweight event stream (docs/SCHEMA.md:413-433).

Adds:
- `discover_actions` — one row per card interaction (`add_to_watchlist`, `mark_watched`, `hide`, `block_title`, `more_like_this`, `less_like_this`); `expires_at` models temporary hide suppression (00002_discover_actions.sql:5-17)
- Four composite indexes optimized for per-user recent/action/title reads, plus a partial index on active hides (00002_discover_actions.sql:19-23)

Down: drops `discover_actions` (00002_discover_actions.sql:29).

### 00003_provider_api_cache.sql — raw provider response cache

Purpose: Postgres fallback tier of the metadata cache flow (hot Redis → Postgres → provider, docs/ARCHITECTURE.md:300). Stores raw TMDb/AniList request/response payloads keyed by provider + operation + hash of the request.

Adds:
- `provider_api_cache` — raw `request`/`response` JSONB, `expires_at` + `stale_until` for stale-while-revalidate, unique `(provider, operation, request_hash)` (00003_provider_api_cache.sql:5-20)
- Index on `expires_at` for the cleanup query (00003_provider_api_cache.sql:22)

Down: drops `provider_api_cache` (00003_provider_api_cache.sql:27).

### 00004_memory_foundation.sql — memory & chat session state

Purpose: the taste-memory runtime's schema: typed facts, compact summaries, vector embeddings for semantic retrieval, an append-only event log, per-conversation session state, and a proposal flow for inferred memories (docs/MEMORY_AND_RETRIEVAL.md defines the target behavior).

Adds:
- `CREATE EXTENSION IF NOT EXISTS vector` — pgvector (00004_memory_foundation.sql:5)
- Five ENUM types: `memory_sensitivity`, `memory_source_type`, `memory_summary_type`, `memory_event_type`, `memory_proposal_status` (00004_memory_foundation.sql:7-27)
- `memory_facts` — the canonical fact store, with a partial unique index `(user_id, category, typed_key, normalized_value)` that only applies to typed facts (00004_memory_foundation.sql:29-60)
- `memory_summaries` — one compact summary per user per summary type (00004_memory_foundation.sql:62-79)
- `memory_embeddings` — `vector(1536)` embeddings with a check that exactly one of `memory_fact_id`/`memory_summary_id` is set and `dims = 1536` (00004_memory_foundation.sql:81-103)
- `memory_events` — append-only audit log; `session_state_id` FK added after `chat_session_states` exists, `ON DELETE SET NULL` (00004_memory_foundation.sql:105-123, 151-153)
- `chat_session_states` — one JSONB-bag state row per (user, conversation) for the chat runtime's short-term continuity (00004_memory_foundation.sql:125-149)
- `memory_proposals` — inferred-memory confirm/dismiss queue (00004_memory_foundation.sql:155-168)

Down: drops the six tables in reverse order, drops the five types, drops the vector extension (00004_memory_foundation.sql:173-186).

### 00005_drop_user_preferences.sql — legacy cleanup

Purpose: hard-delete the legacy structured taste memory (`user_preferences`) now that `memory_facts` is the memory store (docs/SCHEMA.md:292-296). No compatibility layer; content and embeddings are removed with it (00005_drop_user_preferences.sql:5). This is the only migration with no `Down` clause — the drop is irreversible.

### 00006_chat_pending_actions.sql — durable chat action queue

Purpose: durable storage for chat-generated actions awaiting user confirmation (`pending` → `confirmed`/`canceled`/`expired`/`failed`), backing the chat confirm/cancel endpoints.

Adds:
- `chat_pending_actions` — user + conversation + optional title + JSONB payload; `conversation_id` and `title_id` FKs are `ON DELETE SET NULL` so a deleted conversation/title orphans the action instead of deleting it (00006_chat_pending_actions.sql:5-19)
- Two indexes: pending-by-user, and id-scoped-to-user for single-row lookups (00006_chat_pending_actions.sql:21-22)

## 4. Tables

25 live tables. Conventions: `id UUID PRIMARY KEY DEFAULT gen_random_uuid()` unless noted; `created_at`/`updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()`; `TEXT` with `CHECK` constraints for vocabularies unless noted. `CASCADE` FKs are `ON DELETE CASCADE`.

### 4.1 Auth domain

#### `users` (00001_initial_schema.sql:11-31)
| Column | Type | Null | Default |
|---|---|---|---|
| id | UUID PK | no | `gen_random_uuid()` |
| google_id | TEXT | no | |
| email | TEXT | no | |
| name | TEXT | no | |
| picture_url | TEXT | yes | |
| created_at / updated_at | TIMESTAMPTZ | no | `NOW()` |
| deleted_at | TIMESTAMPTZ | yes | |
| nickname | TEXT | yes | |
| onboarding_completed_at | TIMESTAMPTZ | yes | |
| content_intent | TEXT | yes | |

- Unique: `uq_users_google_id` (google_id), `uq_users_email` (email) (00001_initial_schema.sql:23-24)
- Check: `content_intent IN ('western_only','anime_only','mixed')` or NULL (00001_initial_schema.sql:25-27)
- Indexes: partial on `email` and `google_id` where `deleted_at IS NULL` (00001_initial_schema.sql:30-31)
- Soft delete: all read/update queries filter `deleted_at IS NULL`.

#### `sessions` (00001_initial_schema.sql:33-47)
| Column | Type | Null | Default |
|---|---|---|---|
| id | UUID PK | no | `gen_random_uuid()` |
| user_id | UUID, FK → users | no | — |
| device_name | TEXT | no | `'Unknown Device'` |
| device_type | TEXT | no | `'unknown'` |
| ip_address | INET | yes | |
| user_agent | TEXT | yes | |
| last_used_at | TIMESTAMPTZ | no | `NOW()` |
| created_at | TIMESTAMPTZ | no | `NOW()` |
| revoked_at | TIMESTAMPTZ | yes | |

- FK: `user_id` → `users(id)` ON DELETE CASCADE (00001_initial_schema.sql:35)
- Check: `device_type IN ('android','ios','web','unknown')` (00001_initial_schema.sql:43)
- Indexes: `user_id`; partial `(user_id)` where `revoked_at IS NULL` (00001_initial_schema.sql:46-47)

#### `refresh_tokens` (00001_initial_schema.sql:49-62)
| Column | Type | Null | Default |
|---|---|---|---|
| id | UUID PK | no | `gen_random_uuid()` |
| session_id | UUID, FK → sessions | no | — |
| family_id | UUID | no | |
| generation | INT | no | `1` |
| token_hash | TEXT | no | |
| expires_at | TIMESTAMPTZ | no | |
| revoked | BOOLEAN | no | `FALSE` |
| created_at | TIMESTAMPTZ | no | `NOW()` |

- FK: `session_id` → `sessions(id)` ON DELETE CASCADE (00001_initial_schema.sql:51)
- Family + generation model rotation/reuse detection; `token_hash` stores a hash (bcrypt-checked in Go), never the raw token.
- Indexes: `session_id`, `family_id`, `token_hash` (00001_initial_schema.sql:60-62)

#### `provider_tokens` (00001_initial_schema.sql:64-81)
| Column | Type | Null | Default |
|---|---|---|---|
| id | UUID PK | no | `gen_random_uuid()` |
| user_id | UUID, FK → users | no | — |
| provider | TEXT | no | |
| provider_user_id | TEXT | no | |
| provider_username | TEXT | yes | |
| access_token_encrypted | TEXT | no | |
| refresh_token_encrypted | TEXT | yes | |
| token_nonce | TEXT | no | |
| expires_at | TIMESTAMPTZ | yes | |
| scopes | TEXT[] | yes | |
| created_at / updated_at | TIMESTAMPTZ | no | `NOW()` |

- FK: `user_id` → `users(id)` ON DELETE CASCADE (00001_initial_schema.sql:66)
- Unique: `(user_id, provider)`; Check: `provider IN ('anilist','trakt')` (00001_initial_schema.sql:77-78)
- Tokens are stored encrypted (column names say so); `token_nonce` accompanies the ciphertext.
- Index: `user_id` (00001_initial_schema.sql:81)

#### `oauth_states` (00001_initial_schema.sql:83-97)
| Column | Type | Null | Default |
|---|---|---|---|
| id | UUID PK | no | `gen_random_uuid()` |
| user_id | UUID, FK → users | no | — |
| provider | TEXT | no | |
| state | TEXT | no | |
| code_verifier | TEXT | yes | |
| redirect_uri | TEXT | no | |
| expires_at | TIMESTAMPTZ | no | |
| created_at | TIMESTAMPTZ | no | `NOW()` |

- FK: `user_id` → `users(id)` ON DELETE CASCADE (00001_initial_schema.sql:85)
- Unique: `state`; Check: `provider IN ('anilist','trakt')` (00001_initial_schema.sql:92-93)
- PKCE verifier stored for the callback exchange; rows expire and are cleaned by `CleanupExpiredOAuthStates`.
- Indexes: `state`, `expires_at` (00001_initial_schema.sql:96-97)

### 4.2 Core media & chat domain

#### `conversations` (00001_initial_schema.sql:103-114)
| Column | Type | Null | Default |
|---|---|---|---|
| id | UUID PK | no | `gen_random_uuid()` |
| user_id | UUID, FK → users | no | — |
| title | TEXT | yes | |
| summary | TEXT | yes | |
| created_at / updated_at | TIMESTAMPTZ | no | `NOW()` |
| deleted_at | TIMESTAMPTZ | yes | |

- FK: `user_id` → `users(id)` ON DELETE CASCADE (00001_initial_schema.sql:105)
- Indexes: `user_id`; partial `(user_id, updated_at DESC)` where `deleted_at IS NULL` (00001_initial_schema.sql:113-114)

#### `messages` (00001_initial_schema.sql:116-132)
| Column | Type | Null | Default |
|---|---|---|---|
| id | UUID PK | no | `gen_random_uuid()` |
| conversation_id | UUID, FK → conversations | no | — |
| role | TEXT | no | |
| content | TEXT | no | |
| cards | JSONB | yes | |
| tokens_used | INT | yes | |
| model_used | TEXT | yes | |
| created_at / updated_at | TIMESTAMPTZ | no | `NOW()` |
| deleted_at | TIMESTAMPTZ | yes | |

- FK: `conversation_id` → `conversations(id)` ON DELETE CASCADE (00001_initial_schema.sql:118)
- Check: `role IN ('user','assistant','system')` (00001_initial_schema.sql:127)
- Indexes: `conversation_id`; partial `(conversation_id, created_at ASC)` where not deleted (list order); partial GIN on `cards` where not NULL (00001_initial_schema.sql:130-132)

#### `unified_titles` (00001_initial_schema.sql:134-151)
| Column | Type | Null | Default |
|---|---|---|---|
| id | UUID PK | no | `gen_random_uuid()` |
| canonical_name | TEXT | no | |
| title_type | TEXT | no | |
| year | INT | yes | |
| poster_url | TEXT | yes | |
| synopsis | TEXT | yes | |
| genres | TEXT[] | yes | |
| themes | TEXT[] | yes | |
| created_at / updated_at | TIMESTAMPTZ | no | `NOW()` |

- Check: `title_type IN ('anime','movie','series')` — Milo's canonical type vocabulary (00001_initial_schema.sql:145)
- Indexes: `canonical_name`, `title_type`, GIN `genres`, and a GIN expression index `to_tsvector('english', canonical_name)` for FTS (00001_initial_schema.sql:148-151)

#### `title_provider_ids` (00001_initial_schema.sql:153-172)
| Column | Type | Null | Default |
|---|---|---|---|
| id | UUID PK | no | `gen_random_uuid()` |
| unified_title_id | UUID, FK → unified_titles | no | — |
| provider | TEXT | no | |
| provider_id | TEXT | no | |
| title_type | TEXT | no | |
| provider_url | TEXT | yes | |
| provider_title | TEXT | yes | |
| confidence | REAL | no | `1.0` |
| source | TEXT | no | `'api'` |
| created_at | TIMESTAMPTZ | no | `NOW()` |

- FK: `unified_title_id` → `unified_titles(id)` ON DELETE CASCADE (00001_initial_schema.sql:155)
- Unique: `(provider, provider_id, title_type)` — provider identity is type-aware so TMDb movie/TV IDs never collide (00001_initial_schema.sql:164)
- Checks: `provider IN ('anilist','tmdb','trakt','mal','imdb','tvdb')`; `confidence BETWEEN 0.0 AND 1.0`; `source IN ('api','user','fuzzy_match','manual')`; `title_type IN ('anime','movie','series')` (00001_initial_schema.sql:165-168)
- Indexes: `unified_title_id`; `(provider, provider_id, title_type)` lookup (00001_initial_schema.sql:171-172)

#### `watch_history` (00001_initial_schema.sql:174-200)
| Column | Type | Null | Default |
|---|---|---|---|
| id | UUID PK | no | `gen_random_uuid()` |
| user_id | UUID, FK → users | no | — |
| unified_title_id | UUID, FK → unified_titles | no | — |
| source | TEXT | no | `'manual_ui'` |
| provider_entry_id | TEXT | yes | |
| status | TEXT | no | `'unknown'` |
| progress | INT | no | `0` |
| total_episodes | INT | yes | |
| rating | INT | yes | |
| started_at / completed_at / last_watched_at | TIMESTAMPTZ | yes | |
| created_at / updated_at | TIMESTAMPTZ | no | `NOW()` |
| provider_trakt_synced_at / provider_anilist_synced_at | TIMESTAMPTZ | yes | |

- FKs: `user_id` → `users(id)` ON DELETE CASCADE; `unified_title_id` → `unified_titles(id)` **ON DELETE RESTRICT** — the one restrict FK in the schema, protecting titles that have history from deletion (00001_initial_schema.sql:176-177)
- Unique: `(user_id, unified_title_id)` — one canonical entry per user+title (00001_initial_schema.sql:191)
- Checks: `status IN ('watching','completed','on_hold','dropped','plan_to_watch','unknown')`; `progress >= 0`; `rating` NULL or `0..100`; `source IN ('manual_chat','manual_ui','import_trakt','import_anilist','import_mal')` (00001_initial_schema.sql:192-195)
- Indexes: `user_id`; `unified_title_id`; `(user_id, status)` (00001_initial_schema.sql:198-200)

#### `taste_quiz_responses` (00001_initial_schema.sql:224-233)
| Column | Type | Null | Default |
|---|---|---|---|
| id | UUID PK | no | `gen_random_uuid()` |
| user_id | UUID, FK → users | no | — |
| question_id | TEXT | no | |
| answer_value | TEXT | no | |
| created_at | TIMESTAMPTZ | no | `NOW()` |

- FK: `user_id` → `users(id)` ON DELETE CASCADE (00001_initial_schema.sql:226)
- Unique: `(user_id, question_id)` (00001_initial_schema.sql:230)
- Raw onboarding-answer capture; runtime taste memory lives in `memory_facts` (docs/SCHEMA.md:330-331). Index: `user_id` (00001_initial_schema.sql:233)

#### `title_metadata_cache` (00001_initial_schema.sql:235-254)
| Column | Type | Null | Default |
|---|---|---|---|
| id | UUID PK | no | `gen_random_uuid()` |
| provider | TEXT | no | |
| provider_id | TEXT | no | |
| title_type | TEXT | no | |
| payload | JSONB | no | |
| status | TEXT | no | `'unknown'` |
| next_airing_at | TIMESTAMPTZ | yes | |
| fetched_at | TIMESTAMPTZ | no | `NOW()` |
| created_at / updated_at | TIMESTAMPTZ | no | `NOW()` |

- Unique: `(provider, provider_id, title_type)` (00001_initial_schema.sql:246)
- Checks: `provider IN ('tmdb','anilist')`; `title_type IN ('movie','tv','anime')` — note `tv`, the provider-native vocabulary, deliberately different from unified `series` (docs/SCHEMA.md:95-98); `status IN ('released','completed','airing','upcoming','cancelled','hiatus','unknown')` (00001_initial_schema.sql:247-249)
- Indexes: lookup triple; partial on `status IN ('airing','upcoming')`; partial on `next_airing_at` (00001_initial_schema.sql:252-254)

### 4.3 User features domain

#### `feedback` (00001_initial_schema.sql:260-273)
| Column | Type | Null | Default |
|---|---|---|---|
| id | UUID PK | no | `gen_random_uuid()` |
| user_id | UUID, FK → users | no | — |
| message_id | UUID, FK → messages | yes | |
| unified_title_id | UUID, FK → unified_titles | yes | |
| feedback_type | TEXT | no | |
| comment | TEXT | yes | |
| created_at | TIMESTAMPTZ | no | `NOW()` |

- FKs: `message_id` → `messages(id)` ON DELETE SET NULL; `unified_title_id` → `unified_titles(id)` ON DELETE SET NULL (00001_initial_schema.sql:262-264)
- Checks: `feedback_type IN ('thumbs_up','thumbs_down','helpful','not_helpful','wrong','offensive')`; at least one of `message_id`/`unified_title_id` must be set (00001_initial_schema.sql:268-269)
- Indexes: `user_id`; partial `message_id` (00001_initial_schema.sql:272-273)

#### `blocked_titles` (00001_initial_schema.sql:275-284)
| Column | Type | Null | Default |
|---|---|---|---|
| id | UUID PK | no | `gen_random_uuid()` |
| user_id | UUID, FK → users | no | — |
| unified_title_id | UUID, FK → unified_titles | no | — |
| reason | TEXT | yes | |
| created_at | TIMESTAMPTZ | no | `NOW()` |

- FKs: both CASCADE (00001_initial_schema.sql:277-278); deleting a title removes the block.
- Unique: `(user_id, unified_title_id)` (00001_initial_schema.sql:281). Index: `user_id` (00001_initial_schema.sql:284)

#### `watchlist` (00001_initial_schema.sql:286-302)
| Column | Type | Null | Default |
|---|---|---|---|
| id | UUID PK | no | `gen_random_uuid()` |
| user_id | UUID, FK → users | no | — |
| unified_title_id | UUID, FK → unified_titles | no | — |
| priority | INT | no | `0` |
| notes | TEXT | yes | |
| source | TEXT | no | `'manual'` |
| source_message_id | UUID, FK → messages | yes | |
| added_at | TIMESTAMPTZ | no | `NOW()` |
| created_at / updated_at | TIMESTAMPTZ | no | `NOW()` |

- FKs: `user_id`/`unified_title_id` CASCADE; `source_message_id` → `messages(id)` ON DELETE SET NULL (00001_initial_schema.sql:288-289, 293)
- Unique: `(user_id, unified_title_id)`; Check: `source IN ('manual','recommendation','import')` (00001_initial_schema.sql:297-298)
- Indexes: `user_id`; `(user_id, priority DESC, added_at ASC)` for the queue-order read (00001_initial_schema.sql:301-302)

#### `notification_preferences` (00001_initial_schema.sql:304-320)
| Column | Type | Null | Default |
|---|---|---|---|
| id | UUID PK | no | `gen_random_uuid()` |
| user_id | UUID, FK → users | no | — |
| push_enabled | BOOLEAN | no | `TRUE` |
| push_new_recommendations | BOOLEAN | no | `TRUE` |
| push_provider_sync | BOOLEAN | no | `FALSE` |
| email_enabled | BOOLEAN | no | `FALSE` |
| email_digest_frequency | TEXT | no | `'never'` |
| quiet_hours_start / quiet_hours_end | INT | yes | |
| created_at / updated_at | TIMESTAMPTZ | no | `NOW()` |

- FK: `user_id` → `users(id)` ON DELETE CASCADE (00001_initial_schema.sql:306)
- Unique: `(user_id)`; Check: `email_digest_frequency IN ('never','daily','weekly','monthly')` (00001_initial_schema.sql:316-317)
- Gotcha: a second, redundant `CREATE UNIQUE INDEX` on `user_id` duplicates the unique constraint (00001_initial_schema.sql:320) — see [Gotchas](#7-gotchas--design-decisions).

#### `discover_actions` (00002_discover_actions.sql:5-23)
| Column | Type | Null | Default |
|---|---|---|---|
| id | UUID PK | no | `gen_random_uuid()` |
| user_id | UUID, FK → users | no | — |
| unified_title_id | UUID, FK → unified_titles | no | — |
| action_type | TEXT | no | |
| feed_id | TEXT | no | |
| section_id | TEXT | no | |
| expires_at | TIMESTAMPTZ | yes | |
| created_at | TIMESTAMPTZ | no | `NOW()` |

- FKs: both CASCADE (00002_discover_actions.sql:7-8)
- Check: `action_type IN ('add_to_watchlist','mark_watched','hide','block_title','more_like_this','less_like_this')` (00002_discover_actions.sql:14-16)
- Indexes: `(user_id, created_at DESC)`, `(user_id, action_type, created_at DESC)`, `(user_id, unified_title_id, created_at DESC)`, partial `(user_id, expires_at DESC) WHERE action_type = 'hide'` (00002_discover_actions.sql:19-23)

### 4.4 Memory & agent domain

#### `provider_api_cache` (00003_provider_api_cache.sql:5-22)
| Column | Type | Null | Default |
|---|---|---|---|
| id | UUID PK | no | `gen_random_uuid()` |
| provider | TEXT | no | |
| operation | TEXT | no | |
| request_hash | TEXT | no | |
| request | JSONB | no | |
| response | JSONB | no | |
| status_code | INT | yes | |
| fetched_at | TIMESTAMPTZ | no | `NOW()` |
| expires_at | TIMESTAMPTZ | no | |
| stale_until | TIMESTAMPTZ | yes | |
| created_at / updated_at | TIMESTAMPTZ | no | `NOW()` |

- Unique: `(provider, operation, request_hash)`; Check: `provider IN ('tmdb','anilist')` (00003_provider_api_cache.sql:18-19)
- `expires_at` = hard expiry, `stale_until` = serve-stale window for stale-while-revalidate. Request JSON must not contain secrets (docs/SCHEMA.md:356-357).
- Index: `expires_at` for cleanup (00003_provider_api_cache.sql:22)

#### `memory_facts` (00004_memory_foundation.sql:29-60)
| Column | Type | Null | Default |
|---|---|---|---|
| id | UUID PK | no | `gen_random_uuid()` |
| user_id | UUID, FK → users | no | — |
| category | TEXT | no | |
| typed_key | TEXT | yes | |
| normalized_value | TEXT | yes | |
| subject / predicate / object | TEXT | yes | |
| details_json | JSONB | no | `'{}'` |
| sensitivity | memory_sensitivity | no | `'normal'` |
| source_type | memory_source_type | no | — |
| source_ids | JSONB | no | `'[]'` |
| confidence | REAL | no | `1.0` |
| importance | REAL | no | `0.5` |
| first_observed_at / last_reinforced_at | TIMESTAMPTZ | no | `NOW()` |
| evidence_quote | TEXT | yes | |
| created_at / updated_at | TIMESTAMPTZ | no | `NOW()` |

- FK: `user_id` → `users(id)` ON DELETE CASCADE (00004_memory_foundation.sql:31)
- Checks: `confidence BETWEEN 0.0 AND 1.0`; `importance BETWEEN 0.0 AND 1.0` (00004_memory_foundation.sql:49-50)
- Unique: partial `(user_id, category, typed_key, normalized_value) WHERE typed_key IS NOT NULL AND normalized_value IS NOT NULL` — the upsert conflict target; untyped (triple-form) facts can duplicate (00004_memory_foundation.sql:53-55)
- Indexes: `(user_id, sensitivity, last_reinforced_at DESC)`; `(user_id, category)`; GIN `details_json` (00004_memory_foundation.sql:57-60)

#### `memory_summaries` (00004_memory_foundation.sql:62-79)
| Column | Type | Null | Default |
|---|---|---|---|
| id | UUID PK | no | `gen_random_uuid()` |
| user_id | UUID, FK → users | no | — |
| summary_type | memory_summary_type | no | |
| summary_text | TEXT | no | |
| fact_ids | JSONB | no | `'[]'` |
| version | INT | no | `1` |
| quality_score | REAL | no | `0.0` |
| generated_at | TIMESTAMPTZ | no | `NOW()` |
| refresh_scheduled_at / refreshed_at | TIMESTAMPTZ | yes | |
| created_at / updated_at | TIMESTAMPTZ | no | `NOW()` |

- FK: `user_id` → `users(id)` ON DELETE CASCADE (00004_memory_foundation.sql:64)
- Unique: `(user_id, summary_type)`; Check: `quality_score BETWEEN 0.0 AND 1.0` (00004_memory_foundation.sql:75-76)
- Summary types: `global_taste`, `anime_taste`, `western_taste`, `avoidances`, `current_context` (00004_memory_foundation.sql:9-15). Index: `(user_id, summary_type)` (00004_memory_foundation.sql:79)

#### `memory_embeddings` (00004_memory_foundation.sql:81-103)
| Column | Type | Null | Default |
|---|---|---|---|
| id | UUID PK | no | `gen_random_uuid()` |
| user_id | UUID, FK → users | no | — |
| memory_fact_id | UUID, FK → memory_facts | yes | |
| memory_summary_id | UUID, FK → memory_summaries | yes | |
| provider | TEXT | no | |
| model | TEXT | no | |
| dims | INT | no | `1536` |
| embedding | vector(1536) | no | |
| content_hash | TEXT | no | |
| source_text_hash | TEXT | yes | |
| created_at / updated_at | TIMESTAMPTZ | no | `NOW()` |

- FKs: `memory_fact_id` → `memory_facts(id)` ON DELETE CASCADE; `memory_summary_id` → `memory_summaries(id)` ON DELETE CASCADE; both nullable but **exactly one** must be set (00004_memory_foundation.sql:84-85, 94-96)
- Checks: `dims = 1536`; unique `(user_id, content_hash)` (00004_memory_foundation.sql:97-98)
- Indexes: `(user_id, memory_fact_id)`; `(user_id, memory_summary_id)`; `(user_id, provider, model)` — the filter columns of the cosine search (00004_memory_foundation.sql:101-103). No ANN index yet (see [Gotchas](#7-gotchas--design-decisions)).

#### `memory_events` (00004_memory_foundation.sql:105-123, 151-153)
| Column | Type | Null | Default |
|---|---|---|---|
| id | UUID PK | no | `gen_random_uuid()` |
| user_id | UUID, FK → users | no | — |
| memory_fact_id | UUID, FK → memory_facts | yes | |
| memory_summary_id | UUID, FK → memory_summaries | yes | |
| session_state_id | UUID, FK → chat_session_states | yes | |
| event_type | memory_event_type | no | |
| source_type | memory_source_type | no | |
| source_ids | JSONB | no | `'[]'` |
| actor | TEXT | no | |
| confidence | REAL | yes | |
| payload_json | JSONB | no | `'{}'` |
| created_at | TIMESTAMPTZ | no | `NOW()` |

- FKs: `memory_fact_id`/`memory_summary_id`/`session_state_id` all ON DELETE SET NULL — events survive their subjects (00004_memory_foundation.sql:108-110, 151-153)
- Event types: `create`, `update`, `reinforce`, `propose`, `confirm`, `delete`, `reindex`, `summarize`, `compact_session` (00004_memory_foundation.sql:16-26)
- Check: `confidence` NULL or `0..1` (00004_memory_foundation.sql:118)
- Indexes: `(user_id, created_at DESC)`, `(memory_fact_id, created_at DESC)`, `(memory_summary_id, created_at DESC)` (00004_memory_foundation.sql:121-123)

#### `chat_session_states` (00004_memory_foundation.sql:125-149)
| Column | Type | Null | Default |
|---|---|---|---|
| id | UUID PK | no | `gen_random_uuid()` |
| user_id | UUID, FK → users | no | — |
| conversation_id | UUID, FK → conversations | no | — |
| current_intent | TEXT | yes | |
| active_constraints_json | JSONB | no | `'[]'` |
| source_handoff_json | JSONB | no | `'{}'` |
| recent_title_decision_ids | JSONB | no | `'[]'` |
| pending_confirm_actions_json | JSONB | no | `'[]'` |
| unresolved_user_questions_json | JSONB | no | `'[]'` |
| current_mood_context_json | JSONB | no | `'{}'` |
| tool_result_refs_json | JSONB | no | `'[]'` |
| candidate_pool_refs_json | JSONB | no | `'[]'` |
| last_response_summary | TEXT | yes | |
| raw_turn_window_json | JSONB | no | `'[]'` |
| compaction_metadata_json | JSONB | no | `'{}'` |
| prompt_budget_pct | REAL | no | `0.0` |
| last_compacted_at | TIMESTAMPTZ | yes | |
| created_at / updated_at | TIMESTAMPTZ | no | `NOW()` |

- FKs: `user_id` → users CASCADE; `conversation_id` → conversations CASCADE (00004_memory_foundation.sql:127-128)
- Unique: `(user_id, conversation_id)`; Check: `prompt_budget_pct BETWEEN 0.0 AND 1.0` (00004_memory_foundation.sql:145-146)
- The JSONB bags are the chat runtime's short-term continuity: handoff from Discover/Title/Library, pending confirm actions, unresolved questions, turn window, compaction state. Index: `(user_id, conversation_id)` (00004_memory_foundation.sql:149)

#### `memory_proposals` (00004_memory_foundation.sql:155-168)
| Column | Type | Null | Default |
|---|---|---|---|
| id | UUID PK | no | `gen_random_uuid()` |
| user_id | UUID, FK → users | no | — |
| proposed_fact_json | JSONB | no | |
| reasoning_json | JSONB | no | `'{}'` |
| evidence_message_ids | JSONB | no | `'[]'` |
| status | memory_proposal_status | no | `'pending'` |
| created_at | TIMESTAMPTZ | no | `NOW()` |
| expires_at | TIMESTAMPTZ | yes | |
| resolved_at | TIMESTAMPTZ | yes | |

- FK: `user_id` → `users(id)` ON DELETE CASCADE (00004_memory_foundation.sql:157)
- Statuses: `pending`, `confirmed`, `dismissed`, `expired` (00004_memory_foundation.sql:27)
- Inferred memories are proposal-first: written here, confirmed before becoming `memory_facts` rows (docs/MEMORY_AND_RETRIEVAL.md).
- Indexes: `(user_id, status, created_at DESC)`; `expires_at` (00004_memory_foundation.sql:167-168)

#### `chat_pending_actions` (00006_chat_pending_actions.sql:5-22)
| Column | Type | Null | Default |
|---|---|---|---|
| id | UUID PK | no | `gen_random_uuid()` |
| user_id | UUID, FK → users | no | — |
| conversation_id | UUID, FK → conversations | yes | |
| kind | TEXT | no | |
| title_id | UUID, FK → unified_titles | yes | |
| payload | JSONB | no | `'{}'` |
| status | TEXT | no | `'pending'` |
| created_at / updated_at | TIMESTAMPTZ | no | `NOW()` |
| resolved_at | TIMESTAMPTZ | yes | |

- FKs: `user_id` → users CASCADE; `conversation_id` → conversations ON DELETE SET NULL; `title_id` → unified_titles ON DELETE SET NULL (00006_chat_pending_actions.sql:7-9)
- Check: `status IN ('pending','confirmed','canceled','expired','failed')` (00006_chat_pending_actions.sql:16-18)
- Indexes: `(user_id, status)`; `(id, user_id)` (00006_chat_pending_actions.sql:21-22)

### 4.5 Dropped

`user_preferences` (00001_initial_schema.sql:202-222) — legacy structured taste memory (10 `preference_type` values, unique `(user_id, preference_type, value)`), hard-dropped by 00005 (00005_drop_user_preferences.sql:5). Superseded by `memory_facts` (docs/SCHEMA.md:292-296). Its columns and constraints are gone; no queries reference it.

### 4.6 Extensions, enums, triggers

- **pgcrypto** — `gen_random_uuid()` for every PK (00001_initial_schema.sql:5)
- **vector (pgvector)** — `memory_embeddings.embedding vector(1536)` (00004_memory_foundation.sql:5, 89)
- **ENUM types** (all from 00004, all in the `memory_` namespace): `memory_sensitivity` (normal/private/sensitive), `memory_source_type` (explicit/correction/inferred/import/system), `memory_summary_type` (5 taste types), `memory_event_type` (9 event types), `memory_proposal_status` (pending/confirmed/dismissed/expired) (00004_memory_foundation.sql:7-27)
- **Triggers**: none anywhere.

## 5. Queries

17 sqlc input files in `internal/adapters/postgres/queries/`. Each `-- name: X :one|:many|:exec` comment becomes a generated `Queries` method named `X`. Files below list their generated functions (names + signatures verified against the `*.sql.go` output; `arg XxxParams` means the method takes a generated params struct; `:many` returns slices).

### `blocked_titles.sql` (20 lines) → table: `blocked_titles`
Operations: single-row get by (user, title), list newest-first, upsert with `ON CONFLICT (user_id, unified_title_id)` keeping existing reason when new one is NULL (blocked_titles.sql:18-20).
| Generated function | Signature | Notes |
|---|---|---|
| GetBlockedTitle | `(ctx, arg GetBlockedTitleParams) (BlockedTitle, error)` | user_id + unified_title_id |
| ListBlockedTitles | `(ctx, userID pgtype.UUID) ([]BlockedTitle, error)` | ordered `created_at DESC` |
| UpsertBlockedTitle | `(ctx, arg UpsertBlockedTitleParams) (BlockedTitle, error)` | conflict → `reason = COALESCE(EXCLUDED.reason, ...)` |

### `chat_pending_actions.sql` (30 lines) → table: `chat_pending_actions`
Operations: insert pending action, get by id scoped to user, status transition **only from `pending`** — resolved_at auto-set to NOW() on non-pending targets, reset to NULL if set back to pending (chat_pending_actions.sql:20-30).
| Generated function | Signature | Notes |
|---|---|---|
| CreateChatPendingAction | `(ctx, arg CreateChatPendingActionParams) (ChatPendingAction, error)` | 6 columns |
| GetChatPendingActionByIDAndUser | `(ctx, arg GetChatPendingActionByIDAndUserParams) (ChatPendingAction, error)` | `LIMIT 1` |
| UpdateChatPendingActionStatus | `(ctx, arg UpdateChatPendingActionStatusParams) (ChatPendingAction, error)` | guarded `AND status = 'pending'` |

### `chat.sql` (42 lines) → tables: `conversations`, `messages`
Operations: primary-conversation lookup (oldest active), conversation creation with caller-supplied id, message insert that also touches the conversation's `updated_at` via CTE, paginated message listing joined to the conversation for ownership (chat.sql:33-42).
| Generated function | Signature | Notes |
|---|---|---|
| GetPrimaryConversationByUser | `(ctx, userID pgtype.UUID) (Conversation, error)` | oldest by `created_at, id` |
| CreateConversation | `(ctx, arg CreateConversationParams) (Conversation, error)` | id + user_id only |
| CreateMessage | `(ctx, arg CreateMessageParams) (CreateMessageRow, error)` | CTE; side effect: bumps conversation `updated_at` (chat.sql:26-30) |
| ListMessages | `(ctx, arg ListMessagesParams) ([]Message, error)` | `LIMIT $3 OFFSET $4`, ascending |

`CreateMessageRow` is the full message row (all 10 columns) from the `inserted` CTE (chat.sql.go:67-78).

### `discover_actions.sql` (30 lines) → table: `discover_actions`
Operations: insert action; recent-actions lists (all / by title) with pagination; active hides — `action_type = 'hide'` and (`expires_at` NULL or future) (discover_actions.sql:25-30).
| Generated function | Signature | Notes |
|---|---|---|
| CreateDiscoverAction | `(ctx, arg CreateDiscoverActionParams) (DiscoverAction, error)` | 6 columns |
| ListRecentDiscoverActions | `(ctx, arg ListRecentDiscoverActionsParams) ([]DiscoverAction, error)` | `LIMIT $2 OFFSET $3` |
| ListRecentDiscoverActionsByTitle | `(ctx, arg ListRecentDiscoverActionsByTitleParams) ([]DiscoverAction, error)` | `LIMIT $3 OFFSET $4` |
| ListActiveHiddenDiscoverActions | `(ctx, userID pgtype.UUID) ([]DiscoverAction, error)` | unexpired hides, newest first |

### `memory.sql` (289 lines) → tables: `memory_facts`, `memory_summaries`, `memory_embeddings`, `memory_events`, `chat_session_states`, `memory_proposals`, `conversations`
Operations: the full memory CRUD set. `UpsertMemoryFact` upserts on the partial unique index `(user_id, category, typed_key, normalized_value)`, keeping earliest `first_observed_at` and latest `last_reinforced_at` (memory.sql:22-23, 34-35). `SearchMemoryEmbeddings` is a cosine search (`embedding <=> $5`) filtered by user/provider/model/dims, returning a `distance` column cast to `double precision` (memory.sql:148-166). `UpsertChatSessionState` replaces all JSONB bags on conflict (memory.sql:199-237). `EnsureConversation` inserts a conversation idempotently — `ON CONFLICT (id) DO NOTHING` — the one `:exec` in the file (memory.sql:282-289).
| Generated function | Signature | Notes |
|---|---|---|
| UpsertMemoryFact | `(ctx, arg UpsertMemoryFactParams) (MemoryFact, error)` | 16 params; conflict on the partial unique index (memory.sql:22-23) |
| GetMemoryFact | `(ctx, arg GetMemoryFactParams) (MemoryFact, error)` | id + user |
| ListMemoryFactsForUser | `(ctx, userID pgtype.UUID) ([]MemoryFact, error)` | by `last_reinforced_at DESC, created_at DESC` |
| SearchMemoryFactsByCategory | `(ctx, arg SearchMemoryFactsByCategoryParams) ([]MemoryFact, error)` | user + category |
| UpdateMemoryFact | `(ctx, arg UpdateMemoryFactParams) (MemoryFact, error)` | full overwrite, `updated_at = NOW()` |
| DeleteMemoryFact | `(ctx, arg DeleteMemoryFactParams) (MemoryFact, error)` | `:one` — returns the deleted row |
| UpsertMemorySummary | `(ctx, arg UpsertMemorySummaryParams) (MemorySummary, error)` | conflict on `(user_id, summary_type)` |
| ListMemorySummaries | `(ctx, userID pgtype.UUID) ([]MemorySummary, error)` | ordered by summary_type |
| GetMemorySummary | `(ctx, arg GetMemorySummaryParams) (MemorySummary, error)` | id + user |
| UpsertMemoryEmbedding | `(ctx, arg UpsertMemoryEmbeddingParams) (MemoryEmbedding, error)` | conflict on `(user_id, content_hash)`; embedding is `pgvector.Vector` |
| SearchMemoryEmbeddings | `(ctx, arg SearchMemoryEmbeddingsParams) ([]SearchMemoryEmbeddingsRow, error)` | cosine `<=>`; row has `Distance float64` (memory.sql.go:582-593) |
| DeleteMemoryEmbeddingsForFact | `(ctx, arg DeleteMemoryEmbeddingsForFactParams) error` | |
| DeleteMemoryEmbeddingsForSummary | `(ctx, arg DeleteMemoryEmbeddingsForSummaryParams) error` | |
| CreateMemoryEvent | `(ctx, arg CreateMemoryEventParams) (MemoryEvent, error)` | 10 params |
| ListMemoryEventsForUser | `(ctx, userID pgtype.UUID) ([]MemoryEvent, error)` | `created_at DESC` |
| UpsertChatSessionState | `(ctx, arg UpsertChatSessionStateParams) (ChatSessionState, error)` | 16 params, full-bag replace |
| GetChatSessionState | `(ctx, arg GetChatSessionStateParams) (ChatSessionState, error)` | user + conversation |
| DeleteChatSessionState | `(ctx, arg DeleteChatSessionStateParams) (ChatSessionState, error)` | `:one`, returns deleted row |
| CreateMemoryProposal | `(ctx, arg CreateMemoryProposalParams) (MemoryProposal, error)` | 7 params |
| GetMemoryProposal | `(ctx, arg GetMemoryProposalParams) (MemoryProposal, error)` | id + user |
| ListPendingMemoryProposals | `(ctx, userID pgtype.UUID) ([]MemoryProposal, error)` | oldest pending first |
| UpdateMemoryProposalStatus | `(ctx, arg UpdateMemoryProposalStatusParams) (MemoryProposal, error)` | status + resolved_at |
| EnsureConversation | `(ctx, arg EnsureConversationParams) error` | idempotent insert |

### `metadata_cache.sql` (31 lines) → table: `title_metadata_cache`
Operations: point read by provider triple; upsert that refreshes `fetched_at`/`updated_at`; stale-airing sweep with three distinct staleness rules — past `next_airing_at`, or `airing` without one older than 24h, or `upcoming` without one older than 7 days (metadata_cache.sql:20-27); delete.
| Generated function | Signature | Notes |
|---|---|---|
| GetCachedMetadata | `(ctx, arg GetCachedMetadataParams) (TitleMetadataCache, error)` | provider + provider_id + title_type |
| UpsertCachedMetadata | `(ctx, arg UpsertCachedMetadataParams) (TitleMetadataCache, error)` | conflict → refresh payload/status/next_airing |
| GetStaleAiringMetadata | `(ctx, limit int32) ([]TitleMetadataCache, error)` | feeds the metadata refresher (internal/metadata/refresher.go) |
| DeleteCachedMetadata | `(ctx, arg DeleteCachedMetadataParams) error` | |

### `oauth_states.sql` (18 lines) → table: `oauth_states`
Operations: create with PKCE verifier; get by state; delete by id; atomic consume `GetAndDeleteOAuthState` (DELETE ... RETURNING, one-use states); expiry sweep.
| Generated function | Signature | Notes |
|---|---|---|
| CreateOAuthState | `(ctx, arg CreateOAuthStateParams) (OauthState, error)` | 6 params |
| GetOAuthStateByState | `(ctx, state string) (OauthState, error)` | |
| DeleteOAuthState | `(ctx, id pgtype.UUID) error` | |
| GetAndDeleteOAuthState | `(ctx, arg GetAndDeleteOAuthStateParams) (OauthState, error)` | atomic consume — no replay (oauth_states.sql:13-15) |
| CleanupExpiredOAuthStates | `(ctx) error` | `expires_at < NOW()` |

### `provider_api_cache.sql` (44 lines) → table: `provider_api_cache`
Operations: fresh-read (unexpired), stale-read (within `stale_until` for stale-while-revalidate), upsert with full-field replace, sweep of rows past both expiry and stale window.
| Generated function | Signature | Notes |
|---|---|---|
| GetFreshProviderAPICache | `(ctx, arg GetFreshProviderAPICacheParams) (ProviderApiCache, error)` | `expires_at > NOW()`, `LIMIT 1` |
| GetStaleProviderAPICache | `(ctx, arg GetStaleProviderAPICacheParams) (ProviderApiCache, error)` | `stale_until > NOW()` |
| UpsertProviderAPICache | `(ctx, arg UpsertProviderAPICacheParams) (ProviderApiCache, error)` | conflict → replace everything, bump `fetched_at` |
| DeleteExpiredProviderAPICache | `(ctx) error` | only when stale window also passed |

### `provider_tokens.sql` (36 lines) → table: `provider_tokens`
Operations: upsert by `(user_id, provider)` replacing all token fields; get one; list user's providers; delete; partial update of access/refresh token fields only (used on silent refresh, keeps `provider_user_id`/`scopes` intact) (provider_tokens.sql:31-36).
| Generated function | Signature | Notes |
|---|---|---|
| UpsertProviderToken | `(ctx, arg UpsertProviderTokenParams) (ProviderToken, error)` | 9 params, full replace |
| GetProviderToken | `(ctx, arg GetProviderTokenParams) (ProviderToken, error)` | user + provider |
| GetUserProviders | `(ctx, userID pgtype.UUID) ([]ProviderToken, error)` | |
| DeleteProviderToken | `(ctx, arg DeleteProviderTokenParams) error` | user + provider |
| UpdateProviderTokens | `(ctx, arg UpdateProviderTokensParams) error` | token fields + nonce + expiry only |

### `refresh_tokens.sql` (37 lines) → table: `refresh_tokens`
Operations: create (always `revoked = false`); lookup by hash; active tokens per session; latest token in family (rotation chain); four revoke variants (single, family, session, all-user via session revoke); expired cleanup with a **7-day grace period**; and the unusual `GetAllActiveRefreshTokens` — up to 10,000 non-expired tokens scanned in Go for bcrypt matching and reuse detection (refresh_tokens.sql:33-37).
| Generated function | Signature | Notes |
|---|---|---|
| CreateRefreshToken | `(ctx, arg CreateRefreshTokenParams) (RefreshToken, error)` | generation + hash supplied |
| GetRefreshTokenByHash | `(ctx, tokenHash string) (RefreshToken, error)` | |
| GetActiveRefreshTokensBySession | `(ctx, sessionID pgtype.UUID) ([]RefreshToken, error)` | unrevoked + unexpired |
| GetLatestTokenInFamily | `(ctx, familyID pgtype.UUID) (RefreshToken, error)` | `generation DESC LIMIT 1` |
| RevokeRefreshToken | `(ctx, id pgtype.UUID) error` | soft revoke (flag) |
| RevokeTokenFamily | `(ctx, familyID pgtype.UUID) error` | reuse detection hammer |
| RevokeSessionTokens | `(ctx, sessionID pgtype.UUID) error` | |
| CleanupExpiredTokens | `(ctx) error` | keeps rows 7 days past expiry for forensics (refresh_tokens.sql:28-29) |
| GetAllActiveRefreshTokens | `(ctx) ([]RefreshToken, error)` | non-expired only, `LIMIT 10000` (refresh_tokens.sql:31-37) |

### `sessions.sql` (35 lines) → table: `sessions`
Operations: create with device metadata; get; active-get; touch `last_used_at` + refresh `ip_address`; revoke one / revoke all for user; list active (max 10, by recency); count active; oldest-active (for session cap eviction).
| Generated function | Signature | Notes |
|---|---|---|
| CreateSession | `(ctx, arg CreateSessionParams) (Session, error)` | device fields; `last_used_at = NOW()` |
| GetSession | `(ctx, id pgtype.UUID) (Session, error)` | includes revoked |
| GetActiveSession | `(ctx, id pgtype.UUID) (Session, error)` | `revoked_at IS NULL` |
| UpdateSessionLastUsed | `(ctx, arg UpdateSessionLastUsedParams) error` | `last_used_at = NOW()`, ip = $2 |
| RevokeSession | `(ctx, id pgtype.UUID) error` | `revoked_at = NOW()` |
| RevokeAllUserSessions | `(ctx, userID pgtype.UUID) error` | only unrevoked |
| GetActiveSessions | `(ctx, userID pgtype.UUID) ([]Session, error)` | `LIMIT 10`, `last_used_at DESC` |
| CountActiveSessions | `(ctx, userID pgtype.UUID) (int64, error)` | |
| GetOldestActiveSession | `(ctx, userID pgtype.UUID) (Session, error)` | eviction candidate for the session cap (auth/service.go:61-78) |

### `taste_quiz.sql` (18 lines) → table: `taste_quiz_responses`
Operations: upsert answer (conflict → new value + bumped `created_at`), list all by user, single answer, wipe-all.
| Generated function | Signature | Notes |
|---|---|---|
| UpsertTasteQuizResponse | `(ctx, arg UpsertTasteQuizResponseParams) error` | `:exec`; no RETURNING |
| GetTasteQuizResponses | `(ctx, userID pgtype.UUID) ([]TasteQuizResponse, error)` | `created_at ASC` |
| GetTasteQuizResponse | `(ctx, arg GetTasteQuizResponseParams) (TasteQuizResponse, error)` | user + question |
| DeleteTasteQuizResponses | `(ctx, userID pgtype.UUID) error` | full wipe |

### `title_provider_ids.sql` (40 lines) → tables: `title_provider_ids`, `unified_titles`
Operations: create mapping; list mappings for a title; reverse lookup — unified title by provider id+type (the type-aware join); list all unified titles for a provider id (any type); delete by provider triple; upsert that **repoints** `unified_title_id` on conflict (title_provider_ids.sql:34-40).
| Generated function | Signature | Notes |
|---|---|---|
| CreateTitleProviderID | `(ctx, arg CreateTitleProviderIDParams) (TitleProviderID, error)` | 8 params |
| GetTitleProviderIDs | `(ctx, unifiedTitleID pgtype.UUID) ([]TitleProviderID, error)` | |
| GetUnifiedTitleByProviderIDAndType | `(ctx, arg GetUnifiedTitleByProviderIDAndTypeParams) (UnifiedTitle, error)` | inner join to unified_titles |
| ListUnifiedTitlesByProviderID | `(ctx, arg ListUnifiedTitlesByProviderIDParams) ([]UnifiedTitle, error)` | any title_type |
| DeleteTitleProviderID | `(ctx, arg DeleteTitleProviderIDParams) error` | provider triple |
| UpsertTitleProviderID | `(ctx, arg UpsertTitleProviderIDParams) (TitleProviderID, error)` | conflict → repoint + refresh metadata |

### `unified_titles.sql` (56 lines) → table: `unified_titles`
Operations: create; get by id; ILIKE substring search (all types / filtered by type); COALESCE-based partial update; hard delete; recent list with pagination; related-titles overlap search using `&&` array overlap on genres/themes (unified_titles.sql:47-56).
| Generated function | Signature | Notes |
|---|---|---|
| CreateUnifiedTitle | `(ctx, arg CreateUnifiedTitleParams) (UnifiedTitle, error)` | 7 params |
| GetUnifiedTitleByID | `(ctx, id pgtype.UUID) (UnifiedTitle, error)` | |
| SearchUnifiedTitles | `(ctx, arg SearchUnifiedTitlesParams) ([]UnifiedTitle, error)` | `ILIKE '%' || $1 || '%'`, newest first |
| SearchUnifiedTitlesByType | `(ctx, arg SearchUnifiedTitlesByTypeParams) ([]UnifiedTitle, error)` | + `title_type = $2` |
| UpdateUnifiedTitle | `(ctx, arg UpdateUnifiedTitleParams) (UnifiedTitle, error)` | COALESCE per field, `updated_at = NOW()` |
| DeleteUnifiedTitle | `(ctx, id pgtype.UUID) error` | hard delete (cascades to mappings/blocks/watchlist) |
| ListRecentTitles | `(ctx, arg ListRecentTitlesParams) ([]UnifiedTitle, error)` | `LIMIT $1 OFFSET $2` |
| ListRelatedTitles | `(ctx, arg ListRelatedTitlesParams) ([]UnifiedTitle, error)` | `genres && $3 OR themes && $4` |

### `users.sql` (59 lines) → table: `users`
Operations: get by id/google_id/email (all soft-delete filtered); create (base fields); Google upsert (conflict on `google_id`, refreshes email/name/picture); content-intent update; profile update; nickname update; onboarding completion; onboarding status projection.
| Generated function | Signature | Notes |
|---|---|---|
| GetUserByID | `(ctx, id pgtype.UUID) (User, error)` | `deleted_at IS NULL` |
| GetUserByGoogleID | `(ctx, googleID string) (User, error)` | filtered |
| GetUserByEmail | `(ctx, email string) (User, error)` | filtered |
| CreateUser | `(ctx, arg CreateUserParams) (User, error)` | google_id, email, name, picture_url |
| UpdateUserContentIntent | `(ctx, arg UpdateUserContentIntentParams) (User, error)` | `content_intent = $2` |
| UpdateUser | `(ctx, arg UpdateUserParams) (User, error)` | name/picture COALESCE |
| UpsertUserFromGoogle | `(ctx, arg UpsertUserFromGoogleParams) (User, error)` | conflict on google_id |
| UpdateUserNickname | `(ctx, arg UpdateUserNicknameParams) error` | `:exec` |
| CompleteOnboarding | `(ctx, arg CompleteOnboardingParams) error` | sets `onboarding_completed_at = $2` |
| GetOnboardingStatus | `(ctx, id pgtype.UUID) (GetOnboardingStatusRow, error)` | 4-column projection (users.sql.go:76-81) |

### `watch_history.sql` (75 lines) → table: `watch_history`
Operations: insert; get by (user, title) / by id; paginated lists (all / by status, `last_watched_at DESC NULLS LAST`); progress update (progress, status, last_watched_at); rating update; delete; and the heavyweight `UpsertWatchEntry` — conflict merges with `COALESCE` and `GREATEST(progress)` so a re-sync never loses progress, and keeps the earlier `started_at` (watch_history.sql:59-64); counts for (all / by status).
| Generated function | Signature | Notes |
|---|---|---|
| CreateWatchEntry | `(ctx, arg CreateWatchEntryParams) (WatchHistory, error)` | 11 params |
| GetWatchEntry | `(ctx, arg GetWatchEntryParams) (WatchHistory, error)` | user + title |
| GetWatchEntryByID | `(ctx, id pgtype.UUID) (WatchHistory, error)` | |
| ListWatchHistory | `(ctx, arg ListWatchHistoryParams) ([]WatchHistory, error)` | `LIMIT $2 OFFSET $3` |
| ListWatchHistoryByStatus | `(ctx, arg ListWatchHistoryByStatusParams) ([]WatchHistory, error)` | + status filter |
| UpdateWatchProgress | `(ctx, arg UpdateWatchProgressParams) (WatchHistory, error)` | progress/status/last_watched_at |
| UpdateWatchRating | `(ctx, arg UpdateWatchRatingParams) (WatchHistory, error)` | rating only |
| DeleteWatchEntry | `(ctx, arg DeleteWatchEntryParams) error` | user + title |
| UpsertWatchEntry | `(ctx, arg UpsertWatchEntryParams) (WatchHistory, error)` | monotonic merge (see above) |
| CountWatchHistory | `(ctx, userID pgtype.UUID) (int64, error)` | |
| CountWatchHistoryByStatus | `(ctx, arg CountWatchHistoryByStatusParams) (int64, error)` | |

### `watchlist.sql` (31 lines) → table: `watchlist`
Operations: get entry; list by priority (queue order); delete; upsert — note the conflict handler **keeps the existing priority** (`priority = watchlist.priority`) and only fills notes/source (watchlist.sql:24-30).
| Generated function | Signature | Notes |
|---|---|---|
| GetWatchlistEntry | `(ctx, arg GetWatchlistEntryParams) (Watchlist, error)` | user + title |
| ListWatchlist | `(ctx, userID pgtype.UUID) ([]Watchlist, error)` | `priority DESC, added_at ASC` |
| DeleteWatchlistEntry | `(ctx, arg DeleteWatchlistEntryParams) error` | user + title |
| UpsertWatchlistEntry | `(ctx, arg UpsertWatchlistEntryParams) (Watchlist, error)` | priority preserved on conflict |

## 6. Generated code

One pointer sentence per the contract: `*.sql.go`, `models.go`, `querier.go`, and `db.go` are generated by sqlc v1.30.0 from `internal/adapters/postgres/queries/*.sql` + the migrations — do not edit them by hand (headers say `Code generated by sqlc. DO NOT EDIT.`, e.g. models.go:1-3).

How the pieces relate:

- **`sqlc.yaml`** drives it: `engine: postgresql`, query dir `internal/adapters/postgres/queries`, schema dir `internal/adapters/postgres/migrations` (sqlc.yaml:3-5). Codegen options: package `postgres`, output `internal/adapters/postgres`, `sql_package: pgx/v5` (generated code calls pgx directly, no database/sql), `emit_json_tags: true`, `emit_prepared_queries: false` (queries are inlined string constants), `emit_interface: true` (the `Querier` interface), `emit_exact_table_names: false` (model names singularized), `emit_empty_slices: true` (`:many` returns `[]T` — empty slice, never nil) (sqlc.yaml:8-15).
- **`db.go`** defines the seam: `DBTX` interface (`Exec`/`Query`/`QueryRow`, satisfied by both `*pgxpool.Pool` and `pgx.Tx`), `New(db DBTX) *Queries` (db.go:20), and `WithTx(tx pgx.Tx) *Queries` for transactional batches (db.go:28-32).
- **`models.go`** holds 25 model structs (one per live table, e.g. `User` at models.go:533, `MemoryEmbedding` at models.go:316) plus the five memory enum types as Go string types with `Scan`/`Value` (e.g. `MemoryEventType` models.go:16-63) and their `Null*` wrappers (models.go:42-240). `embedding` maps to `pgvector.Vector` via `github.com/pgvector/pgvector-go` (models.go:13).
- **`querier.go`** declares the `Querier` interface with all 116 method signatures — services that depend on the interface instead of the concrete type can be faked in tests.
- **Per-query files** (`users.sql.go`, `memory.sql.go`, …) contain: the SQL as a `const`, `XxxParams` structs (one per method with >1 arg, named after the method), custom row structs for non-`SELECT *` queries (`CreateMessageRow` chat.sql.go:67-78, `GetOnboardingStatusRow` users.sql.go:76-81, `SearchMemoryEmbeddingsRow` memory.sql.go:582-593), and the implementations.

Generation pipeline: `sqlc generate` reads `sqlc.yaml`, parses the migrations for the catalog and the `-- name:` comments for methods, and emits the files above. Consumers get the adapter via `postgres.New(pool)`; every service in `internal/{auth,providers,entities,watchhistory,onboarding,metadata,profile,discover,chat}` imports `internal/adapters/postgres` and calls these methods.

## 7. Gotchas & design decisions

- **TEXT+CHECK vs real enums.** Everything pre-00004 uses `TEXT` + `CHECK` for vocabularies (the documented philosophy, docs/SCHEMA.md:45), but the memory foundation uses five real Postgres ENUM types (00004_memory_foundation.sql:7-27). Adding a value to a memory enum requires `ALTER TYPE ... ADD VALUE`; the TEXT checks only need a migration edit. This split is deliberate (memory types are stable, product vocabularies iterate) but undocumented at top level — see STALE_FINDINGS.md.
- **`notification_preferences` has a redundant unique index.** The table declares `CONSTRAINT uq_notification_preferences_user UNIQUE (user_id)` and then a second `CREATE UNIQUE INDEX idx_notification_preferences_user ON notification_preferences (user_id)` (00001_initial_schema.sql:316, 320). The index is a duplicate of the constraint's backing index — harmless, but pure overhead on writes.
- **`watch_history.unified_title_id` is the only RESTRICT FK.** Every other FK to `unified_titles` is CASCADE (blocked_titles 00001:277-278, watchlist 00001:288-289, discover_actions 00002:7-8) or SET NULL (feedback 00001:263). RESTRICT on watch history (00001_initial_schema.sql:177) means deleting a title with viewing history fails loudly instead of silently destroying progress data.
- **`DeleteUnifiedTitle` is a hard delete with wide blast radius.** Deleting a unified title cascades into `title_provider_ids`, `blocked_titles`, `watchlist`, `discover_actions`, `chat_pending_actions.title_id` (SET NULL) — but errors on `watch_history` (RESTRICT). There is no `deleted_at` on titles.
- **FTS index exists but search doesn't use it.** `idx_unified_titles_name_fts` (00001:151) is a `to_tsvector` GIN index, but `SearchUnifiedTitles` uses `ILIKE '%...%'` (unified_titles.sql:13), which cannot use that index. The FTS index currently serves nothing; ILIKE scans are the real search path (fine at catalog scale).
- **ANN index intentionally omitted.** `memory_embeddings` has no HNSW/IVFFlat index; `SearchMemoryEmbeddings` does an exact cosine scan over rows pre-filtered by user/provider/model/dims (memory.sql:148-166). The omission is deliberate and documented in a code comment (memory.sql:147, echoed in generated code memory.sql.go:595) — "until a safe HNSW/IVFFlat migration is validated". `ponytail:`-style deferred optimization; revisit when embedding volume makes exact scan slow.
- **`UpsertWatchEntry` is monotonic on purpose.** Conflict merge uses `GREATEST(progress, EXCLUDED.progress)`, `COALESCE` for metadata, and keeps the earlier `started_at` (watch_history.sql:59-64). Re-importing a provider snapshot can never regress progress. `UpsertWatchlistEntry` has the opposite stance: existing `priority` always wins (watchlist.sql:27).
- **Refresh-token reuse detection scans in Go.** `GetAllActiveRefreshTokens` pulls up to 10,000 non-expired tokens (refresh_tokens.sql:31-37) so the auth service can bcrypt-match and detect reuse; `RevokeTokenFamily` then kills the whole family. The 7-day cleanup grace (refresh_tokens.sql:28-29) keeps revoked rows around long enough for forensics.
- **`UpdateChatPendingActionStatus` only moves from `pending`.** The `WHERE ... AND status = 'pending'` guard (chat_pending_actions.sql:29) makes confirm/cancel idempotent-ish: a second update affects zero rows and returns `pgx.ErrNoRows`. The SQL also auto-sets `resolved_at = NOW()` for non-pending states and resets it to NULL when returning to `pending` (chat_pending_actions.sql:22-25).
- **`CreateMessage` has a hidden side effect.** The CTE updates `conversations.updated_at` (chat.sql:25-29) — conversation recency is maintained by message writes, not by callers.
- **Stale-airing sweep encodes three rules in SQL.** `GetStaleAiringMetadata` (metadata_cache.sql:20-27): `next_airing_at` in the past; or `airing` with no schedule older than 24h; or `upcoming` with no schedule older than 7 days. The refresher (internal/metadata/refresher.go) polls this. `provider_api_cache` adds a stale-while-revalidate tier: `expires_at` for hard expiry, `stale_until` for serving stale (provider_api_cache.sql:5-22).
- **OAuth states are single-use.** The callback consumes via `DELETE ... RETURNING` (`GetAndDeleteOAuthState`, oauth_states.sql:13-15) — a replayed callback finds nothing.
- **Partial upsert for typed memory facts.** `UpsertMemoryFact`'s conflict target is the partial unique index (memory.sql:22-23, 00004:53-55): only facts with both `typed_key` and `normalized_value` dedupe; free-form triple facts (subject/predicate/object) accumulate as separate rows, distinguished by `source_type`/`source_ids`.
- **Type vocabularies deliberately differ.** `unified_titles.title_type` is `anime|movie|series` (00001:145) while `title_metadata_cache.title_type` is `movie|tv|anime` (00001:248) — Milo's canonical identity vs provider-native snapshots (docs/SCHEMA.md:95-98).
- **`user_preferences` is gone but not forgotten.** Dropped by 00005 with no `Down` (00005_drop_user_preferences.sql:5); docs/SCHEMA.md still describes it as a legacy table (docs/SCHEMA.md:292-296). No query file references it.
- **`emit_empty_slices: true`** means `:many` methods never return nil slices — callers can range freely without nil checks (sqlc.yaml:15).
- **`WithTx` is the only transaction seam.** The adapter exposes `Queries.WithTx(pgx.Tx)` (db.go:28-32); service-level code (e.g. auth token rotation) composes multi-statement transactions through it. There are no stored procedures or triggers.

## 8. Dependencies

- **Postgres extensions:** pgcrypto (gen_random_uuid, 00001:5), pgvector (vector type, 00004:5)
- **External libraries:** `github.com/pressly/goose/v3` (migration runner, applied at api/cmd/main.go:436-442); `github.com/jackc/pgx/v5` + `pgtype` (driver + null/array types); `github.com/pgvector/pgvector-go` (embedding type); sqlc v1.30.0 (codegen, build-time only)
- **DB tables:** all 25 listed in [§4](#4-tables); no Redis or external API calls happen inside this layer — the cache tables (`provider_api_cache`, `title_metadata_cache`) are written by the metadata module which fronts them with Redis (docs/ARCHITECTURE.md:300)
- **Consumers:** `internal/auth`, `internal/providers`, `internal/entities`, `internal/watchhistory`, `internal/onboarding`, `internal/metadata`, `internal/profile`, `internal/discover`, `internal/chat` (all import `internal/adapters/postgres`)

Related module docs: [auth.md](./auth.md), [chat.md](./chat.md) (written in wave 4/5), [metadata.md](./metadata.md) (written in wave 4/5), [memory.md](./memory.md) (written in wave 4/5).

## 9. Tests

There are no tests inside `internal/adapters/postgres/` — sqlc-generated code is exercised indirectly through service tests that **fake the `Querier` interface** (that is exactly why `emit_interface: true` exists):

- `internal/metadata/service_test.go` — `stubQuerier` struct implementing `postgres.Querier` with per-method func fields, e.g. `getCachedMetadataFunc`/`upsertCachedMetadataFunc` (metadata/service_test.go:19-28); exercises the service logic around `GetCachedMetadata`/`UpsertCachedMetadata`/`GetStaleAiringMetadata`
- `internal/discover/service_test.go` — stub captures `CreateDiscoverActionParams`, `UpsertWatchEntryParams`, `UpsertWatchlistEntryParams`, `UpsertBlockedTitleParams` (discover/service_test.go:26-30)
- `internal/chat/service_test.go` and `internal/chat/handler_test.go` — chat service/handler behavior around `chat_pending_actions`, chat, and session-state queries
- `api/cmd/api_test.go` — route-wiring only (`chi.Walk` over the router, api/cmd/api_test.go:16-36); no DB involved

No test in the repo talks to a live Postgres; the query SQL itself is validated only by sqlc regeneration (sqlc parses the migrations as its catalog source, sqlc.yaml:5) and manual/QA testing against a running API (migrations applied by goose on startup, api/cmd/main.go:436-442).
