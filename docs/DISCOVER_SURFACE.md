# Milo — Discover Surface

**Version:** 1.0  
**Status:** Target state, aligned to final AI plan  
**Last Updated:** April 2026

---

## 1. Purpose

This document defines Discover as a bounded secondary surface.

Related docs:

- `MILO.md`
- `ARCHITECTURE.md`
- `GO_AI_RUNTIME.md`
- `CHAT_EXPERIENCE.md`
- `MEMORY_AND_RETRIEVAL.md`
- `UX_SURFACES.md`
- `screens/SCREENS.md`

---

## 2. Discover Role

Discover should:

- proactively surface finite recommendations
- give the user something to react to without typing first
- share the same recommendation brain as Chat
- hand off naturally into chat

Discover is not an infinite feed and not the product center.

---

## 3. Recommendation Brain

Chat and Discover use the same underlying recommendation system.

Difference:

- Chat presents it conversationally
- Discover presents it as a bounded surface

The candidate and ranking logic should be shared, not duplicated.

---

## 4. Candidate Pool Rules

- Milo catalog first
- live provider fetch only when the catalog is qualitatively weak or missing
- fetched data should be written back into Milo catalog
- candidate pool should stay finite and explainable

This keeps Discover grounded and cache-aware.

---

## 5. Ranking And Explanation

Discover should use:

- deterministic ranker first
- LLM explanation second

That means the ranking decision should remain inspectable, while the model explains why the result fits.

---

## 6. Discover Interactions

Discover should support:

- open title detail
- start chat from a title
- add/remove from watchlist through explicit confirm flows
- hide/block when allowed by product rules

Discover confirmations may happen inline in Discover for some actions, or hand off to Chat when the action flow belongs there.

---

## 7. What Discover Should Not Become

- not a standalone autonomous feed product
- not a separate brain from Chat
- not a graph-first research surface
- not a place where raw transcript memory drives ranking

---

## 8. UX Linkage

For the screen treatment, see `UX_SURFACES.md` and `screens/SCREENS.md`.

## 9. Active SIMKL implementation

The signed-in Discover screen currently offers Trending, Recommendations, and a **Pick something for tonight** entry to `/discover/tonight`. Tonight’s Pick collects a media preset and optional time or episode count, with a separate request-level switch for consented personal Taste Memory. Together mode offers an optional viewer count from 2 through 12, content-limit choices, and one supported group-genre prompt. The prompt softly prioritizes candidates with that verified genre label. One shared time limit applies to the request. Together remains a single signed-in account request and does not collect co-viewer identities, libraries, or consent. Taste Memory is optional and remains personal to the signed-in account. The result returns one featured title and up to two alternatives with server-authored reasons. **Pick again** submits a new request, **Try again** retries the current request, and **Try another** selects a returned alternative. Users can also open typed title details. A ready result can be refined using **Shorter**, **Less scary**, or **More like this**. These choices use verified movie runtime and genre labels. The less-scary result excludes a known Horror label and says intensity is unknown. General mood interpretation and persistent group sessions remain future work. Episode runtime and content-limit facts are unavailable, so the corresponding hard controls can result in no fit. Recommendation cards in Discover and Tonight, plus cards in Chat, expose the shared **Loved it**, **Not for me**, and **Not tonight** controls. Reasons are fixed allowlisted choices; missing impression IDs leave feedback unavailable. Transient or ambiguous submission failures can be retried with the same request ID, while terminal 4xx errors stop retrying. Feedback remains short-lived and does not write Taste Memory. v0.6.0 ranks eligible solo actions: exact typed `not_for_me` suppression and one capped boost for shared verified genres after `Loved it`. Discover and Chat require the default-off shared ranker; Chat feedback is independent of per-turn library consent, which separately gates library and rating signals. Solo Tonight applies feedback and Together does not. Incremental SIMKL sync correlates eligible watched and rating events to a unique prior solo card; fixed aggregate logs count currently unexpired records and do not measure client views or conversion. See [the feedback and outcome contract](../api/docs/recommendations.md) and [Tonight’s Pick contract](TONIGHTS_PICK_CONTRACT.md) and the current [Discover screen](../app/lib/features/discovery/presentation/discovery_screen.dart) and [Tonight screen](../app/lib/features/discovery/presentation/tonight_screen.dart).
