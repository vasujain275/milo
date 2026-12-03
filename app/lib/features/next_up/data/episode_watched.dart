import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../discovery/data/discovery_repository.dart';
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
  final _running = <NextUpTarget, Future<bool>>{};

  @override
  Map<NextUpTarget, WatchOutcome?> build() {
    ref.onDispose(() => _disposed = true);
    ref.listen(
      instanceControllerProvider.select((state) => state.verifiedSession),
      (_, _) {
        _running.clear();
        state = {};
      },
    );
    return {};
  }

  Future<bool> perform(
    Object session,
    NextUpTarget target,
    WatchAction action, {
    String? confirmationId,
  }) async {
    assert(confirmationId == null || action == WatchAction.submit);
    if (confirmationId != null) {
      var running = _running[target];
      while (running != null) {
        await running;
        if (_disposed ||
            ref.read(instanceControllerProvider).verifiedSession != session) {
          return true;
        }
        running = _running[target];
      }
    }
    final instance = ref.read(instanceControllerProvider);
    if (instance.verifiedSession != session ||
        instance.phase != InstancePhase.signedIn) {
      return true;
    }
    final previous = state[target];
    final allowed =
        confirmationId != null ||
        switch (action) {
          WatchAction.submit =>
            !state.containsKey(target) ||
                previous?.state == WatchState.operationNotFound,
          WatchAction.verify => previous?.canVerify == true,
          WatchAction.retry => previous?.canRetry == true,
        };
    if (!allowed ||
        (confirmationId == null &&
            (_running.containsKey(target) ||
                previous?.retryAt?.isAfter(DateTime.now()) == true))) {
      return true;
    }

    final running = _send(session, target, action, confirmationId, previous);
    _running[target] = running;
    try {
      return await running;
    } finally {
      if (_running[target] == running) _running.remove(target);
    }
  }

  Future<bool> _send(
    Object session,
    NextUpTarget target,
    WatchAction action,
    String? confirmationId,
    WatchOutcome? previous,
  ) async {
    state = {...state, target: null};
    WatchOutcome? outcome;
    try {
      outcome = await ref
          .read(instanceControllerProvider.notifier)
          .withVerifiedSession(session, (api, token) async {
            final data = confirmationId == null
                ? await api.requestEpisodeWatched(
                    token,
                    data: {
                      ...episodeCoordinates(target),
                      'action': action.name,
                    },
                  )
                : await api.confirmCommand(token, confirmationId);
            if (confirmationId != null && data?['state'] == 'stale') {
              return null;
            }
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
      return true;
    }
    if (outcome == null) {
      state = previous == null
          ? ({...state}..remove(target))
          : {...state, target: previous};
      return false;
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
        ref.invalidate(recommendationsProvider(session));
      }
    }
    return true;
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
