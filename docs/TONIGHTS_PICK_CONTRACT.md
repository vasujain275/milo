# Tonight’s Pick — API and impression contract

**Status:** Accepted contract. The active backend and focused Flutter client are available at `/discover/tonight` from signed-in Discover. They support bounded initial requests, account library and shared Discovery projections, optional consented Taste Memory, persisted result replay, typed title-detail handoff, three evidence-bounded refinements, and a Together mode with bounded viewer/content controls and one supported group-genre preference. General mood interpretation and persistent group sessions remain future work.

This contract aligns Plans 01–04: Plan 01 supplies typed candidates, verified facts, and the shared ranker. Plan 02 supplies optional account-owned Taste Memory. Plan 03 owns session constraints and recommendation impressions. Plan 04 consumes per-card impression IDs for feedback. v0.6.0 includes recommendation feedback controls on Discover, Chat, and Tonight, backed by `POST /api/v1/recommendations/feedback` plus authenticated `GET`, `PUT`, and `DELETE /api/v1/recommendations/feedback/{candidate_impression_id}` management routes. Deletion removes the active reason and retains an idempotency receipt until parent expiry. See [API implementation status](API_IMPLEMENTATION.md) and [the endpoint contract](../api/docs/recommendations.md). Feedback is bounded, owner-scoped, and temporary. It does not write Taste Memory; eligible solo feedback affects newly computed solo Tonight ranking as described below. Impression IDs record API emission, not client rendering. This feedback capture does not change Tonight's request/refinement contract.

## Route and access

`POST /api/v1/recommendations/tonight` requires an authenticated Milo session for an active admin or member account. A group request is still one signed-in account's request. It accepts no co-viewer identity, co-viewer library data, or co-viewer consent, and it does not modify the signed-in account's consent setting. It never writes taste preferences or SIMKL watchlist, status, or history state.

The request reads the caller's existing account projection and its freshness once. It does not trigger a full SIMKL library sync. Discovery may serve its process-cached SIMKL snapshot or perform its existing single shared-feed refresh when the snapshot is expired or missing. It must not fetch metadata once per candidate or add catalog fan-out. A retry replay must return the stored result without refreshing Discovery or contacting SIMKL.

## Request

The body is strict JSON, bounded to 8 KiB. Unknown fields and explicit `null` values for defined fields are invalid. The server validates bounds before ranking.

```json
{
  "request_id": "2d0a673e-e0bc-4a98-9b1e-1742346f16fd",
  "media_types": ["movie", "show", "anime"],
  "constraints": {
    "available_minutes": 90,
    "episode_count": 1,
    "mood": "light but not silly",
    "together": true,
    "viewer_count": 2,
    "content_limits": ["violence"],
    "group_prompt": "Mystery"
  },
  "use_taste_profile": true,
  "clear_constraints": [],
  "refine_from": {
    "impression_id": "a206b092-c109-4f60-9cb4-bd8e33178a90",
    "candidate_impression_id": "30c6b09c-8c8e-49aa-9fd9-af2458b749cf"
  }
}
```

`request_id` is required and is a UUID idempotency key scoped to the authenticated SIMKL account. For an initial request, `media_types` omission means all three supported types. An empty array, duplicate, or unknown type is invalid. For an initial request, omission of `constraints` or an empty `{}` means no session constraint. Omitted scalar controls mean unspecified. Explicit nulls are invalid. `available_minutes` is an integer from 1 through 480. `episode_count` is an integer from 1 through 3 and applies only to shows or anime. `mood` is trimmed text from 1 through 120 Unicode characters. An empty or whitespace-only value is invalid. Mood is session-only and may affect ranking only through deterministic supported signals. It cannot establish title facts or enter ordinary logs or durable storage.

`together` omission means `false`. `viewer_count` is optional when `together` is true and, when supplied, must be from 2 through 12. When `together` is false, providing `viewer_count` is invalid. Together mode applies one shared time limit to this pick. It remains one signed-in account request. The count does not alter ranking. No co-viewer identity, library, or consent is accepted, and account consent is not changed. `together` and optional `viewer_count` are stored as structured controls for future `group_session` use. This does not create a persistent group session. `content_limits` omission and `[]` both mean no content restriction. Values are unique members of the fixed allowlist `violence`, `sexual_content`, `nudity`, `language`, `substance_use`, and `frightening`, with at most six entries. Unsupported values are invalid. These are hard filters. Candidate content facts are not currently verified, so requesting one can return no fit.

`group_prompt` is optional and is valid only when `together` is true. It accepts one genre from this normalized allowlist: Action, Adventure, Animation, Comedy, Documentary, Drama, Fantasy, Mystery, Romance, Science Fiction, and Thriller. Case and repeated whitespace are normalized. Arbitrary phrases, multiple genres, and unsupported values return `400 invalid_request`. A verified match in the candidate's genre labels moves that candidate ahead of nonmatches. When no refinement kind applies, a matching card receives a `group_genre_fit` reason and evidence. During a typed refinement, the prompt still affects ordering, while the displayed reason follows the refinement kind or its normal fallback. If eligible Loved feedback boosts that result, the response appends “Related to a title you marked as loved.” while preserving the refinement reason. It is a soft preference, so nonmatching candidates remain eligible and the requested genre is not guaranteed. The prompt is request-local and is not inherited as a hard control by refinement. The client resubmits it when applicable.

`use_taste_profile` omission and `false` mean do not read Taste Memory. `true` requests its use and is valid only when the account's Taste Memory consent is enabled. If consent is off, return 403 `taste_memory_disabled`. This is optional personal taste for the signed-in account. Together mode does not change this rule, write Taste Memory, or expose preference text to a co-viewer or model.

`refine_from` is omitted for an initial pick. For a refinement it must contain both the previous result-set `impression_id` and selected `candidate_impression_id`, owned by this account and not expired. On a refinement, omitted `media_types`, omitted `constraints`, and an empty `constraints` object all inherit the previous hard controls. Supplied fields override only their matching fields. Empty `content_limits` means no limit on an initial pick and inherits the prior list on refinement. An empty media type list is invalid in either case. To relax a control on refinement, name it in `clear_constraints`, a unique array drawn from `media_types`, `available_minutes`, `episode_count`, `content_limits`, `together`, and `viewer_count`. Clearing `media_types` restores all three types. Clearing `together` also clears `viewer_count`. A field cannot appear in both `constraints` and `clear_constraints`. `clear_constraints` is omitted or empty on initial requests and invalid when nonempty. Absence never silently clears a hard constraint. These hard controls are persisted as structured values with the result set so refinement can inherit them without storing raw text. Mood is soft, is not persisted, and must be supplied again to affect a later refinement. A refinement creates a new result set linked to the prior set and selected card.

## Response

The response reuses the existing Recommendations freshness field names and adds explicit state and impression fields. The response shape is:

```json
{
  "status": "ready",
  "impression_id": "a206b092-c109-4f60-9cb4-bd8e33178a90",
  "source": "SIMKL",
  "updated_at": "2026-12-06T12:00:00Z",
  "stale": false,
  "library_updated_at": "2026-12-06T11:45:00Z",
  "library_stale": false,
  "taste_profile_used": false,
  "no_fit_axes": [],
  "items": [
    {
      "candidate_impression_id": "30c6b09c-8c8e-49aa-9fd9-af2458b749cf",
      "id": "12345",
      "type": "movie",
      "title": "Example",
      "year": 2025,
      "poster": null,
      "url": "https://simkl.com/movies/12345/example",
      "reason": "Fits the time limit with a verified 90-minute runtime.",
      "reason_key": "runtime_fit",
      "evidence_ids": [],
      "constraint_match": {
        "available_minutes": "matched"
      }
    }
  ]
}
```

`status` is required and is `ready` or `no_fit`. `impression_id` is a required UUID for the result set. `source` is the required string `SIMKL`; `updated_at` is a required UTC RFC 3339 timestamp for that source snapshot; `stale` is a required boolean. `library_updated_at` is a UTC RFC 3339 timestamp or `null`; `library_stale` and `taste_profile_used` are required booleans. `taste_profile_used` is true only when one or more eligible preferences contribute ranking evidence. `no_fit_axes` is always present as an array. On `ready` it is empty. On `no_fit` it contains one or more stable unique values drawn from `media_type`, `available_minutes`, `episode_count`, `content_limits`, `library_exclusion`, and `candidate_pool`. `items` is always present. A ready response contains one featured item and at most two alternatives. A no-fit response has an empty item array. Alternatives may be collapsed by the app until requested.

The no-fit form uses the same required envelope and freshness fields:

```json
{
  "status": "no_fit",
  "impression_id": "a206b092-c109-4f60-9cb4-bd8e33178a90",
  "source": "SIMKL",
  "updated_at": "2026-12-06T12:00:00Z",
  "stale": false,
  "library_updated_at": null,
  "library_stale": true,
  "taste_profile_used": false,
  "no_fit_axes": ["available_minutes"],
  "items": []
}
```

Each item has a required UUID `candidate_impression_id`, canonical positive-decimal string `id`, `type` enum `movie|show|anime`, nonempty `title`, nonempty `url`, and server-authored nonempty `reason`. `year` is required and is an integer or `null`. `poster` is required and is a string or `null`. `reason_key` is optional and is a stable string. `evidence_ids` is optional and is an array of opaque strings. `constraint_match` is required and is an object keyed only by requested axes. Values are `matched` or `unknown`. An unknown hard fact excludes that candidate, so returned cards cannot claim an unknown hard constraint as matched. A no-fit is a successful answer when a usable candidate snapshot exists but no candidate meets the hard constraints. Source or required projection unavailability remains an availability error, not a no-fit claim.

The top-level `impression_id` identifies the result set. Each `candidate_impression_id` identifies one typed candidate within that set and is the reference Plan 04 feedback must use. They are separate opaque UUIDs. Freshness is top-level and applies to every item. A title name is never an identity. Scores, raw preference values, private library rows, credentials, and raw mood are excluded.

Freshness reports the SIMKL Discovery source timestamp and stale flag separately from the account library's last successful sync time and stale flag. These fields follow the existing Recommendations response semantics. A stale snapshot may be used only through the existing stale fallback and must be disclosed. If a required account projection cannot be read, return an availability error and no partial personalized result.

The current SIMKL Trending snapshot supplies optional movie runtime and genres. It does not verify episode runtime or content-rating facts. Do not derive episode duration from a show's total runtime. An unknown hard-constraint fact cannot satisfy the constraint and excludes that candidate. If all candidates are excluded, report the responsible axis as no-fit and offer the user a way to relax it. Mood cannot turn an unknown fact into a match.

## Idempotency, persistence, and privacy

Persist one account-owned result set per successful `request_id`, with a unique `(simkl_account_id, request_id)` constraint. Persist only the bounded response/impression snapshot needed for exact replay and later feedback: result-set and card IDs, typed candidate IDs, returned card fields/evidence references, source/library freshness, normalized hard-control snapshot (`media_types`, time and episode bounds, content-limit enums, together flag, and optional viewer count), optional prior result/card IDs for refinement, request fingerprint, private Taste Memory snapshot fingerprint when used, and timestamps. The hard-control snapshot preserves `together` as a structured marker for future `group_session` work. Do not persist raw mood, raw group prompt, or unused candidates. The keyed request fingerprint covers the normalized group prompt for exact retry comparison. Neither raw prompt text nor a plain text hash is stored or logged. Create the result set and its card rows in one transaction before returning it. A failed transaction creates no replayable result. A card ID proves that the card was returned by the API. It does not prove that a client rendered it or that a user viewed it.

For the same owner and request ID, an identical request replays the same result-set and card IDs and response snapshot. Reuse with different request content returns 409 `recommendation_request_conflict`. Compare requests with a keyed, non-reversible fingerprint, including mood, rather than storing raw mood or an unkeyed low-entropy text hash. Derive the fingerprint key with domain separation from the existing stable `SIMKL_TOKEN_ENCRYPTION_KEY`; never log the fingerprint or request body. A replay does not call Discovery or SIMKL. If a personalized result is replayed after Taste Memory consent is disabled, fail closed with 409 and require a new request ID. The implementation must also fail closed if the bounded preference snapshot used by that result has since changed, so a retry cannot restore a stale personalized response. Keep the preference snapshot fingerprint keyed and non-reversible.

Result sets and their card rows expire after 30 days. Deleting a result set deletes its cards and makes its IDs unavailable to Plan 04. Account deletion cascades all result sets. Session loss does not transfer ownership or make IDs addressable from another account. Taste preference deletion remains governed by Plan 02; it does not silently delete unrelated result sets. Expired, deleted, foreign-owner, and unknown IDs receive the same opaque not-found result when used for refinement or feedback.

Feedback submission is accepted only for an owned, unexpired `candidate_impression_id` and matching typed title identity. Its client request ID handles retries independently of Plan 03's request ID. Exact replays return the stored response; a reused request ID with different content and a second request ID for the same active card are conflicts. The response ID alone is not view telemetry. Group feedback remains group-scoped and is excluded from ranking; direct feedback never writes individual Taste Memory. Taste writes remain within Plan 02's explicit, consent-gated flow. Editing and deletion are supported through the authenticated management routes. Latest eligible unexpired solo feedback affects newly computed solo Tonight picks: exact typed `not_for_me` identities are suppressed, and a Loved title can provide one capped boost from verified genre overlap. Together receives no personal feedback ranking signal. Exact keyed result replays return the saved response; a feedback revision or deletion affects future newly computed results, not an existing replay.

## App entry and staged work

The focused flow belongs under the signed-in Discover surface. `/discover/tonight` is a nested route under signed-in `/discover`, so it shares Discover’s session guard. The screen returns to Discover and uses the existing typed title-detail route `/library/title/:type/:id`. The current refinement UI supports shorter, less scary, and more like this. Together mode and its bounded viewer count, content limits, and one-genre prompt are active. General mood interpretation and persistent group sessions remain future work. The current feedback slice consumes the candidate impression ID, not the parent result-set ID. It stores temporary feedback with an owner-scoped request UUID. Feedback revision/deletion and solo ranking use the active authenticated API routes described in the API contract.

The current screen offers Surprise me, Movie, Series, and Anime presets, optional time and episode limits, a Together toggle with optional viewer count, content-limit choices and one supported group-genre prompt, a per-request Taste Memory switch when consent is enabled, request retry, alternatives, refinement, shared recommendation feedback actions, and the typed details handoff. **Pick again** submits a new request. **Try again** retries the current request, and **Try another** selects a returned alternative. The refinement editor offers shorter, less scary, and more like this. Recommendation feedback offers **Loved it**, **Not for me**, and **Not tonight**; the latter expires within 24 hours or with the parent impression, and Together actions share that cap. **Not for me** accepts only an optional fixed reason. Feedback remains temporary and does not write Taste Memory. For newly computed solo picks, the latest eligible unexpired `not_for_me` signal suppresses its exact typed title and `loved` can add one capped boost using a shared verified feed genre; Together ignores personal feedback. Discover and Chat ranking require the shared default-off flag, while solo Tonight applies feedback directly. Shorter uses verified current movie runtime and requires a strictly shorter result. Less scary excludes candidates with a known Horror genre label and states that intensity is unknown. More like this prefers verified genre overlap. Available time is enforced as one shared limit by verified movie runtime. Episode runtime and candidate content-limit facts are unavailable, so those hard controls can return no fit. General mood interpretation and persistent group sessions remain future work. The current feedback slice consumes the candidate impression ID, not the parent result-set ID. It stores temporary feedback with an owner-scoped request UUID. Feedback revision/deletion and solo ranking use the active authenticated API routes described in the API contract.

The opt-in `mode: "ai"` request uses the independently gated Tonight AI capability and the same account-owned request/result contract. It returns one grounded pick through a single bounded selector call. **Show another** submits the exact selected result-set/card IDs as `refine_from`, without a refinement kind, using a new request ID. The server carries forward omitted hard controls and excludes the selected typed title from both Discovery and eligible saved-watchlist candidates before the selector runs. Together context stays private to the request's shared controls and does not include personal taste, library-derived taste, or solo feedback. Exact retry replays the stored response without another model call. The deterministic and AI refinement paths keep the existing typed phrases; unsupported or ambiguous free-text refinement is rejected with 422. No free-text model parsing is added in this slice. See [the active recommendation module reference](../api/docs/recommendations.md) for the graph, validation and test details.
