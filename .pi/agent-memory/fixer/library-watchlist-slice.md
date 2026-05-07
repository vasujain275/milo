---
name: library-watchlist-slice
description: Library feature now has separate history and watchlist data/controller paths.
type: project
---
- `app/lib/features/library/data/library_models.dart` now includes `WatchlistItemDto`, `LibraryWatchlistItem`, and `LibrarySnapshot.watchlistItems`.
- `app/lib/features/library/data/watch_history_api.dart` now serves history, watchlist fetch, and watchlist delete.
- `app/lib/features/library/controller/library_controller.dart` keeps history behavior/cache fallback, loads watchlist separately, and supports `removeWatchlistItem(titleId)`.
- Library tests to run: `flutter test test/features/library/data/library_models_test.dart test/features/library/controller/library_controller_test.dart`.
