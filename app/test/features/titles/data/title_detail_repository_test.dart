import 'dart:io';

import 'package:dio/dio.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:milo/core/api/api_client.dart';
import 'package:milo/core/auth/token_storage.dart';
import 'package:milo/core/cache/cache_store.dart';
import 'package:milo/core/cache/title_detail_cache.dart';
import 'package:milo/features/titles/data/title_detail_api.dart';
import 'package:milo/features/titles/data/title_detail_models.dart';
import 'package:milo/features/titles/data/title_detail_repository.dart';

void main() {
  test(
    'caches fetched title details and falls back to cache on network failure',
    () async {
      final tempDir = await Directory.systemTemp.createTemp(
        'title-detail-repository',
      );
      addTearDown(() async {
        if (await tempDir.exists()) {
          await tempDir.delete(recursive: true);
        }
      });

      final cache = TitleDetailCache(
        store: OfflineCacheStore(resolveDirectory: () async => tempDir),
      );
      final firstRepository = TitleDetailRepository(
        _FakeTitleDetailApi(
          (titleId) async => _detail(titleId, 'Skybound Echo'),
        ),
        cache: cache,
      );

      final fetched = await firstRepository.getDetail('title-1');
      expect(fetched.titleId, 'title-1');
      expect(fetched.title, 'Skybound Echo');

      final secondRepository = TitleDetailRepository(
        _FakeTitleDetailApi((titleId) async {
          throw _networkFailure('/titles/$titleId/detail');
        }),
        cache: cache,
      );

      final cached = await secondRepository.getDetail('title-1');
      expect(cached.titleId, 'title-1');
      expect(cached.title, 'Skybound Echo');
    },
  );

  test('prefetches a small distinct set of title details', () async {
    final requestedIds = <String>[];
    final repository = TitleDetailRepository(
      _FakeTitleDetailApi((titleId) async {
        requestedIds.add(titleId);
        return _detail(titleId, 'Title $titleId');
      }),
    );

    await repository.prefetchDetails([
      'title-1',
      'title-2',
      'title-1',
      'title-3',
      'title-4',
      'title-5',
    ]);

    expect(requestedIds, ['title-1', 'title-2', 'title-3', 'title-4']);
  });

  test(
    'swallows individual prefetch failures after bounding the request set',
    () async {
      final requestedIds = <String>[];
      final repository = TitleDetailRepository(
        _FakeTitleDetailApi((titleId) async {
          requestedIds.add(titleId);
          if (titleId == 'title-2') {
            throw _networkFailure('/titles/$titleId/detail');
          }
          return _detail(titleId, 'Title $titleId');
        }),
      );

      await repository.prefetchDetails([
        'title-1',
        'title-2',
        'title-3',
        'title-4',
        'title-5',
      ]);

      expect(requestedIds, ['title-1', 'title-2', 'title-3', 'title-4']);
    },
  );
}

class _FakeTitleDetailApi extends TitleDetailApi {
  _FakeTitleDetailApi(this._getTitleDetail)
    : super(ApiClient(tokenStorage: TokenStorage()));

  final Future<TitleDetail> Function(String titleId) _getTitleDetail;

  @override
  Future<TitleDetail> getTitleDetail(String titleId) =>
      _getTitleDetail(titleId);
}

TitleDetail _detail(String titleId, String title) {
  return TitleDetail.fromJson({
    'title_id': titleId,
    'title_type': 'anime',
    'canonical_name': title,
    'poster_url': 'https://example.com/$titleId.png',
    'synopsis': 'Synopsis for $title.',
    'genres': ['Action', 'Adventure'],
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

DioException _networkFailure(String path) {
  return DioException(
    requestOptions: RequestOptions(path: path),
    type: DioExceptionType.connectionError,
    error: const SocketException('offline'),
  );
}
