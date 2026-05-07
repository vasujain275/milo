import 'dart:convert';
import 'dart:io';

import '../../features/discover/data/discover_models.dart';
import 'cache_store.dart';

class DiscoverCache {
  DiscoverCache({File? file, OfflineCacheStore? store})
    : _file = file,
      _store = store ?? OfflineCacheStore();

  final File? _file;
  final OfflineCacheStore _store;

  Future<File> _resolveFile() async {
    final file = _file;
    if (file != null) return file;
    return _store.file('milo_discover_feed_cache.json');
  }

  Future<DiscoverFeed?> readFeed() async {
    final file = await _resolveFile();
    if (!await file.exists()) return null;

    try {
      final envelope = OfflineCacheEnvelope.fromJson(
        jsonDecode(await file.readAsString()),
      );
      final payload = envelope.payload;
      if (payload is! Map<String, dynamic>) return null;
      return DiscoverFeed.fromJson(payload);
    } catch (_) {
      return null;
    }
  }

  Future<void> writeFeed(DiscoverFeed feed) async {
    final file = await _resolveFile();
    await file.parent.create(recursive: true);
    await file.writeAsString(
      jsonEncode(
        OfflineCacheEnvelope(
          payload: _encodeFeed(feed),
          cachedAt: DateTime.now().toUtc(),
        ).toJson(),
      ),
    );
  }

  Map<String, dynamic> _encodeFeed(DiscoverFeed feed) {
    return {
      'feed_id': feed.feedId,
      'feed_version': feed.feedVersion,
      'generated_at': feed.generatedAt?.toIso8601String(),
      'expires_at': feed.expiresAt?.toIso8601String(),
      'is_stale': feed.isStale,
      'sections': feed.sections.map(_encodeSection).toList(),
    };
  }

  Map<String, dynamic> _encodeSection(DiscoverSection section) {
    return {
      'section_id': section.sectionId,
      'section_type': section.sectionType,
      'title': section.title,
      'narration': section.narration,
      'cards': section.cards.map(_encodeCard).toList(),
    };
  }

  Map<String, dynamic> _encodeCard(DiscoverCard card) {
    final context = card.recommendationContext;
    return {
      'unified_title_id': card.unifiedTitleId,
      'title_type': card.titleType,
      'canonical_name': card.canonicalName,
      'poster_url': card.posterUrl,
      'year': card.year,
      'short_rationale': card.shortRationale,
      'matched_signals': card.matchedSignals,
      'available_actions': card.availableActions,
      if (context != null) ...{
        'rationale': context.rationale,
        'section_narration': context.sectionNarration,
      },
    };
  }
}
