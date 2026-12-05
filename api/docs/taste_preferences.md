# Taste preferences — account-owned explicit preference records

> This module provides authenticated CRUD for a small, bounded set of preferences owned by a SIMKL account. It stores records for later product use; Slice 1.1 does not infer preferences, read them in recommendation ranking, or expose a consent setting. The active routes are `GET`/`POST /api/v1/taste-preferences` and `PUT`/`DELETE /api/v1/taste-preferences/{id}`.

## 1. Overview

The API stores each preference in `simkl_taste_preferences`, keyed to the SIMKL account and associated with exactly one local admin or member identity. List, update, and delete operations constrain their SQL by the authenticated account ID, so a caller cannot address another account's row. The schema also has role-specific foreign keys and a matching-owner check ([`taste_preferences.go:43-74`](../internal/auth/taste_preferences.go:43), [`taste_preferences.go:116-142`](../internal/auth/taste_preferences.go:116), [`taste_preferences.go:162-192`](../internal/auth/taste_preferences.go:162), [`00014_taste_preferences.sql:6-38`](../internal/adapters/postgres/migrations/00014_taste_preferences.sql:6)).

Writes accept only normalized scopes, keys, polarity, values, and user-supplied sources. The HTTP handlers do not accept confidence; updating a row clears any prior inference confidence. The table permits `confirmed_inference` rows for a future trusted writer, but this slice has no inference writer or recommendation integration ([`taste_preferences.go:17-25`](../internal/auth/taste_preferences.go:17), [`taste_preferences.go:220-251`](../internal/auth/taste_preferences.go:220), [`taste_preferences.go:129`](../internal/auth/taste_preferences.go:129), [`00014_taste_preferences.sql:15-32`](../internal/adapters/postgres/migrations/00014_taste_preferences.sql:15)).

Each request uses the local Milo session and account lock from `beginCachedLibrarySession`; these endpoints do not make a SIMKL provider call. Database access uses parameterized `database/sql` methods on the returned `*sql.Tx`. The auth transaction is not a pgx transaction, so it cannot be passed to generated SQLC's pgx-backed `WithTx`. SQLC generates the `SimklTastePreference` model for the table, but this module has no SQLC queries; generated code is not edited by hand ([`library.go:376-451`](../internal/auth/library.go:376), [`taste_preferences.go:43-50`](../internal/auth/taste_preferences.go:43), [`models.go:174-189`](../internal/adapters/postgres/models.go:174)).

## 2. Files

| File | Lines | Purpose |
|------|-------|---------|
| [`internal/auth/taste_preferences.go`](../internal/auth/taste_preferences.go) | 1–260 | Request/response types, four handlers, validation, row scanning, and error mapping. |
| [`internal/adapters/postgres/migrations/00014_taste_preferences.sql`](../internal/adapters/postgres/migrations/00014_taste_preferences.sql) | 1–44 | Schema version 14 table, checks, indexes, and rollback. |
| [`internal/adapters/postgres/schema_prepare.go`](../internal/adapters/postgres/schema_prepare.go) | 1416–1477 | Version 14 table-shape, required-constraint, and index guard. |
| [`cmd/api.go`](../cmd/api.go) | 71–74 | Canonical route registration. |
| [`internal/auth/taste_preferences_integration_test.go`](../internal/auth/taste_preferences_integration_test.go) | 1–142 | PostgreSQL CRUD, validation, isolation, and database-constraint coverage. |

## 3. Key flows

### List

```text
GET /api/v1/taste-preferences
  → local session/account transaction
  → SELECT rows for simkl_user_id, ordered by created_at and id
  → commit and return JSON array
```

An invalid session maps to 401 `session_invalid`; database/query/scan/commit failures return 503 `taste_preferences_unavailable` ([`taste_preferences.go:43-74`](../internal/auth/taste_preferences.go:43), [`library.go:454-460`](../internal/auth/library.go:454)).

### Create

```text
POST /api/v1/taste-preferences
  → decode ≤4096-byte strict JSON body
  → normalize and validate client fields
  → count account rows (limit 100)
  → INSERT owner FK + preference; commit; return 201
```

Malformed, oversized, unknown-field, multi-value, or semantically invalid bodies return 400 `invalid_taste_preference`. At 100 rows, creation returns 409 `taste_preference_limit_reached`; a unique-value conflict returns 409 `taste_preference_conflict`; other persistence failures return 503 `taste_preferences_unavailable` ([`taste_preferences.go:76-114`](../internal/auth/taste_preferences.go:76), [`taste_preferences.go:145-160`](../internal/auth/taste_preferences.go:145), [`taste_preferences.go:253-260`](../internal/auth/taste_preferences.go:253)).

### Update and delete

```text
PUT /api/v1/taste-preferences/{id}       DELETE /api/v1/taste-preferences/{id}
  → parse UUID + authenticate local account   → parse UUID + authenticate local account
  → validate complete replacement body       → DELETE WHERE id and simkl_user_id match
  → UPDATE WHERE id and simkl_user_id match   → 204 on one row; otherwise opaque 404
  → clear confidence; commit; return 200
```

Malformed IDs/bodies return 400. A missing ID and another account's ID both return 404 `taste_preference_not_found`; update returns the replacement record with 200 and delete returns 204. A conflicting unique value on update returns 409 `taste_preference_conflict`; other persistence errors return 503 `taste_preferences_unavailable` ([`taste_preferences.go:116-142`](../internal/auth/taste_preferences.go:116), [`taste_preferences.go:162-193`](../internal/auth/taste_preferences.go:162), [`taste_preferences.go:253-260`](../internal/auth/taste_preferences.go:253), [`taste_preferences_integration_test.go:54-65`](../internal/auth/taste_preferences_integration_test.go:54)).

## 4. Key types

- `tastePreferenceRequest` contains `scope`, `key`, `value`, `polarity`, `source`, and optional paired `evidence_type`/`evidence_id`. Confidence is intentionally absent from the accepted JSON shape ([`taste_preferences.go:17-25`](../internal/auth/taste_preferences.go:17)).
- `tastePreference` is the response representation. Nullable evidence and confidence are pointers, while timestamps are `time.Time` fields ([`taste_preferences.go:27-39`](../internal/auth/taste_preferences.go:27)).
- `tastePreferenceLimit` is 100 rows per SIMKL account ([`taste_preferences.go:41`](../internal/auth/taste_preferences.go:41)).

## 5. Function reference

| Function | Signature | What it does | Params/Returns | Errors | Called by |
|----------|-----------|--------------|----------------|--------|-----------|
| `(*Handler).TastePreferences` | `func (h *Handler) TastePreferences(w http.ResponseWriter, r *http.Request)` | Authenticates against the local session and lists only the caller account's rows. | Writes JSON array with 200. | Invalid session 401; query, scan, iteration, or commit failure 503. | `GET /api/v1/taste-preferences` ([`api.go:71`](../cmd/api.go:71)) |
| `(*Handler).CreateTastePreference` | `func (h *Handler) CreateTastePreference(w http.ResponseWriter, r *http.Request)` | Validates a complete client preference, enforces the account row limit, chooses admin/member FK from session role, then inserts. | Writes preference with 201. | Invalid body 400; limit/unique conflict 409; storage failure 503. | `POST /api/v1/taste-preferences` ([`api.go:72`](../cmd/api.go:72)) |
| `(*Handler).UpdateTastePreference` | `func (h *Handler) UpdateTastePreference(w http.ResponseWriter, r *http.Request)` | Replaces fields for the caller-owned UUID and clears confidence. | Writes preference with 200. | Invalid ID/body 400; missing or cross-account row 404; unique-value conflict 409; other storage failure 503. | `PUT /api/v1/taste-preferences/{id}` ([`api.go:73`](../cmd/api.go:73)) |
| `decodeTastePreferenceBody` | `func decodeTastePreferenceBody(w http.ResponseWriter, r *http.Request, req *tastePreferenceRequest) error` | Caps input at 4096 bytes, rejects unknown fields, and requires exactly one JSON value. | Populates `req`. | Returns JSON decode, size, unknown-field, or trailing-value error; handlers map it to 400. | Create and update ([`taste_preferences.go:84`](../internal/auth/taste_preferences.go:84), [`taste_preferences.go:125`](../internal/auth/taste_preferences.go:125)) |
| `(*Handler).DeleteTastePreference` | `func (h *Handler) DeleteTastePreference(w http.ResponseWriter, r *http.Request)` | Deletes only the row matching both parsed UUID and authenticated account. | Writes empty 204 response. | Invalid ID 400; no owned row 404; persistence failure 503. | `DELETE /api/v1/taste-preferences/{id}` ([`api.go:74`](../cmd/api.go:74)) |
| `scanTastePreference` | `func scanTastePreference(scanner tastePreferenceScanner) (tastePreference, error)` | Scans a row and converts nullable SQL evidence/confidence to pointers. | Returns response type and scan error. | Propagates scanner error. | List, create, update ([`taste_preferences.go:58`](../internal/auth/taste_preferences.go:58), [`taste_preferences.go:104`](../internal/auth/taste_preferences.go:104), [`taste_preferences.go:129`](../internal/auth/taste_preferences.go:129)) |
| `normalizeTastePreference` | `func normalizeTastePreference(req *tastePreferenceRequest) bool` | Lowercases/trims enum fields and value; enforces allowlists, 1–80 runes, no controls, and paired valid evidence. | Mutates request and returns validity. | False becomes 400. | Create and update ([`taste_preferences.go:84`](../internal/auth/taste_preferences.go:84), [`taste_preferences.go:125`](../internal/auth/taste_preferences.go:125)) |
| `writeTastePreferenceError` | `func writeTastePreferenceError(w http.ResponseWriter, err error)` | Maps PostgreSQL unique violation SQLSTATE `23505` to 409; hides other database errors. | Writes JSON error. | 409 conflict or 503 unavailable. | Create and update ([`taste_preferences.go:105-107`](../internal/auth/taste_preferences.go:105), [`taste_preferences.go:134-136`](../internal/auth/taste_preferences.go:134)) |

## 6. Dependencies

- Internal auth helpers: `beginCachedLibrarySession` owns local session/account validation and locking; `writeLibraryAuthError` maps session versus backend failures ([`library.go:376-451`](../internal/auth/library.go:376), [`library.go:454-460`](../internal/auth/library.go:454)).
- External packages: `database/sql`, `encoding/json`, `net/http`, chi URL parameters, and UUID parsing/generation ([`taste_preferences.go:3-14`](../internal/auth/taste_preferences.go:3)).
- Table: `public.simkl_taste_preferences`, created at migration 14 ([`00014_taste_preferences.sql:1-44`](../internal/adapters/postgres/migrations/00014_taste_preferences.sql:1)).
- SQL is parameterized directly through `database/sql` on `*sql.Tx` because the handler transaction is not a pgx transaction accepted by SQLC's generated `WithTx` ([`taste_preferences.go:50`](../internal/auth/taste_preferences.go:50)).

## 7. Gotchas & design decisions

- The uniqueness key is `(simkl_user_id, scope, preference_key, value)` and deliberately omits polarity. A user edits the existing record to change `like` to `avoid`; a duplicate with opposite polarity is still a 409. Create and update collisions use `taste_preference_conflict` ([`00014_taste_preferences.sql:35-38`](../internal/adapters/postgres/migrations/00014_taste_preferences.sql:35), [`taste_preferences_integration_test.go:47-69`](../internal/auth/taste_preferences_integration_test.go:47)).
- Supported scopes are `all`, `movie`, `show`, `anime`; keys are `genre`, `tone`, `pacing`, `runtime`, `language`, `format`; polarity is `like` or `avoid`. HTTP source values are only `user_explicit` and `user_correction`; the schema additionally reserves `confirmed_inference` with required confidence in `[0,1]` ([`taste_preferences.go:235-250`](../internal/auth/taste_preferences.go:235), [`00014_taste_preferences.sql:11-32`](../internal/adapters/postgres/migrations/00014_taste_preferences.sql:11)).
- Values are lowercased and trimmed, limited to 80 Unicode runes, and reject control characters. The database independently checks lowercase/trimmed length; it does not duplicate the handler's control-character validation ([`taste_preferences.go:220-234`](../internal/auth/taste_preferences.go:220), [`00014_taste_preferences.sql:13`](../internal/adapters/postgres/migrations/00014_taste_preferences.sql:13)).
- Evidence is optional but must be supplied as a pair: `movie`, `show`, or `anime` plus a positive numeric ID. It identifies a provider item but does not verify that item against SIMKL ([`taste_preferences.go:247-250`](../internal/auth/taste_preferences.go:247), [`00014_taste_preferences.sql:25-28`](../internal/adapters/postgres/migrations/00014_taste_preferences.sql:25)).
- App-level member revocation and provider-driven member invalidation delete the member's preferences in their lifecycle transaction. Admin recovery clears rows for both the old admin and transferred account in its identity-transfer transaction. The table's account FK cascades on physical admin/member deletion ([`members.go:234-248`](../internal/auth/members.go:234), [`handler.go:622-630`](../internal/auth/handler.go:622), [`handler.go:900-913`](../internal/auth/handler.go:900), [`00014_taste_preferences.sql:8-10`](../internal/adapters/postgres/migrations/00014_taste_preferences.sql:8)).
- The list is ordered by `(created_at,id)` and indexed on those account-scoped fields. There is no pagination because creation is capped at 100 rows per account ([`taste_preferences.go:50`](../internal/auth/taste_preferences.go:50), [`taste_preferences.go:41`](../internal/auth/taste_preferences.go:41), [`00014_taste_preferences.sql:37-38`](../internal/adapters/postgres/migrations/00014_taste_preferences.sql:37)).

## 8. Tests

`TestTastePreferencesAreValidatedAndAccountScopedPostgres` covers normalization, list isolation, create and update conflicts, edit/delete opacity across accounts, confidence clearing, malformed/oversized JSON, database checks, and account-deletion cascade ([`taste_preferences_integration_test.go:16-125`](../internal/auth/taste_preferences_integration_test.go:16)). Member lifecycle and recovery preference cleanup are covered by `TestMemberInviteLifecyclePostgres` and `TestAuthFlowsPostgres` ([`members_integration_test.go:177-211`](../internal/auth/members_integration_test.go:177), [`flows_integration_test.go:155-238`](../internal/auth/flows_integration_test.go:155)). These PostgreSQL tests require `MILO_TEST_DATABASE_URL` to point at a disposable cluster; use `go test -tags=integration ./internal/auth -run 'TestTastePreferencesAreValidatedAndAccountScopedPostgres|TestMemberInviteLifecyclePostgres|TestAuthFlowsPostgres' -count=1` from `api/`.
