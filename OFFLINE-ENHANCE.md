# MILO Offline Fallback Enhancement Plan

## Goal

Add proper offline fallback for the Flutter app in `app/` so professor can verify cached content and clear offline UX.

## Approved decisions

- Offline content scope:
  - Discover cached feed
  - Library cached watch history
  - Profile cached snapshot
  - Title detail cached detail
  - Chat offline UX only; no queued sends and no cached/queued chat scope
- Storage:
  - Durable JSON files using `path_provider`
  - Replace current `Directory.systemTemp` cache files
- Freshness:
  - Always show available cache when network fails
  - Always label cached content as stale/offline
  - Add last-updated metadata where practical
- Privacy/account lifecycle:
  - Clear all offline cache on sign out
  - Do not persist tokens/secrets in cache
- Offline detection:
  - Use existing `DioException.isNetworkFailure`
  - Offline popup/banner appears after network failure is observed
- UX:
  - Show one offline popup when the app first detects offline mode
  - Show screen-level cached/offline banners on affected screens
  - Keep app usable for read-only cached surfaces
- Title detail:
  - Cache opened title details
  - Prefetch/cache visible Discover and Library title details where safe

## Current state from exploration

- Existing cache files:
  - `app/lib/core/cache/discover_cache.dart`
  - `app/lib/core/cache/library_cache.dart`
  - `app/lib/core/cache/profile_cache.dart`
- Existing caches use `Directory.systemTemp`, which is not durable enough.
- Existing network-first/cache-fallback exists for Discover, Library, Profile.
- Title detail has route-data UI fallback but no durable cache.
- Chat has network-only data flow. Docs exclude chat offline support.
- Global connection indicator exists, but it is a small dot and not enough for grading clarity.

## Non-goals

- No offline-first chat.
- No queued sends.
- No optimistic sync engine.
- No Drift/SQLite migration.
- No provider/auth token caching outside existing secure storage.
- No cache for OAuth secrets.

## Slice plan

### Slice 1 — Shared durable cache foundation

- Agent type: Fixer
- Worktree: `/home/vasu/personal/milo/.worktrees/offline-cache-foundation`
- Allowed scope:
  - `app/pubspec.yaml`
  - `app/pubspec.lock`
  - `app/lib/core/cache/**`
- Work:
  - Add `path_provider` dependency.
  - Add small cache path/store helper for durable JSON cache directory.
  - Add shared clear-all offline cache function.
  - Keep file-based JSON approach simple.
- Acceptance:
  - Cache directory is app-support/documents based, not temp.
  - Helper is testable/injectable where possible.
  - No app feature behavior changed yet except storage foundation.

### Slice 2 — Migrate Discover/Library/Profile caches

- Agent type: Fixer
- Worktree: `/home/vasu/personal/milo/.worktrees/offline-core-caches`
- Allowed scope:
  - `app/lib/core/cache/discover_cache.dart`
  - `app/lib/core/cache/library_cache.dart`
  - `app/lib/core/cache/profile_cache.dart`
  - `app/lib/features/discover/data/discover_repository.dart`
  - `app/lib/features/library/controller/library_controller.dart`
  - `app/lib/features/profile/data/profile_repository.dart`
  - related tests under `app/test/**`
- Work:
  - Move all three cache classes to durable cache foundation.
  - Preserve existing fallback semantics.
  - Add cache metadata where practical: cached_at / last_updated.
  - On network failure, return cached content marked stale.
- Acceptance:
  - Discover, Library, Profile read cached data after network failure.
  - Cache survives app restart in normal app storage.
  - No fallback for auth/server validation errors unless already classified as network failure.
  - Tests cover read/write and network-failure fallback where practical.

### Slice 3 — Clear offline cache on sign out

- Agent type: Fixer
- Worktree: `/home/vasu/personal/milo/.worktrees/offline-signout-clear`
- Allowed scope:
  - `app/lib/app/providers.dart`
  - `app/lib/core/cache/**`
  - auth/sign-out related tests if present
- Work:
  - Wire cache clear into sign-out flow.
  - Best-effort clear; sign out must not fail if cache clear fails.
- Acceptance:
  - Sign out clears Discover/Library/Profile/Title caches.
  - Tokens remain handled only by existing secure token logic.
  - Cache clear failure is non-blocking.

### Slice 4 — Title detail cache and safe prefetch

- Agent type: Fixer
- Worktree: `/home/vasu/personal/milo/.worktrees/offline-title-detail-cache`
- Allowed scope:
  - `app/lib/core/cache/**`
  - `app/lib/features/titles/data/**`
  - `app/lib/features/discover/data/**`
  - `app/lib/features/library/controller/library_controller.dart`
  - related tests under `app/test/features/titles/**`
- Work:
  - Add durable title detail cache keyed by title id.
  - Cache opened title detail after successful fetch.
  - On network failure, return cached title detail marked stale if model supports it or expose stale state through provider result.
  - Prefetch/cache visible Discover and Library titles conservatively.
- Acceptance:
  - Previously viewed title detail opens offline from cache.
  - Visible Discover/Library title details are prefetched without blocking screen load.
  - Prefetch failures are swallowed.
  - No excessive API storm; use bounded/conservative prefetch.

### Slice 5 — Offline popup and screen banners

- Agent type: Designer
- Worktree: `/home/vasu/personal/milo/.worktrees/offline-ui-banners`
- Allowed scope:
  - `app/lib/app/shell/**`
  - `app/lib/features/discover/presentation/**`
  - `app/lib/features/library/presentation/**`
  - `app/lib/features/profile/presentation/**`
  - `app/lib/features/titles/presentation/**`
  - `app/lib/features/chat/presentation/**`
  - theme files only if needed for shared tokens
- Work:
  - Add one-time offline popup when existing connection status moves to disconnected/error due to network failure.
  - Add screen banners for cached Discover, Library, Profile, and Title detail.
  - Add chat offline UX: clear banner and disabled/send retry messaging; no queued send promise.
  - Match `DESIGN.md`: cinematic, dark, premium, not noisy.
- Acceptance:
  - Offline mode is obvious for professor demo.
  - Cached screens clearly say content is saved/stale.
  - Chat does not imply offline chat support.
  - UI avoids blocking use of cached read-only content.

### Slice 6 — Verification and docs

- Agent type: Fixer
- Worktree: `/home/vasu/personal/milo/.worktrees/offline-cache-foundation`
- Status: complete
- Allowed scope:
  - `app/test/**`
  - `docs/MOBILE.md`
  - `docs/ARCHITECTURE.md`
  - `project-dods/**`
  - `OFFLINE-ENHANCE.md`
- Work:
  - Add/update tests for cache persistence/fallback and stale UI.
  - Update docs to describe implemented offline fallback truthfully.
  - Keep chat offline limitation explicit.
- Acceptance:
  - Relevant Flutter tests pass.
  - Docs match actual implementation.
  - Project DOD offline gap is addressed.

## Verification plan

After each slice:

- Run an Explorer verification.
- Report touched files.
- Check acceptance criteria.
- Run relevant tests/build/lint where feasible.
- Stop/re-plan if slice grows or touches unrelated scope.

Final verification:

- `flutter test` from `app/` if environment permits.
- `flutter analyze` from `app/` if environment permits.
- Manual reasoning pass for:
  - online success writes cache
  - offline network failure reads cache
  - stale/offline UI visible
  - sign out clears cache
  - chat does not claim queued/offline support

## Commit plan

One final commit after full verification:

`feat(offline): add durable cached fallback`
