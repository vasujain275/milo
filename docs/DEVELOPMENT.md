# Development

## Go API

From `api/`, the project gates are:

```sh
task sqlc:generate
task test
task lint
```

SQLC generation should leave no diff. `task migrate:up` runs the guarded migration and must target a disposable database during validation. Startup requires `DATABASE_URL`, `SIMKL_CLIENT_ID`, `SIMKL_CLIENT_SECRET`, `SIMKL_REDIRECT_URL`, and `SIMKL_TOKEN_ENCRYPTION_KEY`; before the first admin claim it also requires `SIMKL_SETUP_CREDENTIAL`. Set `SIMKL_REDIRECT_URL` to the exact registered public HTTPS callback ending `/api/v1/auth/simkl/callback`. The encryption key and initial setup credential must each contain at least 32 bytes. `PORT` defaults to `8080`, `AUTO_MIGRATE` to `false`, and `ENV` to `development` ([`api/cmd/main.go:22-24`](../api/cmd/main.go:22), [`main.go:52-92`](../api/cmd/main.go:52), [`config.go:18-33`](../api/internal/auth/config.go:18)). Recommendation ranking is independently gated by `RECOMMENDATION_RANKER_ENABLED`, which defaults to `false`; leave it off until the relevance thresholds in [`docs/RECOMMENDATION_EVALUATION.md`](RECOMMENDATION_EVALUATION.md) pass. The startup log reports only this boolean mode, with no request or account data ([`main.go:86`](../api/cmd/main.go:86), [`main.go:115`](../api/cmd/main.go:115)). See [`infra/README.md`](../infra/README.md) for operator-owned SIMKL registration and safe configuration. For schema integration cases, `MILO_TEST_DATABASE_URL` must point to a disposable PostgreSQL server because tests create and drop uniquely named databases ([`schema_prepare_test.go:17-23`](../api/internal/adapters/postgres/schema_prepare_test.go:17)).

Speech is disabled by default (`SPEECH_PROVIDER=disabled`). To enable it, choose `openai`, `groq`, or `custom` and provide `SPEECH_API_KEY`. Built-in providers use fixed endpoints and models: OpenAI `gpt-transcribe`; Groq `whisper-large-v3-turbo`. Custom mode also requires `SPEECH_ENDPOINT` and `SPEECH_MODEL`; the endpoint must be HTTPS without URL credentials, query, or fragment. Keep the API key in server configuration. The app discloses the selected hosted/custom destination before capture; users should review that provider's privacy terms before recording. Audio is uploaded only after the user initiates push-to-talk. Disabling speech keeps typed commands available. See [`api/docs/speech.md`](../api/docs/speech.md) for request format, limits, errors, and local-fixture coverage; see [`infra/README.md`](../infra/README.md) for deployment environment examples ([`api/cmd/main.go:72-81`](../api/cmd/main.go:72), [`api/internal/auth/config.go:49-76`](../api/internal/auth/config.go:49)).

Minimal local API startup, after setting the required environment in a private environment file or secret manager:

```sh
cd api
go run ./cmd
```

For a fresh database, run `go run ./cmd migrate up` before startup, or explicitly set `AUTO_MIGRATE=true`. To claim the first admin, open the app against the instance and enter the one-time setup credential. After the claim, remove `SIMKL_SETUP_CREDENTIAL` from runtime configuration. For a lost admin, use `go run ./cmd admin-recover` locally; see [`api/docs/auth.md`](../api/docs/auth.md) for the wait-and-retry behavior after an interrupted attempt. Never put secret values in command arguments.

## Compose deployment

See [`infra/README.md`](../infra/README.md). The Compose stack requires an explicit candidate image tag, uses services `simkl-api` and `simkl-postgres`, publishes internal API port `8080` on host port `7008` by default (`API_HOST_PORT` overrides it), and isolates persistent data in the project-specific `simkl_<project>_postgres_data` volume. Do not reuse the legacy `milo` database for this fresh schema.

## Flutter app

The app opens to the instance-entry screen at `/`, connects to the selected HTTPS instance, and supports SIMKL sign-in/session, personal library and Next Up, typed commands, and confirmed watched-episode writes. Android also supports push-to-talk when the instance enables speech; typed commands remain available otherwise. Before recording, the app names the configured provider destination. The server keeps the provider key and does not persist audio or transcript text; the chosen provider's own processing and retention terms still apply. See [`api/docs/speech.md`](../api/docs/speech.md) and [`infra/README.md`](../infra/README.md).

Android development uses Flutter 3.50.1, Dart 3.14.0, Gradle 9.6.0, Android Gradle Plugin 9.5.0, Kotlin Gradle Plugin 2.4.20, and an installed Android SDK. Install the JDK supported by the local Flutter/Android toolchain and configure Flutter to find the SDK. From `app/`:

```sh
flutter pub get
flutter analyze
flutter test
flutter build apk --debug
```

The debug APK is written to `build/app/outputs/flutter-apk/app-debug.apk`. These commands are development checks; a clean-install result, signed candidate, or release readiness must be taken from the acceptance artifacts, not inferred from a successful local debug build. The documented emulator fixture journey is in [`app/README.md`](../app/README.md).

Run `infra/acceptance.sh` for the integrated disposable-fixture flow; see [`docs/ANDROID_RELEASE.md`](ANDROID_RELEASE.md) for its options, requirements, and evidence limits. The 2026-11-30 full run passed at `/var/tmp/milo-acceptance-full09b`, including synthetic API/quota checks, the Android fixture journey, and signed x86_64 APK install/launch. These checks do not establish live SIMKL, hosted speech, or physical microphone/speaker behavior. A separate signed x86_64 app smoke is recorded under `/var/tmp/milo-app10-artifacts`.

See [`app/README.md`](../app/README.md) for app flows, [`docs/AUTH.md`](AUTH.md) for auth distinctions, [`infra/README.md`](../infra/README.md) for operator setup, invitation management, backup and rollback boundaries, and [`PIVOT_PLAN.md`](../PIVOT_PLAN.md) for acceptance criteria.
