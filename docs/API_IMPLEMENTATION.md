# API implementation status

This branch contains the SIMKL deployment/database foundation, SIMKL authentication/session routes, and invite/member administration. Library sync, episode tracking, and the former Milo API feature set are not implemented in the active runtime.

The Go entrypoint requires `DATABASE_URL`, prepares the schema through `postgres.PrepareSchema`, validates server SIMKL configuration and listens on `PORT` (default `8080`). `AUTO_MIGRATE` defaults to false. CLI commands are `milo migrate up` and local `milo admin-recover` ([`api/cmd/main.go:28-50`](../api/cmd/main.go:28), [`main.go:52-96`](../api/cmd/main.go:52), [`api/cmd/recovery.go:18-65`](../api/cmd/recovery.go:18)).

The HTTP surface includes health/readiness, instance setup status, SIMKL auth attempt creation, provider callback, verifier-bound completion/cancellation, session validation/logout, and admin invite/member endpoints ([`api/cmd/api.go:40-61`](../api/cmd/api.go:40)). `/ready` checks PostgreSQL and startup auth readiness ([`api/cmd/api.go:63-75`](../api/cmd/api.go:63)). See [`api/docs/auth.md`](../api/docs/auth.md) for the endpoint and credential lifecycle. The API has no library or episode-tracking routes yet.

For code-level module ownership, schema safety behavior, and PostgreSQL integration checks, see [`api/docs/README.md`](../api/docs/README.md), [`api/docs/auth.md`](../api/docs/auth.md), and [`api/docs/schema.md`](../api/docs/schema.md). Invite/member flows have PostgreSQL and local Android fixture coverage; live SIMKL behavior remains unverified. Deployment instructions live in [`infra/README.md`](../infra/README.md).
