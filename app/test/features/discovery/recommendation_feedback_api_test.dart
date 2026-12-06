import 'dart:convert';
import 'dart:typed_data';

import 'package:dio/dio.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:milo/features/instance/data/instance_api.dart';

void main() {
  test('feedback API posts the exact typed request contract', () async {
    final adapter = _FeedbackAdapter();
    final api = InstanceApi(
      Dio(BaseOptions(baseUrl: 'https://milo.test'))
        ..httpClientAdapter = adapter,
    );
    final body = <String, Object?>{
      'request_id': '00000000-0000-4000-8000-000000000001',
      'candidate_impression_id': '00000000-0000-4000-8000-000000000002',
      'media_type': 'movie',
      'simkl_item_id': '123',
      'action': 'not_for_me',
      'reason': 'too_slow',
    };

    final response = await api.submitRecommendationFeedback('token', body);

    expect(response.statusCode, 200);
    expect(adapter.request?.method, 'POST');
    expect(adapter.request?.path, '/api/v1/recommendations/feedback');
    expect(adapter.request?.headers['Authorization'], 'Bearer token');
    expect(adapter.request?.data, body);
  });
}

class _FeedbackAdapter implements HttpClientAdapter {
  RequestOptions? request;

  @override
  Future<ResponseBody> fetch(
    RequestOptions options,
    Stream<Uint8List>? requestStream,
    Future<void>? cancelFuture,
  ) async {
    request = options;
    return ResponseBody.fromString(
      jsonEncode({
        'request_id': '00000000-0000-4000-8000-000000000001',
        'candidate_impression_id': '00000000-0000-4000-8000-000000000002',
        'action': 'not_for_me',
        'scope': 'solo',
        'expires_at': '2027-01-01T00:00:00Z',
      }),
      200,
      headers: {
        Headers.contentTypeHeader: [Headers.jsonContentType],
      },
    );
  }

  @override
  void close({bool force = false}) {}
}
