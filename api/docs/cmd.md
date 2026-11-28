# `cmd` — API process and routes

The integrated API is currently a small health/readiness process while SIMKL features are being built. `main` optionally loads `.env`, defaults `ENV` to `development`, and creates the logger ([`api/cmd/main.go:22-25`](../cmd/main.go:22)).

## Startup and migration

The only CLI subcommand is `milo migrate up`; other `migrate` arguments exit with usage status 2 ([`main.go:27-38`](../cmd/main.go:27)). Server startup requires `DATABASE_URL`, opens PostgreSQL, and calls the shared `postgres.PrepareSchema` with `AUTO_MIGRATE` defaulting false ([`main.go:40-58`](../cmd/main.go:40)). The listener defaults to port `8080`; read/write/idle timeouts are 15/15/60 seconds, and SIGINT/SIGTERM triggers a 30-second graceful shutdown ([`main.go:60-93`](../cmd/main.go:60)).

Both automatic startup migration and the manual command use `PrepareSchema`; the manual path passes `true` and allows 15 minutes ([`main.go:96-109`](../cmd/main.go:96)). The guard accepts only a blank database or this pivot's recognized schema, and migration is the only allowed schema change ([`schema_prepare.go:19-79`](../internal/adapters/postgres/schema_prepare.go:19)).

Startup and migration errors are logged as sanitized reason categories rather than raw database errors; `schemaFailureReason` gives actionable guidance for legacy, unknown, uninitialized, configuration, connectivity, and migration failures ([`main.go:47-57`](../cmd/main.go:47), [`main.go:114-130`](../cmd/main.go:114)). Invalid `DATABASE_URL` format is also reported without credentials ([`main.go:45-49`](../cmd/main.go:45)).

## HTTP contract

`NewAPI` installs request ID, real IP, request logging, recovery, and CORS middleware, then registers only `GET /health` and `GET /ready` ([`api/cmd/api.go:25-43`](../cmd/api.go:25)). Health returns 200 with `status=healthy` and `service=milo-api`. Readiness pings PostgreSQL with a two-second deadline and returns 503 when unavailable ([`api.go:45-57`](../cmd/api.go:45)). There are no feature or authentication routes in this runtime.

## Checks

`api/cmd/api_test.go` covers route registration. Available gates from `api/` are `task test`, `task lint`, `task sqlc:generate`, and `task migrate:up` (see [`Taskfile.yaml`](../Taskfile.yaml)). `migrate:up` is a database-mutating operation and should target a disposable database during validation.
