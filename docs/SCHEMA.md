# Database schema status

The current branch starts with a fresh SIMKL schema boundary. Embedded migration `00001_simkl_foundation.sql` creates the schema marker; `00002_simkl_auth.sql` advances the marker to version 2 and creates the admin, auth-attempt and Milo-session tables. Detailed guard behavior is in [`api/docs/schema.md`](../api/docs/schema.md).

The shared `PrepareSchema` routine is called by normal startup and `milo migrate up`. It accepts a blank public schema or its supported SIMKL schema versions, validates the auth-table shape for version 2, and refuses unknown/legacy objects ([`schema_prepare.go:19-79`](../api/internal/adapters/postgres/schema_prepare.go), [`schema_prepare.go:356-455`](../api/internal/adapters/postgres/schema_prepare.go)). This is a refusal boundary, not a data migration. The old database schema and documentation are archived at [commit `a89d34b6dddeff5f11d468e054730e6ac9ecc113`](https://github.com/vasujain275/milo/tree/a89d34b6dddeff5f11d468e054730e6ac9ecc113).

SQLC input lives in `api/internal/adapters/postgres/queries/` and `schema.sql`; generated files are committed. Run `task sqlc:generate` from `api/` and expect no diff. PostgreSQL schema tests use `MILO_TEST_DATABASE_URL` only for disposable databases; see the integration test note in [`api/docs/schema.md`](../api/docs/schema.md).
