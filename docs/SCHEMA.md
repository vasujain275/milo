# Milo — Database Schema

**Version:** 0.2
**Status:** Implemented baseline
**Last Updated:** April 2026

---

## Source Of Truth

This document describes the schema that is actually implemented today.

Authoritative sources:

- Migration baseline: `api/internal/adapters/postgres/migrations/00001_initial_schema.sql`
- SQLC queries: `api/internal/adapters/postgres/queries/*.sql`

Milo currently uses a single fresh-install baseline migration. The older multi-step migration chain was intentionally squashed because there is no existing database history to preserve.

---

## Philosophy

PostgreSQL is Milo's source of truth for:

- users and auth/session state
- unified media identity
- local-first watch history
- onboarding answers and explicit taste memory
- provider token state
- bounded provider metadata cache

Design choices that matter in code:

- UUID primary keys everywhere
- `TIMESTAMPTZ` for all persisted timestamps
- `TEXT` + `CHECK` constraints instead of PostgreSQL enums
- JSONB only where flexibility is actually needed (`messages.cards`, metadata cache payloads)
- soft delete only where it is meaningful (`users`, `conversations`, `messages`)

---

## Schema Summary

| Domain | Tables |
|---|---|
| Auth | `users`, `sessions`, `refresh_tokens`, `provider_tokens`, `oauth_states` |
| Core | `conversations`, `messages`, `unified_titles`, `title_provider_ids`, `watch_history`, `user_preferences`, `taste_quiz_responses`, `title_metadata_cache` |
| User Features | `feedback`, `discover_actions`, `blocked_titles`, `watchlist`, `notification_preferences` |

Total tables: `18`

---

## High-Level Relationships

```text
users
├── sessions
│   └── refresh_tokens
├── provider_tokens
├── oauth_states
├── conversations
│   └── messages
├── watch_history ───────────────┐
├── user_preferences             │
├── taste_quiz_responses         │
├── feedback                     │
├── discover_actions             │
├── blocked_titles               │
├── watchlist                    │
└── notification_preferences     │
                                  │
unified_titles ── title_provider_ids
       │
       ├── watch_history
       ├── feedback
       ├── discover_actions
       ├── blocked_titles
       └── watchlist
```

Important model split:

- `unified_titles` stores Milo's canonical media type: `anime | movie | series`
- `title_metadata_cache` stores provider-native metadata type: `anime | movie | tv`

That split is intentional.

---

## Auth Domain

### `users`

Primary user record created from Google sign-in.

Important fields:

- Google identity: `google_id`, `email`, `name`, `picture_url`
- onboarding/profile state: `nickname`, `content_intent`, `onboarding_completed_at`
- soft delete: `deleted_at`

Important constraints:

- `google_id` unique
- `email` unique
- `content_intent IN ('western_only', 'anime_only', 'mixed')` when present

### `sessions`

Device-scoped login sessions.

Important fields:

- `device_name`, `device_type`, `ip_address`, `user_agent`
- `last_used_at`, `revoked_at`

Important constraints:

- `device_type IN ('android', 'ios', 'web', 'unknown')`

### `refresh_tokens`

Refresh token family tracking for rotation/reuse detection.

Important fields:

- `family_id`
- `generation`
- `token_hash`
- `expires_at`
- `revoked`

### `provider_tokens`

Encrypted external OAuth tokens.

Important fields:

- `provider_user_id`
- `provider_username`
- `access_token_encrypted`
- `refresh_token_encrypted`
- `token_nonce`
- `expires_at`
- `scopes`

Important constraints:

- unique `(user_id, provider)`
- `provider IN ('anilist', 'trakt')`

### `oauth_states`

Temporary OAuth state/PKCE storage.

Important constraints:

- `state` unique
- `provider IN ('anilist', 'trakt')`

---

## Core Domain

### `conversations`

User-owned chat threads.

Important fields:

- `title`
- `summary`
- `deleted_at`

### `messages`

Chat messages inside a conversation.

Important fields:

- `role`
- `content`
- `cards JSONB`
- `tokens_used`
- `model_used`
- `deleted_at`

Important constraints:

- `role IN ('user', 'assistant', 'system')`

### `unified_titles`

Canonical Milo media entities.

Important fields:

- `canonical_name`
- `title_type`
- `year`
- `poster_url`
- `synopsis`
- `genres[]`
- `themes[]`

Important constraints:

- `title_type IN ('anime', 'movie', 'series')`

This is the type vocabulary the app and entities module should use.

### `title_provider_ids`

Type-aware mapping from external provider IDs to Milo's canonical title IDs.

Important fields:

- `provider`
- `provider_id`
- `title_type`
- `provider_url`
- `provider_title`
- `confidence`
- `source`

Important constraints:

- unique `(provider, provider_id, title_type)`
- `provider IN ('anilist', 'tmdb', 'trakt', 'mal', 'imdb', 'tvdb')`
- `title_type IN ('anime', 'movie', 'series')`
- `confidence BETWEEN 0.0 AND 1.0`
- `source IN ('api', 'user', 'fuzzy_match', 'manual')`

Why this matters:

- TMDB movie IDs and TV IDs are treated as separate typed namespaces
- provider lookups in the entities module are now type-aware end-to-end

### `watch_history`

Milo's local-first watch tracking table.

This is one of the most important tables in the system.

Important fields:

- `user_id`
- `unified_title_id`
- `source`
- `provider_entry_id`
- `status`
- `progress`
- `total_episodes`
- `rating`
- `started_at`
- `completed_at`
- `last_watched_at`
- `provider_trakt_synced_at`
- `provider_anilist_synced_at`

Important constraints:

- unique `(user_id, unified_title_id)`
- `source IN ('manual_chat', 'manual_ui', 'import_trakt', 'import_anilist', 'import_mal')`
- `status IN ('watching', 'completed', 'on_hold', 'dropped', 'plan_to_watch', 'unknown')`
- `progress >= 0`
- `rating` is nullable but bounded `0..100`

Important design note:

- Milo owns the canonical watch entry
- providers are import sources, not independent rows

### `user_preferences`

Structured taste memory.

Important fields:

- `preference_type`
- `value`
- `confidence`
- `source`
- `context`
- `first_observed_at`
- `last_reinforced_at`
- `observation_count`

Important constraints:

- unique `(user_id, preference_type, value)`
- `confidence BETWEEN 0.0 AND 1.0`
- `preference_type IN ('genre', 'theme', 'mood', 'pacing', 'era', 'studio', 'director', 'voice_actor', 'content_warning', 'dislike')`
- `source IN ('explicit', 'inferred', 'watch_history', 'rating')`

### `taste_quiz_responses`

Raw onboarding answer storage.

Important constraints:

- unique `(user_id, question_id)`

This is the raw capture layer. `user_preferences` is the normalized preference layer.

### `title_metadata_cache`

Bounded persisted cache of provider metadata.

Important fields:

- `provider`
- `provider_id`
- `title_type`
- `payload JSONB`
- `status`
- `next_airing_at`
- `fetched_at`

Important constraints:

- unique `(provider, provider_id, title_type)`
- `provider IN ('tmdb', 'anilist')`
- `title_type IN ('movie', 'tv', 'anime')`
- `status IN ('released', 'completed', 'airing', 'upcoming', 'cancelled', 'hiatus', 'unknown')`

Important design note:

- this table stores provider-native snapshots for caching and refresh logic
- it is not Milo's canonical media identity table

---

## User Features Domain

### `feedback`

User feedback attached to either a message or a title.

Important constraints:

- `feedback_type IN ('thumbs_up', 'thumbs_down', 'helpful', 'not_helpful', 'wrong', 'offensive')`
- at least one target must exist: `message_id` or `unified_title_id`

### `discover_actions`

Per-user action log for Discover card interactions.

Important fields:

- `user_id`
- `unified_title_id`
- `action_type`
- `feed_id`
- `section_id`
- `expires_at` (used for temporary hide suppression)
- `created_at`

Important constraints:

- `action_type IN ('add_to_watchlist', 'mark_watched', 'hide', 'block_title', 'more_like_this', 'less_like_this')`

Important design note:

- Discover interactions are stored here instead of overloading `feedback`
- `hide` is modeled as a temporary suppression action using `expires_at`

### `blocked_titles`

Per-user hard block list for titles.

Important constraints:

- unique `(user_id, unified_title_id)`

### `watchlist`

Per-user planned/future watch queue.

Important fields:

- `priority`
- `notes`
- `source`
- `source_message_id`

Important constraints:

- unique `(user_id, unified_title_id)`
- `source IN ('manual', 'recommendation', 'import')`

### `notification_preferences`

Per-user notification settings.

Important constraints:

- unique `user_id`
- `email_digest_frequency IN ('never', 'daily', 'weekly', 'monthly')`

---

## Key Enums And Type Vocabularies

### Unified title types

Used by `unified_titles`, `title_provider_ids`, and the entities module.

```text
anime | movie | series
```

### Provider metadata cache types

Used by `title_metadata_cache` and the metadata module.

```text
anime | movie | tv
```

### Watch history sources

```text
manual_chat | manual_ui | import_trakt | import_anilist | import_mal
```

### Watch history statuses

```text
watching | completed | on_hold | dropped | plan_to_watch | unknown
```

### Onboarding content intent

```text
western_only | anime_only | mixed
```

---

## Query-Layer Notes

Current SQLC query files of interest:

- `users.sql`
- `sessions.sql`
- `refresh_tokens.sql`
- `provider_tokens.sql`
- `oauth_states.sql`
- `unified_titles.sql`
- `title_provider_ids.sql`
- `watch_history.sql`
- `user_preferences.sql`
- `taste_quiz.sql`
- `metadata_cache.sql`

Notable query behaviors:

- metadata cache lookups are type-aware
- provider ID lookup is type-aware
- watch history upsert is local-first and keyed by `(user_id, unified_title_id)`
- onboarding quiz answers upsert by `(user_id, question_id)`

---

## Migration Strategy

Current policy:

- fresh-install baseline only
- no historical upgrade chain kept in repo
- if the schema changes materially again before persistent environments exist, the baseline may be rewritten again

If Milo starts preserving real environments or production data, this policy should change back to forward-only migrations.

---

## Practical Read Order

If you are trying to understand the schema from code, read in this order:

1. `api/internal/adapters/postgres/migrations/00001_initial_schema.sql`
2. `api/internal/adapters/postgres/queries/watch_history.sql`
3. `api/internal/adapters/postgres/queries/title_provider_ids.sql`
4. `api/internal/adapters/postgres/queries/metadata_cache.sql`
5. `api/internal/adapters/postgres/queries/users.sql`
6. `api/internal/adapters/postgres/queries/user_preferences.sql`

---

This document is intentionally shorter than the earlier design draft. It is meant to stay aligned with the implemented schema, not speculate about future tables or pre-development variants.
