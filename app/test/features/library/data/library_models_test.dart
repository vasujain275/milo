import 'package:flutter_test/flutter_test.dart';
import 'package:milo/features/library/data/library_models.dart';

void main() {
  group('Library models', () {
    test('parses watch history DTOs and round-trips through cache JSON', () {
      final lastWatchedAt = DateTime.utc(2026, 5, 3, 21, 45);
      final createdAt = DateTime.utc(2026, 5, 4, 8, 0);
      final updatedAt = DateTime.utc(2026, 5, 4, 9, 15);

      final dto = WatchHistoryItemDto.fromJson({
        'id': 'history-1',
        'title_id': 'title-1',
        'title_name': 'Skybound Echo',
        'title_type': 'anime',
        'poster_url': 'https://example.com/poster.png',
        'status': 'watching',
        'progress': 7,
        'total_episodes': 12,
        'rating': 4.5,
        'source': 'AniList',
        'last_watched_at': lastWatchedAt.toIso8601String(),
        'created_at': createdAt.toIso8601String(),
        'updated_at': updatedAt.toIso8601String(),
      });

      expect(dto.id, 'history-1');
      expect(dto.titleId, 'title-1');
      expect(dto.titleName, 'Skybound Echo');
      expect(dto.titleType, 'anime');
      expect(dto.posterUrl, 'https://example.com/poster.png');
      expect(dto.status, 'watching');
      expect(dto.progress, 7);
      expect(dto.totalEpisodes, 12);
      expect(dto.rating, 4.5);
      expect(dto.source, 'AniList');
      expect(dto.lastWatchedAt, lastWatchedAt);
      expect(dto.createdAt, createdAt);
      expect(dto.updatedAt, updatedAt);

      expect(dto.toJson(), {
        'id': 'history-1',
        'title_id': 'title-1',
        'title_name': 'Skybound Echo',
        'title_type': 'anime',
        'poster_url': 'https://example.com/poster.png',
        'status': 'watching',
        'progress': 7,
        'total_episodes': 12,
        'rating': 4.5,
        'source': 'AniList',
        'last_watched_at': lastWatchedAt.toIso8601String(),
        'created_at': createdAt.toIso8601String(),
        'updated_at': updatedAt.toIso8601String(),
      });

      final roundTripped = WatchHistoryItemDto.fromJson(dto.toJson());
      expect(roundTripped.id, dto.id);
      expect(roundTripped.titleId, dto.titleId);
      expect(roundTripped.titleName, dto.titleName);
      expect(roundTripped.titleType, dto.titleType);
      expect(roundTripped.posterUrl, dto.posterUrl);
      expect(roundTripped.status, dto.status);
      expect(roundTripped.progress, dto.progress);
      expect(roundTripped.totalEpisodes, dto.totalEpisodes);
      expect(roundTripped.rating, dto.rating);
      expect(roundTripped.source, dto.source);
      expect(roundTripped.lastWatchedAt, dto.lastWatchedAt);
      expect(roundTripped.createdAt, dto.createdAt);
      expect(roundTripped.updatedAt, dto.updatedAt);
    });

    test(
      'omits null optional fields when serializing sparse cache entries',
      () {
        final createdAt = DateTime.utc(2026, 5, 4, 8, 0);
        final updatedAt = DateTime.utc(2026, 5, 4, 9, 15);

        final dto = WatchHistoryItemDto(
          id: 'history-2',
          titleId: 'title-2',
          titleName: 'Plain Entry',
          titleType: 'film',
          posterUrl: null,
          status: 'completed',
          progress: 1,
          totalEpisodes: null,
          rating: null,
          source: 'tmdb',
          lastWatchedAt: null,
          createdAt: createdAt,
          updatedAt: updatedAt,
        );

        final json = dto.toJson();
        expect(json['id'], 'history-2');
        expect(json['title_id'], 'title-2');
        expect(json['poster_url'], isNull);
        expect(json['total_episodes'], isNull);
        expect(json['rating'], isNull);
        expect(json['last_watched_at'], isNull);
        expect(json.containsKey('poster_url'), isFalse);
        expect(json.containsKey('total_episodes'), isFalse);
        expect(json.containsKey('rating'), isFalse);
        expect(json.containsKey('last_watched_at'), isFalse);
      },
    );

    test('parses watchlist DTOs and round-trips through cache JSON', () {
      final addedAt = DateTime.utc(2026, 5, 3, 21, 45);
      final createdAt = DateTime.utc(2026, 5, 4, 8, 0);
      final updatedAt = DateTime.utc(2026, 5, 4, 9, 15);

      final dto = WatchlistItemDto.fromJson({
        'id': 'watchlist-1',
        'unified_title_id': 'title-1',
        'title_name': 'Skybound Echo',
        'title_type': 'anime',
        'poster_url': 'https://example.com/poster.png',
        'priority': 2,
        'notes': 'Watch after finishing current season',
        'source': 'AniList',
        'added_at': addedAt.toIso8601String(),
        'created_at': createdAt.toIso8601String(),
        'updated_at': updatedAt.toIso8601String(),
      });

      expect(dto.id, 'watchlist-1');
      expect(dto.unifiedTitleId, 'title-1');
      expect(dto.titleName, 'Skybound Echo');
      expect(dto.titleType, 'anime');
      expect(dto.posterUrl, 'https://example.com/poster.png');
      expect(dto.priority, 2);
      expect(dto.notes, 'Watch after finishing current season');
      expect(dto.source, 'AniList');
      expect(dto.addedAt, addedAt);
      expect(dto.createdAt, createdAt);
      expect(dto.updatedAt, updatedAt);

      expect(dto.toJson(), {
        'id': 'watchlist-1',
        'unified_title_id': 'title-1',
        'title_name': 'Skybound Echo',
        'title_type': 'anime',
        'poster_url': 'https://example.com/poster.png',
        'priority': 2,
        'notes': 'Watch after finishing current season',
        'source': 'AniList',
        'added_at': addedAt.toIso8601String(),
        'created_at': createdAt.toIso8601String(),
        'updated_at': updatedAt.toIso8601String(),
      });

      final roundTripped = WatchlistItemDto.fromJson(dto.toJson());
      expect(roundTripped.id, dto.id);
      expect(roundTripped.unifiedTitleId, dto.unifiedTitleId);
      expect(roundTripped.titleName, dto.titleName);
      expect(roundTripped.titleType, dto.titleType);
      expect(roundTripped.posterUrl, dto.posterUrl);
      expect(roundTripped.priority, dto.priority);
      expect(roundTripped.notes, dto.notes);
      expect(roundTripped.source, dto.source);
      expect(roundTripped.addedAt, dto.addedAt);
      expect(roundTripped.createdAt, dto.createdAt);
      expect(roundTripped.updatedAt, dto.updatedAt);
    });

    test('stores separate history and watchlist snapshot items', () {
      final snapshot = LibrarySnapshot(
        items: const [
          LibraryItem(
            id: 'item-1',
            titleName: 'Skybound Echo',
            posterUrl: 'https://example.com/poster.png',
            statusLabel: 'Watching',
            status: LibraryStatusFilter.inProgress,
            progressLabel: '7/12 episodes',
            progress: 7,
            totalEpisodes: 12,
            ratingOutOfFive: 4.5,
            domain: LibraryContentDomain.anime,
            lastWatchedAt: null,
          ),
        ],
        watchlistItems: [
          LibraryWatchlistItem(
            id: 'watchlist-1',
            unifiedTitleId: 'title-1',
            titleName: 'Skybound Echo',
            titleType: 'anime',
            posterUrl: null,
            priority: 1,
            notes: null,
            source: 'AniList',
            addedAt: DateTime.utc(2026, 5, 3, 21, 45),
            createdAt: DateTime.utc(2026, 5, 4, 8, 0),
            updatedAt: DateTime.utc(2026, 5, 4, 9, 15),
          ),
        ],
        isStale: true,
      );

      expect(snapshot.items, hasLength(1));
      expect(snapshot.items.single.titleName, 'Skybound Echo');
      expect(snapshot.watchlistItems, hasLength(1));
      expect(snapshot.watchlistItems.single.unifiedTitleId, 'title-1');
      expect(snapshot.watchlistItems.single.priority, 1);
      expect(snapshot.isStale, isTrue);
    });
  });
}
