<div align="center">
  <img src="app/assets/images/milo_appicon.png" alt="Milo app icon" width="132" />

  # Milo

  **Cinematic watch companion for movies, shows, and anime.**

  <p>
    <a href="https://github.com/vasujain275/milo/releases/latest">
      <img alt="Download latest Android APK" src="https://img.shields.io/badge/Download-Android%20APK-00C853?style=for-the-badge&logo=android&logoColor=white" />
    </a>
    <a href="https://github.com/vasujain275/milo/releases/latest">
      <img alt="GitHub release" src="https://img.shields.io/github/v/release/vasujain275/milo?style=for-the-badge&logo=github&label=Latest%20Release" />
    </a>
  </p>

  <p>
    <img alt="Tech stack" src="https://skillicons.dev/icons?i=flutter,dart,go,postgres,redis,docker,githubactions" />
  </p>
</div>

---

## Download

Get the signed Android APK from the latest GitHub Release:

<div align="center">
  <a href="https://github.com/vasujain275/milo/releases/latest">
    <img alt="Download Milo Android APK" src="https://img.shields.io/badge/Download%20Milo-Latest%20APK-111827?style=for-the-badge&logo=android&logoColor=3DDC84" />
  </a>
</div>

Release automation attaches the APK as:

```text
milo-android-<VERSION>.apk
```

Current version source: [`VERSION`](VERSION). Example for this tree: `milo-android-v0.2.1.apk`.

---

## What Milo does

**Milo** is an Android-first, cross-media watch companion. It helps people move from onboarding into curated discovery, title context, provider linking, and watch actions without losing taste context.

It is built to feel cinematic and personal, not like a generic tracker with chat bolted on.

### Main demo flow

```text
Onboarding → Discover → Title detail / popup → Title action
```

- **Onboarding** — Google Sign-In, intent selection, provider-aware route gating
- **Discover** — live API-backed feed and title cards
- **Title actions** — open title detail, inspect context, continue into supported action
- **Library/Profile** — synced history, linked providers, taste summary
- **Chat shell** — custom Milo chat UI with typed run events, title cards, and confirm cards

> Reality check: this README describes the current repo, not every future AI-product target.

---

## Tech stack

| Layer | Tools |
|---|---|
| **Mobile app** | Flutter, Dart, Riverpod, `go_router`, Dio |
| **Backend** | Go API |
| **Data** | PostgreSQL, Redis |
| **Auth / providers** | Google Sign-In, AniList, Trakt |
| **Media data** | TMDb |
| **Infra** | Docker Compose, GHCR images |
| **Release** | GitHub Actions, signed Android APK on GitHub Releases |
| **Tests** | Flutter unit + widget tests |

---

## Current product surface

| Surface / capability | Current state |
|---|---|
| **Onboarding** | Real flow with auth gating and intent-based branching |
| **Discover** | Live feed surface backed by the API |
| **Title detail / popup** | Real app surface used from Discover and Library |
| **Title actions** | Submission-ready journey from Discover into title context |
| **Library** | Live synced history surface |
| **Profile** | Backend-backed slice via `GET /api/v1/profile` |
| **Provider linking** | AniList / Trakt flows wired into app experience |
| **Auth plumbing** | Session / token plumbing and route gating are in place |
| **Chat** | Custom shell with typed events, inline title cards, and durable confirm actions |
| **Offline fallback** | Limited snapshot fallback in Discover/Profile/Library |

---

## Architecture

```text
Flutter app (app/)
  └── Go API (api/)
        ├── PostgreSQL
        ├── Redis
        ├── Google OAuth
        ├── AniList / Trakt
        └── TMDb
```

The app owns the visible mobile experience. The API owns auth, sessions, provider integration, persistence, and product-state reads.

---

## Setup

### Prerequisites

| Tool | Notes |
|---|---|
| **Flutter SDK** | 3.11+ |
| **Go** | 1.22+ |
| **Docker + Docker Compose** | PostgreSQL and Redis |
| **Task** | Recommended for API commands |
| **Android Studio / Android SDK** | Emulator or device runs |
| **Google Cloud OAuth credentials** | Required for Google Sign-In |

### Start backend / infra

```bash
cp infra/.env.example infra/.env
```

Fill required values in `infra/.env`:

- `POSTGRES_PASSWORD`
- `GOOGLE_CLIENT_ID` — use the **Web Application** client ID
- `JWT_SECRET`
- `TOKEN_ENCRYPT_KEY`
- `TMDB_API_KEY`

Optional provider/tool values:

- `ANILIST_CLIENT_ID`, `ANILIST_CLIENT_SECRET`
- `TRAKT_CLIENT_ID`, `TRAKT_CLIENT_SECRET`
- `TAVILY_API_KEY`

Run services:

```bash
cd infra
docker compose pull api
docker compose up -d
docker compose run --rm api migrate up
```

Check health:

```bash
curl http://localhost:7007/health
curl http://localhost:7007/ready
```

### Run app

```bash
cd app
flutter pub get
flutter run --dart-define=GOOGLE_WEB_CLIENT_ID=your-web-client-id.apps.googleusercontent.com
```

Useful build-time defines:

| Define | Purpose |
|---|---|
| `GOOGLE_WEB_CLIENT_ID` | Required for Google Sign-In |
| `API_BASE_URL` | Full backend URL override |
| `API_PORT` | Defaults to `8080` |
| `ANDROID_DEVICE_HOST` | Laptop LAN IP for physical Android devices |

Examples:

```bash
# Android emulator
flutter run --dart-define=GOOGLE_WEB_CLIENT_ID=your-web-client-id.apps.googleusercontent.com

# Physical Android device
flutter run \
  --dart-define=GOOGLE_WEB_CLIENT_ID=your-web-client-id.apps.googleusercontent.com \
  --dart-define=ANDROID_DEVICE_HOST=192.168.1.42

# Full backend override
flutter run \
  --dart-define=GOOGLE_WEB_CLIENT_ID=your-web-client-id.apps.googleusercontent.com \
  --dart-define=API_BASE_URL=http://192.168.1.42:7007
```

---

## Release automation

- `VERSION` is the release source of truth.
- Push a `VERSION` change on `main`.
- GitHub Actions builds and publishes API images to `ghcr.io/vasujain275/milo`.
- GitHub Actions builds a signed Android release APK.
- Workflow creates/updates the matching git tag and GitHub Release.
- Release asset name is `milo-android-<VERSION>.apk`.

Required repo secrets:

- `GOOGLE_WEB_CLIENT_ID`
- `API_BASE_URL`
- `ANDROID_KEYSTORE_BASE64`
- `ANDROID_KEYSTORE_PASSWORD`
- `ANDROID_KEY_ALIAS`
- `ANDROID_KEY_PASSWORD`

See [`docs/ANDROID_RELEASE.md`](docs/ANDROID_RELEASE.md) for keystore and Google Cloud setup.

---

## Testing

```bash
cd app
flutter test
```

Current test coverage includes core parsing, Discover models, Library models, Google sign-in button states, Discover screen states, and Profile screen states.

---

## Known limitations

- Chat runtime exists, but quality guardrails still need more hardening.
- Offline behavior is snapshot-based, not full local-first persistence.
- Screenshots and final architecture diagram are not embedded yet.

---

## Deeper docs

- [`docs/ARCHITECTURE.md`](docs/ARCHITECTURE.md) — system boundaries
- [`docs/DEVELOPMENT.md`](docs/DEVELOPMENT.md) — local setup
- [`docs/CHAT_EXPERIENCE.md`](docs/CHAT_EXPERIENCE.md) — chat UX/run model
- [`docs/DISCOVER_SURFACE.md`](docs/DISCOVER_SURFACE.md) — Discover behavior
- [`docs/MOBILE.md`](docs/MOBILE.md) — mobile architecture
- [`docs/screens/SCREENS.md`](docs/screens/SCREENS.md) — screen inventory
- [`docs/ai-usage-disclosure.md`](docs/ai-usage-disclosure.md) — AI usage disclosure
