# Provider Rate Limit Hardening Plan

Date: 2026-05-02
Scope: Whole backend
Providers: AniList, TMDb
Status: Planning only

## Problem

Milo is too easy to rate limit.

Main causes in current backend:
- identical cache misses are not coalesced, so concurrent callers stampede upstream
- stale cache is only used after upstream failure, not as normal protection
- TMDb client does not explicitly handle `429`
- onboarding, discover, metadata refresh, and AI tool flows fan out many provider calls in parallel
- AI tool flows can chain provider reads, which multiplies pressure

This makes AI agent reliability bad even though much provider data is okay to be stale.

## External limit facts

### AniList
- official docs say normal limit: `90 requests/minute`
- docs currently warn temporary degraded limit: `30 requests/minute`
- rate headers available:
  - `X-RateLimit-Limit`
  - `X-RateLimit-Remaining`
  - `Retry-After`
  - `X-RateLimit-Reset`

Planning assumption:
- treat AniList as strict and volatile
- design around `30 rpm` safety budget first

### TMDb
- old `40 requests / 10 seconds` limit was removed
- docs still say there are upper limits around `~40 requests/second`
- exact window/burst policy is vague
- `429` must be respected

Planning assumption:
- use conservative soft limits
- never hot-loop on `429`

## Product decisions from user

- optimize for **reliability first**
- scope is **whole backend**, not chat-only
- **5-7 day stale data is acceptable and preferred**
- **no freshness exceptions** by data type for now
- under pressure, **serve stale immediately**
- stale usage should be **silent** to users
- traffic policy: **equal treatment**
- architecture: **simple in-process first**
- do **not** reduce AI richness/exhaustiveness

## Target policy

### Core policy
1. **Cache-first** for provider reads.
2. **Serve stale immediately** when fresh value missing but stale exists.
3. **Singleflight/coalesce** identical in-flight requests inside each backend instance.
4. **Soft per-provider budgets** inside process to avoid hitting upstream hard limits.
5. **429-aware cooldowns** per provider.
6. **Bound fan-out concurrency** in high-burst flows.
7. **Preserve AI richness**, but make repeated/provider-heavy tool paths reuse cached/shared results aggressively.

### Freshness policy
Because user accepts stale strongly:
- many read operations can move to `fresh ttl + stale ttl` model where stale survives for `5-7 days`
- stale values are returned immediately
- refresh happens only when allowed by budget and only one caller per key should refresh at a time

## Proposed implementation slices

---

## Slice 1 — Add in-flight request coalescing in provider cache

### Goal
Stop same-key cache miss stampedes inside one backend instance.

### Why first
Biggest reliability win with smallest blast radius.
No product behavior change.
Helps chat, onboarding, discover, refresh, all at once.

### Likely files
- `api/internal/providercache/service.go`
- tests near provider cache layer

### Change
- add per-key in-flight dedupe using `singleflight.Group` or equivalent
- cache key stays current canonical provider cache key
- when many goroutines request same key:
  - first caller fetches
  - others wait and reuse result
- apply to both AniList and TMDb through shared provider cache service

### Acceptance
- concurrent identical misses cause one upstream fetch per process
- all waiters get same result/error
- existing cache hit behavior unchanged

### Tests
- concurrent same-key test proves one fetch
- different-key requests do not block each other
- error path shared correctly

---

## Slice 2 — Shift provider cache to stale-first reliability mode

### Goal
Use stale cache as normal protection, not only after upstream failure.

### Why second
Matches user preference directly: stale is preferred over pressure.
Massively reduces upstream traffic.

### Likely files
- `api/internal/providercache/service.go`
- `api/internal/adapters/postgres/queries/provider_api_cache.sql`
- maybe migration only if schema change needed for better stale metadata
- `api/internal/anilist/cache_keys.go`
- `api/internal/tmdb/cache_keys.go`
- cache tests

### Change
Current flow:
- Redis fresh -> Postgres fresh -> fetch -> stale only on fetch failure

Target flow:
- Redis fresh -> Postgres fresh
- if no fresh:
  - if stale exists, **return stale immediately**
  - optionally trigger guarded background refresh if local budget allows
- if no stale exists:
  - attempt live fetch through slice 3 budget/cooldown guard

### TTL direction
Keep operation-specific fresh TTLs if useful, but add generous stale TTLs aligned with user preference:
- stale retention default target: `5-7 days`
- reference/static data can be longer

### Acceptance
- stale value can satisfy request without upstream call
- stale hit path is fast
- stale path can optionally schedule refresh, but caller does not wait
- upstream volume drops strongly on expired hot keys

### Tests
- stale available returns immediately
- stale available + refresh denied still returns stale
- stale available + refresh allowed triggers one refresh path only

---

## Slice 3 — Add provider budget + cooldown manager

### Goal
Prevent hammering providers even when cache misses happen.

### Why third
Need a local traffic cop after stale-first and coalescing.
Still simple in-process, as user requested.

### Likely files
- new: `api/internal/providers/ratelimit.go` or similar
- `api/internal/anilist/client.go`
- `api/internal/tmdb/client.go`
- wiring in `api/cmd/main.go`
- client tests

### Change
Add in-process provider guard with:
- soft request budget per provider
- short rolling windows or token buckets
- cooldown state after `429`
- jittered wait/backoff
- ability to deny/skip live fetch fast when provider cooling down

#### AniList policy
- start conservative around docs degraded state
- track `Retry-After` and `X-RateLimit-Reset`
- update local cooldown from response headers
- use `X-RateLimit-Remaining` for observability and future tuning

#### TMDb policy
- add explicit `429` handling
- introduce conservative soft limit lower than vague upstream max
- exponential backoff with jitter for `429` and transient failures

### Important behavior with slice 2
If provider guard says "cooldown" and stale exists:
- return stale immediately
- do not attempt live fetch

If no stale exists:
- either wait small bounded time or fail explicitly based on call path policy
- for this plan, prefer short bounded live attempt, then fail cleanly

### Acceptance
- AniList respects `Retry-After`/reset headers
- TMDb handles `429` explicitly
- provider cooldown prevents repeated hammering
- logs/metrics show denied live fetches vs actual upstream calls

### Tests
- AniList 429 header handling test
- TMDb 429 retry/cooldown test
- cooldown prevents repeated upstream retries

---

## Slice 4 — Bound fan-out in onboarding, discover, metadata refresh

### Goal
Reduce burst shape from high-concurrency product flows.

### Why fourth
Even with cache improvements, wide parallel fan-out can still create many unique cache misses at once.

### Likely files
- `api/internal/onboarding/service.go`
- `api/internal/discover/service.go`
- `api/internal/metadata/refresher.go`
- maybe shared concurrency helper

### Change
- add bounded semaphores for provider-facing parallel work
- reduce broad goroutine fan-out into controlled batches
- keep equal treatment across traffic by using same local provider budgets, not traffic priority tiers
- metadata refresh should be especially polite because it can create steady pressure

### Acceptance
- same features still work
- provider request bursts become smoother and lower
- no unbounded goroutine/provider fan-out in hot paths

### Tests
- unit tests for concurrency control where practical
- integration-ish tests for batch behavior if existing test style allows

---

## Slice 5 — Add refresh coordination for stale hits

### Goal
Avoid stale-hit storms causing many background refresh attempts for same key.

### Why fifth
Slice 2 returns stale immediately, but refresh must also be deduped.

### Likely files
- `api/internal/providercache/service.go`
- maybe small helper in provider cache package

### Change
- when stale key is served, only one refresh attempt per key may run at a time per process
- other stale readers do nothing extra
- refresh path obeys provider budget/cooldown from slice 3

### Acceptance
- many stale hits on same key trigger at most one background refresh per process
- stale serving remains fast

### Tests
- concurrent stale-hit refresh dedupe test

---

## Slice 6 — Reduce repeated provider work inside AI tool orchestration without reducing richness

### Goal
Keep AI behavior rich, but reuse results better.

### Why sixth
User does not want less exhaustive AI behavior.
So fix must come from reuse, not fewer steps.

### Likely files
- `api/internal/agent/runtime.go`
- `api/internal/agent/read_only_tools.go`
- `api/internal/agent/anilist_tools.go`
- maybe helper package for per-run tool memoization

### Change
Add per-chat-run memoization / shared lookup cache for identical tool requests inside one agent execution:
- same tool + same normalized arguments in one run should reuse earlier result
- tool implementations should normalize provider queries consistently to maximize provider-cache hits
- keep `WithMaxSteps(3)` if still desired, but make repeated work cheaper

This does **not** reduce richness.
It removes duplicate provider reads within same agent run.

### Acceptance
- repeated equivalent tool calls in one agent run do not hit provider twice
- stream/tool output contract unchanged

### Tests
- repeated tool call reuse test
- normalized argument equivalence test

---

## Slice 7 — Observability for cache efficacy and provider pressure

### Goal
Make rate-limit behavior visible and tunable.

### Why needed
Without telemetry, hard to know if cache/stale/cooldown actually save the agent.

### Likely files
- provider cache service
- AniList/TMDb clients
- maybe `api/internal/logging/*`

### Add logs/metrics
Per provider and operation:
- fresh cache hit
- stale cache hit
- live fetch attempted
- live fetch skipped due to cooldown
- request coalesced
- background refresh started/completed/skipped
- upstream 429 count
- upstream 5xx count
- retry count
- wait duration / cooldown duration
- cache age returned

For AI/tool path specifically:
- provider calls per chat turn
- provider cache hit ratio per turn
- repeated tool-result reuse count

### Acceptance
- logs safe, structured, no secrets/full payloads
- enough fields to tune budgets and TTLs later

---

## Slice 8 — Tune cache TTL policy by operation

### Goal
Align TTLs with actual product tolerance after base protections land.

### Why late
First make system safe. Then tune freshness/cost.

### Likely files
- `api/internal/anilist/cache_keys.go`
- `api/internal/tmdb/cache_keys.go`
- tests

### Suggested first-pass direction
Because user accepts `5-7 day` stale broadly:
- keep shorter **fresh** TTL if needed for hot data correctness
- extend **stale** TTL strongly for almost all read operations
- reference data can be longest
- search/discover/detail can all tolerate multi-day stale retention in failure/protection mode

### Acceptance
- TTLs documented in code
- stale retention clearly separated from fresh TTL

---

## Out of scope for first pass

Not first pass because user asked simple in-process first:
- distributed/shared Redis rate budgets
- central work queue across instances
- cross-instance refresh locks
- traffic-tier priority scheduler
- UI disclosure of stale data
- reducing AI tool richness

These may come later if one-instance protections are not enough.

## Risks and tradeoffs

### Risk: stale data hides provider changes
Accepted by user.
Silent stale behavior is desired.

### Risk: in-process only is weak in multi-instance scale
True.
If app scales horizontally, each instance can still consume provider budget separately.
This is known and deferred.

### Risk: background refresh can still become noisy
Handled by slices 3 and 5.

### Risk: TMDb docs are vague
Need conservative tuning and strong telemetry.

### Risk: equal treatment means chat can still compete with non-chat traffic
True.
This is user choice.
Protection comes from lower total upstream demand, not chat priority.

## Test strategy

### Unit
- provider cache coalescing
- stale-first return path
- background refresh dedupe
- AniList cooldown/header parsing
- TMDb 429 handling
- per-run tool memoization

### Integration-ish
- concurrent caller burst on same key
- stale exists + provider cooldown
- onboarding/discover fan-out under bounded concurrency
- chat tool flow with cached provider results

### Manual verification
- force AniList/TMDb 429 in test harness/mocks
- verify stale answers still return
- verify logs show cooldown/coalescing/stale hits
- verify AI chat remains usable during simulated provider pressure

## Recommended order

1. Slice 1 — in-flight request coalescing
2. Slice 2 — stale-first cache behavior
3. Slice 3 — provider budget + cooldown manager
4. Slice 4 — bound fan-out in onboarding/discover/refresh
5. Slice 5 — stale refresh coordination
6. Slice 6 — AI per-run tool memoization
7. Slice 7 — observability
8. Slice 8 — TTL tuning cleanup

## Expected result

After slices 1-4 alone, biggest pain should drop hard:
- far fewer duplicate upstream calls
- stale data serves most reads immediately
- 429 storms should stop compounding
- AI agent should remain usable much more often

After slices 5-8:
- backend becomes calmer under pressure
- provider usage becomes measurable and tunable
- AI richness stays intact while upstream load drops
