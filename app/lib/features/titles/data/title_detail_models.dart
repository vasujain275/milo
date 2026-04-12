class TitleDetail {
  const TitleDetail({
    required this.titleId,
    required this.titleType,
    required this.title,
    required this.synopsis,
    required this.genres,
    required this.themes,
    required this.metadataLabels,
    required this.relatedTitles,
    required this.recommendationContext,
    this.posterUrl,
    this.year,
  });

  final String titleId;
  final String titleType;
  final String title;
  final String? posterUrl;
  final int? year;
  final String synopsis;
  final List<String> genres;
  final List<String> themes;
  final List<String> metadataLabels;
  final List<TitleRelatedTitle> relatedTitles;
  final TitleRecommendationContext? recommendationContext;

  factory TitleDetail.fromJson(Map<String, dynamic> json) {
    return TitleDetail(
      titleId: _firstString(json, ['title_id', 'unified_title_id', 'id']),
      titleType: _firstString(json, ['title_type', 'type']),
      title: _firstString(json, [
        'canonical_name',
        'title',
        'name',
      ], fallback: 'Untitled title'),
      posterUrl: _firstString(json, ['poster_url', 'poster', 'image_url']),
      year: _parseInt(json['year'] ?? json['release_year']),
      synopsis: _firstString(json, [
        'synopsis',
        'overview',
        'description',
        'summary',
      ]),
      genres: _stringList(json['genres']),
      themes: _stringList(json['themes']),
      metadataLabels: _parseMetadataLabels(
        json['metadata'] ?? json['metadata_labels'],
      ),
      relatedTitles: (json['related_titles'] as List<dynamic>? ?? const [])
          .map(
            (item) => TitleRelatedTitle.fromJson(item as Map<String, dynamic>),
          )
          .toList(),
      recommendationContext: _parseRecommendationContext(
        json['recommendation_context'] ?? json['discover_context'],
      ),
    );
  }

  List<String> get displayMetadata {
    final values = <String>[
      if (year != null) year.toString(),
      if (titleType.isNotEmpty) _formatLabel(titleType),
      ...metadataLabels,
    ];
    return values.where((value) => value.isNotEmpty).toList();
  }
}

class TitleRelatedTitle {
  const TitleRelatedTitle({
    required this.titleId,
    required this.title,
    required this.titleType,
    required this.reason,
    this.posterUrl,
    this.year,
  });

  final String titleId;
  final String title;
  final String titleType;
  final String reason;
  final String? posterUrl;
  final int? year;

  factory TitleRelatedTitle.fromJson(Map<String, dynamic> json) {
    return TitleRelatedTitle(
      titleId: _firstString(json, ['title_id', 'unified_title_id', 'id']),
      title: _firstString(json, [
        'canonical_name',
        'title',
        'name',
      ], fallback: 'Related title'),
      titleType: _firstString(json, ['title_type', 'type']),
      reason: _firstString(json, ['reason', 'rationale', 'why']),
      posterUrl: _firstString(json, ['poster_url', 'poster', 'image_url']),
      year: _parseInt(json['year'] ?? json['release_year']),
    );
  }
}

class TitleRecommendationContext {
  const TitleRecommendationContext({
    required this.rationale,
    required this.matchedSignals,
    required this.sectionNarration,
  });

  final String rationale;
  final List<String> matchedSignals;
  final String sectionNarration;

  factory TitleRecommendationContext.fromJson(Map<String, dynamic> json) {
    return TitleRecommendationContext(
      rationale: _firstString(json, ['rationale', 'short_rationale', 'reason']),
      matchedSignals: _stringList(json['matched_signals']),
      sectionNarration: _firstString(json, ['section_narration', 'narration']),
    );
  }
}

String _firstString(
  Map<String, dynamic> json,
  List<String> keys, {
  String fallback = '',
}) {
  for (final key in keys) {
    final value = json[key];
    if (value is String && value.isNotEmpty) return value;
  }
  return fallback;
}

int? _parseInt(Object? value) {
  if (value is num) return value.toInt();
  if (value is String) return int.tryParse(value);
  return null;
}

List<String> _stringList(Object? value) {
  if (value is! List) return const [];
  return value
      .whereType<Object>()
      .map((item) => item.toString())
      .where((item) => item.isNotEmpty)
      .toList();
}

List<String> _parseMetadataLabels(Object? value) {
  if (value is List) {
    return value
        .whereType<Object>()
        .map((item) => item.toString())
        .where((item) => item.isNotEmpty)
        .toList();
  }

  if (value is Map<String, dynamic>) {
    return value.entries
        .where((entry) => entry.value != null)
        .map((entry) {
          final renderedValue = entry.value is List
              ? (entry.value as List)
                    .whereType<Object>()
                    .map((item) => item.toString())
                    .join(', ')
              : entry.value.toString();
          return '${_formatLabel(entry.key)}: $renderedValue';
        })
        .where((item) => item.trim().isNotEmpty)
        .toList();
  }

  return const [];
}

TitleRecommendationContext? _parseRecommendationContext(Object? value) {
  if (value is Map<String, dynamic>) {
    return TitleRecommendationContext.fromJson(value);
  }
  return null;
}

String _formatLabel(String raw) {
  return raw
      .split('_')
      .where((part) => part.isNotEmpty)
      .map((part) => '${part[0].toUpperCase()}${part.substring(1)}')
      .join(' ');
}
