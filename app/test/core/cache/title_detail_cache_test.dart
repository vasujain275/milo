import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:milo/core/cache/cache_store.dart';
import 'package:milo/core/cache/title_detail_cache.dart';
import 'package:milo/features/titles/data/title_detail_models.dart';

void main() {
  test('writes and reads cached title details per title id', () async {
    final tempDir = await Directory.systemTemp.createTemp('title-detail-cache');
    addTearDown(() async {
      if (await tempDir.exists()) {
        await tempDir.delete(recursive: true);
      }
    });

    final cache = TitleDetailCache(
      store: OfflineCacheStore(resolveDirectory: () async => tempDir),
    );
    final first = _detail('title-1', 'Skybound Echo');
    final second = _detail('title-2', 'Forest Signal');

    await cache.writeDetail(first);
    await cache.writeDetail(second);

    final firstCacheFile = File(
      '${tempDir.path}/title_detail_cache/title-1.json',
    );
    final secondCacheFile = File(
      '${tempDir.path}/title_detail_cache/title-2.json',
    );
    expect(await firstCacheFile.exists(), isTrue);
    expect(await secondCacheFile.exists(), isTrue);

    final readFirst = await cache.readDetail('title-1');
    final readSecond = await cache.readDetail('title-2');

    expect(readFirst, isNotNull);
    expect(readFirst!.titleId, 'title-1');
    expect(readFirst.title, 'Skybound Echo');
    expect(readSecond, isNotNull);
    expect(readSecond!.titleId, 'title-2');
    expect(readSecond.title, 'Forest Signal');
  });
}

TitleDetail _detail(String titleId, String title) {
  return TitleDetail.fromJson({
    'title_id': titleId,
    'title_type': 'anime',
    'canonical_name': title,
    'synopsis': 'Synopsis for $title.',
    'genres': ['Action'],
    'themes': ['Adventure'],
    'metadata_labels': ['TV-14'],
    'related_titles': [],
  });
}
