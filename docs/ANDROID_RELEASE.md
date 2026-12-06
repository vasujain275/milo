# Android release verification

This document covers GitHub releases and local, sideloadable Android builds. The APK asks the user to select an instance at runtime; it does not embed a Google OAuth client ID or a fixed API base URL. SIMKL OAuth belongs to the operator's Go API configuration ([`infra/README.md`](../infra/README.md)).

## GitHub releases

A push to `main` that changes `VERSION` starts [Release from VERSION](../.github/workflows/release-version.yml). You can also start it manually on `main` from the Actions tab. Use a new version when releasing a new commit. A plain version such as `v0.3.0` publishes a stable GitHub release and marks it latest. A suffixed version such as `v0.3.1-rc.1` publishes as a prerelease. The workflow builds and signs the Android APK, publishes the versioned API image to GHCR, and attaches the APK to the [GitHub release](https://github.com/vasujain275/milo/releases). Install the APK from the release and use the image tag shown in its notes with the [backend deployment guide](../infra/README.md). The workflow leaves instance deployment to the operator.

The signing job reads `ANDROID_KEYSTORE_BASE64`, `ANDROID_KEYSTORE_PASSWORD`, `ANDROID_KEY_ALIAS`, and `ANDROID_KEY_PASSWORD` from repository secrets. Reuse the established release signing key so Android can install upgrades.

After the APK is attached to a stable GitHub release, the workflow promotes the same `linux/amd64` and `linux/arm64` API image digest to `ghcr.io/vasujain275/milo:latest`. The stable version must match `VERSION` on `main` to update either latest alias. Prereleases publish a versioned image only. Use the versioned tag to pin a deployment or the `latest` tag to follow stable releases.

## Integrated acceptance status

Run the integrated local fixture from the checkout root:

```sh
infra/acceptance.sh [--android-serial SERIAL] [--artifact-dir PATH] [--infra-only]
```

The full run requires Docker with Compose 5.6.1, Go 1.25.x, Python 3, OpenSSL, curl, Flutter 3.50.1, `adb`, `keytool`, and a running Android emulator. Without `--android-serial`, it selects the first connected emulator and refuses non-emulator devices. `--infra-only` skips the Flutter/Android portion; it is not a full acceptance run. Artifacts default to `/var/tmp/milo-acceptance-<UTC-run-pid>`.

The runner builds the pinned production API image and checks its Compose readiness/restart against disposable PostgreSQL. It also runs a modeled Free/PRO/VIP quota-boundary integration test, builds the production-compatible Go fixture entrypoint, verifies fresh API readiness/restart, and rejects a synthetic old schema while preserving its sample row. Full mode then runs the Android touch/voice fixture flow, asserts account-isolated watched history, and builds, verifies, installs, and launches a signed x86_64 release APK with a temporary test key. It does not connect to a live SIMKL account or hosted speech provider, establish live account-tier quota enforcement, exercise physical microphone/speaker hardware, publish a release, or deploy production. Treat only a completed run's logs and artifacts as evidence; keep generated secrets and private artifacts outside the checkout.

The full integrated runner passed on 2026-12-01 at `/var/tmp/milo-acceptance-20261201T041025Z-2178015`. It completed production-image readiness/restart, the modeled quota test, model transport tests against offline TLS fixtures, fresh API restart, synthetic old-schema refusal with sample-row preservation, two Android fixture profiles (model disabled and compatible model), signed APK verification, and APK install/launch. Both profiles passed; the compatible profile included Watchlist and exact episode proposals, including verification of an uncertain episode write. The runner also saved 56 Android screenshots for review. The earlier `--infra-only` run is narrower and does not cover these production-image, quota, or Android steps.

The latest signed x86_64 candidate is `/var/tmp/milo-acceptance-20261201T041025Z-2178015/milo-release.apk`. Its SHA-256 is `604ef6630564d6d9492baa797145bb7d07b79e256077ee6061918e254da9cfb5`; the temporary signing key was generated for this run. The candidate was installed and launched on the API 36 emulator. The run artifacts include fixture logs, account stats, signature details, and screenshot inventory. This remains a local test-key candidate, not a distributed build.

Plan 04 full fixture acceptance passed on 2026-12-06 at `/var/tmp/milo-plan04-release-acceptance-20261206` (exit 0). Both model-disabled and compatible-model Android profiles passed, including Tonight and feedback journeys. The compatible profile made four model calls, two typed Watchlist writes, and three exact episode records; neither profile made admin writes, and the disabled profile made no model or status writes. The run refused the synthetic old schema while preserving its row, verified Goose schema version 23, and installed and launched the signed x86_64 APK on emulator `emulator-5556`. It captured 206 screenshots with valid relative references. This is local fixture/emulator evidence only; it does not verify live SIMKL/provider behavior or physical Android hardware, and is not a public release.

## Plan 05 focused Android acceptance

The focused Slice 2.2 compatible-model Android acceptance passed on 2026-12-06. Its local artifacts are under `$HOME/.local/state/milo-acceptance/plan05-final9-artifacts`. The compatible chat-only journey passed and the signed x86_64 APK installed and launched on headless Android emulator `emulator-5556`. Its manifest records 69 screenshots, including exact title discussion, one-card pick, **Not for me**, no-fit, uncertainty, narrow and wide layouts, and 2× text checks for the pick reason and feedback controls. An independent visual review passed and found no system-dialog overlays. The local APK SHA-256 is `c6451a24744ad888f7cbc7c3be89b75b2d5c5f87de07f032d8cb44636218cd59`. This focused run used synthetic accounts and local SIMKL/model fixtures with a disposable signing key; it does not verify live provider behavior or physical-device behavior.

## Plan 05 full integrated acceptance

The full fixture acceptance passed on 2026-12-06 (exit 0) at `$HOME/.local/state/milo-acceptance/plan05-release-composer`. Both Android profiles passed on emulator `emulator-5556`: the model-disabled profile and the compatible-model conversation/library profile. In the disabled profile, the member recorded the expected watched anime episode E403 and TV S1E9, with zero model, Watchlist, or status writes; the admin made no writes. In the compatible profile, each owner made four model calls. The member made two typed Watchlist additions and recorded three exact episode writes (anime E403, TV S1E9, and TV S2E4); the admin made no writes. Account-stat JSON confirms these effects and account isolation. The run also passed production Compose readiness/restart, modeled quota boundaries, offline model transport checks, fresh API readiness/restart, synthetic old-schema refusal with row preservation, and release APK verification/install/launch. It captured 206 screenshots (59 disabled-profile and 147 compatible-profile). The Tonight and feedback evidence manifests contain 35 and 16 relative screenshot references, respectively, and all resolve. The local x86_64 APK SHA-256 is `6a74eb7f95be781a34d97f91545eb4be87c64d72a31f788fea37f65208483243`; it was signed with a disposable acceptance key. This is synthetic-account, local-provider/emulator evidence only; it does not verify live SIMKL/provider behavior or physical Android hardware, and the APK is not a distributed build.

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
