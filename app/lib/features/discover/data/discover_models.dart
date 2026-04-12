class DiscoverFeed {
  const DiscoverFeed({
    required this.feedId,
    required this.feedVersion,
    required this.generatedAt,
    required this.expiresAt,
    required this.isStale,
    required this.sections,
  });

  final String feedId;
  final String feedVersion;
  final DateTime? generatedAt;
  final DateTime? expiresAt;
  final bool isStale;
  final List<DiscoverSection> sections;

  DiscoverFeed copyWith({
    String? feedId,
    String? feedVersion,
    DateTime? generatedAt,
    DateTime? expiresAt,
    bool? isStale,
    List<DiscoverSection>? sections,
  }) {
    return DiscoverFeed(
      feedId: feedId ?? this.feedId,
      feedVersion: feedVersion ?? this.feedVersion,
      generatedAt: generatedAt ?? this.generatedAt,
      expiresAt: expiresAt ?? this.expiresAt,
      isStale: isStale ?? this.isStale,
      sections: sections ?? this.sections,
    );
  }

  DiscoverFeed removeTitle(String unifiedTitleId) {
    return copyWith(
      sections: sections
          .map((section) => section.removeTitle(unifiedTitleId))
          .where((section) => section.cards.isNotEmpty)
          .toList(),
    );
  }

  factory DiscoverFeed.fromJson(Map<String, dynamic> json) {
    return DiscoverFeed(
      feedId: json['feed_id'] as String? ?? '',
      feedVersion: json['feed_version'] as String? ?? '',
      generatedAt: _parseDateTime(json['generated_at']),
      expiresAt: _parseDateTime(json['expires_at']),
      isStale: json['is_stale'] as bool? ?? false,
      sections: (json['sections'] as List<dynamic>? ?? const [])
          .map((item) => DiscoverSection.fromJson(item as Map<String, dynamic>))
          .toList(),
    );
  }
}

class DiscoverSection {
  const DiscoverSection({
    required this.sectionId,
    required this.sectionType,
    required this.title,
    required this.narration,
    required this.cards,
  });

  final String sectionId;
  final String sectionType;
  final String title;
  final String narration;
  final List<DiscoverCard> cards;

  DiscoverSection copyWith({
    String? sectionId,
    String? sectionType,
    String? title,
    String? narration,
    List<DiscoverCard>? cards,
  }) {
    return DiscoverSection(
      sectionId: sectionId ?? this.sectionId,
      sectionType: sectionType ?? this.sectionType,
      title: title ?? this.title,
      narration: narration ?? this.narration,
      cards: cards ?? this.cards,
    );
  }

  DiscoverSection removeTitle(String unifiedTitleId) {
    return copyWith(
      cards: cards
          .where((card) => card.unifiedTitleId != unifiedTitleId)
          .toList(),
    );
  }

  factory DiscoverSection.fromJson(Map<String, dynamic> json) {
    return DiscoverSection(
      sectionId: json['section_id'] as String? ?? '',
      sectionType: json['section_type'] as String? ?? '',
      title: json['title'] as String? ?? '',
      narration: json['narration'] as String? ?? '',
      cards: (json['cards'] as List<dynamic>? ?? const [])
          .map((item) => DiscoverCard.fromJson(item as Map<String, dynamic>))
          .toList(),
    );
  }
}

class DiscoverCard {
  const DiscoverCard({
    required this.unifiedTitleId,
    required this.titleType,
    required this.canonicalName,
    required this.posterUrl,
    required this.year,
    required this.shortRationale,
    required this.matchedSignals,
    required this.availableActions,
    this.recommendationContext,
  });

  final String unifiedTitleId;
  final String titleType;
  final String canonicalName;
  final String? posterUrl;
  final int? year;
  final String shortRationale;
  final List<String> matchedSignals;
  final List<String> availableActions;
  final DiscoverRecommendationContext? recommendationContext;

  factory DiscoverCard.fromJson(Map<String, dynamic> json) {
    return DiscoverCard(
      unifiedTitleId: json['unified_title_id'] as String? ?? '',
      titleType: json['title_type'] as String? ?? '',
      canonicalName: json['canonical_name'] as String? ?? '',
      posterUrl: json['poster_url'] as String?,
      year: (json['year'] as num?)?.toInt(),
      shortRationale: json['short_rationale'] as String? ?? '',
      matchedSignals: (json['matched_signals'] as List<dynamic>? ?? const [])
          .map((item) => item.toString())
          .toList(),
      availableActions:
          (json['available_actions'] as List<dynamic>? ?? const [])
              .map((item) => item.toString())
              .toList(),
      recommendationContext: _parseDiscoverRecommendationContext(json),
    );
  }
}

class DiscoverRecommendationContext {
  const DiscoverRecommendationContext({
    required this.rationale,
    required this.matchedSignals,
    required this.sectionNarration,
  });

  final String rationale;
  final List<String> matchedSignals;
  final String sectionNarration;
}

DiscoverRecommendationContext? _parseDiscoverRecommendationContext(
  Map<String, dynamic> json,
) {
  final rationale =
      json['rationale'] as String? ?? json['short_rationale'] as String? ?? '';
  final matchedSignals = (json['matched_signals'] as List<dynamic>? ?? const [])
      .map((item) => item.toString())
      .toList();
  final sectionNarration =
      json['section_narration'] as String? ??
      json['narration'] as String? ??
      '';

  if (rationale.isEmpty && matchedSignals.isEmpty && sectionNarration.isEmpty) {
    return null;
  }

  return DiscoverRecommendationContext(
    rationale: rationale,
    matchedSignals: matchedSignals,
    sectionNarration: sectionNarration,
  );
}

class DiscoverActionRequest {
  const DiscoverActionRequest({
    required this.actionType,
    required this.unifiedTitleId,
    required this.feedId,
    required this.sectionId,
  });

  final String actionType;
  final String unifiedTitleId;
  final String feedId;
  final String sectionId;

  Map<String, dynamic> toJson() {
    return {
      'action_type': actionType,
      'unified_title_id': unifiedTitleId,
      'feed_id': feedId,
      'section_id': sectionId,
    };
  }
}

class DiscoverActionResponse {
  const DiscoverActionResponse({
    required this.actionId,
    required this.actionType,
    required this.unifiedTitleId,
    required this.feedId,
    required this.sectionId,
    required this.createdAt,
    required this.persisted,
    this.expiresAt,
  });

  final String actionId;
  final String actionType;
  final String unifiedTitleId;
  final String feedId;
  final String sectionId;
  final DateTime createdAt;
  final bool persisted;
  final DateTime? expiresAt;

  factory DiscoverActionResponse.fromJson(Map<String, dynamic> json) {
    return DiscoverActionResponse(
      actionId: json['action_id'] as String? ?? '',
      actionType: json['action_type'] as String? ?? '',
      unifiedTitleId: json['unified_title_id'] as String? ?? '',
      feedId: json['feed_id'] as String? ?? '',
      sectionId: json['section_id'] as String? ?? '',
      createdAt:
          _parseDateTime(json['created_at']) ??
          DateTime.fromMillisecondsSinceEpoch(0),
      persisted: json['persisted'] as bool? ?? false,
      expiresAt: _parseDateTime(json['expires_at']),
    );
  }
}

class DiscoverActionTypes {
  static const addToWatchlist = 'add_to_watchlist';
  static const markWatched = 'mark_watched';
  static const hide = 'hide';
  static const blockTitle = 'block_title';
  static const moreLikeThis = 'more_like_this';
  static const lessLikeThis = 'less_like_this';
}

DateTime? _parseDateTime(Object? value) {
  if (value is! String || value.isEmpty) return null;
  return DateTime.tryParse(value);
}
