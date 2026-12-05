# Conversation — saved, authenticated, grounded model threads

> `POST /api/v1/conversation/turn` remains a stateless compatibility route. The Android conversation surface uses authenticated owner-scoped thread routes, saving bounded turn text and completed replies/cards in PostgreSQL so a member can resume or delete their own conversations. Recommendation ordering is controlled independently by `RECOMMENDATION_RANKER_ENABLED` (default false); the off path retains original candidate assembly. The integration runner has a deterministic local fixture; it is not a production provider mode.

## 1. Overview

The handler authenticates the current Milo session, optionally reads that account's library projection, assembles candidates from SIMKL title search and the shared Trending snapshot, and sends one bounded prompt to the configured model. With the default-off `RECOMMENDATION_RANKER_ENABLED`, discovery candidates retain their original assembled order; when enabled, they use the same pure ranker as GET recommendations. In ranker mode, server-owned action offers retain priority over ranked discovery candidates. The model can return prose, recommendation keys, and—on saved-thread turns only—a key for a server-offered action proposal. Milo resolves cards and proposals from server-owned candidate data. Card reasons are attached by the server from candidate source or ranking evidence. The candidate reason is excluded from model JSON, and any model-authored reason is ignored. A proposal is only an expiring preview; separate confirmation is required before Milo dispatches it to an existing durable Watchlist or watched-episode operation ([`conversation.go:23-45`](../internal/auth/conversation.go:23), [`conversation.go:108-171`](../internal/auth/conversation.go:108), [`conversation.go:207-210`](../internal/auth/conversation.go:207), [`conversation.go:220-237`](../internal/auth/conversation.go:220), [`conversation.go:293-314`](../internal/auth/conversation.go:293), [`config.go:26`](../internal/auth/config.go:26), [`service.go:35-45`](../internal/conversation/service.go:35), [`service.go:279-295`](../internal/conversation/service.go:279), [`ranking.go:6-52`](../internal/auth/ranking.go:6), [`conversation_threads.go:548-591`](../internal/auth/conversation_threads.go:548), [`conversation_proposals.go:18-48`](../internal/auth/conversation_proposals.go:18)).

For the stateless compatibility route, callers may include up to four user/assistant messages only when `context_consent` is true. Saved threads store request text and completed answers in PostgreSQL; only the latest two completed user/assistant pairs are added server-side when a saved turn opts into `context_consent`. `library_consent` independently allows use of the authenticated account's library: the model receives only bounded completed/currently-watching counts by media type. That same consent gates ranker counts and filtering of watched candidates. Without consent, the handler does not load the account projection for chat, and no ranking mode may imply personal library evidence. With consent, discovery-derived candidates exclude exact typed titles marked completed or watching. Watched explicit `title_query` results may be included as factual discussion context with `discussion_only: true`, but are never eligible for recommendation cards, even if the user's wording or model output asks for them. Clear new/unwatched-title wording also removes those watched search results from model context. Other statuses, such as `plantowatch`, are not treated as watched. The library transaction commits before Discovery and model work; saved-thread turn state is likewise claimed/committed before `runConversation`, and the terminal result is written in a later guarded transaction after provider work ([`service.go:49-56`](../internal/conversation/service.go:49), [`service.go:115-130`](../internal/conversation/service.go:115), [`service.go:170-204`](../internal/conversation/service.go:170), [`conversation.go:49-73`](../internal/auth/conversation.go:49), [`conversation.go:112-153`](../internal/auth/conversation.go:112), [`conversation.go:220-237`](../internal/auth/conversation.go:220), [`conversation.go:293-314`](../internal/auth/conversation.go:293), [`conversation_threads.go:450-508`](../internal/auth/conversation_threads.go:450), [`conversation_threads.go:548-591`](../internal/auth/conversation_threads.go:548)).

## 2. Files

| File | Lines | Purpose |
|------|------:|---------|
| [`api/internal/auth/conversation.go`](../internal/auth/conversation.go) | 477 | Stateless turn handler, optional SIMKL search, bounded candidates and exact action-intent matching. |
| [`api/internal/auth/ranking.go`](../internal/auth/ranking.go) | 204 | Shared pure candidate ranker; score and evidence remain internal, while server-derived reasons are carried to response mapping. |
| [`api/internal/auth/conversation_action_test.go`](../internal/auth/conversation_action_test.go) | 42 | Exact compact and spelled-out episode action phrase parsing, punctuation, context intents and rejected near-matches. |
| [`api/internal/auth/conversation_threads.go`](../internal/auth/conversation_threads.go) | 656 | Owner-scoped thread lifecycle, turn persistence, idempotency, cancellation, proposal persistence, lease reclaim, expiry cleanup. |
| [`api/internal/auth/conversation_proposals.go`](../internal/auth/conversation_proposals.go) | 432 | Session/thread-scoped proposal retrieval, atomic operation reservation and confirmation claim, existing-operation dispatch, verify/retry and cancellation. |
| [`api/internal/conversation/service.go`](../internal/conversation/service.go) | 370 | Request bounds, consent checks, account rate/concurrency limits, prompt construction, cancellation, and server-side model-output resolution. |
| [`api/internal/conversation/service_test.go`](../internal/conversation/service_test.go) | 151 | Service request bounds, consent separation, cancellation, candidate-key resolution, fallback, and limiter tests. |
| [`api/internal/conversation/model/client.go`](../internal/conversation/model/client.go) | 201 | Disabled/OpenAI/compatible provider configuration and bounded chat-completions transport. |
| [`api/internal/conversation/model/client_test.go`](../internal/conversation/model/client_test.go) | 245 | Provider configuration and local TLS transport contract tests. |
| [`api/internal/auth/conversation_integration_test.go`](../internal/auth/conversation_integration_test.go) | 234 | PostgreSQL-backed route coverage for watched-title discussion-only handling, paraphrase card exclusion, and new-title exclusion. |
| [`api/internal/auth/conversation_threads_integration_test.go`](../internal/auth/conversation_threads_integration_test.go) | 407 | PostgreSQL-backed saved-thread ownership, replay, cancellation, deletion, request-size, proposal lifecycle, persisted Next Up target loading, unique context-episode targeting, and crash-gap recovery coverage. |
| [`api/internal/auth/config.go`](../internal/auth/config.go) | 86 | Conversation environment fields and startup validation. |
| [`api/internal/auth/handler.go`](../internal/auth/handler.go) | 1004 | Creates the model client and conversation service during handler startup. |
| [`api/cmd/api.go`](../cmd/api.go) | 113 | Registers stateless, thread and proposal routes inside the authenticated API group. |
| [`api/internal/adapters/postgres/migrations/00010_conversation_proposals.sql`](../internal/adapters/postgres/migrations/00010_conversation_proposals.sql) | 33 | Stores exact, expiring proposals and links claimed actions to existing durable operation IDs. |
| [`api/cmd/main.go`](../cmd/main.go) | 172 | Loads conversation provider settings from the process environment. |

## 3. Request and response

The endpoint is `POST /api/v1/conversation/turn` and requires the normal authenticated Milo session. The JSON request is:

```json
{
  "text": "Give me three short science-fiction shows like this, without spoilers.",
  "context": [{"role": "user", "content": "I want something optimistic."}],
  "context_consent": true,
  "library_consent": false,
  "spoilers_allowed": false,
  "exclude": [{"type": "show", "id": "12345"}],
  "title_query": "The Expanse",
  "title_type": "show"
}
```

`text` is required. `context` accepts only `user` or `assistant` roles. `context_consent` and `library_consent` default to false and are independent. `spoilers_allowed` defaults false. `exclude` contains typed SIMKL IDs. `title_query` and `title_type` are an optional catalog search input; when a query is present it must be 2–120 bytes, and the optional type must be `all`, `movie`, `show`, or `anime` (omitted type means `all`). A type without a query is invalid ([`conversation.go:17-45`](../internal/auth/conversation.go:17), [`service.go:49-56`](../internal/conversation/service.go:49), [`service.go:170-204`](../internal/conversation/service.go:170)). The complete HTTP body is limited to 16 KiB ([`conversation.go:15-27`](../internal/auth/conversation.go:15)).

Successful and canceled turns return:

```json
{
  "state": "completed",
  "reply": "Here are a few options from the available SIMKL titles…",
  "recommendations": [
    {"id":"12345","type":"show","title":"Example Show","year":2024,"poster":null,"url":"https://simkl.com/tv/12345/example-show","reason":"A SIMKL search result for your request."}
  ]
}
```

Recommendation identity and card reason are resolved from server-owned candidate data, not copied from model text. SIMKL search candidates receive a source explanation; discovery candidates use the shared ranker's available evidence or a generic available-results explanation. The response can contain zero to three cards. Candidates marked `discussion_only` are omitted from the allowed-key map, so they cannot become cards even if the model returns their key. If the model output is not the expected JSON shape, the service returns its bounded text as `reply` and no cards ([`service.go:35-45`](../internal/conversation/service.go:35), [`service.go:279-300`](../internal/conversation/service.go:279), [`conversation.go:207-210`](../internal/auth/conversation.go:207), [`conversation.go:293-314`](../internal/auth/conversation.go:293)).

| HTTP | State / error | Meaning |
|------|---------------|---------|
| 200 | `completed` | Model returned a usable text result. |
| 200 | `canceled` | Text was one of the supported cancel phrases, or the request context was canceled before/during the provider call. |
| 400 | `{"error":"invalid_conversation_request"}` | Body, query, context, candidate or exclusion failed validation. |
| 401 | Existing session error | No valid authenticated Milo session. |
| 409 | `{"error":"conversation_busy"}` | Another turn for this account is active. |
| 429 | `{"error":"conversation_rate_limited"}` or `unavailable` state | Per-account turn limit returns the error envelope. SIMKL search 429 returns `unavailable` with `Retry-After` when supplied. |
| 500 | `failed` | Unexpected model response state. |
| 503 | `disabled`, `unavailable`, or `{"error":"conversation_unavailable"}` | Model is disabled, SIMKL/model service is unavailable, or required account data could not be read. |


## 4. Saved thread routes

All thread routes require the ordinary authenticated Milo session and resolve ownership from its verified SIMKL account. A caller-supplied UUID is an identifier, not authorization; another account's thread is reported as not found. The client creates a stable thread UUID and sends it to `POST /api/v1/conversation/threads` as `{"thread_id":"<uuid>"}`. Repeating create with that account's existing UUID returns its existing summary. `GET /api/v1/conversation/threads` returns `{threads:[...]}` ordered by recent activity; `GET /api/v1/conversation/threads/{threadID}` returns the thread and turns. `DELETE` on that path hard-deletes the active thread and cascades its turns, returning 204.

Submit a saved turn to `POST /api/v1/conversation/threads/{threadID}/turns` with a client-stable `turn_id` plus the normal turn fields. Its full JSON body is limited to 16 KiB; malformed or oversized bodies return 400 `invalid_conversation_request`. The saved-thread route rejects caller-supplied `context`; earlier messages are assembled server-side only when `context_consent` is true. That consent is per request and defaults off. Up to the two most recent completed user/assistant pairs (four messages) are included. `library_consent` independently controls account-library signals, and `spoilers_allowed` independently controls spoiler preference. The request body is persisted before model I/O, so turn text is retained even if the turn later fails or is canceled. A completed turn stores its reply and resolved recommendation cards; canceled or failed turns have no saved reply/cards.

```json
{
  "turn_id": "0f7a5c9c-f7d2-4db9-9258-6f4daf5b13aa",
  "text": "Give me a short sci-fi show",
  "context_consent": true,
  "library_consent": false,
  "spoilers_allowed": false
}
```

The turn response includes `turn_id`, `state`, `reply`, and `recommendations`, and may include `proposal` when a completed response contains a valid action offer. A fresh run returns the same completed/canceled response shape as the stateless route; a duplicate request with the same UUID and identical serialized request returns the stored terminal result. A UUID reused with a different request returns 409 `conversation_turn_conflict`. While the matching request is pending, replay returns 202 `{turn_id,state:"pending"}`. After a 60-second lease expires, an identical replay may reclaim the run. `POST /api/v1/conversation/threads/{threadID}/turns/{turnID}/cancel` marks a pending turn canceled, cancels a local in-flight call when present, and returns `{turn_id,state}`; a completed turn is not overwritten. Client retries must preserve both UUID and body.

### Saved-turn action proposals

Only a completed saved-thread turn may carry a proposal. With `library_consent=true`, the server may offer an exact action for these direct intents: `Add [the] [movie|show|anime] <title> to [my] Watchlist` (status `plantowatch`); `Mark [the] [movie|show|anime] <title> S<season>E<episode> watched` or `Mark [the] [movie|show|anime] <title> season <season> episode <episode> watched`; or `Mark this episode watched` / `Mark the next episode watched` for the current ready Next Up target. Episode phrases accept a final period, question mark, or exclamation mark. A context episode intent receives a candidate only when the consented library contains exactly one ready watching projection with valid coordinates. That candidate is added before discovery results, so it remains usable when Trending is unavailable. Ambiguous projections and missing consent produce no exact action target. For a direct exact parsed saved-thread action without library consent, the server immediately returns deterministic guidance to enable “Use my SIMKL library”; it does not call SIMKL catalog search or the model, and creates no proposal. Titled episode intents continue to require a matching verified candidate. The model may select only the opaque key offered for that intent; quoted instructions, discussion, and bare “yes” do not create proposals ([`conversation.go:87-90`](../internal/auth/conversation.go:87), [`conversation.go:135-153`](../internal/auth/conversation.go:135), [`conversation.go:205-237`](../internal/auth/conversation.go:205), [`conversation.go:266-286`](../internal/auth/conversation.go:266), [`conversation_action_test.go`](../internal/auth/conversation_action_test.go), [`conversation_threads_integration_test.go`](../internal/auth/conversation_threads_integration_test.go), [`service.go:192`](../internal/conversation/service.go:192), [`service.go:296-301`](../internal/conversation/service.go:296)).

The turn response and `GET /api/v1/conversation/threads/{threadID}` can include a proposal shaped as `{id,state,action,target,expires_at}`. `target` contains the exact media type, SIMKL ID and title plus either the requested Watchlist status/current status or episode numbering/coordinates/title. If the model omits a proposal, the saved-turn handler creates one only when the request passed the exact action parser, library consent is present, and exactly one matching server-owned offer exists; the reply is replaced with deterministic text asking the user to confirm. This prevents a provider's optional JSON field from dropping the confirmation UI while preserving the explicit confirmation step. A pending proposal expires after two minutes. Routes are `GET /api/v1/conversation/threads/{threadID}/proposals/{proposalID}` and `POST` to that path plus `/confirm`, `/cancel`, `/verify`, or `/retry`. Each route checks the authenticated account, thread and session hash; another owner or session receives not found. In one transaction, confirmation reserves the exact durable Watchlist/episode operation row and changes the proposal from pending to claimed. The first confirmer that reserved the row performs the provider submission. If the process stops after commit or another request replays confirmation, the existing operation is verified and never submitted a second time. The client cannot replace the target. Cancel only changes a pending proposal; the proposal states are pending, claimed, confirmed, canceled, and expired ([`conversation.go:238-266`](../internal/auth/conversation.go:238), [`conversation_proposals.go:18-53`](../internal/auth/conversation_proposals.go:18), [`conversation_proposals.go:95-142`](../internal/auth/conversation_proposals.go:95), [`conversation_proposals.go:188-270`](../internal/auth/conversation_proposals.go:188), [`conversation_proposals.go:321-388`](../internal/auth/conversation_proposals.go:321), [`00010_conversation_proposals.sql:5-23`](../internal/adapters/postgres/migrations/00010_conversation_proposals.sql:5)).

Action routes return the existing operation response nested as `{proposal,outcome}` and preserve its HTTP status and proof/retry fields. Repeating confirm for a claimed or confirmed proposal verifies its existing operation; it never submits a second write. Verify and retry are available only after claim; retry additionally requires the saved operation outcome to say `can_retry: true`. These routes preserve the underlying Watchlist and episode proof rules, including exact readback before retry; see [watchlist.md](watchlist.md) and [episodes.md](episodes.md) ([`conversation_proposals.go:175-186`](../internal/auth/conversation_proposals.go:175), [`conversation_proposals.go:188-318`](../internal/auth/conversation_proposals.go:188), [`conversation_proposals.go:389-432`](../internal/auth/conversation_proposals.go:389)).

Threads expire after 30 days without activity; access performs bounded cleanup of up to 100 expired threads for that account. Each account can hold up to 50 threads, and each thread accepts up to 100 distinct turns. Limits return 409 `conversation_thread_limit` or `conversation_turn_limit`. Delete and expiry cascade to turns. Member revocation and local admin recovery also delete the affected accounts' conversation threads. The database run token, thread generation, and current session/account checks prevent a late provider result from recreating or updating a deleted, revoked, or superseded thread ([`conversation_threads.go:21-24`](../internal/auth/conversation_threads.go:21), [`conversation_threads.go:86-93`](../internal/auth/conversation_threads.go:86), [`conversation_threads.go:324-545`](../internal/auth/conversation_threads.go:324), [`members.go:204-252`](../internal/auth/members.go:204), [`handler.go:574-618`](../internal/auth/handler.go:574), [`00009_conversation_threads.sql:6-41`](../internal/adapters/postgres/migrations/00009_conversation_threads.sql:6)).

## 5. Key flow

1. Decode at most 16 KiB, validate the request and optional catalog search fields, authenticate the session, and bind library reads to the resolved SIMKL account ([`conversation.go:23-50`](../internal/auth/conversation.go:23)).
2. If `library_consent=true`, read only that account's current projection and count completed/currently-watching items by type. Commit the account transaction before any SIMKL or model request ([`conversation.go:51-73`](../internal/auth/conversation.go:51)).
3. Enforce at most one active turn and five starts per minute for that account. Cancel phrases are handled locally without contacting the model ([`service.go:270-306`](../internal/conversation/service.go:270), [`conversation.go:76-103`](../internal/auth/conversation.go:76)).
4. Candidate sources are optional SIMKL catalog search (five results, five-minute process-local cache) and the shared Discovery-derived recommendation set. The handler caps and deduplicates to twelve candidates. With library consent, discovery candidates omit exact typed completed/watching items. Watched explicit search candidates can remain for discussion marked `discussion_only`, unless fixed new/unwatched wording removes them entirely ([`conversation.go:108-153`](../internal/auth/conversation.go:108), [`conversation.go:220-237`](../internal/auth/conversation.go:220)).
5. The service applies exclusions, creates opaque `c1`…candidate keys, adds consented context and the prompt, calls one model, and resolves only allowed keys to server-owned metadata. Discussion-only candidates are present in the prompt but excluded from the allowed map ([`service.go:115-165`](../internal/conversation/service.go:115), [`service.go:242-270`](../internal/conversation/service.go:242)).

## 6. Model configuration and data boundary

Conversation is disabled by default. Set `CONVERSATION_PROVIDER=disabled`, `openai`, or `compatible`. OpenAI mode requires `CONVERSATION_API_KEY` and `CONVERSATION_MODEL` and uses the fixed `https://api.openai.com/v1/chat/completions` endpoint. Compatible mode also requires `CONVERSATION_ENDPOINT`, an HTTPS chat-completions URL without user info, query, or fragment. Supplying model settings while disabled is a startup error ([`main.go:77-83`](../cmd/main.go:77), [`client.go:34-69`](../internal/conversation/model/client.go:34), [`client.go:89-107`](../internal/conversation/model/client.go:89)).

The model receives the user's text, up to four explicitly consented user/assistant context messages, bounded SIMKL candidate metadata (opaque key, type, title and year, with `discussion_only: true` on watched discussion-only candidates), spoiler preference, and—only with `library_consent`—counts per media category capped at 100 each. Candidate reasons, SIMKL IDs, posters, and page URLs are excluded from model messages. The prompt marks user text and title metadata as untrusted, asks for spoiler-safe discussion by default, and permits recommendations only by supplied opaque keys without the discussion-only marker. It asks the model to leave the reason blank because the server supplies the displayed reason after mapping the selected key. An action offer is also represented by a server-generated candidate key; the model is told to select it only for a direct request and never to treat bare “yes” as an action. Provider credentials are sent only as server-side bearer authentication ([`service.go:130-168`](../internal/conversation/service.go:130), [`service.go:193`](../internal/conversation/service.go:193), [`service.go:35-45`](../internal/conversation/service.go:35), [`service.go:80-89`](../internal/conversation/service.go:80), [`client.go:119-141`](../internal/conversation/model/client.go:119)).

The adapter sends a non-streaming JSON chat-completions request with a 512-token completion cap; it accepts only one `finish_reason=stop` choice with text and no tool calls. It caps messages at 12, serialized request at 16 KiB, response at 64 KiB, and returned content at 8 KiB. The client has a 20-second timeout and rejects redirects ([`client.go:17-25`](../internal/conversation/model/client.go:17), [`client.go:109-117`](../internal/conversation/model/client.go:109), [`client.go:119-200`](../internal/conversation/model/client.go:119)).

Saved thread text, completed replies, resolved cards and action proposals are stored in the instance PostgreSQL database. A thread delete or expiry removes its active rows, and member revocation/admin recovery removes affected active rows. A claimed proposal references a separate durable Watchlist/episode operation; deleting a thread does not undo or delete that operation. This is separate from database backups: an older backup can still contain content deleted from the live database until that backup expires or is securely removed. It is also separate from external processing: the configured model provider receives the current user text, any consented prior messages, candidate metadata and optional coarse library counts. Milo cannot recall or delete data already sent to that provider; its retention is governed by the operator's provider and account configuration. If voice is used, audio first goes to the separately configured speech provider for transcription; the resulting visible transcript is then the saved user turn and can be sent to the model. Local deletion does not change either external provider's retention. No prompt/reply content is intentionally included in app/API telemetry. An action proposal does not write until separately confirmed; after confirmation, its result follows the existing operation proof and recovery behavior ([`conversation_threads.go:324-545`](../internal/auth/conversation_threads.go:324), [`00009_conversation_threads.sql:6-41`](../internal/adapters/postgres/migrations/00009_conversation_threads.sql:6), [`00010_conversation_proposals.sql:5-23`](../internal/adapters/postgres/migrations/00010_conversation_proposals.sql:5), [`speech.md`](speech.md)).

## 7. Limits and design decisions

- User text: 2,000 bytes; context: at most four user/assistant messages and 4,000 aggregate bytes; exclusions: 24; candidates: 12; reply: 2,000 bytes; up to three recommendation cards with reasons capped at 240 bytes ([`service.go:16-25`](../internal/conversation/service.go:16), [`service.go:170-204`](../internal/conversation/service.go:170)).
- One in-flight turn per account and at most five starts per rolling minute; account limiter state is process-local and bounded to 4,096 entries, with idle entries eligible for cleanup ([`service.go:74-85`](../internal/conversation/service.go:74), [`service.go:270-300`](../internal/conversation/service.go:270)).
- The stateless handler bounds a turn with a 25-second request context; saved thread runs also use a 25-second request context and a 60-second persisted lease. The provider client itself has a 20-second timeout ([`conversation.go:147-149`](../internal/auth/conversation.go:147), [`conversation_threads.go:21-24`](../internal/auth/conversation_threads.go:21), [`client.go:17-20`](../internal/conversation/model/client.go:17)).
- The prompt is a safety boundary, not a proof that generated reply prose is factually correct. Candidate identity and card reasons remain server-resolved; spoiler-safe discussion remains prompt-guided.
- Persistent thread history is distinct from a long-term taste profile: the API stores each thread's turn text, terminal reply, resolved cards and optional exact proposal, and reads recent completed turns for model context only after per-turn consent. It does not build a cross-thread taste memory.

## 8. Function reference

### `api/internal/auth/conversation.go`

| Function | Signature | What it does | Errors / status | Called by |
|----------|-----------|--------------|-----------------|-----------|
| `(*Handler).ConversationTurn` | `(w http.ResponseWriter, r *http.Request)` | Authenticates, optionally reads account data, gathers bounded SIMKL candidates, executes a model turn, and writes the typed response. | 400 invalid request, existing 401 auth errors, 409 busy, 429 rate limit/provider, 503 disabled/unavailable, 500 unexpected state. | `api/cmd/api.go:71` |
| `writeError` | `(w http.ResponseWriter, status int, code string)` | Writes the standard generic `{error}` envelope for invalid requests, busy/rate limits, and unavailable local dependencies. | Supplied HTTP status. | `ConversationTurn` |
| `writeConversationState` | `(w http.ResponseWriter, status int, body conversation.Response)` | Ensures recommendations serialize as an empty array. | Supplied HTTP status. | `ConversationTurn`, `ConversationThreadTurn` |
| `safeConversationPoster`, `safeConversationURL` | `(*string) *string` | Keeps only validated SIMKL poster/title URLs for response cards. | Invalid values become nil. | `ConversationTurn` |
| `libraryContainsWatched` | `([]libraryItem, mediaType, id string) bool` | Checks exact typed identity in an already account-scoped projection for completed/currently-watching status. | None. | `ConversationTurn` |
| `requestsNewTitle` | `(text string) bool` | Applies a fixed phrase list to decide whether explicit search matches should also exclude completed/currently-watching titles. | None. | `ConversationTurn` |
| `isConversationCancel` | `(text string) bool` | Recognizes the fixed local cancel phrases. | None. | `ConversationTurn` |

### `api/internal/auth/conversation_threads.go`

| Function | Signature | What it does | Errors / status | Called by |
|----------|-----------|--------------|-----------------|-----------|
| `(*Handler).CreateConversationThread` | `(w http.ResponseWriter, r *http.Request)` | Creates an owner-scoped thread or idempotently returns the same account's existing UUID. | 400 invalid ID/body, 401 session, 404 other-owner ID, 409 account cap, 503 storage. | `api/cmd/api.go:73` |
| `(*Handler).ListConversationThreads` | `(w http.ResponseWriter, r *http.Request)` | Deletes up to 100 expired rows for the account, then returns at most 50 summaries ordered by recent activity. | Existing auth errors, 503 storage. | `api/cmd/api.go:74` |
| `(*Handler).GetConversationThread` | `(w http.ResponseWriter, r *http.Request)` | Returns one live owned thread and its saved turns. | 404 missing, expired, or other-owner thread; 503 storage. | `api/cmd/api.go:76` |
| `(*Handler).DeleteConversationThread` | `(w http.ResponseWriter, r *http.Request)` | Deletes the account-owned thread (turns cascade) and cancels any matching local run after commit. | 404 missing or other-owner thread; 503 storage; success 204. | `api/cmd/api.go:77` |
| `(*Handler).ConversationThreadTurn` | `(w http.ResponseWriter, r *http.Request)` | Claims an idempotent persisted turn, releases the transaction before model I/O, then stores a guarded terminal result. | 400 invalid request, 401 session, 404 unavailable thread, 409 hash/limit/busy conflict, 202 matching pending replay, 503 storage/model state envelope. | `api/cmd/api.go:85` |
| `(*Handler).CancelConversationThreadTurn` | `(w http.ResponseWriter, r *http.Request)` | Marks a pending turn canceled and cancels its local provider context when present. | 404 missing turn/thread; existing auth errors; 200 state. | `api/cmd/api.go:86` |
| `(*Handler).cleanupConversationThreads` | `(ctx context.Context, tx *sql.Tx, userID int64) error` | Deletes at most 100 expired threads for the account; FK cascade deletes turns. | Database error. | Thread list, create, saved turn. |
| `registerConversationRun`, `unregisterConversationRun`, `cancelConversationRun` | `(key conversationRunKey, cancel context.CancelFunc)` / `(key conversationRunKey)` | Track and cancel only in-process calls; PostgreSQL run token/generation checks remain the durable guard. | None. | Saved turn, cancel, delete. |

### `api/internal/auth/conversation_proposals.go`

| Function | Signature | What it does | Errors / status | Called by |
|----------|-----------|--------------|-----------------|-----------|
| `(*Handler).GetConversationProposal` | `(w http.ResponseWriter, r *http.Request)` | Loads an exact proposal only for its authenticated account, thread, and session; marks an expired pending row expired. | 404 missing/wrong owner/session; 503 storage. | `api/cmd/api.go:79` |
| `(*Handler).ConfirmConversationProposal` | `(w http.ResponseWriter, r *http.Request)` | Atomically reserves the existing operation row and claims a pending proposal; only the first reservation submits, and replays verify. | Existing auth errors; 404 unavailable; 409 conflict/non-actionable; operation status preserved. | `api/cmd/api.go:80` |
| `(*Handler).CancelConversationProposal` | `(w http.ResponseWriter, r *http.Request)` | Transitions only a pending proposal to canceled. | Existing auth errors; 404 unavailable; 200 proposal state. | `api/cmd/api.go:81` |
| `(*Handler).VerifyConversationProposal` | `(w http.ResponseWriter, r *http.Request)` | Runs the existing operation's provider readback for a claimed/confirmed proposal. | Existing auth errors; 409 non-actionable; underlying operation status preserved. | `api/cmd/api.go:82` |
| `(*Handler).RetryConversationProposal` | `(w http.ResponseWriter, r *http.Request)` | Delegates an explicitly retryable claimed/confirmed operation to its guarded retry handler. | Existing auth errors; 409 unless saved outcome allows retry; underlying operation status preserved. | `api/cmd/api.go:83` |
| `reserveConversationProposalOperation` | `(ctx context.Context, tx *sql.Tx, userID int64, p conversationProposalDTO, proposedID string) (uuid.UUID, bool, error)` | Creates or finds the exact account-scoped durable operation inside the claim transaction; reports whether this caller reserved it first. | Invalid target/conflict or database error. | `runConversationProposalAction` |
| `(*Handler).dispatchConversationProposal` | `(r *http.Request, p conversationProposalDTO, action string, reserved bool) (int, []byte)` | Builds the server-owned request and dispatches submit, verify, or retry to the existing operation handler. | Underlying Watchlist/episode operation status. | `runConversationProposalAction` |

### `api/internal/conversation/service.go`

| Function | Signature | What it does | Errors / status | Called by |
|----------|-----------|--------------|-----------------|-----------|
| `New` | `(client model.Client) *Service` | Initializes the client and bounded account limiter map. | None. | `auth.NewHandler` |
| `(*Service).Enabled` | `() bool` | Reports whether a client exists. | None. | Handler setup. |
| `(*Service).Run` | `(ctx context.Context, accountID int64, req Request, candidates []Candidate, librarySignals map[string]int) (Response, error)` | Validates and bounds input, applies exclusions, constructs messages, calls model, and returns a safe state/output. | `ErrInvalidInput` for invalid local data; provider/cancel errors become response states. | `Handler.ConversationTurn` |
| `validateRequest` | `(req Request, candidates []Candidate) error` | Validates text, context consent/roles/bounds, exclusions and typed candidate IDs. | `ErrInvalidInput`. | `Run` |
| `boundedSignals` | `(map[string]int) map[string]int` | Keeps only positive movie/show/anime counts, each capped at 100. | None. | `Run` |
| `buildResponse` | `(content string, allowed map[string]Candidate) Response` | Uses plain text fallback on invalid model JSON and resolves only allowed keys to server-side metadata; discussion-only candidate keys cannot produce cards. | Always returns a completed response for a successful model call. | `Run` |
| `(*Service).BeginTurn` | `(accountID int64) (func(), error)` | Acquires the per-account in-flight/rate-limit slot and returns a release function. | `model.ErrDisabled`, `ErrBusy`, or `ErrRateLimited`. | `Handler.ConversationTurn` |

### `api/internal/conversation/model/client.go`

| Function | Signature | What it does | Errors / status | Called by |
|----------|-----------|--------------|-----------------|-----------|
| `Config.Validate` | `() error` | Validates disabled/OpenAI/compatible provider settings and endpoint restrictions. | Error for missing, inconsistent or unsafe configuration. | `New`, auth startup validation |
| `New` | `(config Config) (Client, error)` | Builds disabled or configured HTTP client; OpenAI endpoint is fixed. | Config validation error. | `auth.NewHandler` |
| `providerHTTPClient` | `(base *http.Client) *http.Client` | Sets 20-second timeout and disables redirects. | None. | `New` and transport tests |
| `(client).Complete` | `(ctx context.Context, messages []Message) (string, error)` | Sends bounded chat-completions request and validates one text-only stop result. | `ErrDisabled`, `ErrUnavailable`, `ErrInvalidResponse`, `ErrTimeout`, context error. | `conversation.Service.Run` |
| `validateMessages` | `(messages []Message) error` | Enforces message count, allowed roles, nonempty text and aggregate size. | Validation error. | `Complete` |

## 9. Tests

Service coverage in `service_test.go` includes `TestRunMapsOnlySuppliedCandidateKeys`, `TestRunKeepsContextAndLibraryConsentIndependent`, `TestRunCancelDoesNotCallModelAndMalformedContentFallsBackToText`, `TestRunMapsUnavailableWithoutProviderDetails`, `TestBeginTurnIsPerAccountBounded`, and `TestValidateRequestBoundsAndTypes`. Adapter tests in `model/client_test.go` are `TestConfigValidate`, `TestNewProviderEndpointsAndDisabled`, `TestCompleteHostedAndCompatibleFixtures`, `TestCompleteFailuresAndBounds`, and `TestCompleteRedirectAndCancellation`; hosted and compatible profiles use local TLS servers, not live model services. PostgreSQL integration coverage includes `TestConversationPostgresWatchedDiscussionAndNewTitleExclusion`, `TestConversationThreadsPostgresScopeReplayCancelAndDelete`, `TestConversationThreadEpisodeProposalLoadsPersistedNextUpPostgres`, and `TestConversationProposalClaimCrashGapRecoversOperationPostgres`. The thread tests cover account isolation, idempotent creation, cancellation, replay, deletion, saved proposal scope/lifecycle, and the crash gap after atomic claim+operation reservation: a replay verifies the reserved operation without another submit. The persisted-Next-Up regression verifies that a consented saved turn can build the exact episode proposal from hidden projection metadata while the public Library DTO omits that metadata. These tests do not cover every cap, expiry, lease-reclaim, recovery, or late-result race. The integration runner's deterministic in-process adapter is enabled only by `MILO_TEST_CONVERSATION_FIXTURE=1`; it is not a production provider mode. These tests verify request handling and data boundaries, not answer quality, factual accuracy, live SIMKL/model availability, or provider retention behavior ([`conversation_threads_integration_test.go:163-202`](../internal/auth/conversation_threads_integration_test.go:163), [`library.go:253-317`](../internal/auth/library.go:253)).
