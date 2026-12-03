# Milo Android app

The Flutter app opens to a Cinematic Noir instance-entry screen at `/`. It connects to an HTTPS Milo instance, checks whether first-admin setup is required, and starts the SIMKL sign-in flow. New members enter a one-time invite code before signing in. Existing members can reconnect directly. Admins can open Settings to generate and copy an invite, view invite status, revoke unused invites, and manage member access.

SIMKL OAuth and token exchange run through the configured server. The app polls that instance using a verifier retained locally and stores its Milo session token and instance in platform secure storage.

Open **Library** after signing in and use the **Movies**, **TV shows**, or **Anime** icon tab to browse your cached SIMKL titles. Use the status filters or the bookmark icon to show planned titles. **Refresh library** asks the instance to sync with SIMKL. The app keeps the last synced results visible after a failed refresh and shows when a rate-limited refresh can be retried.

Open **Discovery** to browse the public SIMKL charts under **Trending**. Tap **SIMKL charts** to see the feed update time. The app marks when it is showing the last available charts. If the first feed request fails, choose **Try again**. Tap a title to preview it, then choose **Title details** for its Watchlist actions.

Choose **Recommendations** in Discovery to see SIMKL chart candidates ranked against the signed-in account's last synced library. **Based on SIMKL charts** opens the chart and library sync times. The feed marks stale chart or library data. Tap a recommendation to see its ranking reason, then choose **Title details** for Watchlist actions. The ranking uses completed and currently watching counts by media type. With no such history, Milo offers a mixed selection from the public charts. Ranking runs on your Milo instance with the current library snapshot and public chart data.

Use the **Search SIMKL** icon in Library to find movies, TV shows, and anime. Search trims the query, waits 350 ms after typing, and accepts 2–200 UTF-8 bytes. Results show title, media type, and year when available, with 10 results per page and at most 20 pages. Search requests are canceled when the query changes or the screen closes. Tap a result to preview it. Choose **Title details** to load its SIMKL ID, last synced account status, and Watchlist actions. Choose a status and confirm the exact title before Milo sends the change. Reopen the title's details to recover an open operation. **Check SIMKL status** reads the current status, and **Retry status change** is available only after the server proves the requested status is still absent. Movies support Plan to watch, Completed, and Dropped. TV and anime also support Watching and On hold. The bookmark filter in Library shows synced titles set to Plan to watch. Watchlist actions cover status changes on the main SIMKL list.

Open **Next Up** from Library to see the next verified episode across your series. Use a TV or anime row's episode shortcut to check that series. The episode card shows the series name, episode numbering, and episode title when available. Next Up reads the last synced library and flags stale results. Return to Library to refresh when the result is stale or the library has yet to sync.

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

Start a fresh SIMKL simulator process and use a fresh PostgreSQL 16 fixture database for every run. The integration test checks that the simulator request, history, and status-write logs are empty and that API setup is still required before it starts the journey; stale simulator or database state fails this preflight before any SIMKL write. Set `MILO_TEST_OAUTH_ORIGIN` in the private Dart-defines file to the forwarded simulator address, `https://127.0.0.1:18444`. The file also supplies the instance URL, CA certificate, and setup credential. Keep it outside the repository. Reapply `adb reverse` after rebooting or reconnecting the emulator.

Set `MILO_TEST_CATALOG` to `true` in the private Dart-defines file to exercise an empty search, a title shared by a movie, TV show, and anime, and an exact movie Watchlist change. Set `MILO_TEST_DISCOVERY` to `true` to also open Trending, check the **SIMKL charts** source information and Movies section, then open the matching fixture title preview, expand its details, and complete the Watchlist verification flow. The journey checks SIMKL readback, the refreshed Library, and the separate accounts' fixture write records using simulated provider responses. Set `MILO_TEST_RECOMMENDATIONS` to `true` to additionally check cold-start output for the admin, a member-specific reason in the preview after library sync, and the exact title-details handoff. Discovery and Recommendations share one public chart fetch in the fixture journey.

The fixture journey covers initial admin setup, issuing and revoking invites, enrolling a second SIMKL account, reconnecting both accounts, and verifying that the revoked member's saved session is rejected. It imports a distinct library for each account and checks that cached Library and Next Up reads make no SIMKL sync requests. The same TV series returns a different episode for each account, a selected anime displays absolute episode numbering, and a rate-limited refresh preserves the last successful result with a stale message.

Next Up shows the episode and its numbering in the watched confirmation and result. If the outcome is uncertain, **Check result** verifies the same episode. **Retry mark watched** appears when the server verifies it is still unwatched and permits retry. An acknowledgment can be checked for exact watched proof. Milo refreshes Library and Next Up after that proof. The Android fixture drops the response after applying one watched record and checks that verification recovers the result without writing it again or changing the other account's history.

Open **Commands** from Library or Next Up to type `What is next?`, `Mark [series title] watched`, or `Mark this episode watched`. Milo displays the exact series and episode it matched and asks you to choose when there are multiple matches. Select **Confirm watched** or type `yes` while that confirmation is active. Canceling, leaving Commands, or switching accounts discards the prompt. The Android fixture checks that `yes` alone issues no write and that a confirmed typed update uses the same exact-episode verification as Next Up.

Open **Conversations** from Library to start a private saved thread or reopen one after leaving the screen or restarting the app. The history list shows each thread's date and turn count; use its Delete control and confirm to remove a thread from the active Milo database. This does not remove older database backups or data already sent to the configured model or speech provider. Each new turn gets its own stable submission ID so checking or retrying an uncertain request does not intentionally duplicate the turn.

Conversation options apply to the next turn. Earlier messages and SIMKL library signals have separate opt-in switches, and spoilers remain off unless enabled. Before a turn, the screen identifies the configured model destination and explains that your message and SIMKL candidate details are sent there. Earlier messages are sent only when their option is enabled; library signals are sent only when their option is enabled. The model is disabled by default on an instance, but saved conversations can still be read and deleted.

Some saved turns may show an inline action proposal for an exact Watchlist status or exact ready episode. Review the displayed target and choose **Confirm** or **Cancel**. For voice, Milo reads the exact proposed target and arms a separate spoken `yes`; typed `yes` and spoken `yes` without that live armed proposal remain ordinary conversation text. Proposals expire after two minutes. **Check** and **Verify** reconcile the same durable operation; **Retry** appears only when the server has proved the requested status is still absent. Replays verify the reserved operation and do not submit it a second time. The proposal comes from server-validated candidates and cannot be edited into another title or episode.

Use the microphone control for voice input. Milo discloses the configured speech destination before recording; Android asks for microphone permission only after you press to talk. Stop or release to send the recording for transcription. The transcript becomes the visible message. A successful reply is also read aloud; use **Stop** to interrupt playback. Leaving the screen, opening settings, switching to microphone input, or an Android lifecycle interruption also stops playback. Voice denial, unavailable speech, or disabled model leaves the text conversation path available.

The signed local Android candidate passed the final two-profile acceptance run on 2026-12-01. The compatible-model profile exercised typed and voice conversation, Watchlist and exact episode proposals, confirmation, verification, saved history, and Delete; the model-disabled profile verified the text-only fallback path. Both profiles passed on a headless Android emulator, and 56 emulator screenshots were reviewed, including the episode proposal at 155% text size and the visible keyboard. The APK was signed with a disposable test key, installed, and launched; its SHA-256 is `604ef6630564d6d9492baa797145bb7d07b79e256077ee6061918e254da9cfb5`. Run artifacts are under `/var/tmp/milo-acceptance-20261201T041025Z-2178015`. These are local fixture results only: no live SIMKL or hosted model/speech behavior, public distribution, or physical-device microphone/speaker behavior has been verified.

For local app work, install the listed Flutter and Android toolchain, then run `flutter pub get`, `flutter analyze`, and `flutter test`. To connect to a deployed instance, use its public HTTPS origin and configure the operator-owned SIMKL server app with the exact callback `<origin>/api/v1/auth/simkl/callback`. Deployment settings and first-admin setup are in [`infra/README.md`](../infra/README.md).

The pre-pivot app source and docs are available from archived commit [`a89d34b6dddeff5f11d468e054730e6ac9ecc113`](https://github.com/vasujain275/milo/tree/a89d34b6dddeff5f11d468e054730e6ac9ecc113). SIMKL Android implementation is tracked in [`PIVOT_PLAN.md`](../PIVOT_PLAN.md). App setup and build commands are documented in [`docs/DEVELOPMENT.md`](../docs/DEVELOPMENT.md).
