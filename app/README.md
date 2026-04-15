# Milo App

Flutter frontend for Milo.

## Active scope

- Chat: still fake/in-memory, wired through the app shell
- Discover: live API-backed feed and title actions
- Library: live synced history view
- Profile: live backend-backed slice via `GET /api/v1/profile`
- Search / title detail: live app surfaces used by Discover and Library

## Notes

- Uses the existing API/auth/provider plumbing
- Onboarding still gates shell access by intent and AniList connection rules
- Frontend and docs only

## Local backend for Android

Backend host is selected automatically in debug builds:

- Android emulator uses `http://10.0.2.2:8080`
- Android physical device uses `http://<ANDROID_DEVICE_HOST>:8080`
- Web and iOS simulator use `http://localhost:8080`

Set your laptop LAN IP when running on a real Android device:

```bash
flutter run --dart-define=ANDROID_DEVICE_HOST=192.168.1.42
```

Optional overrides:

- `API_BASE_URL` (full override, e.g. `http://192.168.1.42:8080`)
- `API_PORT` (defaults to `8080`)
