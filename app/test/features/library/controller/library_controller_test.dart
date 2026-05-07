import 'dart:async';
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:milo/core/api/api_client.dart';
import 'package:milo/core/auth/token_storage.dart';
import 'package:milo/core/cache/cache_store.dart';
import 'package:milo/core/cache/library_cache.dart';
import 'package:milo/features/library/controller/library_controller.dart';
import 'package:milo/features/library/data/library_models.dart';
import 'package:milo/features/library/data/watch_history_api.dart';
import 'package:milo/features/titles/data/title_detail_api.dart';
import 'package:milo/features/titles/data/title_detail_models.dart';
import 'package:milo/features/titles/data/title_detail_repository.dart';

void main() {
  test(
    'maps watch-history rows to canonical title ids for library items',
    () async {
      final tempDir = await Directory.systemTemp.createTemp(
        'library-controller-title-id',
      );
      addTearDown(() async {
        if (await tempDir.exists()) {
          await tempDir.delete(recursive: true);
        }
      });

      final repository = LibraryRepository(
        _FakeWatchHistoryApi([
          _watchHistoryItem(id: 'history-1', titleId: 'title-1'),
          _watchHistoryItem(id: 'history-2', titleId: 'title-2'),
        ]),
        cache: LibraryCache(
          store: OfflineCacheStore(resolveDirectory: () async => tempDir),
        ),
      );

      final snapshot = await repository.loadLibrary();

      expect(snapshot.items, hasLength(2));
      expect(snapshot.items.map((item) => item.id), ['title-1', 'title-2']);
      expect(snapshot.watchlistItems, isEmpty);
    },
  );

  test(
    'prefetches bounded distinct canonical title ids from loaded library',
    () async {
      final tempDir = await Directory.systemTemp.createTemp(
        'library-controller-prefetch',
      );
      addTearDown(() async {
        if (await tempDir.exists()) {
          await tempDir.delete(recursive: true);
        }
      });

      final loadCompleter = Completer<List<WatchHistoryItemDto>>();
      final prefetchedTitleIds = <String>[];
      final prefetchCompleter = Completer<void>();

      final controller = LibraryController(
        _CompletingLibraryRepository(loadCompleter.future),
        _RecordingTitleDetailRepository(prefetchedTitleIds, prefetchCompleter),
      );

      loadCompleter.complete([
        _watchHistoryItem(id: 'history-1', titleId: 'title-1'),
        _watchHistoryItem(id: 'history-2', titleId: 'title-2'),
        _watchHistoryItem(id: 'history-3', titleId: 'title-1'),
        _watchHistoryItem(id: 'history-4', titleId: 'title-3'),
        _watchHistoryItem(id: 'history-5', titleId: 'title-4'),
        _watchHistoryItem(id: 'history-6', titleId: 'title-5'),
      ]);

      await prefetchCompleter.future;

      expect(controller.state.isLoading, isFalse);
      expect(prefetchedTitleIds, ['title-1', 'title-2', 'title-3', 'title-4']);
    },
  );

  test('removes a watchlist item locally after successful delete', () async {
    final controller = LibraryController(
      _SnapshotLibraryRepository(
        LibrarySnapshot(
          items: const [],
          watchlistItems: [
            _watchlistItem(id: 'watchlist-1', unifiedTitleId: 'title-1'),
            _watchlistItem(id: 'watchlist-2', unifiedTitleId: 'title-2'),
          ],
          isStale: false,
        ),
      ),
      _RecordingTitleDetailRepository(<String>[], Completer<void>()),
    );

    await controller.loadLibrary();
    expect(controller.state.watchlistItems, hasLength(2));

    await controller.removeWatchlistItem('title-1');

    expect(controller.state.watchlistItems, hasLength(1));
    expect(controller.state.watchlistItems.single.unifiedTitleId, 'title-2');
  });
}

class _FakeWatchHistoryApi extends WatchHistoryApi {
  _FakeWatchHistoryApi(this._items)
    : super(ApiClient(tokenStorage: TokenStorage()));

  final List<WatchHistoryItemDto> _items;

  @override
  Future<List<WatchHistoryItemDto>> fetchHistory() async => _items;

  @override
  Future<List<WatchlistItemDto>> fetchWatchlist() async => const [];

  @override
  Future<bool> deleteWatchlistItem(String titleId) async => true;
}

class _CompletingLibraryRepository extends LibraryRepository {
  _CompletingLibraryRepository(this._itemsFuture)
    : super(_FakeWatchHistoryApi(const []));

  final Future<List<WatchHistoryItemDto>> _itemsFuture;

  @override
  Future<LibrarySnapshot> loadLibrary() async {
    final items = await _itemsFuture;
    return LibrarySnapshot(
      items: items
          .map(
            (dto) => LibraryItem(
              id: dto.titleId,
              titleName: dto.titleName,
              posterUrl: dto.posterUrl,
              statusLabel: dto.status,
              status: LibraryStatusFilter.inProgress,
              progressLabel: '${dto.progress.toInt()} watched',
              progress: dto.progress.toInt(),
              totalEpisodes: dto.totalEpisodes,
              ratingOutOfFive: null,
              domain: LibraryContentDomain.anime,
              lastWatchedAt: dto.lastWatchedAt,
            ),
          )
          .toList(),
      watchlistItems: const [],
      isStale: false,
    );
  }
}

class _SnapshotLibraryRepository extends LibraryRepository {
  _SnapshotLibraryRepository(this._snapshot)
    : super(_FakeWatchHistoryApi(const []));

  final LibrarySnapshot _snapshot;

  @override
  Future<LibrarySnapshot> loadLibrary() async => _snapshot;

  @override
  Future<bool> removeWatchlistItem(String titleId) async => true;
}

class _RecordingTitleDetailRepository extends TitleDetailRepository {
  _RecordingTitleDetailRepository(this._requestedIds, this._done)
    : super(_FakeTitleDetailApi((_) async => _detail('unused')));

  final List<String> _requestedIds;
  final Completer<void> _done;

  @override
  Future<void> prefetchDetails(
    Iterable<String> titleIds, {
    int maxCount = 4,
  }) async {
    _requestedIds.addAll(titleIds);
    if (!_done.isCompleted) _done.complete();
  }
}

class _FakeTitleDetailApi extends TitleDetailApi {
  _FakeTitleDetailApi(this._getTitleDetail)
    : super(ApiClient(tokenStorage: TokenStorage()));

  final Future<TitleDetail> Function(String titleId) _getTitleDetail;

  @override
  Future<TitleDetail> getTitleDetail(String titleId) =>
      _getTitleDetail(titleId);
}

WatchHistoryItemDto _watchHistoryItem({
  required String id,
  required String titleId,
}) {
  final now = DateTime.parse('2024-01-01T00:00:00.000Z');
  return WatchHistoryItemDto(
    id: id,
    titleId: titleId,
    titleName: 'Title $titleId',
    titleType: 'anime',
    posterUrl: null,
    status: 'watching',
    progress: 1,
    totalEpisodes: 12,
    rating: null,
    source: 'anilist',
    lastWatchedAt: now,
    createdAt: now,
    updatedAt: now,
  );
}

LibraryWatchlistItem _watchlistItem({
  required String id,
  required String unifiedTitleId,
}) {
  final now = DateTime.parse('2024-01-01T00:00:00.000Z');
  return LibraryWatchlistItem(
    id: id,
    unifiedTitleId: unifiedTitleId,
    titleName: 'Title $unifiedTitleId',
    titleType: 'anime',
    posterUrl: null,
    priority: 1,
    notes: null,
    source: 'anilist',
    addedAt: now,
    createdAt: now,
    updatedAt: now,
  );
}

TitleDetail _detail(String titleId) {
  return TitleDetail.fromJson({
    'title_id': titleId,
    'title_type': 'anime',
    'canonical_name': 'Title $titleId',
    'poster_url': 'https://example.com/$titleId.png',
    'synopsis': 'Synopsis for Title $titleId.',
    'genres': ['Action'],
    'themes': ['Friendship'],
    'metadata_labels': ['TV-14'],
    'related_titles': [],
    'recommendation_context': {
      'rationale': 'Matches your taste.',
      'matched_signals': ['space'],
      'section_narration': 'Because you liked similar adventures.',
    },
  });
}
