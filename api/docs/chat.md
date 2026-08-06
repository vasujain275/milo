# chat — conversational chat service driving the agent

> The chat module is Milo's conversational surface: it accepts a user message, persists it, queues an in-memory "run", and streams the assistant's answer over SSE with typed events (`run.status`, `message.delta`, `message.completed`, `run.error`). The heavy lifting is delegated to the agent runtime (`internal/agent`), which calls read-only tools (feed, search, recommendations, memory) and returns structured title references; chat turns those references into rendered title-card parts, persists the completed message as JSON parts, and updates the user's session state in `internal/memory` (including compaction). Chat also owns the durable "pending action" lifecycle (migration 00006): confirm/cancel endpoints that resolve into real watchlist/mark-watched writes through the discover module.
> Status note: actively used — wired in `cmd/main.go:377-383`, routed at `cmd/api.go:216-222`. The agent runtime it delegates to is live (`cmd/main.go:369-376`), but when `OPENAI_API_KEY` is missing the runner is nil and chat emits a placeholder response (see Gotchas §7.1).

## 1. Overview

Chat is the API layer between the app's chat UI and the agent runtime. It is deliberately split into three responsibilities. `handler.go` is a thin HTTP shell: it authenticates, decodes requests, and translates service errors into 4xx responses; for the streaming route it sets up SSE headers and writes `event:`/`data:` frames. `service.go` is the orchestrator: it owns the run lifecycle (queue → stream → complete/stop), persistence of user and assistant messages, hydration of title cards from the catalog, and the pending-action state machine. `types.go` defines the wire contract: request/response DTOs, the four SSE event types, the three message-part kinds (`text`, `title_cards`, `confirm_action`), and run/action status constants.

The central design decision is the **two-phase message flow**: `POST /api/v1/chat/messages` only validates, persists the user message, and returns `202 Accepted` with a `run_id` and status `queued` (service.go:102-143); the actual generation happens later when the client connects to `GET /api/v1/chat/runs/{runId}/events` (service.go:210-407). Runs live in an in-memory registry keyed by run ID, with at most one active run per conversation (`QueueRun` supersedes the previous run, service.go:1081-1089). During the stream, the service forwards `delta` events verbatim, collects `TitleReference`s from `tool_result` events, and on completion builds a `message.completed` event whose parts are persisted as the assistant message content (service.go:409-430).

Chat is the only consumer of `agent.Runner` in the API, and the agent runtime in turn is the only producer of the tool calls that recommend titles. The bridge between the two is `agent.TitleReference` — structured title metadata (IDs, provider IDs, poster, rationale) that the agent attaches to tool results. Chat enriches each reference against the `unified_titles` catalog (`GetUnifiedTitleByID` + `GetTitleProviderIDs`, service.go:474-506) before rendering a card, falling back to the agent-supplied values when the catalog lookup misses. After a completed run, chat writes the turn pair (user + assistant) into the session state and may trigger memory compaction (service.go:586-655), so the conversation's context survives across turns even though the run registry itself is ephemeral.

## 2. Files

| File | Lines | Purpose |
|------|-------|---------|
| `internal/chat/service.go` | 1195 | Orchestration: `Service` struct + injected interfaces (Store, SessionMemory, agent.Runner, discoverActionRecorder), send/queue, SSE run lifecycle, message persistence, title-card hydration, session-state update + compaction trigger, pending-action state machine, in-memory run registry |
| `internal/chat/handler.go` | 227 | HTTP handlers for the six `/api/v1/chat` routes, SSE writer, request/query decoding, route-param fallback parsing |
| `internal/chat/types.go` | 189 | Wire DTOs (`SendMessageRequest`, `ThreadMessage`, `MessagePart`, …), SSE event types, part/event constructors, run + action status/kind constants |
| `internal/chat/service_test.go` | 1183 | Fake store/runner/session-memory/discover-recorder; service behavior tests (queueing, streaming, stop/supersede, title cards, session state, action transitions) |
| `internal/chat/handler_test.go` | 273 | Endpoint tests: typed responses, SSE shape, auth rejection, write-failure logging |

## 3. Key flows

### Flow 1: Send a message and stream the run (the message lifecycle)

Trigger: `POST /api/v1/chat/messages` (cmd/api.go:218) or `GET /api/v1/chat/runs/{runId}/events` (cmd/api.go:219).

```
Client ──POST /chat/messages──▶ Handler.SendMessage (handler.go:25)
   │  auth check (handler.go:26-28), decode (handler.go:31-35), non-empty message (handler.go:36-39)
   ▼
Service.SendMessage (service.go:102)
   ├─ authenticatedUserID (service.go:103)             [auth.GetUserID, service.go:994-1000]
   ├─ store nil check (service.go:107-109)
   ├─ TrimSpace + "message is required" (service.go:111-113)
   ├─ normalizeSendMessageHandoff (service.go:116-119) [validation, service.go:1002-1030]
   ├─ ensurePrimaryConversation (service.go:121-123)   [find-or-create, service.go:975-992]
   ├─ CreateMessage role="user" (service.go:126-131)   [queries/chat.sql CreateMessage]
   ├─ runID = uuid; QueueRun (service.go:134-137)      [registry, service.go:1077-1100]
   └─ 202 {run_id, conversation_id, status:"queued"} (service.go:142, handler.go:46)

Client ──GET /chat/runs/{runId}/events──▶ Handler.StreamRunEvents (handler.go:69)
   │  SSE headers + 200 + flush (handler.go:87-91)
   ▼
Service.StreamRunEvents (service.go:210)
   ├─ runID required (service.go:211-214), auth (service.go:216-219)
   ├─ registry.GetRun → "run not found" / "forbidden" if not owner (service.go:221-228)
   ├─ already stopped/completed → emit that status, no re-run (service.go:230-234)
   ├─ streamCtx + AttachCancel (service.go:237-239)    [stop hook, service.go:1113-1120]
   ├─ emitStatus(running) → emitStatus(streaming) (service.go:331-336, helper 251-262)
   ├─ memory context: GetMemoryContext(userID, prompt, 10) → JSON (service.go:343-350)
   │    └─ + serialized handoff JSON appended (service.go:351-356)
   ▼
agent.Runtime.Stream (service.go:381)  [internal/agent/runtime.go:205]
   │  OpenAI (goai) stream, up to 5 tool steps (runtime.go:256), system prompt (runtime.go:18-26)
   ├─ "delta" events ─▶ forwarded as message.delta, appended to responseText (service.go:365-370)
   ├─ "tool_result" ─▶ TitleRefs collected, NOT forwarded (service.go:371-375)
   └─ "done" (agent emits it, runtime.go:393)
   ▼
   ├─ runner error: stopped/canceled/deadline → stopRun; else return err (service.go:382-387)
   ├─ AdvanceStatus(completed) (service.go:391-393)
   ├─ buildCompletedEvent(text, titleRefs) (service.go:394, builder 266-272)
   ├─ persistCompletedAssistantMessage (service.go:395-397, impl 409-430)
   │    └─ CreateMessage role="assistant", content = JSON of MessageCompletedData.Parts
   ├─ emit message.completed (service.go:398-400)
   ├─ recordCompletedSessionState (service.go:404, impl 586-655)   [Flow 4]
   └─ emit run.status completed (service.go:406)

Error paths:
  • SendMessage errors → 400 with error text (handler.go:43-45); store/auth errors propagate.
  • Stream errors after headers → run.error event (handler.go:103-109, emit at :107); HTTP status stays 200.
  • Client disconnect / StopRun / new message in same conversation → stopRun path:
    MarkStopped + cancel (service.go:247-250, 1161-1175) → runner sees canceled ctx (service.go:382-384).
```

Placeholder path: if `s.runner == nil` (no `OPENAI_API_KEY` in `cmd/main.go:349-352, 371-376`), the stream emits running/streaming statuses, three hard-coded delta chunks ("Placeholder ", "response ", "from the chat skeleton.", service.go:241-242), then a completed event with that placeholder text — same persistence + session-state bookkeeping as a real run (service.go:274-329).

### Flow 2: Title cards — tool references to rendered catalog cards

Trigger: a `message.completed` event being built after an agent run (service.go:266-272).

```
agent.ToolResult.TitleRefs (service.go:371-375)
   ▼
collectTitleCards (service.go:454-472)
   ├─ titleCardItemFromReference per ref (service.go:461)
   ├─ skip refs with empty TitleID (service.go:462-464)
   └─ dedupe by TitleID (seen map, service.go:465-469)
        ▼
titleCardItemFromReference (service.go:474-506)
   ├─ start from agent fields (titleCardItemFromAgentReference, service.go:475, impl 518-535)
   ├─ resolve catalog ID: UnifiedTitleID else TitleID (canonicalTitleIDFromAgentReference, service.go:480, impl 508-516)
   ├─ GetUnifiedTitleByID: miss → keep agent card (service.go:485-487)
   ├─ hit → catalog fields override (TitleID, MediaType, Title, Year, PosterURL, QuickReason; service.go:490-501)
   └─ GetTitleProviderIDs → merge, catalog wins, agent fills missing providers
        (titleProviderIDsFromCatalog service.go:503, impl 537-552; mergeMissingStringMaps service.go:504, impl 554-573)
   ▼
TitleCardsPart(items...) appended to completed event parts (service.go:268-270)
   ▼
persistCompletedAssistantMessage (service.go:409-430) — parts JSON stored as message content
```

On replay, `GET /api/v1/chat/messages` detects assistant rows whose content starts with `{`, parses `MessageCompletedData`, and serves both `parts` and a plain-text `content` reconstructed from the text parts (service.go:198-205, helpers 432-452).

### Flow 3: Pending actions — creation, surfacing, confirm/cancel, durable write

Migration 00006 (`internal/adapters/postgres/migrations/00006_chat_pending_actions.sql:5-19`) adds `chat_pending_actions`: a durable per-user action queue with `kind`, optional `conversation_id` / `title_id`, JSONB `payload`, and a status CHECK constraint `('pending','confirmed','canceled','expired','failed')` plus indexes on `(user_id, status)` and `(id, user_id)` (:21-22).

```
CreatePendingAction / CreatePendingActionPart (service.go:782-800)   [no production callers today, see Gotchas §7.9]
   ▼
createPendingAction (service.go:802-847)
   ├─ kind required (service.go:811-814); UUIDs parsed if present (service.go:816-832)
   ├─ payload defaults to {} (service.go:834-837)
   └─ CreateChatPendingAction status="pending" (service.go:839-846)  [queries/chat_pending_actions.sql]

Surface: ConfirmActionPart → message.completed part type "confirm_action"
   (types.go:163-173; part fields types.go:114-126); run completion copies its
   ActionID/Kind/Label into session state PendingConfirmActions (service.go:657-675, 634-636).

Client ──POST /chat/actions/{actionId}/confirm|/cancel──▶ (cmd/api.go:221-222)
   ▼
Handler.ConfirmAction / CancelAction (handler.go:126-139 / 141-154)
   ▼
Service.ConfirmAction / CancelAction (service.go:849-851 / 853-855)
   ▼
resolvePendingAction (service.go:857-915)
   ├─ auth + action id required/valid (service.go:858-872)
   ├─ GetChatPendingActionByIDAndUser — scoped to user (service.go:874-880)
   ├─ already in target status → idempotent return (service.go:882-884)
   ├─ not pending → return current status, no transition (service.go:885-887)
   ├─ UpdateChatPendingActionStatus — guarded UPDATE ... WHERE status='pending' (service.go:889-893)
   │    └─ pgx.ErrNoRows → re-read and return current status (CAS loser path, service.go:894-905)
   ├─ if confirmed → recordConfirmedAction (service.go:908-912)
   │    └─ chatActionToDiscoverRequest (service.go:931-962): kind → discover action type
   │       (service.go:964-973), default FeedID "chat", SectionID = action type, payload can
   │       override feed_id/section_id; unsupported kind → no-op (service.go:917-929)
   │    └─ discover.RecordAction → durable watchlist/mark-watched write (discover/service.go:879)
   │         └─ recorder failure → error "confirm action durable write failed after confirmation"
   │            — the DB transition is NOT rolled back (service.go:910-911)
   └─ return {action_id, status}
```

### Flow 4: Post-completion session state update and compaction

After a completed (or placeholder) run, `recordCompletedSessionState` (service.go:586-655) writes the turn into the conversation's session state in `internal/memory` ([memory.md](./memory.md) — wave 5, not yet written):

```
recordCompletedSessionState (service.go:586)
   ├─ no-op if sessionMemory nil (service.go:587-589)
   ├─ GetSessionState — pgx.ErrNoRows treated as empty state (service.go:596-602)
   ├─ append {user, run.message} + {assistant, response} turns (service.go:606-610)
   ├─ summary = compactAssistantResponseSummary — first 160 chars (service.go:611, 688-697)
   ├─ SessionStateInput = previous state carried forward + new fields (service.go:612-627)
   │    ├─ RawTurnWindow capped at 12 (service.go:623, capSessionTurns 728-736)
   │    ├─ PromptBudgetPct = heuristic: 0.7·turns/12 + 0.3·summary/160 (service.go:625, 699-716)
   │    └─ LastResponseSummary, LastCompactedAt, CompactionMetadata preserved
   ├─ run handoff → SourceHandoff (service.go:628-630, mapping 677-686)
   ├─ title-card IDs appended to RecentTitleDecisionIDs (service.go:631-633)
   ├─ confirm_action refs appended to PendingConfirmActions (service.go:634-636)
   ├─ UpsertSessionState (service.go:638-643)   [memory/session_state.go:39-52]
   ├─ ShouldCompactSession(state, budget, userTurnCount, meaningfulChange)
   │    (service.go:646-648; memory/session_state.go:71-85) — meaningfulChange=true whenever the
   │    run had a handoff, title decisions, or confirm actions → eager compaction
   └─ CompactSessionStateForConversation(query=prompt, limit=10) (service.go:650-654)
        [memory/session_state.go:87; embeds the memory context summary]
```

All session-memory failures are logged as warnings and swallowed — chat never fails a stream because memory is down (service.go:596-602, 638-643, 650-654; GetMemoryContext errors ignored at service.go:345-350).

### Flow 5: Session management — primary conversation and message replay

There is exactly one implicit conversation per user: `ensurePrimaryConversation` (service.go:975-992) looks up the oldest non-deleted conversation (`GetPrimaryConversationByUser`, `queries/chat.sql`) and creates one if missing. Both `SendMessage` and `ListMessages` use it when no `conversation_id` is supplied (service.go:121-123, 154-161). `ListMessages` (service.go:145-208) paginates the thread: `limit` defaults to 50 and caps at 100, `offset` floors at 0 (service.go:168-177); the SQL joins `messages` to `conversations` so rows are scoped to the requesting user (queries/chat.sql ListMessages). The response is non-streaming (`GET /api/v1/chat/messages`, handler.go:49-67) — it is the replay endpoint; the live answer always comes over SSE. There is no non-streaming "get the answer" endpoint: a run only executes while the SSE connection is open (see Gotchas §7.2).

## 4. Key types

### `Service` (service.go:50-59)
```go
type Service struct {
    store                  Store                  // Postgres access (sqlc-generated querier)
    sessionMemory          SessionMemory          // memory.Service — session state + memory context
    runner                 agent.Runner           // agent.Runtime — nil ⇒ placeholder path
    discoverActionRecorder discoverActionRecorder // discover.Service.RecordAction
    logger                 *logging.Logger
    registryMu sync.Mutex
    registry   *runRegistry                       // in-memory run bookkeeping
}
```
Wired via setters in `cmd/main.go:378-382`; the struct is also built directly in tests (`&Service{store: ...}`).

The three injected interfaces are the module's test seams:
- `Store` (service.go:38-48): 9 sqlc-generated queries — conversations (`GetPrimaryConversationByUser`, `CreateConversation`), messages (`CreateMessage`, `ListMessages`), pending actions (`CreateChatPendingAction`, `GetChatPendingActionByIDAndUser`, `UpdateChatPendingActionStatus`), catalog (`GetUnifiedTitleByID`, `GetTitleProviderIDs`). Implemented by `postgres.Querier` (generated by sqlc from `internal/adapters/postgres/queries/*.sql`, do not edit).
- `SessionMemory` (service.go:31-36): `GetSessionState`, `UpsertSessionState`, `CompactSessionStateForConversation`, `GetMemoryContext` — all methods of `memory.Service` ([memory.md](./memory.md) — wave 5, not yet written).
- `discoverActionRecorder` (service.go:27-29): `RecordAction(ctx, userID, discover.ActionRequest)` — implemented by `discover.Service` (discover/service.go:879).

`FeedProvider` (service.go:23-25) is declared and accepted by `NewService` but never stored or called — dead parameter (see Gotchas §7.5).

### `runRegistry` / `runRecord` (service.go:1054-1068)
In-memory, mutex-protected maps: `runs` (runID → record) and `activeByConversation` (conversationID → current runID). A `runRecord` holds runID, userID, conversationID, message, handoff (cloned, service.go:1189-1194), status, and a `cancel` func attached while streaming (service.go:1113-1120). Terminal statuses are `completed` / `stopped` (service.go:1185-1187). One run per conversation: `QueueRun` marks the previous non-terminal run of the same user stopped and cancels it (service.go:1081-1089). Because the registry is process-local, runs never survive a restart, and a queued run does nothing until a client streams it (Gotchas §7.2). `MarkCompleted` (service.go:1157-1159) and `isTerminal(runID)` (service.go:1177-1183) are unused.

### `SendMessageHandoff` (types.go:42-53)
Carries context from other surfaces ("Ask Milo" entry points): `source_surface` must be one of `""`, `discover`, `title`, `library` (service.go:1016-1021); a handoff that trims to the zero value is treated as absent (service.go:1023-1029). It is serialized into the agent prompt context (service.go:351-356, 1032-1041) and mapped into `memory.SessionHandoff` for session state (service.go:677-686).

### SSE events and message parts (types.go)
Event names (types.go:8-13): `run.status`, `message.delta`, `message.completed`, `run.error`. Event payload structs: `RunStatusEvent` (types.go:131-135), `MessageDeltaEvent` (137-141), `MessageCompletedEvent` (143-147, embeds `MessageCompletedData{Parts}` types.go:127-129), `RunErrorEvent` (149-153). Part kinds (types.go:15-19): `text`, `title_cards`, `confirm_action`; `MessagePart` (types.go:114-126) carries all three shapes. Constructors: `TextPart`, `TitleCardsPart`, `ConfirmActionPart`, `NewRunStatusEvent`, `NewMessageDeltaEvent`, `NewMessageCompletedEvent`, `NewRunErrorEvent` (types.go:155-189).

Status constants: run — `queued`, `running`, `streaming`, `completed`, `stopped` (types.go:21-27); action — `pending`, `confirmed`, `canceled`, `expired`, `failed` (types.go:29-35, mirroring the DB CHECK constraint); action kinds — `watchlist_add`, `watched_mark` (types.go:37-40).

### `TitleCardItem` (types.go:104-112)
The rendered card: title_id, media_type, title, year, poster_url, quick_reason, and `provider_ids` (provider → provider-native ID, used by the app to deep-link). Built from `agent.TitleReference` (agent/types.go:68-77) + catalog hydration (Flow 2).

### `ChatPendingAction` (postgres)
sqlc model for `chat_pending_actions` (migration 00006:5-19; queries/chat_pending_actions.sql). Key fields: `ID`, `UserID`, `ConversationID` (nullable, FK ON DELETE SET NULL), `Kind`, `TitleID` (nullable), `Payload` (JSONB), `Status`, `ResolvedAt` (set by the guarded UPDATE, queries/chat_pending_actions.sql).

## 5. Function reference

Citations in this table are to `internal/chat/` files unless another path is given.

### service.go

| Function | Signature | What it does | Params/Returns | Errors | Called by |
|----------|-----------|--------------|----------------|--------|-----------|
| `NewService` | `NewService(model, apiKey string, feedProvider ...FeedProvider) *Service` | Returns `&Service{registry: newRunRegistry()}`. **model, apiKey, feedProvider are ignored** (service.go:61-63). | — | — | `cmd/main.go:377` |
| `NewServiceWithRegistry` | `NewServiceWithRegistry(model, apiKey string, registry any, feedProvider ...FeedProvider) *Service` | Same as `NewService`; replaces the registry if the `any` is a `*runRegistry` (service.go:65-71). | — | — | **no callers** (dead) |
| `SetStore` | `SetStore(store Store)` | Injects the Postgres store (service.go:73-75). | — | — | `cmd/main.go:378` |
| `SetSessionMemory` | `SetSessionMemory(sessionMemory SessionMemory)` | Injects session-state/memory access (service.go:77-79). | — | — | `cmd/main.go:380` |
| `SetAgentRunner` | `SetAgentRunner(runner agent.Runner)` | Injects the agent runtime; nil ⇒ placeholder path (service.go:81-83). | — | — | `cmd/main.go:381` |
| `SetLogger` | `SetLogger(logger *logging.Logger)` | Injects the logger (service.go:85-87). | — | — | `cmd/main.go:379` |
| `SetDiscoverActionRecorder` | `SetDiscoverActionRecorder(recorder discoverActionRecorder)` | Injects the durable action recorder (service.go:89-91). | — | — | `cmd/main.go:382` |
| `ensureRegistry` | `ensureRegistry() *runRegistry` | Lazy-inits `s.registry` under `registryMu` (service.go:93-100). | — | — | `SendMessage` :136, `StreamRunEvents` :221, `StopRun` :769, tests |
| `SendMessage` | `SendMessage(ctx, req SendMessageRequest) (SendMessageResponse, error)` | Flow 1 entry: validates, persists user message, queues run, returns `202`-style `{run_id, conversation_id, status:"queued"}` (service.go:102-143). Side effects: `CreateMessage` (user), `QueueRun`. | `req.Message` trimmed; optional `req.Handoff` normalized | "unauthorized"; "chat store is not configured" :108; "message is required" :113; handoff source_surface invalid (:1002-1030); store errors | `Handler.SendMessage` (handler.go:41) |
| `ListMessages` | `ListMessages(ctx, req ListMessagesRequest) (ListMessagesResponse, error)` | Flow 5: paginated thread replay; defaults to the primary conversation; assistant rows parsed back into parts (service.go:145-208). | limit default 50 / cap 100 :168-174; offset ≥ 0 :175-177 | "unauthorized"; "chat store is not configured"; "conversation id is invalid" :165; store errors | `Handler.ListMessages` (handler.go:61) |
| `StreamRunEvents` | `StreamRunEvents(ctx, runID string, emit func(string, any) error) error` | Flow 1 core: drives a run to completion over the `emit` callback, or stops it. Designed for a single streamer per run — concurrent streams on the same run are not guarded (service.go:210-407). Side effects: `CreateMessage` (assistant), session-state upsert/compaction, registry status changes. | `emit(eventName, payload)` called with `run.status` / `message.delta` / `message.completed` | "run id is required" :213; "unauthorized"; "run not found" :224; "forbidden" :227; "run message is required" :340; runner errors :386; emitter errors propagate; stopped runs return after emitting `stopped` | `Handler.StreamRunEvents` (handler.go:103) |
| `persistCompletedAssistantMessage` | `persistCompletedAssistantMessage(ctx, conversationID string, completedEvent MessageCompletedEvent) error` | Marshals `completedEvent.Data` (the parts) and inserts it as the assistant message content (service.go:409-430). | — | "chat store is not configured"; "conversation id is invalid"; marshal/create wrapped errors | `StreamRunEvents` :317, :395 |
| `messagePartsFromStoredContent` | `messagePartsFromStoredContent(content string) []MessagePart` | Parses stored assistant content if it starts with `{`; returns nil otherwise (service.go:432-442). | — | — | `ListMessages` :199 |
| `textFromMessageParts` | `textFromMessageParts(parts []MessagePart) string` | Concatenates the `text` parts (service.go:444-452). | — | — | `ListMessages` :201 |
| `collectTitleCards` | `collectTitleCards(ctx, refs []agent.TitleReference) []TitleCardItem` | Hydrates + dedupes title refs by TitleID (service.go:454-472). | — | — | `StreamRunEvents` closure :264 |
| `titleCardItemFromReference` | `titleCardItemFromReference(ctx, ref agent.TitleReference) TitleCardItem` | Catalog-first card build with agent fallback (service.go:474-506). Side effects: `GetUnifiedTitleByID`, `GetTitleProviderIDs`. | — | — | `collectTitleCards` :461 |
| `canonicalTitleIDFromAgentReference` | `canonicalTitleIDFromAgentReference(ref agent.TitleReference) (pgtype.UUID, bool)` | Prefers `UnifiedTitleID`, falls back to `TitleID` (service.go:508-516). | — | — | `titleCardItemFromReference` :480 |
| `titleCardItemFromAgentReference` | `titleCardItemFromAgentReference(ref agent.TitleReference) TitleCardItem` | Copies agent fields into a card; clones ProviderIDs (service.go:518-535). | — | — | `titleCardItemFromReference` :475 |
| `titleProviderIDsFromCatalog` | `titleProviderIDsFromCatalog(ctx, store Store, titleID pgtype.UUID) map[string]string` | Loads `(provider → provider_id)` rows, skipping empties (service.go:537-552). | — | — | `titleCardItemFromReference` :503 |
| `mergeMissingStringMaps` | `mergeMissingStringMaps(primary, secondary map[string]string) map[string]string` | Union where `primary` wins; nil if both empty (service.go:554-573). | — | — | `titleCardItemFromReference` :504 |
| `cloneStringMap` | `cloneStringMap(input map[string]string) map[string]string` | Shallow map copy, nil for empty (service.go:575-584). | — | — | `titleCardItemFromAgentReference` :532, `mergeMissingStringMaps` :558 |
| `recordCompletedSessionState` | `recordCompletedSessionState(ctx, run runRecord, assistantResponse string, completedEvent MessageCompletedEvent)` | Flow 4: merges turn into session state, upserts, triggers compaction. All failures logged + swallowed (service.go:586-655). | — | — | `StreamRunEvents` :326, :404 |
| `completedSessionRefs` | `completedSessionRefs(event MessageCompletedEvent) ([]uuid.UUID, []memory.SessionActionRef)` | Extracts title-card IDs and confirm-action refs from the completed event's parts (service.go:657-675). | — | — | `recordCompletedSessionState` :604 |
| `sessionHandoffFromSendMessageHandoff` | `sessionHandoffFromSendMessageHandoff(handoff *SendMessageHandoff) *memory.SessionHandoff` | Maps surface→`Source`, title/section/feed→`Target`, prompt/rationale/context→`Notes` (service.go:677-686). | — | — | `recordCompletedSessionState` :629 |
| `compactAssistantResponseSummary` | `compactAssistantResponseSummary(text string) string` | Whitespace-normalizes; first 160 chars or "assistant response" (service.go:688-697). | — | — | `recordCompletedSessionState` :611 |
| `estimateSessionPromptBudgetPct` | `estimateSessionPromptBudgetPct(rawTurns []memory.SessionTurn, summary string) float32` | Heuristic budget: `0.7·min(1, turns/12) + 0.3·min(1, len(summary)/160)`, clamped 0-1 (service.go:699-716). | — | — | `recordCompletedSessionState` :625 |
| `countSessionTurns` | `countSessionTurns(turns []memory.SessionTurn, role string) int` | Case-insensitive role count (service.go:718-726). | — | — | `recordCompletedSessionState` :646 |
| `capSessionTurns` | `capSessionTurns(turns []memory.SessionTurn, limit int) []memory.SessionTurn` | Keeps the last `limit` turns, copied (service.go:728-736). | — | — | `recordCompletedSessionState` :623 |
| `firstNonEmpty` | `firstNonEmpty(values ...string) string` | First trimmed non-empty value, else "" (service.go:738-745). | — | — | `sessionHandoffFromSendMessageHandoff` :683-684 |
| `cloneAnyMap` | `cloneAnyMap(input map[string]any) map[string]any` | Shallow copy (service.go:747-756). | — | — | `recordCompletedSessionState` :624 |
| `StopRun` | `StopRun(ctx, runID string) (RunControlResponse, error)` | Marks the run stopped and cancels its stream; idempotent (service.go:758-780). Side effect: registry `MarkStopped` :778 (cancels the attached cancel func, service.go:1161-1175). | — | "unauthorized"; "run id is required"; "run not found"; "forbidden" | `Handler.StopRun` (handler.go:118) |
| `CreatePendingAction` | `CreatePendingAction(ctx, req CreatePendingActionRequest) (ActionControlResponse, error)` | Creates a pending action row (service.go:782-789). | — | see `createPendingAction` | **no callers** (dead — tests only) |
| `CreatePendingActionPart` | `CreatePendingActionPart(ctx, req CreatePendingActionRequest, label, confirmText, cancelText string) (MessagePart, error)` | Creates the action and returns a `confirm_action` part referencing it (service.go:791-800). | — | see `createPendingAction` | **no callers** (dead — tests only) |
| `createPendingAction` | `createPendingAction(ctx, req CreatePendingActionRequest) (postgres.ChatPendingAction, error)` | Validates and inserts: kind required, optional UUIDs, payload default `{}`, status `pending` (service.go:802-847). | — | "unauthorized"; "chat store is not configured"; "kind is required"; "conversation id is invalid"; "title id is invalid"; store errors | `CreatePendingAction` :783, `CreatePendingActionPart` :792 |
| `ConfirmAction` | `ConfirmAction(ctx, actionID string) (ActionControlResponse, error)` | Resolves action to `confirmed` + durable write (service.go:849-851). | — | see `resolvePendingAction` | `Handler.ConfirmAction` (handler.go:133) |
| `CancelAction` | `CancelAction(ctx, actionID string) (ActionControlResponse, error)` | Resolves action to `canceled` (service.go:853-855). | — | see `resolvePendingAction` | `Handler.CancelAction` (handler.go:148) |
| `resolvePendingAction` | `resolvePendingAction(ctx, actionID, nextStatus string) (ActionControlResponse, error)` | Flow 3 state machine: user-scoped read, idempotent/no-op guards, guarded CAS update, re-read on `pgx.ErrNoRows`, optional recorder call on confirm (service.go:857-915). | — | "unauthorized"; "action id is required"; "chat store is not configured"; "action id is invalid"; store errors; recorder errors wrapped as "confirm action durable write failed after confirmation" :910 | `ConfirmAction` :850, `CancelAction` :854 |
| `recordConfirmedAction` | `recordConfirmedAction(ctx, userID uuid.UUID, action postgres.ChatPendingAction) error` | Maps the action to `discover.ActionRequest` and calls `RecordAction`; nil recorder or unmappable kind ⇒ no-op (service.go:917-929). | — | recorder errors | `resolvePendingAction` :909 |
| `chatActionToDiscoverRequest` | `chatActionToDiscoverRequest(action postgres.ChatPendingAction) (discover.ActionRequest, bool)` | Builds the discover request; defaults `FeedID:"chat"`, `SectionID`=action type; payload `feed_id`/`section_id` override (service.go:931-962). | — | — | `recordConfirmedAction` :923 |
| `chatActionKindToDiscoverActionType` | `chatActionKindToDiscoverActionType(kind string) (string, bool)` | Maps `watchlist_add`/`watched_mark` (and discover-native spellings) to discover action types (service.go:964-973). | — | — | `chatActionToDiscoverRequest` :932 |
| `ensurePrimaryConversation` | `ensurePrimaryConversation(ctx, userID uuid.UUID) (postgres.Conversation, error)` | Oldest active conversation or create (service.go:975-992). Side effect: `CreateConversation` on miss. | — | "chat store is not configured"; store errors | `SendMessage` :121, `ListMessages` :156 |
| `authenticatedUserID` | `authenticatedUserID(ctx context.Context) (uuid.UUID, error)` | Wraps `auth.GetUserID` into an "unauthorized" error (service.go:994-1000). | — | "unauthorized" | `SendMessage` :103, `ListMessages` :146, `StreamRunEvents` :216, `StopRun` :759, `createPendingAction` :803, `resolvePendingAction` :858 |
| `normalizeSendMessageHandoff` | `normalizeSendMessageHandoff(handoff *SendMessageHandoff) (*SendMessageHandoff, error)` | Trims all fields; validates `source_surface ∈ {"", discover, title, library}`; zero-value ⇒ nil (service.go:1002-1030). | — | "handoff source_surface is invalid" :1019 | `SendMessage` :116 |
| `serializedHandoffContext` | `serializedHandoffContext(handoff *SendMessageHandoff) string` | JSON-marshals the handoff for the agent prompt; "" on nil/marshal failure (service.go:1032-1041). | — | — | `StreamRunEvents` :351 |
| `uuidToPgtype` | `uuidToPgtype(id uuid.UUID) pgtype.UUID` | Wraps a UUID as valid pgtype.UUID (service.go:1043-1045). | — | — | throughout |
| `pgUUIDString` | `pgUUIDString(id pgtype.UUID) string` | "" if invalid, else canonical UUID string (service.go:1047-1052). | — | — | throughout |
| `newRunRegistry` | `newRunRegistry() *runRegistry` | Empty registry (service.go:1070-1075). | — | — | `NewService` :62, `ensureRegistry` :97 |
| `(r) QueueRun` | `QueueRun(userID uuid.UUID, conversationID, runID, message string, handoff *SendMessageHandoff)` | Registers the run as `queued`; supersedes + cancels the previous active run of the same user/conversation (service.go:1077-1100). | — | — | `SendMessage` :137 |
| `(r) GetRun` | `GetRun(runID string) (runRecord, bool)` | Copy of the record (service.go:1102-1111). | — | — | `StreamRunEvents` :222, `StopRun` :770, tests |
| `(r) AttachCancel` | `AttachCancel(runID string, cancel context.CancelFunc)` | Stores the stream's cancel func (service.go:1113-1120). | — | — | `StreamRunEvents` :239 |
| `(r) IsStopped` | `IsStopped(runID string) bool` | True if status is `stopped` (service.go:1122-1128). | — | — | `StreamRunEvents` `isStopped` closure :245 |
| `(r) SetStatus` | `SetStatus(runID, status string)` | Sets status; clears `activeByConversation` on terminal (service.go:1130-1140). | — | — | `MarkCompleted` :1158 |
| `(r) AdvanceStatus` | `AdvanceStatus(runID, status string) bool` | Like `SetStatus` but returns false (no change) if run missing/terminal (service.go:1142-1155). | — | — | `StreamRunEvents` :252, :287, :313, :391 |
| `(r) MarkCompleted` | `MarkCompleted(runID string)` | Sets `completed` (service.go:1157-1159). | — | — | **no callers** (dead) |
| `(r) MarkStopped` | `MarkStopped(runID string)` | Sets `stopped`, invokes + clears the cancel func, clears `activeByConversation` (service.go:1161-1175). | — | — | `stopRun` closure :248, `StopRun` :778 |
| `(r) isTerminal` | `isTerminal(runID string) bool` | Registry-level check (service.go:1177-1183). | — | — | **no callers** (dead) |
| `(r) runRecord.isTerminal` | `(r *runRecord) isTerminal() bool` | `completed` or `stopped` (service.go:1185-1187). | — | — | `QueueRun` :1082, `SetStatus` :1136, `AdvanceStatus` :1147, :1151 |
| `cloneSendMessageHandoff` | `cloneSendMessageHandoff(handoff *SendMessageHandoff) *SendMessageHandoff` | Shallow clone (service.go:1189-1194). | — | — | `QueueRun` :1096 |

### handler.go

| Function | Signature | What it does | Params/Returns | Errors | Called by |
|----------|-----------|--------------|----------------|--------|-----------|
| `NewHandler` | `NewHandler(service *Service, logger *logging.Logger) *Handler` | Handler constructor (handler.go:21-23). | — | — | `cmd/main.go:383` |
| `SendMessage` | `SendMessage(w http.ResponseWriter, r *http.Request)` | POST /chat/messages: auth :26-28, decode :31-35, non-empty message :36-39, service call :41, `202 Accepted` :46. | — | 401 Unauthorized; 400 "Invalid request body" / "message is required" / service error text | chi route (cmd/api.go:218) |
| `ListMessages` | `ListMessages(w http.ResponseWriter, r *http.Request)` | GET /chat/messages: auth :50, decode :55, service :61, `200 OK` :66. | limit/offset/conversation_id from query (decodeListMessagesRequest :166-190) | 401; 400 decode/service errors | chi route (cmd/api.go:217) |
| `StreamRunEvents` | `StreamRunEvents(w http.ResponseWriter, r *http.Request)` | GET /chat/runs/{runId}/events: auth :71, `http.Flusher` check :75-78, runId required :81-85, SSE headers + 200 + flush :87-91, frames via `emit` closure :93-108, service :103, post-stream error → `run.error` event + warn log :103-109. | — | 401; 500 "Streaming not supported"; 400 "run id is required"; errors after headers surface as `run.error` events, not HTTP status | chi route (cmd/api.go:219) |
| `StopRun` | `StopRun(w http.ResponseWriter, r *http.Request)` | POST /chat/runs/{runId}/stop: auth :113, service :118, `200 OK` :123. | runId from path | 401; 400 service errors | chi route (cmd/api.go:220) |
| `ConfirmAction` | `ConfirmAction(w http.ResponseWriter, r *http.Request)` | POST /chat/actions/{actionId}/confirm: auth :128, service :133, `200 OK` :138. | actionId from path | 401; 400 service errors | chi route (cmd/api.go:221) |
| `CancelAction` | `CancelAction(w http.ResponseWriter, r *http.Request)` | POST /chat/actions/{actionId}/cancel: auth :143, service :148, `200 OK` :153. | actionId from path | 401; 400 service errors | chi route (cmd/api.go:222) |
| `decodeSendMessageRequest` | `decodeSendMessageRequest(r *http.Request) (SendMessageRequest, error)` | `utils.DecodeJSON` + trims Message/ConversationID (handler.go:156-164). | — | decode errors | `Handler.SendMessage` (handler.go:31) |
| `decodeListMessagesRequest` | `decodeListMessagesRequest(r *http.Request) (ListMessagesRequest, error)` | Parses `limit` (default 50) / `offset` (default 0) as non-negative ints; `conversation_id` trimmed (handler.go:166-190). | — | "limit must be a non-negative integer"; "offset must be a non-negative integer" | `Handler.ListMessages` (handler.go:55) |
| `routeParam` | `routeParam(r *http.Request, key string) string` | `chi.URLParam` first; falls back to splitting the URL path after `runs/` or `actions/` (for non-chi test routes) (handler.go:192-212). | key ∈ {runId, actionId} | — | `Handler.StreamRunEvents` (handler.go:81), `Handler.StopRun` (handler.go:117), `Handler.ConfirmAction` (handler.go:132), `Handler.CancelAction` (handler.go:147) |
| `writeSSE` | `writeSSE(w http.ResponseWriter, flusher http.Flusher, eventName string, payload any) error` | Writes `event: <name>\n` + `data: <json>\n\n` and flushes (handler.go:214-227). | — | marshal/write errors | `Handler.StreamRunEvents` emit closure (handler.go:94) |

### types.go — constructors

| Function | Signature | What it does | Errors | Called by |
|----------|-----------|--------------|--------|-----------|
| `TextPart` | `TextPart(text string) MessagePart` | text part (types.go:155-157). | — | `StreamRunEvents` builder :267 |
| `TitleCardsPart` | `TitleCardsPart(items ...TitleCardItem) MessagePart` | title_cards part (types.go:159-161). | — | `StreamRunEvents` builder :269 |
| `ConfirmActionPart` | `ConfirmActionPart(actionID, kind, titleID, label, confirmText, cancelText string) MessagePart` | confirm_action part (types.go:163-173). | — | `CreatePendingActionPart` :797 |
| `NewRunStatusEvent` | `NewRunStatusEvent(runID, status string) RunStatusEvent` (types.go:175-177). | — | — | `StreamRunEvents`/`StopRun` paths |
| `NewMessageDeltaEvent` | `NewMessageDeltaEvent(runID, text string) MessageDeltaEvent` (types.go:179-181). | — | — | `StreamRunEvents` :370 |
| `NewMessageCompletedEvent` | `NewMessageCompletedEvent(runID string, parts ...MessagePart) MessageCompletedEvent` (types.go:183-185). | — | — | `StreamRunEvents` :271 |
| `NewRunErrorEvent` | `NewRunErrorEvent(runID, message string) RunErrorEvent` (types.go:187-189). | — | — | `Handler.StreamRunEvents` (handler.go:107) |

## 6. Dependencies

**Internal packages** (imports at service.go:1-21, handler.go:1-14):
- `internal/agent` — `Runner` interface, `Request`, `Event`, `ToolResult`, `TitleReference` (agent/types.go). Chat is the only caller of `Runner.Stream`.
- `internal/memory` — session state (`GetSessionState`, `UpsertSessionState`, `CompactSessionStateForConversation`), memory context (`GetMemoryContext`), types `SessionState(Input)`, `SessionTurn`, `SessionActionRef`, `SessionHandoff`, `ShouldCompactSession` ([memory.md](./memory.md) — wave 5, not yet written).
- `internal/auth` — `GetUserID(ctx)` (auth/context.go:17-18).
- `internal/discover` — `ActionRequest`/`ActionResponse` (discover/types.go:42-56), `RecordAction` (discover/service.go:879), action-type constants (discover/types.go:34-39). **Cycle note:** discover does not import chat; chat depends one-way on discover.
- `internal/logging` — zap wrapper (`logging.Logger`).
- `internal/utils` — `DecodeJSON`, `WriteError`, `WriteSuccess` (utils/json.go:13-14, utils/response.go:30-44).
- `internal/adapters/postgres` — sqlc-generated `Querier` implementing `Store` (generated from `internal/adapters/postgres/queries/chat.sql` and `queries/chat_pending_actions.sql`, do not edit).

**External libraries:** `github.com/go-chi/chi/v5` (URL params, handler.go:9), `github.com/jackc/pgx/v5` (`pgx.ErrNoRows`, `pgtype.UUID`), `github.com/google/uuid`, `go.uber.org/zap` (transitively via logging; used in tests).

**DB tables:** `conversations`, `messages` (00001_initial_schema.sql:103-132), `chat_pending_actions` (00006_chat_pending_actions.sql:5-19), `unified_titles` + `title_provider_ids` (read-only catalog hydration; [entities.md](./entities.md)), `chat_session_states` (via memory module; [memory.md](./memory.md) — wave 5, not yet written).

**Redis / external APIs:** none directly. The agent runtime downstream uses OpenAI (via goai) and Tavily web search (`cmd/main.go:342-346`); memory embedding runs inside `memory.Service` — see [memory.md](./memory.md) (wave 5, not yet written).

## 7. Gotchas & design decisions

1. **`NewService` ignores its model/apiKey/feedProvider arguments** (service.go:61-63). The runner is injected separately (`SetAgentRunner`); `cmd/main.go:377` still passes the values plus `discoverService` as a `FeedProvider` that is never read. The real gate is `chatAPIKey`: with `OPENAI_API_KEY` unset, `chatRunner` stays nil (cmd/main.go:371-376) and every stream serves the hard-coded **placeholder text** "Placeholder response from the chat skeleton." (service.go:241-242, 274-329) — with full persistence and session-state bookkeeping, so a placeholder run looks like a real one in history. Docs claim chat is live end-to-end (docs/ARCHITECTURE.md:40), which is only true with a provider key configured.
2. **Runs execute only while the SSE connection is open; the registry is in-memory.** `SendMessage` returns `queued` immediately, but nothing starts the run — the generation happens inside the `GET /runs/{runId}/events` handler (service.go:381). A client that never connects leaves the run queued forever; an API restart forgets all runs (registry is a plain map, service.go:1054-1068). This is a deliberate two-phase design for the streaming UI, not a worker model.
3. **One active run per conversation; new message kills the old one.** `QueueRun` marks the previous non-terminal run of the same user stopped and invokes its cancel func (service.go:1081-1089). The old stream then unwinds via the `isStopped` checks and emits a final `run.status: stopped` (service.go:247-250, 382-384). The stopped run's partial output is **not** persisted — no assistant message is written for it (persistence happens only on the completed path, service.go:391-405; verified by test `TestStreamRunEventsStoppedRunDoesNotWriteSessionState`).
4. **Stop is cooperative cancellation, not a hard abort.** `StopRun`/`MarkStopped` set the status and call the attached cancel func (service.go:1161-1175). The runner context is canceled, but the agent stream must observe it; every emit and loop iteration re-checks `isStopped()` (service.go:244-246, 284-295, 360-363). Stop is idempotent and owner-only (service.go:758-780; `TestStopRunIsIdempotent`, `TestWrongUserCannotStreamOrStopRun`).
5. **Title cards are catalog-first with agent fallback, and provider IDs merge.** `titleCardItemFromReference` (service.go:474-506) overwrites the agent's card with `unified_titles` data when the catalog row exists; on lookup miss the agent's values are kept (`TestStreamRunEventsFallsBackToAgentTitleCardWhenCatalogMissing`). Provider IDs from the catalog win and the agent's map fills the gaps (`mergeMissingStringMaps`, service.go:554-573). Duplicates across tool calls are dropped by TitleID (service.go:465-469). Title-card IDs also feed `RecentTitleDecisionIDs` in session state (service.go:631-633) — that's how future turns "remember" titles the user engaged with.
6. **The confirm/cancel transition is a guarded CAS, and re-requests are safe.** `UpdateChatPendingActionStatus` only matches `status = 'pending'` (queries/chat_pending_actions.sql), so concurrent confirm+cancel resolves exactly one winner; the loser's `pgx.ErrNoRows` path re-reads and returns the current status (service.go:889-905). Re-confirming an already-confirmed action is a no-op that does **not** re-fire the discover recorder (service.go:882-884; `TestConfirmPendingActionTransitionsToConfirmed`). But if the discover write fails after the DB transition, the action stays `confirmed` and the API returns an error describing the durable write failure (service.go:908-912) — the state machine prioritizes not double-applying user intent.
7. **Memory is best-effort and failure-silent.** Session-state read/upsert/compaction errors and `GetMemoryContext` errors are all swallowed (logged when a logger is present) so a memory outage never breaks chat (service.go:345-350, 596-602, 638-643, 650-654). The compaction trigger passes `meaningfulChange = handoff != nil || len(titleDecisionIDs) > 0 || len(confirmActions) > 0` (service.go:646), which makes `ShouldCompactSession` return true immediately for any handoff/card/action turn (memory/session_state.go:71-73) — compaction is eager on meaningful turns, not purely budget-driven. The prompt-budget heuristic (`0.7·turn ratio + 0.3·summary ratio`, service.go:699-716) is a rough proxy, deliberately simple.
8. **Assistant messages are stored as parts JSON, user messages as raw text.** The completed event's `Data` (parts) is JSON-marshalled into `messages.content` (service.go:409-430); `ListMessages` sniffs for a leading `{` to re-parse parts and rebuilds plain text from text parts (service.go:198-205, 432-452). This dual representation is the wire format for the app's typed chat shell (message parts like `title_cards`/`confirm_action` render as cards and buttons).
9. **The pending-action pipeline is plumbed end-to-end but nothing in production creates actions yet.** `CreatePendingAction` / `CreatePendingActionPart` (service.go:782-800) have no callers outside tests, and `confirm_action` parts can only enter the stream through them. The full stack is live and tested (DB table + migration 00006, SSE part type, confirm/cancel routes cmd/api.go:221-222, discover `RecordAction` integration, session-state `PendingConfirmActions`), but the agent tool layer doesn't emit confirmations today — it's ready for a future write-path tool. Related dead code: `NewServiceWithRegistry` (service.go:65-71), `MarkCompleted` (service.go:1157-1159), registry `isTerminal` (service.go:1177-1183).
10. **Handoff validation is strict about surface, loose about content.** `source_surface` must be one of `""`, `discover`, `title`, `library` or the message is rejected with 400 before any persistence (service.go:1016-1021; `TestSendMessageRejectsInvalidHandoffSourceSurface`). A handoff whose fields all trim to empty is treated as absent (service.go:1023-1029). The handoff is both injected into the agent prompt as raw JSON (service.go:351-356) and distilled into `SessionHandoff{Source, Target, Notes}` for session state (service.go:677-686) — two different projections of the same object.
11. **SSE is minimal and write-failure-aware.** Frames are `event:` + single-line `data:` + blank line, flushed per event, no event IDs or retry (handler.go:214-227). Once headers are sent the status is fixed at 200; any stream error is delivered as a `run.error` event (handler.go:103-109), and a failing client write is logged ("chat SSE write failed") and propagated so the stream unwinds (handler.go:93-108; `TestStreamRunEventsLogsWriteFailures`). Note `message.delta` events carry **text only** — tool-call progress is deliberately not forwarded; chat only surfaces tool results implicitly through title cards (service.go:365-375).
12. **`routeParam` has a URL-splitting fallback** (handler.go:192-212) so handlers work in unit tests that construct bare paths without chi's router — production always matches `{runId}`/`{actionId}` via chi (cmd/api.go:219-222).

## 8. Tests

**Files:** `internal/chat/service_test.go` (1183 lines), `internal/chat/handler_test.go` (273 lines).

**Pattern:** everything runs against fakes — `fakeChatStore` (in-memory conversations/messages/titles/provider-IDs/pending actions, recording call args for assertions), `fakeAgentRunner` (replays scripted `agent.Event`s), `fakeSessionMemory` (records upserts/compactions), `fakeDiscoverActionRecorder`, and `failingStreamWriter` for SSE write failures. The service is built as a struct literal, exercising the injected-interface seams.

**What's covered:**
- Send: trims + persists user message, returns `queued` run, creates the primary conversation on first use, rejects blank messages and invalid handoff surfaces (before any persistence), stores handoffs on the run and injects them into the runner context (service_test.go:271-374).
- Streaming: typed event sequence `running → streaming → delta… → completed(parts) → completed(status)`; deltas concatenated into the completed text; tool `TitleRefs` collected, deduped, catalog-hydrated (catalog wins, agent fills missing provider IDs), agent fallback on catalog miss; assistant message persisted as parts JSON; session state updated and compaction triggered with the prompt as query (service_test.go:545-673, 674-718, 719-777).
- Stop/supersede: stop mid-stream emits `stopped` and no `message.completed`; a second `SendMessage` supersedes the active run; stopped runs skip session-state writes; wrong users cannot stream or stop; stop is idempotent; empty run IDs rejected; emitter errors propagate (service_test.go:778-932, 1133-1183).
- Pending actions: pending→confirmed/canceled transitions, idempotent re-confirm without re-recording, wrong-user/missing-action rejection, chat kinds (`watchlist_add`, `watched_mark`) and discover-native kinds both map, unsupported kinds confirm without recording, recorder failure keeps the DB status and returns an error (service_test.go:933-1132).
- Handler: typed JSON responses and status codes for all six endpoints, SSE body shape (`event:`/`data:` lines, `"status":"running"` etc.), 401 for every unauthenticated route, SSE write-failure logging with structured fields (handler_test.go:39-245).

**Run:** `cd api && go test ./internal/chat/`.

## See also

- [entities.md](./entities.md) — `unified_titles` / `title_provider_ids` catalog that title cards hydrate from
- [schema.md](./schema.md) — `conversations`, `messages`, `chat_pending_actions` tables
- [auth.md](./auth.md) — the JWT user identity chat reads from context
- [cmd.md](./cmd.md) — route wiring (`cmd/api.go:216-222`) and service construction (`cmd/main.go:369-383`)
- [agent.md](./agent.md) — wave 5, **not yet written**: the agent runtime + tool registry that chat delegates to
- [memory.md](./memory.md) — wave 5, **not yet written**: session state, compaction, memory context used by chat
