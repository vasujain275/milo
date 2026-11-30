# Milo Android app

The Flutter app opens to a Cinematic Noir instance-entry screen at `/`. It connects to an HTTPS Milo instance, checks whether first-admin setup is required, and starts the SIMKL sign-in flow. New members enter a one-time invite code before signing in. Existing members can reconnect directly. Admins can open Settings to generate and copy an invite, view invite status, revoke unused invites, and manage member access.

SIMKL OAuth and token exchange run through the configured server. The app polls that instance using a verifier retained locally and stores its Milo session token and instance in platform secure storage.

Open Library after signing in to view your cached SIMKL movies, TV shows, and anime. Refresh library asks the instance to sync with SIMKL. The app shows the last successful sync and refresh attempt when available, keeps the last synced results visible after a failed refresh, and shows when a rate-limited refresh can be retried.

Open Next Up from Library to see the next verified episode across your series. Tap a TV or anime title to check that series. The screen shows the series name, episode numbering, and title and air date when available. Next Up reads the last synced library. Return to Library to refresh when the result is stale or the library has yet to sync.

Android builds require Flutter 3.50.1 with Dart 3.14.0, JetBrains Runtime 25.0.4, Android Gradle Plugin 9.5.0, Kotlin Gradle Plugin 2.4.20, Gradle 9.6.0, and an installed Android SDK. From this directory, run:

```sh
flutter pub get
flutter build apk --debug
```

The debug APK is written to `build/app/outputs/flutter-apk/app-debug.apk`. The Android debug build passed with the toolchain versions listed above.

The Android fixture journey uses a local SIMKL simulator with the real Go API and PostgreSQL 16. Start the API and simulator using the instructions in [`test/fixtures/simkl/README.md`](../test/fixtures/simkl/README.md), boot the emulator, then forward the simulator listener before running the test:

```sh
adb -s <emulator> reverse tcp:18444 tcp:18444
flutter test --no-pub integration_test/simkl_sign_in_test.dart \
  -d <emulator> \
  --dart-define-from-file=<private ephemeral fixture json>
```

Use a fresh PostgreSQL 16 fixture database for each run and set `MILO_TEST_OAUTH_ORIGIN` in the private Dart-defines file to the forwarded simulator address, `https://127.0.0.1:18444`. The file also supplies the instance URL, CA certificate, and setup credential. Keep it outside the repository. Reapply `adb reverse` after rebooting or reconnecting the emulator.

The fixture journey covers initial admin setup, issuing and revoking invites, enrolling a second SIMKL account, reconnecting both accounts, and verifying that the revoked member's saved session is rejected. It imports a distinct library for each account and checks that cached Library and Next Up reads make no SIMKL sync requests. The same TV series returns a different episode for each account, a selected anime displays absolute episode numbering, and a rate-limited refresh preserves the last successful result with a stale message.

Next Up shows the episode and its numbering in the watched confirmation and result. If the outcome is uncertain, **Check result** verifies the same episode. **Retry mark watched** appears when the server verifies it is still unwatched and permits retry. An acknowledgment can be checked for exact watched proof. Milo refreshes Library and Next Up after that proof. The Android fixture drops the response after applying one watched record and checks that verification recovers the result without writing it again or changing the other account's history.

Open **Commands** from Library or Next Up to type `What is next?`, `Mark [series title] watched`, or `Mark this episode watched`. Milo displays the exact series and episode it matched and asks you to choose when there are multiple matches. Select **Confirm watched** or type `yes` while that confirmation is active. Canceling, leaving Commands, or switching accounts discards the prompt. The Android fixture checks that `yes` alone issues no write and that a confirmed typed update uses the same exact-episode verification as Next Up.

For local app work, install the listed Flutter and Android toolchain, then run `flutter pub get`, `flutter analyze`, and `flutter test`. To connect to a deployed instance, use its public HTTPS origin and configure the operator-owned SIMKL server app with the exact callback `<origin>/api/v1/auth/simkl/callback`. Deployment settings and first-admin setup are in [`infra/README.md`](../infra/README.md).

The pre-pivot app source and docs are available from archived commit [`a89d34b6dddeff5f11d468e054730e6ac9ecc113`](https://github.com/vasujain275/milo/tree/a89d34b6dddeff5f11d468e054730e6ac9ecc113). SIMKL Android implementation is tracked in [`PIVOT_PLAN.md`](../PIVOT_PLAN.md). App setup and build commands are documented in [`docs/DEVELOPMENT.md`](../docs/DEVELOPMENT.md).
