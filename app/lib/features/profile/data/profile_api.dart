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
}
