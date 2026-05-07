import 'dart:async';

import 'package:dio/dio.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../app/providers.dart';
import '../../../core/api/api_client.dart';
import '../../../core/cache/library_cache.dart';
import '../../titles/data/title_detail_providers.dart';
import '../../titles/data/title_detail_repository.dart';
import '../data/library_models.dart';
import '../data/watch_history_api.dart';

final watchHistoryApiProvider = Provider<WatchHistoryApi>((ref) {
  return WatchHistoryApi(ref.watch(apiClientProvider));
});

final libraryRepositoryProvider = Provider<LibraryRepository>((ref) {
  return LibraryRepository(ref.watch(watchHistoryApiProvider));
});

final libraryControllerProvider =
    StateNotifierProvider<LibraryController, LibraryState>((ref) {
      return LibraryController(
        ref.watch(libraryRepositoryProvider),
        ref.watch(titleDetailRepositoryProvider),
      );
    });

class LibraryState {
  const LibraryState({
    this.items = const [],
    this.watchlistItems = const [],
    this.isLoading = true,
    this.isStale = false,
    this.error,
    this.statusFilter = LibraryStatusFilter.all,
    this.domainFilter = LibraryContentDomain.all,
  });

  final List<LibraryItem> items;
  final List<LibraryWatchlistItem> watchlistItems;
  List<LibraryItem> get historyItems => items;
  final bool isLoading;
  final bool isStale;
  final String? error;
  final LibraryStatusFilter statusFilter;
  final LibraryContentDomain domainFilter;

  LibraryState copyWith({
    List<LibraryItem>? items,
    List<LibraryWatchlistItem>? watchlistItems,
    bool? isLoading,
    bool? isStale,
    String? error,
    bool clearError = false,
    LibraryStatusFilter? statusFilter,
    LibraryContentDomain? domainFilter,
  }) => LibraryState(
    items: items ?? this.items,
    watchlistItems: watchlistItems ?? this.watchlistItems,
    isLoading: isLoading ?? this.isLoading,
    isStale: isStale ?? this.isStale,
    error: clearError ? error : this.error,
    statusFilter: statusFilter ?? this.statusFilter,
    domainFilter: domainFilter ?? this.domainFilter,
  );
}

class LibraryController extends StateNotifier<LibraryState> {
  LibraryController(this._repository, this._titleDetailRepository)
    : super(const LibraryState()) {
    loadLibrary();
  }

  final LibraryRepository _repository;
  final TitleDetailRepository _titleDetailRepository;

  Future<void> loadLibrary() async {
    final isInitialLoad = state.items.isEmpty && state.watchlistItems.isEmpty;
    if (isInitialLoad) {
      state = state.copyWith(
        isLoading: true,
        isStale: false,
        clearError: true,
        error: null,
      );
    }

    try {
      final snapshot = await _repository.loadLibrary();
      state = state.copyWith(
        items: snapshot.items,
        watchlistItems: snapshot.watchlistItems,
        isLoading: false,
        isStale: snapshot.isStale,
        clearError: true,
        error: null,
      );
      unawaited(_prefetchVisibleTitleDetails(snapshot.items));
    } on DioException catch (error) {
      if (!error.isNetworkFailure || state.items.isEmpty) {
        state = state.copyWith(
          isLoading: false,
          isStale: false,
          clearError: true,
          error: error.toString(),
        );
        return;
      }

      state = state.copyWith(
        isLoading: false,
        isStale: true,
        clearError: true,
        error: null,
      );
    }
  }

  Future<void> removeWatchlistItem(String titleId) async {
    try {
      final deleted = await _repository.removeWatchlistItem(titleId);
      if (!deleted) return;

      state = state.copyWith(
        watchlistItems: state.watchlistItems
            .where((item) => item.unifiedTitleId != titleId)
            .toList(),
        clearError: true,
        error: null,
      );
    } on DioException catch (error) {
      state = state.copyWith(
        isLoading: false,
        clearError: true,
        error: error.toString(),
      );
    }
  }

  void setStatusFilter(LibraryStatusFilter filter) =>
      state = state.copyWith(statusFilter: filter);

  void setDomainFilter(LibraryContentDomain filter) =>
      state = state.copyWith(domainFilter: filter);

  List<LibraryItem> get filteredItems {
    return state.items.where((item) {
      final statusMatch =
          state.statusFilter == LibraryStatusFilter.all ||
          item.status == state.statusFilter;
      final domainMatch =
          state.domainFilter == LibraryContentDomain.all ||
          item.domain == state.domainFilter;
      return statusMatch && domainMatch;
    }).toList();
  }

  Future<void> _prefetchVisibleTitleDetails(List<LibraryItem> items) {
    final titleIds = <String>[];
    for (final item in items) {
      if (item.id.isEmpty || titleIds.contains(item.id)) {
        continue;
      }
      titleIds.add(item.id);
      if (titleIds.length >= 4) {
        break;
      }
    }

    return _titleDetailRepository.prefetchDetails(titleIds);
  }
}

class LibraryRepository {
  LibraryRepository(this._api, {LibraryCache? cache})
    : _cache = cache ?? LibraryCache();

  final WatchHistoryApi _api;
  final LibraryCache _cache;

  Future<LibrarySnapshot> loadLibrary() async {
    final history = await _loadHistory();
    final watchlistItems = await _loadWatchlist();
    return LibrarySnapshot(
      items: history.items,
      watchlistItems: watchlistItems,
      isStale: history.isStale,
    );
  }

  Future<bool> removeWatchlistItem(String titleId) async {
    return _api.deleteWatchlistItem(titleId);
  }

  Future<_LibraryHistoryLoadResult> _loadHistory() async {
    try {
      final dtos = await _api.fetchHistory();
      try {
        await _cache.writeHistory(dtos);
      } catch (_) {}
      return _LibraryHistoryLoadResult(
        items: dtos.map(_toLibraryItem).toList(),
        isStale: false,
      );
    } on DioException catch (error) {
      if (!error.isNetworkFailure) rethrow;

      final cachedHistory = await _cache.readHistory();
      if (cachedHistory != null) {
        return _LibraryHistoryLoadResult(
          items: cachedHistory.map(_toLibraryItem).toList(),
          isStale: true,
        );
      }

      rethrow;
    }
  }

  Future<List<LibraryWatchlistItem>> _loadWatchlist() async {
    try {
      final dtos = await _api.fetchWatchlist();
      return dtos.map(_toWatchlistItem).toList();
    } on DioException catch (error) {
      if (!error.isNetworkFailure) return const [];
      return const [];
    }
  }

  LibraryItem _toLibraryItem(WatchHistoryItemDto dto) {
    final status = _mapStatus(dto.status);
    return LibraryItem(
      id: dto.titleId,
      titleName: dto.titleName,
      posterUrl: dto.posterUrl,
      statusLabel: _statusLabel(dto.status),
      status: status,
      progressLabel: dto.totalEpisodes == null
          ? '${dto.progress.toInt()} watched'
          : '${dto.progress.toInt()}/${dto.totalEpisodes} episodes',
      progress: dto.progress.toInt(),
      totalEpisodes: dto.totalEpisodes,
      ratingOutOfFive: _normalizeRating(dto.rating),
      domain: _mapDomain(dto.source, dto.titleType),
      lastWatchedAt: dto.lastWatchedAt,
    );
  }

  LibraryWatchlistItem _toWatchlistItem(WatchlistItemDto dto) {
    return LibraryWatchlistItem(
      id: dto.id,
      unifiedTitleId: dto.unifiedTitleId,
      titleName: dto.titleName,
      titleType: dto.titleType,
      posterUrl: dto.posterUrl,
      priority: dto.priority,
      notes: dto.notes,
      source: dto.source,
      addedAt: dto.addedAt,
      createdAt: dto.createdAt,
      updatedAt: dto.updatedAt,
    );
  }

  LibraryStatusFilter _mapStatus(String raw) {
    switch (raw.toLowerCase()) {
      case 'watching':
      case 'in_progress':
      case 'ongoing':
        return LibraryStatusFilter.inProgress;
      case 'completed':
      case 'watched':
        return LibraryStatusFilter.completed;
      case 'planned':
      case 'want_to_watch':
        return LibraryStatusFilter.planned;
      case 'paused':
      case 'on_hold':
        return LibraryStatusFilter.paused;
      case 'dropped':
        return LibraryStatusFilter.dropped;
      default:
        return LibraryStatusFilter.inProgress;
    }
  }

  String _statusLabel(String raw) {
    switch (_mapStatus(raw)) {
      case LibraryStatusFilter.inProgress:
        return 'Watching';
      case LibraryStatusFilter.completed:
        return 'Completed';
      case LibraryStatusFilter.planned:
        return 'Planned';
      case LibraryStatusFilter.paused:
        return 'Paused';
      case LibraryStatusFilter.dropped:
        return 'Dropped';
      case LibraryStatusFilter.all:
        return 'All';
    }
  }

  LibraryContentDomain _mapDomain(String source, String titleType) {
    final s = source.toLowerCase();
    final t = titleType.toLowerCase();
    if (s.contains('anilist') || t.contains('anime')) {
      return LibraryContentDomain.anime;
    }
    return LibraryContentDomain.western;
  }

  double? _normalizeRating(num? rating) {
    if (rating == null) return null;
    final value = rating.toDouble();
    if (value <= 5) return value;
    if (value <= 10) return value / 2;
    if (value <= 100) return value / 20;
    return (value / 20).clamp(0, 5).toDouble();
  }
}

class _LibraryHistoryLoadResult {
  const _LibraryHistoryLoadResult({required this.items, required this.isStale});

  final List<LibraryItem> items;
  final bool isStale;
}
