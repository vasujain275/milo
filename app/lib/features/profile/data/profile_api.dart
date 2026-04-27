import 'package:dio/dio.dart';

import '../../../core/api/api_client.dart';
import 'profile_models.dart';

class ProfileApi {
  final ApiClient _client;

  ProfileApi(this._client);

  Dio get _dio => _client.dio;

  Future<ProfileResponse> getProfile() async {
    final response = await _dio.get('/profile');
    return ProfileResponse.fromJson(
      response.data['data'] as Map<String, dynamic>,
    );
  }

  Future<ProfileMemoryData> getMemory() async {
    final response = await _dio.get('/profile/memory');
    return ProfileMemoryData.fromJson(
      response.data['data'] as Map<String, dynamic>,
    );
  }

  Future<void> updateMemoryFact(
    String id, {
    String? content,
    String? sensitivity,
  }) async {
    final data = <String, dynamic>{};
    if (content != null) data['content'] = content;
    if (sensitivity != null) data['sensitivity'] = sensitivity;
    await _dio.patch('/profile/memory/facts/$id', data: data);
  }

  Future<void> deleteMemoryFact(String id) async {
    await _dio.delete(
      '/profile/memory/facts/$id',
      queryParameters: {'confirmed': 'true'},
    );
  }
}
