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

## Flutter app

The app opens to the instance-entry screen at `/`. The screen collects an instance address, while instance connection and SIMKL sign-in are planned for Slice 03. Android is the first release target. Other Flutter platform runners have not been verified for the pivot.

The Android debug build was verified with Flutter 3.50.1, Dart 3.14.0, JBR 25.0.4, Gradle 9.6.0, Android Gradle Plugin 9.5.0, and Kotlin Gradle Plugin 2.4.20. Install the Android SDK and configure Flutter to find it. From `app/`:

```sh
flutter pub get
flutter build apk --debug
```

The APK is written to `build/app/outputs/flutter-apk/app-debug.apk`. Run `flutter analyze` and `flutter test` when checking app changes.

See [`app/README.md`](../app/README.md) for the current app status and [`PIVOT_PLAN.md`](../PIVOT_PLAN.md) for the implementation sequence.
