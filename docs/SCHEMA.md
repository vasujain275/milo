# Milo — Database Schema

**Version:** 0.4  
**Status:** Implemented schema reality + explicit target-runtime gaps  
**Last Updated:** April 2026

---

## 1. Source Of Truth

This document describes the schema that is actually implemented today.

Authoritative sources:

- Migration baseline: `api/internal/adapters/postgres/migrations/00001_initial_schema.sql`
- Follow-on migrations: `00002_discover_actions.sql`, `00003_provider_api_cache.sql`, `00004_memory_foundation.sql`, `00005_drop_user_preferences.sql`, `00006_chat_pending_actions.sql`
- SQLC queries: `api/internal/adapters/postgres/queries/*.sql`

Milo started from a fresh-install baseline migration and now includes follow-on migrations for Discover actions, provider API caching, the memory foundation, the `user_preferences` drop, and the chat pending-actions queue. This document should stay aligned with the migrations that actually exist in repo, not older design-only variants.

Target runtime docs that may outpace the current schema:

- `GO_AI_RUNTIME.md`
- `CHAT_EXPERIENCE.md`
- `DISCOVER_SURFACE.md`
- `MEMORY_AND_RETRIEVAL.md`

---

## 2. Philosophy

PostgreSQL is Milo's source of truth for:

- users and auth/session state
- unified media identity
- backend-owned watch history and tracking state
- onboarding answers and structured taste memory
- provider token state
- bounded provider metadata cache

Design choices that matter in code:

- UUID primary keys everywhere
- `TIMESTAMPTZ` for all persisted timestamps
- `TEXT` + `CHECK` constraints for most type vocabularies; the memory foundation migration (`00004_memory_foundation.sql`) defines five PostgreSQL ENUM types (`memory_sensitivity`, `memory_source_type`, `memory_summary_type`, `memory_event_type`, `memory_proposal_status`)
- JSONB only where flexibility is actually needed (`messages.cards`, metadata cache payloads)
- soft delete only where it is meaningful (`users`, `conversations`, `messages`)

---

## 3. Schema Summary

| Domain | Tables |
|---|---|
| Auth | `users`, `sessions`, `refresh_tokens`, `provider_tokens`, `oauth_states` |
| Core | `conversations`, `messages`, `unified_titles`, `title_provider_ids`, `watch_history`, `memory_facts`, `memory_summaries`, `memory_embeddings`, `memory_events`, `chat_session_states`, `memory_proposals`, `taste_quiz_responses`, `provider_api_cache`, `title_metadata_cache` |
| User Features | `feedback`, `discover_actions`, `blocked_titles`, `watchlist`, `notification_preferences` |

Total tables: `25` (including the memory foundation tables added in `00004_memory_foundation.sql`; `user_preferences` was dropped by `00005_drop_user_preferences.sql` and `chat_pending_actions` was added by `00006_chat_pending_actions.sql`)

Target memory tables centered on `memory_facts` are now implemented via `api/internal/adapters/postgres/migrations/00004_memory_foundation.sql` and the matching `api/internal/adapters/postgres/queries/memory.sql` set.

---

## 4. High-Level Relationships

```text
users
├── sessions
│   └── refresh_tokens
├── provider_tokens
├── oauth_states
├── conversations
│   └── messages
├── watch_history ───────────────┐
├── memory_facts / memory_summaries      │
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

## 5. Auth Domain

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

## 6. Core Domain

### `conversations`

User-owned chat threads.

Important reality note:

- this table backs the live chat runtime's conversation persistence
- durable run/action state lives in `chat_pending_actions` (`00006_chat_pending_actions.sql`); there are no separate `chat_runs` or `chat_turns` tables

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

Important reality note:

- this table stores the live conversation/message persistence served by `GET/POST /api/v1/chat/messages`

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
- provider lookups in the entities module are type-aware end-to-end

### `watch_history`

Milo's backend-owned canonical watch tracking table.

Important fields:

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

Important constraints:

- unique `(user_id, unified_title_id)`
- `source IN ('manual_chat', 'manual_ui', 'import_trakt', 'import_anilist', 'import_mal')`
- `status IN ('watching', 'completed', 'on_hold', 'dropped', 'plan_to_watch', 'unknown')`
- `progress >= 0`
- `rating` is nullable but bounded `0..100`

Important design note:

- Milo owns the canonical watch entry
- providers are import sources, not independent rows

### `user_preferences` legacy table

Legacy structured taste memory, now removed by migration `00005_drop_user_preferences.sql`.

Historical note:

- this was the implemented baseline before `memory_facts`
- the target memory shape is centered on `memory_facts` and related tables in `docs/MEMORY_PLAN.md`
- no legacy compatibility layer is expected
- hard-delete semantics in the target model mean content and embeddings are removed
- memory summaries are persisted compact summaries, not full transcript recall
- automated durable memory extraction from chat is not the target schema path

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

This is the raw capture layer. Runtime taste memory is now backed by `memory_facts`; `user_preferences` has been removed by migration `00005_drop_user_preferences.sql`.

### `provider_api_cache`

Raw provider request/response cache for TMDb and AniList lookups.

Important fields:

- `provider`
- `operation`
- `request_hash`
- `request JSONB`
- `response JSONB`
- `status_code`
- `fetched_at`
- `expires_at`
- `stale_until`

Important constraints:

- unique `(provider, operation, request_hash)`
- `provider IN ('tmdb', 'anilist')`

Important design note:

- this table stores raw provider payloads for cache-backed tools
- request JSON and cache keys should not contain secrets or OAuth tokens

### `title_metadata_cache`

Bounded persisted cache of normalized provider metadata.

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

- this table stores normalized provider-native snapshots for caching and refresh logic
- it is not Milo's canonical media identity table

---

## 7. Planned Runtime Concerns

These are target-state concerns, not claims about current tables.

| Concern | Doc |
|---|---|
| Go AI runtime ownership | `GO_AI_RUNTIME.md` |
| Chat run/event persistence | `CHAT_EXPERIENCE.md` |
| Discover candidate/rank behavior | `DISCOVER_SURFACE.md` |
| Memory summaries and retrieval scope | `MEMORY_AND_RETRIEVAL.md` |

Current schema may partially support some of these concerns already, but this document should not overstate implementation completeness.

---

## 8. User Features Domain

### `feedback`

User feedback attached to a message, a title, or both.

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
- canonical durable state for blocks/watchlist/watch tracking still lives in `blocked_titles`, `watchlist`, and `watch_history`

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

## 9. Key Enums And Type Vocabularies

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

---

## 10. Final Stance

The current schema is honest about current reality:

- canonical product truth lives in Postgres
- the chat runtime is live and backed by `conversations`, `messages`, and the `chat_pending_actions` queue
- target AI runtime tables and concerns are described here, but not all implemented yet
- Phase 1 memory and retrieval should stay scoped to explicit prefs, direct corrections, title facts, and memory summaries

That keeps the schema docs aligned with the final AI plan without pretending the target already shipped.
