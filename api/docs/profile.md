# Profile — user profile, provider connections, and taste-memory aggregation

> The `profile` package builds the single "who is this user?" view the API exposes: it aggregates the `users` row, OAuth provider connections (`provider_tokens`), watch-history counts, and the memory module's taste facts/summaries into one `ProfileResponse`. It also fronts a small set of memory-mutation endpoints (edit/delete facts, confirm/dismiss proposals) by delegating straight to the memory service. It is read-mostly — the only writes in this module are the delegated memory calls.
> Status note: actively used — six routes registered in [cmd.md](./cmd.md) (cmd/api.go:197-202) and the package is wired at cmd/main.go:336-337. Its `GetProfile` also powers the chat agent's `get_user_profile` tool (internal/agent/read_only_tools.go:416-420).

## 1. Overview

The profile module exists because the profile screen (and the chat agent) needs one consolidated answer to "what do we know about this user?" — account identity, which external services they've linked (AniList/Trakt), how much they've watched, and what the memory system has learned about their taste. Rather than making the client call five endpoints, `GetProfile` fans out to several stores and assembles a single response.

The module is a thin orchestration layer over two dependencies: the sqlc `*postgres.Queries` handle (for user, provider-token, and watch-history reads) and an optional `MemoryService` interface (implemented by the memory module). The memory dependency is optional by design: `NewService` takes it as a variadic (service.go:31-37), so a caller can construct a profile service with no memory at all; every memory path then degrades gracefully (`GetMemoryProfile` returns `(nil, nil)` when memory is absent, service.go:83-84, and the mutation methods return a `"memory service is not configured"` error, service.go:98-99).

Important historical context: the `user_preferences` table was hard-dropped by migration 00005 (internal/adapters/postgres/migrations/00005_drop_user_preferences.sql:5). The profile module never reads that table — today, "preferences" live in three places: the `users` columns `nickname`, `content_intent`, and `onboarding_completed_at` (written by the onboarding module, see internal/onboarding/service.go:82, 113, 204, 211), the memory module's `memory_facts`/`memory_summaries` tables (see [schema.md](./schema.md)), and `provider_tokens`. This doc describes the module as it actually is post-00005; [schema.md](./schema.md:559) documents the legacy table.

## 2. Files

| File | Lines | Purpose |
|------|-------|---------|
| internal/profile/handler.go | 142 | HTTP layer: auth check, URL/body parsing, error mapping to status codes, JSON envelope via `utils.WriteJSON`; delegates everything to the service |
| internal/profile/service.go | 315 | Aggregation logic (`GetProfile`, `GetMemoryProfile`), memory passthrough methods, and the mapper/grouping helpers (`mapUser`, `normalizeProviders`, `buildTasteMemoryFromFacts`, `buildProfileMemory`, `mapMemoryFact`, `mapMemorySummary`) |
| internal/profile/types.go | 94 | Response DTOs (`ProfileResponse` and nested types) with JSON tags |
| internal/profile/service_test.go | 178 | Unit tests: grouping order test plus full handler tests for all five memory endpoints using a `fakeMemoryService` |

## 3. Key flows

### 3.1 `GET /api/v1/profile` — the aggregation read

Route: cmd/api.go:197, behind `RequireAuth` (cmd/api.go:196).

```
Client → RequireAuth (JWT → userID in ctx)
  → Handler.GetProfile (handler.go:20)
  → Service.GetProfile (service.go:39)
      ├─ GetUserByID (users)            — hard failure → 500
      ├─ GetUserProviders (provider_tokens) — hard failure → 500
      ├─ CountWatchHistory ×3 (total/completed/watching) — best-effort, errors swallowed
      ├─ memory.ListMemoryFacts (taste categories) — best-effort, errors swallowed
      └─ GetMemoryProfile (all facts + summaries) — best-effort, errors swallowed
  → utils.WriteJSON 200 {success, data: ProfileResponse}
```

Detail, in order (service.go:39-80):

1. **User row** — `s.db.GetUserByID` (service.go:40). If this errors the whole request fails with 500 (handler.go:26-30). The row is mapped by `mapUser` into `UserProfile` (service.go:69).
2. **Provider connections** — `s.db.GetUserProviders` (service.go:45), another hard failure → 500 (service.go:46-47). Mapped by `normalizeProviders`, which pre-seeds both known providers as `{Connected: false}` so the JSON always contains `anilist` and `trakt` keys (service.go:183-186).
3. **Watch stats** — three COUNT queries (service.go:51-59): total (`CountWatchHistory`), `completed`, `watching` (`CountWatchHistoryByStatus`). These are best-effort: each is guarded by `err == nil`, so a count failure just omits that stat key rather than failing the request.
4. **Taste memory** — only if `s.memory != nil` (service.go:62): facts filtered to categories `entertainment_taste` and `global_taste` (service.go:63), condensed into `TasteMemory` by `buildTasteMemoryFromFacts` (service.go:64). Best-effort (service.go:62-65).
5. **Full memory profile** — again only if memory is configured (service.go:74): `GetMemoryProfile` is called and attached as `resp.Memory` if it succeeds (service.go:75-77). Best-effort — a memory failure here does not fail the profile request.
6. Response assembled at service.go:68-78 and returned as `{success: true, data: ProfileResponse}` (handler.go:32).

The same `Service.GetProfile` is also reachable from the chat agent: the `get_user_profile` tool calls `deps.UserProfiler.GetProfile(ctx, userID)` (internal/agent/read_only_tools.go:420) where `UserProfiler` is the interface at internal/agent/read_only_tools.go:39-41, satisfied by `*profile.Service` via the wiring at cmd/main.go:358.

### 3.2 `GET /api/v1/profile/memory` — the full memory surface

Route: cmd/api.go:198.

Handler `GetMemory` (handler.go:35) → `Service.GetMemoryProfile` (service.go:82): lists all memory facts (no filter, service.go:86) and all summaries (service.go:90) through the memory service, then `buildProfileMemory` (service.go:94) groups facts by sensitivity and summaries by summary type. If memory is not configured, returns `(nil, nil)` (service.go:83-84) and the handler serializes a 200 with a null `data` (handler.go:47). Unlike `GetProfile`, this flow's list errors are NOT swallowed — they propagate to a 500 (handler.go:43-46, service.go:87-92).

### 3.3 Memory mutations — PATCH/DELETE fact, POST confirm/dismiss proposal

Routes: cmd/api.go:199-202. All four handlers share the same shape (see handler.go:50-73 for `UpdateMemoryFact` as the template):

1. `auth.GetUserID` from context; missing → 401 `"unauthorized"` (e.g. handler.go:51-53).
2. `uuid.Parse(chi.URLParam(r, "id"))`; malformed → 400 `"invalid fact id"` (handler.go:56-58).
3. Decode JSON body; malformed → 400 `"invalid request body"` (handler.go:62-63).
4. Call the service, which is a pure passthrough to the memory service (service.go:97-101) after a nil check that returns a 500-mapped error when memory is unconfigured (service.go:98-99; handler.go:66-69).
5. 200 with the mapped fact (`mapMemoryFact`) for update/confirm, bare `{success: true}` for delete/dismiss (handler.go:72, 101, 122, 141).

`DeleteMemoryFact` has an extra safety gate: the body must contain `{"confirmed": true}` (handler.go:87-95) — `confirmed: false` (or absent) yields 400 `"confirmed=true is required"` (handler.go:93-94). The handler always passes `true` onward to the service (handler.go:97).

Note the inconsistency: `UpdateMemoryFact` returns a `memory.Fact` with no nil-memory guard issue (it errors), and `DeleteMemoryFact`/`DismissMemoryProposal` return bare `{success: true}` with no data — the response envelope varies by endpoint.

## 4. Key types

All DTOs live in types.go; the service maps from `postgres.User`, `postgres.ProviderToken`, and `memory.Fact`/`memory.Summary` into them.

### `ProfileResponse` (types.go:88-94) — top-level payload
- `User UserProfile` — account identity, always present (types.go:89).
- `TasteMemory TasteMemory` — always present, even if empty (types.go:90; built at service.go:61-64).
- `Memory *ProfileMemory` — omitempty; present only when the memory service is configured AND `GetMemoryProfile` succeeds (types.go:91; service.go:74-77).
- `Providers map[string]ProviderConnection` — always contains `anilist` and `trakt` keys (types.go:92; service.go:183-186).
- `WatchStats map[string]int64` — omitempty; keys `total`/`completed`/`watching`, present only for successful counts (types.go:93; service.go:51-59).

### `UserProfile` (types.go:8-17)
Mapped by `mapUser` (service.go:125-146) from the `users` row. Always-set: `id`, `email`, `name`. Pointer/omitempty: `nickname` (with a quirk — see Gotchas), `display_name` (aliased to nickname), `picture_url`, `content_intent`, `onboarding_completed_at`. `content_intent` is constrained by the DB to `'western_only' | 'anime_only' | 'mixed'` (00001_initial_schema.sql:25-27).

### `ProviderConnection` (types.go:30-36)
`Connected` (bool) plus optional `username`, `connected_at`, `expires_at`, `provider_user_id`. Built by `normalizeProviders` (service.go:182-208) from `provider_tokens` rows; expiry info comes from the token's `expires_at` column (00001_initial_schema.sql:73).

### `TasteMemory` / `TasteMemoryItem` (types.go:19-28)
`Categories map[string][]TasteMemoryItem` — type key → ranked items. Items carry `type`, `value`, `count` (how many facts share that normalized value) and `score` (the max fact confidence) (types.go:19-24). Built by `buildTasteMemoryFromFacts` (service.go:148-180).

### `ProfileMemory` and groups (types.go:38-86)
`FactGroups []ProfileMemoryFactGroup` (ordered by sensitivity) and `SummaryGroups []ProfileMemorySummaryGroup` (ordered by summary type). `ProfileMemoryFact` is a flattened, stringified copy of `memory.Fact` (types.go:38-57); `ProfileMemorySummary` likewise of `memory.Summary` with `FactIDs` converted to strings (types.go:64-76). Group ordering is fixed by `orderedFactGroups` (service.go:227-244) and `orderedSummaryGroups` (service.go:246-263): known sensitivities/summary types first in a canonical order, then any unknown values appended after.

### `MemoryService` interface (service.go:17-24) and `Service` (service.go:26-29)
The interface has six methods: `ListMemoryFacts`, `ListMemorySummaries`, `UpdateMemoryFact`, `DeleteMemoryFact`, `ConfirmProposal`, `DismissProposal`. `Service` holds `db *postgres.Queries` and `memory MemoryService`. `NewService` (service.go:31) accepts the memory service variadically; `*memory.Service` is passed at cmd/main.go:336.

## 5. Function reference

### handler.go

| Function | Signature | What it does | Params/Returns | Errors | Called by |
|----------|-----------|--------------|----------------|--------|-----------|
| `NewHandler` | `NewHandler(service *Service) *Handler` (handler.go:18) | Wraps the service in a Handler | Returns `*Handler` | — | cmd/main.go:337 |
| `GetProfile` | `GetProfile(w http.ResponseWriter, r *http.Request)` (handler.go:20) | Auth check, calls `service.GetProfile`, writes 200 with `ProfileResponse` (handler.go:32) | `data` = `*ProfileResponse` | 401 no user (handler.go:21-23); 500 service error (handler.go:26-30) | route cmd/api.go:197 |
| `GetMemory` | `GetMemory(w http.ResponseWriter, r *http.Request)` (handler.go:35) | Auth check, calls `service.GetMemoryProfile`, writes 200 (handler.go:47) | `data` = `*ProfileMemory` (null when memory unconfigured) | 401 (handler.go:36-38); 500 (handler.go:41-46) | route cmd/api.go:198 |
| `UpdateMemoryFact` | `UpdateMemoryFact(w http.ResponseWriter, r *http.Request)` (handler.go:50) | Parses `{id}` URL param, decodes `memory.FactUpdate` body, calls service, writes 200 with mapped fact | `data` = `ProfileMemoryFact` | 401 (handler.go:51-53); 400 bad id (handler.go:56-58) or bad body (handler.go:62-63); 500 (handler.go:66-69) | route cmd/api.go:199 |
| `DeleteMemoryFact` | `DeleteMemoryFact(w http.ResponseWriter, r *http.Request)` (handler.go:75) | Requires `{"confirmed":true}` body, calls service, writes 200 `{success:true}` | body struct with `Confirmed bool` (handler.go:87) | 401 (handler.go:76-78); 400 bad id (handler.go:81-83), bad body (handler.go:89-90), or `confirmed=true` missing (handler.go:93-94); 500 (handler.go:97-99) | route cmd/api.go:200 |
| `ConfirmMemoryProposal` | `ConfirmMemoryProposal(w http.ResponseWriter, r *http.Request)` (handler.go:105) | Parses `{id}`, calls service, writes 200 with mapped fact | `data` = `ProfileMemoryFact` | 401 (handler.go:106-108); 400 bad id (handler.go:111-113); 500 (handler.go:116-119) | route cmd/api.go:201 |
| `DismissMemoryProposal` | `DismissMemoryProposal(w http.ResponseWriter, r *http.Request)` (handler.go:125) | Parses `{id}`, calls service, writes 200 `{success:true}` | — | 401 (handler.go:126-128); 400 bad id (handler.go:131-133); 500 (handler.go:136-138) | route cmd/api.go:202 |

### service.go — exported

| Function | Signature | What it does | Params/Returns | Errors | Called by |
|----------|-----------|--------------|----------------|--------|-----------|
| `NewService` | `NewService(db *postgres.Queries, memoryService ...MemoryService) *Service` (service.go:31) | Builds a Service; memory optional (only first variadic arg used, service.go:33-36) | — | — | cmd/main.go:336 |
| `GetProfile` | `GetProfile(ctx context.Context, userID uuid.UUID) (*ProfileResponse, error)` (service.go:39) | Aggregates user, providers, watch counts, taste memory, memory profile (see §3.1) | Returns `*ProfileResponse` | Hard errors from `GetUserByID` (service.go:40-41) and `GetUserProviders` (service.go:45-46); count/taste/memory failures swallowed | handler.go:26; agent tool internal/agent/read_only_tools.go:420 |
| `GetMemoryProfile` | `GetMemoryProfile(ctx context.Context, userID uuid.UUID) (*ProfileMemory, error)` (service.go:82) | Lists all facts + summaries and groups them | Returns `(nil, nil)` when memory unconfigured (service.go:83-84) | Memory list errors propagate (service.go:86-92) | handler.go:41; service.go:75 |
| `UpdateMemoryFact` | `UpdateMemoryFact(ctx, userID, factID uuid.UUID, input memory.FactUpdate) (memory.Fact, error)` (service.go:97) | Passthrough to `s.memory.UpdateMemoryFact` (service.go:101) | — | `"memory service is not configured"` when nil (service.go:98-99) | handler.go:66 |
| `DeleteMemoryFact` | `DeleteMemoryFact(ctx, userID, factID uuid.UUID, confirmed bool) error` (service.go:104) | Passthrough to `s.memory.DeleteMemoryFact` (service.go:108) | `confirmed` forwarded as-is | `"memory service is not configured"` (service.go:105-106) | handler.go:97 (always `true`) |
| `ConfirmMemoryProposal` | `ConfirmMemoryProposal(ctx, userID, proposalID uuid.UUID) (memory.Fact, error)` (service.go:111) | Passthrough to `s.memory.ConfirmProposal` (service.go:115) | Returns the confirmed `memory.Fact` | `"memory service is not configured"` (service.go:112-113) | handler.go:116 |
| `DismissMemoryProposal` | `DismissMemoryProposal(ctx, userID, proposalID uuid.UUID) error` (service.go:118) | Passthrough to `s.memory.DismissProposal` (service.go:122) | — | `"memory service is not configured"` (service.go:119-120) | handler.go:136 |

### service.go — key unexported helpers

| Function | Signature | What it does | Called by |
|----------|-----------|--------------|-----------|
| `mapUser` | `mapUser(user postgres.User) UserProfile` (service.go:125) | Converts a `postgres.User` row to `UserProfile`; nil-safe on `pgtype.Text`/`pgtype.Timestamptz`; sets `DisplayName` = nickname when nickname valid (service.go:127-131) | service.go:69 |
| `buildTasteMemoryFromFacts` | `buildTasteMemoryFromFacts(facts []memory.Fact) TasteMemory` (service.go:148) | Groups facts by `TypedKey` + `NormalizedValue`; skips facts missing either (service.go:155-157); counts occurrences, tracks max `Confidence` as score (service.go:161-168); sorts items by score descending (service.go:176) | service.go:64 |
| `normalizeProviders` | `normalizeProviders(tokens []postgres.ProviderToken) map[string]ProviderConnection` (service.go:182) | Seeds `anilist`/`trakt` as disconnected (service.go:183-186), then fills connected entries with username/provider_user_id/connected_at/expires_at when valid (service.go:187-206) | service.go:71 |
| `buildProfileMemory` | `buildProfileMemory(facts []memory.Fact, summaries []memory.Summary) *ProfileMemory` (service.go:210) | Groups mapped facts by sensitivity and summaries by summary type (service.go:212-224) | service.go:94 |
| `orderedFactGroups` | `orderedFactGroups(groups map[string][]ProfileMemoryFact) []ProfileMemoryFactGroup` (service.go:227) | Known sensitivities first (normal, private, sensitive, service.go:230-236), unknown ones appended (service.go:237-242) | service.go:221 |
| `orderedSummaryGroups` | `orderedSummaryGroups(groups map[string][]ProfileMemorySummary) []ProfileMemorySummaryGroup` (service.go:246) | Known summary types first (global_taste, anime_taste, western_taste, avoidances, current_context, service.go:249-255), unknown appended (service.go:256-261) | service.go:224 |
| `mapMemoryFact` | `mapMemoryFact(fact memory.Fact) ProfileMemoryFact` (service.go:265) | Flattens a `memory.Fact` to the profile DTO; copies `SourceIDs` slice defensively (service.go:277) | handler.go:72, handler.go:122; service.go:214 |
| `mapMemorySummary` | `mapMemorySummary(summary memory.Summary) ProfileMemorySummary` (service.go:288) | Flattens a `memory.Summary`; `FactIDs` via `uuidStrings` (service.go:293) | service.go:216 |
| `uuidStrings` | `uuidStrings(ids []uuid.UUID) []string` (service.go:304) | Converts UUIDs to strings; nil when empty (service.go:305-306) | service.go:296 |
| `uuidToPgtype` | `uuidToPgtype(id uuid.UUID) pgtype.UUID` (service.go:315) | Wraps a UUID as a valid `pgtype.UUID` for sqlc calls | service.go:40, 45, 51, 54, 57 |

The SQL query functions used above (`GetUserByID`, `GetUserProviders`, `CountWatchHistory`, `CountWatchHistoryByStatus`) are generated by sqlc from `internal/adapters/postgres/queries/*.sql` — do not edit them directly; their source definitions live at queries/users.sql:2, queries/provider_tokens.sql:22, and queries/watch_history.sql:71-74.

## 6. Dependencies

- **Internal packages:**
  - `internal/auth` — `auth.GetUserID` for the authenticated user ID (handler.go:21; defined internal/auth/context.go:18).
  - `internal/memory` — `MemoryService` interface (service.go:17), plus types `memory.Fact`, `memory.FactUpdate`, `memory.FactListFilter`, `memory.Summary`, and the category/sensitivity/summary-type constants (internal/memory/types.go:14-21, 35-37, 75, 113, 129, 161). The memory module has no dedicated doc yet; see [schema.md](./schema.md) for its tables.
  - `internal/providers` — `providers.ProviderAniList` / `providers.ProviderTrakt` constants used to seed connection state (service.go:183-186; defined internal/providers/types.go:13-14).
  - `internal/utils` — `utils.Response`, `utils.WriteJSON`, `utils.WriteError` for the response envelope (handler.go:32; defined internal/utils/response.go:9-12, 24, 31).
  - `internal/adapters/postgres` — `*postgres.Queries` (sqlc generated) and the `postgres.User` / `postgres.ProviderToken` row types (service.go:26, 40, 125, 182).
- **External libraries:** `github.com/go-chi/chi/v5` (URL params, handler.go:56), `github.com/google/uuid` (handler.go:56, service.go:18), `github.com/jackc/pgx/v5/pgtype` (service.go:315), stdlib `encoding/json`, `log/slog`, `net/http`, `sort`, `time`.
- **DB tables / queries:**
  - `users` (00001_initial_schema.sql:11-28) — read via `GetUserByID` (queries/users.sql:2); `nickname`/`content_intent`/`onboarding_completed_at` are the post-00005 "preferences" surface, written by the onboarding module (internal/onboarding/service.go:82, 113, 204, 211).
  - `provider_tokens` (00001_initial_schema.sql:64-79) — read via `GetUserProviders` (queries/provider_tokens.sql:22).
  - `watch_history` — read via `CountWatchHistory` (queries/watch_history.sql:71) and `CountWatchHistoryByStatus` (queries/watch_history.sql:74).
  - `memory_facts` / `memory_summaries` — read indirectly through the memory service (service.go:63, 86, 90).
  - **Not used:** `user_preferences` — dropped by migration 00005 (00005_drop_user_preferences.sql:5); see [schema.md](./schema.md:559) for the legacy description.
- **Redis / external APIs:** none directly; provider-token data originates from OAuth flows documented in [auth.md](./auth.md) and [providers.md](./providers.md).

## 7. Gotchas & design decisions

1. **`user_preferences` is gone; the profile never used it.** Migration 00005 hard-dropped the table (00005_drop_user_preferences.sql:5) with no `Down`. The current preference surface is `users.nickname`, `users.content_intent`, `users.onboarding_completed_at` plus memory facts/summaries. When reading older docs that mention `user_preferences` as the taste store, that is legacy — the taste path now goes through `memory_facts` (via `buildTasteMemoryFromFacts`, service.go:148).
2. **`DisplayName` is an alias for `Nickname`.** `mapUser` sets both pointers to the same string when `user.Nickname` is valid (service.go:127-131) — there is no separate display-name column. A client that sets `display_name` expecting a distinct value would find it overwritten by nickname on the next read.
3. **Uneven error handling is deliberate (best-effort vs hard fail).** The user row and provider-connection reads are hard failures (service.go:40-47) — without them the profile is meaningless. Watch stats, taste memory, and the full memory profile are all `err == nil`-guarded best-effort (service.go:51-59, 62-65, 74-77), so a broken memory subsystem degrades the profile instead of taking it down. `GetMemoryProfile` is the exception: its own list errors propagate (service.go:86-92).
4. **`omitempty` fields disappear from JSON.** `WatchStats` (types.go:93) and `Memory` (types.go:91) are omitted entirely when empty/unavailable — a client must tolerate missing keys. `Providers`, by contrast, always has both keys present because `normalizeProviders` pre-seeds them (service.go:183-186).
5. **Memory mutation endpoints are 500s, not 503s, when memory is unconfigured.** The nil-guard returns a plain `fmt.Errorf("memory service is not configured")` (service.go:98-99), which the handlers map to 500 (handler.go:66-69). In production memory is always wired (cmd/main.go:336), so this path is a defensive fallback.
6. **Delete requires explicit confirmation.** The body must carry `confirmed: true` (handler.go:93-94); the handler then hard-codes `true` into the service call (handler.go:97). The `confirmed` parameter exists in the service signature (service.go:104) but no caller passes `false`.
7. **Group ordering is canonical-then-unknown.** `orderedFactGroups` and `orderedSummaryGroups` emit known values in a fixed order and append any unknown sensitivity/summary-type values at the end (service.go:227-244, 246-263). This keeps JSON stable as long as the memory module's constant sets (internal/memory/types.go:35-37; memory summaries in internal/memory/service.go:774-782) don't change.
8. **Naming asymmetry:** the route is `/profile` but the package mixes profile aggregation with memory editing; the `GetMemory`/`UpdateMemoryFact` endpoints are effectively a read/write API for the memory module, surfaced under profile because it is "the user's own data".

## 8. Tests

File: `internal/profile/service_test.go` (178 lines). Run with `cd api && go test ./internal/profile/`.

- **`TestBuildProfileMemoryGroupsFactsAndSummaries`** (service_test.go:69-95) — pure unit test of `buildProfileMemory`/`orderedFactGroups`/`orderedSummaryGroups`: two facts (normal/private sensitivities) and two summaries (global_taste/anime_taste) must produce exactly two fact groups in sensitivity order (normal first) and two summary groups in type order (global_taste first).
- **`TestHandlerMemoryEndpoints`** (service_test.go:97-178) — exercises all five memory handlers (GetMemory, UpdateMemoryFact, DeleteMemoryFact, ConfirmMemoryProposal, DismissMemoryProposal) against a `fakeMemoryService` (service_test.go:20-67), injecting `userID` via `auth.WithUserID` and `{id}` via `chi.RouteContext`. Asserts status codes, `utils.Response.Success`, and that the fake received the expected userID/factID/payload (e.g. service_test.go:134-137 for the update sensitivity, service_test.go:148 for delete confirmation).

Not covered: `GetProfile` aggregation (needs a real or stubbed `postgres.Queries` — the handler tests bypass it), `mapUser`, `normalizeProviders`, `buildTasteMemoryFromFacts`, and the 401/400 error branches of the handlers. The 401 path is implicitly protected by `RequireAuth` at the route level (cmd/api.go:196).
