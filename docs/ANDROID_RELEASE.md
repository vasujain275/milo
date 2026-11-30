# Local Android candidate

This document covers a local, sideloadable Android candidate. There is no active workflow that publishes a release APK or deploys a public API. The APK asks the user to select an instance at runtime; it does not embed a Google OAuth client ID or a fixed API base URL. SIMKL OAuth belongs to the operator's Go API configuration ([`infra/README.md`](../infra/README.md)).

## Integrated acceptance status

Run the integrated local fixture from the checkout root:

```sh
infra/acceptance.sh [--android-serial SERIAL] [--artifact-dir PATH] [--infra-only]
```

The full run requires Docker with Compose 5.6.1, Go 1.25.x, Python 3, OpenSSL, curl, Flutter 3.50.1, `adb`, `keytool`, and a running Android emulator. Without `--android-serial`, it selects the first connected emulator and refuses non-emulator devices. `--infra-only` skips the Flutter/Android portion; it is not a full acceptance run. Artifacts default to `/var/tmp/milo-acceptance-<UTC-run-pid>`.

The runner builds the pinned production API image and checks its Compose readiness/restart against disposable PostgreSQL. It also runs a modeled Free/PRO/VIP quota-boundary integration test, builds the production-compatible Go fixture entrypoint, verifies fresh API readiness/restart, and rejects a synthetic old schema while preserving its sample row. Full mode then runs the Android touch/voice fixture flow, asserts account-isolated watched history, and builds, verifies, installs, and launches a signed x86_64 release APK with a temporary test key. It does not connect to a live SIMKL account or hosted speech provider, establish live account-tier quota enforcement, exercise physical microphone/speaker hardware, publish a release, or deploy production. Treat only a completed run's logs and artifacts as evidence; keep generated secrets and private artifacts outside the checkout.

The full integrated runner passed on 2026-11-30 at `/var/tmp/milo-acceptance-full09b`. It completed production-image readiness/restart, the modeled quota test, fresh API restart, synthetic old-schema refusal with sample-row preservation, Android fixture sign-in/history assertions, release APK signature verification, and APK install/launch. The earlier `--infra-only` run at `/var/tmp/milo-acceptance-infra09/runner.log` is a narrower check and does not cover the production image, quota test, or Android steps.

A separate signed candidate smoke also completed on 2026-11-30: `/var/tmp/milo-app10-artifacts/milo-release-local-test.apk` is an x86_64 APK whose signature matched the expected ephemeral certificate digest, and it cold-launched to the instance-entry screen on an API 36 emulator. The fixture history artifact records two member-account writes (TV S1E9 and anime E403) and no admin-account writes. The temporary signing credentials were deleted. The integrated-runner artifacts, including `milo-release.apk`, `signature.txt`, `flutter-integration.log`, and account stats, are under `/var/tmp/milo-acceptance-full09b`.

## Manual local signed build

The Android release build reads these environment variables in `app/android/app/build.gradle.kts`:

| Variable | Purpose |
|---|---|
| `ANDROID_KEYSTORE_PATH` | Path to a private PKCS#12 or JKS signing keystore. |
| `ANDROID_KEYSTORE_PASSWORD` | Store password. |
| `ANDROID_KEY_ALIAS` | Signing key alias. |
| `ANDROID_KEY_PASSWORD` | Key password. |

Generate a temporary key for local testing, store it outside the repository, and set the variables through a private environment file or secret manager. From `app/`, use a clean, dependency-enabled build for an Android x86_64 emulator candidate:

```sh
flutter clean
flutter pub get
flutter build apk --release --target-platform android-x64
```

The output is `app/build/app/outputs/flutter-apk/app-release.apk`. For a general multi-ABI APK, omit `--target-platform android-x64`. Release builds fail before packaging unless all four signing variables are set. Do not use a temporary test key for a distributed app or expect upgrades to remain installable across candidate builds.

## Operator setup and data boundary

Each installation requires an operator-managed HTTPS SIMKL server-app callback, private API credentials, an encryption key, and an initial setup credential. The Instance Admin can create and revoke one-use member invites. Operators should review their own SIMKL tier/quota and speech-provider privacy terms. Speech is opt-in, and the app identifies the configured destination before recording. See [`infra/README.md`](../infra/README.md) for secrets, invites, startup, backups, and the separation from legacy volumes.

## Rollback boundary

The SIMKL schema and PostgreSQL volume are separate from the archived legacy Milo deployment. Do not point the active SIMKL stack at a legacy volume, and do not treat the source archive as a data backup. Before replacing an existing SIMKL candidate, make a PostgreSQL backup using the procedure in [`infra/README.md`](../infra/README.md). Keep the prior candidate image and APK. A code/image rollback is safe only when that version supports the current schema; otherwise restore the backup into a separate SIMKL project/volume and validate it there. The synthetic acceptance rollback check demonstrates old-schema refusal, not a production data restore.
