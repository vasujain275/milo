# Feature plan: Pick for tonight

**Status:** Ready for orchestrated implementation after plans 01 and 02 are accepted  
**Product decision:** Solo-first. “Watching together” adds constraints for one session and never updates either person's taste profile.  
**Owner:** Main orchestrator only. The main agent delegates every scout, implementation, review, fix, documentation, and commit task.  
**Dependencies:** `01-beyond-trending.md` provides the shared candidate/ranking contract. `02-taste-memory.md` provides optional, user-controlled taste inputs. This plan owns the Tonight flow, session constraints, and recommendation impression IDs consumed by `04-after-watching.md`.

## Outcome

A user can ask Milo to choose one thing they can enjoy tonight, provide practical constraints, receive a grounded pick with a concise reason and trade-off, and quickly refine or replace it. The default experience works for one person. A “watching together” toggle lets a solo user describe the group's shared constraints without creating linked accounts or changing personal taste.

The experience should reduce decision time and earn trust by saying why a title fits, showing when a constraint is unknown, and letting the user correct the pick. It must not claim certainty or invent title facts.

## Current implementation facts

- `GET /api/v1/recommendations` in `api/internal/auth/recommendations.go` currently ranks the process-cached SIMKL trending sections against the account library. It returns up to 12 items with reason and source/library freshness.
- The ranker currently sorts primarily by counts of completed/watching items per media type. `api/docs/recommendations.md` is its code-level contract.
- Discovery and recommendations are called from `app/lib/features/discovery/data/discovery_repository.dart`. `app/lib/features/instance/data/instance_api.dart` owns API request methods. Discovery UI is in `app/lib/features/discovery/presentation/`.
- Chat sends request text, history, context consent, and library consent through `app/lib/features/conversation/data/conversation_repository.dart`. Conversation screen state and cards live in `conversation_thread_screen.dart`.
- Backend conversation candidate assembly lives in `api/internal/auth/conversation.go`, with behavior documented in `api/docs/conversation.md`.
- Repo rules require matching `api/docs/` updates for Go, SQL, or query changes. Read `api/docs/README.md` and `api/docs/TEMPLATE.md` before API edits.

## Product contract

### User flow

1. A clear **Pick for tonight** entry point opens a focused flow from the home/chat surface. It should not require learning a new chat syntax.
2. Ask at most one high-value question when a missing answer would materially change the pick. Initial controls are **time available**, **movie / series / anime / surprise me**, and **solo / watching together**, with sensible remembered/default values when available. Mood is optional plain language. Do not force every user through a questionnaire.
3. Time is a hard constraint only when verified runtime/episode metadata supports it. For episodic series, let the user choose “one episode” or “a few episodes”; do not infer episode runtime when absent. Treat unavailable facts as unknown and do not promise a fit.
4. Return one top pick, one concise personal reason, and one easy primary action. Keep the trade-off and **Why this?** evidence available without crowding the first view. Alternatives appear only after **Show me more**. Provide **Try another**, **Adjust constraints**, and **Not for me** actions. The latter's durable learning belongs to plan 04 and must not block choosing another title.
5. If catalog/profile/provider data is unavailable or stale, provide a clear degraded state and a working retry/relax-constraints path. Do not fabricate a personalized explanation. If no verified candidate satisfies hard constraints, say so and offer to widen a constraint.
6. Following a pick may open the existing title detail or SIMKL URL. Do not automatically add to watchlist, mark watched, or mutate SIMKL state.

### Watching together

- This is an ephemeral mode on a single account, with fields such as number of viewers, shared time limit, content limits the user chooses to specify, and a free-text “something everyone might enjoy” prompt.
- Do not ask for another viewer's account or import their library in this plan.
- Personal taste can contribute only if the signed-in user has enabled taste use. Explain that shared constraints are session-only. They must never be persisted as taste evidence, inferred profile, or post-watch feedback about the group.
- Feedback in this mode is attached to the current recommendation impression and marked `group_session`. Group feedback may affect only that session and never creates or updates the signed-in user's durable taste profile. Personal feedback requires a separate solo impression and the normal plan 02 consent/write rules.

### Recommendation quality and trust

- Reuse the common ranking/candidate service defined by plan 01. Do not implement a second scoring algorithm in Flutter or a chat-only ranker.
- Pass stable typed title identity (`media_type`, canonical provider ID) end-to-end. Never identify an item by title string alone.
- Candidate evidence and constraint match must be explicit in the ranking contract. Hard constraints filter candidates before soft personalization. Unknown metadata cannot satisfy a hard constraint.
- Personal taste, when enabled and available, is one input with provenance. Session mood and together-mode constraints are request-scoped, not profile writes.
- The explanation must be generated only from returned, verified evidence and profile evidence. It must identify the actual fit dimensions, not merely say “based on your taste.”
- Keep the result deterministic for a fixed candidate snapshot, taste snapshot, and session constraints. Stable tie breaking is required.

## API and persistence contracts

Plan 01 owns the shared ranker request/response types. Before implementation, its scout must align the exact contract with this plan and plan 02. At minimum, the Tonight caller must be able to supply:

```json
{
  "media_types": ["movie", "show", "anime"],
  "constraints": {
    "available_minutes": 90,
    "episode_count": 1,
    "mood": "light but not silly",
    "together": true,
    "viewer_count": 2,
    "content_limits": []
  },
  "use_taste_profile": true
}
```

The actual route and wire format should follow existing API conventions. Treat omitted optional values distinctly from explicit empty values. Validate bounds and enum values at the API boundary. Avoid storing ephemeral constraints in conversation history by default. The response must contain:

- Unique recommendation `impression_id` for each generated result set, and a stable typed ID for each candidate.
- Candidate cards with title metadata, concise reason, verified evidence references, constraint match/unknown fields, and source freshness.
- A bounded result set, initially one featured title plus at most two alternatives.
- Enough opaque candidate identity/evidence references to support feedback in plan 04 without exposing sensitive profile internals.
- No SIMKL credentials or private library rows in the response.

Whether impression rows require durable storage is resolved with plan 04. Plan 03 must specify owner, expiry/retention, account scoping, idempotency, and deletion semantics for the shared impression contract. Never log raw mood/free-text constraints in ordinary request logs. The plan 04 feedback endpoint must reject impression IDs belonging to a different account and tolerate duplicate retries.

Use the existing library snapshot and SIMKL sync. A Tonight request must not trigger a full upstream sync. Apply profile and catalog freshness from the shared plans. If the current library is stale, use it with a visible/structured freshness signal where relevant; do not silently overstate personalization.

## Out of scope

- Linked household accounts, collaborative voting, or importing another viewer's SIMKL history.
- Streaming platform availability, price, or playback launch links unless already provided by a verified existing integration.
- Autonomous SIMKL watchlist/watched writes.
- Building a graph database, external memory provider, or new model abstraction.
- Guaranteeing that a user will love a recommendation. Measure and improve the experience instead.

## Phase 0: Contract alignment and baseline

### Slice 0.1: Verify shared contracts and product states

**Scout:** Inspect plan 01/02 drafts, current `recommendations.go`, `conversation.go`, API docs, discovery/conversation repositories and screens, title-detail routing, migrations and fixtures. Report concrete route/types, account session boundaries, metadata availability, and all loading/empty/error states. Identify exact owners for impression persistence and shared ranker fields.

**Implement:** One worker updates this plan or proposes a short contract addendum only if exact cross-plan names differ. A second worker independently checks user flow against current app navigation. No production code in this slice.

**Review:** Reviewer checks dependency order, identity, account isolation, consent behavior, and whether every UI state can be expressed by the shared API contract.

**Fix:** Route findings to a bounded fixer. Repeat reviewer/fixer until PASS.

**Document:** Dedicated documentation agent aligns plan 01/02/03/04 contract references and records the accepted exact shared request/response and impression semantics. Reviewer verifies cross-links and names.

**Commit:** Dedicated commit agent commits only accepted planning-document changes. Do not start Phase 1 before the plans agree.

**Acceptance:** All wire fields and data ownership are unambiguous. Together-mode constraints are request-only. Plan 04 can accept impression IDs produced by this flow.

## Phase 1: Useful deterministic Tonight flow

### Slice 1.1: Add backend Tonight request using the shared ranker

**Scout:** Inspect API route registration, request decoding/validation helpers, shared ranker from plan 01, taste-profile read contract from plan 02, current library/discovery snapshot code, migrations, auth integration tests, and `api/docs/README.md` plus `TEMPLATE.md`. Return exact paths and test-fixture strategy.

**Implement:** Worker A owns the authenticated bounded Tonight endpoint and its request validation. Worker B owns impression persistence/IDs only if plan 04's shared contract requires a database record. Their file ownership must not overlap. Reuse existing PostgreSQL/account-scoped patterns. Hard filters run before soft ranking. Persist only the minimal impression/candidate/evidence snapshot needed for feedback, with account ownership, retention, cleanup/deletion behavior, and retry-safe creation. No SIMKL provider call per request.

**Review:** Reviewer validates authorization, IDOR resistance, typed identity, input limits, unknown metadata behavior, deterministic ranking, together-mode non-persistence, query bounds, and response freshness/provenance. Run targeted integration tests.

**Fix:** Assign each finding to a fixer owning the affected files. Repeat review and fix until PASS.

**Document:** Dedicated agent updates the matching `api/docs/` module doc, `api/docs/README.md` mapping if needed, and architecture/schema docs only when their described behavior changes. A second reviewer verifies docs against code and fixtures.

**Commit:** Dedicated agent commits the complete backend slice after PASS and documentation review. Proceed only after commit SHA is reported.

**API gates:** From `api/`, run `task sqlc:generate` and verify no generated diff unless SQL changes require generated code, then `task test`, `task lint`. Use the documented disposable PostgreSQL integration setup. Never claim a gate passed without output.

**Acceptance:** Authenticated valid requests return a bounded set and a unique impression ID; invalid constraints produce the established validation error shape. Every card has a typed ID and evidence-backed reason. Hard constraints reject unknown facts. No provider sync occurs on the request path. A together request does not write to personal taste. Duplicate requests can produce distinct impressions while feedback retries against one impression are idempotent per plan 04.

### Slice 1.2: Build the Tonight screen and request client

**Scout:** Inspect app routing/home shell, discovery cards, conversation entry/handoff, repository provider patterns, title detail navigation, theme controls, accessibility conventions, and widget tests. Record exact existing session model and error presentation.

**Implement:** Designer/worker A builds the focused Tonight UI with only the fields above and progressive disclosure. Worker B wires typed request/response parsing and endpoint call in the existing API/repository layers. Keep separate ownership of presentation and data files. Preserve all existing discovery behavior and title card actions. Render one primary recommendation, up to two on demand, with “Why this?”, reason/evidence, uncertainty, and trade-off. Add visible refine/retry states and avoid silent fallback to a fabricated result.

**Visual evidence:** The UI worker runs the rendered app and inspects every changed state. Capture labeled before/after screenshots for edited surfaces, recording repository-relative evidence paths, device/emulator and viewport, theme, state, and synthetic fixture identity. Cover light/dark, large text/accessibility, and narrow/wide layouts where applicable. The independent reviewer inspects each image and its context; fix and recapture until PASS before commit. Use no private account data and do not describe emulator evidence as physical-device testing.

**Review:** Reviewer checks visual flow at narrow/mobile sizes, semantic labels, keyboard/screen-reader access, consent clarity, loading/error/empty behavior, typed ID parsing, and that the screen never presents together-mode inputs as durable profile controls.

**Fix:** Resolve findings with a fixer and repeat independent review until PASS.

**Document:** Dedicated doc agent updates the screen implementation docs, screen index and product flow doc (`docs/CHAT_EXPERIENCE.md` or related screen docs) as appropriate. A reviewer checks docs/UI/API behavior agree.

**Commit:** Dedicated commit agent commits accepted UI/client/docs slice before next slice.

**App gates:** From `app/`, run `flutter analyze` and `flutter test`. Run focused widget tests first and report emulator-dependent checks separately.

**Acceptance:** User can start a Tonight pick from the primary home/chat surface, submit constraints, view a justified pick, request alternatives, refine or retry, and open existing title details. Error/offline and no-fit states offer an actionable next step. Existing Discover and chat flows still work.

## Phase 2: Personal fit and low-friction refinement

### Slice 2.1: Add session refinement without profile pollution

**Scout:** Inspect plan 02's consent/profile read semantics, conversation history/context handoff contract, current chat request and candidate card model, and impression data shape. Identify how the selected result is retained across “make it lighter/shorter/more like X” refinement.

**Implement:** One worker adds bounded refinement requests referencing the prior impression and typed selected candidate. Another worker adds UI controls for chips plus free-text refinement. Refined requests preserve hard constraints unless user edits them and produce a new impression ID linked to the prior result. Treat mood text as ephemeral. Only explicit preference corrections flow through plan 02's approved memory write path. Do not send unbounded full chat transcript to the ranker.

**Visual evidence:** The UI worker runs the rendered app and inspects every changed refinement state. Capture labeled before/after screenshots for edited surfaces with repository-relative evidence paths, device/emulator and viewport, theme, state, and synthetic fixture identity. Cover light/dark, large text/accessibility, and narrow/wide layouts where applicable. The independent reviewer verifies each image and context; fix and recapture until PASS before commit. Use no private account data and do not describe emulator evidence as physical-device testing.

**Review:** Reviewer tests state transitions, stale impression references, authorization, input validation, explicit vs inferred memory semantics, and that repeated refinements remain bounded.

**Fix:** Fixer resolves each finding and review/fix repeats until PASS.

**Document:** Dedicated agent documents refinement wire behavior, screen behavior, and relevant API module docs. Documentation reviewer checks both.

**Commit:** Dedicated agent commits accepted slice before proceeding.

**Acceptance:** “Shorter”, “less scary”, and “more like [title]” update only this session's constraints unless the user explicitly saves a preference. Refined suggestions are reproducible against their recorded inputs and get their own feedback-capable impressions.

## Phase 3: Watching together and polish

### Slice 3.1: Together-mode session constraints

**Scout:** Review implemented personal taste gating, ephemeral request lifecycle, impression schema, feedback plan 04, and privacy/logging behavior. Check app navigation for accidental profile persistence.

**Implement:** Worker A handles group-size/shared constraint validation and backend ranking behavior. Worker B adds a compact “Watching together” mode and explicit session-only explanation in UI. Keep inputs minimal and avoid linking accounts. Mark resulting impression as group/session context for plan 04.

**Visual evidence:** The UI worker runs the rendered app and inspects solo-to-together entry, active shared constraints, result, no-fit, and return-to-solo states. Capture labeled before/after screenshots for edited surfaces with repository-relative evidence paths, device/emulator and viewport, theme, state, and synthetic fixture identity. Cover light/dark, large text/accessibility, and narrow/wide layouts where applicable. The independent reviewer verifies each image and context; fix and recapture until PASS before commit. Use no private account data and do not describe emulator evidence as physical-device testing.

**Review:** Reviewer verifies no co-viewer identity/library data collection, no session constraint writes to taste storage, impression feedback scope preserved, privacy-safe logs, and successful solo path unchanged.

**Fix:** Fixer resolves all findings; repeat review/fix until PASS.

**Document:** Dedicated agent updates privacy/data-flow documentation, module docs, and user-facing screen docs. Reviewer validates documented storage against schema and runtime.

**Commit:** Dedicated commit agent commits after PASS and docs review.

**Acceptance:** The signed-in user can enable together mode, give shared constraints, receive a fit-aware recommendation, and end the interaction without any co-viewer account or taste mutation. The UI states that group constraints apply to this pick only.

### Slice 3.2: Quality evaluation and release readiness

**Scout:** Inventory available local fixtures, current recommendation integration coverage, candidate evidence sources, and product telemetry conventions. Identify privacy-safe outcome metrics and a small representative test set covering movies, episodic series, anime, sparse histories, and missing metadata.

**Implement:** Worker adds a deterministic offline evaluation fixture set and targeted tests for hard constraint satisfaction, typed identity, tie stability, explanation/evidence agreement, stale profile/library, empty candidate pool, provider unavailability, and solo/group isolation. Another worker adds only the agreed privacy-safe aggregate telemetry if an existing telemetry pattern is available. No raw prompts or personal taste values in analytics.

**Review:** Reviewer independently checks metrics for consent and data minimization, test coverage, accessibility, and failure paths. Compare against the existing trending ranker on held-out fixtures. Do not claim real-world quality from synthetic fixtures.

**Fix:** Resolve review findings and repeat until PASS.

**Document:** Dedicated agent updates relevant QA docs and API/app feature docs with verified fixture results, marking local-fixture checks separately from live SIMKL/provider and physical-device verification.

**Commit:** Dedicated commit agent commits after final PASS and documentation verification.

**Acceptance:** Gates pass with evidence. The feature can be exercised end-to-end using local fixtures without live-provider dependency. Remaining live/provider/device checks are explicitly tracked.

## Shared execution rules

- Every slice uses named scout, implementer, reviewer, fixer, documentation, documentation reviewer, and commit agents. The main agent only orchestrates and transfers context. It never edits, scouts, reviews, fixes, documents, or commits.
- Scouts report exact files/lines, established contracts, dependencies, and unknowns before implementation. Worker briefs include those findings and assign disjoint files. No worker silently changes shared contracts.
- Review is independent. Any NEEDS_FIX finding routes to a fixer, followed by another reviewer pass. Do not advance until PASS.
- Documentation is part of each slice and is reviewed against the completed diff. Commit only the accepted slice, with a focused message. Do not commit unrelated work.
- Follow repository gates and state actual results. No deployment or public release is part of this plan.
- Keep each implementation slice small enough to review. If a dependency contract is missing, pause that slice and have the orchestrator resolve it with the preceding plan owner.

## Mobile presentation and interaction acceptance

The first result screen should answer “what should I watch?” without making the user compare a grid. Use this hierarchy on a narrow phone:

1. A compact Tonight header with an editable time/media constraint summary and a clear **Adjust** action.
2. One featured title card with poster when available, title, year, media type, and one primary **Open title** action.
3. One short, specific reason grounded in profile evidence and verified catalog fields. For example, “You rated *Frieren* highly, and this has the same verified episodic fantasy genre.” If the only evidence is session mood, say “Fits your lighter-mood request,” not “You always love this.”
4. A compact **Why this?** disclosure for evidence and a visible trade-off or unknown fact when it affects the choice.
5. Secondary actions in this order: **Try another**, **Adjust**, **Show alternatives**, then feedback. Alternatives remain collapsed until requested.

Keep loading, no-fit, stale-data, offline, and retry states inside the same flow. A no-fit state names the constraint that removed candidates and offers one-tap relaxation. Unknown runtime must be labeled unknown and cannot be phrased as satisfying a time limit. If taste is disabled or absent, use a neutral “Picked from titles that fit tonight’s constraints” rationale without invented personal history. Avoid skeletons that resemble a confirmed title, and never reuse a stale impression's feedback action after refinement.

Use existing Flutter theme, typography, and components. Each control needs a visible label, adequate tap target, logical focus order, screen-reader semantic name/state, and text contrast. Poster is decorative when the title is adjacent and must not duplicate its accessible label. Communicate loading and result changes with an accessible live status. Do not encode fit, warnings, or feedback state by color alone. Verify narrow-screen text wrapping, large text scaling, keyboard navigation where supported, and reduced motion.

Widget fixtures must cover a user with an explicit preference and one matching title, a cold-start user with no personal evidence, missing runtime under a time constraint, a stale catalog result, no candidate meeting hard constraints, together mode, and a failed request with retry. Assert the first view contains one pick and no alternative grid, profile evidence is named only when present, unknown facts remain unknown, and the main action remains reachable at large text scale. These fixtures are local test data and must not imply live SIMKL or device verification.

## Success measures

Use aggregate, consent-appropriate measurement after launch: time from opening Tonight to choosing a title, satisfaction with the choice, proportion of hard constraints satisfied, alternative/refinement rate, chosen-pick follow-through when available, positive/negative feedback rate, and repeat usage. Segment by candidate media type and sparse vs established history. Avoid optimizing click-through alone. Establish a baseline and review with real users before changing ranking weights.
