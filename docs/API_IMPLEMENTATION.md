# API implementation status

This branch currently contains the SIMKL pivot's deployment and database foundation. It does not yet implement SIMKL OAuth, library sync, episode tracking, or the former Milo API feature set.

The Go entrypoint requires `DATABASE_URL`, prepares the schema through `postgres.PrepareSchema`, and listens on `PORT` (default `8080`). `AUTO_MIGRATE` defaults to false ([`api/cmd/main.go:40-71`](../api/cmd/main.go:40)). The only command is `milo migrate up`; it uses the same schema guard with migrations enabled ([`main.go:27-38`](../api/cmd/main.go:27), [`main.go:96-109`](../api/cmd/main.go:96)).

The current HTTP surface is `GET /health` and `GET /ready`; the latter returns service unavailable if the database ping fails ([`api/cmd/api.go:37-57`](../api/cmd/api.go:37)). The JSON response helpers are documented in [`api/docs/plumbing.md`](../api/docs/plumbing.md).

For code-level module ownership, schema safety behavior, and PostgreSQL integration checks, see [`api/docs/README.md`](../api/docs/README.md) and [`api/docs/schema.md`](../api/docs/schema.md). Deployment instructions live in [`infra/README.md`](../infra/README.md).
