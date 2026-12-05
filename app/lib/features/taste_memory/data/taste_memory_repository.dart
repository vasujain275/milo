import 'package:dio/dio.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../instance/controller/instance_controller.dart';
import '../../instance/data/instance_api.dart';

typedef TastePreference = ({
  String id,
  String scope,
  String key,
  String value,
  String polarity,
  String source,
  bool hard,
});
typedef TasteMemory = ({
  bool enabled,
  List<TastePreference> preferences,
  String? preferencesError,
});

final tasteMemoryRepositoryProvider = Provider<TasteMemoryRepository>(
  (ref) => TasteMemoryRepository(ref.read(instanceControllerProvider.notifier)),
);

final tasteMemoryProvider = FutureProvider.autoDispose
    .family<TasteMemory, Object>((ref, session) async {
      final cancel = CancelToken();
      ref.onDispose(cancel.cancel);
      return ref.read(tasteMemoryRepositoryProvider).load(session, cancel);
    });

class TasteMemoryRepository {
  const TasteMemoryRepository(this._instance);

  final InstanceController _instance;

  Future<TasteMemory> load(
    Object session,
    CancelToken cancel,
  ) => _instance.withVerifiedSession(session, (api, token) async {
    final memory = await api.tasteMemoryRequest(
      'GET',
      'taste-memory',
      token,
      cancel: cancel,
    );
    if (memory.statusCode != 200 || memory.data is! Map) {
      throw InstanceFailure.unexpectedResponse;
    }
    final enabled = memory.data['enabled'];
    if (enabled is! bool) throw InstanceFailure.unexpectedResponse;
    if (!enabled) {
      return (
        enabled: false,
        preferences: <TastePreference>[],
        preferencesError: null,
      );
    }

    try {
      final response = await api.tasteMemoryRequest(
        'GET',
        'taste-preferences',
        token,
        cancel: cancel,
      );
      _throwTasteMemoryDisabled(response);
      if (response.statusCode != 200 || response.data is! List) {
        throw InstanceFailure.unexpectedResponse;
      }
      final preferences = <TastePreference>[];
      for (final row in response.data as List) {
        if (row case {
          'id': final String id,
          'scope': final String scope,
          'key': final String key,
          'value': final String value,
          'polarity': final String polarity,
          'source': final String source,
        }) {
          final hard = row['hard'];
          if (hard != null && hard is! bool) {
            throw InstanceFailure.unexpectedResponse;
          }
          preferences.add((
            id: id,
            scope: scope,
            key: key,
            value: value,
            polarity: polarity,
            source: source,
            hard: hard == true && key == 'genre' && polarity == 'avoid',
          ));
        } else {
          throw InstanceFailure.unexpectedResponse;
        }
      }
      return (enabled: true, preferences: preferences, preferencesError: null);
    } catch (error) {
      if (cancel.isCancelled) rethrow;
      if (error == InstanceFailure.reauthenticate ||
          error == InstanceFailure.tasteMemoryDisabled) {
        rethrow;
      }
      return (
        enabled: true,
        preferences: <TastePreference>[],
        preferencesError: instanceFailureMessage(
          error is InstanceFailure ? error : InstanceFailure.unexpectedResponse,
        ),
      );
    }
  });

  Future<void> setEnabled(Object session, bool enabled) async {
    await _instance.withVerifiedSession(session, (api, token) async {
      final response = await api.tasteMemoryRequest(
        'PUT',
        'taste-memory',
        token,
        data: {'enabled': enabled},
      );
      _throwTasteMemoryDisabled(response);
      if (response.statusCode != 200) {
        throw InstanceFailure.unexpectedResponse;
      }
      if (response.data case {'enabled': final bool value}
          when value == enabled) {
        return;
      }
      throw InstanceFailure.unexpectedResponse;
    });
  }

  Future<void> save(
    Object session,
    TastePreferenceDraft draft, {
    String? id,
  }) async {
    await _instance.withVerifiedSession(session, (api, token) async {
      final response = await api.tasteMemoryRequest(
        id == null ? 'POST' : 'PUT',
        id == null ? 'taste-preferences' : 'taste-preferences/$id',
        token,
        data: {
          'scope': draft.scope,
          'key': draft.key,
          'value': draft.value,
          'polarity': draft.polarity,
          'hard': draft.hard,
          'source': id == null ? 'user_explicit' : 'user_correction',
        },
      );
      _throwTasteMemoryDisabled(response);
      if (response.statusCode != (id == null ? 201 : 200)) {
        throw InstanceFailure.unexpectedResponse;
      }
    });
  }

  Future<void> delete(Object session, String? id) async {
    await _instance.withVerifiedSession(session, (api, token) async {
      final response = await api.tasteMemoryRequest(
        'DELETE',
        id == null ? 'taste-preferences' : 'taste-preferences/$id',
        token,
      );
      _throwTasteMemoryDisabled(response);
      if (response.statusCode != 204) throw InstanceFailure.unexpectedResponse;
    });
  }
}

void _throwTasteMemoryDisabled(Response<dynamic> response) {
  if (response.statusCode == 403 &&
      response.data is Map &&
      (response.data as Map)['error'] == 'taste_memory_disabled') {
    throw InstanceFailure.tasteMemoryDisabled;
  }
}

typedef TastePreferenceDraft = ({
  String scope,
  String key,
  String value,
  String polarity,
  bool hard,
});
