# Milo — AI Discover Architecture

**Version:** 0.1
**Status:** Target design built on current Discover baseline
**Last Updated:** April 2026

---

## 1. Purpose

This document defines Discover as a bounded AI capability inside Milo.

It owns:

- Discover feed generation responsibilities
- deterministic Go candidate generation
- bounded AI rerank/narration role
- feedback semantics
- cache and invalidation rules
- Discover-specific contracts

This document assumes system boundaries from [AI_SERVICE.md](./AI_SERVICE.md).

---

## 2. Current Reality

Today:

- Discover UI route exists
- Discover API endpoints exist
- app-facing feed and action models already exist
- current implementation is deterministic baseline behavior without internal AI rerank or narration yet

This document preserves those app-facing contract names where possible.

---

## 3. Product Role

Discover is not Milo's primary architecture driver, but it remains an important second surface.

Discover should feel like Milo proactively thinking, not like generic endless-feed chrome.

Rules:

- finite feed
- no infinite scroll aesthetic in MVP
- every card has rationale
- Discover should hand off naturally into chat

---

## 4. Responsibility Split

### Go owns

- feed request handling
- candidate generation
- hard filters
- dedupe
- blocked-title suppression
- watched suppression rules
- feedback persistence
- cache and invalidation
- app-facing response contract

### FastAPI owns

- bounded reranking of provided candidates
- section narration
- card rationale quality
- optional diversity shaping inside already-bounded pools

### AI service must not own

- arbitrary catalog fetching on hot path
- final feed persistence rules
- action persistence
- exact exclusion logic

---

## 5. Feed Shape

Recommended phase-1 Discover feed keeps current app contract:

### Top-level payload

- `feed_id`
- `feed_version`
- `generated_at`
- `expires_at`
- `is_stale`
- `sections[]`

### Section payload

- `section_id`
- `section_type`
- `title`
- `narration`
- `cards[]`

### Card payload

- `unified_title_id`
- `title_type` (`anime | movie | series`)
- `canonical_name`
- `poster_url`
- `year`
- `short_rationale`
- `matched_signals[]`
- `available_actions[]`

These names already align with app models and should remain stable unless intentionally versioned.

---

## 6. Candidate Generation

Candidate generation is deterministic and Go-owned.

### Candidate inputs

- `content_intent`
- `user_preferences`
- `taste_quiz_responses`
- `watch_history`
- `watchlist`
- `blocked_titles`
- `discover_actions`
- provider connections
- canonical titles and cached metadata

### Suggested pools

- `taste_match_pool`
- `history_anchor_pool`
- `exploration_pool`
- `fallback_pool`

### Hard filters

- respect `content_intent`
- exclude blocked titles
- suppress watched titles where appropriate
- dedupe exact titles across final feed
- enforce title-type constraints
- enforce section size constraints

---

## 7. AI Request And Response Role

### Go -> FastAPI request

Suggested internal request shape:

- `request_version`
- `user_id`
- `feed_id`
- `content_intent`
- `taste_snapshot`
- `history_snapshot`
- `feedback_snapshot`
- `candidate_sections[]`

### AI response scope

FastAPI returns:

- reranked cards inside each supplied section
- section narration
- card rationales
- optional confidence/debug metadata for internal use

### Rule

AI service should not invent new candidates outside provided bounded pools in phase-1.

---

## 8. Feedback Semantics

Current Discover actions should remain distinct product signals.

Supported actions:

- `add_to_watchlist`
- `mark_watched`
- `hide`
- `block_title`
- `more_like_this`
- `less_like_this`

### Semantics

- `hide` = temporary exact-title suppression
- `block_title` = durable exact-title suppression
- `mark_watched` = inventory correction + history enrichment
- `more_like_this` = positive adjacent preference signal
- `less_like_this` = negative adjacent preference signal
- `add_to_watchlist` = positive intent, weaker than completed watch

### Persistence

- `discover_actions` stores feed-specific actions
- `blocked_titles` stores hard durable blocks
- `watchlist` and `watch_history` remain canonical write targets for those features

---

## 9. Caching And Invalidation

Discover is Go-cached and invalidated by durable state changes.

### Suggested policy

- cache by `user_id + feed_version`
- TTL around hours, not days
- allow stale-while-revalidate where UX benefits

### Invalidate on

- onboarding completion
- watch history mutation
- provider import completion
- preference changes
- watchlist changes
- Discover actions

### Failure rule

If AI rerank fails:

- serve cached feed if present
- otherwise fall back to deterministic Go-generated feed with generic rationale copy

---

## 10. Discover And Chat Relationship

Discover and chat should share grounded recommendation logic, but not share identical runtime behavior.

### Shared layers

- canonical title pool
- memory snapshot inputs
- rationale style constraints
- blocked-title rules

### Different layers

- chat is interactive and streaming
- Discover is finite, cached, and feed-oriented
- chat may use richer tool orchestration than Discover needs

---

## 11. Future Evolution

Later Discover can use:

- vector-based taste expansion
- graph-grounded section framing
- stronger novelty control
- better cross-domain anime/western mixing

But phase-1 should keep Discover inspectable and bounded.

---

## 12. Final Recommendation

Keep Discover AI **narrow, bounded, and Go-controlled**.

Use AI to improve ranking and narration quality, not to own feed truth.
