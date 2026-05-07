# Milo

> 🖼️ **Logo placeholder** — add the Milo wordmark / icon here before final submission.
>
> 📦 **APK download placeholder** — add the signed Android APK link here once the release artifact is ready.

**Milo** is an Android-first, cross-media watch companion that helps people move from onboarding into curated discovery and title actions without losing taste context.

It is built to feel like a cinematic, taste-aware product rather than a generic tracker with chat bolted on. The current repo shows the main graded flow and the supporting app/backend plumbing, while staying honest about what is still partial.

---

## Quick facts

| Category | Details |
|---|---|
| **Platform** | Android-first Flutter app; iOS later |
| **Frontend** | Flutter, Riverpod, `go_router`, Dio |
| **Backend** | Go API |
| **Data** | PostgreSQL, Redis |
| **Integrations** | Google Sign-In, AniList, Trakt, TMDb |
| **Graded flow** | **Onboarding → Discover → Title actions** |
| **Live surfaces** | Onboarding/auth, Discover, Library, Profile, title detail/popup, provider linking, auth plumbing |
| **Chat status** | End-to-end chat runtime is live (typed runs/SSE, title cards, confirm cards) with a custom Milo chat shell |
| **Offline behavior** | Limited snapshot fallback exists in Discover/Profile/Library and relies on temporary storage |
| **Validation** | Flutter unit + widget tests exist under `app/test`; `flutter test` passes locally on the current tree |

> **Reality check:** this README describes the repo as it exists now, not the full AI target state. Where the product is still partial, it says so.

---

## Main graded flow

The submission-focused flow is intentionally narrow:

1. **Onboarding**
   - Google Sign-In and route gating
   - intent-based branching (`western_only`, `anime_only`, `mixed`)
   - provider linking when required by intent
2. **Discover**
   - a live, API-backed discovery surface
   - title cards, sectioned browsing, and reactive content entry points
3. **Title actions**
   - open the title detail / popup
   - take a supported action from the title surface
   - hand off into the right next step without losing context

This is the flow the repo is most ready to show in a grading/demo setting.

---

## What is implemented today

| Surface / capability | Current state |
|---|---|
| **Onboarding** | Real flow with auth gating and intent-based branching |
| **Discover** | Live feed surface backed by the API |
| **Title detail / popup** | Real app surface used from Discover and Library |
| **Title actions** | Present as a submission-ready user journey from Discover into title context |
| **Library** | Live synced history surface |
| **Profile** | Live backend-backed slice via `GET /api/v1/profile` |
| **Provider linking** | AniList / Trakt linking flows are wired into the app experience |
| **Auth plumbing** | Session / token plumbing and route gating are in place |
| **Chat** | Interactive UI shell exists, but the backend runtime is not yet end-to-end live |
| **Offline snapshot fallback** | Limited, temp-storage-based fallback exists in Discover/Profile/Library |

### Feature highlights

- **Intent-first onboarding** that routes users based on the selected content preference
- **Discover feed** that surfaces titles and meaningful entry points instead of a blank shell
- **Title detail / popup** interactions for quick context and actions
- **Library** for history and tracked titles
- **Profile** for connected providers and taste-summary presentation
- **Provider linking** for AniList and Trakt
- **App shell / routing / auth** built around the real mobile flow
- **Chat** is live end-to-end with a custom Milo chat shell (not `flutter_chat_ui`), typed run events, inline title cards, and durable confirm actions

---

## Meaningful extensions

These are the two repo-backed extension stories chosen for the submission narrative:

| Extension | Why it matters |
|---|---|
| **Durable taste memory / personalization** | Lets Milo learn explicit preferences over time so recommendations and follow-ups feel continuous instead of session-bound |
| **Provider-linked cross-platform watch history integration** | Unifies anime and western watch history across AniList / Trakt so the product can understand a user's full watch identity |

These are the strongest extensions because they build directly on the current product shape: a taste-aware companion that spans multiple media ecosystems.

---

## Setup

### Prerequisites

| Tool | Notes |
|---|---|
| **Flutter SDK** | 3.11+ |
| **Go** | 1.22+ |
| **Docker + Docker Compose** | For PostgreSQL and Redis |
| **Task** | Recommended for API commands |
| **Android Studio / Android SDK** | For emulator or device runs |
| **Google Cloud OAuth credentials** | Required for Google Sign-In |

### Backend / infra startup order

1. **Create the Docker infra env file**

   ```bash
   cp infra/.env.example infra/.env
   ```

2. **Fill required backend values**

   Minimum required values include:
   - `POSTGRES_PASSWORD`
   - `GOOGLE_CLIENT_ID` *(use the **Web Application** client ID, not the Android client ID)*
   - `JWT_SECRET`
   - `TOKEN_ENCRYPT_KEY`
   - `TMDB_API_KEY`

   Common feature-dependent values:
   - `ANILIST_CLIENT_ID`, `ANILIST_CLIENT_SECRET`
   - `TRAKT_CLIENT_ID`, `TRAKT_CLIENT_SECRET`
   - `BRAVE_SEARCH_API_KEY` *(enables agent `web_search` for current/external facts)*

3. **Start PostgreSQL, Redis, and the API with Docker**

   ```bash
   cd infra
   docker compose pull api
   docker compose up -d
   ```

4. **Run database migrations**

   ```bash
   cd infra
   docker compose run --rm api migrate up
   ```

5. **Check the API**

   ```bash
   curl http://localhost:7007/health
   curl http://localhost:7007/ready
   ```

   For homelab hosting, point Cloudflare Tunnel at `http://localhost:7007` for `milo-api.vasujain.me`. See `infra/README.md` for full Docker, tunnel, backup, and restore docs.

### App startup

```bash
cd app
flutter pub get
flutter run --dart-define=GOOGLE_WEB_CLIENT_ID=your-web-client-id.apps.googleusercontent.com
```

### Env / build-time define notes

The Flutter app reads host settings from build-time defines:

- `GOOGLE_WEB_CLIENT_ID` — required for Google Sign-In at build time
- `API_BASE_URL` — full override for the backend URL
- `API_PORT` — defaults to `8080`
- `ANDROID_DEVICE_HOST` — required when running on a **physical Android device** and the backend is on your laptop LAN

Examples:

```bash
# Android emulator
flutter run --dart-define=GOOGLE_WEB_CLIENT_ID=your-web-client-id.apps.googleusercontent.com

# Physical Android device on the same network
flutter run --dart-define=GOOGLE_WEB_CLIENT_ID=your-web-client-id.apps.googleusercontent.com --dart-define=ANDROID_DEVICE_HOST=192.168.1.42

# Full backend override if needed
flutter run --dart-define=GOOGLE_WEB_CLIENT_ID=your-web-client-id.apps.googleusercontent.com --dart-define=API_BASE_URL=http://192.168.1.42:7007

# Homelab / Cloudflare Tunnel
flutter run --dart-define=GOOGLE_WEB_CLIENT_ID=your-web-client-id.apps.googleusercontent.com --dart-define=API_BASE_URL=https://milo-api.vasujain.me
```

## Release automation

- `VERSION` is source of truth for releases.
- Push a change to `VERSION` on `main`.
- GitHub Actions builds and pushes multi-arch images to `ghcr.io/vasujain275/milo`.
- Published tags: `ghcr.io/vasujain275/milo:<version>` and `ghcr.io/vasujain275/milo:latest`.
- GitHub Actions also builds a signed Android release APK with `GOOGLE_WEB_CLIENT_ID` and `API_BASE_URL` from repo secrets.
- The workflow creates or updates the matching git tag and GitHub Release, then attaches the APK.

Required repo secrets:

- `GOOGLE_WEB_CLIENT_ID`
- `API_BASE_URL`
- `ANDROID_KEYSTORE_BASE64`
- `ANDROID_KEYSTORE_PASSWORD`
- `ANDROID_KEY_ALIAS`
- `ANDROID_KEY_PASSWORD`

See `docs/ANDROID_RELEASE.md` for keystore generation and Google Cloud Console setup.

### Android emulator / device host notes

- **Android emulator** uses `http://10.0.2.2:8080` by default
- **Android physical device** should point at your laptop's LAN IP via `ANDROID_DEVICE_HOST`
- **Web and iOS simulator** use `http://localhost:8080`

> **Tip:** if your device can reach the backend but requests still fail, double-check that the API is listening on the host IP you passed to the app.

---

## Screenshots

> 🖼️ Replace the placeholders below with final submission screenshots.

| Placeholder | Caption |
|---|---|
| `TODO: add screenshot` | **Onboarding / Auth** — first launch, Google Sign-In, and intent selection |
| `TODO: add screenshot` | **Discover** — the main graded surface users arrive at after onboarding |
| `TODO: add screenshot` | **Title actions** — title detail / popup and the primary action path |
| `TODO: add screenshot` | **Library / Profile** — history, connected providers, and taste summary |

---

## Architecture

> 🧩 **Architecture diagram placeholder** — insert the final system diagram here.

### Current reality summary

Milo currently has two live runtimes:

- **Flutter app** in `app/`
- **Go API** in `api/`

The live shape is:

```text
Flutter App
  -> Go API
       -> PostgreSQL
       -> Redis
       -> Google / AniList / Trakt / TMDb
```

### What to understand from the current build

- the mobile app owns the visible onboarding, Discover, Library, Profile, and title-detail experiences
- the Go API owns auth, sessions, provider integration, data persistence, and product-state reads
- chat runtime is live; behavior quality still depends on model/tool compliance, and stronger enforcement may still be added for edge cases
- offline support is intentionally limited and snapshot-based rather than a full local-first architecture

---

## Testing and validation

Current validation evidence is the Flutter test suite under `app/test`.

### What currently exists

- unit tests for core parsing, title detail parsing, Discover models, and Library models
- widget tests for Google sign-in button, Discover screen states, and Profile screen states
- local pass reported for `flutter test` on the current tree

### Recommended command

```bash
cd app
flutter test
```

> **Note:** integration tests are not part of the current evidence base for this slice.

---

## AI usage disclosure

This project includes an explicit AI usage disclosure here:

- [`docs/ai-usage-disclosure.md`](docs/ai-usage-disclosure.md)

That document explains the tools used, the scope of assistance, and the fact that human review remained in control.

---

## Known limitations / current scope

This section is intentionally honest so the README does not overstate maturity.

- **Chat quality guardrails are still evolving** — runtime is live, but strict tool-use enforcement and broader smoke coverage should keep improving
- **Offline behavior is limited** — snapshot fallback exists in Discover/Profile/Library, but it is temporary-storage based, not durable local persistence
- **APK link is still a placeholder** — add the signed Android artifact when it is produced
- **Screenshots are still placeholders here** — the README is ready for final image insertion
- **Architecture diagram is still a placeholder** — add the final diagram before submission if one is available

---

## Deeper docs

If you want more detail than the README, start here:

- [`docs/ARCHITECTURE.md`](docs/ARCHITECTURE.md) — current system reality and service boundaries
- [`docs/DEVELOPMENT.md`](docs/DEVELOPMENT.md) — full local setup and environment guidance
- [`docs/CHAT_EXPERIENCE.md`](docs/CHAT_EXPERIENCE.md) — chat UX and run model target state
- [`docs/DISCOVER_SURFACE.md`](docs/DISCOVER_SURFACE.md) — Discover behavior and product role
- [`docs/MOBILE.md`](docs/MOBILE.md) — mobile architecture and routing stance
- [`docs/screens/SCREENS.md`](docs/screens/SCREENS.md) — screen inventory and implementation map
- [`docs/ai-usage-disclosure.md`](docs/ai-usage-disclosure.md) — AI usage disclosure
