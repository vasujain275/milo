# AGENTS.md — Rules for AI agents working in this repo

## 1. Documentation contract (MANDATORY — read before any change)

Any change to Go code, SQL migrations, or SQL queries under `api/` **must update the matching doc in `api/docs/` in the same change**. The docs are the canonical code-level reference; stale docs are a bug, not a nicety.

- Module → doc map: `api/docs/README.md` (read it before touching any code)
- Doc format contract: `api/docs/TEMPLATE.md`
- If a change alters behavior described in `docs/ARCHITECTURE.md`, `docs/API_IMPLEMENTATION.md`, `docs/AUTH.md`, or `docs/SCHEMA.md`, update those too.
- When in doubt, update the doc. A doc update is never "out of scope".

## 2. Repo map

| Path | What it is |
|------|-----------|
| `api/` | Go 1.25 backend — chi router, pgx/sqlc + Postgres, Redis, Google OAuth, LLM agent runtime |
| `app/` | Flutter app (the Milo client) |
| `docs/` | Product & architecture docs (ARCHITECTURE.md, AUTH.md, SCHEMA.md, ...) |
| `api/docs/` | Code-level module docs — the source of truth for api/ internals |
| `infra/` | Deployment / infrastructure |
| `project-dods/` | Project deliverables (brief, plans, checklists) |

## 3. Workflow rules

- Gates before reporting done: `task sqlc:generate` (no diff), `task test`, `task lint` (see `api/Taskfile.yaml`).
- Migrations: `goose` format in `api/internal/adapters/postgres/migrations/`, run via `task migrate:up`.
- sqlc: queries live in `api/internal/adapters/postgres/queries/`, generated code is committed — never edit `*.sql.go` by hand.
- Commit per slice with a meaningful conventional message. Never leave the tree dirty.
