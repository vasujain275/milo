import 'dart:convert';
import 'dart:io';

import '../../features/titles/data/title_detail_models.dart';
import 'cache_store.dart';

class TitleDetailCache {
  TitleDetailCache({OfflineCacheStore? store})
    : _store = store ?? OfflineCacheStore();

  final OfflineCacheStore _store;

  Future<File> _resolveFile(String titleId) async {
    return _store.file(
      'title_detail_cache/${Uri.encodeComponent(titleId)}.json',
    );
  }

  Future<TitleDetail?> readDetail(String titleId) async {
    if (titleId.isEmpty) return null;

    final file = await _resolveFile(titleId);
    if (!await file.exists()) return null;

    try {
      final envelope = OfflineCacheEnvelope.fromJson(
        jsonDecode(await file.readAsString()),
      );
      final payload = envelope.payload;
      if (payload is! Map<String, dynamic>) return null;
      return TitleDetail.fromJson(payload);
    } catch (_) {
      return null;
    }
  }

  Future<void> writeDetail(TitleDetail detail) async {
    if (detail.titleId.isEmpty) return;

    final file = await _resolveFile(detail.titleId);
    await file.parent.create(recursive: true);
    await file.writeAsString(
      jsonEncode(
        OfflineCacheEnvelope(
          payload: _encodeDetail(detail),
          cachedAt: DateTime.now().toUtc(),
        ).toJson(),
      ),
    );
  }

  Map<String, dynamic> _encodeDetail(TitleDetail detail) {
    return {
      'title_id': detail.titleId,
      'title_type': detail.titleType,
      'canonical_name': detail.title,
      'poster_url': detail.posterUrl,
      'year': detail.year,
      'synopsis': detail.synopsis,
      'genres': detail.genres,
      'themes': detail.themes,
      'metadata_labels': detail.metadataLabels,
      'related_titles': detail.relatedTitles.map(_encodeRelatedTitle).toList(),
      if (detail.recommendationContext != null)
        'recommendation_context': _encodeRecommendationContext(
          detail.recommendationContext!,
        ),
    };
  }

  Map<String, dynamic> _encodeRelatedTitle(TitleRelatedTitle relatedTitle) {
    return {
      'title_id': relatedTitle.titleId,
      'title_type': relatedTitle.titleType,
      'canonical_name': relatedTitle.title,
      'reason': relatedTitle.reason,
      'poster_url': relatedTitle.posterUrl,
      'year': relatedTitle.year,
    };
  }

  Map<String, dynamic> _encodeRecommendationContext(
    TitleRecommendationContext context,
  ) {
    return {
      'rationale': context.rationale,
      'matched_signals': context.matchedSignals,
      'section_narration': context.sectionNarration,
    };
  }
}
