# Milo Manual Testing Scenarios

## Purpose

This document is a submission-ready manual validation script for professor DoD review.
It focuses on the main graded flow:

**Onboarding → Discover → title actions**

It also covers the supporting surfaces that are already implemented and worth demoing: Library, Profile, and the current offline snapshot fallback behavior.

## Android test environment / assumptions

- Test on Android first: emulator or physical device.
- Use a clean app install for the main flow.
- Sign in with a test account that can complete onboarding.
- Expect a network-connected run for happy-path validation.
- For offline checks, use Android airplane mode or disable network after a first successful load so cached snapshots can be exercised.
- Current offline behavior is **snapshot-based only**. It is not full offline sync/persistence.
- Do **not** claim integration-test coverage from this document; this is a manual execution script only.
- Chat is **non-core / partial** and out of scope for grading-critical validation.

## Core manual test matrix

| ID | Area | Preconditions | Steps | Expected result |
|---|---|---|---|---|
| MT-01 | Onboarding happy path | Fresh install; network on; valid test account | 1. Launch app. 2. Complete sign-in. 3. Complete onboarding quiz. 4. Finish any provider gating that appears. | User reaches the home shell and lands on the graded flow entry point for Discover without dead ends. |
| MT-02 | Onboarding quiz failure + retry | Fresh install; network can be toggled off for the quiz request | 1. Start onboarding. 2. Trigger quiz load with network unavailable. 3. Observe the failure state. 4. Tap retry after restoring network. | Quiz load failure is shown as a recoverable error. Retry succeeds and onboarding continues normally. |
| MT-03 | Network failure is not auth failure | Signed-in test account; force a temporary backend/network failure while loading protected content | 1. Sign in. 2. Break network before the next protected fetch. 3. Observe the app state. 4. Restore network and retry if offered. | The app shows a network/data failure state, not an auth/sign-out failure. Existing sign-in is preserved. |
| MT-04 | Discover initial load / loading state | Onboarding complete; network on | 1. Open Discover. 2. Observe initial load. 3. Wait for content. | Discover shows a stable loading state, then renders a finite set of sections/cards. No infinite feed behavior appears. |
| MT-05 | Discover empty state | Onboarding complete; use a test user with no useful recommendations or a backend state that returns no Discover content | 1. Open Discover. 2. Observe the empty/weak-content state. | Discover explains the surface is still learning and offers a natural path forward, usually toward Chat or another next step, without a blank generic placeholder. |
| MT-06 | Discover title actions | Onboarding complete; Discover content is available | 1. Open Discover. 2. Tap a title card. 3. Open the title popup/detail surface. 4. Use an available title action. 5. Observe pending and final state feedback. | Title popup/detail opens correctly. The action path is usable, shows clear in-progress feedback, and ends in a visible success or failure state without leaving the user in a dead end. |
| MT-07 | Discover offline cached fallback | Discover has been loaded once successfully; then device goes offline | 1. Load Discover while online. 2. Switch device to airplane mode. 3. Re-open or refresh Discover. | Cached snapshot content is shown instead of a hard failure. The user still sees a usable Discover experience when offline. |
| MT-08 | Library baseline and filter/no-match path | Onboarding complete; Library contains some tracked titles | 1. Open Library. 2. Apply domain and/or status filters until no items match. 3. Observe the empty state. 4. Clear or change the filters. | Library shows the filtered-empty state clearly. No-match is handled gracefully and changing filters restores the list. |
| MT-09 | Library offline cached fallback | Library has been loaded once successfully; then device goes offline | 1. Load Library while online. 2. Switch device to airplane mode. 3. Re-open or refresh Library. | Cached snapshot content is shown. Library remains usable in offline snapshot mode. |
| MT-10 | Profile baseline + stale snapshot | Profile has been loaded once successfully; then backend data is stale or device is offline | 1. Open Profile while online. 2. Record the current provider/taste state. 3. Go offline or simulate stale data. 4. Re-open Profile. | Profile shows a stale-but-usable snapshot instead of a blank failure. The user can still review account/provider state and taste summary. |
| MT-11 | Profile taste mix visualization | Profile is available for the signed-in user | 1. Open Profile. 2. Inspect the taste summary / mix visualization area. 3. Compare it with the current account state. | Profile exposes a meaningful taste mix visualization that is legible and consistent with the user’s current profile data. |
| MT-12 | Profile offline cached fallback | Profile has been loaded once successfully; then device goes offline | 1. Load Profile while online. 2. Switch device to airplane mode. 3. Re-open or refresh Profile. | Cached snapshot content is shown. Profile remains readable and does not collapse into an auth error. |

## Execution notes for graders

- Start with MT-01 through MT-06 to validate the main graded flow.
- Use MT-07, MT-09, and MT-12 to demonstrate the current offline snapshot fallbacks.
- Use MT-02 and MT-03 to show recoverable failure handling.
- Use MT-08 and MT-11 to demonstrate supporting-surface completeness.
- Do not spend grading time on Chat beyond confirming it is present but partial; it is not a grading-critical flow.

## Pass criteria

Manual validation is in good submission shape if:

- the main flow **Onboarding → Discover → title actions** completes without dead ends
- onboarding failure/retry behavior is visible and recoverable
- Discover, Library, and Profile remain usable after a prior successful load when the device goes offline
- network failure does **not** incorrectly sign the user out
- Profile shows the taste mix visualization and supporting account state clearly
- supporting surfaces behave consistently enough for a guided demo on Android

## Current limits to state honestly

- Offline behavior is snapshot-based only.
- These scenarios do not claim automated integration-test coverage.
- Chat is intentionally not treated as core validation for professor DoD grading.
