import 'dart:convert';
import 'dart:typed_data';

import 'package:dio/dio.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:milo/features/instance/data/instance_api.dart';
import 'package:milo/features/library/data/library_repository.dart';

void main() {
  test(
    'missing auto-refresh timestamp keeps legacy instances disabled',
    () async {
      final adapter = _LibraryAdapter(_snapshot());
      final result = await fetchLibrary(_api(adapter), 'token', refresh: false);

      expect(result.snapshot.autoRefreshAt, isNull);
      expect(result.snapshot.items, hasLength(1));
    },
  );

  test('automatic refresh is sent as an explicit query parameter', () async {
    final dueAt = DateTime.utc(2026, 12, 3, 9);
    final adapter = _LibraryAdapter({
      ..._snapshot(),
      'auto_refresh_at': dueAt.toIso8601String(),
    });
    final result = await fetchLibrary(
      _api(adapter),
      'token',
      refresh: true,
      automatic: true,
    );

    expect(result.snapshot.autoRefreshAt, dueAt);
    expect(adapter.request?.method, 'POST');
    expect(adapter.request?.path, '/api/v1/library/refresh');
    expect(adapter.request?.queryParameters, {'automatic': 'true'});
  });
}

InstanceApi _api(_LibraryAdapter adapter) {
  final dio = Dio(BaseOptions(baseUrl: 'https://milo.test'))
    ..httpClientAdapter = adapter;
  return InstanceApi(dio);
}

Map<String, Object?> _snapshot() => {
  'items': [
    {'id': '1', 'type': 'movie', 'title': 'Fixture', 'status': 'completed'},
  ],
  'last_success_at': '2026-12-03T08:00:00Z',
  'last_attempt_at': '2026-12-03T08:00:00Z',
  'retry_at': null,
};

class _LibraryAdapter implements HttpClientAdapter {
  _LibraryAdapter(this.payload);

  final Object payload;
  RequestOptions? request;

  @override
  Future<ResponseBody> fetch(
    RequestOptions options,
    Stream<Uint8List>? requestStream,
    Future<void>? cancelFuture,
  ) async {
    request = options;
    return ResponseBody.fromString(
      jsonEncode(payload),
      200,
      headers: {
        Headers.contentTypeHeader: [Headers.jsonContentType],
      },
    );
  }

  @override
  void close({bool force = false}) {}
}
