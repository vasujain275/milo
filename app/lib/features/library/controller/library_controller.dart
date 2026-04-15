import 'package:flutter_riverpod/flutter_riverpod.dart';
import '../../../app/providers.dart';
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
      return LibraryController(ref.watch(libraryRepositoryProvider));
    });

class LibraryState {
  const LibraryState({
    this.items = const [],
    this.isLoading = true,
    this.error,
    this.statusFilter = LibraryStatusFilter.all,
    this.domainFilter = LibraryContentDomain.all,
  });

  final List<LibraryItem> items;
  final bool isLoading;
  final String? error;
  final LibraryStatusFilter statusFilter;
  final LibraryContentDomain domainFilter;

  LibraryState copyWith({
    List<LibraryItem>? items,
    bool? isLoading,
    String? error,
    bool clearError = false,
    LibraryStatusFilter? statusFilter,
    LibraryContentDomain? domainFilter,
  }) => LibraryState(
    items: items ?? this.items,
    isLoading: isLoading ?? this.isLoading,
    error: clearError ? error : this.error,
    statusFilter: statusFilter ?? this.statusFilter,
    domainFilter: domainFilter ?? this.domainFilter,
  );
}

class LibraryController extends StateNotifier<LibraryState> {
  LibraryController(this._repository) : super(const LibraryState()) {
    loadLibrary();
  }

  final LibraryRepository _repository;

  Future<void> loadLibrary() async {
    state = state.copyWith(isLoading: true, clearError: true, error: null);
    try {
      final items = await _repository.loadLibrary();
      state = state.copyWith(items: items, isLoading: false);
    } catch (e) {
      state = state.copyWith(isLoading: false, error: e.toString());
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
}

class LibraryRepository {
  LibraryRepository(this._api);

  final WatchHistoryApi _api;

  Future<List<LibraryItem>> loadLibrary() async {
    final dtos = await _api.fetchHistory();
    return dtos.map(_toLibraryItem).toList();
  }

  LibraryItem _toLibraryItem(WatchHistoryItemDto dto) {
    final status = _mapStatus(dto.status);
    return LibraryItem(
      id: dto.id,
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
