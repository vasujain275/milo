# `cmd` — API process and routes

The API process provides schema preparation, health/readiness, SIMKL authentication and Milo session routes. `main` optionally loads `.env`, defaults `ENV` to `development`, and creates the logger ([`api/cmd/main.go:22-26`](../cmd/main.go:22)).

## Startup and migration

The CLI supports `milo migrate up` and `milo admin-recover`; invalid arguments exit with usage status 2 ([`main.go:28-50`](../cmd/main.go:28)). Server startup requires `DATABASE_URL`, prepares PostgreSQL, loads SIMKL configuration, checks whether an admin claim exists, and requires the one-time setup credential only until that claim is made ([`main.go:52-92`](../cmd/main.go:52)). `AUTO_MIGRATE` defaults false. Speech is disabled by default; configure `SPEECH_PROVIDER` as `disabled`, `openai`, `groq`, or `custom`. Enabled modes require `SPEECH_API_KEY`; custom mode additionally requires `SPEECH_ENDPOINT` and `SPEECH_MODEL`. See [speech.md](speech.md) for provider validation and privacy details ([`main.go:72-89`](../cmd/main.go:72)). The listener defaults to port `8080`; read/write/idle timeouts are 20/45/60 seconds, and SIGINT/SIGTERM triggers graceful shutdown ([`main.go:99-127`](../cmd/main.go:99)).

Both automatic startup migration and the manual command use `PrepareSchema`; the manual path passes `true` and allows 15 minutes ([`main.go:96-109`](../cmd/main.go:96)). The guard accepts only a blank database or this pivot's recognized schema, and migration is the only allowed schema change ([`schema_prepare.go:19-79`](../internal/adapters/postgres/schema_prepare.go:19)).

Startup and migration errors are logged as sanitized reason categories rather than raw database errors; `schemaFailureReason` gives actionable guidance for legacy, unknown, uninitialized, configuration, connectivity, and migration failures ([`main.go:47-57`](../cmd/main.go:47), [`main.go:114-130`](../cmd/main.go:114)). Invalid `DATABASE_URL` format is also reported without credentials ([`main.go:45-49`](../cmd/main.go:45)).

`milo admin-recover` reads the normal database and SIMKL settings, validates the database schema, and starts the recovery handler ([`recovery.go:19-49`](../cmd/recovery.go:19)). The shared `runAdminRecoveryFlow` requires the operator to type `yes`, prints a SIMKL authorization URL, then waits up to ten minutes for callback and transfer; credentials are not passed as command arguments ([`recovery.go:51-75`](../cmd/recovery.go:51)). The callback must reach the running Milo API at the exact configured HTTPS redirect URL. The operation replaces the one admin identity and clears all current Milo sessions.

## HTTP contract

`NewAPI` installs request ID, real IP, recovery, and CORS middleware, then registers health/readiness, instance status, auth attempts, callback, completion, cancellation, session, logout, admin invite/member management, library read/refresh, Next Up, command resolve/confirm/cancel/transcribe, and watched-episode routes ([`api.go:28-65`](../cmd/api.go:28)). It intentionally does not install request logging middleware, which could record sensitive callback query values. `GET /ready` pings PostgreSQL with a two-second deadline and reports unavailable if the database or startup auth readiness check fails ([`api.go:66-78`](../cmd/api.go:66)). Auth route semantics are documented in [`auth.md`](auth.md), library and Next Up behavior in [`library.md`](library.md), command confirmation in [`commands.md`](commands.md), transcription setup and data handling in [`speech.md`](speech.md), and provider episode writes in [`episodes.md`](episodes.md). The integration-tagged local instance registers the library, command, transcription, and watched-episode handlers for app journeys. Its transcription endpoint uses the configured provider unless `MILO_TEST_SPEECH_FIXTURE=1` opts into the synthetic transcript/status fixture; that flag is test-runner-only, not a production provider mode ([`test/instance/main.go:39-70`](../test/instance/main.go:39), [`test/instance/main.go:98-105`](../test/instance/main.go:98), [`test_provider.go`](../internal/auth/test_provider.go)).

## Checks

`api/cmd/api_test.go` covers route registration. Handler-level command and watched-episode tests are documented in [`commands.md`](commands.md) and [`episodes.md`](episodes.md). `TestAdminRecoveryCLIWithLocalTLSProvider` in `cmd/recovery_integration_test.go` is integration-tagged and passed against disposable PostgreSQL 16. It drives the shared CLI prompt and approval path, checks the generated authorization URL, submits the fixture callback, waits for success, and verifies admin replacement and Milo session clearing. It uses a local TLS provider fixture, not live SIMKL. From `api/`, run it with:

```sh
MILO_TEST_DATABASE_URL="$DISPOSABLE_PG_URL" go test -tags integration ./cmd -run TestAdminRecoveryCLIWithLocalTLSProvider -count=1
```

Available repository gates from `api/` are `task test`, `task lint`, `task sqlc:generate`, and `task migrate:up` (see [`Taskfile.yaml`](../Taskfile.yaml)). This targeted result does not claim those broader gates passed. `migrate:up` mutates the database and should target a disposable database during validation.
