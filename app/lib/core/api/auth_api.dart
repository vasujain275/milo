import 'dart:io';
import 'package:dio/dio.dart';
import 'api_client.dart';
import '../auth/auth_models.dart';

class AuthApi {
  final ApiClient _client;

  AuthApi(this._client);

  Future<AuthResponse> googleAuth({
    required String idToken,
    String? deviceName,
  }) async {
    final response = await _client.dio.post(
      '/auth/google',
      data: {'id_token': idToken},
      options: Options(
        headers: {
          'X-Device-Name': deviceName ?? _getDeviceName(),
          'X-Device-Type': Platform.isAndroid ? 'android' : 'ios',
        },
      ),
    );

    return AuthResponse.fromJson(response.data['data']);
  }

  Future<AuthResponse> refresh(String refreshToken) async {
    final response = await _client.dio.post(
      '/auth/refresh',
      data: {'refresh_token': refreshToken},
    );

    return AuthResponse.fromJson(response.data['data']);
  }

  Future<void> logout() async {
    await _client.dio.post('/auth/logout');
  }

  Future<void> logoutAll() async {
    await _client.dio.post('/auth/logout-all');
  }

  String _getDeviceName() {
    return Platform.isAndroid ? 'Android Device' : 'iOS Device';
  }
}
