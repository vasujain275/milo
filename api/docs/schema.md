# PostgreSQL schema preparation

The integrated database layer contains two embedded Goose migrations: the fresh SIMKL foundation marker and the SIMKL auth/session schema. It is not the former Milo product schema.

## Shared guard

`PrepareSchema(ctx, db, migrate)` rejects a nil DB, a single-connection pool, unsafe `search_path`, unknown application objects, and partial/ambiguous markers ([`schema_prepare.go:19-57`](../internal/adapters/postgres/schema_prepare.go:19)). It serializes preparation with a PostgreSQL advisory lock and applies embedded Goose migrations only when `migrate=true` ([`schema_prepare.go:28-39`](../internal/adapters/postgres/schema_prepare.go:28), [`schema_prepare.go:59-79`](../internal/adapters/postgres/schema_prepare.go:59)).

Failures carry a stable sanitized category through `SchemaErrorKind`: `legacy`, `unknown`, `uninitialized`, `config`, `connectivity`, or `migration` ([`schema_prepare.go:17-24`](../internal/adapters/postgres/schema_prepare.go:17), [`schema_prepare.go:43-51`](../internal/adapters/postgres/schema_prepare.go:43)). The CLI maps these to actionable reasons without printing raw driver errors or credentials ([`main.go:114-130`](../cmd/main.go:114)).

Accepted states are a blank public schema or a recognized Milo SIMKL schema at version 1 or 2. Existing schemas with other objects are refused before migration; `search_path` must resolve only to `public` ([`schema_prepare.go:42-53`](../internal/adapters/postgres/schema_prepare.go:42), [`schema_prepare.go:89-98`](../internal/adapters/postgres/schema_prepare.go:89)). The marker and Goose history are checked by the inspector; version 2 additionally checks the expected auth table names, columns, primary keys, constraints, indexes, and recovery serialization index ([`schema_prepare.go:150-200`](../internal/adapters/postgres/schema_prepare.go:150), [`schema_prepare.go:356-455`](../internal/adapters/postgres/schema_prepare.go:356)).

## Migration and generated files

`migrations/00001_simkl_foundation.sql` establishes the schema marker `milo_schema` with `schema_name='simkl'` and version 1. `migrations/00002_simkl_auth.sql` advances it to version 2 and creates `simkl_admin`, `auth_attempts`, and `milo_sessions` ([`00002_simkl_auth.sql:1-44`](../internal/adapters/postgres/migrations/00002_simkl_auth.sql:1)). The singleton primary key and unique SIMKL ID enforce one admin identity; the partial unique recovery index allows only one open recovery attempt ([`00002_simkl_auth.sql:6-7`](../internal/adapters/postgres/migrations/00002_simkl_auth.sql:6), [`00002_simkl_auth.sql:37`](../internal/adapters/postgres/migrations/00002_simkl_auth.sql:37)). Goose embeds `*.sql` via `migrations/embed.go`. SQLC reads `queries/schema.sql`; generated `schema.sql.go`, `models.go`, and `querier.go` must not be edited by hand. Run `task sqlc:generate` from `api/` and require no resulting diff.

## PostgreSQL checks

`schema_prepare_test.go` skips integration cases unless `MILO_TEST_DATABASE_URL` is set. With it, the suite connects to a disposable PostgreSQL instance, creates uniquely named databases, then drops them ([`schema_prepare_test.go:17-23`](../internal/adapters/postgres/schema_prepare_test.go:17), [`schema_prepare_test.go:112-143`](../internal/adapters/postgres/schema_prepare_test.go:112)). Cases cover blank migration, recognized schema, overlapping legacy history, mixed/unknown objects, non-public schemas, orphan sequences, and concurrent initialization ([`schema_prepare_test.go:25-109`](../internal/adapters/postgres/schema_prepare_test.go:25)). Never point this variable at a database containing data you need.

The auth tables store encrypted SIMKL credentials and authorization-attempt data; Milo session values are stored as hashes. Library and tracking tables remain future work ([`00002_simkl_auth.sql:9-44`](../internal/adapters/postgres/migrations/00002_simkl_auth.sql:9)).
