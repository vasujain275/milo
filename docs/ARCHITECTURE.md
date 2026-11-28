# Architecture status

The current branch is in the SIMKL pivot foundation phase. The integrated Go process currently provides PostgreSQL schema preparation plus health and readiness endpoints; the product runtime is not yet implemented. The old Milo runtime remains available at archived commit [`a89d34b6dddeff5f11d468e054730e6ac9ecc113`](https://github.com/vasujain275/milo/tree/a89d34b6dddeff5f11d468e054730e6ac9ecc113).

## Current runtime

`api/cmd/main.go` loads environment configuration, requires `DATABASE_URL`, invokes the shared `postgres.PrepareSchema`, and starts HTTP on `PORT` (default `8080`) ([`main.go:22-71`](../api/cmd/main.go:22)). `AUTO_MIGRATE` defaults false. The router exposes `GET /health` and `GET /ready`; readiness checks PostgreSQL ([`api.go:25-57`](../api/cmd/api.go:25)). Current active package map and code docs are in [`api/docs/README.md`](../api/docs/README.md).

The database guard permits only an empty schema or the recognized SIMKL schema v1 and refuses unknown or legacy application objects before applying migration ([`schema_prepare.go:42-79`](../api/internal/adapters/postgres/schema_prepare.go:42)). This is a safety boundary, not a legacy database conversion. No legacy account/data migration is implemented.

## Deployment boundary

The Compose project is named `milo-simkl`, with services `simkl-api` and `simkl-postgres`; PostgreSQL data uses `simkl_<project>_postgres_data` ([`docker-compose.yml`](../infra/docker-compose.yml)). It requires an explicit candidate image tag and has no release workflow on this branch ([`infra/README.md`](../infra/README.md)). Legacy `milo` deployment identities and volumes are preserved separately.

## Planned product work

The app and service behavior described by the product direction and [`PIVOT_PLAN.md`](../PIVOT_PLAN.md) is planned work. The Android client remains transitional until its dedicated app slice. Do not treat older feature architecture pages or archived module docs as active contracts.
