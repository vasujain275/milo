# Taste memory — consent and account-owned preference records

> This module provides an account-scoped, default-off consent setting and CRUD for preferences. Saved-thread conversation recognizes bounded deterministic statements over an allowlist of genres and creates expiring proposals that require confirmation before writing. When the separately default-off ranker is enabled, saved genre preferences can provide soft ranking evidence; only explicit or corrected genre avoids can be hard.

## 1. Overview

`taste_memory_enabled` is persisted on the authenticated admin or member account and defaults to false. `GET`/`PUT /api/v1/taste-memory` returns `{"enabled":bool}`. While false, list, create, and update preference requests return 403 `taste_memory_disabled` before reading or writing preference rows. Disabling does not erase saved rows; the user can still delete one or all preferences while disabled. The migration adds the account flags without changing existing preference records ([`taste_preferences.go:43-79`](../internal/auth/taste_preferences.go:43), [`taste_preferences.go:95-103`](../internal/auth/taste_preferences.go:95), [`taste_preferences.go:105-120`](../internal/auth/taste_preferences.go:105), [`taste_preferences.go:147-162`](../internal/auth/taste_preferences.go:147), [`taste_preferences.go:196-210`](../internal/auth/taste_preferences.go:196), [`taste_preferences.go:234-282`](../internal/auth/taste_preferences.go:234), [`00015_taste_memory.sql:1-14`](../internal/adapters/postgres/migrations/00015_taste_memory.sql:1)).

Each preference belongs to one authenticated SIMKL account and exactly one local admin or member identity. List, update, and delete operations constrain their SQL by the authenticated account ID, so a caller cannot address another account's row. The schema has role-specific foreign keys and a matching-owner check ([`taste_preferences.go:105-145`](../internal/auth/taste_preferences.go:105), [`taste_preferences.go:196-282`](../internal/auth/taste_preferences.go:196), [`00014_taste_preferences.sql:6-38`](../internal/adapters/postgres/migrations/00014_taste_preferences.sql:6)).

Manual writes accept only normalized scopes, keys, polarity, values, and user-supplied sources. The handlers do not accept confidence; updating a row clears prior inference confidence. Saved-thread chat runs a request-scoped deterministic PocketFlow chain, `DetectProposalIntent → ExtractAllowlistedCandidate → ValidateSourceAndConsent → PresentProposal`, over the current submitted text only. Anchored positive, avoid, tentative, and correction wording is accepted only when the genre normalizes through the built-in alias allowlist. Unsupported anchored statements ask for clarification without creating a proposal; temporary phrases such as “for now” stay conversation-only. This path makes no model call and does not extract from a transcript or earlier turns. A recognized durable preference creates a two-minute proposal when Taste Memory is enabled and is not written until separately confirmed. Confirmed inferred proposals use `confirmed_inference` with confidence 0.7, while explicit statements and corrections use their matching user sources. Confirming a correction conditionally updates its exact previous preference; if the new value already exists, the handler merges into that row, preserves its ID, marks it `user_correction`, removes the corrected row, and consumes the proposal in the same transaction. A changed or missing source returns 409 `taste_preference_stale`. This saved-thread proposal workflow is separate from the direct Taste Memory setting/CRUD and does not add proposal behavior to stateless Conversation or Together mode ([`taste_preferences.go:17-25`](../internal/auth/taste_preferences.go:17), [`taste_preferences.go:310-341`](../internal/auth/taste_preferences.go:310), [`taste_preferences.go:218`](../internal/auth/taste_preferences.go:218), [`taste_conversation_flow.go:43-105`](../internal/auth/taste_conversation_flow.go:43), [`taste_conversation.go:25-86`](../internal/auth/taste_conversation.go:25), [`taste_conversation.go:126-205`](../internal/auth/taste_conversation.go:126), [`taste_conversation.go:319-369`](../internal/auth/taste_conversation.go:319)).

Taste memory is separate from SIMKL provider history and session-only conversation context. SIMKL sync and watched-status operations continue under their existing contracts. The consent flag gates preference list/write endpoints, saved-preference ranker reads, and taste proposal creation/replay/confirmation. Separate direct feedback ranking signals do not require Taste Memory consent and never write preferences. The independently default-off shared ranker reads at most 100 account-owned genre preferences; it never sends preference text to the model. Explicit or corrected genre taste takes precedence over a Loved feedback boost. Hard avoidance is restricted to `genre` + `avoid` with `user_explicit` or `user_correction` provenance; inferred preferences cannot be hard. Conversation's `library_consent` is a separate per-turn permission for account library and rating projection use ([`taste_preferences.go:105-210`](../internal/auth/taste_preferences.go:105), [`taste_preferences.go:2025-2052`](../internal/auth/taste_preferences.go:2025), [`taste_preferences.go:2271-2305`](../internal/auth/taste_preferences.go:2271), [`ranking.go:197-239`](../internal/auth/ranking.go:197), [`conversation.go:775-780`](../internal/auth/conversation.go:775), [`conversation.md`](conversation.md)).

Recommendation telemetry groups successful GET responses by ranker and saved Taste Memory consent cohort. The process-local aggregates exclude account IDs, preference values, candidate IDs, and evidence identifiers. See [the recommendation telemetry reference](recommendations.md#7-privacy-and-dependencies) for the cohort and counter definitions.

Plan 03's future Tonight flow can request this account's saved Taste Memory only under the same explicit consent boundary. Its consent and privacy contract is cross-linked in [Tonight’s Pick contract](../../docs/TONIGHTS_PICK_CONTRACT.md). This is planning guidance, not an active route.

Each request uses the local Milo session and account lock from `beginCachedLibrarySession`; these endpoints do not make a SIMKL provider call. Database access uses parameterized `database/sql` methods on the returned `*sql.Tx`. The auth transaction is not a pgx transaction, so it cannot be passed to generated SQLC's pgx-backed `WithTx`. SQLC generates the `SimklTastePreference` model for the table, but this module has no SQLC queries; generated code is not edited by hand ([`library.go:376-451`](../internal/auth/library.go:376), [`taste_preferences.go:43-50`](../internal/auth/taste_preferences.go:43), [`models.go:174-189`](../internal/adapters/postgres/models.go:174)).

## 2. Files

| File | Lines | Purpose |
|------|-------|---------|
| [`internal/auth/taste_preferences.go`](../internal/auth/taste_preferences.go) | 17–368 | Consent and preference request/response types, handlers, validation, row scanning, and PostgreSQL error mapping. |
| [`internal/auth/taste_conversation.go`](../internal/auth/taste_conversation.go) | 1–406 | Deterministic statement matching, per-turn proposal projection, and confirmation/cancellation persistence. |
| [`internal/auth/taste_conversation_flow.go`](../internal/auth/taste_conversation_flow.go) | 1–155 | Request-scoped four-stage PocketFlow chain for deterministic saved-thread taste proposal handling; it does not call a model or write preferences. |
| [`internal/adapters/postgres/migrations/00014_taste_preferences.sql`](../internal/adapters/postgres/migrations/00014_taste_preferences.sql) | 1–44 | Schema version 14 table, checks, indexes, and rollback. |
| [`internal/adapters/postgres/migrations/00015_taste_memory.sql`](../internal/adapters/postgres/migrations/00015_taste_memory.sql) | 1–14 | Schema version 15 account consent flags, default and rollback. |
| [`internal/adapters/postgres/migrations/00016_taste_proposals.sql`](../internal/adapters/postgres/migrations/00016_taste_proposals.sql) | 1–37 | Schema version 16 confirmation-gated conversation preference proposals. |
| [`internal/adapters/postgres/migrations/00018_taste_hard_avoid.sql`](../internal/adapters/postgres/migrations/00018_taste_hard_avoid.sql) | 1–18 | Schema version 18 hard-avoid flag and constraint. |
| [`internal/adapters/postgres/schema_prepare.go`](../internal/adapters/postgres/schema_prepare.go) | 427–458, 823–830, 1434–1525, 1473–1516 | Version 14 preference, version 15 consent-column, and version 18 hard-avoid guards ([`schema_prepare.go:1473-1516`](../internal/adapters/postgres/schema_prepare.go:1473)). |
| [`internal/adapters/postgres/schema_prepare.go`](../internal/adapters/postgres/schema_prepare.go) | 1528–1544 | Version 16 taste-proposal table and index guard ([`schema_prepare.go:1528-1544`](../internal/adapters/postgres/schema_prepare.go:1528)). |
| [`cmd/api.go`](../cmd/api.go) | 71–77, 92–95 | Consent/preference and saved-thread proposal route registration. |
| [`internal/auth/taste_preferences_integration_test.go`](../internal/auth/taste_preferences_integration_test.go) | 17–185 | PostgreSQL consent defaults, gating, retention, deletion, CRUD, isolation, and database constraints. |
| [`internal/auth/conversation_threads_integration_test.go`](../internal/auth/conversation_threads_integration_test.go) | 111–203 | PostgreSQL proposal consent, replay, confirmation, and provenance coverage. |
| [`internal/auth/taste_conversation_flow_integration_test.go`](../internal/auth/taste_conversation_flow_integration_test.go) | 1–198 | Tagged PostgreSQL proof of deterministic saved-turn proposal replay, confirmation concurrency, temporary/injected text, expiry, consent revocation, idempotent cancellation, and thread deletion. |

## 3. Key flows

### List

```text
GET /api/v1/taste-memory
  → local session/account transaction
  → SELECT account preference consent
  → commit and return {"enabled": bool}

GET /api/v1/taste-preferences
  → local session/account transaction
  → require enabled consent before querying preference rows
  → SELECT rows for simkl_user_id, ordered by created_at and id
  → commit and return JSON array
```

Consent reads and writes use the local Milo session, authenticated account lock, and no SIMKL provider call. Invalid sessions map to 401 `session_invalid`; database/query/commit failures return 503 `taste_preferences_unavailable` ([`taste_preferences.go:47-79`](../internal/auth/taste_preferences.go:47), [`library.go:376-451`](../internal/auth/library.go:376), [`library.go:454-460`](../internal/auth/library.go:454)). Disabled preference listing returns 403 `taste_memory_disabled` without selecting preference rows ([`taste_preferences.go:105-124`](../internal/auth/taste_preferences.go:105)).

### Consent update

```text
PUT /api/v1/taste-memory  {"enabled": true|false}
  → decode strict ≤4096-byte JSON body
  → update only authenticated admin/member account flag
  → commit and return {"enabled": bool}
```

Missing/null `enabled`, unknown fields, malformed bodies, or multiple JSON values return 400 `invalid_taste_memory`. Changing consent does not delete saved preferences; disabled users can still clear them ([`taste_preferences.go:59-78`](../internal/auth/taste_preferences.go:59), [`taste_preferences.go:267-282`](../internal/auth/taste_preferences.go:267)).

### Create

```text
POST /api/v1/taste-preferences
  → decode ≤4096-byte strict JSON body
  → require enabled consent
  → normalize and validate client fields
  → count account rows (limit 100)
  → INSERT owner FK + preference; commit; return 201
```

Disabled consent returns 403 `taste_memory_disabled` before the request body is processed. Malformed, oversized, unknown-field, multi-value, or semantically invalid bodies return 400 `invalid_taste_preference`. At 100 rows, creation returns 409 `taste_preference_limit_reached`; a unique-value conflict returns 409 `taste_preference_conflict`; other persistence failures return 503 `taste_preferences_unavailable` ([`taste_preferences.go:147-175`](../internal/auth/taste_preferences.go:147), [`taste_preferences.go:343-350`](../internal/auth/taste_preferences.go:343)).

### Update and delete

```text
PUT /api/v1/taste-preferences/{id}       DELETE /api/v1/taste-preferences/{id}
  → require enabled consent                   → no consent requirement
  → parse UUID + authenticate local account   → parse UUID + authenticate local account
  → validate complete replacement body       → DELETE WHERE id and simkl_user_id match
  → UPDATE WHERE id and simkl_user_id match   → 204 on one row; otherwise opaque 404
  → clear confidence; commit; return 200
```

Malformed IDs/bodies return 400. Disabled consent blocks update with 403 `taste_memory_disabled`; deletes remain allowed while disabled. A missing ID and another account's ID both return 404 `taste_preference_not_found`; update returns the replacement record with 200 and delete returns 204. A conflicting unique value on update returns 409 `taste_preference_conflict`; other persistence errors return 503 `taste_preferences_unavailable` ([`taste_preferences.go:196-231`](../internal/auth/taste_preferences.go:196), [`taste_preferences.go:234-282`](../internal/auth/taste_preferences.go:234)).

`DELETE /api/v1/taste-preferences` deletes all preferences for the authenticated account and returns 204, including while consent is off. It does not change the consent flag ([`taste_preferences.go:267-282`](../internal/auth/taste_preferences.go:267), [`taste_preferences_integration_test.go:158-185`](../internal/auth/taste_preferences_integration_test.go:158)).

## 4. Key types

- `tastePreferenceRequest` contains `scope`, `key`, `value`, `polarity`, `source`, optional `hard`, and optional paired `evidence_type`/`evidence_id`. Confidence is intentionally absent from the accepted JSON shape ([`taste_preferences.go:1929-1954`](../internal/auth/taste_preferences.go:1929)).
- `tastePreference` is the response representation and includes `hard`; nullable evidence and confidence are pointers, while timestamps are `time.Time` fields ([`taste_preferences.go:1940-1954`](../internal/auth/taste_preferences.go:1940)).
- `tasteMemoryRequest` requires a non-null `enabled` boolean; both reads and writes return the same `{enabled: bool}` shape ([`taste_preferences.go:43-45`](../internal/auth/taste_preferences.go:43), [`taste_preferences.go:59-78`](../internal/auth/taste_preferences.go:59)).
- `tastePreferenceLimit` is 100 rows per SIMKL account. The ranker read further filters to genre rows and applies this bound ([`taste_preferences.go:1955`](../internal/auth/taste_preferences.go:1955), [`taste_preferences.go:2025-2052`](../internal/auth/taste_preferences.go:2025)).

## 5. Function reference

| Function | Signature | What it does | Params/Returns | Errors | Called by |
|----------|-----------|--------------|----------------|--------|-----------|
| `(*Handler).TastePreferences` | `func (h *Handler) TastePreferences(w http.ResponseWriter, r *http.Request)` | Authenticates against the local session and lists only the caller account's rows. | Writes JSON array with 200. | Invalid session 401; query, scan, iteration, or commit failure 503. | `GET /api/v1/taste-preferences` ([`api.go:73`](../cmd/api.go:73)) |
| `(*Handler).TasteMemory` | `func (h *Handler) TasteMemory(w http.ResponseWriter, r *http.Request)` | Reads or updates the authenticated account's default-off preference consent flag. | Writes `{"enabled":bool}` with 200. | Invalid body 400; invalid session 401; storage failure 503. | `GET`/`PUT /api/v1/taste-memory` ([`api.go:71-72`](../cmd/api.go:71)) |
| `(*Handler).CreateTastePreference` | `func (h *Handler) CreateTastePreference(w http.ResponseWriter, r *http.Request)` | Validates a complete client preference, enforces the account row limit, chooses admin/member FK from session role, then inserts. | Writes preference with 201. | Invalid body 400; limit/unique conflict 409; storage failure 503. | `POST /api/v1/taste-preferences` ([`api.go:74`](../cmd/api.go:74)) |
| `(*Handler).UpdateTastePreference` | `func (h *Handler) UpdateTastePreference(w http.ResponseWriter, r *http.Request)` | Requires enabled consent, replaces fields for the caller-owned UUID, and clears confidence. | Writes preference with 200. | Disabled consent 403; invalid ID/body 400; missing or cross-account row 404; unique-value conflict 409; other storage failure 503. | `PUT /api/v1/taste-preferences/{id}` ([`api.go:75`](../cmd/api.go:75)) |
| `(*Handler).DeleteTastePreferences` | `func (h *Handler) DeleteTastePreferences(w http.ResponseWriter, r *http.Request)` | Deletes all caller-owned preferences; consent is not required. | Empty 204 response. | Invalid session 401; storage failure 503. | `DELETE /api/v1/taste-preferences` ([`api.go:76`](../cmd/api.go:76)) |
| `decodeTasteBody` | `func decodeTasteBody(w http.ResponseWriter, r *http.Request, req any) error` | Caps input at 4096 bytes, rejects unknown fields, and requires exactly one JSON value. | Populates `req`. | Returns JSON decode, size, unknown-field, or trailing-value error; handlers map it to 400. | Consent update, create, and preference update ([`taste_preferences.go:61`](../internal/auth/taste_preferences.go:61), [`taste_preferences.go:164`](../internal/auth/taste_preferences.go:164), [`taste_preferences.go:214`](../internal/auth/taste_preferences.go:214)) |
| `(*Handler).DeleteTastePreference` | `func (h *Handler) DeleteTastePreference(w http.ResponseWriter, r *http.Request)` | Deletes only the row matching both parsed UUID and authenticated account. | Writes empty 204 response. | Invalid ID 400; no owned row 404; persistence failure 503. | `DELETE /api/v1/taste-preferences/{id}` ([`api.go:77`](../cmd/api.go:77)) |
| `scanTastePreference` | `func scanTastePreference(scanner tastePreferenceScanner) (tastePreference, error)` | Scans a row and converts nullable SQL evidence/confidence to pointers. | Returns response type and scan error. | Propagates scanner error. | List, create, update ([`taste_preferences.go:127`](../internal/auth/taste_preferences.go:127), [`taste_preferences.go:184`](../internal/auth/taste_preferences.go:184), [`taste_preferences.go:218`](../internal/auth/taste_preferences.go:218)) |
| `normalizeTastePreference` | `func normalizeTastePreference(req *tastePreferenceRequest) bool` | Lowercases/trims enum fields and value; enforces allowlists, 1–80 runes, no controls, paired valid evidence, and hard-avoid eligibility. | Mutates request and returns validity. | False becomes 400. | Create and update ([`taste_preferences.go:2112-2114`](../internal/auth/taste_preferences.go:2112), [`taste_preferences.go:2271-2305`](../internal/auth/taste_preferences.go:2271)) |
| `writeTastePreferenceError` | `func writeTastePreferenceError(w http.ResponseWriter, err error)` | Maps PostgreSQL unique violation SQLSTATE `23505` to 409; hides other database errors. | Writes JSON error. | 409 conflict or 503 unavailable. | Create and update ([`taste_preferences.go:186`](../internal/auth/taste_preferences.go:186), [`taste_preferences.go:224`](../internal/auth/taste_preferences.go:224), [`taste_preferences.go:343-350`](../internal/auth/taste_preferences.go:343)) |

## 6. Dependencies

- Internal auth helpers: `beginCachedLibrarySession` owns local session/account validation and locking; `writeLibraryAuthError` maps session versus backend failures ([`library.go:376-451`](../internal/auth/library.go:376), [`library.go:454-460`](../internal/auth/library.go:454)).
- External packages: `database/sql`, `encoding/json`, `net/http`, chi URL parameters, and UUID parsing/generation ([`taste_preferences.go:3-14`](../internal/auth/taste_preferences.go:3)).
- Table: `public.simkl_taste_preferences`, created at migration 14; `taste_memory_enabled` account columns are added by migration 15 with `FALSE` default; migration 18 adds constrained `hard` with false default ([`00014_taste_preferences.sql:1-44`](../internal/adapters/postgres/migrations/00014_taste_preferences.sql:1), [`00015_taste_memory.sql:1-14`](../internal/adapters/postgres/migrations/00015_taste_memory.sql:1), [`00018_taste_hard_avoid.sql:1-10`](../internal/adapters/postgres/migrations/00018_taste_hard_avoid.sql:1)).
- SQL is parameterized directly through `database/sql` on `*sql.Tx` because the handler transaction is not a pgx transaction accepted by SQLC's generated `WithTx` ([`taste_preferences.go:50`](../internal/auth/taste_preferences.go:50)).

## 7. Gotchas & design decisions

- The uniqueness key is `(simkl_user_id, scope, preference_key, value)` and deliberately omits polarity. A user edits the existing record to change `like` to `avoid`; a duplicate with opposite polarity is still a 409. Create and update collisions use `taste_preference_conflict` ([`00014_taste_preferences.sql:35-38`](../internal/adapters/postgres/migrations/00014_taste_preferences.sql:35), [`taste_preferences_integration_test.go:47-69`](../internal/auth/taste_preferences_integration_test.go:47)).
- Supported scopes are `all`, `movie`, `show`, `anime`; keys are `genre`, `tone`, `pacing`, `runtime`, `language`, `format`; polarity is `like` or `avoid`. HTTP source values are only `user_explicit` and `user_correction`; the schema additionally reserves `confirmed_inference` with required confidence in `[0,1]` ([`taste_preferences.go:235-250`](../internal/auth/taste_preferences.go:235), [`00014_taste_preferences.sql:11-32`](../internal/adapters/postgres/migrations/00014_taste_preferences.sql:11)).
- The optional `hard` field is valid only for genre avoids from `user_explicit` or `user_correction`. Omitted hard on update preserves an existing hard value only when scope, key, value, and avoid polarity remain unchanged; otherwise it clears it. The database independently enforces eligibility ([`taste_preferences.go:2167`](../internal/auth/taste_preferences.go:2167), [`taste_preferences.go:2271-2305`](../internal/auth/taste_preferences.go:2271), [`00018_taste_hard_avoid.sql:6-10`](../internal/adapters/postgres/migrations/00018_taste_hard_avoid.sql:6)).
- Values are lowercased and trimmed, limited to 80 Unicode runes, and reject control characters. The database independently checks lowercase/trimmed length; it does not duplicate the handler's control-character validation ([`taste_preferences.go:220-234`](../internal/auth/taste_preferences.go:220), [`00014_taste_preferences.sql:13`](../internal/adapters/postgres/migrations/00014_taste_preferences.sql:13)).
- Evidence is optional but must be supplied as a pair: `movie`, `show`, or `anime` plus a positive numeric ID. It identifies a provider item but does not verify that item against SIMKL ([`taste_preferences.go:247-250`](../internal/auth/taste_preferences.go:247), [`00014_taste_preferences.sql:25-28`](../internal/adapters/postgres/migrations/00014_taste_preferences.sql:25)).
- Disabling consent retains preference rows so the account can re-enable and inspect/edit them or delete them explicitly. Member revocation and provider-driven member invalidation reset consent to false and delete preferences. Admin recovery clears preferences for both the old admin and transferred account and resets the resulting admin consent to false; revoked-member re-enrollment starts with consent false. The table's account FK cascades on physical admin/member deletion ([`members.go:234-248`](../internal/auth/members.go:234), [`handler.go:622-640`](../internal/auth/handler.go:622), [`handler.go:690-693`](../internal/auth/handler.go:690), [`handler.go:902-915`](../internal/auth/handler.go:902), [`00014_taste_preferences.sql:8-10`](../internal/adapters/postgres/migrations/00014_taste_preferences.sql:8)).
- The list is ordered by `(created_at,id)` and indexed on those account-scoped fields. There is no pagination because creation is capped at 100 rows per account ([`taste_preferences.go:50`](../internal/auth/taste_preferences.go:50), [`taste_preferences.go:41`](../internal/auth/taste_preferences.go:41), [`00014_taste_preferences.sql:37-38`](../internal/adapters/postgres/migrations/00014_taste_preferences.sql:37)).

## 8. Tests

`TestTastePreferencesAreValidatedAndAccountScopedPostgres` covers default-off consent, malformed consent bodies, disabled read/create/update blocking, retained preference data after disabling, deletion while disabled, normalization, account isolation, conflicts, database checks, and account cascade ([`taste_preferences_integration_test.go:17-185`](../internal/auth/taste_preferences_integration_test.go:17)). Member lifecycle and recovery consent/preference handling are also covered by the auth lifecycle integration tests. These PostgreSQL tests require `MILO_TEST_DATABASE_URL` to point at a disposable cluster; use `go test -tags=integration ./internal/auth -run 'TestTastePreferencesAreValidatedAndAccountScopedPostgres|TestMemberInviteLifecyclePostgres|TestAuthFlowsPostgres' -count=1` from `api/`.
