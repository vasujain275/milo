# Spoiler-aware conversations about what I’ve watched

**Status:** Proposed implementation plan  
**Depends on:** `01-beyond-trending.md`, `02-taste-memory.md`, `03-tonights-pick.md`, and `04-after-watching.md` in this directory. Implement in numeric order unless the orchestrator records an explicit dependency adjustment.

## Product outcome

Milo can discuss a movie, series, or anime at the point the user has actually reached, without revealing later events. It can ask what worked or missed, retain an explicit taste correction under the consent and editing rules established by Taste Memory, and offer one relevant next pick only when the user asks. It should feel like a thoughtful viewing companion with a concise, warm voice. It should not turn a conversation into a menu of choices.

“Spoiler-safe” is a product behavior with a server-side evidence boundary. Model instructions alone cannot establish how far the user has watched or guarantee that generated prose contains no spoiler. If progress is missing, ambiguous, or inconsistent, Milo asks a short clarification or stays at a high-level non-plot discussion. It does not guess.

## Current code reality

- The Flutter client has a saved conversation thread surface. It sends context consent, library consent, and `spoilers_allowed`; those controls have separate semantics.
- The conversation API currently reads only the authenticated account’s library projection when `library_consent` is true. The projection exposes media type, SIMKL ID, title, status, and update time. Current conversation logic treats `completed` and `watching` as watched for candidate filtering. It has a ready Next Up episode projection in a separate path, but this does not establish arbitrary partial progress for every title.
- Watched explicit title-search results may be supplied for factual discussion as `discussion_only`. Such candidates cannot become recommendation cards. Candidate IDs and cards are server-resolved, while model-generated prose can still be wrong.
- Saved threads persist user turns, completed replies, and cards. Recent thread context is included only when that turn opts into `context_consent`. Thread deletion and expiry remove active rows.
- Existing product docs say spoilers default off, inferred memory writes require approval, explicit statements and corrections are saved only when taste memory is enabled and the user clearly confirms the write, and profile/settings is the main view/edit/delete surface. This plan follows the exact consent and provenance contract in `02-taste-memory.md` rather than defining a separate write policy.

Read before implementation: `docs/CHAT_EXPERIENCE.md`, `docs/MEMORY_PLAN.md`, `docs/MEMORY_AND_RETRIEVAL.md`, `api/docs/conversation.md`, `api/docs/library.md`, `api/docs/episodes.md`, and the current Flutter saved-thread UI and repository. Recon scouts must verify paths and line references because this plan describes observed contracts, not an immutable file map.

## Shared contracts and boundaries

1. **Progress must have a source.** A progress boundary is one of: user-confirmed completion; user-confirmed episode/season reached; a current, account-scoped provider progress record with trustworthy coordinates; or an explicit user instruction to discuss freely. Library status `watching` by itself does not prove an episode boundary. `completed` can establish completion only when its current source is clear. The model never gets to invent or upgrade progress.
2. **Spoiler permission is scoped.** Default is no spoilers. Explicit permission applies to the current title/discussion and must not silently change future conversations. It does not imply taste-memory consent.
3. **Uncertainty reduces detail.** If title identity, adaptation, cut/version, anime season/episode numbering, release status, or progress mapping is uncertain, do not provide plot specifics beyond the verified boundary. Ask one useful question when needed. Do not make a false certainty claim.
4. **Separate facts from interpretation.** Server-verified catalog fields and progress evidence are distinguishable from user statements and model interpretation. Explicit statements use source `user_explicit` and corrections use `user_correction` only after Taste Memory is enabled and the user clearly confirms saving. Inferred preferences use `confirmed_inference` only after confirmation. A reflection or feedback event alone does not create a preference.
5. **One next pick maximum by default.** Post-watch discussion does not automatically recommend. When asked for a follow-up, call the shared recommendation contract from plans 01–03 and return one best fit with one concise reason and, if useful, one honest trade-off. Do not generate a ranked carousel. A deliberate “give me alternatives” request may use the explicit alternatives flow defined in Tonight’s Pick.
6. **Watching together remains session-scoped.** Any shared constraints from Tonight’s Pick can shape that session. The conversation must not write another person’s taste into the account owner’s profile. Linked profiles are outside this plan.
7. **Data minimization.** Do not send raw library history or full thread transcript to the model. Send only the exact title context, verified progress boundary, current-turn content, and recent context when opted in. Never include SIMKL credentials. Deletion follows thread and profile ownership/deletion rules already defined in source docs.

## Phases and slices

### Phase 0 — Establish spoiler and progress contract

#### Slice 0.1 — Audit provider progress and title identity

**Goal:** Establish which current SIMKL response fields can support safe progress for movies, shows, and anime, including actual season/episode coordinates and numbering variants. Identify catalog fields and provenance needed to distinguish adaptations, specials, remakes, and episode numbering systems. No implementation assumption may be based on a title status alone.

**Scout:** One scout maps the sync DTO, normalized library schema, episode/Next Up code, catalog search and tests. A second scout checks current official SIMKL documentation for exact progress semantics and reports source links, gaps, and rate/storage constraints. Both return file/line evidence, sample fixture shapes, and explicitly label unknown behavior.

**Implement:** No production implementation. A bounded worker writes a short evidence appendix in this plan or an agreed existing product doc only if the orchestrator requests it. No code changes.

**Review:** Reviewer checks source documentation and repository evidence, flags unsupported assumptions.

**Fix:** Scout/worker corrects each finding; reviewer repeats until PASS.

**Document:** Dedicated documentation agent records verified fields, exact semantics, and unresolved cases in the canonical API docs or this plan. Reviewer verifies documentation against sources.

**Commit:** Dedicated commit agent commits the documentation-only slice after approval. Proceed only after commit.

**Acceptance:** For each supported media type, the team can state whether exact progress is known, where it comes from, and what the safe fallback is. If evidence is unavailable for a class, that class defaults to ask/abstain.

### Phase 1 — Build trustworthy spoiler boundaries

#### Slice 1.1 — Resolve a discussion target and progress evidence

**Goal:** Give a conversation turn an optional exact typed title target and a server-owned progress context. Reuse the existing title-query and library-consent path. Do not trust a client-provided SIMKL ID or progress coordinate without validating it against the authenticated account and allowed catalog/provider data.

**Scout:** Scout maps stateless and saved-turn handlers, request DTO validation, catalog search, library data, Next Up projection, prompt assembly, migration conventions, and integration fixtures. Return exact current fields, ownership transactions, and test runner commands.

**Implement:** Worker A owns backend request/context resolution and validation. Worker B owns focused unit and integration fixtures for the agreed contract. Responsibilities must not overlap. Contract: a discussion context contains a typed server-resolved title key, title identity/version when known, `progress_state` (`unknown`, `partial`, `complete`, or `user_authorized_spoilers`), optional verified episode/season boundary with numbering scheme, evidence source, and spoiler scope. Do not expose provider internals or tokens. Reject invalid or cross-account context. Keep ordinary recommendation requests working without discussion context.

**Review:** Independent reviewer inspects diff, checks account isolation, progression source validation, existing route compatibility, and actual tests.

**Fix:** Worker(s) address findings. Repeat review and fixes until PASS.

**Document:** Dedicated doc agent updates `api/docs/conversation.md` and any affected `api/docs/library.md` or `api/docs/episodes.md`, plus `docs/CHAT_EXPERIENCE.md` only for changed user-visible behavior. Doc reviewer confirms DTO examples match implementation.

**Commit:** Dedicated commit agent commits this slice after code and documentation approval. Do not start 1.2 before commit.

**Acceptance:** Missing consent never reads the library. `watching` status alone cannot produce episode-level context. Unknown or mismatched anime numbering cannot be silently translated. A client cannot assert completion to bypass the server evidence rules. Existing conversation requests and saved-thread replay remain compatible.

#### Slice 1.2 — Server-enforced spoiler-safe prompt context and abstention

**Goal:** Enforce the spoiler boundary at response construction, not only through prompt instructions. Plot-specific facts may be returned only from an allowlisted, bounded source and only up to the validated progress boundary. Render those facts through server-owned templates. Model-generated plot prose is never returned as factual discussion; the model may provide non-plot conversational text. If no safe fact set is available, return a fixed non-plot response or one concise progress question. Card identities remain server-owned.

**Scout:** Scout traces prompt construction and output resolution, provider limits, model test doubles, watched `discussion_only` handling, and saved versus stateless flows. Return all prompt and response constraints that could regress.

**Implement:** Worker A owns prompt/context assembly and the server-side response gate/template renderer. Worker B owns deterministic tests and fixtures for movie complete/unknown, show episode boundary, anime numbering mismatch, explicit current-title spoiler consent, a fact beyond the allowed boundary, a missing/unverified source, and unsupported model output. When a plot-specific request has no verified fact set, discard model prose and return the fixed abstention or non-plot template; tests must assert the unsupported text is absent from the serialized response. Do not add a second autonomous model call. Context schema from 1.1 is the shared contract.

**Review:** Reviewer tests whether model-selected recommendation keys can include a discussion-only title, whether any plot text is generated when evidence is unknown, and whether model prose can override the permission boundary. Run tests independently.

**Fix:** Implementers resolve all findings and repeat review until PASS.

**Document:** Dedicated doc agent updates conversation prompt/data-boundary and fallback behavior in `api/docs/conversation.md`; documentation reviewer checks it against tests.

**Commit:** Dedicated agent commits the approved slice before Phase 2.

**Acceptance:** No model-generated plot-specific sentence reaches the client. Plot-specific response templates can use only verified, allowlisted facts at or before the server-validated boundary and only when current source terms permit that use. Unsupported or beyond-boundary facts are rejected. With unknown progress or no approved fact source, the serialized response contains only the fixed abstention/non-plot template or one concise progress question. Existing bounded model request, output, cancellation, rate, and card limits remain effective.

### Phase 2 — Make the conversation feel personal and useful

#### Slice 2.1 — Post-watch reflection and explicit memory handoff

**Goal:** Let the user say what they liked or disliked in ordinary language. Reflect it briefly and ask at most one follow-up when it materially changes the next pick. Explicit preferences flow into plan 02’s account-scoped, editable memory contract. Inferences require its approval path.

**Scout:** Scout maps memory proposal/write implementation from plan 02, consent UI state, saved-thread context rules, account deletion, and current chat turn persistence. Confirm prerequisite schema and route contracts are merged.

**Implement:** Worker A owns chat UI interaction and explicit memory proposal presentation using existing house patterns. Worker B owns backend validation and handoff to the approved Taste Memory API. They share a written payload contract and separate file ownership. No direct database writes from the client. A reflection can be kept only in the thread if user has not opted into durable taste memory.

**Visual evidence:** The UI worker runs the rendered app and inspects each changed conversation/proposal state. Capture labeled before/after screenshots for edited surfaces with repository-relative paths, device/emulator and viewport, theme, state, and synthetic fixture identity. Include spoiler-off, uncertain-progress, explicit-correction, and confirmation states where applicable, plus light/dark, large text/accessibility, and responsive layouts. The independent reviewer checks each image and context; fix and recapture until PASS before commit. Use no private account data and do not represent emulator evidence as physical-device testing.

**Review:** Reviewer checks that “I liked this movie” is not expanded into unsupported universal taste, explicit corrections are attributed to the user, inferred memories cannot persist without approval, and deleting memory/thread follows ownership semantics.

**Fix:** Implementers resolve review findings; repeat review until PASS.

**Document:** Dedicated docs agent updates `docs/CHAT_EXPERIENCE.md`, relevant memory doc, and `api/docs/conversation.md` if the API contract changed. A separate reviewer checks all examples and consent language.

**Commit:** Dedicated agent commits after review and doc approval.

**Acceptance:** User can correct Milo in natural language and see what was saved, if anything. Profile memory stays inspectable, editable, and deletable via plan 02. No durable preference write happens merely because a model inferred one.

#### Slice 2.2 — One personally grounded next pick on request

**Goal:** When asked “what next?”, return one pick from the shared catalog/ranker and Tonight’s Pick contracts. Explain the match using one supported remembered preference or a direct user statement, plus a trade-off only when useful. Never expose additional options by default.

**Scout:** Scout verifies the merged ranking interface and its evidence fields in plans 01–03, current card limit/DTO, feedback impression contract from plan 04, and Flutter rendering/handoff paths. Report gaps before implementation; do not invent a duplicate scoring system.

**Implement:** Backend worker integrates the conversation intent with the common recommendation service and records an impression using plan 03/04’s agreed contract. Client worker renders exactly one default card and preserves the user’s ability to reject/refine it. They own separate backend/client paths. If one dependency is not merged, implement only after the main orchestrator has transferred its approved contract.

**Visual evidence:** The client worker runs the rendered app and inspects the one-card result, no-fit, uncertainty, rejection, and refinement states changed by this slice. Capture labeled before/after screenshots for edited surfaces with repository-relative evidence paths, device/emulator and viewport, theme, state, and synthetic fixture identity. Cover light/dark, large text/accessibility, and narrow/wide layouts where applicable. The independent reviewer verifies every image and context; fix and recapture until PASS before commit. Use no private account data and do not describe emulator evidence as physical-device testing.

**Review:** Reviewer checks identity grounding, excluded/watched filtering, spoiler-safe synopsis/reason, impression idempotency, and that shared-watch constraints remain session-only. Review actual UI for choice count and usability.

**Fix:** Workers address findings and repeat review until PASS.

**Document:** Dedicated doc agent updates chat and API docs; doc reviewer ensures rationale claims only fields the ranker actually supplied.

**Commit:** Dedicated agent commits approved changes. This is the final implementation slice in this plan.

**Acceptance:** Recommendation is optional, one-card by default, based on the shared ranker, and accompanied by a concise supported reason. If catalog evidence or taste memory is insufficient, Milo says so briefly and asks a single useful constraint question instead of fabricating personalization.

## Cross-slice integration and gates

The orchestrator executes each slice in order and carries forward only reviewed contracts and commit IDs. Each slice has disjoint worker ownership. The main orchestrator only scouts by delegating, supplies context, coordinates agents, tracks dependencies, invokes review/fix loops, and advances slices. It does not implement, review, fix, document, or commit.

For API slices, use actual repo gates from `api/Taskfile.yaml`: `task sqlc:generate` and verify no generated diff, `task test`, then `task lint`. Use the documented disposable PostgreSQL fixture for integration tests. For Flutter slices, run `flutter analyze` and `flutter test` from `app/`. Report any environment-dependent device journey separately. A reviewer runs the relevant gates independently; do not claim a gate passed without output evidence. No deployment or public release is part of this plan.

Fixture matrix must include: complete movie, unknown movie progress, partial show with verified episode boundary, watching show with no exact boundary, anime with verified numbering, anime with mismatched/ambiguous numbering, explicit current-turn spoiler permission, revoked/missing library consent, another account’s title ID, deleted thread, explicit taste correction, inferred preference requiring approval, no catalog candidate, and a one-card next-pick request. Use local fixtures; do not imply live provider or physical-device verification.

## Explicitly deferred

- Linked household taste profiles or negotiation between participants.
- Automatic extraction of plot facts from unverified sources, episode transcripts, or user activity.
- A global semantic transcript memory or graph database.
- Autonomous multi-turn questioning. Keep to one clarification when materially required.
- Multiple recommendation cards in the ordinary post-watch flow.
- External memory-provider adoption.

## Completion criteria

The experience is complete when every slice is individually committed after PASS review and documentation approval; the full fixture matrix and relevant gates have evidence; default spoiler behavior works under unknown and partial progress; explicit memory corrections follow the Taste Memory rules; and a requested next pick uses the shared ranking pipeline with one card and a verifiable personal rationale.
