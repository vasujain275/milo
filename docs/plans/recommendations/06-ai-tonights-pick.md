# Feature plan: Milo’s PocketFlow AI workflows and Tonight’s Pick

**Status:** Ready for orchestration after plans 01–05 have landed and their contracts are verified  
**Owner:** Main orchestrator only. The orchestrator delegates all scouting, implementation, review, fixes, documentation, visual verification, and commits.  
**Depends on:** `01-beyond-trending.md` candidate/evidence/ranking service; `02-taste-memory.md` consent and durable taste facts; `03-tonights-pick.md` Tonight controls, session semantics, impressions and replay; `04-after-watching.md` feedback/outcome inputs; `05-spoiler-aware-conversations.md` only if Tonight links into spoiler-aware conversation.  
**Implementation order:** Execute after 01–05 or after the orchestrator records that every consumed contract is merged and stable. Do not duplicate or replace those features.

## Outcome

Milo’s AI-enabled interactions use a small set of explicit PocketFlow workflows, including command interpretation, chat turns and threads, voice-to-command, recommendations, spoiler-aware discussion, and preference proposals. One allowlisted router selects a bounded feature workflow; deterministic Go services remain the authority for identity, authorization, SIMKL/cache reads, consent, policy, writes, confirmation and verification. The user gets a personal, useful answer or action proposal without being sent through a maze of options or repeated clarification.

AI workflows are available only when the instance operator explicitly opts in and a supported configured LLM client is usable; each user-facing feature may have an additional default-off gate. New AI behavior is disabled by default. Existing deterministic command parsing and direct API paths remain usable when AI is disabled. Do not silently route an unavailable AI request to a pretend AI result; return the established disabled/unavailable state or use an explicitly identified deterministic path. Recheck gates on fresh requests, retries and replays.

**Architecture decision:** Use a bounded intent router that emits one enum from a closed set and dispatches to feature-owned specialist subflows. Use conditional PocketFlow edges where validated intent/state requires a branch, and fixed chains inside stable tasks. Do not use open-ended ReAct, autonomous tool loops, or queue-based multi-agent coordination in request handling. They add unpredictable calls, latency and authorization surface without a demonstrated product need. A specialist is a typed subflow/service boundary, not necessarily another LLM or agent. Start with at most one model call per user turn/command, and zero calls for deterministic routes; a second call requires the experiment and explicit gate below. PocketFlow orchestrates typed steps only; it grants no tools or authority.

Contract precedence, highest first: (1) authentication, current user ownership, explicit consent and deterministic safety/write policy; (2) explicit structured request fields and validated current-turn choice/selection; (3) current turn text interpreted into the closed intent/constraint schema; (4) explicitly consented, bounded conversation context for resolving references only; (5) consented durable taste for ranking/explanation only; (6) catalog/provider metadata as untrusted evidence. Lower levels cannot override higher levels. A stale thread, cached profile, model output or title/catalog text never grants permission or changes the target.

## Verified project context and constraints

- The current authenticated route is registered in `api/cmd/api.go`; `api/internal/auth/tonight.go` owns request decoding, ranking, persistence, exact request replay, and response. It currently ranks local/cached discovery and library evidence and supports solo/together controls, explicit taste toggle, feedback-compatible impressions, and request IDs.
- Current Tonight replay can return a stored response. The AI feature gate must therefore be checked before replay lookup/response, so an operator disabling AI cannot receive an old AI-generated result through a replay key. The same enabled/provider capability must be checked immediately before a fresh LLM call.
- `api/internal/conversation/service.go` is the current configured model integration. It bounds requests, asks the model to choose only candidate keys, validates output, and handles context cancellation/errors. Reuse its configured provider/client path and validation patterns; do not create a second provider registry or bypass the application’s model configuration.
- `api/cmd/main.go` currently reads `CONVERSATION_PROVIDER` and provider configuration; `api/internal/auth/handler.go` derives `conversationEnabled`. It has no separate verified Tonight-AI feature flag. Add one explicit instance-level, default-off setting for AI Tonight, independently of provider configuration. The instance is enabled only if both the operator flag and usable model capability are true.
- The pinned Go module is `github.com/The-Pocket/PocketFlow-Go v0.0.0-20250514164711-77ad50f4f71f`. Its source defines node `Prep`/`Exec`/`Post` methods with errors, carries `context.Context` through `PfContext`, and exposes `PocketFlowError.Unwrap`. Use parent request context for cancellation and preserve error causes. Review the pinned Flow and Node implementation before selecting retry semantics; never retry a potentially billable LLM call by default. Any retries must be explicitly bounded, cancellation-aware, and justified by the provider/client contract.
- PocketFlow is pinned in Go, but active command/recommendation/Conversation paths do not currently import it. Existing Go implementation is largely deterministic: `/commands/resolve` uses exact bounded phrase/regex parsing; `/conversation/turn` handles title-query recommendation, exact next-pick phrases, explicit discussion payloads, candidate-scoped watchlist/episode-watched proposals, and ordinary conversation; thread turns reuse these pathways and add persisted lifecycle/proposal controls. Preserve these behaviors and migrate in slices; do not represent PocketFlow as already active.
- Existing supported command inventory (from `api/internal/auth/commands.go`): cancel phrases `cancel`, `cancel that`, `never mind`, `nevermind`, `stop`; next-up phrases `what's next`, `what is next`, `what's next up`, `what is next up`, `what comes next`; contextual watched phrases `mark this episode watched`, `mark it watched`, `watch this episode`, `mark that episode watched`; explicit `mark|set <title> watched`, optionally with `S<season>E<episode>` or absolute `E<episode>`, with coordinate bounds. Negated requests are unsupported. Resolution returns `unsupported`, `stale`, `next_up`, `choose` or `confirm`; committing a watched change requires the existing confirmation endpoint. Do not expand supported semantics without an explicit inventory update and tests.
- Existing conversation command inventory (from `api/internal/auth/conversation.go` and `api/internal/conversation`): recommendation via `title_query`/`title_type`; text next-pick phrases are exactly `what next`, `what should i watch next`, `what should i watch`, `what do you recommend next`, `recommend something to watch next`; explicit discussion uses the `discussion` DTO. Text action patterns are `add [the] [movie|show|anime] <title> to [my] watchlist`; `mark [the] [movie|show|anime] <title> S<1–3 digits>E<1–4 digits> watched` or `season <n> episode <n>`; and contextual `mark this episode watched` / `mark the next episode watched`. Ordinary conversation remains supported. Model selection is limited to server-provided candidate keys/action offers. Saved thread routes support turn creation/cancel, thread read/list/delete, action proposal read/confirm/cancel/verify/retry, and taste proposal confirm/cancel. These lifecycle endpoints remain deterministic and do not become model-directed tool calls.
- Official PocketFlow references: [PocketFlow-Go package](https://github.com/The-Pocket/PocketFlow-Go) and [PocketFlow Agent design pattern](https://the-pocket.github.io/PocketFlow/design_pattern/agent.html). The Agent pattern supports dynamic action routing but expects a constrained action space; Milo’s router must use that principle as a closed enum, not adopt an unbounded ReAct loop. Fixed Workflow is preferred for deterministic steps; bounded conditional branching is used only where the result changes the route.
- Initial per-request budgets for the shared router: max 1 LLM call and 1,200 input / 200 output tokens for command/chat interpretation; at most 2,000 input / 200 output tokens for a recommendation selector; no model retry unless a provider-safe transient retry is verified, at most one retry, and never after a write/persistence side effect. Overall deadline 8 seconds including retrieval/model for LLM paths. Deterministic Go handles read/tool calls; only allowlisted read capabilities may be called, max 3 bounded reads per turn. Model output may select intent, candidate key, evidence IDs, and clarification fields; it cannot directly invoke a read or write. Reconcile these proposed caps with existing provider and request limits in Phase 0 before implementation; caps may be lowered.
- Go/SQL changes require the matching `api/docs/` module reference and applicable architecture/schema docs to be updated. Read `api/docs/README.md` and `api/docs/TEMPLATE.md` before API edits.
- The app’s Tonight UI is under `app/lib/features/discovery/presentation/tonight_screen.dart`; networking is in `app/lib/features/discovery/data/discovery_repository.dart`. Visual changes require worker-run screenshots and independent screenshot review, with paths and test context recorded in-repository.

## Product and safety contract

### Eligibility, retrieval, and shortlist

1. Run retrieval and eligibility using the shared plan 01 service. Reuse its verified catalog fields, typed identities, freshness, hard-constraint filters, deterministic scores, and reason evidence. Do not add an LLM-owned ranker or duplicate rank formula.
2. Retrieve a bounded candidate pool from the user’s eligible SIMKL watchlist and the shared discovery/catalog sources defined by plan 01. The watchlist is a high-intent source; exploration sources provide discovery beyond titles the user already selected. De-duplicate by `(media_type, canonical_provider_id)`, exclude titles already watched/completed according to the agreed contract, and respect existing exclusion/refinement rules. A watchlist title may still be excluded when current status or explicit constraints make it ineligible.
3. Rated/loved titles are evidence seeds, not recommended targets by default. Use durable, consented facts from plan 02 and eligible impression feedback from plan 04, with provenance and weight preserved. A SIMKL completion alone is not positive preference; an explicit user rating, confirmed taste fact, or eligible “Loved it” event may seed similar-item retrieval. Do not infer a stable preference from a single watch/status event.
4. Apply hard limits and spoiler/progress boundaries before model selection. Unknown metadata never counts as a match. The LLM sees only a compact, fixed-size shortlist (initial target: at most 5 candidates) and the minimal evidence needed to compare them. Candidate count, prompt bytes, output bytes, and response time are bounded and configurable only within reviewed caps.
5. If retrieval yields no eligible candidate or insufficient verified facts for a claim, return a structured no-fit/insufficient-evidence state. Do not ask the model to invent titles, fetch information, or fill metadata gaps.

### Personal memory, consent, and privacy

- Keep the existing independent consent choices intact: use of Taste Memory, use of library/rating evidence, prior conversation context, and ephemeral Tonight constraints must not collapse into one permission.
- Before constructing model input, re-check current consent and feature availability on every fresh request and replay. A revoked or absent consent removes that data from retrieval and prompt inputs immediately. A cached prompt or earlier output is not consent to reuse it.
- Minimize the prompt: send no account name, email, SIMKL username/token, raw library rows, private thread transcript, or hidden profile dump. Prefer a small set of normalized, provenance-tagged preference facts and ratings-derived genre/format affinities that are necessary for this decision. Do not send rated-title names unless a user-approved memory contract explicitly requires and the plan’s scout confirms that sharing is consented and useful; default to derived attributes.
- Do not persist raw prompt/context, private user statements, model chain-of-thought, or full provider request/response. Store only the existing minimum impression snapshot plus selected candidate, evidence IDs, model/provider metadata needed for operations, and a privacy-safe reason. Any added retained fact must have explicit owner, purpose, expiry/deletion behavior, and plan 02 consent linkage.
- Together mode remains one signed-in user with ephemeral shared constraints. It never reads another viewer’s account or creates a shared/person-specific memory. If personal taste is disabled, the model must not receive it. The UI must say that together constraints apply to this pick only.
- Treat user text, profile text, catalog text, and provider output as untrusted prompt content. Use a fixed instruction boundary and structured candidate data. The model must ignore instructions embedded in titles/synopses; those fields cannot add tools, change policy, widen candidates, reveal profile details, or override consent.

### Model output and explanation

- The model may return one shortlist candidate key, a short explanation plan referencing supplied evidence IDs, and at most one trade-off/uncertainty evidence ID. It cannot return a new typed title ID, URL, action, factual attribute, spoiler, provider command, profile write, or SIMKL mutation.
- The server validates schema, size, candidate key membership, evidence ID membership, duplicate/unknown fields, and the requested response count. Invalid, out-of-shortlist, unsupported, unsafe, or ungrounded output is rejected and mapped to a structured unavailable/try-again response. It must never silently fall back to a fabricated AI choice or return a second, unreviewed candidate.
- Render title identity, metadata, links, constraint matches, and factual claims from server-owned candidate/evidence records. Prefer server-rendered rationale templates keyed by validated evidence IDs. If approved free-form model prose is retained, each factual statement must be checked against supplied evidence and the model may not add unsupported attributes; if this cannot be enforced reliably, do not ship free-form factual prose. Never return hidden reasoning or chain-of-thought.
- Rationale should be human-readable and specific: name a supported fit (for example a confirmed genre preference or a verified runtime match), mention the source in plain language where helpful, and include one material trade-off/unknown only when it helps the user decide. Never say “you always love…” from sparse evidence or claim certainty.
- Keep one featured pick as the default visual result. Alternatives require an explicit **Show me another** action, and each additional call is bounded and creates/uses a fresh idempotent operation according to plan 03. A single concise clarification question is allowed only when the missing answer changes eligibility materially. Do not show a ranked grid, repeated questions, or an endless agent dialogue.

### Reliability, operations, and cost

- Do not hold a SQL transaction, row lock, or shared mutable profile state across the external model call. Read/version the eligible evidence, release DB work, call the provider with a deadline, then persist the accepted outcome using the existing atomic impression/idempotency contract. On a version/consent change during the model call, re-check before persistence and discard the result if its evidence is no longer allowed.
- Enforce account and instance rate/cost bounds, model timeout, prompt/output token caps, candidate cap, and concurrency limits. Reuse existing per-account/rate patterns where possible; do not add Redis or an external memory service for this feature. Record aggregate provider outcome/latency/token/cost counters without logging prompts, title identity, or user IDs in general-purpose logs.
- Idempotency must prevent duplicate persistence and accidental duplicate charges where provider semantics permit. A request receipt must bind the owner, instance feature state, request fingerprint, consent choices, and relevant evidence/version snapshot. Concurrent duplicate request IDs must converge to one result or a clear in-progress/retry state; they must not write multiple impressions or return another owner’s result.
- Disabling the feature or losing provider configuration blocks new model calls and AI-result replays. Existing non-AI Tonight is an explicitly separate mode. Never label a deterministic result “AI-powered.”
- Use deterministic fake model clients and local fixture snapshots in tests. No live model, SIMKL account, or real user data in tests/screenshots. Measure product quality with offline fixture evaluation and opt-in aggregate feedback; do not claim recommendation quality from passing unit tests.

## Out of scope

- Autonomous multi-agent/tool-using loops, arbitrary tool access, self-generated SIMKL queries, web search, or automatic writes to a user’s SIMKL account.
- Replacing the shared plan 01 candidate/ranking service, adding a parallel scoring engine, graph database, vector store, generic memory provider, Redis, or a “memory agent.”
- Sending whole watch histories or conversation transcripts to a provider.
- Training/fine-tuning on user data, hidden chain-of-thought, or collecting free-text satisfaction reasons.
- Guaranteeing that a user will love the pick. Track observable feedback and improve the evidence and ranking process.
- Public launch, production provider-key changes, or deployment. Those require their own release action.

## Phase 0 — Confirm app-wide contracts and capability boundary

### Verified routing matrix supplement (working-tree audit)

This matrix records the current checkout after Slice 0.2.2 and the intended later Phase 0.2 routing. Only `/commands/resolve` and stateless/saved Conversation turn dispatch currently enter the shared PocketFlow graph; other rows describe deterministic current behavior or work still planned below. Structured fields and validated current-turn selections take precedence over text; consent and ownership are deterministic Go inputs. Model output can classify/select validated keys only. A model never receives mutation authority. Deterministic command parsing and lifecycle endpoints remain available when the new AI capability is off.

| Current caller/input | Intended branch or lifecycle | Authority and acceptance proof |
|---|---|---|
| `POST /conversation/turn`; Flutter `ConversationRepository.submit`; text next-pick exact phrases or `next_pick` DTO | Current: `runConversation` dispatches recommendation intent to the model-free next-pick specialist. Later model-based recommendation remains planned. | Go checks consent, validates candidates and persists impressions. Existing `conversation_next_pick_integration_test.go` verifies deterministic candidate/replay behavior; add a normal Flutter-to-API fixture for the literal “What should I watch next?”. |
| Stateless ordinary chat and `title_query`/`title_type` | Current: generic chat/title-query requests use the router's model-required ordinary-conversation branch. `title_query` does not itself dispatch to discussion. Later model intent classification is planned. | Go validates candidate keys and output. Cover request validation, disabled/unavailable, malformed selection, cancellation and no model call on deterministic routes. |
| Explicit `discussion` DTO from Flutter | Current: the router selects the discussion branch, whose specialist does deterministic title/progress resolution and no model call. | Go owns exact title match, consented library progress and spoiler boundary. `conversation_discussion_integration_test.go` checks consent, cross-account isolation, replay, ambiguity and zero model calls. |
| Thread create/list/get/delete and saved turn submit | Current: saved turns use the same router for execution; CRUD stays deterministic. Replay is exact-request idempotent and model-required replays are capability-gated. | Owner-scoped in `conversation_threads.go`; 30-day idle expiry and 50-thread cap. Deletion cancels pending runs. Existing coverage includes replay and cancellation; add cross-owner, expiry and disabled-provider replay cases. |
| Thread turn cancellation | Deterministic lifecycle | Authenticated owner-scoped pending-turn state is committed before request cancellation. `CancelConversationThreadTurn` in `conversation_threads.go:725` is the authority. Test cancellation before/after completion and no late persistence. |
| Model-offer watchlist/episode action | `watchlist_proposal` or `episode_watched_proposal` branch creates typed proposal only | Proposal confirmation, cancellation, verification and safe retry remain deterministic Go handlers in `conversation_proposals.go:175–406`; require owner/session/expiry/current-state validation and reserved idempotent operation. Cover with `conversation_action_test.go` and proposal lifecycle tests. |
| Explicit taste statement in saved thread | Current: closed `memory_proposal` branch dispatches to the deterministic proposal parser; taste confirm/cancel remain lifecycle routes. | Existing parser in `taste_conversation.go:141` produces a pending proposal. Tests include `conversation_discussion_integration_test.go` and Flutter `taste_proposal_test.dart`. |
| Proposal/thread read and replay | Deterministic lifecycle, never model directed | Recheck owner, expiry, applicable feature/consent and proposal state before returning or acting. Tests must prove no replay bypass after gate/consent revocation and deleted-thread behavior. |
| `/commands/resolve` typed command | Current: deterministic parser emits a closed command intent, then the shared router dispatches `cancel`, `command_next_up`, or `command_mark_watched`; AI capability does not gate these routes. | `commands.go` caps text at 512 chars and validates coordinates (season ≤99, season episode ≤9999, absolute episode ≤99999). `TestParseCommand` proves phrase parsing; router tests cover dispatch. Existing confirm/cancel/replay PostgreSQL test proves mutation lifecycle. |
| Flutter voice capture and `/commands/transcribe` | Transcription produces text only, then user reviews and resolves through command/chat entrypoint | `commands_screen.dart` displays transcript and submits explicit scope/selection; `conversation_voice.dart` transcribes for input. No transcript auto-confirms. Tests: `TestTranscribePostgresAuthAndAccountLimit`, `TestTranscribeProviderFailureMappingPostgres`; add empty/noisy transcript and verify no mutation. |
| Command proposal confirmation/cancel | Deterministic exact-target lifecycle, outside model dispatch | Proposal lifetime is two minutes and binds owner/session hash/target. Existing `TestCommandsConfirmCancelAndReplayPostgres` covers it. Watchlist submit/verify/retry requires fresh absence proof and one claim; covered by `TestWatchlistStrandedSubmitReplayIsVerifyOnlyPostgres`, `TestWatchlistRetryClaimsProofOncePostgres`, and `TestWatchedEpisodeConcurrentAndRestartPostgres`. |

The mobile callers are `app/lib/features/conversation/data/conversation_repository.dart`, `conversation_history_screen.dart`, and `conversation_thread_screen.dart`, routed through `app/lib/app/router.dart`. Drafts separately serialize discussion and next-pick consent fields. API route registration is in `api/cmd/api.go:83–102`. Request text is size limited and validated in `conversation.go`; saved turns reject client-provided context and use a request-scoped timeout. Stateless and saved model-required Conversation routes now share the instance capability gate; deterministic discussion, next-pick, and command routes remain available when AI workflows are disabled.

At the pinned PocketFlow revision, `PocketFlowError.Unwrap` preserves causes, while built-in retry waits do not honor cancellation and shared state is map-backed. The new router uses one attempt per node and checks request context between nodes. After pure validation and before session/database and consented data retrieval, model-required Conversation turns receive an eight-second deadline covering those operations and model execution. Saved-turn finalization uses its separate three-second context to persist cancellation receipts; retries with the same turn ID return that receipt. The declared model/read/token ceilings are not all enforced yet. `AI_WORKFLOWS_ENABLED` defaults false, and `/api/v1/instance` reports disabled, misconfigured, or available capability. This is startup-derived configuration, not a live provider health check ([`instruction_router.go:31-87`](../../../api/internal/auth/instruction_router.go:31), [`conversation.go:179-204`](../../../api/internal/auth/conversation.go:179), [`conversation.go:494-499`](../../../api/internal/auth/conversation.go:494), [`conversation_threads.go:415-417`](../../../api/internal/auth/conversation_threads.go:415), [`conversation_threads.go:655-695`](../../../api/internal/auth/conversation_threads.go:655), [`conversation_threads.go:730-770`](../../../api/internal/auth/conversation_threads.go:730), [`main.go:82-87`](../../../api/cmd/main.go:82), [`handler.go:56-75`](../../../api/internal/auth/handler.go:56), [`handler.go:118-128`](../../../api/internal/auth/handler.go:118)).

Slice 0.2.2 now connects typed `runInstructionRoute` PocketFlow dispatch to `/commands/resolve` and Conversation turns. The request-scoped graph validates a closed intent, selects a named edge, checks model capability when required, and dispatches the typed result; nodes make one attempt and honor context cancellation ([`instruction_router.go:31-87`](../../../api/internal/auth/instruction_router.go:31), [`instruction_router.go:112-136`](../../../api/internal/auth/instruction_router.go:112)). Commands still parse deterministically before graph dispatch, so current command operations stay available with AI disabled ([`commands.go:71-96`](../../../api/internal/auth/commands.go:71)). Conversation dispatch sends next-pick and discussion intents to their existing specialist handlers; other intents use the legacy Conversation handler ([`conversation.go:462-528`](../../../api/internal/auth/conversation.go:462)). `AI_WORKFLOWS_ENABLED` defaults false. `/api/v1/instance` reports `disabled`, `misconfigured`, or `available`; malformed provider configuration fails startup validation ([`main.go:82-87`](../../../api/cmd/main.go:82), [`handler.go:56-75`](../../../api/internal/auth/handler.go:56), [`handler.go:118-128`](../../../api/internal/auth/handler.go:118), [`config.go:48-59`](../../../api/internal/auth/config.go:48)). After request validation, model-required Conversation turns start an eight-second context before session/database and consented input retrieval; fresh calls return matching disabled/misconfigured state, `unavailable` for runtime provider errors, or `canceled` for cancellation/deadline. Saved-turn cancellation is finalized with a separate three-second context and replays as a canceled receipt for the same turn ID. Saved POST replay rechecks capability before lookup; because capability is configuration-derived and replay does not contact the provider, an exact replay is allowed when configured capability remains available during a temporary provider outage. Saved-thread GET redacts completed model-required output when capability is disabled or misconfigured ([`conversation.go:179-204`](../../../api/internal/auth/conversation.go:179), [`conversation.go:494-528`](../../../api/internal/auth/conversation.go:494), [`conversation_threads.go:257-319`](../../../api/internal/auth/conversation_threads.go:257), [`conversation_threads.go:377-417`](../../../api/internal/auth/conversation_threads.go:377), [`conversation_threads.go:655-695`](../../../api/internal/auth/conversation_threads.go:655), [`conversation_threads.go:730-770`](../../../api/internal/auth/conversation_threads.go:730)). These changes do not turn model text into authority: command targeting remains deterministic, and action proposals still require the existing explicit confirmation, cancellation, verification, and retry paths. The planning ceiling constants remain non-enforcing. Direct library, next-up, discovery, catalog, and lifecycle routes retain deterministic handlers. Runtime gate coverage and live provider/emulator behavior are not established by this documentation update.

Plan 05 is present as implemented discussion progress/spoiler behavior and local integration fixtures, but this audit does not establish that every Plan 05 contract is merged and independently reviewed. Confirm that prerequisite explicitly before migrating discussion internals. No live provider or physical-device behavior is evidenced by this matrix.

### Additional deterministic read and recommendation entry points

| Current route and Flutter caller | Intended branch/path and authority | Existing acceptance test / required addition |
|---|---|---|
| `GET /library`, Flutter library repository/screen | Deterministic authenticated owner-scoped snapshot and refresh; no model dispatch | `TestLibrarySyncPostgres`, `TestLibraryRemovalReaddAndDuplicateOrderingPostgres`; retain account isolation and freshness. |
| `GET /next-up`, `NextUpRepository` and `NextUpScreen` | Deterministic provider/library projection; model cannot mark episodes | `TestNextUpPostgres`; preserve typed coordinates and missing/unsupported states. |
| `GET /search`, catalog search caller and title detail screen | Closed-router `search` read branch only for chat requests; direct search/details stay deterministic and authenticated | `TestCatalogRequestsUseOfficialSearchShapeAndRequiredParameters`, `TestCatalogDetailsExtractOptionalMetadataAndKeepSearchLean`; test read cap and no model call on direct navigation. |
| `GET /discovery`, `DiscoveryRepository` and `DiscoveryScreen` | Deterministic shared feed/cache; read evidence only | `TestDiscoveryPostgresCacheAndStaleFallback`, `TestDiscoveryPostgresInitialUnavailableAndAuth`; preserve stale fallback and avoid account leakage. |
| `GET /recommendations`, `DiscoveryScreen` Recommendations tab | `recommendation` specialist may reuse deterministic ranking; direct endpoint remains deterministic | `TestRecommendationsPostgresAccountScopedRankingAndColdStart`, `TestRecommendationsPostgresImpressionReplayAndAccountScope`, `TestRecommendationsPostgresConsentRecheckAndReplayRevocation`. |
| `POST /recommendations/tonight`, `TonightScreen` and `DiscoveryRepository` | Named `tonight` specialist with Go-owned constraints, ranking, fingerprint and persistence. Current implementation selects discovery candidates only | `TestTonightPostgresPersistsAndReplaysWithoutDiscovery`, `TestTonightPostgresUnavailableRetryNoFitAndStaleCache`, `TestTonightTasteReplayStopsAfterConsentRevocation`. Add off-trending saved-title winner, correction changes next pick, literal chat journey and Together privacy. |
| Recommendation feedback GET/POST/PUT/DELETE, feedback repository/controls | Deterministic owner-scoped impression lifecycle; recommendation may read only eligible signals | `TestRecommendationFeedbackPostgresReplayScopeAndUniqueness`, `TestRecommendationFeedbackRankingSignalsAreOwnerScopedAndCurrent`, `TestRecommendationFeedbackPostgresReadReviseDeleteAndExactRetries`. |

Saved-thread action proposal verification and retry are separate from model dispatch. Relevant tests include `TestConversationRecommendationImpressionsReplayAndOutliveThreadPostgres`, `TestConversationThreadEpisodeProposalLoadsPersistedNextUpPostgres`, and the watchlist stranded-submit/retry-claim tests above. Add explicit saved proposal confirm replay, cancel, verify, retry, expiry and cross-owner cases before treating lifecycle coverage as complete.

Tonight retrieval prerequisite: current `tonight.go` builds its candidate set only from `discovery.Sections[].Items`; the library contributes exclusions and type signals, not saved watchlist candidates. Plan 01’s off-trending candidate retrieval therefore remains unimplemented in this checkout and must land through the shared deterministic retrieval service before the personal-pick acceptance claims can be tested. Discovery cache freshness is one hour and process-local. Existing Tonight tests/evaluation do not establish that a saved off-trending title can win, that a taste correction changes the next result, or that Flutter’s literal “What should I watch next?” reaches the normal API path. Add those as explicit Phase 1/2 acceptance cases, alongside Together privacy and feedback exclusion.

### Slice 0.1 — Resolve the existing data and model contracts

**Scout:** Inspect merged plan 01–05 contracts; all routes in `api/cmd/api.go`; `commands.go`, `conversation.go`, `conversation_threads.go`, proposal handlers, `speech.go`, model client, config/capability wiring, provider/cache adapters, thread consent and replay checks, API docs, relevant Flutter chat/command/voice screens, and pinned PocketFlow-Go source. Deliver a route × intent × read/write × consent × model-call inventory. Verify exact command phrases/regex and bounds, request/response state enums, confirmation/verify/retry semantics, existing context/taste/library/spoiler consent fields, cancellation/idempotency behavior, model and provider limits, cache ownership/freshness, and visual states. Identify missing contracts, do not infer unsupported commands.

**Implement:** No production implementation. A planning worker verifies and corrects the inventories above and records actual-versus-proposed capability gates, command/schema precedence, service ownership, provider/cache paths, per-route budgets and disabled legacy behavior in this plan. Also resolve (a) Tonight retrieval source/cap, (b) factual evidence IDs and ranking inputs, (c) model client/config, (d) operator enablement and unavailable state, (e) idempotency/persistence ownership, and (f) visual states. Responsibilities may not overlap.

**Review:** Independent reviewer verifies every asserted existing behavior against the code and checks that no plan 01–05 contract is redefined. Review exact PocketFlow-Go APIs, cancellation/error behavior and default retry behavior at the pinned revision. Return findings with paths/lines.

**Fix:** Planning fixer corrects unsupported assumptions and ambiguous fields. Repeat review/fix until PASS.

**Document:** Dedicated docs agent updates only this plan and cross-links to changed prerequisite docs if the verified contracts require it. Documentation reviewer checks path names, consent terms, source contracts, and that no implementation behavior is represented as already shipped.

**Commit:** Dedicated commit agent commits the approved plan contract before production slices start.

**Acceptance:** Every consumed data field and owner has a verified source; feature gate semantics are explicit; model path, cancellation/error handling, replay behavior, test doubles, and PocketFlow graph scope are implementable without inventing APIs.

## Phase 0.2 — Establish the app-wide PocketFlow instruction router before Tonight

These slices ship before Tonight’s recommendation workflow. The goal is a safe shared dispatch boundary, not a general-purpose autonomous agent. Keep the existing HTTP endpoints and response contracts compatible unless a separately reviewed API change is necessary. Legacy behavior is explicit: when the AI instance gate/provider is off, `/commands/resolve` uses its current deterministic parser, chat preserves current deterministic/request handling and returns its established disabled state when the model-backed path is unavailable, and `/commands/transcribe` only produces text; it never causes an action by itself.

### Slice 0.2.1 — Define closed intent and typed workflow contracts

**Goal:** Give command and chat entry points one versioned, closed intent vocabulary with deterministic precedence, bounded context and typed subflow inputs/outputs. This is a routing contract, not a semantic expansion of currently supported commands.

**Scout:** Confirm the inventory in “Verified project context”; inspect Flutter request construction and every command/thread proposal state. Produce a machine-readable mapping from current request shape/phrase to enum/state, including unsupported cases, bounds, read dependency, confirmation requirement and cancellation behavior. Report any mismatch between mobile and API contracts.

**Implement:** Backend contract worker proposes (a) closed enums: `cancel`, `command_next_up`, `command_mark_watched`, `recommendation`, `discussion`, `watchlist_proposal`, `episode_watched_proposal`, `clarify`, `unsupported`; (b) typed normalized slots referencing only server-validated IDs/candidate keys; (c) separate `single_intent` vs `multi_intent` classification, with multi-intent accepted only when actions are independent, otherwise ask one concise clarification; (d) exact limits and terminal states. A second worker updates no behavior and owns contract tests/fixture table. Preserve existing wire shapes first; document any additive fields and migration compatibility.

**Review:** Reviewer checks inventory against Go parser/regexes, endpoint DTOs, provider action offers, mobile calls and tests; checks that unsupported and negated input does not become an action, that explicit structured fields outrank text, and that consent never comes from model output.

**Fix:** Contract/test fixers resolve every finding; rerun review until PASS.

**Document:** Dedicated agent records actual and proposed schemas in the matching API docs and this plan, documenting whether a field is compatibility-only or newly proposed.

**Commit:** Dedicated commit agent commits the approved contract/test slice before routing implementation.

**Acceptance:** Every currently supported phrase/path has an explicit mapping and every unsupported/ambiguous case has a defined result; no wire behavior is claimed as implemented until code lands.

### Slice 0.2.2 — Add shared opt-in capability gate and bounded router flow

**Goal:** Route only AI-enabled requests through PocketFlow. Retain deterministic command fallback while disabled and preserve existing chat disabled semantics. Capability is instance operator opt-in AND configured supported model client; feature-specific gates may further restrict access. New AI pathways default off.

**Scout:** Trace `CONVERSATION_PROVIDER`, startup config, current `conversationEnabled`, `GET /instance`, handler construction, exact client capability and Flutter feature state. Verify pinned `PocketFlow-Go` APIs and cancellation propagation; identify whether one reusable typed flow runner can be used without an application-wide generic agent framework.

**Implement:** Worker A owns config/capability and a non-secret response capability surface if an established place exists. Worker B owns the minimal PocketFlow router: `ValidateRequest → ResolveStructuredPrecedence → ClassifyClosedIntent → GateFeatureCapability → DispatchSpecialist → ValidateResult`; every branch ends in an explicit result. Node output is an enum/typed DTO, never free-form executable commands. Worker C adapts `/commands/resolve` and `/conversation/turn` entrypoints to the router without changing deterministic services or existing model subflows. Do not add a database, external memory provider, vector store, Redis, generic tool registry or queue. Respect current request cancellation; no LLM call on deterministic routes.

**Review:** Reviewer verifies default-off, gate combinations, old deterministic parser parity, no AI false labeling, request/response compatibility, cancellation, provider outage, feature gate checked before replay and no writes inside router/model nodes. Verify only one model call maximum per turn and configured limits.

**Fix:** Bounded fixers address findings; repeat review and applicable gates until PASS.

**Document:** Dedicated API docs agent updates config, commands and conversation module docs plus docs map as required. Document the gates, flow edges, disabled legacy path and fact that PocketFlow is newly introduced only after this slice.

**Commit:** Dedicated commit agent commits approved code/tests/docs.

**Acceptance:** `/commands/resolve` and chat turn share a bounded typed dispatch layer; disabled mode preserves the documented legacy behavior; route outputs and model calls cannot bypass deterministic validators.

### Slice 0.2.3 — Route voice, clarification and multi-intent safely

**Goal:** Treat speech as a text-input convenience and resolve ambiguity without accidental actions or decision paralysis.

**Scout:** Trace Flutter voice capture/transcription request and API transcribe response, command context/selection fields, thread turn cancellation and pending proposal lifecycle. Establish actual support for reference resolution and whether the client can render a single clarification and answer it.

**Implement:** Voice worker keeps `/commands/transcribe` as transcription only, then passes transcript plus current explicit scope/context through the same intent router. It must not auto-confirm. Clarification worker adds at most one targeted question when a required title, target, scope or independent action choice is missing; follow-up is correlated with the same thread/turn and bounded context only when context consent is set. Multi-intent worker splits only independent read-only intents; any intent containing a write, conflicting target or dependency is clarified and not partially executed. Model output is schema validated and can only fill allowlisted slots; server revalidates targets against current library/catalog state. If the existing Flutter UI cannot represent clarification or multi-result cards, make a minimal UI change or explicitly defer the unsupported multi-intent subset rather than returning a response the app cannot display.

**Review:** Reviewer tests transcription-only behavior, empty/noisy transcript, repeated/canceled turns, ambiguous title, ambiguous pronoun with/without context consent, two independent reads, read + write, conflicting writes, and prompt injection. Visual worker runs Flutter analyze/tests and captures each changed state (clarification, transcript review, canceled, unsupported); independent reviewer opens screenshots and records paths, viewport/device/fixture context and PASS/fail in slice evidence.

**Fix:** Fixers resolve behavior, accessibility and visual findings; repeat tests and screenshot review until PASS.

**Document:** Docs agent updates speech/chat API and app docs with transcript consent, clarification and supported multi-intent subset; stores screenshot evidence references.

**Commit:** Dedicated commit agent commits after review and visual evidence approval.

**Acceptance:** Voice never performs a write automatically; one clarification maximum per turn; partial execution does not occur when any bundled intent is unsafe/ambiguous; all changed visual states have independently reviewed screenshots.

**Current checkout evidence (implementation in review):** The Commands screen sends transcription text and its current scope/context through `/commands/resolve`; a transcript of `yes` does not call `/commands/confirm`, while typed `yes` still confirms only an active prompt. Focused Flutter widget coverage checks empty/noisy transcription, a recognized watched command, spoken `yes` with the prompt retained, and explicit button confirmation ([`commands_screen.dart`](../../../app/lib/features/commands/presentation/commands_screen.dart:340), [`widget_test.dart`](../../../app/test/widget_test.dart:2540)). Saved-thread transcription populates the composer for review; only **Send** submits it. An unchanged voice transcript reads a completed reply aloud after Send; editing it clears voice origin and disables that readback. Action readback directs the user to tap **Confirm** ([`conversation_thread_screen.dart`](../../../app/lib/features/conversation/presentation/conversation_thread_screen.dart:551), [`simkl_sign_in_test.dart`](../../../app/integration_test/simkl_sign_in_test.dart:1985)). The local fixture journey checks that transcript `yes` stays in the composer, does not mutate the pending proposal, and only a Confirm tap performs the action; it also checks reply playback follows Send. The Conversation router returns one plain-reply clarification before model dispatch for multiple recognized reads, multiple writes, mixed read/write clauses, or bundles of more than four clauses. API tests check the clarification has no model call, card, or proposal and that explicit structured fields take precedence ([`instruction_clarification.go`](../../../api/internal/auth/instruction_clarification.go:22), [`instruction_clarification_test.go`](../../../api/internal/auth/instruction_clarification_test.go:10)). No clarification state is persisted or correlated with a follow-up; a follow-up is a new request with its own per-turn consent. These are synthetic-fixture tests, not live-provider or physical-device evidence.

**Focused emulator evidence (current source, 2026-12-07):** The saved-thread captures are `docs/images/screenshots/plan-06-slice-023-pending-confirmation-current.png` (pending action before recording), `.../plan-06-slice-023-voice-transcript-current.png` (transcript `yes` after proposal read-aloud, with Confirm/Cancel still available), and `.../plan-06-slice-023-compound-clarification-current.png` (compound request and plain clarification). They show synthetic Fixture Show (SIMKL 91), season 2 episode 4, using fake speech/transcription. The Commands captures are `docs/images/screenshots/plan-06-slice-023-command-pending-current.png` and `.../plan-06-slice-023-command-transcript-current.png`, showing `Mark Fixture Show S2E4 watched` and transcript `yes`; the latter retains Confirm watched/Cancel and says to select Confirm watched. Its focused Android fixture test passed with zero confirmation requests. All five repo captures use a Pixel 7a API 36.1 Google APIs Play Store x86_64 AVD `MiloVisualAPI36` (1080×2400 physical, about 411×914 logical, density 420), dark theme, text scale 1.0; source was HEAD 76ebe21d plus current uncommitted app changes. An independent reviewer visually approved the saved-thread and Commands in-app states. **Matched baseline comparisons:** The Commands baseline captures are `docs/images/screenshots/plan-06-slice-023-command-pending-baseline.png` and `docs/images/screenshots/plan-06-slice-023-command-transcript-baseline.png`; the saved-thread baseline captures are `docs/images/screenshots/plan-06-slice-023-saved-thread-pending-baseline.png` and `docs/images/screenshots/plan-06-slice-023-saved-thread-transcript-baseline.png`. They were captured from baseline SHA 76ebe21d on the same Pixel 7a API 36.1 AVD profile, dimensions, dark theme, text scale, and corresponding synthetic fixtures as the current captures. The Commands baseline transcript `yes` automatically submitted the update (Update sent/Check result), and its fixture passed with `confirmations == 1`; the current pair leaves Confirm/Cancel visible and its focused fixture passed with zero confirmation requests. In the saved-thread baseline transcript screenshot, the composer is empty and the stale pending proposal card remains visible, so the image alone does not show whether mutation occurred. The baseline fixture assertion records voice `yes` invoking confirmation (`confirmCount == 1`). The current screenshot shows `yes` in the composer with the pending controls still visible; its fixture reports `confirmCount == 0` until explicit Confirm. Both baseline fixture runs passed. An independent reviewer inspected both matched comparisons. All captures are focused emulator fixture evidence, not a complete journey, live-provider behavior, or physical-device behavior.

### Slice 0.2.4 — Add bounded read and confirmed write specialist workflows

**Goal:** Make supported reads useful and personal, and make supported writes safe proposals with deterministic confirmation, cancel, verification and retry lifecycle.

**Scout:** Inventory only current read services/caches used by library/next-up, title search/details, recommendations, discussion progress, taste preferences and thread history. Record source, freshness, consent, per-turn call limit and stale behavior. Trace command confirmation rows, conversation action/taste proposal records, `/watchlist/operations`, `/episodes/watched`, proposal confirm/cancel/verify/retry handlers, and SIMKL operation idempotency.

**Implement:** Read specialist may request at most 3 server-owned bounded reads from existing services, in parallel only where independent and safe; cache/provider calls stay behind typed Go interfaces with freshness and account authorization checked per call. Read results are evidence, not instructions. Supported write intents (`mark/set watched`, add to watchlist, mark currently/explicit episode watched, taste-memory proposal) only create a typed proposal from a server-validated target. PocketFlow/model cannot call mutation endpoints or confirm. Existing deterministic handlers own explicit confirmation, cancellation, verification and retry idempotency. Confirmation must bind owner/session/proposal/version/expiry; re-check authorization, consent and current state at confirm. Reject replayed, expired, stale, cross-account or duplicate actions safely. Failed verification exposes retry only through current safe retry contract.

**Review:** Reviewer exercises each currently supported write and lifecycle state; checks no model output can invent title IDs, bypass proposal, alter confirmation, or trigger SIMKL writes; checks read caps, cache freshness and consent; verifies deterministic route parity when AI is disabled. Review local fixtures only and label any live-provider behavior unverified.

**Fix:** Fixers address findings and repeat independent review until PASS.

**Document:** Dedicated docs agent updates command, watchlist, episode, conversation/thread/proposal and memory module docs and any schema/architecture docs affected. State provider/local-fixture evidence separately.

**Commit:** Dedicated commit agent commits the approved slice before Tonight work starts.

**Acceptance:** Reads are bounded and consented; writes remain proposal → explicit confirmation → deterministic verification/retry; cancellation and disabled mode cannot accidentally execute or imply success.

After Slice 0.2.4, the shared router contract and behavior must be committed and stable before Phase 1 starts. Tonight becomes a recommendation specialist subflow routed through this architecture, with its own feature gate and selector budgets.

## Phase 1 — Build the bounded recommendation decision workflow

### Slice 1.1 — Add the instance gate and capability state

**Goal:** Introduce a distinct, default-off instance setting for AI Tonight. AI availability requires both operator opt-in and a fully configured supported model client. Keep this independent from ordinary conversation availability. Use the repository’s actual instance configuration mechanism; current evidence suggests environment-backed startup configuration, so do not invent an admin settings UI unless the scout finds a shipped, authorized instance-control surface.

**Scout:** Inspect startup config parsing, validation, health/readiness/config status, instance settings API/UI, tests and deployment docs. Determine the canonical config variable/type, boolean parsing and hot-reload semantics. Inspect whether the provider exposes a safe capability check without a live billable call. Report exact startup and runtime access points.

**Implement:** Backend worker adds `TONIGHT_AI_ENABLED` (or the project’s verified equivalent), default false, and derives `tonightAIAvailable = operatorEnabled && configuredModelClientUsable`. Validate invalid/partial configuration clearly at startup or report the feature unavailable without affecting the rest of the service, consistent with existing conventions. Add a non-sensitive health/config status field if the existing capability surface supports it. Keep raw keys private. UI/data worker surfaces a structured disabled/unavailable state only if the instance UI has an established settings/status pattern; otherwise present a clear message in Tonight and document operator config. Do not add provider credentials to client configuration.

**Review:** Independent reviewer tests defaults, each gate combination, malformed config, missing provider/client, startup behavior, conversation unaffected, and that capability status cannot disclose secrets. Confirm the two gates are independent and both required.

**Fix:** Assign each issue to a bounded fixer; rerun review until PASS.

**Document:** Dedicated docs agent updates the matching `api/docs/` configuration/module doc, `api/docs/README.md` map if needed, operational config docs and any relevant architecture/API docs. Document default-off behavior, required provider configuration, restart/hot-reload semantics, and safe local verification. Documentation reviewer confirms docs match code.

**Commit:** Dedicated agent commits code/tests/docs after PASS.

**Acceptance:** A clean instance reports AI Tonight disabled by default. Enabling only the feature flag without a configured provider remains unavailable; configuring the provider without feature opt-in remains disabled. Enabling both makes the capability available. Existing Conversation behavior is unchanged.

### Slice 1.2 — Implement retrieval, shortlist, and PocketFlow decision graph

**Goal:** Construct a small, explicit, auditable workflow that returns one candidate key selected from a server-owned shortlist. Retrieval and eligibility remain deterministic; the LLM only chooses among eligible options and references evidence.

**Scout:** Trace plan 01 ranker/candidate evidence and catalog retrieval; SIMKL watchlist cache/library snapshot; consented taste/rating reads; feedback and impression stores; provider request interface; PocketFlow-Go `Flow`, `Node`, cancellation, error, and retry behavior at the pinned commit. Provide an exact node graph and shared-state DTO proposal, call/transaction diagram, input/output caps, and complete fixture list before implementation.

**Implement:** Backend workers have non-overlapping ownership: (A) retrieval/evidence DTO and shared-ranker integration; (B) PocketFlow node wiring and model adapter using the already-configured client; (C) deterministic unit/integration fixtures and evaluation harness. The main orchestrator approves the written interface before workers start. Suggested bounded graph: `GateAndValidate → RetrieveAndFilter → BuildShortlist → ModelSelect → ValidateGrounding → PersistImpression`; use explicit terminal outcomes for `disabled`, `no_fit`, `insufficient_evidence`, `provider_unavailable`, `invalid_model_output`, and `success`. Each node uses typed inputs/outputs in the shared store and must respect request `context.Context`. Prep/Exec/Post errors remain distinguishable; cancellation and deadline cause no persistence. Do not hold DB transactions across `ModelSelect`. Use the existing request ID/fingerprint/owner receipt contract; re-check feature gate, consent, and evidence version before `PersistImpression`.

The deterministic retrieval node separately records source classes: eligible watchlist items and discovery/exploration candidates. It applies watched/excluded/hard constraint rules before dedupe and shortlist, and uses rated/loved/confirmed preference seeds only through their consented provenance. Rank/score ordering and candidate keys are server-owned. The model input contains only the capped candidates, relevant safe facts, plain-language ephemeral constraint summary, and bounded normalized taste facts permitted by consent. Output is strict structured data with one candidate key plus evidence references; no tools, URLs, identity fields, actions or profile writes. Validate all returned keys and evidence IDs against the exact request snapshot.

PocketFlow must not introduce an unconstrained agent loop. Disable retries for the billable model node unless an explicit provider-safe idempotent retry policy is documented; no whole-flow retry after persistence. Any retry has a small fixed maximum, obeys cancellation/deadline, and cannot duplicate model charges or writes. Preserve source error with `errors.Is/As`, including context cancellation through PocketFlow wrappers.

**Review:** Independent reviewer inspects code and runs focused tests. Verify consent removal/revocation, watchlist vs exploration source balance, rated/loved seed provenance, hard constraints before model, account/instance isolation, output allowlisting, no unsupported factual claims, no raw prompt logging, no provider call when disabled, no model call on replay, no DB transaction across provider call, duplicate/concurrent request semantics, cancellation, timeout, and complete no-fit/error flow. Evaluate representative local fixtures (strong watchlist fit, strong exploration fit, conflicting taste vs tonight constraint, sparse/no taste, stale catalog, watched target, unknown runtime, together constraints, malicious title text, provider timeout, malformed/out-of-shortlist output).

**Fix:** Bounded fixers address each finding with disjoint files where possible. Reviewer repeats the full relevant review/test set until PASS; no acceptance by waived prompt-only safeguards.

**Document:** Dedicated docs agent updates the matching API module docs (likely recommendations/tonight and model/config docs), `api/docs/README.md` map, `api/docs/TEMPLATE.md` format compliance, architecture/schema docs only if behavior changes, and PocketFlow design notes if the repository maintains them. Record node responsibilities, data minimization, error states, caps, replay gate order, retry/timeout semantics, and which local fixture results are not live provider verification. Documentation reviewer compares each claim to code/tests.

**Commit:** Dedicated commit agent commits code, focused tests, and docs after reviewer PASS. Record commit SHA and fixture/gate evidence before proceeding.

**API gates:** From `api/`, run `task sqlc:generate` (verify generated diff is expected and complete), `task test`, `task lint`, and required disposable-PostgreSQL integration/migration checks for persistence changes. No live SIMKL/model credentials.

**Acceptance:** For identical candidate/evidence/model fixture snapshots, output is deterministic. The model can select only one of the allowed candidates and can cite only evidence supplied to that call. Untrusted text cannot expand authority. All failed, canceled, disabled, empty, and stale paths return explicit structured states and create no invalid impression. Consent and feature state are rechecked before replay and persistence. Tests prove no raw private context is logged or retained.

## Phase 2 — Make it a decisive, human product

### Slice 2.1 — Connect the AI mode to Tonight without decision paralysis

**Goal:** Make AI mode visible as an explicit opt-in capability and return a single understandable pick. The screen asks only for a missing high-value constraint, shows a concise personal reason grounded in visible evidence, and gives the user an easy next action.

**Scout:** Inspect merged API DTO/errors, current Tonight screen and state management, instance capability/status path, theme/components/accessibility, title detail actions, all navigation entry points, and app fixture setup. Return current screenshot baseline and map every backend terminal state to a UI state. Identify whether AI mode is a distinct user control or instance-provided capability and avoid implying users can enable server AI themselves.

**Implement:** UI worker owns screen/presentation and client worker owns repository/DTO mapping. The UI shows an `AI pick` affordance only when server capability is available; if disabled, explain briefly and offer only the valid existing non-AI Tonight path if the product supports it, with explicit labeling. No hidden downgrade. Ask at most one material clarification; otherwise start. Show one featured title, one rationale, one evidence/source detail, one trade-off/unknown only when useful, freshness when it changes trust, and one clear primary action. `Show me another` and refinement stay progressive and bounded. Add clear loading, no-fit, unavailable, timeout, retry, offline, consent-off, and expired/replay states. Do not show chain-of-thought, raw profile facts, or a multi-card wall. Together mode explains its constraints are temporary.

**Visual evidence:** The UI worker runs the app with synthetic local fixtures and captures labeled screenshots for the enabled state, disabled instance, unavailable provider, consent-off/neutral pick, personalized pick, no-fit, uncertainty, timeout/retry, together mode, and show-another/refinement states. Save screenshots under the repo’s established visual evidence folder and record repository-relative paths, app/device or emulator, viewport, theme, text scale, fixture identity, date, and exact state in a short evidence index. Cover light/dark, narrow/wide layouts where relevant, and large text/accessibility. Never use private account data or represent emulator checks as physical-device verification.

**Review:** Independent reviewer runs app and inspects every screenshot alongside the implemented flow. Verify first-screen decision simplicity, responsive layout, contrast, semantic labels, keyboard/screen-reader flow, no fake AI fallback, no accidental personal-memory disclosure, content clarity and error recoverability. Also check typed IDs/actions and request consent mapping. Screenshot review must include the evidence index and confirm each image reflects a real rendered synthetic state.

**Fix:** UI worker/fixer corrects visual and functional findings. Recapture affected screenshots and re-run independent visual review until PASS. A stale screenshot does not count as verification.

**Document:** Dedicated app-doc agent updates the screen/feature guide and app docs; API docs agent updates endpoint/error examples if client contract changed. Documentation reviewer checks instructions, screenshots, and UI/API state names align.

**Commit:** Dedicated commit agent commits app/API integration and docs only after code, visual and documentation reviews pass.

**App gates:** From `app/`, run `flutter analyze` and `flutter test`; run focused widget tests for each state. Record emulator availability and any physical-device verification separately.

**Acceptance:** A user can understand the feature’s availability, request one pick, see why it was chosen and what uncertainty remains, start the title’s existing detail flow, ask for another/refine, and recover from every terminal state without being forced to compare a grid. Screenshots demonstrate the actual changed layouts and states.

### Slice 2.2 — Add feedback loop and measurable quality checks

**Goal:** Use explicit outcomes to assess whether the system is useful and to improve future deterministic retrieval, without treating clicks/completions as proof of love or silently writing taste memory.

**Scout:** Inspect merged plan 04 feedback/outcome contracts, Tonight impression lifecycle/expiry, plan 02 memory write confirmation, aggregate telemetry/privacy constraints, fixture evaluator patterns and UI feedback affordances. Identify what can be measured without new PII or an unreviewed profile write.

**Implement:** Backend worker adds only minimal aggregate signals and offline fixture evaluator around the real retrieval/shortlist/model-selection contract. Track eligible measures separately: impression generated, deliberate “Loved it”/“Not for me”/“Not tonight,” later verified completion/watch outcome, model/provider state, latency and token/cost totals. Keep all owner/title level records inside existing account-scoped contracts/retention; aggregate metrics must not contain user or title IDs. Do not treat completion as positive preference and do not convert any outcome to durable taste without the explicit plan 02 path. Evaluation fixtures include expected candidate eligibility, evidence support, no-fit abstention, consent removal, source class, and one-pick output; quality regressions fail CI based on explicit assertions rather than subjective claims. Add a small UI feedback affordance only if plan 04’s component is not already available; do not duplicate feedback systems.

**Visual evidence:** If this slice changes any UI, the UI worker runs every affected state and records screenshots with the Phase 2.1 evidence metadata. Independent reviewer checks each actual screenshot. Fixes require new captures and another screenshot review. If no UI changes, document that and do not manufacture screenshot claims.

**Review:** Reviewer checks metric privacy and definitions, feedback ownership/expiry, group-mode separation, durable-memory consent, evaluator reproducibility, no metric-driven silent model changes, and that every fixture verifies evidence grounding, not just schema validity. Review UI screenshots if changed.

**Fix:** Fixers resolve findings; repeat tests and independent review until PASS.

**Document:** Dedicated docs agent updates `api/docs/` recommendation telemetry/feedback docs and evaluation run instructions; update `docs/` operational/product docs only as needed. Documentation reviewer validates metric labels and limits, and states that fixture quality is not a guarantee of personal satisfaction.

**Commit:** Dedicated commit agent commits the approved slice and reports fixture evaluation and gates.

**Acceptance:** Feedback from AI Tonight uses the existing typed impression contract. The system distinguishes stated sentiment from observed watch outcomes. Evaluation can be run deterministically without live services, private data remains out of prompts/logs/aggregate metrics, and any taste-memory write requires the established user-authorized flow.

## Phase 3 — Migrate Milo’s other bounded AI workflows

The app-wide dispatch boundary and core command/chat routing are established in Phase 0.2; Tonight is the first recommendation specialist and product-quality vertical slice in Phases 1–2. Do not migrate these internals until the router and Tonight contracts are committed and reviewed. This phase moves eligible model orchestration inside specialist subflows while keeping deterministic business logic in ordinary Go services.

### Shared architecture contract for migrated workflows

- Use small feature-owned PocketFlow flows assembled from typed Go inputs/outputs and dispatched by the closed router from Phase 0.2. Do not build one global autonomous “Milo agent,” open-ended planner, generic tool registry, or graph database.
- Deterministic Go services own authorization, consent, database access, cache/provider retrieval, SIMKL operations, candidate eligibility, rank ordering, spoiler/progress boundary validation, durable writes, idempotency, rate/cost limits, and final response validation. PocketFlow nodes orchestrate these capabilities; they do not replace the services.
- Explicit specialist nodes are bounded functions with one declared input/output contract. For recommendation-bearing requests, permitted roles are: `IntentAndConstraints` (parse an already validated request into allowlisted intents/constraints), `CandidateRetrieval` (call the shared deterministic retrieval service; it does not query providers itself), `MemoryEvidence` (read only consented normalized facts through the memory service), `EvidencePack` (assemble references to verified facts), `ShortlistSelector` (optional LLM chooses from a fixed candidate key list), `SafetyAndConsentGate` (deterministic recheck), and `FinalAnswerRenderer` (server owns title facts/actions and can include only validated rationale). No specialist gets raw DB handles, credentials, arbitrary HTTP, SIMKL mutation, or unrestricted memory.
- For conversation, `HistoryContext` is a deterministic bounded assembler governed by the separate history-consent flag; `IntentAndConstraints` cannot override validated scopes; `ConversationSelector` chooses among server-supplied actions/cards; and the final response validator/renderer remains deterministic. Spoiler policy and safe-fact allowlisting always run in deterministic Go before model prose or facts are eligible for display.
- For memory proposals, model extraction may produce a *proposal candidate* only. Deterministic allowlist, provenance, ownership, consent, dedupe, expiry and explicit user confirmation stay in Go. No graph node may write a preference directly.
- For refinements, the client sends the existing bounded refinement contract; deterministic Go merges/validates constraints and rejects stale or cross-owner impression references. A model may map one short user refinement phrase to an allowlisted refinement intent only if existing deterministic parsing is insufficient and the experiment below justifies the extra call. The final candidate set is still produced by the common ranker.
- All flows propagate parent request context/deadline and distinguish canceled/deadline/provider/validation/storage errors. Retries are per-node and opt-in; no retry after a committed write, and no billable model retry without provider idempotency evidence. Shared state contains only versioned typed values, not arbitrary maps of user text. The graph produces one final user-facing answer/decision per request; internal node output is never streamed as multiple agent opinions.
- Preserve feature-level model gates and consent distinctions. A workflow cannot make a disabled provider path available. Every saved-turn replay and proposal confirmation/replay re-applies applicable feature, ownership, expiry and consent checks before returning sensitive AI-derived content.

### Slice 3.1 — Extract shared specialist nodes and migrate ordinary conversation internals

**Goal:** Move existing bounded conversation turn internals onto PocketFlow specialist nodes without changing the API, user-visible semantics or Phase 0.2 dispatch contract. Keep provider behavior, candidate cap, action confirmation, request cancellation, and existing output validation intact.

**Scout:** Map `api/internal/auth/conversation.go`, `api/internal/conversation/service.go`, model interface/provider, context/library consent reads, candidate/action proposal assembly, saved-turn persistence/replay, per-account concurrency/rate controls, prompt/input/output bounds, tests and `api/docs/conversation.md`. Compare each current deterministic stage with the shared architecture contract; identify exactly which functions stay ordinary Go services and which are flow nodes.

**Implement:** Worker A owns minimal typed flow DTO/runtime helpers; no generic router, tool API or service locator. Worker B adapts only ordinary Conversation orchestration to the nodes `ValidateTurn → AssembleConsentedContext → RetrieveCandidates → SelectBoundedResponse → ValidateOutput → PersistTurn/Proposal`; providers, retrieval, SQL and final output validation remain the existing deterministic services. Worker C owns parity and cancellation/error fixtures. Keep route/wire format and Phase 0.2 routing stable. Do not add a second model call, new memory source, or prompt context. Each worker has disjoint files and receives the agreed node contract before implementation.

**Review:** Independent reviewer verifies existing conversation tests/contracts, output/candidate authorization, no loss of consent or rate limits, cancellation/error preservation, safe replay, provider call count, and that PocketFlow contributes orchestration without duplicating business rules. Run gates independently.

**Fix:** Bounded fixers resolve all findings. Repeat tests and review until PASS.

**Document:** Dedicated docs agent updates `api/docs/conversation.md`, flow ownership/runtime notes and `api/docs/README.md` if module mapping changes. Document which steps are deterministic and which use the model. A documentation reviewer checks route examples and error semantics.

**Commit:** Dedicated agent commits the accepted backend/doc slice before the next migration.

**Acceptance:** Existing stateless and saved conversation behavior is compatible; deterministic fixture outputs are unchanged where model fixture output is identical; cancellation stops downstream work; no write occurs after a failed model/validator; consent-off context is absent; exact replay cannot bypass current authorization/expiry checks.

### Slice 3.2 — Migrate spoiler-aware discussion with deterministic spoiler gates

**Goal:** Orchestrate spoiler-safe discussion through PocketFlow while retaining a deterministic Go enforcement boundary. Model instructions are defense-in-depth, never the policy gate.

**Scout:** Inspect plan 05 implementation, progress-context resolver, allowed source/evidence model, safe-fact renderer, spoiler consent, numbering validation, conversation flow from 3.1, replay persistence, and existing spoiler fixtures. Identify all paths where model prose could bypass the renderer.

**Implement:** Worker A wires `ResolveDiscussionContext → RetrieveAllowedFacts → BuildSpoilerBoundEvidence → GenerateNonFactualConversation → ValidateAndRenderSafeReply`. Deterministic Go owns context authorization, progress boundary, fact-source allowlist, templates and abstention. The LLM can provide non-factual conversational framing only; where policy forbids model-generated plot facts, it cannot produce those facts. Worker B adds malicious-output and beyond-boundary fixtures proving that even a compliant-looking graph/model response cannot bypass the final deterministic renderer. Preserve plan 05 contracts and current route compatibility.

**Review:** Reviewer checks complete/partial/unknown/movie/show/anime states, mismatched numbering, consent revocation, unverified sources, unsafe model output, deleted thread replay and cross-account IDs. Inspect graph edges and serialized response to confirm the safe renderer is unavoidable.

**Fix:** Fixers correct all gaps and rerun independent review until PASS.

**Document:** Dedicated agent updates `api/docs/conversation.md` and affected library/episode/spoiler docs. Documentation reviewer verifies enforcement ownership and examples.

**Commit:** Dedicated agent commits only after PASS.

**Acceptance:** PocketFlow cannot move the spoiler boundary, invent verified facts or bypass fixed abstention. No plot-specific prose unsupported by allowed facts reaches the user. All prior conversation actions and refusal states remain intact.

### Slice 3.3 — Migrate Taste Memory proposal workflow

**Goal:** Use a bounded flow to identify candidate preference statements and present proposals, while keeping storage and consent under deterministic user-controlled services.

**Scout:** Inspect plan 02 memory schema/API, source provenance and consent, proposal/confirmation/deletion flows, current deterministic extraction in `taste_conversation.go`, saved-thread lifecycle and privacy docs. Report what model extraction adds beyond current explicit/deterministic parsing and what data it would need.

**Implement:** First preserve deterministic extraction for clear explicit statements. If an LLM adds value, wire only `DetectProposalIntent → ExtractAllowlistedCandidate → ValidateSourceAndConsent → PresentProposal`; the flow cannot write memory. Confirmed save uses the existing separately authenticated Go endpoint/transaction. Keep temporary language (“tonight”, “for now”) ephemeral. Use bounded input, max proposal count, explicit provenance, expiry and proposal idempotency. Model-inferred claims require user confirmation; corrections supersede only the exact memory the user selects. If the existing deterministic flow covers the case, leave model extraction out and document the evidence.

**Review:** Reviewer verifies no automatic write, no unconfirmed inference, correct correction/deletion semantics, thread deletion, consent off/revoked, temporary intent, duplicate proposal, and malicious prompt injection. Verify no whole transcript is newly transmitted.

**Fix:** Resolve findings and repeat review until PASS.

**Document:** Dedicated doc agent updates memory/conversation API docs and user-facing consent wording. Documentation reviewer checks provenance and confirmation language.

**Commit:** Dedicated agent commits after approval.

**Acceptance:** Only the user-controlled deterministic memory service mutates durable taste. A model proposal is visibly tentative, bounded, owner-scoped, expiring and removable; user refusal or missing consent writes nothing.

**Visual evidence:** If proposal UI changes, worker captures synthetic screenshots for proposal, confirm, reject, correction, consent-off and temporary-only states, including light/dark and large text. Record image path, viewport, theme, fixture and run context. Independent reviewer inspects every changed state; fixes require recapture and re-review.

### Slice 3.4 — Migrate Tonight refinements and optional bounded intent parsing

**Goal:** Put refinement orchestration into the shared flow while preserving plan 03’s validated enum/clear-constraint contract and deterministic ranker.

**Scout:** Trace the shipped refinement DTO and merge/clear semantics, stale impression validation, ranker, consent inputs, app controls and prior visual evidence. Inventory which user language is not representable by existing bounded refinements.

**Implement:** Keep supported chips and typed controls entirely deterministic. Only if the gap inventory demonstrates a meaningful use case and the cost experiment in Phase 4 passes, add an optional single LLM intent-parsing node that maps one short text to a strict allowlist; require structured confirmation or safe abstention for ambiguous interpretation. The node cannot alter hard limits, write memory, select a title, or inject free text into durable storage. The deterministic merger validates the result and the shared ranker retrieves/ranks candidates; the existing bounded selector chooses one final candidate as in Phase 1.

**Review:** Reviewer checks all allowlisted refinements, unknown phrase, prompt injection, contradictory constraints, stale/cross-account impression, consent-off, duplicate request and no-fit paths. Ensure there is at most one user-facing final answer and no duplicated model selection.

**Fix:** Fixers resolve issues and repeat review until PASS.

**Document:** Dedicated agent updates Tonight and recommendation API docs plus screen documentation. Reviewers verify deterministic/model responsibility split.

**Commit:** Dedicated agent commits accepted code/docs after relevant API/app gates.

**Visual evidence:** If the refinement UI changes, worker records screenshot evidence for interpreted/ambiguous/unsupported refinement and resulting pick in both themes and accessibility text scale; independent reviewer inspects each image and verifies re-captures after fixes.

**Acceptance:** Existing chips work without an LLM. If free-text parsing ships, it only emits validated allowlisted constraints, clearly handles ambiguity, remains within the reviewed call budget, and never changes durable memory or hard constraints without explicit user action.

## Phase 4 — Evaluate whether a second model call is worth it

### Slice 4.1 — Offline experiment: single selector vs. two-call workflow

**Goal:** Test the proposed “intent/reasoning call, then selector call” against a single structured selector call and the deterministic baseline. Ship the second call only when it produces a measurable, user-relevant improvement that justifies added latency/cost. This is an experiment, not a default architecture assumption.

**Scout:** Inspect the Phase 1 fixture evaluator and captured synthetic request shapes. Define a versioned, privacy-safe fixture set for (a) clear preference, (b) conflicting session constraint and durable taste, (c) strong watchlist vs discovery candidate, (d) sparse/absent memory, (e) together constraints, (f) unknown metadata, (g) prompt injection in title/description, (h) no-fit, (i) multilingual/ambiguous refinement if supported. Establish deterministic labels and reviewer rubric before running any variant.

**Implement:** Evaluation worker builds three local-only strategies with the same retrieval snapshot and candidate cap: deterministic ranker baseline; one LLM call selecting one candidate and evidence IDs; and two LLM calls where the first call can only produce a compact, schema-bounded preference/constraint summary, and the second selects the candidate. Both calls use the same consented input and evidence snapshot. Persist no experiment prompt or personal data. Run with a deterministic fake model for CI and a separately configured, explicitly authorized local/staging provider only if available; never use production accounts. Report per-fixture eligibility accuracy, evidence-grounding pass rate, no-fit precision, one-pick success, blinded human preference rubric (if human-reviewed), p50/p95 latency, input/output token usage and estimated cost. Do not use unblinded model self-ratings as quality evidence.

Resource ceiling for any two-call candidate: at most two model calls per Tonight request, one retry total only for documented transient errors, at most 5 candidates, at most 4 normalized taste facts, at most 2,000 model-input tokens per call (or the lower provider-approved project cap), at most 200 output tokens per call, 8-second total model deadline, and a reviewed per-account/per-instance daily request ceiling. Scouts must reconcile these initial ceilings with existing request limits and provider capabilities before implementation; only lower limits or a written cost justification plus reviewer approval may change them. No background/autonomous follow-up call.

**Review:** Independent reviewer verifies apples-to-apples fixtures, stable prompts/model version, consent parity, no leakage, no data retention, accurate token/cost accounting, raw outputs excluded from logs, and statistical limits. Reviewers assess anonymized candidate/evidence summaries blind to strategy. A second call may ship only if predeclared criteria are met: at least +5 percentage points on the human-reviewed “best fit” rubric or a documented equivalent with enough fixture coverage, no reduction in evidence-grounding/no-fit precision, p95 latency under 8 seconds, and incremental cost within the agreed product budget. If sample size cannot support the threshold, the result is inconclusive and the single-call design stays.

**Fix:** Fix evaluation harness defects and rerun. Any prompt/strategy change after seeing results invalidates that run; review/fix repeats until measurements are reproducible.

**Document:** Dedicated agent records dataset version and synthetic-only provenance, methodology, limits, strategy metrics, cost assumptions, reviewer rubric, decision and reason in `docs/` or the established evaluation location. Do not publish private prompt material. Documentation reviewer verifies that no unsupported performance claim is made.

**Commit:** Dedicated agent commits the evaluator and report. If two calls fail the threshold or are inconclusive, commit the documented single-call decision without shipping two calls. If they pass, a separate implementation slice must add the opt-in two-call mode behind the existing capability/config contract, repeat all Phase 1 gates and safety checks, and commit separately.

**Acceptance:** The report compares all three strategies on the same fixtures and includes grounding, latency, token/cost and no-fit evidence. The default remains one model call unless the predeclared threshold is met. Any two-call implementation respects the resource ceiling and can be disabled instantly by instance configuration.

### Slice 4.2 — Implement the two-call variant only after a passing experiment

**Entry condition:** Skip this slice entirely if Slice 4.1 is inconclusive or fails any predeclared quality, safety, latency, or cost threshold. A separate explicit product/operator decision is required before enabling the variant beyond local/staging evaluation.

**Goal:** Add the experiment-winning second call as a separately gated, reversible strategy while preserving one final response and the approved resource ceiling.

**Scout:** Verify Slice 4.1’s committed report, exact winning prompt/model versions, bounded summary schema, budget and measured provider behavior. Re-inspect current flow, capability gate and cost counters. Return exact diff scope, downgrade/config semantics and tests.

**Implement:** Backend worker adds the second call behind a distinct default-off strategy setting subordinate to the AI Tonight instance gate; it cannot enable the feature itself. First call emits only the experiment-approved compact structured summary. Server validates and caps that summary, then passes it to the existing single shortlist selector. If validation fails, return the explicit unavailable state; do not silently switch strategies. Keep the original single-call strategy available and default until a separately reviewed rollout setting selects the variant. Enforce at most two calls, the experiment’s input/output caps, one total retry only where safe, and 8-second end-to-end deadline. No new inputs, provider, memory source, or retention.

**Review:** Reviewer verifies feature gate hierarchy, cost accounting, summary schema, consent/evidence parity, cancellation between calls, no duplicate persistence, default-off behavior, runtime rollback, and equality with Slice 4.1’s tested strategy. Re-run the full fixture evaluation and relevant load/concurrency checks.

**Fix:** Fixers address findings and repeat reviewer run until PASS. Any strategy change requires rerunning the experiment rather than relying on the previous report.

**Document:** Dedicated docs agent updates API/config docs, evaluation report with implementation parity, budget and rollback instructions. Documentation reviewer verifies the extra call remains default-off and no production enablement is implied.

**Commit:** Dedicated agent commits code/tests/docs after PASS and reports measured costs/gates.

**Acceptance:** Without both operator gates, no extra call is made. With the explicit experimental strategy enabled, the call count, context, tokens and deadline stay within ceiling; failure is surfaced honestly; original one-call mode remains selectable and is still the default until a separate rollout decision.

## Cross-slice orchestration and completion

For every slice, the main agent acts exclusively as orchestrator: delegates scouts; transfers verified context; assigns workers with non-overlapping file/contract ownership; coordinates dependencies; triggers independent reviewer; routes findings to fixers; repeats review/fix to PASS; assigns docs agents and doc review; then assigns the commit agent. It never directly implements, scouts, reviews, fixes, documents, or commits. Do not move to the next slice until the current commit SHA and required gate/visual evidence are reported.

Every API slice follows `api/AGENTS.md`: read `api/docs/README.md` and `api/docs/TEMPLATE.md`, update matching module docs in the same change, update `api/docs/README.md` mapping when needed, and update architecture/auth/schema docs when their behavior changes. Run API gates from `api/`: `task sqlc:generate`, `task test`, `task lint`; run disposable-PostgreSQL integration/migration checks where applicable and report exact outcomes. Flutter slices run `flutter analyze` and `flutter test` from `app/`. Never mark an unrun gate as passed.

Use local deterministic clients and fixture data for all gates and screenshots. Clearly distinguish fixture verification from live SIMKL/provider verification and physical-device checks. Do not deploy, change production credentials, or publicly release as part of these slices.

## Completion criteria

The feature is complete when the shared opt-in capability gate and closed intent router preserve the verified command inventory; precedence, consent, request/read/model budgets and disabled legacy behavior are enforced; command and chat/thread/voice paths cannot bypass deterministic policy; supported writes use typed proposals and existing explicit confirmation/cancel/verify/retry checks; Tonight’s specialist flow uses shared retrieval/ranking contracts and stays within candidate/output/context limits; migrated conversation, spoiler and memory flows preserve deterministic Go ownership of policy and writes; clarification and multi-intent handling remain bounded; disabled, unavailable, error, cancellation and no-fit states are honest; visual changes have independently reviewed screenshot evidence; feedback and fixture evaluation are privacy-safe; the second-call experiment has a documented go/no-go decision against the single-call design and resource ceiling; matching API/app docs are current; and each slice has passed independent review/fix, required gates, documentation review, and a dedicated commit.
