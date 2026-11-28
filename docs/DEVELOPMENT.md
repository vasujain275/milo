# Development

## Go API

From `api/`, the project gates are:

```sh
task sqlc:generate
task test
task lint
```

SQLC generation should leave no diff. `task migrate:up` runs the guarded migration and must target a disposable database during validation. Startup requires `DATABASE_URL`, `SIMKL_CLIENT_ID`, `SIMKL_CLIENT_SECRET`, `SIMKL_REDIRECT_URL`, and `SIMKL_TOKEN_ENCRYPTION_KEY`; before the first admin claim it also requires `SIMKL_SETUP_CREDENTIAL`. Set `SIMKL_REDIRECT_URL` to the exact registered public HTTPS callback ending `/api/v1/auth/simkl/callback`. The encryption key and initial setup credential must each contain at least 32 bytes. `PORT` defaults to `8080`, `AUTO_MIGRATE` to `false`, and `ENV` to `development` ([`api/cmd/main.go:22-24`](../api/cmd/main.go:22), [`main.go:52-92`](../api/cmd/main.go:52), [`config.go:18-33`](../api/internal/auth/config.go:18)). See [`infra/README.md`](../infra/README.md) for operator-owned SIMKL registration and safe configuration. For schema integration cases, `MILO_TEST_DATABASE_URL` must point to a disposable PostgreSQL server because tests create and drop uniquely named databases ([`schema_prepare_test.go:17-23`](../api/internal/adapters/postgres/schema_prepare_test.go:17)).

Minimal local API startup, after setting the required environment in a private environment file or secret manager:

```sh
cd api
go run ./cmd
```

For a fresh database, run `go run ./cmd migrate up` before startup, or explicitly set `AUTO_MIGRATE=true`. To claim the first admin, open the app against the instance and enter the one-time setup credential. After the claim, remove `SIMKL_SETUP_CREDENTIAL` from runtime configuration. For a lost admin, use `go run ./cmd admin-recover` locally; see [`api/docs/auth.md`](../api/docs/auth.md) for the wait-and-retry behavior after an interrupted attempt. Never put secret values in command arguments.

## Compose deployment

See [`infra/README.md`](../infra/README.md). The Compose stack requires an explicit candidate image tag, uses services `simkl-api` and `simkl-postgres`, publishes internal API port `8080` on host port `7008` by default (`API_HOST_PORT` overrides it), and isolates persistent data in the project-specific `simkl_<project>_postgres_data` volume. Do not reuse the legacy `milo` database for this fresh schema.

## Flutter app

The app opens to the instance-entry screen at `/`, connects to the selected HTTPS instance, and supports the SIMKL sign-in/session flow. Library and tracking features remain planned. Android is the first release target. Other Flutter platform runners have not been verified for the pivot.

The Android debug build was verified with Flutter 3.50.1, Dart 3.14.0, JBR 25.0.4, Gradle 9.6.0, Android Gradle Plugin 9.5.0, and Kotlin Gradle Plugin 2.4.20. Install the Android SDK and configure Flutter to find it. From `app/`:

```sh
flutter pub get
flutter build apk --debug
```

The APK is written to `build/app/outputs/flutter-apk/app-debug.apk`. Run `flutter analyze` and `flutter test` when checking app changes.

See [`app/README.md`](../app/README.md) for the current app status and [`PIVOT_PLAN.md`](../PIVOT_PLAN.md) for the implementation sequence.
