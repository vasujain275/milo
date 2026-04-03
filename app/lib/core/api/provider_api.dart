import 'package:dio/dio.dart';
import 'api_client.dart';
import 'provider_models.dart';

class ProviderApi {
  final ApiClient _client;

  ProviderApi(this._client);

  Dio get _dio => _client.dio;

  /// Get OAuth URL for provider
  Future<AuthUrlResponse> getAuthUrl(String provider) async {
    final response = await _dio.get('/providers/$provider/auth');
    return AuthUrlResponse.fromJson(response.data['data']);
  }

  /// Exchange OAuth code for provider connection
  Future<ProviderConnection> exchangeCode(
    String provider,
    String code,
    String state,
  ) async {
    final response = await _dio.post(
      '/providers/$provider/callback',
      data: {'code': code, 'state': state},
    );
    return ProviderConnection.fromJson(response.data['data']);
  }

  /// Get list of connected providers
  Future<List<ProviderConnection>> listConnections() async {
    final response = await _dio.get('/providers');
    final data = response.data['data'] as List;
    return data.map((json) => ProviderConnection.fromJson(json)).toList();
  }

  /// Disconnect a provider
  Future<void> disconnect(String provider) async {
    await _dio.delete('/providers/$provider');
  }
}
