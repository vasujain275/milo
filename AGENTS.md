# AGENTS.md — Rules for AI agents working in this repo

## 1. Documentation contract (MANDATORY — read before any change)

Any change to Go code, SQL migrations, or SQL queries under `api/` **must update the matching doc in `api/docs/` in the same change**. The docs are the canonical code-level reference; stale docs are a bug, not a nicety.

- Module → doc map: `api/docs/README.md` (read it before touching any code)
- Doc format contract: `api/docs/TEMPLATE.md`
- If a change alters behavior described in `docs/ARCHITECTURE.md`, `docs/API_IMPLEMENTATION.md`, `docs/AUTH.md`, or `docs/SCHEMA.md`, update those too.
- When in doubt, update the doc. A doc update is never "out of scope".
- Describe only active SIMKL-pivot code and verified behavior. Mark local-fixture results separately from live SIMKL/provider and physical-device verification; never imply that a local candidate is publicly released.

## 2. Repo map

| Path | What it is |
|------|-----------|
| `api/` | Go 1.25 backend — chi router, pgx/sqlc + PostgreSQL, SIMKL OAuth/library integration, deterministic commands, watched-operation verification, optional transcription |
| `app/` | Flutter app (the Milo client) |
| `docs/` | Product & architecture docs (ARCHITECTURE.md, AUTH.md, SCHEMA.md, ...) |
| `api/docs/` | Code-level module docs — the source of truth for api/ internals |
| `infra/` | Deployment / infrastructure |
| `PIVOT_PLAN.md` | Active SIMKL pivot slices and acceptance criteria |

## 3. Workflow rules

- API gates from `api/`: `task sqlc:generate` (no diff), `task test`, and `task lint` (see `api/Taskfile.yaml`). Run and report the gates relevant to the change; do not mark them passed without evidence.
- Flutter checks from `app/`: `flutter analyze` and `flutter test`. The Android toolchain and fixture journey are documented in `app/README.md`; they require an emulator and local fixtures.
- Migrations: `goose` format in `api/internal/adapters/postgres/migrations/`, run via `task migrate:up`.
- sqlc: queries live in `api/internal/adapters/postgres/queries/`, generated code is committed — never edit `*.sql.go` by hand.
- Use disposable PostgreSQL databases for integration tests and migration checks. Keep instance secrets, signing keys, and fixture environment files outside the repository.
- Do not publish or deploy as part of a code slice. Public release/deployment is a separate explicit action; a signed local candidate is not a public release.
