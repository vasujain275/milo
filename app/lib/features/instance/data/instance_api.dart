import 'package:dio/dio.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../core/api/api_client.dart';

final instanceApiProvider = Provider<InstanceApi Function(Uri)>((ref) {
  return (instance) => InstanceApi(ApiClient(baseUrl: instance.toString()).dio);
});

enum InstanceFailure implements Exception {
  unavailable,
  unexpectedResponse,
  invalidSetup,
  invalidHandoff,
  conflict,
  denied,
  expired,
  reauthenticate,
}

typedef SignInAttempt = ({String id, Uri authorizationUrl});

Uri? parseInstanceUrl(String input) {
  final uri = Uri.tryParse(input.trim());
  if (uri == null ||
      uri.scheme != 'https' ||
      !uri.hasAuthority ||
      uri.host.isEmpty ||
      uri.host.contains('%') ||
      uri.port < 1 ||
      uri.port > 65535 ||
      uri.authority.contains('@') ||
      uri.hasQuery ||
      uri.hasFragment ||
      (uri.path.isNotEmpty && uri.path != '/')) {
    return null;
  }

  return Uri.parse(uri.origin);
}

class InstanceApi {
  InstanceApi(this._dio);

  final Dio _dio;

  Future<bool> setupRequired() async {
    final response = await _request('GET', '/api/v1/instance');
    if (response case Response(
      statusCode: 200,
      data: {'setup_required': final bool required},
    )) {
      return required;
    }
    throw InstanceFailure.unexpectedResponse;
  }

  Future<SignInAttempt> start({
    required String deviceChallenge,
    String? setupCredential,
  }) async {
    final response = await _request(
      'POST',
      '/api/v1/auth/attempts',
      data: {
        'device_challenge': deviceChallenge,
        'setup_credential': ?setupCredential,
      },
    );
    if (response.statusCode == 403) throw InstanceFailure.invalidSetup;
    if (response.statusCode == 409) throw InstanceFailure.conflict;
    if (response case Response(
      statusCode: 201,
      data: {
        'attempt_id': final String id,
        'authorization_url': final String url,
      },
    )) {
      final authorizationUrl = Uri.tryParse(url);
      if (RegExp(r'^[a-zA-Z0-9_-]+$').hasMatch(id) &&
          authorizationUrl != null &&
          authorizationUrl.scheme == 'https' &&
          authorizationUrl.host.isNotEmpty &&
          !authorizationUrl.authority.contains('@') &&
          !authorizationUrl.hasFragment) {
        return (id: id, authorizationUrl: authorizationUrl);
      }
    }
    throw InstanceFailure.unexpectedResponse;
  }

  Future<String?> complete(String attemptId, String verifier) async {
    final response = await _request(
      'POST',
      '/api/v1/auth/attempts/$attemptId/complete',
      data: {'device_verifier': verifier},
    );
    switch (response.statusCode) {
      case 202:
        return null;
      case 401:
        throw InstanceFailure.invalidHandoff;
      case 409:
        if (response.data case {'error': 'account_conflict'}) {
          throw InstanceFailure.conflict;
        }
        throw InstanceFailure.denied;
      case 410:
        throw InstanceFailure.expired;
      case 200:
        if (response.data case {'session_token': final String token}
            when token.isNotEmpty) {
          return token;
        }
    }
    throw InstanceFailure.unexpectedResponse;
  }

  Future<void> cancel(String attemptId, String verifier) async {
    await _request(
      'DELETE',
      '/api/v1/auth/attempts/$attemptId',
      data: {'device_verifier': verifier},
    );
  }

  Future<String> role(String token) async {
    final response = await _request('GET', '/api/v1/session', token: token);
    if (response.statusCode == 401) throw InstanceFailure.reauthenticate;
    if (response
        case Response(statusCode: 200, data: {'role': final String role})
        when role.isNotEmpty) {
      return role;
    }
    throw InstanceFailure.unexpectedResponse;
  }

  Future<void> logout(String token) async {
    final response = await _request(
      'POST',
      '/api/v1/session/logout',
      token: token,
    );
    if (response.statusCode != 204 && response.statusCode != 401) {
      throw InstanceFailure.unexpectedResponse;
    }
  }

  Future<Response<dynamic>> _request(
    String method,
    String path, {
    Map<String, Object?>? data,
    String? token,
  }) async {
    try {
      final response = await _dio.request<dynamic>(
        path,
        data: data,
        options: Options(
          method: method,
          followRedirects: false,
          validateStatus: (status) => status != null,
          headers: {if (token != null) 'Authorization': 'Bearer $token'},
        ),
      );
      if (response.statusCode case final int status when status >= 500) {
        throw InstanceFailure.unavailable;
      }
      return response;
    } on DioException catch (error) {
      throw switch (error.type) {
        DioExceptionType.connectionTimeout ||
        DioExceptionType.sendTimeout ||
        DioExceptionType.receiveTimeout ||
        DioExceptionType.connectionError ||
        DioExceptionType.badCertificate => InstanceFailure.unavailable,
        _ => InstanceFailure.unexpectedResponse,
      };
    }
  }
}
