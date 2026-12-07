# Beyond Trending — candidate catalog and recommendation ranking

**Status:** Implementation plan  
**Sequence:** 1 of 5. Implement before Taste Memory, Tonight’s Pick, After Watching, and Spoiler-aware Conversations.  
**Scope:** Build a shared, explainable recommendation candidate and ranking service that can use verified title metadata, explicit constraints, and optional account taste inputs. Preserve the current recommendations endpoint contract while enriching its candidates. This plan covers catalog and ranking foundations, not the full tonight UI, taste-memory management, feedback UI, or spoiler conversations.

## Outcome

Milo can retrieve a broad enough candidate pool to recommend a title outside the small trending feed, enforce known hard constraints such as media type and runtime, and return concise evidence for each ranking. The same backend ranking path serves `/api/v1/recommendations` and chat recommendation selection. Missing metadata never gets invented, unknown constraint values are not treated as matches, and personalized signals are passed only when the caller has consent and an available taste profile.

Success means a replayable evaluation set shows improvement over the current trending baseline without increased hard-constraint violations, every candidate identity is a typed SIMKL ID, every displayed factual claim is backed by a catalog field or user preference, and API requests do not fan out to provider calls per candidate.

## Current code reality and constraints

- `GET /api/v1/recommendations` reads the account library snapshot and shared discovery snapshot in `api/internal/auth/recommendations.go`. `rankRecommendations` currently ranks only the bounded discovery sections, with up to 12 titles per section, excludes library titles, and uses completed/watching counts by media type.
- Discovery candidates and identity are represented by `discoveryItem` in `api/internal/auth/discovery.go`. They currently have string ID, type, title, optional year/poster, and SIMKL URL. Discovery itself is process-cached, conditionally refreshed, and stale-fallback capable. Preserve those cache semantics.
- The private library projection currently stores ID, type, title, status, poster, and watched/next-watch fields in `api/internal/auth/library.go`. SIMKL sync already uses `/sync/activities` and `/sync/all-items`; it does not establish that genre, runtime, plot, provider availability, or similar-title relationships are persisted locally.
- Conversation candidate selection is separate in `api/internal/auth/conversation.go`. It builds candidates from discovery and passes them to the conversation runtime. Integrate via a shared ranking boundary rather than adding a second independent scoring algorithm.
- Backend path to preserve: `api/cmd/api.go` registers `/recommendations` and conversation routes; `api/internal/auth/recommendations.go` opens the authenticated cached-library session, reads the account projection, commits that read transaction, then gets the process discovery snapshot and ranks; `api/internal/auth/library.go` owns the account-scoped projection, activity cursor, and provider `/sync/activities` plus `/sync/all-items` pulls; `api/internal/auth/conversation.go` reads library only when `LibraryConsent` is true, composes discovery candidates and bounded signals, then invokes the conversation runtime; `api/internal/conversation/` and `api/internal/conversation/model/` own runtime/model behavior. Preserve transaction completion before outbound candidate/catalog requests, account isolation, and action proposal checks. Shared ranking and metadata enrichment belong at the seam between the handler's snapshot gathering and existing candidate selection, not in the model prompt.
- `api/docs/recommendations.md` and `api/docs/discovery.md` document current backend behavior. Go, SQL, or query changes require matching `api/docs/` updates in the same slice and potentially updates to `docs/ARCHITECTURE.md`, `docs/API_IMPLEMENTATION.md`, `docs/SCHEMA.md`, or `docs/AUTH.md` when their described behavior changes.
- User product decision: flagship is “Pick for tonight.” First release is solo-first with a “watching together” mode that applies shared session constraints without changing the user's stored personal taste. Candidate ranking must accept constraints independently from durable taste.
- SIMKL sources identified for planning: [sync guide](https://api.simkl.org/guides/sync), [rate limits](https://api.simkl.org/resources/rate-limits), [endpoint index](https://api.simkl.org/all-endpoints). SIMKL supplies personal list/activity signals and discovery feeds. Its legacy API guidance directs metadata users to original sources such as TMDB or TVDB. Verify current provider terms and current SIMKL documentation during implementation before selecting a metadata source or persisting fields. Do not assume SIMKL provides a personalized recommendation endpoint.
- Keep PostgreSQL canonical for account and catalog rows. No graph database or external memory provider is required for this feature. Any vector index is out of scope unless measured catalog retrieval tests show it is necessary and a separate plan explicitly approves it.

## Product and data contracts

### Candidate identity

Use a canonical identity tuple `(media_type, simkl_id)` everywhere candidates cross package or storage boundaries. Valid media types are `movie`, `show`, and `anime`, matching active Milo contracts. Numeric IDs must be positive canonical decimal values at external boundaries. Never merge movie/show/anime records solely because numeric IDs match. Catalog upserts must be idempotent on the typed identity.

### Candidate evidence

Each ranked result must carry an internal score breakdown with named, bounded signals and an ordered list of evidence references. Evidence can identify a catalog field, explicit preference, or similarity relationship. The public response remains bounded and user-facing. Avoid leaking private library items, preference text, raw model reasoning, or provider payloads. Reasons must be generated from evidence actually used in ranking, not generated from unsupported metadata.

### Constraints

Represent current-session constraints separately from durable user taste. Hard constraints filter candidates only when the requested fact is known. If a constraint cannot be verified, do not claim it is satisfied; allow a clearly disclosed unknown only when product policy explicitly permits it. Soft preferences affect ranking and can be relaxed to produce alternatives. “Watching together” may supply shared hard/soft constraints but must not write or average another person's taste into the account profile.

### Cache and persistence

Persist provider metadata with source, source identifier, fetched/updated time, and field-level availability sufficient to refresh stale records. Cache shared catalog facts by provider identity, not user. Keep account activity and taste private and account-scoped. Never cache provider tokens with catalog rows. Use bounded fetches, existing HTTP timeout/redirect conventions, response-size limits, and provider quota controls. A provider outage must not make the existing trending fallback unusable.

### Endpoint compatibility

Preserve authenticated `GET /api/v1/recommendations`, existing response fields, bounded result count, typed exclusion behavior, and stale/freshness reporting. Add optional fields only compatibly. Keep discovery response contract intact. Chat may use the shared ranking service but must preserve its current candidate limits, action safety, and consent behavior.

## Phases and slices

Run slices in order. Each slice is independent only after its predecessor has been accepted and committed. The parent orchestrator owns no implementation, reconnaissance, review, fixes, documentation, or commits. It delegates each listed role and coordinates only.

Every slice follows this mandatory sequence:

1. **Scout:** one or more named scout agents inspect the relevant current code, tests, docs, schema, callers, and provider documentation. They return file/line evidence, dependencies, edge cases, and an explicit list of unknowns. The orchestrator transfers this brief to implementers.
2. **Implement:** one or more worker agents receive the scout report and this slice contract. Their file ownership must be explicit and non-overlapping. They implement only the slice and run its targeted checks.
3. **Review:** a reviewer agent independently inspects the actual diff and acceptance criteria and runs the applicable gates. It returns `PASS` or actionable `NEEDS_FIX` findings.
4. **Fix:** a worker/fixer agent resolves every finding. The reviewer repeats review and focused checks. Repeat until `PASS`; do not advance with open findings.
5. **Document:** a dedicated documentation agent updates relevant API and product docs from accepted code behavior. A reviewer rechecks documentation against implementation. If docs discover a behavior gap, return to fix/review.
6. **Commit:** a dedicated commit agent commits only this accepted slice's files with a descriptive conventional commit. Verify the commit contains only owned files. Then continue to the next slice.

The orchestrator must transfer scout findings verbatim or as a precise evidence-backed brief, coordinate worker ownership, ensure no two agents edit the same file, and report actual command results. Do not claim public SIMKL/provider or physical-device verification from fixture tests.

### Phase 0 — Establish measurable baseline

#### Slice 0.1 — Recommendation evaluation set and baseline

**Scout:** Locate current ranker tests, local fixtures, available outcome signals, and evaluation conventions. Report paths, fixture licenses/privacy, baseline limitations, and commands.  
**Implement:** A worker adds deterministic synthetic fixtures and an offline evaluator under existing test conventions. Use the same candidates to compare current trending order with ranking, without copying account histories.  
**Review:** An independent reviewer validates fixture provenance, deterministic results, metrics, and applicable API gates.  
**Fix:** A worker resolves every finding, then the reviewer reruns the focused checks until `PASS`.  
**Document:** A dedicated documentation agent records the fixture schema, baseline definition, metric definitions, and evidence in the plan’s evaluation doc; a documentation reviewer checks the claims.  
**Commit:** A dedicated agent commits only the accepted slice before Phase 1.

**Goal:** Make ranking quality and time-to-choice measurable before ranking changes.  
**Scout:** Locate current recommendation unit/integration tests, local SIMKL fixture data, library rating availability, and repository evaluation conventions. Confirm which historical labels are available and their limitations.  
**Implement workers:** Worker A adds a small deterministic, synthetic or properly anonymized fixture corpus and an offline evaluator under existing test conventions. Worker B, only if needed, documents the evaluation protocol. No production ranking changes and no personal data copied into fixtures.  
**Acceptance:** Commit a versioned, fully synthetic fixture corpus at `api/internal/auth/testdata/recommendation_eval_v1.json`: 12 scenarios (4 movie, 4 show, 4 anime), each with 20 typed candidates, authored relevant-item labels, explicit constraints, and cases with sparse taste, missing metadata, and no feasible hard-constraint match. Evaluator uses a fixed seed and stable tie-breaks. It reports top-1 relevant rate, NDCG@5, hard-constraint violation count, evidence/reason agreement, and the trending baseline on the identical scenarios. Fixture gate: zero hard-constraint violations; 100% deterministic output across repeated runs; 100% of emitted reasons backed by returned evidence; and top-1 relevant rate at least 0.80 and at least 0.10 absolute above the fixture trending baseline. These are synthetic regression gates, not a claim of real-user quality. Do not fabricate time-to-choice or satisfaction from synthetic data; add those metrics only when consented aggregate product observations exist, and distinguish no selection from slow selection.  
**Checks:** Targeted tests and repository formatting. Record exact command and result.  
**Docs:** Add evaluation method and baseline limitations to the future ranking module doc or `docs/RECOMMENDATION_EVALUATION.md`.  
**Commit gate:** Required scout → implement → independent review → fix/re-review → dedicated document/re-review → dedicated commit sequence above.

### Phase 1 — Shared ranking contract

#### Slice 1.1 — Extract one candidate-ranking service

**Scout:** Inspect every ranker/candidate caller, response/test contracts, session transaction boundaries, library consent, and action safety. Report exact seam and compatibility constraints.  
**Implement:** Disjoint workers own pure internal ranker/types and caller adapters/tests, agreeing one request/response contract before parallel edits.  
**Review:** Independent reviewer checks every caller, deterministic behavior, API compatibility, privacy boundaries, and API gates.  
**Fix:** Fixer resolves all findings and reviewer repeats checks until `PASS`.  
**Document:** Dedicated agent updates matching `api/docs/` modules and architecture/API docs where behavior changes; docs reviewer checks against code.  
**Commit:** Dedicated agent commits the complete accepted slice before Phase 2.

**Goal:** Consolidate candidate filtering and ranking behind an internal service usable by discovery recommendations and chat.  
**Scout:** Inspect every caller of `rankRecommendations`, `coldStartRecommendations`, `recommendationReason`, and conversation's `discoverySnapshot` candidate construction. Map existing response/test contracts and action safety.  
**Implement workers:** Worker A owns the internal auth ranking types/service and unit tests. Worker B owns only caller integration in recommendations and conversation, with a shared contract agreed from scout findings before parallel work. If edits overlap, make the work sequential under one worker. Keep public DTO construction at existing handler boundaries.  
**Service inputs:** bounded candidates, account library snapshot, optional taste signal input, explicit current-session constraints, and freshness/context needed for reasons. Inputs must distinguish absent/unknown data from empty values.  
**Service output:** ordered typed candidates, bounded score components, selected evidence references, and reason keys. Do not expose internal score arithmetic as an API commitment.  
**Acceptance:** Every recommendation surface, including GET discovery recommendations, chat cards, and the Tonight flow, uses one ranking boundary; no behavior regression in current fixtures; library exclusions remain typed; deterministic tie-breaking; no provider calls from the ranking loop; chat consent and action offer logic remain intact. Public GET schema remains compatible. Reasons identify a specific user preference or candidate property and explain the match. Default presentation returns one best pick, with alternatives on request, to reduce choice overload. For cold-start or missing taste, use a useful generic reason such as popularity or verified runtime fit, without implying personal familiarity Milo has not earned. In watching-together mode, the signed-in user's taste may influence private ranking only when Taste Memory is enabled, but the default explanation shown to companions may cite only shared session constraints and public candidate facts. Shared session feedback never writes to personal taste.  
**Checks:** focused auth and conversation tests, then API gates.  
**Docs:** update `api/docs/recommendations.md` and `api/docs/conversation.md`; update top-level docs if their route/model descriptions change.  
**Commit gate:** Standard six-step workflow, including reviewer-run gates and documentation re-review.

### Phase 2 — Shared metadata catalog

#### Slice 2.1 — Select an allowed metadata source and field contract

**Scout:** Verify official source terms, fields, identity, attribution, quotas, cache rights, and current repository client patterns. Return cited evidence plus unknowns.  
**Implement:** Worker documents an allowed source decision or activates the deterministic fixture-only/no-enrichment fallback described below. No human provider decision is a prerequisite.  
**Review:** Independent reviewer checks official evidence and confirms fallback cannot leak into production as unsupported metadata.  
**Fix:** Worker addresses all findings and reviewer repeats until `PASS`.  
**Document:** Dedicated agent records source/terms/fallback and evidence; documentation reviewer verifies it.  
**Commit:** Dedicated agent commits this accepted decision slice before catalog implementation.

**Goal:** Choose one source based on currently verified API terms, coverage of movie/show/anime, stable IDs or reliable typed crosswalks, quotas, cache rights, attribution, and cost.  
**Scout:** Re-read current official SIMKL and candidate metadata provider documentation and terms. Inspect existing outbound HTTP client patterns, secrets/config conventions, deploy environment, poster attribution and app UI. Report exact fields, quotas, attribution, storage restrictions, and unresolved legal/product questions.  
**Implement workers:** No production integration until current source terms, cache rights, and attribution are verified. Record that decision using official documentation. If no external source is verified, choose the deterministic fallback automatically: use only fields explicitly permitted by current SIMKL documentation; otherwise keep catalog enrichment fixture-only and serve existing trending candidates without unverified enrichment. Do not wait for a human provider-selection decision.  
**Acceptance:** The documented source contract identifies source, typed identity/crosswalk, allowed stored/derived fields, refresh model, attribution, quotas, limits, and fallback. With no verified source, offline synthetic fixtures validate the catalog path and production requests remain on existing trending data. The fallback is explicit and testable.  
**Docs:** `docs/RECOMMENDATION_CATALOG.md` records the source contract and evidence links, or records the fixture-only fallback and what proof would permit integration.  
**Commit gate:** Standard workflow; no provider integration is committed on assumed terms.

#### Slice 2.2 — Add bounded shared catalog persistence and refresh

**Scout:** Inspect goose/sqlc conventions, migration and transaction patterns, HTTP client hardening, permitted fields, fixtures, and deploy configuration.  
**Implement:** Non-overlapping workers own schema/queries, bounded provider client/normalization, and handler integration; use synthetic fixtures when no source is verified.  
**Review:** Independent reviewer checks migrations, account isolation, bounds, stale/failure behavior, offline fixtures, and API gates.  
**Fix:** Resolve findings and repeat review/checks until `PASS`.  
**Document:** Dedicated agent updates affected `api/docs/`, `docs/SCHEMA.md`, and catalog source/freshness documentation; docs reviewer verifies.  
**Commit:** Dedicated agent commits the accepted slice before candidate generation.

**Goal:** Cache verified shared metadata on demand and serve it locally.  
**Scout:** Inspect schema conventions, goose migrations, sqlc queries, transaction patterns, account deletion semantics, HTTP client hardening, test fixtures, and deploy configuration. Establish which catalog fields are permitted by Slice 2.1.  
**Implement workers:** Worker A owns migration/schema and SQL source queries. Worker B owns provider client, normalization, refresh policy, and bounded tests. Worker C integrates catalog read/upsert into candidate enrichment without changing ranking weights. Assign disjoint files and coordinate the exact typed-key contract first.  
**Acceptance:** Catalog keyed by `(media_type, simkl_id)` plus provider identity; safe idempotent upsert; field provenance/fetch timestamps; unknown fields remain null; bounded batch requests and payload; timeouts, redirect policy, retry/backoff and provider rate budget; no account data in shared catalog; stale cached facts usable during provider outage; provider failure falls back to existing trending behavior; no N+1 provider requests per user request; migrations are reversible or follow established migration convention.  
**Checks:** `task sqlc:generate` produces no unexpected generated diff after generation; schema/migration tests on disposable PostgreSQL; API test and lint gates.  
**Docs:** Update relevant `api/docs/` module docs and `docs/SCHEMA.md` if schema behavior changes. Update `docs/RECOMMENDATION_CATALOG.md` with actual freshness/refresh semantics.  
**Commit gate:** Standard workflow and independent reviewer verification.

#### Slice 2.3 — Candidate generation beyond trending

**Scout:** Verify supported candidate sources, relationship/search semantics, catalog coverage, query bounds, and fallback contracts.  
**Implement:** Separate workers add bounded candidate retrieval and intent/title-seed wiring without adding preference persistence.  
**Review:** Independent reviewer checks typed deduplication, caps, privacy, source outage fallback, and API gates.  
**Fix:** Resolve findings and repeat review until `PASS`.  
**Document:** Dedicated agent updates catalog and API behavior docs; documentation reviewer checks source attribution and degraded behavior.  
**Commit:** Dedicated agent commits only after both reviews pass.

**Goal:** Generate a bounded candidate pool from related titles and current intent while keeping trending as cold-start and outage fallback.  
**Scout:** Inspect available provider relationship/search endpoints, catalog coverage from fixture data, current chat intent parsing, app search conventions, query bounds, and result DTOs. Verify whether similar-title relations are provider-supported and their storage/use terms.  
**Implement workers:** Worker A adds bounded candidate retrieval sources behind the shared ranking service. Worker B wires explicit user title references/current intent into retrieval, with no changes to long-term memory persistence. Keep workers on separate files.  
**Acceptance:** Candidate sources deduplicate by typed identity, enforce per-source and global caps, exclude already-seen and ineligible library statuses according to product contract, preserve enough candidate diversity across movie/show/anime, and degrade to trending if catalog/search source is absent. Search text has length and encoding bounds. Unsupported provider results are not fabricated.  
**Checks:** unit tests for deduplication, caps, sparse catalog, repeated IDs across types, source failure and fallback; API gates.  
**Docs:** Update recommendations and discovery module docs plus catalog plan/status docs.  
**Commit gate:** Standard workflow.

### Phase 3 — Constraint-aware and evidence-backed ranking

#### Slice 3.1 — Hard constraints and soft preference scoring

**Scout:** Map Tonight request/session fields and taste-memory inputs to the approved contracts. Inspect existing callers and unknown-value behavior.  
**Implement:** One worker owns deterministic hard filters and bounded score components. A separate worker integrates the approved session and optional taste adapters with no overlapping files.  
**Review:** Independent reviewer tests verified/unknown constraints, cold start, personal/group privacy, tie order, and API gates.  
**Fix:** Resolve findings and repeat focused review until `PASS`.  
**Document:** Dedicated agent records constraints, scores and consent semantics in affected API/product docs; reviewer checks evidence alignment.  
**Commit:** Dedicated agent commits the accepted slice before explanation work.

**Goal:** Apply session constraints before soft scoring and distinguish verified facts from unknowns.  
**Scout:** Map Tonight request fields and shared-session mode from `03-tonights-pick.md`; map taste input from `02-taste-memory.md`; inspect ranking and response contracts. Identify compatibility risks and accepted null semantics.  
**Implement workers:** Worker A implements deterministic hard-filter and soft-score functions with unit tests. Worker B integrates contract adapters from Tonight and taste features only after those plans' schemas/contracts are available. No worker may invent an alternative field contract.  
**Acceptance:** Known hard violations never rank; unknown fields do not pass a “verified” constraint; soft constraints influence but do not eliminate candidates; signal weights are centralized and documented; every score component is bounded; tie-breaks deterministic; missing taste is a valid cold-start input; paired-session constraints remain ephemeral and do not alter personal profile. Tests cover zero candidates and unknown runtime/genre/release facts.  
**Checks:** unit, integration and ranking evaluation against Slice 0 baseline. Do not regress hard-constraint violation rate; demonstrate ranking improvement on declared evaluation labels or report insufficient signal honestly. API gates.  
**Docs:** Update API and ranking evaluation documentation with signal meanings and limitations.  
**Commit gate:** Standard workflow.

#### Slice 3.2 — Explain recommendations from ranking evidence

**Scout:** Inspect reason DTOs, model prompt grounding, spoiler policy, and card layouts. Identify the evidence fields available at each caller.  
**Implement:** Separate workers map internal reason keys to bounded response evidence and integrate rendering/model context, preserving deterministic selection outside the model.  
**Review:** Independent reviewer verifies every displayed claim against returned evidence, choice count, privacy, accessibility, and API gates.  
**Fix:** Correct unsupported claims or presentation issues and repeat review until `PASS`.  
**Document:** Dedicated agent updates API and UX docs; documentation reviewer checks examples against actual response fields.  
**Commit:** Dedicated agent commits accepted code and docs before evaluation.

**Goal:** Generate short, accurate reasons from selected evidence, with language-model phrasing optional and grounded.  
**Scout:** Inspect existing reason DTOs, conversation prompt grounding and provider output validation, spoiler rules from the future spoiler plan, and UI card constraints.  
**Implement workers:** Worker A maps internal evidence keys to bounded public reason data. Worker B integrates concise explanation rendering or grounded model input. Keep factual eligibility and ranking deterministic and outside the language model.  
**Visual evidence:** If this slice changes a rendered recommendation or conversation surface, the UI worker runs the app and inspects every changed state. Capture labeled before/after screenshots for edited surfaces with repository-relative evidence paths, device/emulator and viewport, theme, state, and synthetic fixture identity. Cover light/dark, large text/accessibility, and narrow/wide layouts where applicable. The independent reviewer verifies every image and its context; fix and recapture until PASS before commit. Use no private account data and do not describe emulator evidence as physical-device testing.  
**Acceptance:** Every factual reason maps to candidate metadata or an explicit user signal; no unsupported runtime/genre/similarity assertion; explanations shown to companions cite only shared session constraints and public candidate facts, never the signed-in user's private taste; missing evidence yields a plain rationale or no claim; response remains bounded and does not expose internal prompts or raw scores.  
**Checks:** tests for evidence mapping, malformed/unsupported model claims where applicable, spoiler-safe summaries, API gates.  
**Docs:** Update `api/docs/recommendations.md`, `api/docs/conversation.md`, and chat product docs if behavior changes.  
**Commit gate:** Standard workflow.

### Phase 4 — Validate, release internally, and tune

#### Slice 4.1 — Offline and fixture evaluation against baseline

**Scout:** Inspect outcome signals, fixture privacy/provenance, evaluator assumptions and telemetry conventions.  
**Implement:** Disjoint workers expand synthetic/local fixture coverage and add bounded aggregate metrics only when an existing pattern supports it.  
**Review:** Independent reviewer validates comparison methodology, time-to-choice and satisfaction definitions, constraints, privacy and gates.  
**Fix:** Resolve findings and rerun evaluation/review until `PASS`.  
**Document:** Dedicated agent records actual fixture results and limits without implying live-account or device validation; docs reviewer verifies.  
**Commit:** Dedicated agent commits accepted evaluation before rollout work.

**Goal:** Verify the combined candidate/ranker improves choices with no constraint or reliability regression.  
**Scout:** Review available outcome signals, fixture privacy, offline evaluator assumptions, provider cache state and ranking logs. Identify whether sample sizes support any conclusion.  
**Implement workers:** Worker A expands deterministic evaluation cases from approved anonymized/synthetic cases. Worker B adds only bounded internal metrics needed for evaluation, with no raw request, profile text, or provider payload logging.  
**Acceptance:** Report Recall/NDCG or another preselected top-K metric against disclosed labels, hard-constraint violation rate, candidate coverage, cold-start performance, empty-result rate, provider-cache hit/fallback rate, time-to-choice, explicit satisfaction, and evaluation sample limitations. Add a small human side-by-side protocol with opt-in participants that compares personalized suggestions to the existing trending baseline and asks which set the participant would actually watch. Do not claim quality from fixtures alone.  
**Checks:** evaluator, targeted tests, API gates; Flutter analyze/test if visible response contract or UI changed.  
**Docs:** Update `docs/RECOMMENDATION_EVALUATION.md` with reproducible command and dated results, clearly separating fixture, live-provider, and device results.  
**Commit gate:** Standard workflow.

#### Slice 4.2 — Controlled rollout and rollback

**Scout:** Inspect existing feature-flag/config and local candidate workflows, rollback implications, and telemetry privacy.  
**Implement:** Separate workers add only the established-pattern internal toggle if needed and verify rollback/old endpoint compatibility.  
**Review:** Independent reviewer checks disabled/enabled behavior, cache migration safety, rollback and gates.  
**Fix:** Resolve findings and repeat review until `PASS`.  
**Document:** Dedicated agent updates rollout and operational docs; reviewer verifies release boundaries.  
**Commit:** Dedicated agent commits the slice after approval; public release remains a separate explicit action.

**Goal:** Enable the new ranker in a controlled internal candidate build with a rollback path.  
**Scout:** Inspect existing feature flags/configuration and release candidate workflow; identify cache migration/rollback implications and telemetry privacy.  
**Implement workers:** Worker A adds the smallest existing-pattern flag or config switch if required. Worker B verifies rollback and old endpoint behavior. No production deployment or public release is part of this plan.  
**Acceptance:** Flag-off uses baseline behavior; flag-on uses the new service; no destructive data migration; safe cache behavior after restart; rollout metrics contain no raw personal text; documented rollback and owner procedure.  
**Checks:** API gates, local fixture acceptance runner when available, Flutter gates for UI changes. Report unavailable live provider/device checks clearly.  
**Docs:** Update deployment/feature docs and final evaluation status.  
**Commit gate:** Standard workflow. Public release/deployment requires a separate explicit action.

## Cross-slice completion criteria

- Shared ranking is the only production ranking path for discovery and chat.
- Candidates use typed SIMKL identities and bounded candidate counts.
- Candidate metadata is sourced, cacheable under verified terms, and never represented as more certain than it is.
- Session constraints, personal taste, and paired-session constraints are separate inputs with separate retention semantics.
- Hard constraints are honored with unknown-data handling tested.
- Reasons are traceable to the selected candidate evidence and do not expose private profile content.
- Existing authenticated endpoint and chat action contracts remain compatible.
- Provider outage, quota exhaustion, stale cache, sparse catalog, cold start, and no-match outcomes have tested behaviors.
- Each slice has passed independent review, documentation re-review, and a dedicated commit before the next slice begins.
- API code slices run `task sqlc:generate`, `task test`, and `task lint` from `api/` as applicable. Flutter changes run `flutter analyze` and `flutter test` from `app/`. PostgreSQL checks use disposable databases. Results distinguish local fixtures from live SIMKL/provider and physical-device verification.

## Risks and decisions to preserve

- **Metadata rights and attribution:** provider cache or derived-field terms may limit storage or display. Slice 2.1 blocks integration until verified.
- **Candidate sparsity:** non-trending retrieval may have low coverage, especially anime. Keep trending and user watchlist paths as deliberate fallbacks and measure coverage.
- **Weak implicit labels:** completion is not proof of enjoyment. Prefer explicit ratings/feedback from the Taste Memory and After Watching plans. Report proxy labels separately.
- **Popularity bias:** keep trending as one candidate source and do not let it dominate preference evidence without evaluation.
- **Spoilers:** metadata synopsis and similarity rationale must respect the spoiler policy set by the spoiler-aware conversation plan. Until integrated, avoid plot detail beyond the user's known watch progress.
- **Shared viewing privacy:** do not reveal personal taste to a companion by default. The paired flow should ask for shared constraints and present results without exposing the underlying private profile.
- **Overengineering:** no graph database, external memory provider, or vector database in these slices. Revisit only through a measured failure and a separate approved plan.
