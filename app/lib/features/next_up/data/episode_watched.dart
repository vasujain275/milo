import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../instance/controller/instance_controller.dart';
import '../../instance/data/instance_api.dart';
import '../../library/controller/library_controller.dart';
import 'next_up_repository.dart';

enum WatchAction { submit, verify, retry }

enum WatchState {
  accepted,
  alreadyWatched,
  rejected,
  temporarilyUnavailable,
  uncertain,
  operationNotFound,
}

typedef WatchOutcome = ({
  WatchState state,
  bool canVerify,
  bool canRetry,
  DateTime? retryAt,
});

// A missing key is untouched; a null outcome is a request in flight.
final episodeWatchedProvider =
    NotifierProvider<EpisodeWatched, Map<NextUpTarget, WatchOutcome?>>(
      EpisodeWatched.new,
    );

class EpisodeWatched extends Notifier<Map<NextUpTarget, WatchOutcome?>> {
  bool _disposed = false;

  @override
  Map<NextUpTarget, WatchOutcome?> build() {
    ref.onDispose(() => _disposed = true);
    ref.listen(
      instanceControllerProvider.select((state) => state.verifiedSession),
      (_, _) => state = {},
    );
    return {};
  }

  Future<void> perform(
    Object session,
    NextUpTarget target,
    WatchAction action,
  ) async {
    final instance = ref.read(instanceControllerProvider);
    if (instance.verifiedSession != session ||
        instance.phase != InstancePhase.signedIn) {
      return;
    }
    final previous = state[target];
    if (previous?.retryAt?.isAfter(DateTime.now()) == true) return;
    final allowed = switch (action) {
      WatchAction.submit =>
        !state.containsKey(target) ||
            previous?.state == WatchState.operationNotFound,
      WatchAction.verify => previous?.canVerify == true,
      WatchAction.retry => previous?.canRetry == true,
    };
    if (!allowed) return;

    state = {...state, target: null};
    WatchOutcome outcome;
    try {
      outcome = await ref
          .read(instanceControllerProvider.notifier)
          .withVerifiedSession(session, (api, token) async {
            final data = await api.requestEpisodeWatched(
              token,
              data: {
                'type': target.series.type.name,
                'id': target.series.id,
                'numbering': target.numbering.name,
                'season': target.season,
                'number': target.number,
                'action': action.name,
              },
            );
            return _parseOutcome(data, action);
          });
    } on InstanceFailure {
      // An unreadable response can hide a completed write. Only checking is safe.
      outcome = (
        state: WatchState.uncertain,
        canVerify: true,
        canRetry: false,
        retryAt: null,
      );
    }
    if (_disposed ||
        ref.read(instanceControllerProvider).verifiedSession != session) {
      return;
    }
    state = {...state, target: outcome};
    if (outcome.state == WatchState.alreadyWatched) {
      try {
        await ref
            .read(instanceControllerProvider.notifier)
            .withVerifiedSession(
              session,
              (api, token) => api.requestLibrary(token, refresh: true),
            );
      } on InstanceFailure {
        // The verified watched outcome stands even if sync fails.
      }
      if (!_disposed &&
          ref.read(instanceControllerProvider).verifiedSession == session) {
        ref.invalidate(libraryProvider(session));
        ref.invalidate(nextUpProvider);
      }
    }
  }
}

WatchOutcome _parseOutcome(Map<String, Object?>? data, WatchAction action) {
  if (data == null && action == WatchAction.verify) {
    return (
      state: WatchState.operationNotFound,
      canVerify: false,
      canRetry: false,
      retryAt: null,
    );
  }
  if (data case {
    'state': final String state,
    'can_verify': final bool canVerify,
    'can_retry': final bool canRetry,
    'retry_at': final String? deadline,
  }) {
    final parsedState = switch (state) {
      'accepted' => WatchState.accepted,
      'already_watched' => WatchState.alreadyWatched,
      'rejected' => WatchState.rejected,
      'temporarily_unavailable' => WatchState.temporarilyUnavailable,
      'uncertain' => WatchState.uncertain,
      _ => throw InstanceFailure.unexpectedResponse,
    };
    final retryAt = deadline == null ? null : DateTime.tryParse(deadline);
    if (deadline != null && retryAt == null) {
      throw InstanceFailure.unexpectedResponse;
    }
    final recoverable =
        parsedState == WatchState.temporarilyUnavailable ||
        parsedState == WatchState.uncertain;
    return (
      state: parsedState,
      canVerify:
          (recoverable || parsedState == WatchState.accepted) && canVerify,
      canRetry: recoverable && canRetry,
      retryAt: retryAt,
    );
  }
  throw InstanceFailure.unexpectedResponse;
}
