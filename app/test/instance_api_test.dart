import 'dart:convert';
import 'dart:typed_data';

import 'package:dio/dio.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:milo/features/instance/data/instance_api.dart';

void main() {
  test(
    'maps both instance AI capabilities independently in one request',
    () async {
      final adapter = _InstanceAdapter({
        'ai_workflows': 'available',
        'tonight_ai': 'misconfigured',
      });
      final api = _api(adapter);

      final capabilities = await api.aiCapabilities();

      expect(capabilities.aiWorkflows, AIWorkflowCapability.available);
      expect(capabilities.tonightAI, AIWorkflowCapability.misconfigured);
      expect(adapter.requests, 1);
      expect(adapter.path, '/api/v1/instance');
    },
  );

  test('defaults missing and unknown capability values to disabled', () async {
    final api = _api(_InstanceAdapter({'tonight_ai': 'future_state'}));

    final capabilities = await api.aiCapabilities();

    expect(capabilities.aiWorkflows, AIWorkflowCapability.disabled);
    expect(capabilities.tonightAI, AIWorkflowCapability.disabled);
  });

  test('defaults older non-map instance responses to disabled', () async {
    final api = _api(_InstanceAdapter('older response'));

    final capabilities = await api.aiCapabilities();

    expect(capabilities.aiWorkflows, AIWorkflowCapability.disabled);
    expect(capabilities.tonightAI, AIWorkflowCapability.disabled);
  });
}

InstanceApi _api(HttpClientAdapter adapter) => InstanceApi(
  Dio(BaseOptions(baseUrl: 'https://milo.test'))..httpClientAdapter = adapter,
);

class _InstanceAdapter implements HttpClientAdapter {
  _InstanceAdapter(this.body);

  final Object body;
  int requests = 0;
  String? path;

  @override
  Future<ResponseBody> fetch(
    RequestOptions options,
    Stream<Uint8List>? requestStream,
    Future<void>? cancelFuture,
  ) async {
    requests++;
    path = options.path;
    return ResponseBody.fromString(
      jsonEncode(body),
      200,
      headers: {
        Headers.contentTypeHeader: [Headers.jsonContentType],
      },
    );
  }

  @override
  void close({bool force = false}) {}
}
