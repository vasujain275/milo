# Development

## Go API

From `api/`, the available task gates are:

```sh
task sqlc:generate
task test
task lint
```

SQLC generation should leave no diff. `task migrate:up` runs the sole supported migration command and must target a disposable database when validating setup. `DATABASE_URL` is required; `PORT` defaults to `8080`, `AUTO_MIGRATE` defaults to `false`, and `ENV` defaults to `development` ([`api/cmd/main.go:22-24`](../api/cmd/main.go:22), [`main.go:40-61`](../api/cmd/main.go:40)). For schema integration cases, `MILO_TEST_DATABASE_URL` must point to a disposable PostgreSQL server because tests create and drop uniquely named databases ([`schema_prepare_test.go:17-23`](../api/internal/adapters/postgres/schema_prepare_test.go:17)).

## Compose deployment

See [`infra/README.md`](../infra/README.md). The Compose stack requires an explicit candidate image tag, uses services `simkl-api` and `simkl-postgres`, publishes internal API port `8080` on host port `7008` by default (`API_HOST_PORT` overrides it), and isolates persistent data in the project-specific `simkl_<project>_postgres_data` volume. Do not reuse the legacy `milo` database for this fresh schema.

## Android app

The Flutter app remains transitional until its dedicated pivot slice. Existing screens and API wiring still target the pre-pivot runtime and are not a SIMKL companion implementation. See [`app/README.md`](../app/README.md) for the current status.
