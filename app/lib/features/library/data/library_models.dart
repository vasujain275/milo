class WatchHistoryItemDto {
  WatchHistoryItemDto({
    required this.id,
    required this.titleId,
    required this.titleName,
    required this.titleType,
    this.posterUrl,
    required this.status,
    required this.progress,
    this.totalEpisodes,
    this.rating,
    required this.source,
    this.lastWatchedAt,
    required this.createdAt,
    required this.updatedAt,
  });

  factory WatchHistoryItemDto.fromJson(Map<String, dynamic> json) =>
      WatchHistoryItemDto(
        id: json['id'] as String,
        titleId: json['title_id'] as String,
        titleName: json['title_name'] as String,
        titleType: json['title_type'] as String,
        posterUrl: json['poster_url'] as String?,
        status: json['status'] as String,
        progress: json['progress'] as num,
        totalEpisodes: json['total_episodes'] as int?,
        rating: json['rating'] as num?,
        source: json['source'] as String,
        lastWatchedAt: json['last_watched_at'] == null
            ? null
            : DateTime.parse(json['last_watched_at'] as String),
        createdAt: DateTime.parse(json['created_at'] as String),
        updatedAt: DateTime.parse(json['updated_at'] as String),
      );

  Map<String, dynamic> toJson() => {
    'id': id,
    'title_id': titleId,
    'title_name': titleName,
    'title_type': titleType,
    if (posterUrl != null) 'poster_url': posterUrl,
    'status': status,
    'progress': progress,
    if (totalEpisodes != null) 'total_episodes': totalEpisodes,
    if (rating != null) 'rating': rating,
    'source': source,
    if (lastWatchedAt != null)
      'last_watched_at': lastWatchedAt!.toIso8601String(),
    'created_at': createdAt.toIso8601String(),
    'updated_at': updatedAt.toIso8601String(),
  };

  final String id;
  final String titleId;
  final String titleName;
  final String titleType;
  final String? posterUrl;
  final String status;
  final num progress;
  final int? totalEpisodes;
  final num? rating;
  final String source;
  final DateTime? lastWatchedAt;
  final DateTime createdAt;
  final DateTime updatedAt;
}

class WatchlistItemDto {
  WatchlistItemDto({
    required this.id,
    required this.unifiedTitleId,
    required this.titleName,
    required this.titleType,
    this.posterUrl,
    required this.priority,
    this.notes,
    required this.source,
    required this.addedAt,
    required this.createdAt,
    required this.updatedAt,
  });

  factory WatchlistItemDto.fromJson(Map<String, dynamic> json) =>
      WatchlistItemDto(
        id: json['id'] as String,
        unifiedTitleId: json['unified_title_id'] as String,
        titleName: json['title_name'] as String,
        titleType: json['title_type'] as String,
        posterUrl: json['poster_url'] as String?,
        priority: json['priority'] as num,
        notes: json['notes'] as String?,
        source: json['source'] as String,
        addedAt: DateTime.parse(json['added_at'] as String),
        createdAt: DateTime.parse(json['created_at'] as String),
        updatedAt: DateTime.parse(json['updated_at'] as String),
      );

  Map<String, dynamic> toJson() => {
    'id': id,
    'unified_title_id': unifiedTitleId,
    'title_name': titleName,
    'title_type': titleType,
    if (posterUrl != null) 'poster_url': posterUrl,
    'priority': priority,
    if (notes != null) 'notes': notes,
    'source': source,
    'added_at': addedAt.toIso8601String(),
    'created_at': createdAt.toIso8601String(),
    'updated_at': updatedAt.toIso8601String(),
  };

  final String id;
  final String unifiedTitleId;
  final String titleName;
  final String titleType;
  final String? posterUrl;
  final num priority;
  final String? notes;
  final String source;
  final DateTime addedAt;
  final DateTime createdAt;
  final DateTime updatedAt;
}

class LibrarySnapshot {
  const LibrarySnapshot({
    required this.items,
    this.watchlistItems = const [],
    required this.isStale,
  });

  final List<LibraryItem> items;
  final List<LibraryWatchlistItem> watchlistItems;
  List<LibraryItem> get historyItems => items;
  final bool isStale;
}

class LibraryWatchlistItem {
  const LibraryWatchlistItem({
    required this.id,
    required this.unifiedTitleId,
    required this.titleName,
    required this.titleType,
    this.posterUrl,
    required this.priority,
    this.notes,
    required this.source,
    required this.addedAt,
    required this.createdAt,
    required this.updatedAt,
  });

  final String id;
  final String unifiedTitleId;
  final String titleName;
  final String titleType;
  final String? posterUrl;
  final num priority;
  final String? notes;
  final String source;
  final DateTime addedAt;
  final DateTime createdAt;
  final DateTime updatedAt;
}

enum LibraryContentDomain { all, anime, western }

enum LibraryStatusFilter {
  all,
  inProgress,
  completed,
  planned,
  paused,
  dropped,
}

class LibraryItem {
  const LibraryItem({
    required this.id,
    required this.titleName,
    required this.posterUrl,
    required this.statusLabel,
    required this.status,
    required this.progressLabel,
    required this.progress,
    required this.totalEpisodes,
    required this.ratingOutOfFive,
    required this.domain,
    required this.lastWatchedAt,
  });

  final String id;
  final String titleName;
  final String? posterUrl;
  final String statusLabel;
  final LibraryStatusFilter status;
  final String progressLabel;
  final int progress;
  final int? totalEpisodes;
  final double? ratingOutOfFive;
  final LibraryContentDomain domain;
  final DateTime? lastWatchedAt;
}
