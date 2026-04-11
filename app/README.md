# Milo App

Flutter frontend for Milo.

## Active scope

- Chat: bounded slice implemented
- Profile: real backend-backed slice in progress via `GET /api/v1/profile`
- Discover: deferred for now
- Library: not in active scope
- Search / title detail: deferred

## Notes

- Uses the existing API/auth/provider plumbing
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
