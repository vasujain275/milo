# Getting started and testing Milo on Android

Milo needs a backend you control. For a real phone test, you'll need a reachable HTTPS hostname, a SIMKL server-app registration, an Android device or emulator, and a test SIMKL account. A second SIMKL account lets you test invites and account isolation. Start with speech and conversation disabled. You can enable them after the core tracking flow passes.

## 1. Host the backend

Follow [Deploy from source](../infra/README.md) to build the Go API, start PostgreSQL and the API with Compose, register the SIMKL callback, and wire up HTTPS. Open `https://YOUR-HOST/ready` from the phone before continuing. Keep the first-admin setup credential handy and leave SIMKL client secrets and any provider keys on the server.

## 2. Install the Android app

On your development machine, install the Flutter and Android toolchain in the [app README](../app/README.md). Enable USB debugging and approve the computer on the device, or start an Android emulator. From the repository root:

```bash
adb devices
cd app
flutter pub get
flutter run -d DEVICE_ID
```

Replace `DEVICE_ID` with the device shown by `adb devices`. For an APK you can install manually, run `flutter build apk --debug` from `app/` and use `build/app/outputs/flutter-apk/app-debug.apk`. See [Android release builds](ANDROID_RELEASE.md) for signing.

## 3. Run the core checklist

Use a disposable SIMKL account with a movie on its plan-to-watch list and a TV show or anime in progress. Pick a series with an aired unwatched episode so Next Up has a verifiable target. Confirming actions below changes the selected test account on SIMKL.

| Area | Do this | Expect |
| --- | --- | --- |
| Instance setup | Launch Milo, choose **Connect to Milo**, and enter your HTTPS origin. Complete first-time setup with the setup credential and sign in through SIMKL. | Milo opens the signed-in app. Profile shows **Instance Admin**. |
| Discover | Browse **Trending**, open a title, and switch to **Recommendations** before and after a library refresh. | Trending shows public charts. Recommendations show a reason or a cold-start result. Titles open the correct detail page. |
| Library and Watchlist | Open **Library**, tap **Refresh library**, then switch between **All titles** and **Watchlist**. | Imported titles match the SIMKL account. Watchlist shows titles set to plan to watch. |
| Search and title details | Use **Search SIMKL** in Library, tap a result with the correct media type, then choose **Title details** in the preview. Choose **Plan to watch**. Cancel once, then confirm. | Search opens a compact preview before loading full details. The full details show the exact media type and SIMKL ID. Cancel leaves the account unchanged. After confirmation, verify the selected title in the SIMKL account and in Milo after refreshing. |
| Next Up and Commands | Open **Next Up** to inspect the next episode. In **Commands**, try `What is next?` and `Mark [series title] watched`. Cancel once, then confirm an exact episode. | The confirmation names the series and episode. SIMKL shows the exact episode as watched. If the result is uncertain, use **Check result** before retrying. |
| Conversation fallback | Open **Conversations** with the model and speech disabled. | The app explains availability and Library, Next Up, and typed tracking commands still work. |
| Invites and account isolation | In admin **Settings**, generate an invite. On a second installation, connect to the same instance, use the invite, and sign in with the second SIMKL account. Refresh the member's library. | Profile shows **Instance Member**, Settings is restricted to the admin, and the member sees their own titles. Revoking the member in Settings ends their session on their next protected request. |
| Layout and reconnect | Open the Android keyboard in search and chat, increase Android font size, and reopen key dialogs. Briefly disconnect the phone, then reconnect and retry. | Inputs and confirmation buttons remain reachable, a network failure keeps the existing sign-in, and the failed request can be retried after reconnection. |

## 4. Enable chat and voice separately

Configure [the conversation model and optional speech provider](../infra/README.md) on the backend. In this order:

1. Start a new conversation with a typed request for a movie or show. Check the waiting state and the response. When a result card appears, open its slide-up title preview and dismiss it. Check that the conversation remains in place.
2. Ask to add a specific title to the Watchlist or mark an exact available episode watched. When Milo offers a confirmation card, check the title and episode number, cancel once, then confirm a fresh proposal. Verify the actual SIMKL account. Model wording and whether it supplies a card can vary by request and provider.
3. Close and reopen the app. Reopen the thread in **Conversations**, then check that deleting a disposable thread removes it from the history.
4. With speech enabled, press the microphone, grant Android permission, record a short command, and check the transcript. Try read-aloud and **Stop** with the phone speaker. Repeat once with microphone permission denied and check that typing remains available.

## Repeatable check without live accounts

From the repository root, run the [fixture acceptance suite](ANDROID_RELEASE.md) on a dedicated emulator:

```bash
bash infra/acceptance.sh --android-serial emulator-5554
```

Use the actual serial from `adb devices`. The suite uninstalls Milo from that emulator during the run. It uses local fixtures for SIMKL and providers, so use the live checklist above to check real sign-in, poster artwork, provider responses, and device audio.
