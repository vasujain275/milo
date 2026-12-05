import 'dart:convert';
import 'dart:typed_data';

import 'package:dio/dio.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:milo/features/instance/controller/instance_controller.dart';
import 'package:milo/features/instance/data/instance_api.dart';
import 'package:milo/features/taste_memory/data/taste_memory_repository.dart';

void main() {
  test('older preference responses default to soft avoidance', () async {
    final adapter = _MemoryAdapter([
      (200, {'enabled': true}),
      (
        200,
        [
          {
            'id': 'fixture-id',
            'scope': 'all',
            'key': 'genre',
            'value': 'horror',
            'polarity': 'avoid',
            'source': 'user_explicit',
          },
        ],
      ),
    ]);
    final repository = TasteMemoryRepository(
      _TestInstanceController(_api(adapter)),
    );

    final memory = await repository.load('synthetic-account', CancelToken());

    expect(memory.preferences.single.hard, false);
  });

  test('hard only applies to genre avoidance records', () async {
    final adapter = _MemoryAdapter([
      (200, {'enabled': true}),
      (
        200,
        [
          {
            'id': 'fixture-id',
            'scope': 'all',
            'key': 'tone',
            'value': 'dark',
            'polarity': 'avoid',
            'source': 'user_explicit',
            'hard': true,
          },
        ],
      ),
    ]);
    final repository = TasteMemoryRepository(
      _TestInstanceController(_api(adapter)),
    );

    final memory = await repository.load('synthetic-account', CancelToken());

    expect(memory.preferences.single.hard, false);
  });

  test(
    'preference GET preserves the verified-session reauthenticate error',
    () async {
      final adapter = _MemoryAdapter([
        (200, {'enabled': true}),
        (401, {'error': 'unauthorized'}),
      ]);
      final repository = TasteMemoryRepository(
        _TestInstanceController(_api(adapter)),
      );

      await expectLater(
        repository.load('synthetic-account', CancelToken()),
        throwsA(equals(InstanceFailure.reauthenticate)),
      );
      expect(adapter.requests, 2);
    },
  );

  test('preference writes preserve taste_memory_disabled responses', () async {
    final adapter = _MemoryAdapter([
      (403, {'error': 'taste_memory_disabled'}),
    ]);
    final repository = TasteMemoryRepository(
      _TestInstanceController(_api(adapter)),
    );

    await expectLater(
      repository.save('synthetic-account', (
        scope: 'all',
        key: 'genre',
        value: 'science fiction',
        polarity: 'like',
        hard: false,
      )),
      throwsA(equals(InstanceFailure.tasteMemoryDisabled)),
    );
    expect(adapter.requests, 1);
  });

  test('preference writes include the explicit hard-avoid setting', () async {
    final adapter = _MemoryAdapter([
      (201, {'id': 'fixture-id'}),
    ]);
    final repository = TasteMemoryRepository(
      _TestInstanceController(_api(adapter)),
    );

    await repository.save('synthetic-account', (
      scope: 'all',
      key: 'genre',
      value: 'horror',
      polarity: 'avoid',
      hard: true,
    ));

    expect((adapter.requestData.single as Map)['hard'], true);
  });
}

InstanceApi _api(_MemoryAdapter adapter) {
  final dio = Dio(BaseOptions(baseUrl: 'https://milo.test'))
    ..httpClientAdapter = adapter;
  return InstanceApi(dio);
}

class _TestInstanceController extends InstanceController {
  _TestInstanceController(this.api);

  final InstanceApi api;

  @override
  Future<T> withVerifiedSession<T>(
    Object session,
    Future<T> Function(InstanceApi api, String token) operation,
  ) => operation(api, 'synthetic-token');
}

class _MemoryAdapter implements HttpClientAdapter {
  _MemoryAdapter(this.responses);

  final List<(int, Object)> responses;
  final List<Object?> requestData = [];
  int requests = 0;

  @override
  Future<ResponseBody> fetch(
    RequestOptions options,
    Stream<Uint8List>? requestStream,
    Future<void>? cancelFuture,
  ) async {
    requests++;
    requestData.add(options.data);
    final (status, body) = responses.removeAt(0);
    return ResponseBody.fromString(
      jsonEncode(body),
      status,
      headers: {
        Headers.contentTypeHeader: [Headers.jsonContentType],
      },
    );
  }

  @override
  void close({bool force = false}) {}
}
