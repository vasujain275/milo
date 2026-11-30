# Conversation — authenticated, grounded model turns

> `POST /api/v1/conversation/turn` uses an operator-configured chat model to discuss media and suggest titles from a bounded set of SIMKL candidates. It is stateless: each request supplies its own optional context, and the service does not save conversation turns. The integration runner has a deterministic in-process fixture; it is not a production provider mode.

## 1. Overview

The handler authenticates the current Milo session, optionally reads that account's library projection, assembles candidates from SIMKL title search and the shared Trending snapshot, and sends one bounded prompt to the configured model. The model can return prose and candidate keys; Milo resolves every recommendation card from the server-side candidate map. With library consent, a watched explicit-search result may remain as discussion context, marked `discussion_only: true`; its key is excluded from card resolution regardless of the model's phrasing. It cannot create an executable action, arbitrary URL, title identity, or provider call ([`conversation.go:23-45`](../internal/auth/conversation.go:23), [`conversation.go:49-73`](../internal/auth/conversation.go:49), [`conversation.go:108-171`](../internal/auth/conversation.go:108), [`service.go:115-165`](../internal/conversation/service.go:115), [`service.go:234-260`](../internal/conversation/service.go:234)).

Conversation history is not stored by this slice. Clients may include up to four user/assistant messages only when `context_consent` is true. `library_consent` independently allows use of the authenticated account's library: the model receives only bounded completed/currently-watching counts by media type. With consent, discovery-derived candidates exclude exact typed titles marked completed or watching. Watched explicit `title_query` results may be included as factual discussion context with `discussion_only: true`, but are never eligible for recommendation cards, even if the user's wording or model output asks for them. Clear new/unwatched-title wording also removes those watched search results from model context. Other statuses, such as `plantowatch`, are not treated as watched. Without that consent, the handler does not load the account's library projection ([`service.go:49-56`](../internal/conversation/service.go:49), [`service.go:115-130`](../internal/conversation/service.go:115), [`service.go:170-204`](../internal/conversation/service.go:170), [`conversation.go:49-73`](../internal/auth/conversation.go:49), [`conversation.go:112-153`](../internal/auth/conversation.go:112), [`conversation.go:220-237`](../internal/auth/conversation.go:220)).

## 2. Files

| File | Lines | Purpose |
|------|------:|---------|
| [`api/internal/auth/conversation.go`](../internal/auth/conversation.go) | 248 | Authenticated HTTP handler, optional SIMKL search, candidate assembly, status mapping, URL validation. |
| [`api/internal/conversation/service.go`](../internal/conversation/service.go) | 343 | Request bounds, consent checks, account rate/concurrency limits, prompt construction, cancellation, and server-side model-output resolution. |
| [`api/internal/conversation/service_test.go`](../internal/conversation/service_test.go) | 151 | Service request bounds, consent separation, cancellation, candidate-key resolution, fallback, and limiter tests. |
| [`api/internal/conversation/model/client.go`](../internal/conversation/model/client.go) | 201 | Disabled/OpenAI/compatible provider configuration and bounded chat-completions transport. |
| [`api/internal/conversation/model/client_test.go`](../internal/conversation/model/client_test.go) | 245 | Provider configuration and local TLS transport contract tests. |
| [`api/internal/auth/conversation_integration_test.go`](../internal/auth/conversation_integration_test.go) | 146 | PostgreSQL-backed route coverage for watched-title discussion-only handling, paraphrase card exclusion, and new-title exclusion. |
| [`api/internal/auth/config.go`](../internal/auth/config.go) | 86 | Conversation environment fields and startup validation. |
| [`api/internal/auth/handler.go`](../internal/auth/handler.go) | 995 | Creates the model client and conversation service during handler startup. |
| [`api/cmd/api.go`](../cmd/api.go) | 96 | Registers the conversation route inside the authenticated API group. |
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
    {"id":"12345","type":"show","title":"Example Show","year":2024,"poster":null,"url":"https://simkl.com/tv/12345/example-show","reason":"It matches your request for optimistic science fiction."}
  ]
}
```

Recommendation fields are resolved from the server's verified candidate, not copied from model text. The response can contain zero to three cards. Candidates marked `discussion_only` are omitted from the allowed-key map, so they cannot become cards even if the model returns their key. If the model output is not the expected JSON shape, the service returns its bounded text as `reply` and no cards ([`service.go:115-130`](../internal/conversation/service.go:115), [`service.go:242-270`](../internal/conversation/service.go:242)).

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

The handler maps model-disabled and provider/feed failures to bounded generic responses and does not expose provider error bodies ([`conversation.go:72-109`](../internal/auth/conversation.go:72), [`conversation.go:124-190`](../internal/auth/conversation.go:124), [`service.go:152-165`](../internal/conversation/service.go:152)).

## 4. Key flow

1. Decode at most 16 KiB, validate the request and optional catalog search fields, authenticate the session, and bind library reads to the resolved SIMKL account ([`conversation.go:23-50`](../internal/auth/conversation.go:23)).
2. If `library_consent=true`, read only that account's current projection and count completed/currently-watching items by type. Commit the account transaction before any SIMKL or model request ([`conversation.go:51-73`](../internal/auth/conversation.go:51)).
3. Enforce at most one active turn and five starts per minute for that account. Cancel phrases are handled locally without contacting the model ([`service.go:270-306`](../internal/conversation/service.go:270), [`conversation.go:76-103`](../internal/auth/conversation.go:76)).
4. Candidate sources are optional SIMKL catalog search (five results, five-minute process-local cache) and the shared Discovery-derived recommendation set. The handler caps and deduplicates to twelve candidates. With library consent, discovery candidates omit exact typed completed/watching items. Watched explicit search candidates can remain for discussion marked `discussion_only`, unless fixed new/unwatched wording removes them entirely ([`conversation.go:108-153`](../internal/auth/conversation.go:108), [`conversation.go:220-237`](../internal/auth/conversation.go:220)).
5. The service applies exclusions, creates opaque `c1`…candidate keys, adds consented context and the prompt, calls one model, and resolves only allowed keys to server-owned metadata. Discussion-only candidates are present in the prompt but excluded from the allowed map ([`service.go:115-165`](../internal/conversation/service.go:115), [`service.go:242-270`](../internal/conversation/service.go:242)).

## 5. Model configuration and data boundary

Conversation is disabled by default. Set `CONVERSATION_PROVIDER=disabled`, `openai`, or `compatible`. OpenAI mode requires `CONVERSATION_API_KEY` and `CONVERSATION_MODEL` and uses the fixed `https://api.openai.com/v1/chat/completions` endpoint. Compatible mode also requires `CONVERSATION_ENDPOINT`, an HTTPS chat-completions URL without user info, query, or fragment. Supplying model settings while disabled is a startup error ([`main.go:77-83`](../cmd/main.go:77), [`client.go:34-69`](../internal/conversation/model/client.go:34), [`client.go:89-107`](../internal/conversation/model/client.go:89)).

The model receives the user's text, up to four explicitly consented user/assistant context messages, bounded SIMKL candidate metadata (opaque key, type, title and year, with `discussion_only: true` on watched discussion-only candidates), spoiler preference, and—only with `library_consent`—counts per media category capped at 100 each. The prompt marks user text and title metadata as untrusted, asks for spoiler-safe discussion by default, and permits recommendations only by supplied opaque keys without the discussion-only marker. SIMKL IDs, posters, page URLs, access tokens, and model-provider credentials are not inserted into model messages; provider credentials are sent only as server-side bearer authentication ([`service.go:130-168`](../internal/conversation/service.go:130), [`service.go:80-89`](../internal/conversation/service.go:80), [`client.go:119-141`](../internal/conversation/model/client.go:119)).

The adapter sends a non-streaming JSON chat-completions request with a 512-token completion cap; it accepts only one `finish_reason=stop` choice with text and no tool calls. It caps messages at 12, serialized request at 16 KiB, response at 64 KiB, and returned content at 8 KiB. The client has a 20-second timeout and rejects redirects ([`client.go:17-25`](../internal/conversation/model/client.go:17), [`client.go:109-117`](../internal/conversation/model/client.go:109), [`client.go:119-200`](../internal/conversation/model/client.go:119)).

Milo does not persist turn text or model replies in this slice. The operator-selected provider receives request content described above; retention and handling after delivery are governed by that provider's terms and configuration, not by Milo. This slice has no mutation tools or action endpoint; a recommendation card is display data only ([`service.go:144-165`](../internal/conversation/service.go:144), [`client.go:126-141`](../internal/conversation/model/client.go:126)).

## 6. Limits and design decisions

- User text: 2,000 bytes; context: at most four user/assistant messages and 4,000 aggregate bytes; exclusions: 24; candidates: 12; reply: 2,000 bytes; up to three recommendation cards with reasons capped at 240 bytes ([`service.go:16-25`](../internal/conversation/service.go:16), [`service.go:170-204`](../internal/conversation/service.go:170)).
- One in-flight turn per account and at most five starts per rolling minute; account limiter state is process-local and bounded to 4,096 entries, with idle entries eligible for cleanup ([`service.go:74-85`](../internal/conversation/service.go:74), [`service.go:270-300`](../internal/conversation/service.go:270)).
- The handler bounds a turn with a 25-second request context; the provider client itself has a 20-second timeout ([`conversation.go:147-149`](../internal/auth/conversation.go:147), [`client.go:17-20`](../internal/conversation/model/client.go:17)).
- The prompt is a safety boundary, not a proof that generated prose is factually correct. Candidate identities and card metadata remain server-resolved; prose can still be mistaken or unsupported.
- No chat history or taste profile is stored by this slice. Persistent conversation threads are outside this API's behavior and require their own retention/deletion contract.

## 7. Function reference

### `api/internal/auth/conversation.go`

| Function | Signature | What it does | Errors / status | Called by |
|----------|-----------|--------------|-----------------|-----------|
| `(*Handler).ConversationTurn` | `(w http.ResponseWriter, r *http.Request)` | Authenticates, optionally reads account data, gathers bounded SIMKL candidates, executes a model turn, and writes the typed response. | 400 invalid request, existing 401 auth errors, 409 busy, 429 rate limit/provider, 503 disabled/unavailable, 500 unexpected state. | `api/cmd/api.go:71` |
| `writeError` | `(w http.ResponseWriter, status int, code string)` | Writes the standard generic `{error}` envelope for invalid requests, busy/rate limits, and unavailable local dependencies. | Supplied HTTP status. | `ConversationTurn` |
| `writeConversationState` | `(w http.ResponseWriter, status int, body conversation.Response)` | Ensures recommendations serialize as an empty array. | Supplied HTTP status. | `ConversationTurn`, `writeConversationProviderError` |
| `(*Handler).writeConversationProviderError` | `(w http.ResponseWriter, err error)` | Maps catalog rate limits to 429 and other provider errors to 503 without exposing details. | HTTP 429 or 503. | `ConversationTurn` |
| `safeConversationPoster`, `safeConversationURL` | `(*string) *string` | Keeps only validated SIMKL poster/title URLs for response cards. | Invalid values become nil. | `ConversationTurn` |
| `libraryContainsWatched` | `([]libraryItem, mediaType, id string) bool` | Checks exact typed identity in an already account-scoped projection for completed/currently-watching status. | None. | `ConversationTurn` |
| `requestsNewTitle` | `(text string) bool` | Applies a fixed phrase list to decide whether explicit search matches should also exclude completed/currently-watching titles. | None. | `ConversationTurn` |
| `isConversationCancel` | `(text string) bool` | Recognizes the fixed local cancel phrases. | None. | `ConversationTurn` |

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

## 8. Tests

Service coverage in `service_test.go` includes `TestRunMapsOnlySuppliedCandidateKeys`, `TestRunKeepsContextAndLibraryConsentIndependent`, `TestRunCancelDoesNotCallModelAndMalformedContentFallsBackToText`, `TestRunMapsUnavailableWithoutProviderDetails`, `TestBeginTurnIsPerAccountBounded`, and `TestValidateRequestBoundsAndTypes`. Adapter tests in `model/client_test.go` are `TestConfigValidate`, `TestNewProviderEndpointsAndDisabled`, `TestCompleteHostedAndCompatibleFixtures`, `TestCompleteFailuresAndBounds`, and `TestCompleteRedirectAndCancellation`; hosted and compatible profiles use local TLS servers, not live model services. PostgreSQL integration coverage is `TestConversationPostgresWatchedDiscussionAndNewTitleExclusion`, which checks that watched explicit-search context is marked discussion-only, cannot become a card on a direct or paraphrased request, and is omitted for clear new-title requests. The integration runner's deterministic in-process adapter is enabled only by `MILO_TEST_CONVERSATION_FIXTURE=1`; it is not a production provider mode. These tests verify request handling and data boundaries, not answer quality, factual accuracy, live SIMKL/model availability, or provider retention behavior.
