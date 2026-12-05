# API code reference

This index describes the integrated API runtime during the SIMKL pivot. Old feature modules documented below were removed from this branch; their source and docs remain in [`main-old` at the archived baseline](https://github.com/vasujain275/milo/tree/a89d34b6dddeff5f11d468e054730e6ac9ecc113). Those pages are historical and are not active implementation contracts.

## Active module map

| Doc | Current code | Responsibility |
|---|---|---|
| [cmd.md](cmd.md) | `api/cmd/` | Startup, schema preflight, migration command, and HTTP route registration |
| [auth.md](auth.md) | `api/internal/auth/` | SIMKL OAuth attempts, verifier-bound admin/member sessions, invitation management and local recovery |
| [library.md](library.md) | `api/internal/auth/library.go`, `api/internal/auth/next_up.go` | Account-scoped SIMKL library snapshots, cached poster artwork, tier-paced automatic foreground refresh, activity cursor, provider next-episode projection, and cache-only Library/Next Up reads |
| [watchlist.md](watchlist.md) | `api/internal/auth/search.go`, `api/internal/auth/watchlist.go` | Authenticated catalog search/details and durable, account-scoped status changes with provider read-before-write checks |
| [discovery.md](discovery.md) | `api/internal/auth/discovery.go` | Authenticated SIMKL trending feed with bounded process-local caching, conditional refresh, and stale fallback |
| [recommendations.md](recommendations.md) | `api/internal/auth/recommendations.go`, `api/internal/auth/ranking.go` | Account-scoped SIMKL Trending ranking plus the pure candidate ranker reused by conversation |
| [taste_preferences.md](taste_preferences.md) | `api/internal/auth/taste_preferences.go`, `api/internal/auth/taste_conversation.go` | Default-off per-account consent, account-owned preference CRUD, and confirmation-gated preferences from supported saved-thread statements; disabled accounts cannot read or write preferences but may delete them |
| [episodes.md](episodes.md) | `api/internal/auth/episode_watched.go` | Durable, account-scoped watched-episode writes with exact read-back proof and explicit safe retry |
| [commands.md](commands.md) | `api/internal/auth/commands.go` | Deterministic text-command resolution and expiring, session-scoped confirmation for an exact episode target |
| [speech.md](speech.md) | `api/internal/auth/speech.go`, speech fields in `api/internal/auth/config.go` and `api/internal/auth/handler.go` | Authenticated WAV transcription through an explicitly configured provider; no command parsing or episode mutation |
| [conversation.md](conversation.md) | `api/internal/auth/conversation.go`, `api/internal/auth/conversation_threads.go`, `api/internal/auth/conversation_proposals.go`, `api/internal/auth/taste_conversation.go`, `api/internal/conversation/`, conversation fields in auth config | Authenticated grounded model turns, owner-scoped persistent threads, bounded history, exact expiring action proposals, and opt-in confirmation-gated taste proposals |
| [plumbing.md](plumbing.md) | `api/internal/{env,logging,crypto,utils}/` | Configuration access, logging, encryption primitive, HTTP helpers |
| [schema.md](schema.md) | `api/internal/adapters/postgres/` | Schema guard, embedded Goose migration, SQLC artifacts |

Current runtime dependency map: `cmd` imports `env`, `logging`, `utils`, the PostgreSQL adapter, and `auth`; `auth` imports the retained AES-GCM encryptor and calls official SIMKL OAuth, settings, library, catalog, list, and public trending-feed endpoints plus configured speech and conversation providers when enabled. PostgreSQL imports its embedded migrations and Goose. No legacy chat ingestion or Redis service is registered. `/api/v1/discovery` serves shared SIMKL Trending charts; `/api/v1/recommendations` ranks those candidates against the authenticated account's library snapshot, and conversation uses the same pure candidate ranker after consent-gated library handling. Counts, typed exclusions, score, and evidence are computed in the request and are not persisted; the existing GET reason and conversation response contracts remain compatible. Conversation routes serve bounded model turns, owner-scoped saved threads, and two-minute exact action proposals. With Taste memory enabled, bounded deterministic saved-thread genre statements can also produce two-minute preference proposals; these are confirmed separately and do not use model extraction. Completed turns and their visible replies/cards are stored for up to 30 idle days; earlier turns reach the model only when the member separately opts in, and library signals remain a separate opt-in. An action-proposal confirmation atomically reserves its durable Watchlist/episode operation with its claim; the first reservation submits and replays verify without resubmission. Deleting a thread removes active thread, turn, action proposal, and taste proposal rows but does not undo the separately durable action operation; deletion cannot retract data already sent to an external provider or erase older database backups (see [discovery.md](discovery.md), [recommendations.md](recommendations.md), and [conversation.md](conversation.md)).

## Required maintenance

Changes to Go, SQL migrations, or SQL queries under `api/` must update the matching code doc. See [the repository contract](../../AGENTS.md) and [doc template](TEMPLATE.md). Generated SQLC files are generated from source SQL; do not hand-edit them. Current source inputs are `api/internal/adapters/postgres/queries/` and `api/internal/adapters/postgres/schema.sql`.

## Validation commands

From `api/`: `task sqlc:generate` (should produce no diff), `task test`, and `task lint`. PostgreSQL schema-guard integration checks run only when `MILO_TEST_DATABASE_URL` points to a disposable PostgreSQL test server; the tests create and drop uniquely named databases. See [schema.md](schema.md).

The repository-level `infra/acceptance.sh` builds the pinned production API image and runs it against a disposable PostgreSQL project, then runs the tagged `TestLibraryDocumentedQuotaProfilesPostgres` test and the `api/test/instance` integration entrypoint against isolated PostgreSQL projects and synthetic SIMKL/speech/model fixtures. The quota test models documented Free/PRO/VIP boundaries and retry suppression; it is not evidence of live SIMKL quota enforcement. The full runner also exercises restart/readiness, synthetic old-schema refusal with row preservation, Android fixture sign-in and account-isolated history, signed x86_64 APK installation/launch, and screenshot capture. The full run passed on 2026-12-01 at `/var/tmp/milo-acceptance-20261201T041025Z-2178015`; it does not verify live SIMKL/provider behavior or physical microphone/speaker hardware. See [the local Android candidate guide](../../docs/ANDROID_RELEASE.md) for runner requirements and limits.

## Top-level references

[Architecture](../../docs/ARCHITECTURE.md) · [API implementation](../../docs/API_IMPLEMENTATION.md) · [Auth status](../../docs/AUTH.md) · [Schema](../../docs/SCHEMA.md) · [SIMKL contract](../../docs/SIMKL_CONTRACT.md) · [Development](../../docs/DEVELOPMENT.md)
