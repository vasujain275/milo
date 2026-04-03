import 'dart:io';
import 'package:dio/dio.dart';
import 'api_client.dart';
import '../auth/auth_models.dart';

class AuthApi {
  final ApiClient _client;

  AuthApi(this._client);

  /// Exchange Google ID token for Milo tokens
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

  /// Refresh tokens
  Future<AuthResponse> refresh(String refreshToken) async {
    final response = await _client.dio.post(
      '/auth/refresh',
      data: {'refresh_token': refreshToken},
    );

    return AuthResponse.fromJson(response.data['data']);
  }

  /// Logout current session
  Future<void> logout() async {
    await _client.dio.post('/auth/logout');
  }

  /// Logout all sessions
  Future<void> logoutAll() async {
    await _client.dio.post('/auth/logout-all');
  }

  String _getDeviceName() {
    // Could use device_info_plus for real device name
    return Platform.isAndroid ? 'Android Device' : 'iOS Device';
  }
}
