import 'dart:convert';
import 'dart:io';

import 'package:dio/dio.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:milo/core/api/api_client.dart';
import 'package:milo/core/auth/token_storage.dart';
import 'package:milo/core/cache/discover_cache.dart';
import 'package:milo/core/cache/library_cache.dart';
import 'package:milo/core/cache/profile_cache.dart';
import 'package:milo/features/discover/data/discover_api.dart';
import 'package:milo/features/discover/data/discover_models.dart';
import 'package:milo/features/discover/data/discover_repository.dart';
import 'package:milo/features/library/controller/library_controller.dart';
import 'package:milo/features/library/data/library_models.dart';
import 'package:milo/features/library/data/watch_history_api.dart';
import 'package:milo/features/profile/data/profile_api.dart';
import 'package:milo/features/profile/data/profile_models.dart';
import 'package:milo/features/profile/data/profile_repository.dart';

void main() {
  group('offline cache envelopes', () {
    test(
      'discover cache writes cached_at wrapper and reads legacy payloads',
      () async {
        final tempDir = await Directory.systemTemp.createTemp(
          'discover-cache-test',
        );
        addTearDown(() async {
          if (await tempDir.exists()) {
            await tempDir.delete(recursive: true);
          }
        });

        final file = File('${tempDir.path}/discover.json');
        final cache = DiscoverCache(file: file);
        final feed = _discoverFeed();

        await cache.writeFeed(feed);

        final written =
            jsonDecode(await file.readAsString()) as Map<String, dynamic>;
        expect(written['cached_at'], isA<String>());
        expect(written['payload'], isA<Map<String, dynamic>>());
        expect(written.containsKey('feed_id'), isFalse);

        expect(await cache.readFeed(), isNotNull);
        final readBack = await cache.readFeed();
        expect(readBack!.feedId, feed.feedId);
        expect(
          readBack.sections.single.cards.single.canonicalName,
          'Skybound Echo',
        );

        await file.writeAsString(jsonEncode(feedToJson(feed)));
        final legacy = await cache.readFeed();
        expect(legacy!.feedId, feed.feedId);
        expect(legacy.isStale, isFalse);
      },
    );

    test(
      'library cache writes last_updated wrapper and reads legacy payloads',
      () async {
        final tempDir = await Directory.systemTemp.createTemp(
          'library-cache-test',
        );
        addTearDown(() async {
          if (await tempDir.exists()) {
            await tempDir.delete(recursive: true);
          }
        });

        final file = File('${tempDir.path}/library.json');
        final cache = LibraryCache(file: file);
        final history = [_watchHistoryItem()];

        await cache.writeHistory(history);

        final written =
            jsonDecode(await file.readAsString()) as Map<String, dynamic>;
        expect(written['last_updated'], isA<String>());
        expect(written['payload'], isA<List<dynamic>>());
        expect(written.containsKey('id'), isFalse);

        final readBack = await cache.readHistory();
        expect(readBack, isNotNull);
        expect(readBack, hasLength(1));
        expect(readBack!.single.titleName, 'Skybound Echo');

        await file.writeAsString(
          jsonEncode(history.map((item) => item.toJson()).toList()),
        );
        final legacy = await cache.readHistory();
        expect(legacy, hasLength(1));
        expect(legacy!.single.titleId, 'title-1');
      },
    );

    test(
      'profile cache writes last_updated wrapper and reads legacy payloads',
      () async {
        final tempDir = await Directory.systemTemp.createTemp(
          'profile-cache-test',
        );
        addTearDown(() async {
          if (await tempDir.exists()) {
            await tempDir.delete(recursive: true);
          }
        });

        final file = File('${tempDir.path}/profile.json');
        final cache = ProfileCache(file: file);
        final profile = _profileResponse();

        await cache.writeProfile(profile);

        final written =
            jsonDecode(await file.readAsString()) as Map<String, dynamic>;
        expect(written['last_updated'], isA<String>());
        expect(written['payload'], isA<Map<String, dynamic>>());
        expect(written.containsKey('user'), isFalse);

        final readBack = await cache.readProfile();
        expect(readBack, isNotNull);
        expect(readBack!.user.name, 'Milo Vasquez');

        await file.writeAsString(jsonEncode(profileToJson(profile)));
        final legacy = await cache.readProfile();
        expect(legacy, isNotNull);
        expect(legacy!.providers['anilist']?.username, 'milo_user');
      },
    );
  });

  group('repository cache fallback', () {
    test(
      'discover repository falls back to cached data and marks it stale',
      () async {
        final tempDir = await Directory.systemTemp.createTemp(
          'discover-repo-cache-test',
        );
        addTearDown(() async {
          if (await tempDir.exists()) {
            await tempDir.delete(recursive: true);
          }
        });

        final cache = DiscoverCache(
          file: File('${tempDir.path}/discover.json'),
        );
        final feed = _discoverFeed();
        await cache.writeFeed(feed);

        final repository = DiscoverRepository(
          _FakeDiscoverApi(
            getDiscoverFeed: () async => throw _networkFailure('/discover'),
            refreshDiscoverFeed: () async =>
                throw _networkFailure('/discover/refresh'),
          ),
          cache: cache,
        );

        final snapshot = await repository.getFeed();
        expect(snapshot.feedId, feed.feedId);
        expect(snapshot.isStale, isTrue);
      },
    );

    test(
      'library repository falls back to cached data and marks it stale',
      () async {
        final tempDir = await Directory.systemTemp.createTemp(
          'library-repo-cache-test',
        );
        addTearDown(() async {
          if (await tempDir.exists()) {
            await tempDir.delete(recursive: true);
          }
        });

        final cache = LibraryCache(file: File('${tempDir.path}/library.json'));
        final history = [_watchHistoryItem()];
        await cache.writeHistory(history);

        final repository = LibraryRepository(
          _FakeWatchHistoryApi(
            fetchHistory: () async => throw _networkFailure('/watch/history'),
          ),
          cache: cache,
        );

        final snapshot = await repository.loadLibrary();
        expect(snapshot.items, hasLength(1));
        expect(snapshot.items.single.titleName, 'Skybound Echo');
        expect(snapshot.isStale, isTrue);
      },
    );

    test(
      'profile repository falls back to cached data and marks it stale',
      () async {
        final tempDir = await Directory.systemTemp.createTemp(
          'profile-repo-cache-test',
        );
        addTearDown(() async {
          if (await tempDir.exists()) {
            await tempDir.delete(recursive: true);
          }
        });

        final cache = ProfileCache(file: File('${tempDir.path}/profile.json'));
        final profile = _profileResponse();
        await cache.writeProfile(profile);

        final repository = ProfileRepository(
          _FakeProfileApi(
            getProfile: () async => throw _networkFailure('/profile'),
            getMemory: () async => profile.memory,
          ),
          cache: cache,
        );

        final snapshot = await repository.getProfile();
        expect(snapshot.profile.user.name, 'Milo Vasquez');
        expect(snapshot.isStale, isTrue);
      },
    );
  });
}

class _FakeDiscoverApi extends DiscoverApi {
  _FakeDiscoverApi({
    required Future<DiscoverFeed> Function() getDiscoverFeed,
    required Future<DiscoverFeed> Function() refreshDiscoverFeed,
  }) : _getDiscoverFeed = getDiscoverFeed,
       _refreshDiscoverFeed = refreshDiscoverFeed,
       super(ApiClient(tokenStorage: TokenStorage()));

  final Future<DiscoverFeed> Function() _getDiscoverFeed;
  final Future<DiscoverFeed> Function() _refreshDiscoverFeed;

  @override
  Future<DiscoverFeed> getDiscoverFeed() => _getDiscoverFeed();

  @override
  Future<DiscoverFeed> refreshDiscoverFeed() => _refreshDiscoverFeed();
}

class _FakeWatchHistoryApi extends WatchHistoryApi {
  _FakeWatchHistoryApi({
    required Future<List<WatchHistoryItemDto>> Function() fetchHistory,
    Future<List<WatchlistItemDto>> Function()? fetchWatchlist,
  }) : _fetchHistory = fetchHistory,
       _fetchWatchlist = fetchWatchlist ?? (() async => const []),
       super(ApiClient(tokenStorage: TokenStorage()));

  final Future<List<WatchHistoryItemDto>> Function() _fetchHistory;
  final Future<List<WatchlistItemDto>> Function() _fetchWatchlist;

  @override
  Future<List<WatchHistoryItemDto>> fetchHistory() => _fetchHistory();

  @override
  Future<List<WatchlistItemDto>> fetchWatchlist() => _fetchWatchlist();
}

class _FakeProfileApi extends ProfileApi {
  _FakeProfileApi({
    required Future<ProfileResponse> Function() getProfile,
    required Future<ProfileMemoryData> Function() getMemory,
  }) : _getProfile = getProfile,
       _getMemory = getMemory,
       super(ApiClient(tokenStorage: TokenStorage()));

  final Future<ProfileResponse> Function() _getProfile;
  final Future<ProfileMemoryData> Function() _getMemory;

  @override
  Future<ProfileResponse> getProfile() => _getProfile();

  @override
  Future<ProfileMemoryData> getMemory() => _getMemory();
}

DioException _networkFailure(String path) {
  return DioException(
    requestOptions: RequestOptions(path: path),
    type: DioExceptionType.connectionError,
    error: const SocketException('offline'),
  );
}

DiscoverFeed _discoverFeed() {
  return DiscoverFeed(
    feedId: 'discover-feed-1',
    feedVersion: 'v3',
    generatedAt: DateTime.utc(2026, 5, 4, 10, 30),
    expiresAt: DateTime.utc(2026, 5, 4, 12, 0),
    isStale: false,
    sections: [
      DiscoverSection(
        sectionId: 'section-1',
        sectionType: 'recommended',
        title: 'Because you watched',
        narration: 'Hand-picked based on recent activity.',
        cards: const [
          DiscoverCard(
            unifiedTitleId: 'title-1',
            titleType: 'anime',
            canonicalName: 'Skybound Echo',
            posterUrl: 'https://example.com/poster.png',
            year: 2024,
            shortRationale: 'Strong overlap with your interests.',
            matchedSignals: ['space', 'teamwork'],
            availableActions: ['add_to_watchlist', 'hide'],
          ),
        ],
      ),
    ],
  );
}

WatchHistoryItemDto _watchHistoryItem() {
  return WatchHistoryItemDto(
    id: 'history-1',
    titleId: 'title-1',
    titleName: 'Skybound Echo',
    titleType: 'anime',
    posterUrl: 'https://example.com/poster.png',
    status: 'watching',
    progress: 7,
    totalEpisodes: 12,
    rating: 4.5,
    source: 'AniList',
    lastWatchedAt: DateTime.utc(2026, 5, 3, 21, 45),
    createdAt: DateTime.utc(2026, 5, 4, 8, 0),
    updatedAt: DateTime.utc(2026, 5, 4, 9, 15),
  );
}

ProfileResponse _profileResponse() {
  return ProfileResponse(
    user: const ProfileUser(name: 'Milo Vasquez', email: 'milo@example.com'),
    tasteMemory: const ProfileTasteMemory(categories: []),
    memory: const ProfileMemoryData(
      summaries: ['Keeps coming back to sci-fi.'],
      facts: [],
    ),
    providers: {
      'anilist': const ProfileConnection(
        provider: 'anilist',
        username: 'milo_user',
        connected: true,
      ),
    },
  );
}

Map<String, dynamic> feedToJson(DiscoverFeed feed) {
  return {
    'feed_id': feed.feedId,
    'feed_version': feed.feedVersion,
    'generated_at': feed.generatedAt?.toIso8601String(),
    'expires_at': feed.expiresAt?.toIso8601String(),
    'is_stale': feed.isStale,
    'sections': feed.sections
        .map(
          (section) => {
            'section_id': section.sectionId,
            'section_type': section.sectionType,
            'title': section.title,
            'narration': section.narration,
            'cards': section.cards
                .map(
                  (card) => {
                    'unified_title_id': card.unifiedTitleId,
                    'title_type': card.titleType,
                    'canonical_name': card.canonicalName,
                    'poster_url': card.posterUrl,
                    'year': card.year,
                    'short_rationale': card.shortRationale,
                    'matched_signals': card.matchedSignals,
                    'available_actions': card.availableActions,
                  },
                )
                .toList(),
          },
        )
        .toList(),
  };
}

Map<String, dynamic> profileToJson(ProfileResponse profile) {
  return {
    'user': {
      'name': profile.user.name,
      'email': profile.user.email,
      'avatar_url': profile.user.avatarUrl,
    },
    'taste_memory': {
      'categories': profile.tasteMemory.categories
          .map((category) => {'label': category.label, 'items': category.items})
          .toList(),
    },
    'memory': {
      'summaries': profile.memory.summaries,
      'facts': profile.memory.facts
          .map(
            (fact) => {
              'id': fact.id,
              'content': fact.content,
              'sensitivity': fact.sensitivity,
              'category': fact.category,
            },
          )
          .toList(),
    },
    'providers': {
      for (final entry in profile.providers.entries)
        entry.key: {
          'provider': entry.value.provider,
          'username': entry.value.username,
          'connected': entry.value.connected,
        },
    },
  };
}
