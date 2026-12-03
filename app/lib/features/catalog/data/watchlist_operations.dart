import 'dart:math';

import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../discovery/data/discovery_repository.dart';
import '../../instance/controller/instance_controller.dart';
import '../../instance/data/instance_api.dart';
import '../../library/controller/library_controller.dart';
import '../../next_up/data/next_up_repository.dart';
import 'catalog_repository.dart';

enum WatchlistAction { submit, verify, retry }

enum WatchlistStatus { plantowatch, watching, completed, hold, dropped }

String watchlistStatusLabel(String status) => switch (status) {
  'plantowatch' => 'Plan to watch',
  'watching' => 'Watching',
  'completed' => 'Completed',
  'hold' => 'On hold',
  'dropped' => 'Dropped',
  _ => status,
};

Iterable<WatchlistStatus> watchlistStatuses(CatalogMedia type) =>
    type == CatalogMedia.movie
    ? const [
        WatchlistStatus.plantowatch,
        WatchlistStatus.completed,
        WatchlistStatus.dropped,
      ]
    : WatchlistStatus.values;

enum WatchlistState {
  accepted,
  alreadySet,
  rejected,
  retryable,
  unavailable,
  uncertain,
  operationNotFound,
}

typedef WatchlistOutcome = ({
  String operationId,
  WatchlistState state,
  String? status,
  bool canVerify,
  bool canRetry,
  DateTime? retryAt,
});

typedef WatchlistOperation = ({
  String id,
  CatalogTitle title,
  WatchlistStatus requested,
  WatchlistOutcome? outcome,
});

typedef CatalogDetailKey = ({Object session, CatalogKey title});
typedef CatalogDetails = ({
  CatalogTitle title,
  WatchlistOperation? pending,
  String? overview,
  List<String> genres,
  int? runtime,
  num? rating,
  int? episodes,
});

final catalogDetailsProvider = FutureProvider.autoDispose
    .family<CatalogDetails, CatalogDetailKey>(
      (
        ref,
        key,
      ) => ref.read(instanceControllerProvider.notifier).withVerifiedSession(
        key.session,
        (api, token) async {
          final data = readCatalogResponse(
            await api.requestTitle(token, key.title.type.name, key.title.id),
          );
          if (data is! Map<String, Object?>) {
            throw InstanceFailure.unexpectedResponse;
          }
          final title = parseCatalogTitle(data);
          if (title.key != key.title) throw InstanceFailure.unexpectedResponse;
          WatchlistOperation? pending;
          if (data case {
            'pending_operation': final Map<String, Object?> saved,
          }) {
            final requested = watchlistStatuses(title.key.type)
                .where((status) => status.name == saved['requested_status'])
                .firstOrNull;
            if (requested == null) throw InstanceFailure.unexpectedResponse;
            final outcome = _parseWatchlistOutcome(saved, requested: requested);
            pending = (
              id: outcome.operationId,
              title: title,
              requested: requested,
              outcome: outcome,
            );
          }
          final overview = data['overview'];
          final genres = data['genres'];
          final runtime = data['runtime'];
          final rating = data['rating'];
          final episodes = data['episodes'];
          return (
            title: title,
            pending: pending,
            overview: overview is String && overview.trim().isNotEmpty
                ? overview.trim()
                : null,
            genres: genres is List<Object?>
                ? genres
                      .whereType<String>()
                      .map((genre) => genre.trim())
                      .where((genre) => genre.isNotEmpty)
                      .toList(growable: false)
                : const <String>[],
            runtime: runtime is int && runtime > 0 ? runtime : null,
            rating: rating is num && rating >= 0 && rating <= 10
                ? rating
                : null,
            episodes: episodes is int && episodes > 0 ? episodes : null,
          );
        },
      ),
    );

final watchlistOperationsProvider =
    NotifierProvider<WatchlistOperations, Map<CatalogKey, WatchlistOperation>>(
      WatchlistOperations.new,
    );

class WatchlistOperations
    extends Notifier<Map<CatalogKey, WatchlistOperation>> {
  bool _disposed = false;

  @override
  Map<CatalogKey, WatchlistOperation> build() {
    ref.onDispose(() => _disposed = true);
    ref.listen(
      instanceControllerProvider.select((state) => state.verifiedSession),
      (_, _) => state = {},
    );
    return {};
  }

  bool _current(Object session) {
    if (_disposed) return false;
    final instance = ref.read(instanceControllerProvider);
    return instance.verifiedSession == session &&
        instance.phase == InstancePhase.signedIn;
  }

  Future<void> submit(
    Object session,
    CatalogTitle title,
    WatchlistStatus requested,
  ) async {
    if (!_current(session) ||
        state.containsKey(title.key) ||
        title.status == requested.name ||
        !watchlistStatuses(title.key.type).contains(requested)) {
      return;
    }
    await _send(session, (
      id: _operationId(),
      title: title,
      requested: requested,
      outcome: null,
    ), WatchlistAction.submit);
  }

  Future<void> recover(
    Object session,
    CatalogKey key,
    WatchlistAction action,
  ) async {
    if (!_current(session)) return;
    final operation =
        state[key] ??
        ref
            .read(catalogDetailsProvider((session: session, title: key)))
            .valueOrNull
            ?.pending;
    final result = operation?.outcome;
    if (operation == null ||
        result == null ||
        result.retryAt?.isAfter(DateTime.now()) == true) {
      return;
    }
    if (!(switch (action) {
      WatchlistAction.verify => result.canVerify,
      WatchlistAction.retry => result.canRetry,
      WatchlistAction.submit => false,
    })) {
      return;
    }
    await _send(session, operation, action);
  }

  void dismiss(Object session, CatalogKey key) {
    if (!_current(session)) return;
    final result = state[key]?.outcome;
    if (result == null || result.canVerify || result.canRetry) return;
    state = {...state}..remove(key);
    ref.invalidate(catalogDetailsProvider((session: session, title: key)));
  }

  Future<void> _send(
    Object session,
    WatchlistOperation operation,
    WatchlistAction action,
  ) async {
    final key = operation.title.key;
    state = {
      ...state,
      key: (
        id: operation.id,
        title: operation.title,
        requested: operation.requested,
        outcome: null,
      ),
    };
    WatchlistOutcome outcome;
    try {
      outcome = await ref
          .read(instanceControllerProvider.notifier)
          .withVerifiedSession(session, (api, token) async {
            final response = await api.requestWatchlistOperation(token, {
              'operation_id': operation.id,
              'action': action.name,
              'type': key.type.name,
              'id': key.id,
              'status': operation.requested.name,
              if (action == WatchlistAction.submit)
                'expected_status': operation.title.status,
            });
            if ((action, response.statusCode, response.data) case (
              WatchlistAction.verify,
              404,
              {'error': 'operation_not_found'},
            )) {
              return (
                operationId: operation.id,
                state: WatchlistState.operationNotFound,
                status: null,
                canVerify: false,
                canRetry: false,
                retryAt: null,
              );
            }
            if (response.statusCode == 429) {
              return (
                operationId: operation.id,
                state: WatchlistState.unavailable,
                status: null,
                canVerify: true,
                canRetry: false,
                retryAt: catalogRetryAfter(
                  response.headers.value('retry-after'),
                ),
              );
            }
            return _parseWatchlistOutcome(
              response.data,
              requested: operation.requested,
              operationId: action == WatchlistAction.submit
                  ? null
                  : operation.id,
            );
          });
    } on InstanceFailure {
      // A failed response can conceal a completed write.
      outcome = (
        operationId: operation.id,
        state: WatchlistState.uncertain,
        status: null,
        canVerify: true,
        canRetry: false,
        retryAt: null,
      );
    }
    if (!_current(session)) return;
    state = {
      ...state,
      key: (
        id: outcome.operationId,
        title: operation.title,
        requested: operation.requested,
        outcome: outcome,
      ),
    };

    if (outcome.state == WatchlistState.alreadySet) {
      try {
        await ref
            .read(instanceControllerProvider.notifier)
            .withVerifiedSession(
              session,
              (api, token) => api.requestLibrary(token, refresh: true),
            );
      } on InstanceFailure {
        // The verified category remains useful when the projection cannot sync.
      }
      if (!_current(session)) return;
      ref.invalidate(libraryProvider(session));
      ref.invalidate(nextUpProvider);
      ref.invalidate(recommendationsProvider(session));
      ref.invalidate(catalogDetailsProvider((session: session, title: key)));
      state = {...state}..remove(key);
    }
  }
}

WatchlistOutcome _parseWatchlistOutcome(
  Object? data, {
  required WatchlistStatus requested,
  String? operationId,
}) {
  if (data
      case {
        'operation_id': final String id,
        'state': final String state,
        'can_verify': final bool canVerify,
        'can_retry': final bool canRetry,
        'retry_at': final String? retryAt,
      }
      when _uuid.hasMatch(id) && (operationId == null || id == operationId)) {
    final status = (data as Map)['status'];
    if ((status != null && status is! String) ||
        (state == 'already_set' && status != requested.name)) {
      throw InstanceFailure.unexpectedResponse;
    }
    final deadline = retryAt == null ? null : DateTime.tryParse(retryAt);
    if (retryAt != null && deadline == null) {
      throw InstanceFailure.unexpectedResponse;
    }
    return (
      operationId: id,
      state: switch (state) {
        'accepted' => WatchlistState.accepted,
        'already_set' => WatchlistState.alreadySet,
        'rejected' => WatchlistState.rejected,
        'retryable' => WatchlistState.retryable,
        'temporarily_unavailable' => WatchlistState.unavailable,
        'uncertain' => WatchlistState.uncertain,
        _ => throw InstanceFailure.unexpectedResponse,
      },
      status: status as String?,
      canVerify: canVerify,
      canRetry: canRetry,
      retryAt: deadline,
    );
  }
  throw InstanceFailure.unexpectedResponse;
}

final _uuid = RegExp(
  r'^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$',
);

String _operationId() {
  final random = Random.secure();
  final bytes = List<int>.generate(16, (_) => random.nextInt(256));
  bytes[6] = (bytes[6] & 0x0f) | 0x40;
  bytes[8] = (bytes[8] & 0x3f) | 0x80;
  final hex = bytes
      .map((byte) => byte.toRadixString(16).padLeft(2, '0'))
      .join();
  return '${hex.substring(0, 8)}-${hex.substring(8, 12)}-'
      '${hex.substring(12, 16)}-${hex.substring(16, 20)}-${hex.substring(20)}';
}
