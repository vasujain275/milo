# agent — LLM agent runtime and tool registry

> `internal/agent` is Milo's pure-Go LLM agent runtime. `Runtime.Stream` turns a user message into a bounded OpenAI (goai) chat stream, exposes a registry of 38 narrow, mostly read-only tools the model can call (catalog search, feeds, recommendations, TMDb/AniList knowledge, web search, memory), and re-emits everything as typed events (`delta`, `tool_call`, `tool_result`, `done`). Tool results are YAML-shaped for the model and carry structured `TitleReference` metadata that the chat module renders as app title cards.
> Status note: actively used — wired in `cmd/main.go:353-375` and driven by the chat module (`internal/chat/service.go:381`); see [chat.md](./chat.md) for the consumer side. When `OPENAI_API_KEY` is missing the runner is never constructed and chat falls back to a placeholder response ([chat.md](./chat.md)).

## 1. Overview

The agent package is the "brain" behind Milo's chat. It is deliberately thin on orchestration and heavy on boundaries: the runtime owns prompt assembly, the tool loop, and event shaping; it never touches Postgres directly. All data access happens through tool `Execute` closures that call injected service interfaces (`ReadOnlyToolDeps`, `MemoryToolService`), so the agent cannot write product state except through those services.

The runtime is built on two libraries: **goai** (`github.com/zendev-sh/goai`, the model/provider abstraction; OpenAI is the only wired provider) and **PocketFlow-Go** (`github.com/The-Pocket/PocketFlow-Go`, a graph/flow library). The whole turn is a single PocketFlow node (`runtime.go:231-401`); the real loop lives inside goai's stream, which runs up to 5 tool steps (`runtime.go:256`). `Runtime.Stream` (`runtime.go:205`) is the single entry point; it validates input, builds the model call with a system prompt and tool options, then forwards four event types to an `emit` callback while the stream runs: text deltas, tool calls (both when announced and when streamed as chunks), tool results, and a final `done`.

The tool registry (`registry.go`) is a thread-safe name→tool map with JSON-schema validation and registration-order preservation. The production registry is built by `NewReadOnlyRegistry` (`read_only_tools.go:224`) from 38 tools in four layers: Milo-native tools (discover feed, recommendation feed/explanation, title search/details, user profile, watch history, watchlist, web search), TMDb knowledge tools, AniList knowledge tools, and memory tools. Despite the "read-only" name, the memory group includes six write tools (`record_explicit_memory`, `update_memory_fact`, `delete_memory_fact`, `refresh_memory_summaries`, `reindex_memory`, `compact_session_state`) — all scoped to the authenticated user.

The package exists to keep the model grounded: the system prompt forbids inventing title metadata (`runtime.go:18-26`), tools return canonical Milo records, and every tool result that contains title-like cards is mirrored into `TitleReference` structs (via `tool_result_yaml.go`) that the app renders as tappable title cards without parsing model prose. The JSON/YAML split follows the policy in `docs/GO_AI_RUNTIME.md`: JSON for machine contracts (schemas, events), YAML for model-readable tool results.

## 2. Files

| File | Lines | Purpose |
|------|-------|---------|
| `internal/agent/runtime.go` | 403 | `Runtime` and `Stream` (PocketFlow node wrapping goai), system prompt, tool-call memoizer, event deduper, error stages |
| `internal/agent/registry.go` | 78 | `Tool` type and thread-safe `Registry` (register/get/convert to goai tools) |
| `internal/agent/types.go` | 82 | Public contracts: `Request`, `Event`, `StreamFailureError`, `ToolCall`, `ToolResult`, `TitleReference`, `Runner` |
| `internal/agent/read_only_tools.go` | 1266 | `ReadOnlyToolDeps`, 17 Milo + TMDb tools, all input/output structs, clamp/normalize/trim helpers |
| `internal/agent/anilist_tools.go` | 687 | 10 AniList tools plus their validators and result trimmers |
| `internal/agent/memory_tools.go` | 426 | `MemoryToolService` interface and 11 memory tools (read + write) |
| `internal/agent/tool_result_yaml.go` | 248 | YAML marshaling of tool results, title-ref extraction, process-global ref store keyed by output string |
| `internal/agent/runtime_test.go` | 510 | Runtime stream/memoizer/deduper/error tests with a fake goai stream |
| `internal/agent/registry_test.go` | 60 | Registry validation + goai conversion tests |
| `internal/agent/read_only_tools_test.go` | 1719 | Per-tool success/validation/auth/dependency tests, registry composition |
| `internal/agent/memory_tools_test.go` | 367 | Memory tool registration, auth requirement, service plumbing with `fakeMemoryService` |

## 3. Key flows

### Flow 1: The agent loop — message in, events out

`Runtime.Stream` (`runtime.go:205`) is the whole turn. Chat calls it via the `Runner` interface with a `Request{Message, Context}` and an `emit` callback (`internal/chat/service.go:381`).

```
chat.Service.StreamRunEvents (service.go:210)
  └─ runner.Stream(ctx, agent.Request{Message, Context}, emitAgentEvent)   (service.go:381)
       ├─ trim + validate message, apiKey                              (runtime.go:206-216)
       ├─ PocketFlow node (runtime.go:231)                              — one node, whole turn
       │   ├─ Prep: re-validate message (runtime.go:233-239)
       │   └─ Exec (runtime.go:241-386):
       │       ├─ Context is prepended as a YAML block:
       │       │    "<context>\n\nuser_message: |\n  <message, indented>"  (runtime.go:244-246)
       │       ├─ model := openai.Chat(model, WithAPIKey)              (runtime.go:250)
       │       ├─ tools := registry.Tools() → memoizer.WrapTools       (runtime.go:253-255)
       │       │    + goai.WithTools + goai.WithMaxSteps(5)            (runtime.go:256)
       │       ├─ goai.StreamText with system prompt, callbacks        (runtime.go:337-357)
       │       │    WithOnToolCallStart → emit tool_call               (runtime.go:341-343)
       │       │    WithOnToolCall     → look up title refs, emit
       │       │                         tool_result w/ refs           (runtime.go:344-352)
       │       └─ consume stream chunks (runtime.go:359-387):
       │            ChunkText      → emit delta                        (runtime.go:366)
       │            ChunkToolCall  → emit tool_call                    (runtime.go:370)
       │            ChunkToolResult→ emit tool_result + stored refs    (runtime.go:372-373)
       │            ChunkError     → fail stage "chunk_error"           (runtime.go:374-376)
       └─ Post: emit "done" unless a failure happened                  (runtime.go:389-397)
```

Error paths:
- Empty message → `"message is required"` (`runtime.go:208-210`). Missing API key → `"chat provider not configured: OPENAI_API_KEY is missing"` (`runtime.go:211-216`).
- Stream creation failure → `StreamFailureError{Stage: "stream_create"}` (`runtime.go:356`); stream-end error → `"stream_err"` (`runtime.go:385`); mid-stream chunk error → `"chunk_error"` (`runtime.go:376`). All three are logged at Warn level with the stage (`handleStreamErr`, `runtime.go:327-336`, warn at :332) and recorded in a shared `failureErr` (`runtime.go:223-229`).
- The first error wins: `setFailure` stores only the first failure and cancels the stream context (`runtime.go:278-290`); `send` drops all events after an error (`runtime.go:316-324`), and Post then skips `done` (`runtime.go:391-392`). So a failed turn ends with an error return, not a `done` event.
- An `emit` callback error aborts the turn the same way (`setErr` + cancel, `runtime.go:262-272`).
- Runner errors propagate to chat, which maps cancellation/deadline to a run stop and other errors to a `run.error` SSE event ([chat.md](./chat.md), `service.go:382-386`).

### Flow 2: Tool registration — code → model-visible tools

```
cmd/main.go:353  NewReadOnlyRegistry(ReadOnlyToolDeps{...})         (read_only_tools.go:224)
  └─ readOnlyTools(deps): 17 core tools (read_only_tools.go:236)
       + memoryTools(deps): 11 memory tools (read_only_tools.go:821, memory_tools.go:70)
       + anilistTools(deps): 10 anilist tools (read_only_tools.go:822, anilist_tools.go:78)
  └─ registry.Register(tool) for each  (read_only_tools.go:227, registry.go:30)
       validation: name non-empty, schema non-empty + valid JSON,
                   duplicate names rejected (registry.go:33-48)
Runtime.Stream → registry.Tools() → []goai.Tool in registration order (registry.go:63-74)
  └─ memoizer.WrapTools wraps each Execute (runtime.go:74-93)
  └─ goai.WithTools(tools...) → schema + Execute sent to the model  (runtime.go:256)
```

`Register` errors are fatal at startup: `cmd/main.go:367` calls `logger.Fatal` if the registry build fails. Tool execution order in the registry is the definition order in `readOnlyTools` (registration order, `registry.go:72-73`).

### Flow 3: Tool inventory — all 38 tools

Every tool validates its JSON input, then either returns a YAML string (usually via `marshalToolResultYAML`) or a descriptive error. **Title refs column** = whether `extractTitleRefs` (`tool_result_yaml.go:68`) can derive `TitleReference`s from the output, which only happens for Milo-native card/entity shapes (discover, recommendation, search, entities) — TMDb/AniList/web outputs do not produce refs (see §7.4).

**Milo-native tools** (`read_only_tools.go:236-532`):

| Tool (file:line) | Purpose | Backing dep / notes | Title refs |
|---|---|---|---|
| `web_search` (:239) | Public web search for recent/external/uncertain facts | `WebSearchClient` (Tavily); limit default 5, max 10 (`clampWebSearchLimit` :873); output `query` + `results` | no |
| `get_discover_feed` (:262) | Current discover feed | `FeedProvider.GetFeed` | yes |
| `get_recommendation_feed` (:283) | Personalized recommendation feed | `RecommendationFeedBuilder.BuildFeed(ctx, userID)`; requires auth (`auth.GetUserID`, see §7.3); `limit_per_section` default 3, max 5, cards trimmed (`clampRecommendationFeedLimit` :826, `trimRecommendationSections` :841) | yes |
| `explain_recommendation` (:308) | Why a title is recommended | Rebuilds the whole feed, finds the card, returns section + rationale; error `"recommendation not found for title: <id>"` (:359) | yes |
| `search_titles` (:363) | Catalog search | `TitleSearcher.SearchTitles`; `title_type` enum `anime/movie/series` validated via `entities.ValidTitleType`; limit default 5, max 20 (`clampSearchLimit` :883) | yes |
| `get_user_profile` (:401) | Authenticated user's profile | `UserProfiler.GetProfile`; requires auth | no |
| `get_watch_history` (:429) | Authenticated user's watch history | `WatchHistoryReader.GetHistory`; `status` enum (5 values, `validWatchHistoryStatus` :898); defaults `Limit:10, Offset:0` (:448), limit ≤20, offset ≥0 | no |
| `get_watchlist` (:475) | Authenticated user's watchlist | `WatchlistReader.GetWatchlist` | no |
| `get_title_details` (:503) | Full title detail by unified UUID | `TitleDetailer.GetTitleDetailByID`; UUID validated | yes |

**TMDb knowledge tools** (`read_only_tools.go:533-824`; all nil-dep-safe, defaults via constants at :141-154 — language `en-US`, region `US`, limit 10 max 20):

| Tool (file:line) | Purpose | Notes | Title refs |
|---|---|---|---|
| `tmdb_search` (:533) | Search movie/tv/multi/person | `include_adult` defaults **true** (`normalizeTMDBBool` :957); page ≥1; results trimmed to limit (`trimSearchResponse` :1014) | no |
| `tmdb_get_title` (:570) | Title metadata | `include` enum: credits, videos, images, external_ids, recommendations, similar, watch/providers (deduped + sorted, `validateTMDBIncludes` :986); fixed caps: credits 15, videos 10, images 10, recs/similar 10 (`trimTitleDetails` :1194) | no |
| `tmdb_get_person` (:611) | Person metadata | `include`: combined/movie/tv credits, external_ids, images; credits 15, pages 10 (`trimPersonDetails` :1213) | no |
| `tmdb_find_external_id` (:646) | Resolve external ID (imdb_id, tvdb_id, …) | `media_type` defaults to `multi`; per-type result filtering (`trimFindResults` :1165) | no |
| `tmdb_get_watch_providers` (:692) | Watch providers for a title | Only the requested region is returned, tiers trimmed to 10 (`trimWatchProviders` :1137) | no |
| `tmdb_get_related_titles` (:720) | recommendations / similar | page ≥1, limit ≤20 (`trimTitlePage` :1027) | no |
| `tmdb_discover_titles` (:754) | Filtered discovery | genre/people/keyword int lists deduped, sorted, ≤20 each (`normalizeTMDBIntList` :1245); `include_adult` default true | no |
| `tmdb_get_reference_data` (:792) | genres / configuration | `configuration` rejects `media_type`; `genres` requires movie/tv (`validateReferenceKindMedia` :1231) | no |

**AniList knowledge tools** (`anilist_tools.go:78-409`; defaults page 1 / limit 10 / max 20 at :13-15; `type` defaults to `ANIME`, `parseAniListMediaType` :436):

| Tool (file:line) | Purpose | Notes | Title refs |
|---|---|---|---|
| `anilist_search_media` (:81) | Search anime/manga | sort/status/season/format/genres/tags filters; sort enum validated (`validateAniListSorts` :499) | no |
| `anilist_get_media` (:141) | Media by `id` or `id_mal` | requires at least one ID | no |
| `anilist_browse_media` (:176) | trending/popular/seasonal/top_rated/upcoming | `kind` default `popular` (`parseAniListBrowseKind` :452); seasonal auto-fills current season/year (`anilist.CurrentSeason`) | no |
| `anilist_search_characters` (:244) | Character search | | no |
| `anilist_get_character` (:267) | Character by ID | | no |
| `anilist_search_staff` (:289) | Staff search | | no |
| `anilist_get_staff` (:312) | Staff by ID | | no |
| `anilist_search_studios` (:334) | Studio search | | no |
| `anilist_get_studio` (:357) | Studio by ID | | no |
| `anilist_get_public_user_list` (:379) | Public user's media list | `username` or `user_id`; status filter | no |

Detail results are capped before returning: tags 20, rankings 10, external links 10, streaming episodes 10, connections 10 (`anilist_tools.go:17-21`, `trimAniListMedia` :575 and friends).

**Memory tools** (`memory_tools.go:70-364`; all require auth; all call `MemoryToolService`):

| Tool (file:line) | Purpose | Notes |
|---|---|---|
| `get_memory_context` (:73) | Bounded memory context for a query | default limit 10, max 20 (`clampMemoryLimit` :400) |
| `search_memory` (:100) | Semantic/query search over facts + summaries | same clamp |
| `get_memory_fact` (:129) | Single fact by UUID | |
| `list_memory_summaries` (:156) | User's summaries | default limit 5, max 10 (`clampSummaryLimit` :414) |
| `record_explicit_memory` (:183) | **Write**: persist an explicit fact | requires `category`, `sensitivity`, `source_type`, `confidence`, `importance` (schema at :185); delegates to `memory.Service.RecordExplicitMemory` (memory/service.go:110) |
| `propose_inferred_memory` (:206) | Create an inferred-memory proposal (needs later confirmation via profile endpoints) | `source_type` enum restricted to `inferred` |
| `update_memory_fact` (:229) | **Write**: patch a fact | all fields optional except `fact_id`; `updateMemoryFactInput.Update()` → `memory.FactUpdate` (:382) |
| `delete_memory_fact` (:256) | **Write**: delete a fact | requires `confirmed: true` else `"confirmed=true is required"` (:272); calls `DeleteMemoryFact(..., confirmed=true)` |
| `refresh_memory_summaries` (:285) | **Write**: regenerate summaries | `summary_types` enum: global_taste, anime_taste, western_taste, avoidances, current_context |
| `reindex_memory` (:309) | **Write**: rebuild embeddings | output truncated to 20 records with `truncated: true` flag (:330-335) |
| `compact_session_state` (:339) | Compact session memory state | |

### Flow 4: Tool-result YAML shaping and title references

This is the bridge between model-facing YAML and app-facing structured data.

```
tool Execute returns (string, error)
  └─ marshalToolResultYAML(v)                       (tool_result_yaml.go:19)
       ├─ yaml.Marshal(v)                           — YAML is the model-readable format
       ├─ extractTitleRefs(v)                       (tool_result_yaml.go:68)
       │    type switch: discover.FeedResponse/Section/Card,
       │    recommendation.Section/Card, recommendationFeedOutput/Section/Card,
       │    recommendationExplanationOutput, searchTitlesOutput,
       │    entities.TitleDetail/UnifiedTitle/RelatedTitle (+ slices, + pointers)
       └─ storeTitleRefsForToolOutput(yamlString, refs)   (tool_result_yaml.go:31)
            titleRefStore[output] = refs             (process-global map, :14-18)
goai fires WithOnToolCall(info)                       (runtime.go:344-352)
  ├─ refs := titleRefsForToolOutput(info.Output)     (tool_result_yaml.go:40)
  └─ emit tool_result event carrying TitleRefs        (runtime.go:351)
chat collects TitleRefs from tool_result events      (service.go:371-375)
  └─ collectTitleCards → catalog hydration → title-card message parts
     (service.go:454-535; see chat.md Flow 2)
```

The ref store is keyed by the **exact YAML output string**, so `titleRefsForToolOutput` works for both the goai callback (which has the output text) and the later `ChunkToolResult` chunk (which only has the call ID — the runtime stores refs per call ID in `titleRefsByCallID`, `runtime.go:299-315`, and re-attaches them at `runtime.go:372-373`). The per-turn memoizer (§7.2) guarantees identical tool calls produce byte-identical outputs, which keeps the string-keyed map effective.

### Flow 5: Streaming events — the chat contract

`Runtime.Stream` emits four event types (`types.go:17`): `delta` (text), `tool_call`, `tool_result`, `done`. Events flow through a deduper (`toolEventDeduper`, `runtime.go:28-57`) because goai delivers tool lifecycle information twice: once via `WithOnToolCallStart`/`WithOnToolCall` callbacks and once as `ChunkToolCall`/`ChunkToolResult` stream chunks. The deduper keys events by call ID (`toolEventKey`, `runtime.go:138-166`) and lets only the first occurrence through; one refinement: a `tool_result` without refs is re-allowed if a later duplicate carries refs (`runtime.go:48-53`), so the richer event wins.

Chat consumes the stream in `emitAgentEvent` (`service.go:360-379`): `delta` is forwarded verbatim as a `message.delta` SSE event, `tool_result` refs are collected and the event is otherwise swallowed, `tool_call`/`done` are ignored. On completion chat emits `message.completed` with text + title-card parts and persists it. The `tool_call` events exist so future consumers (e.g. a UI showing "searching…") can render live progress; today chat does not forward them ([chat.md](./chat.md)).

## 4. Key types

### `agent.Tool` and `agent.Registry` (registry.go:13-24)

- `Tool{Name, Description, InputSchema json.RawMessage, Execute func(context.Context, json.RawMessage) (string, error)}` — `InputSchema` is a JSON Schema fragment sent to the model; `Execute` receives the model's JSON args and returns the YAML text (or error).
- `Registry{mu, tools map[string]Tool, order []string}` — map + insertion-order slice for stable tool listing; all methods are mutex-guarded. Created via `NewRegistry` (registry.go:26). In production only `NewReadOnlyRegistry` builds one; `Registry.Get` is used by tests (e.g. memory_tools_test.go:141).

### `agent.Runtime` (runtime.go:176-182)

`Runtime{model, apiKey string, registry *Registry, streamText streamTextFunc, logger *logging.Logger}`. Constructed by `NewRuntime(model, apiKey)` (runtime.go:184) which defaults the model to `"gpt-5.4-mini"` (runtime.go:186) and injects the real `goai.StreamText` behind the `streamText` field (runtime.go:189-194) so tests can substitute a fake stream. `SetRegistry` (runtime.go:197) and `SetLogger` (runtime.go:201) are the only mutators; `Stream` (runtime.go:205) is the workhorse. `*Runtime` is the only `Runner` implementation in the repo (types.go:80-82, runtime.go:205).

### Event DTOs (types.go)

- `Request{Message, Context string}` (:10-14) — `Context` is optional memory/handoff context prepended to the message (:244-246).
- `Event{Type, Text, Message string; ToolCall *ToolCall; ToolResult *ToolResult}` (:17-24) — the SSE payload contract; emitted types `delta`, `tool_call`, `tool_result`, `done` (:16). `Message` is declared but never emitted.
- `StreamFailureError{Stage, Err}` (:26-29) — wraps provider failures with a stage label; `Error()` (:31) formats `"chat stream failed at <stage>: <err>"` and `Unwrap()` (:41) enables `errors.Is/As`.
- `ToolCall{ID, Name string; Step int; Input json.RawMessage}` (:49-54).
- `ToolResult{ID, Name string; Step int; Output, Error string; Skipped bool; TitleRefs []TitleReference}` (:57-65) — tool errors become a string on the result, not a stream failure, so the model can read them.
- `TitleReference{TitleID, UnifiedTitleID, MediaType, Title string; Year int; PosterURL, QuickReason string; ProviderIDs map[string]string}` (:68-77) — the title-card contract consumed by chat (service.go:454-535).
- `Runner` interface (:80-82) — lets chat depend on the runtime abstractly.

### `ReadOnlyToolDeps` (read_only_tools.go:51-63)

One struct of seven small interfaces plus four clients — `FeedProvider`, `RecommendationFeedBuilder`, `TitleSearcher`, `TitleDetailer`, `UserProfiler`, `WatchHistoryReader`, `WatchlistReader` (defined :23-49), plus `MemoryService MemoryToolService`, `TMDBClient tmdb.TMDBClient`, `AniListClient anilist.AniListClient`, `WebSearchClient websearch.Client`. Everything is injected from `cmd/main.go:353-367`; each tool checks its dep for nil and returns a "not configured" error otherwise. `MemoryToolService` (memory_tools.go:14-26) is an 11-method interface implemented by `memory.Service` (see [memory.md](./memory.md)).

### Input/output structs (unexported, schema-carriers)

- read_only_tools.go: `searchTitlesInput` (:65), `webSearchInput`/`webSearchOutput` (:75/:80), `recommendationFeedInput` (:85), `recommendationFeedOutput`/`Section`/`Card` (:89/:93/:100), `recommendationExplanationInput`/`Output` (:111/:115), `watchHistoryInput`/`Output` (:128/:134), `watchlistOutput` (:138), eight `tmdb*Input` structs (:156-217).
- anilist_tools.go: `anilistMediaSearchInput` (:24), `anilistMediaInput` (:39), `anilistBrowseMediaInput` (:45), `anilistIdentitySearchInput` (:60), `anilistIDInput` (:66), `anilistPublicUserListInput` (:70).
- memory_tools.go: `memoryContextInput` (:28), `memoryFactIDInput` (:33), `memoryListSummariesInput` (:37), `memoryDeleteFactInput` (:41), `memoryRefreshSummariesInput` (:46), `memoryCompactSessionInput` (:50), `memoryReindexOutput` (:55), `memoryListSummariesOutput` (:60), `memoryDeleteFactOutput` (:64), `updateMemoryFactInput` (:365, pointer-field patch struct with `Update()` → `memory.FactUpdate` :382).

### Internal machinery (runtime.go)

- `toolEventDeduper` (:28-57) — dedupes callback-vs-chunk duplicates (Flow 5).
- `toolCallMemoizer` (:59-116) — per-turn, per-`(name, normalized-input)` execution cache (Flow/§7.2).
- `streamHandle` (:169) + `streamTextFunc` (:174) — test seams around `goai.StreamText`.

## 5. Function reference

### registry.go

| Function | Signature | What it does | Params/Returns | Errors | Called by |
|----------|-----------|--------------|----------------|--------|-----------|
| `NewRegistry` | `NewRegistry() *Registry` | Fresh empty registry with map initialized | — | — | `NewReadOnlyRegistry` (read_only_tools.go:225), tests |
| `Register` | `(r *Registry) Register(tool Tool) error` | Validates (trimmed non-empty name :31-33; non-empty valid-JSON schema :35-39), rejects duplicates (:47-48), appends to `order` (:49-50) | `Tool` | `"tool name is required"`, `"tool schema is required"`, `"tool schema must be valid JSON"`, `"tool already registered: <name>"` | `NewReadOnlyRegistry` loop (read_only_tools.go:227), tests |
| `Get` | `(r *Registry) Get(name string) (Tool, bool)` | Lookup by trimmed name, RLock-protected | `name` | — (bool) | tests only (e.g. memory_tools_test.go:141, registry_test.go) |
| `Tools` | `(r *Registry) Tools() []goai.Tool` | Converts registry tools to `goai.Tool` in registration order (:66-73) | — | — | `Runtime.Stream` (runtime.go:253) |

### runtime.go

| Function | Signature | What it does | Params/Returns | Errors | Called by |
|----------|-----------|--------------|----------------|--------|-----------|
| `NewRuntime` | `NewRuntime(model, apiKey string) *Runtime` | Sets default model `gpt-5.4-mini` when empty (:186); injects real `goai.StreamText` into `streamText` (:189-194) | `model`, `apiKey` | — | `cmd/main.go:372` |
| `SetRegistry` | `(r *Runtime) SetRegistry(registry *Registry)` | Attaches the tool registry | — | — | `cmd/main.go:373` |
| `SetLogger` | `(r *Runtime) SetLogger(logger *logging.Logger)` | Attaches logger for provider-failure warnings | — | — | `cmd/main.go:374` |
| `Stream` | `(r *Runtime) Stream(ctx context.Context, req Request, emit func(Event) error) error` | Flow 1: full turn. Validates, runs the PocketFlow node (goai stream + tool loop + events), emits `done` | `ctx`, `Request`, `emit` | `"message is required"` (:208-210); `"chat provider not configured: OPENAI_API_KEY is missing"` (:215); `StreamFailureError` (stages `stream_create` :356, `chunk_error` :376, `stream_err` :385); emit errors; `context.Canceled` from caller | `chat.Service.StreamRunEvents` (service.go:381) |
| `newToolCallMemoizer` | `newToolCallMemoizer() *toolCallMemoizer` | Empty memo map | — | — | `Stream` (runtime.go:255) |
| `WrapTools` | `(m *toolCallMemoizer) WrapTools(tools []goai.Tool) []goai.Tool` | Wraps each `Execute` so it goes through `Do` (:74-93); nil-`Execute` tools passed through | `[]goai.Tool` | — | `Stream` (runtime.go:255) |
| `Do` | `(m *toolCallMemoizer) Do(name string, input json.RawMessage, run func() (string, error)) (string, error)` | Dedupes concurrent + repeated identical calls: first caller runs, others block on `ready` channel and reuse output/error (:95-116) | `name`, `input`, `run` | re-returns the original `run` error to all waiters | wrapped tool Executes |
| `toolMemoKey` / `normalizeToolInput` | `toolMemoKey(name string, input json.RawMessage) string` / `normalizeToolInput(input json.RawMessage) string` | Key = trimmed name + `\x00` + canonicalized JSON (:118-136); key order-insensitive so `{"a":1,"b":2}` ≡ `{"b":2,"a":1}` | — | — | `Do` (:98) |
| `newToolEventDeduper` | `newToolEventDeduper() *toolEventDeduper` | Empty seen-set | — | — | `Stream` (:296) |
| `Allow` | `(d *toolEventDeduper) Allow(event Event) bool` | Dedupes by `toolEventKey`; upgrade rule: a `tool_result` seen without refs is re-allowed if a later one has refs (:48-53) | `Event` | — (bool) | `Stream.send` (:319-321) |
| `toolEventKey` | `toolEventKey(event Event) (string, bool)` | Key by call ID, else name+input fallback for calls, name for results (:138-166) | `Event` | — | `Allow` (:38) |

### types.go

| Function | Signature | What it does | Errors | Called by |
|----------|-----------|--------------|--------|-----------|
| `StreamFailureError.Error` | `(e *StreamFailureError) Error() string` | `"chat stream failed at <stage>: <err>"` or bare err when stage empty (:31-36) | — | Go error interface |
| `StreamFailureError.Unwrap` | `(e *StreamFailureError) Unwrap() error` | Returns `Err` for `errors.Is/As` (:41-43) | — | stdlib `errors` |

### tool_result_yaml.go

| Function | Signature | What it does | Params/Returns | Errors | Called by |
|----------|-----------|--------------|----------------|--------|-----------|
| `marshalToolResultYAML` | `marshalToolResultYAML(v any) (string, error)` | YAML-marshals `v`, extracts title refs, stores them under the marshaled string in the process-global `titleRefStore` (:19-29) | any | `"marshal tool result yaml: <err>"` | every tool Execute that returns structured data |
| `storeTitleRefsForToolOutput` | `storeTitleRefsForToolOutput(output string, refs []TitleReference)` | Global map write keyed by exact output string (:31-37) | — | — | `marshalToolResultYAML` (:26) |
| `titleRefsForToolOutput` | `titleRefsForToolOutput(output string) []TitleReference` | Global map read + clone (:40-48) | — | — | `Runtime.Stream` `WithOnToolCall` (runtime.go:349) |
| `cloneTitleRefs` | `cloneTitleRefs(refs []TitleReference) []TitleReference` | Deep-ish copy (deep-copies `ProviderIDs`) (:50-66) | — | — | `titleRefsForToolOutput` (:45), `storeTitleRefsForToolOutput` (:36), `storeTitleRefs` (runtime.go:303) |
| `extractTitleRefs` | `extractTitleRefs(v any) []TitleReference` | Recursive type switch over discover/recommendation/entities card shapes (Flow 4) (:68-216); unhandled types → nil | any | — | `marshalToolResultYAML` (:20) |
| `titleReferenceFromCard` | `titleReferenceFromCard(unifiedTitleID, titleType, canonicalName string, year int, posterURL, quickReason string) TitleReference` | Card → ref; `TitleID` = `UnifiedTitleID` (:218-228) | — | — | `extractTitleRefs` (cards) |
| `titleReferenceFromEntity` | `titleReferenceFromEntity(id, titleType, canonicalName, title string, year *int32, posterURL *string, quickReason string) TitleReference` | Entity → ref; prefers `title` over `canonicalName`, nil-safe year/poster (:230-248) | — | — | `extractTitleRefs` (entities) |

### read_only_tools.go

| Function | Signature | What it does | Errors | Called by |
|----------|-----------|--------------|--------|-----------|
| `NewReadOnlyRegistry` | `NewReadOnlyRegistry(deps ReadOnlyToolDeps) (*Registry, error)` | Builds `readOnlyTools` and registers each; first registration error aborts (:224-232) | registration errors | `cmd/main.go:353` |
| `readOnlyTools` | `readOnlyTools(deps ReadOnlyToolDeps) []Tool` | The 17 core tools (Flow 3), then appends `memoryTools(deps)` + `anilistTools(deps)` (:821-822) | — | `NewReadOnlyRegistry` (:226) |
| `trimRecommendationSections` | `trimRecommendationSections(sections []recommendation.Section, limit int) []recommendationFeedSection` | Copies sections/cards, caps cards per section, deep-copies signal/action slices (:841-871) | — | `get_recommendation_feed` (:304) |
| `clampRecommendationFeedLimit` | `clampRecommendationFeedLimit(limit *int) int` | default 3, max 5 (:826-838) | — | `get_recommendation_feed` (:304) |
| `clampWebSearchLimit` | `clampWebSearchLimit(limit *int) int` | default 5, max 10 (:873-881) | — | `web_search` (:254) |
| `clampSearchLimit` | `clampSearchLimit(limit *int32) int32` | default 5, max 20 (:883-896) | — | `search_titles` |
| `validWatchHistoryStatus` | `validWatchHistoryStatus(status string) bool` | 5 statuses (watching/completed/on_hold/dropped/plan_to_watch) (:898-906) | — | `get_watch_history` |
| `clampWatchHistoryLimit` / `clampWatchHistoryOffset` | `(int) int32` / `(int) int32` | limit default 10 max 20 (:907-915); offset floor 0 (:917-922) | — | `get_watch_history` (:460-463) |
| `clampTMDBLimit` / `clampTMDBPage` | `(limit *int) int` / `(page *int) int` | default 10 max 20 (:924-932); page ≥1 (:934-939) | — | all tmdb tools |
| `normalizeTMDBLanguage` / `normalizeTMDBRegion` | `(string) string` | default `en-US` / `US` (:941-955) | — | all tmdb tools |
| `normalizeTMDBBool` | `normalizeTMDBBool(v *bool, defaultValue bool) bool` | nil → default (:957-962); called with `true` for `include_adult` | — | `tmdb_search`, `tmdb_discover_titles` |
| `parseTMDBMediaType` / `parseOptionalTMDBMediaType` | `(value string, allowed ...tmdb.MediaType) (tmdb.MediaType, error)` | Enum check against allowed set (:964-984) | `"media_type is required"`, `"invalid media_type: <v>"` | all tmdb tools |
| `validateTMDBIncludes` | `validateTMDBIncludes(includes []string, allowed map[string]struct{}) ([]string, error)` | Trim, dedupe, sort include list (:986-1008) | `"invalid include: <v>"` | `tmdb_get_title` (:586), `tmdb_get_person` (:623) |
| `clampTMDBResultLimit` | `clampTMDBResultLimit(limit *int) int` | alias of `clampTMDBLimit` (:1010-1012) | — | result-trimming tools |
| `trimSearchResponse` / `trimTitlePage` | `(*tmdb.SearchResponse, int) tmdb.SearchResponse` / `(*tmdb.TitlePage, int) tmdb.TitlePage` | Copy + truncate result slices to limit (:1014-1033) | — | `tmdb_search` (:566); `tmdb_get_related_titles` (:750), `tmdb_discover_titles` (:788) |
| `trimCreditCollection` / `trimTMDBCredits` | `(*tmdb.CreditCollection, int, int) *tmdb.CreditCollection` / `([]tmdb.CreditPerson, int) []tmdb.CreditPerson` | Cap cast/crew (:1040-1055) | — | `trimTitleDetails`, `trimPersonDetails` |
| `trimTMDBVideos` / `trimTMDBImages` / `trimTMDBImageSlice` | `(*tmdb.VideoCollection, int)` / `(*tmdb.ImageCollection, int)` / `([]tmdb.Image, int)` | Cap videos (:1057-1068); cap each image kind (:1070-1088) | — | `trimTitleDetails`, `trimPersonDetails` |
| `trimReferenceData` | `(*tmdb.ReferenceData, int) tmdb.ReferenceData` | Cap genres, change keys, image sizes (:1090-1135) | — | `tmdb_get_reference_data` |
| `trimWatchProviders` / `trimTMDBProviders` | `(*tmdb.WatchProviderResults, string, int) tmdb.WatchProviderResults` / `([]tmdb.WatchProvider, int) []tmdb.WatchProvider` | Keep only requested region; cap flatrate/buy/rent to 10 (:1137-1163) | — | `tmdb_get_watch_providers` (:716) |
| `trimFindResults` / `trimTMDBSearchResults` | `(*tmdb.FindResults, tmdb.MediaType, int) tmdb.FindResults` / `([]tmdb.SearchResult, int) []tmdb.SearchResult` | Truncate each result kind; null out kinds excluded by `mediaType` (:1165-1192) | — | `tmdb_find_external_id` |
| `trimTitleDetails` / `trimPersonDetails` | `(*tmdb.TitleDetails) tmdb.TitleDetails` / `(*tmdb.PersonDetails) tmdb.PersonDetails` | Apply the fixed caps (credits 15, videos/images 10, recs/similar 10) (:1194-1229) | — | `tmdb_get_title` (:608), `tmdb_get_person` |
| `validateReferenceKindMedia` | `validateReferenceKindMedia(kind, mediaType string) (tmdb.MediaType, error)` | genres → require movie/tv; configuration → reject media_type (:1231-1243) | `"invalid reference kind: <k>"`, `"media_type is not allowed for configuration"` | `tmdb_get_reference_data` |
| `normalizeTMDBIntList` | `normalizeTMDBIntList(values []int) ([]int, error)` | Dedupe, sort, positive-only, ≤20 (:1245-1266) | `"too many values: max 20"`, `"value must be positive"` | `tmdb_discover_titles` |

### anilist_tools.go

| Function | Signature | What it does | Errors | Called by |
|----------|-----------|--------------|--------|-----------|
| `anilistTools` | `anilistTools(deps ReadOnlyToolDeps) []Tool` | The 10 AniList tools (Flow 3) (:78-409) | — | `readOnlyTools` (read_only_tools.go:822) |
| `clampAniListPage` / `clampAniListLimit` | `(*int) int` / `(*int) int` | page ≥1 default 1 (:419-424); limit default 10 max 20 (:426-432) | — | all anilist tools |
| `parseAniListMediaType` | `(value string, allowDefault bool) (string, error)` | `ANIME`/`MANGA`; empty → `ANIME` when `allowDefault` (:436-450) | `"type is required"`, `"invalid type: <v>"` | all media tools |
| `parseAniListBrowseKind` | `(value string) (string, error)` | empty → `popular`; trending/popular/seasonal/top_rated/upcoming (:452-471) | `"invalid kind: <v>"` | `anilist_browse_media` |
| `validateAniListSeason` / `validateAniListStatus` | `(string) (string, error)` | empty → ok; season WINTER..FALL (:473-484); status FINISHED..HIATUS (:486-497) | `"invalid season/status: <v>"` | search/browse/public-list tools |
| `validateAniListSorts` | `(values []string) ([]string, error)` | Dedupe against 7 sort keys (:499-529) | `"invalid sort: <v>"` | `anilist_search_media`, `anilist_browse_media` |
| `normalizePositiveInt` | `(value *int) (*int, error)` | nil → nil; else ≥1 (:531-540) | `"must be positive"` | `season_year` handling |
| `normalizeAniListStringList` | `(values []string) []string` | Trim/dedupe genre/tag lists (:542-560) | — | search/browse |
| `trimAniListPage` | `(page *anilist.Page, limit int) anilist.Page` | Truncate media/characters/staff/studios/mediaList (:562-573) | — | all list-returning tools |
| `trimAniListMedia` | `(media *anilist.Media) anilist.Media` | Cap tags/rankings/links/episodes/connections (20/10/10/10/10) (:575-590) | — | `anilist_get_media`, page trimming |
| `trimAniListCharacter` / `trimAniListStaff` / `trimAniListStudio` | `(*anilist.Character|Staff|Studio) <T>` | Cap embedded media connections to 10 (:592-617) | — | get_character/staff/studio |
| `trimAniList*` collection trimmers (10 fns) | `([]T, int) []T` | Copy + truncate per collection type (:619-687) | — | the trimmers above |

### memory_tools.go

| Function | Signature | What it does | Errors | Called by |
|----------|-----------|--------------|--------|-----------|
| `memoryTools` | `memoryTools(deps ReadOnlyToolDeps) []Tool` | The 11 memory tools (Flow 3) (:70-364) | — | `readOnlyTools` (read_only_tools.go:821) |
| `updateMemoryFactInput.Update` | `(i updateMemoryFactInput) Update() memory.FactUpdate` | Converts the pointer-field patch struct into `memory.FactUpdate` (:382-398) | — | `update_memory_fact` Execute (:248) |
| `clampMemoryLimit` | `clampMemoryLimit(limit *int) int` | default 10, max 20 (:400-412) | — | context/search/compact tools |
| `clampSummaryLimit` | `clampSummaryLimit(limit *int) int` | default 5, max 10 (:414-426) | — | `list_memory_summaries` |

## 6. Dependencies

**Internal packages** (all consumed through the `ReadOnlyToolDeps` / `MemoryToolService` interfaces, never directly):
- `internal/discover` — `FeedResponse`/`Section`/`Card` shapes and title-ref extraction (tool_result_yaml.go:76-100)
- `internal/recommendation` — feed sections/cards + explanation output (tool_result_yaml.go:101-146); the facade is injected as `RecommendationFeedBuilder` (cmd/main.go:355)
- `internal/entities` — `UnifiedTitle`/`TitleDetail`/`RelatedTitle`, `ValidTitleType` (read_only_tools.go:380, tool_result_yaml.go:147-183)
- `internal/profile` — `ProfileResponse` via `UserProfiler`
- `internal/watchhistory` — `HistoryFilters`/`WatchEntry` (read_only_tools.go:448)
- `internal/watchlist` — `Entry`
- `internal/memory` — `MemoryToolService` impl, `FactInput`/`FactUpdate`/`SummaryType`/`RetrievalResult` etc. (memory_tools.go:14-26; service in [memory.md](./memory.md))
- `internal/tmdb` — `TMDBClient` interface + request/response types (interface in tmdb/interface.go:7)
- `internal/anilist` — `AniListClient` interface, media/character/staff/studio/page types, `CurrentSeason`/`Browse*` constants
- `internal/websearch` — `Client`/`Result` (`Title, URL, Snippet, Source`), Tavily-backed (websearch/client.go:17-31)
- `internal/auth` — `auth.GetUserID(ctx)` for user-scoped tools (auth/context.go:18)
- `internal/logging` — warn-level provider failure logging (runtime.go:213, 332)

**External libraries**: `github.com/zendev-sh/goai v0.7.1` (go.mod:17 — streaming, tool calls, `WithMaxSteps`), `github.com/zendev-sh/goai/provider/openai` (the only provider, runtime.go:250), `github.com/The-Pocket/PocketFlow-Go` (go.mod:6 — the flow wrapper, runtime.go:231-401), `gopkg.in/yaml.v3` (tool-result YAML), `github.com/google/uuid` (tool input parsing).

**DB / external APIs**: none directly. The agent reads/writes Postgres only via injected services (entities, discover, recommendation, memory, profile, watchhistory, watchlist) and calls TMDb, AniList, and Tavily through the injected (cached) clients from `cmd/main.go:353-367`. Redis/provider caches are invisible to this package.

## 7. Gotchas & design decisions

**7.1 One PocketFlow node, one bounded loop.** The PocketFlow graph is a single node (`runtime.go:231`); the "flow" is really goai's internal tool loop capped by `goai.WithMaxSteps(5)` (`runtime.go:256`). PocketFlow gives the turn a uniform start/prep/exec/post shape and a place to attach the final `done` emission — the graph machinery is not used for multi-node branching today. This matches the GO_AI_RUNTIME decision "PocketFlow-Go is required for bounded flows" (docs/GO_AI_RUNTIME.md:33).

**7.2 Tool-call memoization: same call, one execution.** `toolCallMemoizer` (runtime.go:59-116) dedupes tool executions within a turn by `(name, canonicalized-JSON-input)` (`toolMemoKey`/`normalizeToolInput`, runtime.go:118-136 — key order-insensitive JSON, so `{"title":"Inception","year":2010}` and `{"year":2010,"title":"Inception"}` hit the same entry). Consequences: (a) a model that re-issues the same call gets the identical result text — which is what makes the string-keyed title-ref store (Flow 4) reliable; (b) concurrent identical calls are coalesced via a `ready` channel; (c) **failures are memoized too** — the first error is re-returned to every duplicate caller. The memoizer is created fresh per turn (runtime.go:255), so nothing leaks across requests. Verified by `TestRuntimeStreamMemoizesEquivalentToolCalls` (runtime_test.go:256) and `TestRuntimeStreamDoesNotMemoizeDifferentToolCalls` (runtime_test.go:304).

**7.3 Double delivery of tool events.** goai reports tool calls both through `WithOnToolCallStart`/`WithOnToolCall` callbacks (runtime.go:341-352) and as `ChunkToolCall`/`ChunkToolResult` stream chunks (runtime.go:368-373). Without dedup the SSE stream would emit each `tool_call`/`tool_result` twice. `toolEventDeduper` keys by call ID (`toolEventKey`, runtime.go:138-166) and drops the second copy; the callback copy (which carries output text and refs) wins for results, and the chunk copy for a result only re-fires if the callback version had no refs but the chunk's stored refs exist (runtime.go:48-53). Tests: runtime_test.go:192, 215.

**7.4 The "title-card" pipeline only works for Milo-native outputs.** `extractTitleRefs` (tool_result_yaml.go:68) recognizes only discover/recommendation/entities/search output shapes. TMDb, AniList, web-search, profile, watchlist, and memory tool outputs produce **no** `TitleReference`s, even though `titleCardToolHint` ("…so Milo can emit structured title refs for app title cards", read_only_tools.go:234) is appended to several TMDb/AniList tool descriptions. The design intent: provider tools supply knowledge, and the model is nudged to then call a ref-producing tool (`search_titles`/`get_title_details`/feeds) before naming a title in its answer. The hint's wording is broader than the extraction coverage — don't assume a tmdb/anilist result will render as a card.

**7.5 The title-ref store is a process-global string-keyed map.** `titleRefStore` (tool_result_yaml.go:14-18) is shared across all requests and keyed by the full YAML output string; entries are never evicted and grow with distinct tool outputs (though the per-turn memoizer limits duplicates within a turn, distinct queries produce distinct keys). This is a deliberate shortcut: it lets `ChunkToolResult` (which carries only a call ID) recover refs without parsing YAML. `ponytail:` note — global map with unbounded growth; needs a TTL/size cap or per-run scoping if chat volume grows.

**7.6 Tool errors are data, not failures.** An `Execute` error becomes `ToolResult.Error` (runtime.go:345-348), not a stream failure — the model sees the error text and can recover (e.g. retry with different args). Only provider-stream failures become `StreamFailureError`s. Validation errors inside tools follow the same rule, which is why users can get tool error strings inside an otherwise successful run.

**7.7 Auth is context-based.** User-scoped tools call `auth.GetUserID(ctx)` and error with `"authenticated user is required"` when absent (e.g. read_only_tools.go:293-296). The agent relies on the HTTP auth middleware having populated the context before chat's `StreamRunEvents` runs ([auth.md](./auth.md)). Tools are also nil-dep-guarded — each returns `"<x> is not configured"` when its injected service is missing, so the registry can be built (and chat can start) before all optional config exists.

**7.8 No `done` on failure — chat depends on this.** `SetPost` emits `done` only when `haveFailure()` is nil (runtime.go:391-393). Chat's `emitAgentEvent` ignores `done` anyway (service.go:360-379) and treats a nil error from `runner.Stream` as completion, so a stream failure surfaces as a runner error → `run.error`, never as a silent empty success.

**7.9 YAML for the model, JSON for the machine.** All tool outputs are YAML (via `marshalToolResultYAML`), all schemas/events are JSON — the split mandated by the data-format policy (docs/GO_AI_RUNTIME.md:107-121) and followed consistently here. Some output structs carry explicit `yaml` tags (e.g. `webSearchOutput`, read_only_tools.go:80-83; the memory outputs), others rely on yaml.v3's default lowercased-field naming (e.g. `searchTitlesOutput`, read_only_tools.go:65-73) — both render valid YAML and the model treats them the same.

**7.10 The "read-only" registry can write.** `NewReadOnlyRegistry` (read_only_tools.go:224) is so named because the original tool set was read-only, but the memory group (memory_tools.go:70) includes six write tools (record/update/delete/refresh/reindex/compact — all user-scoped, `delete_memory_fact` additionally requires `confirmed: true`, memory_tools.go:272). The name is historical; the actual guarantee is "narrow + user-scoped", not "no writes". This is also the closest thing to a deviation from the GO_AI_RUNTIME tooling shape ("explicit write confirmations" only, docs/GO_AI_RUNTIME.md:134): memory writes happen directly through tools rather than through a confirm step.

**7.11 Context injection format.** `Request.Context` (memory retrieval + handoff, assembled by chat at service.go:343-351) is prepended as `"<context>\n\nuser_message: |\n  <message indented>"` (runtime.go:244-246) — a YAML-ish block so the model cleanly separates canned context from the live user message. The context is not escaped beyond indentation; it is trusted input from chat.

**7.12 Timeouts/stream hygiene.** The stream context is derived from the request context with `context.WithCancel` (runtime.go:247-248) and cancelled on the first error (`setErr`/`setFailure` both cancel, runtime.go:270, 283). The HTTP server leaves write timeouts unset so long SSE streams are not cut off (cmd/main.go:398-399), which means per-turn streaming duration is bounded by goai's own behavior plus the 5-step cap, not by a server deadline.

## 8. Tests

Four test files (all table/closure style, no external services — every dependency is a fake):

- **registry_test.go** — `TestRegistryRegisterValidatesNameDuplicateAndSchema` (:9) covers the four registration error paths; `TestRegistryToolsConvertsToGoAITools` (:26) verifies the goai conversion preserves name/description/schema and that `Execute` receives raw JSON input.
- **runtime_test.go** — a `fakeStream` (runtime_test.go:17-38) plus `streamTextFunc` injection makes `Stream` fully testable without a network. Covers: default model (:87), chunk→event mapping incl. title refs (:94, :137), deduper behavior (:192, :215), memoization equivalence/non-equivalence (:256, :304), and all three failure stages with `StreamFailureError` + warn-log assertions (:347, :405, :461), plus missing-API-key (:504). Notable trick: `applyGoaiOptions`/`invokeToolCallbacks`/`goaiToolsFromOptions` (runtime_test.go:40-93) reflect over goai's option type to invoke the callbacks and extract the wrapped tools from options.
- **read_only_tools_test.go** — per-tool success, input validation/clamping, missing-auth, missing-dependency, and error-propagation tests; registry composition tests (`TestReadOnlyRegistryIncludesPersonalContextTools` :971, `TestReadOnlyRegistryIncludesTMDBTools` :983, `TestAniListReadOnlyToolsRegistryContainsAllTools` :1272) pin the full tool inventory. TMDB/AniList sections use `fakeTMDBClient`/`fakeAniListClient` implementations of the client interfaces.
- **memory_tools_test.go** — `fakeMemoryService` (memory_tools_test.go:12-120) records every call's args, enabling assertions that each tool passes the right userID/query/limit; tests: registration (:122), auth requirement (:147), service plumbing (:178).

Run with `cd api && go test ./internal/agent/...` (also covered by the repo-wide `go test ./...`).

## Related docs

- [chat.md](./chat.md) — the only consumer of `agent.Runner`; SSE run lifecycle, title-card hydration
- [memory.md](./memory.md) — the `MemoryToolService` implementation behind the memory tools
- [tmdb.md](./tmdb.md), [anilist.md](./anilist.md) — provider clients the tools call
- [entities.md](./entities.md), [discover.md](./discover.md), [recommendation.md](./recommendation.md), [watchlist.md](./watchlist.md), [watchhistory.md](./watchhistory.md) — services backing the Milo-native tools
- [cmd.md](./cmd.md) — wiring of the registry and runner at startup
- Top-level: [docs/GO_AI_RUNTIME.md](../../docs/GO_AI_RUNTIME.md) — the design plan this package implements
