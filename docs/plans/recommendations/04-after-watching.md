# After Watching — every pick teaches Milo what worked

**Status:** Implementation plan, not current runtime behavior  
**Depends on:** `01-beyond-trending.md` candidate evidence contract, `02-taste-memory.md` consent and taste records, and `03-tonights-pick.md` persisted recommendation impression IDs  
**Primary user outcome:** Milo asks for lightweight feedback at the right time and uses it to improve future picks without confusing a skipped title with a disliked one.

## Product contract

Feedback is attached to a recommendation impression and typed SIMKL title identity. A user can say **Loved it**, **Not for me**, or **Not tonight**. “Not tonight” is session context and must not become durable negative taste. “Not for me” affects ranking for the relevant title and can optionally capture one allowlisted reason: `too_slow`, `too_dark`, `too_long`, `wrong_mood`, or `not_my_genre`. “Loved it” is positive evidence, especially when it follows a watched/completed event or user rating. SIMKL completion alone is not positive feedback. Do not collect free-text reasons.

The feature must tolerate retries and delayed responses. A feedback event is idempotent for the same account, impression, action, and client request ID. Users may revise or delete feedback. Deleting feedback must remove the corresponding Milo-derived taste evidence and any content-bearing reason. SIMKL watch history itself remains governed by SIMKL sync and is not deleted by Milo feedback controls.

## Existing code and constraints

- `api/internal/auth/recommendations.go` is the current recommendation route and ranker caller. The shared ranker changes belong in `01-beyond-trending.md`.
- `api/internal/auth/conversation.go` and `api/internal/auth/conversation_threads.go` serve recommendation cards and persist turns. Existing turn IDs and request hashes provide a model for retry safety.
- `api/internal/adapters/postgres/migrations/00009_conversation_threads.sql` uses account-scoped composite keys and cascades turns with threads. Recommendation impression lifetime must be considered separately from thread retention.
- `api/internal/adapters/postgres/migrations/00004_simkl_library.sql` is provider library projection. Feedback is Milo-authored user data and should have separate storage and deletion semantics.
- Flutter recommendation entry points are in `app/lib/features/discovery/` and conversation screens/repositories. Scouts must verify the precise current paths and widget coverage before implementation.
- API changes require matching module docs per `api/docs/README.md` and `api/docs/TEMPLATE.md`. Relevant gates are `task sqlc:generate`, `task test`, and `task lint` from `api/`. Flutter gates are `flutter analyze` and `flutter test` from `app/`.

## Logical feedback contract

The implementation scout must inspect existing impression fields from Plan 03 and align exact names before coding. Required semantics:

| Field | Requirement |
|---|---|
| Owner | SIMKL account ID, always used in queries and relational constraints |
| Impression ID | Required foreign reference to the candidate actually shown, not just a title lookup |
| Typed title identity | Media type plus positive SIMKL ID; reject malformed or mismatched identity |
| Scope | `solo` or `group_session`; group-session feedback cannot be promoted to individual taste |
| Action | Allowlist `loved`, `not_for_me`, `not_tonight`. Preserve group impressions as `group_session`; their feedback never writes durable personal taste. |
| Reason | Optional allowlisted value `too_slow`, `too_dark`, `too_long`, `wrong_mood`, or `not_my_genre`; accept only with `not_for_me`. Reject free text and reason/action mismatches. |
| Client request ID | UUID or equivalent stable idempotency key, unique per owner for mutation replay |
| Timestamps | Server time for creation/update and source event reference for later SIMKL watch/rating correlation |
| Provenance | Distinguish direct user feedback from derived SIMKL rating/watch evidence |

User-visible feedback is account-scoped. Candidate impressions should retain only the minimum data needed for attribution, expiry and evaluation. Define and document a retention period based on product needs; expiration must cascade or detach feedback safely and must not leave orphaned evidence IDs.

Feedback actions are distinct from Taste Memory preference records. `loved` and `not_for_me` remain impression-linked feedback evidence for ranking; neither silently creates a durable preference. If the user separately asks to save a preference and Taste Memory is enabled, a clear stated preference is stored with source `user_explicit`; an explicit correction to an existing preference uses `user_correction`; a model-inferred preference uses `confirmed_inference` only after the user confirms it. `not_tonight` is ephemeral session context and never creates durable feedback-derived taste. No preference write occurs without enabled consent and the applicable user confirmation. `group_session` feedback is never promoted to an individual preference.

## Phases and slices

### Phase 1 — Capture feedback on picks

#### Slice 1.1 — Durable recommendation impressions

**Deliverable:** Persist which typed candidates were actually shown, tied to the response/session and owner, before returning the response. This slice consumes the impression contract from `03-tonights-pick.md` and must not invent a competing ID format.

**Scout:** Scouts inspect Plan 03's accepted contract, recommendation HTTP/turn response paths, transactional boundaries, turn retry behavior, candidate-card persistence, and migration conventions. Identify where impressions are created exactly once and retained after a chat thread expires.

**Implement:** Backend worker owns schema/query persistence and integration tests. A separate worker owns response wiring only if paths can be disjoint. Persist only shown candidates, not the whole unseen pool. Ensure duplicate request replay returns the same impression IDs. Set a bounded retention policy and account-scoped constraints.

**Review:** Reviewer checks transactional consistency, idempotent replay, race behavior, retention, cascading deletion, account isolation and response compatibility. Run targeted PostgreSQL integration tests and relevant API gates.

**Fix:** Route findings to fixer and repeat review until PASS.

**Document:** Dedicated API docs agent updates recommendations and conversation module docs and any new feedback module doc. Update `api/docs/README.md` and schema docs if necessary. A separate documentation reviewer checks references and verified behavior.

**Commit:** Dedicated commit agent commits code/tests/docs after PASS, before Slice 1.2.

**Acceptance:** Every returned pick has a stable owner-scoped impression ID. Replaying the same recommendation request/turn reuses IDs and does not create duplicate impressions. Unshown candidates have no impression. Expired/deleted chat threads do not accidentally delete impressions still needed for feedback, subject to the documented retention policy.

#### Slice 1.2 — Lightweight feedback actions in Flutter

**Deliverable:** Add three accessible actions to recommendation cards, with immediate state feedback, retry handling, and a small optional reason selection after “Not for me.”

**Scout:** Scouts inspect card components, discovery and chat result surfaces, repository/API conventions, theme/accessibility patterns and existing widget tests. Confirm impression IDs reach both surfaces and define behavior for cards returned by older API responses without IDs.

**Implement:** Flutter worker owns card actions, request state, API models and widget tests. Backend worker owns the feedback endpoint only if Slice 1.1 did not establish it. Define the endpoint contract first and give both workers the exact schema. Disable duplicate taps while pending and preserve retry idempotency.

**Visual evidence:** Flutter worker runs the rendered app and inspects each changed discovery/chat card state, including pending, success, retry/error, and missing-impression behavior. Capture labeled before/after screenshots for edited surfaces with repository-relative paths, device/emulator and viewport, theme, state, and synthetic fixture identity. Cover light/dark, large text/accessibility, and narrow/wide layouts where applicable. The independent reviewer verifies the images and metadata; fix and recapture until PASS before commit. Use no private account data and do not claim physical-device verification from emulator screenshots.

**Review:** Reviewer checks keyboard/screen-reader labels, optimistic-state rollback, request retry, duplicate taps, stale cards, error states and both discovery/chat surfaces. Run `flutter analyze` and `flutter test`.

**Fix:** Fix all findings and repeat review until PASS.

**Document:** Dedicated docs agent updates the user-facing product/UX docs and API docs. Documentation reviewer checks action semantics including the distinction between “Not tonight” and “Not for me.”

**Commit:** Dedicated commit agent commits accepted UI/API/docs before Slice 1.3.

**Acceptance:** A user can send each action on a shown card, see whether it succeeded, and retry safely. “Not tonight” is visibly temporary. A missing impression ID yields a safe unavailable state rather than submitting title-only feedback.

#### Slice 1.3 — Feedback endpoint, edit, and delete

**Deliverable:** Authenticated API to submit, read, revise and delete feedback, validated against a real impression owned by the requester.

**Scout:** Scouts inspect established persistence/API routes, auth helper behavior, SQLC patterns, current account deletion flow and impression lifecycle. Verify retention and cascade behavior from Slice 1.1.

**Implement:** Backend worker owns handler, query and tests. A feedback action must reference an impression belonging to the authenticated account and match its typed title. Mutation uses client request ID for idempotency. Update/delete operations are owner-scoped. If a preference record is derived from feedback, link provenance and make deletion remove or recompute that derived record transactionally or through a reliable idempotent repair path.

**Review:** Reviewer tests malformed IDs/actions, foreign impression IDs, replay, concurrent duplicate requests, edits/deletes and account deletion. Run API gates and PostgreSQL tests.

**Fix:** Repeat fix/review until PASS.

**Document:** Dedicated docs agent updates the feedback module docs plus recommendations and schema docs. Dedicated reviewer validates exact endpoint contract and retention statement.

**Commit:** Dedicated commit agent commits code/docs after PASS.

**Acceptance:** Invalid or foreign impression feedback is rejected without existence leakage. Same key/action replay returns stable success. Revisions replace prior active feedback. Deletion removes content-bearing reason and any derived taste input. SIMKL library state remains untouched.

### Phase 2 — Use feedback to improve picks

#### Slice 2.1 — Feed feedback into the shared ranker

**Deliverable:** Direct feedback contributes to future recommendations through Plan 01's shared ranking service and Plan 02's taste provenance model.

**Scout:** Scouts inspect the accepted ranking and memory contracts, feedback query shape, current ranker callers and candidate generation coverage. Establish how to avoid popularity bias from repeated impressions and stale feedback.

**Implement:** Backend worker adds a small deterministic signal. Loved titles seed positive similarity evidence. “Not for me” suppresses the exact title and may lower candidates sharing the explicitly selected reason. “Not tonight” has zero durable score effect. Feedback weight is bounded and explicit user preferences outrank inferred feedback. Candidate cards carry reason keys consistent with actual signals.

**Review:** Reviewer checks deterministic behavior, feedback deletion/edit propagation, signal caps, sparse accounts, duplicate impressions, privacy, reason truthfulness and tie stability. Add unit and integration regression cases. Run API gates.

**Fix:** Resolve every finding and repeat review until PASS.

**Document:** Dedicated docs agent updates ranking, memory and feedback module docs plus relevant product plan/status docs. Documentation reviewer checks the scoring description against implementation.

**Commit:** Dedicated commit agent commits accepted slice before Slice 2.2.

**Acceptance:** Loved feedback measurably changes eligible related candidates, negative feedback suppresses the specified title, and “Not tonight” changes no future ranking. Editing/deleting feedback removes its ranking influence. Explanations cite the relevant feedback without claiming a user preference broader than the evidence supports.

#### Slice 2.2 — Correlate SIMKL outcomes and measure recommendation usefulness

**Deliverable:** Link future SIMKL status/rating changes to prior impressions when identity is unambiguous, and evaluate aggregate usefulness without logging personal title history.

**Scout:** Scouts inspect SIMKL activity synchronization, ratings support in current data projection, sync transaction/cursor semantics and telemetry. Determine whether a SIMKL rating is currently stored and whether activity data can link to impressions without adding excess provider calls.

**Implement:** Backend worker adds optional outcome correlation only from already-synced data. Do not trigger a provider sync for each recommendation. Completion is an exposure/watch outcome, not a positive label. A user rating can be treated as a stronger outcome with explicit provenance. Metrics should aggregate feedback rate, positive/negative outcomes, and “not tonight” separately, without user IDs or title IDs in general-purpose logs.

**Review:** Reviewer checks sync quota use, transactional cursor correctness, duplicate activity handling, removals, data minimization, event retention and metrics cardinality. Use local provider fixtures and label them as fixtures. No live-provider claim without live verification.

**Fix:** Fix findings and repeat review until PASS.

**Document:** Dedicated docs agent updates library/sync, recommendation, feedback, privacy/metrics docs. Dedicated reviewer verifies that SIMKL-derived and direct-user evidence remain distinguishable.

**Commit:** Dedicated commit agent commits after review and docs review. This completes the plan.

**Acceptance:** Existing sync activity changes are used without per-card provider requests. Deletions/revisions are idempotent. A completed title is not automatically recorded as loved. Aggregate reporting distinguishes explicit feedback from provider-derived outcomes and contains no direct identifiers.

## Cross-slice execution rules

- The main agent acts exclusively as orchestrator. It delegates scouting, implementation, review, fixes, documentation and commits, and transfers accepted contracts between slices. It does not directly perform any of those roles.
- Each slice starts with one or more scout reports and ends with a reviewer PASS, documentation review, and a dedicated commit before the next slice begins.
- Reviewer must inspect the actual diff and run relevant gates. Fix loops continue until PASS. Implementers do not self-approve.
- Keep worker file ownership explicit and disjoint. If responsibilities share files, sequence the work.
- No deployment or public release is included.
