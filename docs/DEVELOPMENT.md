# Milo Development Guide

Unified development guide for the Milo Flutter mobile app and its Go backend API.

---

## 1. Overview

This guide covers local development setup for both:
- **Flutter mobile app** (`/app`) — Cross-platform mobile client (Android/iOS)
- **Go backend API** (`/api`) — RESTful API server with PostgreSQL and Redis

The mobile app communicates with the backend for authentication, data sync, and provider integrations (AniList, Trakt).

---

## 2. Prerequisites

| Tool | Version | Purpose |
|------|---------|---------|
| **Flutter SDK** | 3.11+ | Mobile app framework |
| **Android Studio** | Latest | Android development, AVD management |
| **Go** | 1.22+ | Backend API runtime |
| **Task** | 3.x | Task runner (replaces Make) |
| **Docker & Docker Compose** | Latest | PostgreSQL + Redis (or install natively) |
| **keytool** | (JDK bundled) | Generate SHA-1 fingerprints for Google OAuth |

### Verify Installation

```bash
# Flutter
flutter doctor

# Go
go version

# Task
task --version

# Docker
docker --version
docker compose version
```

**Expected**: `flutter doctor` shows no critical issues, Go ≥ 1.22, Docker Compose ≥ 2.x.

---

## 3. Google Cloud Project Setup

Google Sign-In requires a Google Cloud project with OAuth credentials.

### 3.1 Create Project

1. Go to [console.cloud.google.com](https://console.cloud.google.com)
2. Click **Select a project** → **New Project**
3. Enter project name (e.g., "Milo")
4. Click **Create**
5. **Note your Project ID** (shown under the project name)

### 3.2 Configure OAuth Consent Screen

1. Navigate to **APIs & Services → OAuth consent screen**
2. Choose **User Type**:
   - **External**: Public apps (anyone with Google account)
   - **Internal**: Workspace-only (requires Google Workspace)
3. Click **Create**
4. Fill in required fields:
   - **App name**: `Milo`
   - **User support email**: Your email
   - **Developer contact information**: Your email
5. Click **Save and Continue**
6. **Scopes**: Add the following:
   - `openid`
   - `email`
   - `profile`
7. Click **Save and Continue**
8. **Test users** (during development):
   - Add Google accounts you'll use for testing
   - Required while app is in "Testing" status
9. Click **Save and Continue** → **Back to Dashboard**

### 3.3 Create OAuth Credentials

You need **TWO** OAuth clients: one for backend verification, one for Android.

#### A. Web Application Client (for backend verification)

1. Go to **APIs & Services → Credentials**
2. Click **Create Credentials → OAuth client ID**
3. Application type: **Web application**
4. Name: `Milo Backend`
5. **Authorized redirect URIs**: Leave empty (not needed for token verification)
6. Click **Create**
7. **Copy the Client ID** (format: `xxxxx.apps.googleusercontent.com`)
   - This goes in backend `.env` as `GOOGLE_CLIENT_ID`
8. Click **OK**

#### B. Android Client

1. Click **Create Credentials → OAuth client ID** again
2. Application type: **Android**
3. Name: `Milo Android`
4. **Package name**: `me.vasujain.milo`
5. **SHA-1 certificate fingerprint**: See section 4 below
6. Click **Create**

**Note**: Android OAuth clients don't have a client secret — they only register your app's identity (package name + SHA-1).

### 3.4 Understanding the Client ID Flow

This architecture follows Google's recommended pattern:

1. **Android app** uses the **Android client** to sign in with Google
2. Google returns an **ID token** to the app
3. The ID token's `aud` (audience) claim contains the **Web client ID**
4. App sends the ID token to the **backend**
5. **Backend** verifies the token using the **Web client ID** as the audience

**Why two clients?**
- **Android client**: Allows the app to initiate Google Sign-In
- **Web client**: Backend uses this to verify tokens are legitimate

**Config Summary**:
- Mobile app: Uses Android client (automatic via `google_sign_in` package)
- Backend `.env`: Set `GOOGLE_CLIENT_ID` to the **Web client ID**

---

## 4. SHA-1 Fingerprint Setup

Google OAuth for Android requires registering your app's signing certificate fingerprint.

### 4.1 Debug Keystore (Development)

For local development, use the debug keystore:

```bash
# macOS/Linux
keytool -list -v -keystore ~/.android/debug.keystore -alias androiddebugkey -storepass android -keypass android

# Windows
keytool -list -v -keystore %USERPROFILE%\.android\debug.keystore -alias androiddebugkey -storepass android -keypass android
```

**Output**:
```
Certificate fingerprints:
         SHA1: A1:B2:C3:D4:E5:F6:...
         SHA256: ...
```

**Copy the SHA-1 fingerprint** (format: `A1:B2:C3:...`).

### 4.2 Release Keystore (Production)

For release builds, generate a release keystore:

```bash
keytool -list -v -keystore /path/to/release.keystore -alias your-alias
# Enter keystore password when prompted
```

Copy the SHA-1 from the output.

### 4.3 Google Play App Signing

If using **Google Play App Signing**, there are **TWO** fingerprints:

1. **Upload key** (your local keystore) — signs the APK you upload to Play Console
2. **App signing key** (Google's key) — signs the APK users download from Play Store

**For OAuth, register the fingerprint that signs the APK users install:**
- **During internal testing**: Use **upload key SHA-1**
- **After Play release**: Use **app signing key SHA-1** (found in Play Console)

To get the app signing key SHA-1:
1. Go to [Play Console](https://play.google.com/console)
2. Select your app → **Release → Setup → App signing**
3. Copy the **SHA-1 certificate fingerprint** under "App signing key certificate"

### 4.4 Register SHA-1 in Google Cloud

1. Go to [console.cloud.google.com](https://console.cloud.google.com)
2. Navigate to **APIs & Services → Credentials**
3. Find your **Android OAuth client** (`Milo Android`)
4. Click the **pencil icon** to edit
5. Paste the SHA-1 fingerprint into the **SHA-1 certificate fingerprint** field
6. Click **Save**

**Important**: Register **BOTH** debug and release SHA-1s during development:
- Debug SHA-1: For testing on emulator/device via Android Studio
- Release SHA-1: For release builds

---

## 5. Backend API Setup

The Go backend provides authentication, data storage, and provider integrations.

### 5.1 Infrastructure (PostgreSQL + Redis)

#### Option A: Docker Compose (Recommended)

```bash
cd api

# Create docker-compose.yaml if it doesn't exist:
cat > docker-compose.yaml << 'EOF'
version: '3.8'

services:
  postgres:
    image: postgres:16-alpine
    container_name: milo-postgres
    environment:
      POSTGRES_USER: milo
      POSTGRES_PASSWORD: milo
      POSTGRES_DB: milo
    ports:
      - "5432:5432"
    volumes:
      - postgres_data:/var/lib/postgresql/data
    healthcheck:
      test: ["CMD-SHELL", "pg_isready -U milo"]
      interval: 10s
      timeout: 5s
      retries: 5

  redis:
    image: redis:7-alpine
    container_name: milo-redis
    ports:
      - "6379:6379"
    volumes:
      - redis_data:/data
    healthcheck:
      test: ["CMD", "redis-cli", "ping"]
      interval: 10s
      timeout: 5s
      retries: 5

volumes:
  postgres_data:
  redis_data:
EOF

# Start services
docker compose up -d

# Verify services are running
docker compose ps

# Check logs
docker compose logs -f
```

**Expected**: Both services show status `Up (healthy)`.

#### Option B: Native Installation

Install PostgreSQL and Redis natively:

**PostgreSQL 14+**:
- macOS: `brew install postgresql@16`
- Ubuntu: `sudo apt install postgresql-16`
- Create database and user:
  ```sql
  CREATE DATABASE milo;
  CREATE USER milo WITH PASSWORD 'milo';
  GRANT ALL PRIVILEGES ON DATABASE milo TO milo;
  ```

**Redis 7+**:
- macOS: `brew install redis`
- Ubuntu: `sudo apt install redis`
- Start: `redis-server` or `brew services start redis`

### 5.2 Environment Configuration

```bash
cd api

# Copy example environment file
cp .env.example .env
```

Edit `.env` with your configuration:

```env
# Server
PORT=8080
ENV=development

# Database
DATABASE_URL=postgres://milo:milo@localhost:5432/milo?sslmode=disable

# Redis
REDIS_URL=redis://localhost:6379

# Google Auth - USE WEB CLIENT ID (not Android client)
GOOGLE_CLIENT_ID=your-web-client-id.apps.googleusercontent.com

# JWT - Generate a secure 32+ character secret
JWT_SECRET=your-secret-at-least-32-characters-long

# Token Encryption - For provider OAuth tokens (AniList, Trakt)
TOKEN_ENCRYPT_KEY=another-32-char-secret-for-encryption

# Optional: Provider OAuth (AniList/Trakt)
ANILIST_CLIENT_ID=
ANILIST_CLIENT_SECRET=
TRAKT_CLIENT_ID=
TRAKT_CLIENT_SECRET=
```

**Generate secrets**:
```bash
# JWT_SECRET (32+ characters)
openssl rand -base64 32

# TOKEN_ENCRYPT_KEY (32+ characters)
openssl rand -base64 32
```

**Critical**: `GOOGLE_CLIENT_ID` must be the **Web Application client ID** from section 3.3.A, NOT the Android client.

### 5.3 Run Migrations

```bash
cd api

# Run all pending migrations
task migrate:up

# Verify migration status
task migrate:status
```

**Expected**: Migrations apply successfully, database tables created.

### 5.4 Start Development Server

```bash
cd api

# Option 1: Hot reload (requires air - install via `go install github.com/cosmtrek/air@latest`)
task dev

# Option 2: Build and run
task run

# Option 3: Run directly
go run cmd/api/main.go
```

**Expected output**:
```
Starting Milo API Server...
Environment: development
Port: 8080
Server is running on :8080
```

API is now available at `http://localhost:8080`.

### 5.5 Verify Backend Health

```bash
# Health check
curl http://localhost:8080/health

# Expected response:
# {"success":true,"data":{"service":"milo-api","status":"healthy"}}

# Readiness check (DB + Redis)
curl http://localhost:8080/ready

# Expected response:
# {"success":true,"data":{"database":"ok","redis":"ok"}}
```

### 5.6 API Endpoints Reference

| Endpoint | Method | Auth | Description |
|----------|--------|------|-------------|
| `/health` | GET | No | Health check |
| `/ready` | GET | No | Readiness check (DB + Redis) |
| `/api/v1/auth/google` | POST | No | Exchange Google ID token for JWT |
| `/api/v1/auth/refresh` | POST | No | Refresh access token |
| `/api/v1/auth/logout` | POST | Yes | Logout current session |
| `/api/v1/auth/logout-all` | POST | Yes | Logout all devices |

**Auth header format**: `Authorization: Bearer <access_token>`

### 5.7 Useful Task Commands

```bash
cd api

# List all available tasks
task

# Development
task dev              # Hot reload development server (requires air)
task build            # Build binary to bin/api
task run              # Build and run

# Testing
task test             # Run all tests
task test:coverage    # Run tests with coverage report
task lint             # Run golangci-lint

# Database
task migrate:up       # Run pending migrations
task migrate:down     # Rollback last migration
task migrate:status   # Show migration status
task migrate:create   # Create new migration (NAME=description)

# Docker
task docker:up        # Start Docker services (postgres + redis)
task docker:down      # Stop Docker services
task docker:logs      # Show Docker logs

# Cleanup
task clean            # Remove build artifacts
```

---

## 6. Android Emulator Setup

The Android emulator provides a virtual device for testing.

### 6.1 Create AVD (Android Virtual Device)

1. Open **Android Studio**
2. Go to **Tools → Device Manager** (or toolbar icon)
3. Click **Create Device**
4. **Select Hardware**:
   - Choose a phone profile (e.g., **Pixel 7**, **Pixel 8**)
   - Click **Next**
5. **Select System Image**:
   - **Recommended**: API 34 (Android 14)
   - **Important**: Select **Google APIs** variant (NOT "Google Play" or vanilla AOSP)
   - Architecture: **x86_64** (Intel/AMD) or **arm64** (Apple Silicon)
   - Click **Download** if not installed
   - Click **Next**
6. **Configure AVD**:
   - AVD Name: `Pixel_7_API_34`
   - Startup orientation: Portrait
   - RAM: **2-4 GB**
   - Internal Storage: **2 GB+**
   - Graphics: **Hardware - GLES 2.0**
   - Click **Finish**

**Why Google APIs variant?**
- Required for Google Sign-In (includes Google Play Services)
- "Google Play" variant is for production testing only
- Vanilla AOSP lacks Google Play Services

### 6.2 Launch Emulator

```bash
# List available emulators
flutter emulators

# Launch a specific emulator
flutter emulators --launch Pixel_7_API_34

# Or launch from Android Studio Device Manager (click play icon)
```

**Verify emulator is running**:
```bash
adb devices
# Expected: emulator-5554	device

flutter devices
# Expected: Shows emulator in list
```

### 6.3 Network: Emulator → Host

The Android emulator uses **special IP addresses** to reach the host machine:

| Address | Resolves To |
|---------|-------------|
| `10.0.2.2` | Host machine's `localhost` |
| `10.0.2.1` | Router/gateway |
| `127.0.0.1` | Emulator's own loopback (NOT host) |

**Important**: To access the backend API from the emulator, use `http://10.0.2.2:8080`.

The app's `ApiClient` automatically uses `10.0.2.2` when running on Android emulator.

**Verify connectivity**:
```bash
# On emulator, test connection to host
adb shell curl http://10.0.2.2:8080/health
```

---

## 7. Flutter App Setup

### 7.1 Install Dependencies

```bash
cd app

# Get Flutter packages
flutter pub get
```

### 7.2 Generate Code

The app uses code generation for:
- **Freezed**: Immutable models
- **json_serializable**: JSON serialization
- **Drift**: SQLite database

```bash
# Generate code
dart run build_runner build --delete-conflicting-outputs

# Or watch mode (auto-regenerate on file changes)
dart run build_runner watch --delete-conflicting-outputs
```

**Expected**: Generates `*.g.dart` and `*.freezed.dart` files.

### 7.3 Run the App

The app requires the **Web Client ID** (from section 3.3A) to be passed at build time:

```bash
# List connected devices
flutter devices

# Run on default device (replace with your Web Client ID)
flutter run --dart-define=GOOGLE_WEB_CLIENT_ID=your-web-client-id.apps.googleusercontent.com

# Run on specific device
flutter run -d emulator-5554 --dart-define=GOOGLE_WEB_CLIENT_ID=your-web-client-id.apps.googleusercontent.com

# Run in release mode (optimized, no debugging)
flutter run --release --dart-define=GOOGLE_WEB_CLIENT_ID=your-web-client-id.apps.googleusercontent.com
```

**Tip**: Create a shell alias or script to avoid typing the long command:

```bash
# Add to ~/.bashrc or ~/.zshrc
alias milo-run='cd /path/to/milo/app && flutter run --dart-define=GOOGLE_WEB_CLIENT_ID=your-web-client-id.apps.googleusercontent.com'
```

**Expected**: App builds successfully and launches on emulator.

### 7.4 Hot Reload & Restart

While `flutter run` is active:

| Key | Action |
|-----|--------|
| `r` | **Hot reload** (fast, preserves state) |
| `R` | **Hot restart** (full restart, resets state) |
| `q` | **Quit** (stop app) |
| `d` | Open **DevTools** (debugging, profiler) |
| `h` | **Help** (show all commands) |

---

## 8. Testing the Auth Flow

Step-by-step verification of Google Sign-In:

### Step 1: Backend Running

```bash
curl http://localhost:8080/health
```

**Expected**: `{"success":true,"data":{"service":"milo-api","status":"healthy"}}`

### Step 2: Emulator Connected

```bash
flutter devices
```

**Expected**: Emulator listed (e.g., `emulator-5554`).

### Step 3: Emulator Can Reach Backend

From the running app, check **Logcat** (Android Studio) or terminal for API calls:

```
[dio] Request: GET http://10.0.2.2:8080/health
[dio] Response: 200 OK
```

Or test manually:
```bash
adb shell curl http://10.0.2.2:8080/health
```

### Step 4: Google Sign-In Configured

Verify:
- [ ] SHA-1 fingerprint registered in Google Cloud Console (section 4.4)
- [ ] Package name is `me.vasujain.milo` (matches OAuth Android client)
- [ ] Emulator uses **Google APIs** system image (not AOSP)
- [ ] `GOOGLE_CLIENT_ID` in `api/.env` is the **Web client ID**
- [ ] App launched with `--dart-define=GOOGLE_WEB_CLIENT_ID=...` (same Web client ID)

### Step 5: Test Sign-In

1. Launch the app on emulator
2. Tap **Sign in with Google** button
3. Google Sign-In flow appears (account picker or login)
4. Select/sign in with a Google account
5. Check **backend logs** for:
   ```
   [INFO] Received Google Sign-In request
   [INFO] Token verified successfully for user: user@example.com
   [INFO] Session created: <session_id>
   ```
6. App receives access/refresh tokens and navigates to home screen

**Success**: User is signed in, app shows authenticated content.

---

## 9. Troubleshooting

### Connection Refused on API Calls

**Symptom**: App shows "Connection refused" or "Network error".

**Fixes**:
1. Verify backend is running:
   ```bash
   curl http://localhost:8080/health
   ```
2. Check emulator uses `10.0.2.2` (automatic in `ApiClient`):
   - Look for `http://10.0.2.2:8080` in logs
3. Verify `network_security_config.xml` allows cleartext HTTP to `10.0.2.2`:
   - File: `app/android/app/src/debug/res/xml/network_security_config.xml`
   - Should include `<domain includeSubdomains="true">10.0.2.2</domain>`
4. Check firewall settings (allow port 8080)

### Google Sign-In Fails

**Symptom**: Sign-in button does nothing, or error "PlatformException(sign_in_failed)".

**Fixes**:
1. Verify SHA-1 fingerprint registered in Google Cloud Console:
   - Run `keytool` command from section 4.1
   - Compare with registered SHA-1 in Google Cloud Console
2. Check package name matches: `me.vasujain.milo`
   - File: `app/android/app/build.gradle` → `applicationId`
3. Use **Google APIs** emulator image (not vanilla AOSP):
   - Recreate AVD with Google APIs system image
4. Check `GOOGLE_CLIENT_ID` in `api/.env` is the **Web client ID**:
   - Format: `xxxxx.apps.googleusercontent.com`
5. Check backend logs for token verification errors:
   ```bash
   docker compose logs -f | grep ERROR
   ```

### Emulator Not Detected

**Symptom**: `flutter devices` doesn't show emulator.

**Fixes**:
```bash
# Restart ADB server
adb kill-server && adb start-server

# List devices
adb devices

# Check Flutter sees it
flutter devices

# If still not visible, restart emulator
```

### Build Fails After Dependency Changes

**Symptom**: Build errors after `flutter pub get` or updating `pubspec.yaml`.

**Fixes**:
```bash
# Clean build cache
flutter clean

# Reinstall dependencies
flutter pub get

# Regenerate code
dart run build_runner build --delete-conflicting-outputs

# Try building again (with your Web Client ID)
flutter run --dart-define=GOOGLE_WEB_CLIENT_ID=...
```

### Database Connection Failed

**Symptom**: Backend logs show "failed to connect to database".

**Fixes**:
```bash
# Check Postgres is running
docker compose ps
# Expected: postgres service shows "Up (healthy)"

# Or test directly
pg_isready -h localhost -p 5432

# Test connection string
psql postgres://milo:milo@localhost:5432/milo

# Check logs
docker compose logs postgres
```

### Redis Connection Failed

**Symptom**: Backend logs show "failed to connect to redis".

**Fixes**:
```bash
# Check Redis is running
docker compose ps
# Expected: redis service shows "Up (healthy)"

# Test connection
redis-cli -h localhost -p 6379 ping
# Expected: PONG

# Check logs
docker compose logs redis
```

---

## 10. Project Structure

```
milo/
├── api/                          # Go backend API
│   ├── cmd/
│   │   └── api/
│   │       └── main.go          # Entry point, DI wiring
│   ├── internal/
│   │   ├── auth/                # Google OAuth, JWT, sessions
│   │   │   ├── service.go       # Auth business logic
│   │   │   ├── jwt.go           # JWT generation/validation
│   │   │   └── google.go        # Google Sign-In verification
│   │   ├── providers/           # AniList/Trakt OAuth
│   │   │   ├── anilist/
│   │   │   └── trakt/
│   │   ├── adapters/
│   │   │   └── postgres/        # Database layer (SQLC)
│   │   │       ├── queries.sql  # SQL queries
│   │   │       └── *.sql.go     # Generated code
│   │   ├── handlers/            # HTTP handlers
│   │   ├── middleware/          # Auth, logging, CORS
│   │   └── models/              # Domain models
│   ├── migrations/              # SQL migrations
│   ├── Taskfile.yaml            # Task commands
│   ├── .env.example             # Environment template
│   └── docker-compose.yaml      # PostgreSQL + Redis
│
├── app/                          # Flutter mobile app
│   ├── android/                 # Android native code
│   │   └── app/src/
│   │       ├── main/            # Production config
│   │       │   ├── AndroidManifest.xml
│   │       │   └── res/
│   │       └── debug/           # Debug config (cleartext HTTP)
│   │           ├── AndroidManifest.xml
│   │           └── res/xml/
│   │               └── network_security_config.xml
│   ├── ios/                     # iOS native code
│   ├── lib/
│   │   ├── app/                 # App-level (theme, router, providers)
│   │   │   ├── app.dart         # Root widget
│   │   │   ├── router.dart      # Navigation (go_router)
│   │   │   └── theme.dart       # Material theme
│   │   ├── core/                # Shared (API, auth, database)
│   │   │   ├── api/             # Dio client, API services
│   │   │   │   ├── api_client.dart
│   │   │   │   └── services/
│   │   │   ├── auth/            # Auth service, state, models
│   │   │   │   ├── auth_service.dart
│   │   │   │   ├── auth_state.dart
│   │   │   │   └── token_manager.dart
│   │   │   └── database/        # Drift SQLite database
│   │   │       ├── database.dart
│   │   │       └── tables/
│   │   └── features/            # Feature modules
│   │       ├── chat/            # AI chat feature
│   │       ├── home/            # Home screen
│   │       └── onboarding/      # Sign-in, onboarding
│   ├── assets/                  # Images, icons
│   ├── test/                    # Unit & widget tests
│   ├── pubspec.yaml             # Dependencies
│   └── DEVELOPMENT.md           # This file
│
└── docs/                         # Architecture documentation
    ├── ARCHITECTURE.md
    └── API.md
```

---

## 11. Quick Reference

### Generate Secrets

```bash
# JWT_SECRET (32+ characters)
openssl rand -base64 32

# TOKEN_ENCRYPT_KEY (32+ characters)
openssl rand -base64 32

# Or use a password generator
```

### Common Commands

```bash
# Backend (from api/)
task dev                  # Start with hot reload
task migrate:up           # Run migrations
task docker:up            # Start PostgreSQL + Redis
task test                 # Run tests

# Flutter (from app/)
flutter run --dart-define=GOOGLE_WEB_CLIENT_ID=...  # Run app (see section 7.3)
flutter clean             # Clean build cache
dart run build_runner build  # Generate code
flutter pub get           # Install dependencies
flutter test              # Run tests

# Docker (from api/)
docker compose up -d      # Start services
docker compose down       # Stop services
docker compose logs -f    # Follow logs
docker compose ps         # List services
```

### Environment Variables Checklist

Before running the backend, verify:

- [ ] `GOOGLE_CLIENT_ID` — **Web client ID** from Google Cloud Console (section 3.3.A)
- [ ] `JWT_SECRET` — 32+ character secret (generate with `openssl rand -base64 32`)
- [ ] `TOKEN_ENCRYPT_KEY` — 32+ character secret (different from JWT_SECRET)
- [ ] `DATABASE_URL` — Postgres connection string (default: `postgres://milo:milo@localhost:5432/milo?sslmode=disable`)
- [ ] `REDIS_URL` — Redis connection string (default: `redis://localhost:6379`)

**Optional (for provider integrations):**
- [ ] `ANILIST_CLIENT_ID` — From [anilist.co/settings/developer](https://anilist.co/settings/developer) (section 14.1)
- [ ] `ANILIST_CLIENT_SECRET` — From AniList developer settings
- [ ] `TRAKT_CLIENT_ID` — From [trakt.tv/oauth/applications](https://trakt.tv/oauth/applications) (section 14.2)
- [ ] `TRAKT_CLIENT_SECRET` — From Trakt developer settings

### Key URLs

| Service | URL | Description |
|---------|-----|-------------|
| Backend API | `http://localhost:8080` | Go API server |
| Backend Health | `http://localhost:8080/health` | Health check |
| Postgres | `localhost:5432` | PostgreSQL database |
| Redis | `localhost:6379` | Redis cache/sessions |
| Google Cloud Console | [console.cloud.google.com](https://console.cloud.google.com) | OAuth setup |
| AniList Developer | [anilist.co/settings/developer](https://anilist.co/settings/developer) | AniList API credentials |
| Trakt Developer | [trakt.tv/oauth/applications](https://trakt.tv/oauth/applications) | Trakt API credentials |

### Emulator Quick Start

```bash
# Launch emulator
flutter emulators --launch Pixel_7_API_34

# Verify emulator
flutter devices

# Run app (see section 7.3 for full command with --dart-define)
cd app && flutter run --dart-define=GOOGLE_WEB_CLIENT_ID=your-web-client-id.apps.googleusercontent.com
```

---

## 12. Development Workflow

Typical development flow:

### First Time Setup

1. **Install prerequisites** (section 2)
2. **Create Google Cloud project** (section 3)
3. **Get SHA-1 fingerprint** (section 4)
4. **Start backend infrastructure** (section 5.1)
5. **Configure backend environment** (section 5.2)
6. **Run migrations** (section 5.3)
7. **Start backend server** (section 5.4)
8. **Create Android emulator** (section 6.1)
9. **Launch emulator** (section 6.2)
10. **Install Flutter dependencies** (section 7.1)
11. **Generate code** (section 7.2)
12. **Run Flutter app** (section 7.3)
13. **Test auth flow** (section 8)

### Daily Development

```bash
# Terminal 1: Start backend infrastructure (if using Docker)
cd api
docker compose up

# Terminal 2: Start backend server
cd api
task dev

# Terminal 3: Launch emulator
flutter emulators --launch Pixel_7_API_34

# Terminal 4: Run Flutter app (replace with your Web Client ID)
cd app
flutter run --dart-define=GOOGLE_WEB_CLIENT_ID=your-web-client-id.apps.googleusercontent.com
```

**Tips**:
- Leave backend running in one terminal
- Use `r` for hot reload (fast)
- Use `R` for hot restart (when state is corrupted)
- Use `q` to quit and restart if needed

### After Code Changes

**Backend**:
- `task dev` auto-reloads on `.go` file changes
- Restart manually if changing `.env` or migrations

**Flutter**:
- Press `r` for hot reload (UI changes)
- Press `R` for hot restart (state changes)
- Run `dart run build_runner build` if changing models/database

---

## 13. Testing

### Backend Tests

```bash
cd api

# Run all tests
task test

# Run tests with coverage
task test:coverage

# Run specific package tests
go test ./internal/auth/...

# Run with verbose output
go test -v ./...
```

### Flutter Tests

```bash
cd app

# Run all tests
flutter test

# Run tests with coverage
flutter test --coverage

# Run specific test file
flutter test test/core/auth/auth_service_test.dart

# Run tests in watch mode
flutter test --watch
```

### Integration Tests

```bash
cd app

# Run integration tests on emulator
flutter test integration_test
```

---

## 14. Provider OAuth Setup (AniList & Trakt)

Milo integrates with AniList (anime tracking) and Trakt (TV/movie tracking). Both require OAuth credentials.

### 14.1 Understanding Mobile OAuth Flow

On mobile (including Android emulator), OAuth uses **custom URL schemes** instead of `localhost` callbacks:

1. App opens browser to provider's auth page
2. User logs in and approves the app
3. Provider redirects to `milo://auth/callback?code=xxx&state=yyy`
4. App intercepts the custom URL scheme redirect
5. App sends the code/state to backend API for token exchange
6. Backend exchanges code for access token and stores it

**Key**: The redirect URI registered with providers must be `milo://auth/callback`, NOT `localhost:8080`.

---

### 14.2 AniList OAuth Setup

AniList is used for syncing anime watch history and lists.

#### Step 1: Create an AniList API Client

1. Go to **[anilist.co/settings/developer](https://anilist.co/settings/developer)**
2. Sign in to your AniList account (create one if needed)
3. Click **Create New Client**
4. Fill in the form:
   - **Name**: `Milo` (or any name for your app)
   - **Redirect URL**: `milo://auth/callback`
5. Click **Save**

> **Note**: AniList supports custom URL schemes for mobile apps. The redirect URL must match exactly what the app sends.

#### Step 2: Copy Your Credentials

After saving, AniList displays:
- **Client ID** — Copy this
- **Client Secret** — Copy this (keep secret, server-side only)

#### Step 3: Add to Environment

Add to your `api/.env` file:

```env
# Needed for AniList account linking; public metadata/search does not require a global AniList key
ANILIST_CLIENT_ID=your-client-id
ANILIST_CLIENT_SECRET=your-client-secret
ANILIST_REDIRECT_URI=milo://auth/callback
```

#### AniList OAuth Notes

- **No scopes**: AniList doesn't support OAuth scopes — tokens provide full access to user data
- **Redirect URI must match exactly**: The URI in your `.env` must match what you registered
- **Token URL**: `https://anilist.co/api/v2/oauth/token`
- **Auth URL**: `https://anilist.co/api/v2/oauth/authorize`
- **Alternative PIN Flow**: If custom schemes don't work, AniList supports a manual PIN flow at `https://anilist.co/api/v2/oauth/pin`

---

### 14.3 Trakt OAuth Setup

Trakt is used for syncing TV shows and movies watch history.

#### Step 1: Create a Trakt API Application

1. Go to **[trakt.tv/oauth/applications/new](https://trakt.tv/oauth/applications/new)**
2. Sign in to your Trakt account (create one if needed)
3. Fill in the form:
   - **Name**: `Milo` (or any name for your app)
   - **Description**: Brief description (e.g., "Personal media tracking app")
   - **Redirect URI**: `milo://auth/callback`
   - **Javascript (CORS) origins**: Leave empty (not needed for mobile)
   - **Permissions**: Check **`/scrobble`** (required for watch history sync)
     - Optional: Check `/checkin` if you need real-time check-in support

4. Click **Save App**

> **Note**: Trakt accepts custom URL schemes. One URI per line if you need multiple.

#### Step 2: Copy Your Credentials

After saving, Trakt displays:
- **Client ID** — Copy this
- **Client Secret** — Copy this (keep secret, server-side only)

#### Step 3: Add to Environment

Add to your `api/.env` file:

```env
TRAKT_CLIENT_ID=your-client-id
TRAKT_CLIENT_SECRET=your-client-secret
TRAKT_REDIRECT_URI=milo://auth/callback
```

#### Trakt OAuth Notes

- **Redirect URI**: Must be an exact match (including scheme)
- **Permissions**: `/scrobble` is required for pushing watch history
- **Alternative Device Flow**: For CLI/device auth, use `urn:ietf:wg:oauth:2.0:oob` with device code flow at `https://trakt.tv/activate`

---

### 14.4 Provider Credentials Summary

| Provider | Developer Portal | Redirect URI | Required Permissions |
|----------|------------------|--------------|---------------------|
| AniList | [anilist.co/settings/developer](https://anilist.co/settings/developer) | `milo://auth/callback` | None (no scopes) |
| Trakt | [trakt.tv/oauth/applications](https://trakt.tv/oauth/applications) | `milo://auth/callback` | `/scrobble` |

### 14.5 Environment Variables Reference

Complete provider OAuth section for `api/.env`:

```env
# OAuth (AniList) - Optional globally, required for AniList account linking
# Public AniList metadata/search uses anonymous GraphQL
ANILIST_CLIENT_ID=your-anilist-client-id
ANILIST_CLIENT_SECRET=your-anilist-client-secret
ANILIST_REDIRECT_URI=milo://auth/callback

# OAuth (Trakt) - Optional
TRAKT_CLIENT_ID=your-trakt-client-id
TRAKT_CLIENT_SECRET=your-trakt-client-secret
TRAKT_REDIRECT_URI=milo://auth/callback
```

**Important**: These providers are optional. The app works without them, but provider-specific features (anime/TV sync) will be unavailable.

### 14.6 Troubleshooting Provider OAuth

#### OAuth redirect not working on emulator

**Symptom**: Browser shows "page not found" or hangs after login.

**Cause**: Redirect URI mismatch. The provider is trying to redirect to a URI that doesn't match what's registered.

**Fix**:
1. Verify the redirect URI in your provider's developer settings is exactly `milo://auth/callback`
2. Verify `ANILIST_REDIRECT_URI` / `TRAKT_REDIRECT_URI` in `.env` matches exactly
3. The app uses `flutter_web_auth_2` which intercepts `milo://` scheme redirects

#### "Invalid redirect URI" error from provider

**Cause**: The redirect URI sent by the app doesn't match what's registered.

**Fix**: Check that `.env` redirect URIs match the registered URIs exactly (case-sensitive, no trailing slashes).

#### Token exchange fails

**Symptom**: App receives code but connection fails.

**Cause**: Backend can't exchange the code for tokens.

**Fix**:
1. Verify `CLIENT_ID` and `CLIENT_SECRET` are correct
2. Check backend logs for specific error messages
3. Ensure the redirect URI in token exchange matches exactly

---

## 15. Additional Resources

- **Flutter Documentation**: [flutter.dev/docs](https://flutter.dev/docs)
- **Go Documentation**: [go.dev/doc](https://go.dev/doc)
- **Google Sign-In Setup**: [developers.google.com/identity](https://developers.google.com/identity)
- **AniList API Documentation**: [anilist.gitbook.io/anilist-apiv2-docs](https://anilist.gitbook.io/anilist-apiv2-docs)
- **Trakt API Documentation**: [trakt.docs.apiary.io](https://trakt.docs.apiary.io)
- **Android Emulator**: [developer.android.com/studio/run/emulator](https://developer.android.com/studio/run/emulator)
- **Task**: [taskfile.dev](https://taskfile.dev)
- **Docker Compose**: [docs.docker.com/compose](https://docs.docker.com/compose)

---

**Last Updated**: April 2026

For architecture details, see `/docs/ARCHITECTURE.md`.
For API documentation, see `/docs/API.md`.
