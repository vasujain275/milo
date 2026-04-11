# AGENTS.md

## Read first
- Product + UX intent: `MILO.md`
- Current architecture: `docs/ARCHITECTURE.md`
- If prose and code conflict, trust executable sources: `api/Taskfile.yaml`, `api/cmd/main.go`, `api/cmd/api.go`, `app/lib/app/router.dart`, `app/lib/app/providers.dart`

## Current reality
- 2 live runtimes: Flutter app in `app/`, Go API in `api/`.
- Ignore older planned stack in code: no Python AI service, real chat/SSE backend, runtime vector/graph memory, or Drift-backed local persistence.
- Important doc/code mismatch: `app/README.md` says Discover/Library deferred, but code has API-backed Discover + Library flows; chat still fake/in-memory via `app/lib/features/chat/data/fake_chat_repository.dart`.

## Entry points and boundaries
- App entrypoint: `app/lib/main.dart`
- App route gating + shell: `app/lib/app/router.dart`
- App API/auth/provider wiring: `app/lib/app/providers.dart`
- API bootstrap, env load, migration subcommands: `api/cmd/main.go`
- API route wiring: `api/cmd/api.go`
- DB source of truth: Goose migrations in `api/internal/adapters/postgres/migrations/`
- SQLC reads `api/internal/adapters/postgres/migrations/` + `api/internal/adapters/postgres/queries/`; generated Go lands in `api/internal/adapters/postgres/` per `api/sqlc.yaml`

## Commands
- API commands run from `api/`, not repo root:
  - `task dev` — hot reload via Air
  - `task build`
  - `task test`
  - `task lint`
  - `task fmt` — runs both `go fmt ./...` and `goimports -w .`
  - `task sqlc`
  - `task migrate:up`
  - `task migrate:down`
  - `task migrate:status`
  - `task migrate:create -- <name>`
- Focused Go test: `go test ./internal/discover -run TestName`
- App checks run from `app/`; no repo-local task runner.
- No checked-in Flutter tests in `app/test`; use `flutter analyze` for fast app check.
- App uses generated Dart code (`*.g.dart`, `*.freezed.dart`). If you change annotated models/providers, rerun build_runner from `app/` before finish.

## Setup and env gotchas
- API loads `api/.env`.
- `api/cmd/main.go` hard-requires `DATABASE_URL`, `GOOGLE_CLIENT_ID`, `JWT_SECRET` (>=32 chars), `TOKEN_ENCRYPT_KEY` (>=32 chars). Server port default `8080`.
- Redis must be reachable for `/ready`.
- `TMDB_API_KEY` needed for onboarding movie grid / taste quiz.
- AniList OAuth optional globally, but required to test anime/mixed onboarding; AniList + Trakt redirect URIs: `milo://auth/callback`.
- Local backend host selection in debug builds:
  - Android emulator: `http://10.0.2.2:8080`
  - Android physical device: pass `--dart-define=ANDROID_DEVICE_HOST=<LAN_IP>`
  - Full override: `--dart-define=API_BASE_URL=http://host:port`

## Repo-specific workflow rules
- If you change SQL in `api/internal/adapters/postgres/{migrations,queries}`, run `task sqlc` before Go tests/build.
- Chat API routes still commented out in `api/cmd/api.go`; do not wire Flutter chat to backend endpoints that do not exist.
- Onboarding gating in `app/lib/app/router.dart`: `western_only` can proceed without AniList; `anime_only` + `mixed` must connect AniList before quiz/home access.
- UI work should preserve `MILO.md` + `DESIGN.md`: chat primary surface, Milo speaks first, recommendation cards need explicit rationale. Visual system is dark-first/cinematic with electric-blue accents; prefer tonal separation over hard dividers.
- Repo-local OpenCode config lives in `.opencode/opencode.json` (not repo root). Only edit it for OpenCode/MCP setup work.
