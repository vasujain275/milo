# PostgreSQL schema preparation

The integrated database layer contains a single embedded Goose migration and generated SQLC support for schema metadata. It is not the former Milo product schema.

## Shared guard

`PrepareSchema(ctx, db, migrate)` rejects a nil DB, a single-connection pool, unsafe `search_path`, unknown application objects, and partial/ambiguous markers ([`schema_prepare.go:19-57`](../internal/adapters/postgres/schema_prepare.go:19)). It serializes preparation with a PostgreSQL advisory lock and applies embedded Goose migrations only when `migrate=true` ([`schema_prepare.go:28-39`](../internal/adapters/postgres/schema_prepare.go:28), [`schema_prepare.go:59-79`](../internal/adapters/postgres/schema_prepare.go:59)).

Failures carry a stable sanitized category through `SchemaErrorKind`: `legacy`, `unknown`, `uninitialized`, `config`, `connectivity`, or `migration` ([`schema_prepare.go:17-24`](../internal/adapters/postgres/schema_prepare.go:17), [`schema_prepare.go:43-51`](../internal/adapters/postgres/schema_prepare.go:43)). The CLI maps these to actionable reasons without printing raw driver errors or credentials ([`api/cmd/main.go:114-130`](../../cmd/main.go:114)).

Accepted states are a blank public schema or the recognized Milo SIMKL schema v1. Existing schemas with other objects are refused before migration; `search_path` must resolve only to `public` ([`schema_prepare.go:42-53`](../internal/adapters/postgres/schema_prepare.go:42), [`schema_prepare.go:89-98`](../internal/adapters/postgres/schema_prepare.go:89)). The marker and Goose history are checked by the inspector ([`schema_prepare.go:100-150`](../internal/adapters/postgres/schema_prepare.go:100)).

## Migration and generated files

`migrations/00001_simkl_foundation.sql` establishes the schema marker `milo_schema` with `schema_name='simkl'` and version 1. Goose embeds `*.sql` via `migrations/embed.go`. SQLC reads `queries/schema.sql`; generated `schema.sql.go`, `models.go`, and `querier.go` must not be edited by hand. Run `task sqlc:generate` from `api/` and require no resulting diff.

## PostgreSQL checks

`schema_prepare_test.go` skips integration cases unless `MILO_TEST_DATABASE_URL` is set. With it, the suite connects to a disposable PostgreSQL instance, creates uniquely named databases, then drops them ([`schema_prepare_test.go:17-23`](../internal/adapters/postgres/schema_prepare_test.go:17), [`schema_prepare_test.go:112-143`](../internal/adapters/postgres/schema_prepare_test.go:112)). Cases cover blank migration, recognized schema, overlapping legacy history, mixed/unknown objects, non-public schemas, orphan sequences, and concurrent initialization ([`schema_prepare_test.go:25-109`](../internal/adapters/postgres/schema_prepare_test.go:25)). Never point this variable at a database containing data you need.

The app schema is intentionally minimal at this slice. Product tables and SIMKL data flows remain future work.
