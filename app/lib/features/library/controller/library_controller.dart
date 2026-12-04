import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../core/cache/keep_alive.dart';
import '../../discovery/data/discovery_repository.dart';
import '../../instance/controller/instance_controller.dart';
import '../../instance/data/instance_api.dart';
import '../../next_up/data/next_up_repository.dart';
import '../data/library_repository.dart';

typedef LibraryState = ({
  LibrarySnapshot? snapshot,
  bool loading,
  InstanceFailure? failure,
  bool rateLimited,
  bool retryBlocked,
});

final libraryProvider = NotifierProvider.autoDispose
    .family<LibraryController, LibraryState, Object>(LibraryController.new);

class LibraryController
    extends AutoDisposeFamilyNotifier<LibraryState, Object> {
  late Object _session;
  Object? _generation;
  Timer? _retryTimer;
  bool _automaticRefreshPending = false;
  bool _initialAutomaticRefreshAttempted = false;

  @override
  LibraryState build(Object session) {
    keepAliveWhileIdle(ref, const Duration(minutes: 10));
    _session = session;
    final generation = _generation = Object();
    ref.onDispose(() {
      _generation = null;
      _retryTimer?.cancel();
    });
    unawaited(
      Future<void>.microtask(() async {
        if (_generation == generation) await load();
      }),
    );
    return (
      snapshot: null,
      loading: false,
      failure: null,
      rateLimited: false,
      retryBlocked: false,
    );
  }

  Future<void> checkAutomaticRefresh() async {
    final snapshot = state.snapshot;
    final dueAt = snapshot?.autoRefreshAt;
    final initialImportDue = snapshot != null &&
        snapshot.lastSuccessAt == null &&
        snapshot.lastAttemptAt == null &&
        dueAt == null;
    if (_generation == null ||
        _automaticRefreshPending ||
        state.loading ||
        state.retryBlocked ||
        snapshot == null ||
        (initialImportDue
            ? _initialAutomaticRefreshAttempted
            : dueAt == null || dueAt.isAfter(DateTime.now()))) {
      return;
    }
    if (initialImportDue) _initialAutomaticRefreshAttempted = true;
    _automaticRefreshPending = true;
    try {
      await load(refresh: true, automatic: true);
    } finally {
      _automaticRefreshPending = false;
    }
  }

  Future<void> load({bool refresh = false, bool automatic = false}) async {
    final generation = _generation;
    if (generation == null ||
        state.loading ||
        (refresh && state.retryBlocked)) {
      return;
    }
    final previous = state;
    state = (
      snapshot: previous.snapshot,
      loading: true,
      failure: null,
      rateLimited: previous.rateLimited,
      retryBlocked: previous.retryBlocked,
    );
    try {
      final result = await ref
          .read(instanceControllerProvider.notifier)
          .withVerifiedSession(
            _session,
            (api, token) => fetchLibrary(
              api,
              token,
              refresh: refresh,
              automatic: automatic,
            ),
          );
      if (_generation != generation) return;
      final retry = result.snapshot.retryAt?.difference(DateTime.now());
      final retryBlocked = retry != null && retry > Duration.zero;
      state = (
        snapshot: result.snapshot,
        loading: false,
        failure: result.failure,
        rateLimited: result.rateLimited || retryBlocked,
        retryBlocked: retryBlocked,
      );
      if (refresh) {
        ref.invalidate(nextUpProvider);
        ref.invalidate(recommendationsProvider(_session));
      }
      _retryTimer?.cancel();
      if (retryBlocked) {
        _retryTimer = Timer(retry, () {
          state = (
            snapshot: state.snapshot,
            loading: state.loading,
            failure: state.failure,
            rateLimited: state.rateLimited,
            retryBlocked: false,
          );
        });
      }
    } on InstanceFailure catch (failure) {
      if (_generation != generation) return;
      state = (
        snapshot: failure == InstanceFailure.reauthenticate
            ? null
            : state.snapshot,
        loading: false,
        failure: failure,
        rateLimited: state.rateLimited,
        retryBlocked: state.retryBlocked,
      );
    }
  }
}
