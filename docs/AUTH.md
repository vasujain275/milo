# Milo — Authentication Overview

**Version:** 0.2
**Status:** Current implementation overview
**Last Updated:** April 2026

---

## Overview

Milo has two auth layers:

1. **Primary Milo authentication**
   - User signs in with Google
   - Milo creates or updates the local user account
   - Milo issues its own access and refresh tokens for API use

2. **Optional provider authentication**
   - Users can connect AniList or Trakt after Milo account auth
   - These provider connections are used for imports and provider-aware features
   - Provider tokens are separate from Milo login tokens

---

## Primary Sign-In Flow

High-level flow:

1. User signs in with Google in the mobile app
2. App sends the Google ID token to Milo backend
3. Backend verifies the token with Google
4. Backend upserts the Milo `users` row
5. Backend creates a device session in `sessions`
6. Backend returns:
   - short-lived Milo access token
   - longer-lived Milo refresh token
   - user/session payload

This means Google proves identity, but Milo owns application sessions.

---

## Token Model

Milo uses two token types for its own API:

### Access token

- short-lived JWT
- sent as `Authorization: Bearer ...`
- used for normal authenticated API requests

### Refresh token

- used to obtain a new access token
- stored securely on device
- rotated on use
- only a hash is stored in the database

Why this split exists:

- access tokens stay short-lived if leaked
- refresh tokens preserve mobile UX without forcing constant re-login

---

## Session Model

Milo tracks sessions per device.

Important ideas:

- every login creates a `sessions` row
- sessions record device context and last-used time
- backend auth does not trust JWTs alone; it also checks that the session is still active
- logout revokes the current session
- logout-all revokes all user sessions

This is why Milo can support multi-device auth and remote session revocation.

---

## Provider OAuth

Provider auth is separate from Milo account auth.

Currently supported providers:

- AniList
- Trakt

High-level flow:

1. Authenticated Milo user starts provider connect
2. Backend creates temporary OAuth state
3. User completes provider OAuth
4. Backend exchanges the code for provider tokens
5. Provider tokens are stored encrypted in `provider_tokens`

Important product rule:

- AniList is required only for anime-enabled onboarding paths
- Trakt is optional and mainly used for western history import

---

## Security Model

Important security properties in Milo:

- Google ID token is verified server-side
- Milo API uses its own JWT access tokens
- refresh tokens are hashed in the database
- provider tokens are encrypted at rest
- OAuth state is stored temporarily to protect callback flows
- sessions are revocable server-side

In short:

- **Google** proves who the user is
- **Milo** manages application auth and sessions
- **providers** are connected integrations, not identity owners

---

## Database Pieces

Auth-related tables:

- `users`
- `sessions`
- `refresh_tokens`
- `provider_tokens`
- `oauth_states`

See `docs/SCHEMA.md` for the current schema-level details.

---

## API Surface

Main Milo auth routes:

- `POST /api/v1/auth/google`
- `POST /api/v1/auth/refresh`
- `POST /api/v1/auth/logout`
- `POST /api/v1/auth/logout-all`
- `GET /api/v1/auth/sessions`
- `POST /api/v1/auth/sessions/{id}/revoke`

Provider connection routes:

- `GET /api/v1/providers/`
- `GET /api/v1/providers/{provider}/auth`
- `POST /api/v1/providers/{provider}/callback`
- `DELETE /api/v1/providers/{provider}`
- `GET /api/v1/providers/{provider}/token`
- `POST /api/v1/providers/{provider}/refresh`

---

## Mental Model

The simplest way to think about Milo auth is:

- **Google login** creates the Milo account
- **Milo tokens** authenticate app requests
- **Sessions** make auth revocable and device-aware
- **AniList/Trakt OAuth** are optional linked integrations layered on top

This document is intentionally high-level. Implementation details live in the code and the schema docs.
