# Milo’s hard pivot to SIMKL

Milo will be a voice-first, self-hostable, open-source SIMKL companion. The first release lets a person sign in with SIMKL, open their library, see what episode is next, and mark an episode watched. Next Up and marking an episode watched work through voice and touch. Typed commands provide a fallback. Discovery and taste-aware recommendations follow once the tracking loop works reliably.

This document is the implementation handoff for the orchestrate skill. Implementation starts from the planning commit on `main`. The pre-pivot code is preserved on `main-old` at `a89d34b6dddeff5f11d468e054730e6ac9ecc113`. Check the remote separately before assuming that ref is available to other contributors.

## Product and architecture decisions

| Decision | Implementation consequence |
| --- | --- |
| SIMKL-only sign-in | A verified SIMKL identity creates or resumes a Milo session. Remove Google sign-in, provider linking and legacy onboarding. |
| Invite-only instance | One SIMKL account claims the Instance Admin role during deployment. The admin creates invite codes in the app for other SIMKL accounts. Defer a standalone web admin console. |
| Fresh database | Provision separate storage and a fresh schema. Remove legacy migrations and compatibility paths from active code. Keep old deployment data outside the pivot and use a separately identified archive if rollback is needed. |
| SIMKL owns library and progress | Milo stores the minimum bounded user projection it needs. A SIMKL title ID and media kind identify entries. Keep episode coordinates or IDs as the verified API contract requires. |
| Preserve Milo’s visual and technical foundations | Keep Cinematic Noir, shell, Riverpod, transport, navigation patterns and useful shared components. Keep Chi, Go service boundaries, PostgreSQL/SQLC, encryption and session primitives where they fit. Rewrite their legacy product wiring. |
| Voice and touch ship together | Use push-to-talk, a shared typed/voice intent path and explicit confirmation of a named episode by voice or tap. Touch gets the same tracking behavior. If a write times out, verify SIMKL before offering a retry. |
| One configured speech backend per deployment | Support OpenAI `gpt-transcribe`, Groq `whisper-large-v3-turbo`, or an operator-configured OpenAI-compatible endpoint serving Whisper Large v3 Turbo. Allow an operator to run touch and typing with speech disabled. Keep application and provider credentials separate. |
| No catalog ingestion | Use SIMKL reads and permitted bounded caches. Remove Trakt, TMDB and AniList runtime dependencies, generic identity merging, catalog warmers, embeddings, and the old discovery and chat orchestration. |
| Delivery order | Review the documented SIMKL contract, remove legacy product dependencies, establish sign-in, implement library and Next Up, implement tracking, add voice, and test fresh deployment. Expand discovery in separate releases. |

SIMKL is a viable fit for this scope. Its public developer docs cover authentication, user library and progress sync, episode updates, and search. Start from the documented contract and fixtures. A live Free-account test is optional and does not gate cleanup. Verify the workflows on every tier advertised at release. If Free is impractical, release for SIMKL PRO and VIP after verifying both. Custom lists, rewatches, and SIMKL-supplied recommendations have separate eligibility or availability constraints. Keep them outside the first release. [SIMKL developer docs](https://api.simkl.org/) · [Authentication](https://api.simkl.org/authentication) · [Library sync](https://api.simkl.org/guides/sync) · [Mark as watched](https://api.simkl.org/guides/mark-as-watched)

## Repository starting point

The initial scouting found these seams. A slice’s scouts confirm line locations and callers on its actual starting commit.

| Area | Evidence and action |
| --- | --- |
| API startup and routing | `api/cmd/main.go` wires legacy credentials, Redis, PostgreSQL, providers, catalog and agent services. `api/cmd/api.go` mounts the routes. Remove old product wiring in the shell cutover and keep generic boot and routing. |
| Auth and storage | `api/internal/auth/` owns sessions and Google authentication. `api/internal/crypto/` has token encryption. `api/internal/providers/` contains legacy account linking. Keep only reviewed reusable parts. `api/internal/adapters/postgres/` contains embedded Goose migrations, queries and committed SQLC output. |
| Flutter app | `app/lib/app/router.dart` couples guards to Google, legacy onboarding and AniList. `app/lib/app/shell/main_shell.dart` and `app/lib/app/theme/` are the presentation foundation. The existing chat feature includes API/SSE behavior. Treat removal as a dependency change across Discover, Library and title screens. |
| Deploy and docs | `infra/docker-compose.yml` and `infra/.env.example` reference the legacy API, Redis, a pgvector image and old credential settings. `api/docs/README.md` and `api/docs/TEMPLATE.md` define the code documentation contract. Audit root docs, app docs, architecture docs and `project-dods/` for obsolete active references. |

### Baseline from the archived code

Scouts ran the gates before implementation. `task test` passed. `task lint` failed with existing findings. The documented `task sqlc:generate` is missing. Actual `task sqlc` generates a diff in `watchlist.sql.go`. Flutter analysis exited with 33 findings. Flutter tests failed under Flutter 3.50.1, including the `phosphor_flutter` IconData incompatibility and profile widget assertions. Treat these results as a baseline, with the observed tool versions and exact commands in the first slice’s report. Make the surviving API and Flutter gates green as part of the foundation cutover. Run dependency resolution or generation in a disposable worktree when measuring the archived baseline.

## Orchestration contract

Run slices in order. A slice starts from a clean committed predecessor, or from a clean integration branch with the same approved history. The coordinator dispatches work, passes evidence and contracts between roles, resolves ownership, and records status. Agents carry out all exploration, implementation, independent review, fixes, documentation and commits. The coordinator uses their findings and does no code writing, scouting, or review. Use role-specific prompts from the orchestrate skill and keep the team within its concurrency limit. Reuse finished agents only when independence and file ownership still hold.

Every slice follows this sequence.

1. **Scouts.** Dispatch the named read-only scouts in parallel where their scopes are independent. Each returns file and line references, entry points, callers, contracts, test fixtures, actual gate commands, baseline failures, and risks. External scouts supply official URLs, the date checked, examples or sanitized live results, and facts still unverified. The coordinator passes the reports in full to the workers and reviewer.
2. **Workers.** Assign the named workers explicit, nonoverlapping path ownership. Agree on request/response, schema, UI states and error semantics in writing before parallel changes. Each worker reports its files, commands, results, and remaining risks. If a file needs two workers, give it to one worker and sequence the dependent change. Reserve shared entry points, lock files and generated output for an explicit owner. Nobody commits during this phase.
3. **Reviewer.** An agent independent of the workers reviews the integrated diff, scouts’ evidence, edge cases and slice criteria, and runs the actual gates. Return `PASS` or `NEEDS_FIX`. A finding includes severity, a file or command reference, impact and a specific criterion for closure. A skipped gate is reported with the reason and the resulting verification gap.
4. **Fixers.** The coordinator assigns each finding to a bounded fixer, usually by original ownership. Fixers return the affected diff and test result. Return that integrated diff to the independent reviewer. Re-run affected and regression gates and repeat until the reviewer issues `PASS` for the current worktree. Escalate a true dependency or product decision with evidence. A blocked criterion keeps the slice open.
5. **Documentation.** The named documentation agent updates the active docs affected by the slice, including the required code-level API docs for every touched Go, migration and SQL module. Use `api/docs/README.md` and `api/docs/TEMPLATE.md`. Update architecture, auth, schema, API contracts, app setup, deployment, or user help wherever behavior changed. Amend the glossary when vocabulary changes. Record only durable decisions in ADRs. Ask the independent reviewer to check the complete code-plus-docs diff. A docs or code issue returns to the fixer and reviewer loop, then the docs agent reconciles the final result before another review.
6. **Commit.** A separate agent checks staged scope, final reviewer approval and gate evidence, runs `git diff --check`, then makes the slice’s conventional commit. This agent reports branch, SHA, and clean worktree status. It stages only reviewed paths. Begin the next slice after the commit succeeds.

Each handoff includes slice ID, base SHA, owner, paths, contracted inputs and outputs, acceptance checks, commands and results, and a blocker or next role. Keep secrets, user responses, recordings and real tokens out of git and agent messages. Store sanitized fixtures only where they test a particular behavior.

### Shared gates

- API changes run `task sqlc:generate`, confirm regeneration produces zero additional diff against the proposed SQLC output, then run `task test` and `task lint` from `api/`. Slice 02 restores the documented SQLC task. Until then, report the mismatch and use actual `task sqlc` in an isolated snapshot for baseline evidence. Keep generated files in the slice that changes their queries.
- Flutter changes run `flutter analyze` and `flutter test` from `app/`, plus the affected platform builds/device checks for release flows. Record Flutter/Dart versions and any platform limitation. Review dependency-generated diffs and commit only deliberate changes.
- Infra/schema changes exercise fresh startup, readiness, restart and preservation of unrelated storage on disposable volumes. Test negative config paths and verify commands actually run in the documented directory.
- All slices run `git diff --check` and check affected docs and absence of unrelated changes. Cross-stack slices run both stacks’ gates after integration. An inherited failure stays visible by exact command and output. Resolve a surviving gate failure before shipping.
- Credential-dependent checks use a disposable SIMKL test account and a known episode. Recheck the confirmed result from SIMKL. Skip a real write if ownership or the target is uncertain. Secrets are provided outside source control.

## Phase 0 · Document the upstream contracts

### Slice 01 · SIMKL feasibility and release contract

**Depends on** the planning commit. **Exit** is a reviewed integration contract with documented assumptions, fixtures, and live checks assigned to the relevant implementation and release slices.

- **Scouts:** SIMKL scout verifies V2 registrations, redirect guidance for Android/iOS and self hosting, exact scopes, account identifier, token rotation and revocation, tier-specific capabilities, quotas, and API rules. AUTH V2 currently gives each account 500 (Free), 1,000 (PRO), or 10,000 (VIP) counted requests per day, shared across its connected V2 apps. Repo scout maps the actual toolchain, shell boot and archive reference, and reproduces existing gates in isolation. [SIMKL rate limits](https://api.simkl.org/resources/rate-limits)
- **Workers:** Contract worker owns a short `docs/SIMKL_CONTRACT.md` describing endpoints, statuses and field evidence. Validation worker owns documented examples and fixtures for show, anime and movie reads, initial and incremental sync, removals, episode writes and read-back. Establish how to identify the exact next episode and distinguish airing, caught-up and missing metadata. Carry any gaps that need live evidence to the relevant slices. Use an available test account if convenient.
- **Reviewer:** Review the official sources, proposed request budget and fixtures. Check the documented registration, redirect and self-host setup requirements, plus applicable attribution, fetch restrictions, cache rights and distribution terms. Assign live callback and workflow checks to implementation and release acceptance.
- **Fixers:** Assign contract or validation gaps to their respective owner. Record missing credentialed evidence and carry it to the slice that needs it. Availability of a Free test account does not block the cutover. If Free proves impractical, use the agreed PRO/VIP release scope.
- **Docs:** Document developer registration, expected response semantics, rate-limit handling and unresolved provider constraints. Link official guidance and record verification dates. Document planned episode operations and leave supported tier claims pending release evidence.
- **Commit:** `docs: document SIMKL integration contract`.

## Phase 1 · Replace the legacy foundation

### Slice 02 · Boot the Go and Flutter foundations on the fresh schema

**Depends on** Slice 01. **Exit** is a fresh-installable foundation with a reachable health endpoint and a branded mobile shell that presents the new entry path while sign-in is under construction.

- **Scouts:** Backend scout traces bootstrap, middleware, old routes, embedded migrations, Docker image and service dependencies. Flutter scout traces shell, navigation guards, themes, dependency versions, reusable widgets and obsolete feature imports. Docs scout inventories active module docs and course deliverables with legacy claims.
- **Workers:** API worker owns `api/` runtime, SQLC and task files. Remove product packages and their wiring after tracing the callers. Replace the old schema with the smallest fresh storage needed at this slice. Preserve verified reusable sessions, crypto and routing conventions. Reconcile the SQLC task name, generated code, tool version and lint baseline. App worker owns `app/` code, assets and dependency manifests. Keep typography, colors, app shell, Riverpod and transport foundations. Remove legacy feature screens and routes, Google sign-in and setup. Reuse existing visual assets with clear rights. Fix the supported Flutter pin or dependencies so analysis and tests pass. Infra worker owns executable configuration under `infra/`. Start with PostgreSQL, and require Redis only if a retained primitive still needs it. Remove unused environment settings and verify the image starts on disposable storage.
- **Reviewer:** Boot API and app through normal entry points on fresh state. Confirm removed routes return appropriate errors, shell routes resolve, gates pass, and deleted packages are unreachable. Run a disposable test against a representative old schema/Goose history and demand a clear refusal before new migrations run. Confirm DB host, name and volume settings prevent accidental shared reuse. Review error output for leaked secrets.
- **Fixers:** Route runtime/SQLC findings to the API owner, app toolchain and nav findings to the app owner, and Compose or startup findings to the infra owner. Re-run cross-stack boot and schema safety after fixes.
- **Docs:** Rewrite the affected sections of architecture, schema, API implementation, mobile, repo agent instructions and infra. Delete stale API module pages or rewrite them as the code changes. Resolve active links to archived instructions using the archive ref. Keep factual course records and project license evidence intact.
- **Commit:** `refactor: replace legacy runtime with SIMKL foundations`.

### Slice 03 · SIMKL sign-in and instance admin bootstrap

**Depends on** Slice 02. **Exit** is a fresh operator installation that can claim exactly one Instance Admin account through SIMKL, then sign out and reconnect its mobile session.

- **Scouts:** Auth scout maps reusable handler, middleware, encryption and secure storage seams. SIMKL scout brings the documented V2 flow and registration shape from Slice 01, including the callback handoff and whether a revocation or introspection path is documented. Platform scout maps supported redirect and app link handling.
- **Workers:** API worker owns `api/` OAuth, auth/session tables/queries, configuration and route registration. Bind state and PKCE to short-lived attempts, consume once, correlate redirect to the initiating app, derive identity from a verified SIMKL account, encrypt provider credentials and serialize refresh for one identity. Keep app handoff free of SIMKL tokens. Persist a durable bootstrap claim with an atomic uniqueness check. Secure the one-time setup credential through operator config and require it only while unclaimed. App worker owns `app/` auth, instance URL and routing. Add the instance connection flow, first-install bootstrap and secure local session storage. Handle cancel, redirect mismatch, account conflict, offline state, revoked SIMKL auth and reauth. Infra worker owns operator setup settings and health readiness under `infra/`.
- **Reviewer:** Simulate malformed callback, wrong state/PKCE, replay, concurrent first claim, expiry, failed key/config, concurrent refresh, revoked auth and logout. Verify a second identity cannot claim admin. Check login and callback on the intended deployment topology and at least one real device/browser. Confirm no tokens or one-time secrets appear in logs, URL parameters, crash reports or example files. Device callback checks distinguish verified app handoff from web browser success.
- **Fixers:** Assign storage/rotation to API, device redirect and navigation to app, and provisioning to infra. Any bug bridging two boundaries gets one owner at a time and integrated verification.
- **Docs:** Record operator setup order, client registration/redirect, identity and token lifecycle, instance access model, and a verified recovery procedure for a lost or revoked admin session. Account recovery must preserve the one-admin invariant and require explicit operator control.
- **Commit:** `feat: bootstrap an instance through SIMKL sign-in`.

### Slice 04 · Invite and isolate member accounts

**Depends on** Slice 03. **Exit** is one admin and at least one invited member signing in on one instance with isolated sessions and data.

- **Scouts:** Access scout maps session guards, bootstrap invariant and auth schema. App scout identifies existing Settings patterns and secure invite entry flow. Ops scout checks abuse and recovery points such as open registration, leaked/reused codes, and a locked-out admin.
- **Workers:** API worker owns `api/` invite storage, issue/list/revoke/redeem endpoints, checks and throttling. Use cryptographically random short-lived codes and persist only a protected digest. Bind redemption to the pending OAuth flow and consume atomically with account creation after verified SIMKL identity. Existing members sign in without a fresh invite. Keep explicit admin checks on every admin operation. App worker owns `app/` Settings and member enrollment. Allow admin to generate, copy and revoke invite codes. Explain expired, used, revoked and invalid invitations without leaking invite or member information.
- **Reviewer:** Prove code replay, concurrent redemption, bypass through direct OAuth, expired/revoked codes, admin-only actions, and cross-account visibility fail as designed. Verify the admin can add a member on a separate device and both can reconnect independently. Check that server enforcement covers stale client role state and account switching clears app caches. Exercise signup retry around OAuth cancellation and database errors.
- **Fixers:** Return access and transactional findings to API, enrollment and cache isolation findings to app. Repeat the two-account sequence after fixes.
- **Docs:** Document member onboarding, code handling, expiry and revocation. Cover what happens to an already-enrolled account when its invite is revoked, what admin actions exist, and the operator recovery path. Use the app Settings experience for first-release administration.
- **Commit:** `feat: add admin-managed SIMKL account invitations`.

## Phase 2 · Make tracking reliable on touch

### Slice 05 · Import and refresh the personal library

**Depends on** Slice 04. **Exit** is an accurate scoped library view for two accounts, with explicit freshness and quota behavior.

- **Scouts:** Data scout traces SQLC transaction and user-scope patterns. SIMKL scout verifies activity fields, initial response shape across movies/shows/anime, deltas, removals, API quotas and response cache rules. App scout traces reusable lists, filters, card layout and Riverpod refresh behavior.
- **Workers:** API worker owns `api/` SIMKL library adapter and projection, with a transactional per-account sync cursor. Check activities before fetching watchlist data. Establish an initial snapshot boundary that cannot skip edits racing the first import. Apply deltas using `date_from`, handle status moves and deletions using the verified removal fields or bounded ID reconciliation, and store cursor and data atomically. Coalesce per-account work. Separate last successful sync from last attempt. App worker owns `app/` library repository/providers and screen, with loading, empty, stale, failure and rate-limit states. Render SIMKL media/status accurately and preserve the existing theme.
- **Reviewer:** Run initial, unchanged, incremental, remove, duplicate, failed transaction, concurrent, and upstream reorder cases with fixtures. Verify a failed phase cannot advance the cursor, a slow import does not swallow a later edit, refresh respects `Retry-After` and background activity conforms to SIMKL rules. Use two accounts to check projection, cursor, and cache isolation. Exercise large-library bounds and stale-data labeling.
- **Fixers:** API owns cursor, quota and projection findings. App owns UI and state findings. Repeat fixtures and upstream request-count verification after integration.
- **Docs:** Record sync triggers, ownership, retention, deletion reconciliation, cursor semantics, API responses, cache limits and expected stale states. Update schema, library docs and operator troubleshooting.
- **Commit:** `feat: sync and display the SIMKL library`.

### Slice 06 · Show Next Up

**Depends on** Slice 05. **Exit** is a Next Up view consistent with SIMKL for supported TV and anime, with verified episode identity carried into tracking.

- **Scouts:** SIMKL scout verifies `next_to_watch` behavior, title/episode identifiers, season/absolute numbering, aired status and any extra lookup required. App scout maps cards, responsive layout, accessibility and existing home navigation; API scout maps the projection DTO seam.
- **Workers:** API worker owns `api/` Next Up contract and narrowly bounded supplemental lookup, if evidence requires it. Use the verified SIMKL candidate/episode data and preserve stable identity. Avoid per-item calls that cannot fit the request budget. App worker owns `app/` Next Up surface, a named episode target and contextual details, with explicit no episode, stale, unsupported and retry states. Keep handoff to tracking in the UI contract even if the write lands in the next slice.
- **Reviewer:** Check caught-up, no aired episode, specials, missing metadata, an anime with absolute numbering, multi-season shows, titles with the same name, and two accounts with different progress. Validate visual hierarchy and screen-reader labels. Verify a stale candidate can never silently become a different action target.
- **Fixers:** API owner corrects identity and selection evidence. App owner handles navigation, state and accessibility. Reviewer repeats ambiguous identity cases.
- **Docs:** Define Next Up, supported numbering, candidate ordering, empty-state logic and the episode target schema.
- **Commit:** `feat: show the next episode from SIMKL`.

### Slice 07 · Mark an episode watched and reconcile outcomes

**Depends on** Slice 06. **Exit** is a visible, durable result in both Milo and SIMKL for a confirmed episode.

- **Scouts:** Write scout verifies `POST /sync/history` payload and response, including per-item rejects, duplicate semantics, verification read and when removal would affect existing history. Storage scout checks transaction/idempotency and per-account locking. App scout traces action confirmation UI and state invalidation.
- **Workers:** API worker owns `api/` episode mutation, idempotency record and result states. Authorize account ownership and bind the request to one stable episode. Distinguish accepted, already watched, rejected, temporarily unavailable and uncertain. On timeout or transport failure after a possible write, verify SIMKL before any repeat attempt. Show uncertainty if verification also fails. Offer an explicit retry only after confirming the episode is still unwatched. Preserve the same operation identity for repeat submissions and avoid rewatch side effects. Refresh projection at the earliest allowed verified point. App worker owns `app/` touch interaction, outcomes, retry and progress invalidation. Keep the exact target visible throughout and avoid showing success for an unverified failure.
- **Reviewer:** Submit repeated taps, expired/stale targets, concurrent writes, tier-limited responses, failed proof, rejected IDs, and a lost success response followed by a successful verification. A known successful operation should produce one observed watch result. Reconcile against SIMKL and confirm that no automatic retry occurs on uncertain writes. Verify two account scopes. Test touch navigation back to the affected Next Up/library view.
- **Fixers:** API owner handles outcome and concurrency findings. App owner handles confirmation and visible status. Re-run the timeout and read-back cases after both fixes.
- **Docs:** Publish the watch operation state table, retry rules, progress source of truth, known SIMKL quota behavior and the user-visible recovery path. The public v1 feature is mark watched. An app-level undo is a future decision requiring evidence that it will remove only the intended record.
- **Commit:** `feat: mark episodes watched with verified retry`.

## Phase 3 · Deliver voice and ship a fresh install

### Slice 08 · Add typed commands and one confirmation path

**Depends on** Slice 07. **Exit** is an end-to-end typed route from an utterance to Next Up, or to an exact episode confirmation and the existing watch mutation.

- **Scouts:** Intent scout maps the smallest reusable command surface and library/Next Up context. App scout traces accessible input, result cards and state invalidation. API scout maps mutation ownership and replay checks, including whether a server-side pending confirmation is needed.
- **Workers:** API worker owns typed intent resolution and confirmation contracts under `api/`. Begin with bounded intent recognition for Next Up and marking one episode. Resolve “this episode” only when a current single target is available, and show a small set of choices when ambiguous. Bind confirmation to the exact target, account, and interaction. Expire it, make it single-use, and reject stale or unrelated confirmation. Reuse Slice 07 for all writes. App worker owns `app/` typed input, context selection, confirmation prompt, touch actions and result routing. Show examples only where someone needs to learn the supported commands.
- **Reviewer:** Cover “what’s next?”, explicit and contextual episode requests, wrong or ambiguous titles, absent context, stale selection, “yes” without a pending action, negation, cancellation, double confirmation, account switching, and unsupported commands. Verify that resolution alone cannot produce a write and that typing and touch share the same mutation semantics. Verify the flow works without transcription or LLM credentials.
- **Fixers:** Resolver and authorization findings go to API. Context and prompt rendering findings go to app. After fixes repeat both modalities against the same episode fixtures.
- **Docs:** Record the two supported intents, disambiguation and confirmation rules, supported first-release language, examples, and the DTOs shared by typed and voice entry points. Explain how to choose an episode when the context is missing.
- **Commit:** `feat: add typed commands and episode confirmation`.

### Slice 09 · Add push-to-talk transcription and spoken confirmation

**Depends on** Slice 08. **Exit** is one repeatable command and confirmation flow on each supported mobile platform, with a successful contract check against each of the three configured backend options.

- **Scouts:** Speech scout validates current official endpoint, JSON response, model IDs and provider constraints. Platform scout checks microphone permissions, interruption handling and a common recorded format on the supported devices. API scout traces outbound client, file limits, sanitized logs and authenticated request boundaries.
- **Workers:** API worker owns `api/` transcription client, operator config validation and authenticated upload route. Use the smallest shared multipart request carrying a file, model, and JSON response format. Parse text, ignore optional fields, and leave language hints or streaming outside the shared request. Verify OpenAI `gpt-transcribe` on `/v1/audio/transcriptions`, Groq `whisper-large-v3-turbo` on `/openai/v1/audio/transcriptions`, and an actual Whisper Large v3 Turbo host with the documented OpenAI-compatible contract. The operator sets the custom endpoint and model alias at startup. Calls go only to that configured destination and approved built-in URLs. Validate configuration and keep redirects from forwarding credentials. Enforce audio size, duration and format limits, per-account abuse controls, cancellation and timeouts. Keep provider keys server-side, raw audio and transcripts out of persistent telemetry, and automatic cross-provider fallback disabled. App worker owns `app/` permissions, push-to-talk recorder, a persistent accessible typed/touch alternative, and a visible transcript/error state. Present the exact named episode for confirmation and accept a second push-to-talk “yes” or a tap. Provide a readable confirmation and speak the target in the voice flow using supported platform speech output. Stop output before a subsequent recording begins. Clear temporary recordings after processing, failure or cancellation. Infra worker owns speech config examples and deployment wiring under `infra/`.
- **Reviewer:** Use fixture transcripts plus a small recorded command set, including title names and noisy/ambiguous clips. Run all three adapter contract fixtures and a credentialed/self-hosted acceptance call per option. Exercise disabled provider, permission denied, recording interruption, zero bytes, oversized input, timeout, malformed response, quota error and cancellation. Verify the displayed or read-back title/episode is the write target. A spoken or tapped confirmation can succeed exactly once. Verify audio and secrets are absent from logs, DB, responses to other accounts and temporary storage after completion. Check operator opt-in and user disclosure distinguish hosted processing from a custom host.
- **Fixers:** API owns provider contract, abuse controls and data handling. App owns device interaction, prompts and fallback. Infra owns operator configuration. Independently re-run provider and device gates on the integrated slice.
- **Docs:** Document provider setup, tested model/endpoint compatibility, retention boundaries, user disclosure, known platform behavior and troubleshooting. Verify prices and privacy conditions before publishing cost examples. OpenAI’s former `whisper-1` model has a scheduled February 26, 2027 shutdown. [OpenAI file transcription](https://developers.openai.com/api/docs/guides/speech-to-text) · [OpenAI deprecations](https://developers.openai.com/api/docs/deprecations) · [Groq speech to text](https://console.groq.com/docs/speech-to-text)
- **Commit:** `feat: add configurable voice transcription and confirmation`.

### Slice 10 · Fresh deployment and first-release acceptance

**Depends on** Slice 09. **Exit** is a reproducible first-release candidate with a verified installation, a documented rollback boundary, and release evidence for all advertised features.

- **Scouts:** Release scout inventories current build targets, packaging, and supported platform/setup evidence. Deployment scout maps Compose, reverse proxy/TLS, health, volumes, secrets, logs, and rollback. Docs scout finds links and claims that still describe archived behavior.
- **Workers:** Infra worker owns `infra/` and release automation if present. Pin the image/tool versions, wire production settings, and make fresh volume allocation explicit. Verify startup and downgrade/restart behavior using disposable volumes. App worker owns release configuration and platform build fixes under `app/`. API worker owns any final readiness, operating limits or install-blocker fixes under `api/`. Avoid adding new features while closing release gaps.
- **Reviewer:** From a clean checkout, run the installation instructions against a new database. Configure SIMKL, bootstrap the admin, generate an invitation, enroll a second member, restart, query each scoped library and Next Up, confirm one watch from touch and one from voice, and verify both targets upstream. Exercise mic denial, speech-disabled mode, provider errors, and all advertised speech option smoke tests. Check stale/recovery states and a rejected old schema. Verify mobile release builds and real-device workflow on each platform listed as supported. Check no old credentials, route, deployment or docs dependencies survive. Review attribution, API rules, license and intentional retained assets. Verify the core workflow on every advertised SIMKL tier and record all platform and credential limitations. If Free is impractical, verify PRO and VIP before advertising both and document the paid-tier requirement.
- **Fixers:** Group install, UI/release, and service defects under infra, app and API owners. Re-run the end-to-end scenario after any change touching deployment, callback, session, audio flow or writes.
- **Docs:** Publish the tested install, setup, invitations, privacy, operation, backup and rollback docs. Update README status only to match verified availability. Document legacy rollback as archived code + separately preserved old storage. Keep active v1 and legacy volumes explicitly separate. Update `AGENTS.md` and the API doc index to reflect tested commands and active paths. Have a fresh reader reproduce installation from docs before final review.
- **Commit:** `docs: certify the SIMKL companion release` or `chore: prepare the SIMKL companion release` if release configuration changes. Creating a public release or deploying to an existing environment is a separate shipping action.

## Phase 4 · Expand library management and discovery

Start after first-release acceptance. Review SIMKL rules and the account tier on each capability before promising it in public docs. Keep the same workflow and release gates.

### Slice 11 · Search and manage the Watchlist

**Depends on** Slice 10. **Exit** is title search plus vetted Watchlist changes for supported media types and categories.

- **Scouts:** SIMKL scout verifies title search, stable IDs, status endpoints, media-specific meanings and quota. App scout maps title cards, library filtering and empty/search states. API scout inspects shared authenticated client and write-result semantics.
- **Workers:** API worker owns `api/` search and status commands using SIMKL’s verified paths, query limits, bounded caching under the API terms, and retry semantics from tracking. App worker owns `app/` search, details and supported Watchlist actions. Reflect the actual status returned by SIMKL and scope local changes to the signed-in account. Debounce searches and cancel superseded requests.
- **Reviewer:** Exercise movie, TV and anime title collisions, missing search results, title details, status transitions, duplicate taps, stale state, rate limits and uncertain responses. Confirm that library reflects external changes and no broad metadata ingestion is introduced. Verify tier claims using the supported account.
- **Fixers:** Route lookup/identity/status results to API and interaction/filtering to app. Repeat remote confirmation and stale-state behavior.
- **Docs:** Publish supported categories and operations, search limits, cache purposes and a clear definition of the Watchlist. Keep any paid/custom operations out until separately verified and approved.
- **Commit:** `feat: add SIMKL search and Watchlist actions`.

### Slice 12 · Browse SIMKL discovery feeds

**Depends on** Slice 11. **Exit** is a useful discovery view powered by documented SIMKL sources with a bounded operational footprint.

- **Scouts:** API scout verifies available official feeds, CDN headers, terms, media coverage and request budget. App scout maps legacy Discover UI patterns worth reusing and performance/accessibility needs.
- **Workers:** API worker owns `api/` upstream read and bounded feed caching. Use verified sources such as trending/calendar only when justified by the browse interaction. Preserve upstream identity and handle missing artwork. App worker owns `app/` navigation, discovery cards, labeling for source/freshness, and a path from discovery to the existing Watchlist action.
- **Reviewer:** Check no old ingestion, fallbacks to TMDB/Trakt/AniList or blanket refresh loops. Verify pagination/size, source attribution, unavailable feed behavior, app opening under SIMKL downtime, and continuity from a candidate to search/detail/Watchlist.
- **Fixers:** API owner handles feed and cache findings. App owner handles browse and workflow findings. Re-run attribution and limits checks after fixes.
- **Docs:** Describe inputs, caching, freshness, attribution and feature availability. Explain the difference between curated/trending lists and personalized suggestions in the UI and docs.
- **Commit:** `feat: add SIMKL discovery feeds`.

### Slice 13 · Add explainable taste-aware suggestions

**Depends on** Slice 12. **Exit** is a useful, testable recommendation view grounded in a person’s SIMKL library and bounded SIMKL candidates.

- **Scouts:** Product scout gathers example users and what they mean by a good suggestion. SIMKL scout checks candidate data/genres and availability of any authenticated recommendation endpoint for the supported tier. Privacy scout checks permitted use of user library data and retention.
- **Workers:** API worker owns `api/` a simple ranking based on signals actually available, such as watch status, ratings or genre. Reuse the existing limited candidate set. Exclude already watched and blocked items where data supports it, make cold-start behavior explicit, and return a grounded explanation. App worker owns `app/` recommendations view, empty and cold-start behavior, user control and action handoff. Keep library signals private to the current account.
- **Reviewer:** Compare a small fixed evaluation set against the unpersonalized discovery order. Include empty history, anime and movie-heavy tastes, stale library data, unavailable candidates and two users with distinct tastes. Verify reasons match input signals, rank ordering is deterministic for fixtures, API calls are bounded, and it remains useful without any external LLM processing. Request a limited user trial before broad claims about recommendation quality.
- **Fixers:** API owner handles ranking, eligibility and explanation findings. App owner handles clarity and action flow. Re-run the evaluation and report regressions after fixes.
- **Docs:** Document ranking signals, why a title appears, supported account behavior, privacy, and validation results. Ideas such as persistent taste memory, external LLM recommendations or custom lists require their own product decision and verified permission before implementation.
- **Commit:** `feat: add explainable SIMKL recommendations`.

## First-release acceptance checklist

- [ ] Verify the exact SIMKL app registration and mobile callback paths on the deployment topology. Run the core workflows on every advertised tier. Use PRO and VIP if Free is impractical.
- [ ] Boot the documented install on a fresh database. An old schema is refused before migrations. The archived git ref remains recoverable.
- [ ] Bootstrap exactly one admin. Issue, revoke and redeem invitations. Confirm a regular member cannot issue codes or see another account’s data.
- [ ] Refresh Movies, TV and Anime library data, including an external change and a removal, with correct cursor, quota and stale-state handling.
- [ ] Display an upstream-verified Next Up title and episode. Preserve that identity through selection, confirmation and completion.
- [ ] Mark watched through touch and voice and verify both in SIMKL. Verify a failed or timed-out write before offering retry. Replaying confirmation cannot create an additional mutation.
- [ ] Run provider contract checks for OpenAI, Groq and an actual OpenAI-compatible Whisper Turbo host. Verify typed and touch workflows during provider failure, disabled speech and denied permission.
- [ ] Confirm the documented checks are green from the release commit. Confirm all claimed platforms have the required build and device evidence.
- [ ] Review public docs and UI for supported features, credentials/setup, attribution, license, limits and operator recovery.

## Decisions deferred until evidence calls for them

- SIMKL custom lists, rewatches, ratings writes and any paid integration are separate product decisions.
- An admin web console is optional after in-app administration is in use.
- Broader voice commands, arbitrary conversational agents and personalized voice recommendations can be considered after the two core intents work reliably.
- Do not treat any platform as release-supported without documented device and callback acceptance. Record which mobile targets the maintainers actually verify.
