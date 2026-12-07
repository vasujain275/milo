# Taste Memory — Milo remembers what makes a recommendation fit

**Status:** Implementation plan, not current runtime behavior  
**Depends on:** `01-beyond-trending.md` shared candidate/ranking contract  
**Primary user outcome:** Milo can explain and improve a pick using a small, inspectable record of what the user explicitly likes and avoids.

## Product contract

The user controls whether durable taste memory is enabled. On first enable, Milo can use SIMKL library ratings and statuses as behavioral evidence, subject to the existing library-consent flow. Explicit statements such as “I love slow mysteries” may be saved after clear user confirmation. Inferences from watch behavior require confirmation before persistence. “Not tonight” and other temporary constraints remain session-only.

Memory must be account-scoped, editable, deletable, and attributable to its source. An explicit correction takes precedence over an inferred signal. A title completion is not treated as proof of enjoyment. User ratings are stronger evidence. The ranker receives only compact, relevant preference records and their evidence labels. This plan does not introduce a graph database, embedding provider, or raw transcript index.

## Existing code and constraints

- `api/internal/auth/recommendations.go` ranks shared trending candidates from the authenticated user’s library snapshot. The preceding plan owns the shared candidate/ranker contract.
- `api/internal/auth/conversation.go` requires explicit `library_consent` before reading library signals. Preserve this boundary and keep taste-memory consent distinct.
- `api/internal/auth/conversation_threads.go` persists account-owned threads and turns. `api/internal/adapters/postgres/migrations/00009_conversation_threads.sql` establishes account-scoped foreign keys and cascade deletion.
- `api/internal/adapters/postgres/migrations/00004_simkl_library.sql` defines the account-scoped SIMKL library projection. Do not overload provider-owned library rows with Milo-authored preferences.
- Every API behavior change requires its matching `api/docs/` module doc update in the same slice. Read `api/docs/README.md` and `api/docs/TEMPLATE.md` before implementation.
- API gates from `api/`: `task sqlc:generate` with no generated diff, `task test`, and `task lint`. Flutter gates from `app/`: `flutter analyze` and `flutter test`.

## Proposed preference record contract

The implementer scout must inspect current schema version, query conventions, account deletion and settings surfaces before finalizing names. The minimum logical record is:

| Field | Meaning |
|---|---|
| Account ID | SIMKL account owner, enforced by database constraints and every query predicate |
| Preference ID | Stable UUID used for edits and deletion |
| Scope and key | Small allowlisted vocabulary such as genre, tone, pacing, runtime, language, format, and explicit avoidances |
| Value | Validated bounded value, with negative/avoidance semantics explicit |
| Source | `user_explicit`, `user_correction`, or `confirmed_inference`; provider-derived ratings remain evidence and are not presented as user statements |
| Evidence reference | Optional typed title ID or originating conversation/feedback ID, never an unbounded transcript blob |
| Confidence and timestamps | Confidence only for approved inference; created/updated timestamps for recency and editing |

Uniqueness must prevent duplicate active `(account, scope, key, normalized value)` records without preventing a preference update. All API mutations are owner-scoped and validated. Hard deletion removes the preference and content-bearing evidence owned by the feature. Account deletion must cascade. No cross-account retrieval is permitted.

## Phases and slices

### Phase 1 — User-controlled taste facts

#### Slice 1.1 — Preference schema and account-scoped API

**Deliverable:** Small validated persistence model, authenticated read/create/update/delete API, migration and focused tests. This slice may expose the API before any inference writes exist.

**Scout:** One or more scouts inspect migration/version guards, SQLC patterns, auth/session handling, member/account deletion behavior, Flutter settings/profile surfaces, and existing API docs. Report exact files, schemas and gates. Confirm whether ratings are present in the current projection or only fetched in the provider sync response. Do not assume either.

**Implement:** Worker A owns migration, SQL queries and generated SQLC artifacts through the documented generation command. Worker B owns handlers, request validation and API tests. Their file ownership must be disjoint. If a second worker is unnecessary, assign one worker. Both receive the scout report and this data contract.

**Review:** Reviewer checks migration safety and rollback, account isolation, validation, bounded payloads, hard-delete behavior, and tests against the actual diff. Reviewer independently runs targeted tests and relevant API gates.

**Fix:** Route every finding to a fixer with the precise finding and owned files. Repeat review and fix until reviewer reports PASS. No slice advances on NEEDS_FIX.

**Document:** Dedicated documentation agent updates the matching API module doc and `api/docs/README.md` module map if needed. If behavior changes documented product/schema contracts, update the relevant `docs/SCHEMA.md`, `docs/AUTH.md`, or `docs/ARCHITECTURE.md`. A separate reviewer checks docs against code and migration.

**Commit:** Dedicated commit agent commits only the accepted slice files after review and documentation review. Record the commit SHA and actual gate outcomes. Then proceed to Slice 1.2.

**Acceptance:** Authenticated user can create, list, edit, and hard-delete only their own taste preferences. Cross-account IDs return the established not-found/authorization behavior without leaking record existence. Invalid scope/value/source is rejected. SQLC generation has no unexplained diff. Migration up/down and integration tests preserve unrelated account data.

#### Slice 1.2 — Settings surface and explicit memory controls

**Deliverable:** Flutter taste-memory settings surface, consent toggle, preference list/edit/delete, and clear empty/error/loading states. It must explain that provider history, explicit saved preferences, and session-only context have different scopes.

**Scout:** Scouts inspect settings navigation, app repository/provider conventions, API client generation/manual DTO patterns, localization and widget tests. Identify existing account deletion and consent UI so this feature does not create conflicting controls.

**Implement:** Flutter worker owns UI, state and widget tests. API worker is allowed only if Slice 1.1 reveals a required contract mismatch, and must not edit Flutter-owned files. Pass the exact Slice 1.1 API contract to the worker.

**Visual evidence:** The Flutter worker must run the rendered app and inspect every changed screen state. Capture labeled screenshots before and after edits where a screen is modified, recording repository-relative evidence paths, device/emulator and viewport, theme, state, and fixture identity. Cover light/dark, large text/accessibility, and narrow/wide layouts where applicable. Use synthetic accounts and titles only. The independent reviewer inspects the images and recorded context; fix and recapture until PASS before commit. Emulator evidence must not be described as physical-device testing.

**Review:** Reviewer checks navigation, accessibility, consent default/off behavior, user-visible deletion confirmation, loading/error states and widget tests. Run `flutter analyze` and `flutter test`.

**Fix:** Fixer addresses each finding; repeat review until PASS.

**Document:** Dedicated docs agent updates user-facing memory/taste docs and any API module docs affected by final behavior. Dedicated reviewer confirms the consent and deletion descriptions match the implementation.

**Commit:** Dedicated commit agent commits the accepted UI and documentation slice before Slice 1.3.

**Acceptance:** User can enable/disable durable taste memory, inspect and edit preferences, and delete one or all saved preferences. Disabled memory is neither retrieved nor written. Existing library sync and normal SIMKL tracking continue to work.

#### Slice 1.3 — Explicit statements and corrections

**Deliverable:** Conversation can propose/save clearly stated taste preferences only under enabled taste consent. Ambiguous or inferred preferences are phrased as a confirmation question. A correction updates the relevant existing preference and source provenance.

**Scout:** Scouts inspect conversation request schema, model prompt/output validation, action proposals, thread persistence/expiry, turn idempotency, consent flags, and conversation integration fixtures. Identify the smallest deterministic extraction seam and provider boundary.

**Implement:** Worker A owns backend extraction/persistence orchestration and tests. Worker B owns prompt/schema changes only if needed, with no overlapping backend files. The worker must persist only validated allowlisted facts. Turn retries must not duplicate preference writes. If a user edits or deletes a preference, subsequent retrieval reflects it immediately.

**Visual evidence:** If the slice changes conversation or memory-confirmation UI, the UI worker runs the rendered app and inspects every changed state. Capture labeled before/after screenshots for edited surfaces with repository-relative evidence paths, device/emulator and viewport, theme, state, and synthetic fixture identity. Include explicit-save, correction, inferred-preference confirmation, and memory-disabled states where applicable; cover light/dark, large text/accessibility, and narrow/wide layouts. The independent reviewer verifies every image and context; fix and recapture until PASS before commit. Use no private account data and do not describe emulator evidence as physical-device testing.

**Review:** Reviewer verifies prompt injection resistance, consent enforcement, idempotency under turn retry, explicit-versus-inferred provenance, correction precedence, deletion propagation and account isolation. Run integration tests with local model fixtures. Do not claim live model quality from fixtures.

**Fix:** Fix findings and repeat review until PASS.

**Document:** Dedicated docs agent updates `api/docs/conversation.md`, the taste-memory API doc, and relevant product memory docs. Documentation reviewer checks all claims and file references.

**Commit:** Dedicated commit agent commits accepted code, tests, migrations if any, and docs. Proceed to Phase 2 only after commit.

**Acceptance:** Explicit “I love X” can be saved only when memory is enabled and the statement is clear. Any inferred preference is confirmation-first. Correcting “I like mysteries” to “I like fair-play mysteries” replaces/refines the active fact and records correction provenance. Replaying the same turn does not create duplicates.

### Phase 2 — Taste-informed ranking

#### Slice 2.1 — Feed compact preferences into the shared ranker

**Deliverable:** Shared ranker consumes relevant active preference records through the typed contract established by `01-beyond-trending.md`. User-facing reasons identify the actual preference evidence used without overstating certainty.

**Scout:** Scouts inspect the accepted shared ranking contract, current recommendation and conversation callers, query plans and privacy boundaries. Confirm whether preference retrieval can be bounded in one indexed account-scoped read.

**Implement:** Backend worker owns retrieval and deterministic score composition. Add no persistent raw prompt copy. An explicitly marked hard avoidance can filter a candidate; soft dislikes or uncertain signals reduce rank. The result must expose stable evidence IDs/reason keys to downstream UI while omitting private raw evidence quotes unless user-visible and consented.

**Review:** Reviewer checks account scoping, disabled-memory behavior, missing metadata behavior, conflict policy, score stability, constraints ordering, stable ties and regression tests. Run recommendation/conversation tests and API gates.

**Fix:** Fixer resolves every review finding and returns for another review until PASS.

**Document:** Dedicated docs agent updates `api/docs/recommendations.md`, `api/docs/conversation.md`, and taste-memory docs. Documentation reviewer checks evidence-to-reason accuracy.

**Commit:** Dedicated commit agent commits the accepted slice before Slice 2.2.

**Acceptance:** With memory off, rankings match the shared ranker’s no-memory behavior. With memory on, applicable explicit preferences affect candidate ordering and explanations. Unknown metadata is treated as unknown, not as a match. Existing candidates and typed IDs remain valid.

#### Slice 2.2 — Learning quality and memory health

**Deliverable:** Privacy-safe aggregate metrics that show whether taste memory improves useful ranking, without logging preference content or title-level personal history into general logs.

**Scout:** Scouts inspect the existing telemetry/logging policy, metrics stack and test infrastructure. Establish whether aggregate events are already supported and what data can be retained.

**Implement:** Worker adds only bounded events/counters needed to measure memory enabled state, memory retrieval count, empty retrieval, reason usage, and feedback outcome linkage. Never include preference value, evidence quote, user prompt, or raw candidate payload in logs. Prefer aggregate counters over a new analytics dependency.

**Review:** Reviewer checks data minimization, cardinality, retention, account identifiers in telemetry, and tests. Confirm metric names do not encode user/title identity.

**Fix:** Iterate review/fix until PASS.

**Document:** Dedicated docs agent updates the observability and memory docs. Documentation reviewer checks recorded fields and retention against implementation.

**Commit:** Dedicated commit agent commits the accepted slice.

**Acceptance:** Operators can compare recommendation outcomes with taste memory on/off at aggregate level, and logs contain no preference content or direct personal watch history.

## Cross-slice execution rules

- The main agent acts only as orchestrator. It delegates every scout, implementation, review, fix, documentation, and commit action. It may transfer context, coordinate dependencies, and check delegated results but must not directly perform those roles.
- Every slice has a distinct accepted commit before the next slice starts. No implementation begins before scout context is passed to workers.
- Worker responsibilities and owned files are written in the task brief. Overlapping ownership requires sequential slices, never concurrent editing.
- The orchestrator verifies that the reviewer actually inspected the diff and ran the assigned gates. The implementer cannot self-approve.
- Do not deploy, publish, or imply public release as part of these slices.
