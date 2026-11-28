# Milo Android app

The Flutter app opens to a Cinematic Noir instance-entry screen at `/`. It connects to an HTTPS Milo instance, checks whether bootstrap is required, and starts the SIMKL sign-in flow. SIMKL OAuth and token exchange run through the configured server; the app polls that instance using a verifier retained locally and stores only its Milo session token in platform secure storage. Library and episode-tracking screens are not implemented yet. Android is the first release target; other Flutter platform runners have not been verified for the pivot.

Android builds require Flutter 3.50.1 with Dart 3.14.0, JetBrains Runtime 25.0.4, Android Gradle Plugin 9.5.0, Kotlin Gradle Plugin 2.4.20, Gradle 9.6.0, and an installed Android SDK. From this directory, run:

```sh
flutter pub get
flutter build apk --debug
```

The debug APK is written to `build/app/outputs/flutter-apk/app-debug.apk`. The Android debug build passed with the toolchain versions listed above.

The Android fixture journey uses a local SIMKL simulator with the real Go API and PostgreSQL 16. Start the API and simulator using the instructions in [`test/fixtures/simkl/README.md`](../test/fixtures/simkl/README.md), boot the emulator, then forward the simulator listener before running the test:

```sh
adb reverse tcp:18444 tcp:18444
flutter test --no-pub integration_test/simkl_sign_in_test.dart \
  -d <emulator> \
  --dart-define-from-file=<private ephemeral fixture json>
```

Reapply `adb reverse` after rebooting or reconnecting the emulator. The private Dart-defines file supplies the fixture origins, CA certificate, and setup credential; keep it outside the repository and do not share it. The passing journey covers initial admin claim, sign-out, and reconnect against the simulator. It does not exercise the live SIMKL service.

For local app work, install the listed Flutter/Android toolchain, then run `flutter pub get`, `flutter analyze`, and `flutter test`. To connect to an instance, use its public HTTPS origin and configure the operator-owned SIMKL server app with the exact callback `<origin>/api/v1/auth/simkl/callback`; deployment settings and safe first-admin setup are in [`infra/README.md`](../infra/README.md). Android is the first target. Other runners remain unverified. The reported checks are the Android debug build and the fixture integration journey above; this does not claim `flutter analyze` or the full Flutter test suite passed.

The pre-pivot app source and docs are available from archived commit [`a89d34b6dddeff5f11d468e054730e6ac9ecc113`](https://github.com/vasujain275/milo/tree/a89d34b6dddeff5f11d468e054730e6ac9ecc113). SIMKL Android implementation is tracked in [`PIVOT_PLAN.md`](../PIVOT_PLAN.md). App setup and build commands are documented in [`docs/DEVELOPMENT.md`](../docs/DEVELOPMENT.md).
