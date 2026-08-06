# websearch — normalized Tavily web-search client for the agent runtime

> `internal/websearch` is a 144-line HTTP client that turns the Tavily Search API into a single normalized `Result` list for the chat agent's `web_search` tool. It exists so the agent can answer questions about current/uncertain facts that the local catalog (TMDB, AniList, entities, discover feeds) cannot cover.
> Status note: actively used — wired into the agent tool registry at `cmd/main.go:346` and `cmd/main.go:364`; consumed by the `web_search` tool in `internal/agent/read_only_tools.go:243-260`.

## 1. Overview

The Milo API serves a chat agent (see the sibling [agent.md](./agent.md) doc, wave 5) whose read-only tools cover catalog data, feeds, watch history, watchlist, memory, and metadata providers. None of those can answer "what is the latest news about X" or any fact newer than the local catalog — so the agent gets one external tool, `web_search`, backed by Tavily. `internal/websearch` is the thin, deliberately dumb wrapper for that: it takes a plain query, calls Tavily's `/search` endpoint with basic depth, and normalizes whatever comes back into a small `Result` struct (title, URL, snippet, source) that the agent renders into YAML.

The package defines a one-method `Client` interface (`client.go:31-33`) so the agent's tool code depends on the abstraction, not on Tavily — the concrete `TavilyClient` is constructed once at startup (`cmd/main.go:346`) from `TAVILY_API_KEY` and injected into the read-only tool registry (`cmd/main.go:364`). If the key is missing, startup still proceeds with a warning (`cmd/main.go:343-345`) and the tool fails at call time with a clear "not configured" error instead of crashing the API. The same degrade-gracefully pattern is used for the OpenAI chat runner (`cmd/main.go:349-351`), documented in [cmd.md](./cmd.md) §5.

The module is deliberately small: no retries, no caching, no rate limiting, no pagination. Each `Search` call is one HTTP round trip with a 12s timeout. Env var plumbing lives in [cmd.md](./cmd.md) (`TAVILY_API_KEY`, `cmd.md:64`) and [plumbing.md](./plumbing.md).

## 2. Files

| File | Lines | Purpose |
|------|-------|---------|
| `internal/websearch/client.go` | 144 | Everything: `Result`/`SearchRequest` types, `Client` interface, `TavilyClient` + `NewTavilyClient`, the `Search` implementation, and the unexported Tavily wire types |
| `internal/websearch/client_test.go` | 64 | Two tests: happy-path search against `httptest.Server`, and missing-API-key error |

No sqlc/generated code in this module.

## 3. Key flows

### Flow 1: A search is performed (normal path)

Agent decides it needs external facts → `web_search` tool → `TavilyClient.Search` → Tavily API → normalized results.

```
agent tool Execute (read_only_tools.go:243)
  → json.Unmarshal input into webSearchInput (read_only_tools.go:244)
  → trim query; error "query is required" if empty (read_only_tools.go:247-249)
  → clamp limit via clampWebSearchLimit (read_only_tools.go:254, 873-878)
  → deps.WebSearchClient.Search(ctx, SearchRequest{Query, Limit}) (read_only_tools.go:254)
      → validate apiKey (client.go:53-55) and query (client.go:56-59)
      → clamp limit to [5,10] (client.go:60-66)
      → POST {baseURL}/search with JSON body {query, max_results, search_depth:"basic"} (client.go:72-97)
      → Bearer-token auth header (client.go:97)
      → 12s-timeout HTTP client (client.go:46-48)
      → 2xx check (client.go:105-107), decode response (client.go:109-112)
      → normalize: skip empty title/URL, trim fields, Source="tavily", cap at limit (client.go:114-128)
  → marshalToolResultYAML(webSearchOutput{Query, Results}) (read_only_tools.go:258)
```

Request wire shape: `tavilySearchRequest` = `{query, max_results, search_depth}` (`client.go:132-136`). Response wire shape: `tavilySearchResponse` = `{results: [{title, url, content}]}` (`client.go:138-144`). Note the Tavily field `content` is mapped to `Result.Snippet` (`client.go:122`).

Limit handling happens twice, defensively: the tool schema already declares `limit` as integer min 1 max 10 (`read_only_tools.go:241`) and `clampWebSearchLimit` enforces it (`read_only_tools.go:873-878`), then `Search` clamps again (`client.go:60-66`) because the `Client` interface must stay correct for any caller, not just the tool.

### Flow 2: Failure / not-configured paths

- **No API key**: constructor stores the trimmed key (`client.go:44`); `Search` returns `"Tavily API key is not configured"` before any network work (`client.go:53-55`). Startup only warns (`cmd/main.go:343-345`), so the API runs and the tool errors per-call. Test: `client_test.go:59-63`.
- **Empty query**: `"query is required"` (`client.go:56-59`). The tool duplicates this check earlier (`read_only_tools.go:247-249`).
- **Bad base URL**: `url.Parse` failure → `"invalid Tavily endpoint"` (`client.go:72-75`). Only reachable if a test or future code mutates `baseURL`; production always uses the constant (`client.go:14`).
- **Transport error** (timeout, DNS, connection refused): `"Tavily request failed: %w"` (`client.go:99-102`).
- **Non-2xx status** (401 bad key, 429 rate limit, 5xx): `"Tavily returned status %d"` (`client.go:105-107`). The status code is surfaced but the response body is not read.
- **JSON decode failure**: `"decode Tavily response: %w"` (`client.go:109-112`).
- All errors bubble up through the tool `Execute` unchanged (`read_only_tools.go:255-257`) and become the tool's error string for the agent.

There is **no retry** anywhere — a transient failure is simply reported to the agent, which can decide to call again.

### Flow 3: Wiring at startup

```
cmd/main.go:342  tavilyAPIKey := env.GetString("TAVILY_API_KEY", "")
cmd/main.go:343-345  warn if empty (API still boots)
cmd/main.go:346  webSearchClient := websearch.NewTavilyClient(tavilyAPIKey)
cmd/main.go:364  injected as WebSearchClient into agent.NewReadOnlyRegistry(...)
```

The client is created once, shared by every chat run; it is stateless besides config, so it is goroutine-safe (all state lives in the request context and the `*http.Client`, which is safe for concurrent use).

## 4. Key types

| Type | Definition | Meaning / notes |
|------|-----------|-----------------|
| `Result` | `client.go:17-22` | One normalized search hit: `Title`, `URL`, `Snippet` (from Tavily's `content`), `Source` (always `"tavily"`, `client.go:123`). JSON+YAML tags — YAML is what the agent tool renders (`marshalToolResultYAML`, `read_only_tools.go:258`). `Snippet` is `omitempty`. |
| `SearchRequest` | `client.go:25-28` | Input: `Query` (required, trimmed), `Limit` (0/negative → 5, >10 → 10). No JSON tags — not a wire type, only an in-process struct. |
| `Client` | `client.go:31-33` | One-method interface `Search(ctx, SearchRequest) ([]Result, error)`. The agent depends on this (`read_only_tools.go:62`), enabling test doubles. |
| `TavilyClient` | `client.go:36-40` | Concrete client: unexported `apiKey`, `baseURL`, `httpClient` fields. Built by `NewTavilyClient` (`client.go:42-50`); `baseURL` is only overridden by tests (`client_test.go:45`). |
| `tavilySearchRequest` | `client.go:132-136` | Unexported wire request: `query`, `max_results`, `search_depth` (always `"basic"`, `client.go:80`). |
| `tavilySearchResponse` | `client.go:138-144` | Unexported wire response: `results` array of anonymous structs `{title, url, content}`. |

## 5. Function reference

### `internal/websearch/client.go`

| Function | Signature | What it does | Params/Returns | Errors | Called by |
|----------|-----------|--------------|----------------|--------|-----------|
| `NewTavilyClient` | `func NewTavilyClient(apiKey string) *TavilyClient` (`client.go:42`) | Constructs the client: trims the key, sets `baseURL` to `defaultTavilyBaseURL`, and a `*http.Client` with a 12s timeout. No I/O, never fails. | `apiKey` — Tavily bearer token; trimmed (`client.go:44`). Returns `*TavilyClient` (never nil). | None | `cmd/main.go:346` |
| `(*TavilyClient).Search` | `func (c *TavilyClient) Search(ctx context.Context, req SearchRequest) ([]Result, error)` (`client.go:52`) | Performs one POST to `{baseURL}/search` with `search_depth: "basic"` and `max_results` clamped to [5,10], authenticates with `Authorization: Bearer <key>`, and normalizes hits into `[]Result` (empty title/URL dropped, all fields trimmed, `Source: "tavily"`, capped at the limit). Respects ctx cancellation via `http.NewRequestWithContext` (`client.go:91`). | `ctx` — cancellation/deadline propagates to the HTTP request; `req` — `Query` (required, trimmed at `client.go:56`), `Limit` (default 5, max 10, `client.go:60-66`). Returns `[]Result` in Tavily's response order, never nil (empty slice, `client.go:114`). | `"Tavily API key is not configured"` (`client.go:54`), `"query is required"` (`client.go:58`), `"invalid Tavily endpoint"` (`client.go:74`), `"encode Tavily request"` (`client.go:84`), raw `http.NewRequestWithContext` error (`client.go:93`), `"Tavily request failed: %w"` (`client.go:101`), `"Tavily returned status %d"` (`client.go:106`), `"decode Tavily response: %w"` (`client.go:111`). No retries. | `internal/agent/read_only_tools.go:254` (via the `Client` interface) |

### Consumed from other modules (not defined here)

| Function/type | Where | Used by websearch consumer |
|---------------|-------|---------------------------|
| `webSearchInput` / `webSearchOutput` | `internal/agent/read_only_tools.go:75-83` | Tool input (`{query, limit?}`) and output (`{query, results}`) shapes |
| `clampWebSearchLimit(limit *int) int` | `internal/agent/read_only_tools.go:873-878` | Defaults nil/≤0 to 5, caps >10 at 10, before calling `Search` |
| `marshalToolResultYAML` | `internal/agent/tool_result_yaml.go:19` | Renders `webSearchOutput` as the tool's YAML result string |

## 6. Dependencies

- **Internal packages**: none — this package imports only the Go standard library (`client.go:3-12`). It is depended on by `internal/agent` (tool `Execute`, `read_only_tools.go:254`) and `cmd` (wiring, `cmd/main.go:346,364`).
- **External libraries**: none.
- **External API**: Tavily Search API — `POST https://api.tavily.com/search` (`client.go:14`, `client.go:72`), JSON body `{query, max_results, search_depth}` (`client.go:132-136`), Bearer-token auth (`client.go:97`). Search depth is hardcoded to `"basic"` (`client.go:80`); the `"advanced"` depth and other Tavily options are not used.
- **Config**: `TAVILY_API_KEY` env var read at `cmd/main.go:342`, listed in `.env.example:55`. See [cmd.md](./cmd.md) and [plumbing.md](./plumbing.md).
- **DB tables / Redis**: none.

## 7. Gotchas & design decisions

1. **Source is hardcoded to `"tavily"`** (`client.go:123`) — the normalized `Result.Source` field exists for future multi-provider support, but there is no branching today. Don't treat it as evidence of an abstraction.
2. **Double clamping of `Limit`** — the tool schema (`read_only_tools.go:241`), `clampWebSearchLimit` (`read_only_tools.go:873-878`), and `Search` (`client.go:60-66`) each enforce 5–10. Redundant, but deliberate: the interface must be safe for callers other than the tool, and tool-level validation gives the agent a better error earlier.
3. **The nil-`httpClient` fallback** (`client.go:87-90`) is dead code in production — `NewTavilyClient` always sets one (`client.go:46-48`). It exists so a zero-value `TavilyClient` (or a test constructing the struct literal directly) still works. Same story for the empty-`baseURL` fallback (`client.go:68-71`).
4. **No retry / no backoff / no caching.** One transient 429 or timeout fails the whole tool call; the agent sees the raw error and may re-invoke. This is a deliberate simplicity tradeoff — Tavily is a paid external API and the agent loop is bounded. Add retries here (single choke point) rather than in the tool if they become necessary.
5. **Error status body is discarded** (`client.go:105-107`) — only the status code is reported, so debugging a 401/429 requires checking Tavily-side logs.
6. **Non-2xx is checked before decoding** and the decode error is wrapped but the body is not drained otherwise — fine at this scale, but the `defer resp.Body.Close()` (`client.go:103`) is the only body cleanup.
7. **The key is trimmed at construction** (`client.go:44`) but re-checked with `TrimSpace` at call time (`client.go:53`) — if `apiKey` were mutated after construction (it can't be, it's unexported), the guard would still hold.
8. **Module has no context on Tavily's pricing/limits** — `max_results` caps at 10 (`client.go:64-65`) to bound cost per call, but rate limits are left to Tavily's account tier; the API will surface 429s verbatim.

## 8. Tests

File: `internal/websearch/client_test.go` (64 lines, standard `testing` package, no framework).

- `TestTavilyClientSearch` (`client_test.go:12-57`): spins up `httptest.NewServer`, overrides `client.baseURL` (`client_test.go:45`), and asserts the full request contract — POST method, `/search` path, `Authorization: Bearer key-1`, `Content-Type: application/json`, body fields `query`/`max_results`/`search_depth: "basic"`. The handler returns 3 results; the test verifies trimming of the query (`" latest anime news "` → `"latest anime news"`, asserted at `client_test.go:47`), that `Limit: 2` yields exactly 2 results, and the normalization of the first result (title, URL, snippet, source `"tavily"`).
- `TestTavilyClientSearchRequiresKey` (`client_test.go:59-63`): `NewTavilyClient("")` + any query → error containing `"API key"`.

Not covered (test gaps): non-2xx responses, transport errors, JSON decode failures, empty-query error, result-filtering (blank title/URL) and the limit cap at 10, ctx cancellation. The interface `Client` has no mock in this package — the agent's own tests may fake it, but nothing here does.

Run: `cd api && go test ./internal/websearch/`.

---

See also: [agent.md](./agent.md) (wave 5 — the tool registry that consumes this), [cmd.md](./cmd.md) (startup wiring), [plumbing.md](./plumbing.md) (env vars), [chat.md](./chat.md) (the chat runtime the tool serves).
