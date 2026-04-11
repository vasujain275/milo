import 'package:dio/dio.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../app/providers.dart';
import '../data/discover_api.dart';
import '../data/discover_models.dart';
import '../data/discover_repository.dart';

final discoverApiProvider = Provider<DiscoverApi>((ref) {
  return DiscoverApi(ref.watch(apiClientProvider));
});

final discoverRepositoryProvider = Provider<DiscoverRepository>((ref) {
  return DiscoverRepository(ref.watch(discoverApiProvider));
});

final discoverControllerProvider =
    StateNotifierProvider<DiscoverController, DiscoverState>((ref) {
      return DiscoverController(ref.watch(discoverRepositoryProvider));
    });

class DiscoverState {
  const DiscoverState({
    this.feed = const AsyncLoading<DiscoverFeed>(),
    this.activeAction,
  });

  final AsyncValue<DiscoverFeed> feed;
  final DiscoverActionSubmission? activeAction;

  DiscoverState copyWith({
    AsyncValue<DiscoverFeed>? feed,
    DiscoverActionSubmission? activeAction,
    bool clearActiveAction = false,
  }) {
    return DiscoverState(
      feed: feed ?? this.feed,
      activeAction: clearActiveAction
          ? null
          : activeAction ?? this.activeAction,
    );
  }
}

class DiscoverActionSubmission {
  const DiscoverActionSubmission({
    required this.actionType,
    required this.unifiedTitleId,
  });

  final String actionType;
  final String unifiedTitleId;

  bool matches({required String actionType, required String unifiedTitleId}) {
    return this.actionType == actionType &&
        this.unifiedTitleId == unifiedTitleId;
  }
}

class DiscoverActionResult {
  const DiscoverActionResult._({
    required this.isSuccess,
    this.message,
    this.response,
  });

  const DiscoverActionResult.success({
    required String message,
    required DiscoverActionResponse response,
  }) : this._(isSuccess: true, message: message, response: response);

  const DiscoverActionResult.failure(String message)
    : this._(isSuccess: false, message: message);

  final bool isSuccess;
  final String? message;
  final DiscoverActionResponse? response;
}

class DiscoverController extends StateNotifier<DiscoverState> {
  DiscoverController(this._repository) : super(const DiscoverState()) {
    retry();
  }

  final DiscoverRepository _repository;

  Future<void> refresh() async {
    state = state.copyWith(
      feed: const AsyncLoading<DiscoverFeed>().copyWithPrevious(state.feed),
    );
    state = state.copyWith(
      feed: await AsyncValue.guard(_repository.refreshFeed),
    );
  }

  Future<void> retry() async {
    state = state.copyWith(feed: const AsyncLoading<DiscoverFeed>());
    state = state.copyWith(feed: await AsyncValue.guard(_repository.getFeed));
  }

  Future<DiscoverActionResult> submitAction({
    required String actionType,
    required String unifiedTitleId,
    required String feedId,
    required String sectionId,
  }) async {
    if (state.activeAction != null) {
      return const DiscoverActionResult.failure(
        'Another action is already in progress.',
      );
    }

    state = state.copyWith(
      activeAction: DiscoverActionSubmission(
        actionType: actionType,
        unifiedTitleId: unifiedTitleId,
      ),
    );

    try {
      final response = await _repository.postAction(
        DiscoverActionRequest(
          actionType: actionType,
          unifiedTitleId: unifiedTitleId,
          feedId: feedId,
          sectionId: sectionId,
        ),
      );

      final currentFeed = state.feed.valueOrNull;
      if (currentFeed != null &&
          (actionType == DiscoverActionTypes.hide ||
              actionType == DiscoverActionTypes.blockTitle)) {
        state = state.copyWith(
          feed: AsyncData(currentFeed.removeTitle(unifiedTitleId)),
          clearActiveAction: true,
        );
      } else {
        state = state.copyWith(clearActiveAction: true);
      }

      return DiscoverActionResult.success(
        message: _successMessage(actionType),
        response: response,
      );
    } catch (error) {
      state = state.copyWith(clearActiveAction: true);
      return DiscoverActionResult.failure(_errorMessage(error));
    }
  }

  String _successMessage(String actionType) {
    switch (actionType) {
      case DiscoverActionTypes.addToWatchlist:
        return 'Added to watchlist.';
      case DiscoverActionTypes.markWatched:
        return 'Marked as watched.';
      case DiscoverActionTypes.hide:
        return 'Hidden from Discover.';
      case DiscoverActionTypes.blockTitle:
        return 'Title blocked from Discover.';
      case DiscoverActionTypes.moreLikeThis:
        return 'We will show more like this.';
      case DiscoverActionTypes.lessLikeThis:
        return 'We will show less like this.';
      default:
        return 'Action saved.';
    }
  }

  String _errorMessage(Object error) {
    if (error is DioException) {
      final data = error.response?.data;
      if (data is Map<String, dynamic>) {
        final message = data['error'] ?? data['message'];
        if (message is String && message.isNotEmpty) {
          return message;
        }
      }
    }
    return 'Could not save action. Please try again.';
  }
}
