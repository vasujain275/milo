import '../../../core/api/api_client.dart';
import 'discover_models.dart';

class DiscoverApi {
  DiscoverApi(this._client);

  final ApiClient _client;

  Future<DiscoverFeed> getDiscoverFeed() async {
    final response = await _client.dio.get('/discover');
    return DiscoverFeed.fromJson(response.data['data'] as Map<String, dynamic>);
  }

  Future<DiscoverFeed> refreshDiscoverFeed() async {
    final response = await _client.dio.post('/discover/refresh');
    return DiscoverFeed.fromJson(response.data['data'] as Map<String, dynamic>);
  }

  Future<DiscoverActionResponse> postDiscoverAction(
    DiscoverActionRequest request,
  ) async {
    final response = await _client.dio.post(
      '/discover/actions',
      data: request.toJson(),
    );
    return DiscoverActionResponse.fromJson(
      response.data['data'] as Map<String, dynamic>,
    );
  }
}
