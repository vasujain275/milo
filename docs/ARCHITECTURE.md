# Architecture status

The current branch is in the SIMKL pivot. The integrated Go process prepares the SIMKL schema and exposes health/readiness, SIMKL authentication/session, and admin invite/member routes. The Flutter app connects to an HTTPS instance, supports SIMKL sign-in, and provides admin member management; media library and tracking features remain future work. The old Milo runtime remains available at archived commit [`a89d34b6dddeff5f11d468e054730e6ac9ecc113`](https://github.com/vasujain275/milo/tree/a89d34b6dddeff5f11d468e054730e6ac9ecc113).

## Current runtime

`api/cmd/main.go` loads environment configuration, requires `DATABASE_URL`, prepares the schema, validates SIMKL config, and starts HTTP on `PORT` (default `8080`) ([`main.go:22-96`](../api/cmd/main.go:22)). `AUTO_MIGRATE` defaults false. The router exposes `GET /health`, `GET /ready`, `GET /api/v1/instance`, OAuth-attempt/callback/completion/cancellation routes, session/logout routes, and admin invite/member routes ([`api.go:40-61`](../api/cmd/api.go:40)). The app retains the PKCE verifier locally, polls the selected instance for completion, and stores the returned Milo session in secure storage; SIMKL tokens remain server-side. Admin actions are enforced by the API on every request ([`instance_controller.dart:62-79`](../app/lib/features/instance/controller/instance_controller.dart:62), [`token_storage.dart:5-39`](../app/lib/core/auth/token_storage.dart:5), [`members.go:48-80`](../api/internal/auth/members.go:48)). Current active package map and code docs are in [`api/docs/README.md`](../api/docs/README.md).

The database guard permits only an empty schema or recognized SIMKL schema versions and refuses unknown or legacy application objects before applying migrations ([`schema_prepare.go:42-79`](../api/internal/adapters/postgres/schema_prepare.go:42)). Version 2 adds one durable admin identity, auth attempts, and Milo sessions. Version 3 adds one-use invites and member identities without converting legacy data ([`00002_simkl_auth.sql:1-44`](../api/internal/adapters/postgres/migrations/00002_simkl_auth.sql:1), [`00003_simkl_members.sql:1-39`](../api/internal/adapters/postgres/migrations/00003_simkl_members.sql:1)).

## Deployment boundary

The Compose project is named `milo-simkl`, with services `simkl-api` and `simkl-postgres`; PostgreSQL data uses `simkl_<project>_postgres_data` ([`docker-compose.yml`](../infra/docker-compose.yml)). It requires an explicit candidate image tag and has no release workflow on this branch ([`infra/README.md`](../infra/README.md)). Legacy `milo` deployment identities and volumes are preserved separately.

## Current limits and next work

PostgreSQL and local fixture checks cover sign-in, invite enrollment, and admin member management. Live SIMKL behavior and non-Android Flutter runners remain unverified. Library import, Next Up, tracking, and later voice features remain planned work. Do not treat older feature architecture pages or archived module docs as active contracts.
