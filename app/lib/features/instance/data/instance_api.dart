import 'dart:convert';
import 'dart:typed_data';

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
  inviteRequired,
  inviteInvalid,
  inviteExpired,
  inviteUsed,
  inviteRevoked,
  adminRequired,
  tasteMemoryDisabled,
}

typedef SignInAttempt = ({String id, Uri authorizationUrl});
typedef AdminInvite = ({String id, DateTime expiresAt, String status});
typedef IssuedInvite = ({String id, String code, DateTime expiresAt});
typedef AdminMember = ({String id, String name, String status});
typedef AdminSettings = ({
  List<AdminInvite> invites,
  List<AdminMember> members,
});

enum SpeechProvider { disabled, openai, groq, custom }

enum ConversationProvider { disabled, openai, compatible }

enum AIWorkflowCapability { disabled, misconfigured, available }

typedef InstanceAICapabilities = ({
  AIWorkflowCapability aiWorkflows,
  AIWorkflowCapability tonightAI,
});

enum TranscriptionFailure implements Exception {
  disabled,
  invalidAudio,
  tooLarge,
  busy,
  rateLimited,
  unavailable,
}

const maximumSpeechWavBytes = 480044;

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

  Future<SpeechProvider> speechProvider() async {
    final response = await _request('GET', '/api/v1/instance');
    if (response.statusCode != 200) throw InstanceFailure.unexpectedResponse;
    return switch (response.data) {
      {'speech': 'openai'} => SpeechProvider.openai,
      {'speech': 'groq'} => SpeechProvider.groq,
      {'speech': 'custom'} => SpeechProvider.custom,
      _ => SpeechProvider.disabled,
    };
  }

  Future<ConversationProvider> conversationProvider() async {
    final response = await _request('GET', '/api/v1/instance');
    if (response.statusCode != 200) throw InstanceFailure.unexpectedResponse;
    return switch (response.data) {
      {'conversation': 'openai'} => ConversationProvider.openai,
      {'conversation': 'compatible'} => ConversationProvider.compatible,
      _ => ConversationProvider.disabled,
    };
  }

  Future<InstanceAICapabilities> aiCapabilities() async {
    final response = await _request('GET', '/api/v1/instance');
    if (response.statusCode != 200) throw InstanceFailure.unexpectedResponse;
    final data = response.data;
    if (data is! Map) {
      return (
        aiWorkflows: AIWorkflowCapability.disabled,
        tonightAI: AIWorkflowCapability.disabled,
      );
    }
    return (
      aiWorkflows: _aiWorkflowCapability(data['ai_workflows']),
      tonightAI: _aiWorkflowCapability(data['tonight_ai']),
    );
  }

  AIWorkflowCapability _aiWorkflowCapability(Object? value) => switch (value) {
    'available' => AIWorkflowCapability.available,
    'misconfigured' => AIWorkflowCapability.misconfigured,
    _ => AIWorkflowCapability.disabled,
  };

  Future<Response<dynamic>> conversationRequest(
    String method,
    String path,
    String token, {
    Map<String, Object?>? data,
    CancelToken? cancel,
  }) => _catalogRequest(
    method,
    '/api/v1/conversation/$path',
    token,
    data: data,
    cancel: cancel,
  );

  Future<Response<dynamic>> tasteMemoryRequest(
    String method,
    String path,
    String token, {
    Map<String, Object?>? data,
    CancelToken? cancel,
  }) => _catalogRequest(
    method,
    '/api/v1/$path',
    token,
    data: data,
    cancel: cancel,
  );

  Future<String> transcribe(
    String token,
    Uint8List wav,
    CancelToken cancel,
  ) async {
    if (wav.length <= 44) throw TranscriptionFailure.invalidAudio;
    if (wav.length > maximumSpeechWavBytes) throw TranscriptionFailure.tooLarge;
    final response = await _request(
      'POST',
      '/api/v1/commands/transcribe',
      token: token,
      data: wav,
      contentType: 'audio/wav',
      cancel: cancel,
      allowUnavailable: true,
    );
    if (response.statusCode == 401) throw InstanceFailure.reauthenticate;
    if (response case Response(
      statusCode: 200,
      data: {'text': final String text},
    )) {
      final transcript = text.trim();
      if (transcript.isNotEmpty && utf8.encode(transcript).length <= 512) {
        return transcript;
      }
    }
    throw switch (response.data) {
      {'error': 'speech_disabled'} => TranscriptionFailure.disabled,
      {'error': 'invalid_audio'} => TranscriptionFailure.invalidAudio,
      {'error': 'audio_too_large'} => TranscriptionFailure.tooLarge,
      {'error': 'speech_busy'} => TranscriptionFailure.busy,
      {'error': 'speech_rate_limited'} => TranscriptionFailure.rateLimited,
      _ => TranscriptionFailure.unavailable,
    };
  }

  Future<SignInAttempt> start({
    required String deviceChallenge,
    String? setupCredential,
    String? inviteCode,
  }) async {
    final response = await _request(
      'POST',
      '/api/v1/auth/attempts',
      data: {
        'device_challenge': deviceChallenge,
        'setup_credential': ?setupCredential,
        'invite_code': ?inviteCode,
      },
    );
    _checkInviteError(response);
    if (response.statusCode == 403 && setupCredential != null) {
      throw InstanceFailure.invalidSetup;
    }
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
    _checkInviteError(response);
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
        when role == 'admin' || role == 'member') {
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

  Future<
    ({
      Object? data,
      bool rateLimited,
      String? retryAfter,
      InstanceFailure? failure,
    })
  >
  requestLibrary(
    String token, {
    required bool refresh,
    bool automatic = false,
  }) async {
    final response = await _request(
      refresh ? 'POST' : 'GET',
      refresh ? '/api/v1/library/refresh' : '/api/v1/library',
      token: token,
      query: refresh && automatic ? const {'automatic': 'true'} : null,
      allowUnavailable: refresh,
    );
    if (response.statusCode == 401) throw InstanceFailure.reauthenticate;
    if (response.statusCode == 503) {
      if (response.data case {
        'error': 'library_unavailable',
        'snapshot': final Map<String, Object?> snapshot,
      }) {
        return (
          data: snapshot,
          rateLimited: false,
          retryAfter: null,
          failure: InstanceFailure.unavailable,
        );
      }
      throw InstanceFailure.unavailable;
    }
    final rateLimited = response.statusCode == 429;
    if (response.statusCode != 200 && !rateLimited) {
      throw InstanceFailure.unexpectedResponse;
    }
    return (
      data: response.data,
      rateLimited: rateLimited,
      retryAfter: response.headers.value('retry-after'),
      failure: null,
    );
  }

  Future<Response<dynamic>> searchCatalog(
    String token,
    Map<String, String> query,
    CancelToken cancel,
  ) => _catalogRequest(
    'GET',
    '/api/v1/search',
    token,
    query: query,
    cancel: cancel,
  );

  Future<Response<dynamic>> requestTitle(
    String token,
    String type,
    String id,
  ) => _catalogRequest('GET', '/api/v1/titles/$type/$id', token);

  Future<Response<dynamic>> requestDiscovery(
    String token,
    CancelToken cancel,
  ) => _catalogRequest('GET', '/api/v1/discovery', token, cancel: cancel);

  Future<Response<dynamic>> requestRecommendations(
    String token,
    CancelToken cancel,
  ) => _catalogRequest('GET', '/api/v1/recommendations', token, cancel: cancel);

  Future<Response<dynamic>> requestTonight(
    String token,
    Map<String, Object?> data,
    CancelToken cancel,
  ) => _catalogRequest(
    'POST',
    '/api/v1/recommendations/tonight',
    token,
    data: data,
    cancel: cancel,
    allowServerErrorResponses: true,
  );

  Future<Response<dynamic>> submitRecommendationFeedback(
    String token,
    Map<String, Object?> data,
  ) => _catalogRequest(
    'POST',
    '/api/v1/recommendations/feedback',
    token,
    data: data,
    allowServerErrorResponses: true,
  );

  Future<Response<dynamic>> requestWatchlistOperation(
    String token,
    Map<String, Object?> data,
  ) => _catalogRequest(
    'POST',
    '/api/v1/watchlist/operations',
    token,
    data: data,
  );

  Future<Response<dynamic>> _catalogRequest(
    String method,
    String path,
    String token, {
    Map<String, String>? query,
    Map<String, Object?>? data,
    CancelToken? cancel,
    bool allowServerErrorResponses = false,
  }) async {
    final response = await _request(
      method,
      path,
      token: token,
      query: query,
      data: data,
      cancel: cancel,
      allowUnavailable: true,
      allowServerErrorResponses: allowServerErrorResponses,
    );
    if (response.statusCode == 401) throw InstanceFailure.reauthenticate;
    return response;
  }

  Future<Map<String, Object?>?> requestNextUp(
    String token, {
    Map<String, String>? query,
  }) async {
    final response = await _request(
      'GET',
      '/api/v1/next-up',
      token: token,
      query: query,
    );
    if (response.statusCode == 401) throw InstanceFailure.reauthenticate;
    if (response
        case Response(statusCode: 404, data: {'error': 'series_not_found'})
        when query != null) {
      return null;
    }
    if (response case Response(
      statusCode: 200,
      data: final Map<String, Object?> data,
    )) {
      return data;
    }
    throw InstanceFailure.unexpectedResponse;
  }

  Future<Map<String, Object?>?> requestEpisodeWatched(
    String token, {
    required Map<String, Object?> data,
  }) async {
    final response = await _request(
      'POST',
      '/api/v1/episodes/watched',
      token: token,
      data: data,
    );
    if (response.statusCode == 401) throw InstanceFailure.reauthenticate;
    if (response case Response(
      statusCode: 404,
      data: {'error': 'operation_not_found'},
    )) {
      return null;
    }
    if (response case Response(
      statusCode: 200,
      data: final Map<String, Object?> data,
    )) {
      return data;
    }
    throw InstanceFailure.unexpectedResponse;
  }

  Future<Map<String, Object?>> resolveCommand(
    String token,
    Map<String, Object?> data,
  ) => _requestCommand(token, 'resolve', data);

  Future<Map<String, Object?>> confirmCommand(String token, String id) =>
      _requestCommand(token, 'confirm', {'confirmation_id': id});

  Future<Map<String, Object?>> cancelCommand(String token, String id) =>
      _requestCommand(token, 'cancel', {'confirmation_id': id});

  Future<Map<String, Object?>> _requestCommand(
    String token,
    String action,
    Map<String, Object?> data,
  ) async {
    final response = await _request(
      'POST',
      '/api/v1/commands/$action',
      token: token,
      data: data,
    );
    if (response.statusCode == 401) throw InstanceFailure.reauthenticate;
    if (response case Response(
      statusCode: 200,
      data: final Map<String, Object?> data,
    )) {
      return data;
    }
    throw InstanceFailure.unexpectedResponse;
  }

  Future<AdminSettings> adminSettings(String token) async {
    final [invites, members] = await Future.wait([
      _adminRequest('GET', '/api/v1/admin/invites', token, 200),
      _adminRequest('GET', '/api/v1/admin/members', token, 200),
    ]);
    if ((invites, members) case (
      {'invites': final List<Object?> inviteList},
      {'members': final List<Object?> memberList},
    )) {
      return (
        invites: inviteList.map(_parseInvite).toList(growable: false),
        members: memberList.map(_parseMember).toList(growable: false),
      );
    }
    throw InstanceFailure.unexpectedResponse;
  }

  Future<IssuedInvite> issueInvite(String token) async {
    final data = await _adminRequest(
      'POST',
      '/api/v1/admin/invites',
      token,
      201,
    );
    if (data
        case {
          'id': final String id,
          'code': final String code,
          'expires_at': final String expiry,
        }
        when id.isNotEmpty && code.isNotEmpty) {
      return (id: id, code: code, expiresAt: _parseExpiry(expiry));
    }
    throw InstanceFailure.unexpectedResponse;
  }

  Future<void> revokeInvite(String token, String id) async {
    await _adminRequest(
      'DELETE',
      '/api/v1/admin/invites/${Uri.encodeComponent(id)}',
      token,
      204,
    );
  }

  Future<void> revokeMember(String token, String id) async {
    await _adminRequest(
      'DELETE',
      '/api/v1/admin/members/${Uri.encodeComponent(id)}',
      token,
      204,
    );
  }

  Future<Object?> _adminRequest(
    String method,
    String path,
    String token,
    int expectedStatus,
  ) async {
    final response = await _request(method, path, token: token);
    if (response.statusCode == 401) throw InstanceFailure.reauthenticate;
    if (response.statusCode == 403) throw InstanceFailure.adminRequired;
    if (response.statusCode != expectedStatus) {
      throw InstanceFailure.unexpectedResponse;
    }
    return response.data;
  }

  static AdminInvite _parseInvite(Object? data) {
    if (data
        case {
          'id': final String id,
          'expires_at': final String expiry,
          'status': final String status,
        }
        when id.isNotEmpty &&
            const {'active', 'used', 'expired', 'revoked'}.contains(status)) {
      return (id: id, expiresAt: _parseExpiry(expiry), status: status);
    }
    throw InstanceFailure.unexpectedResponse;
  }

  static AdminMember _parseMember(Object? data) {
    if (data
        case {
          'id': final String id,
          'name': final String name,
          'status': final String status,
        }
        when id.isNotEmpty && const {'active', 'revoked'}.contains(status)) {
      return (id: id, name: name, status: status);
    }
    throw InstanceFailure.unexpectedResponse;
  }

  static DateTime _parseExpiry(String expiry) =>
      DateTime.tryParse(expiry) ?? (throw InstanceFailure.unexpectedResponse);

  static void _checkInviteError(Response<dynamic> response) {
    final failure = switch (response.data) {
      {'error': 'invite_required'} => InstanceFailure.inviteRequired,
      {'error': 'invite_invalid'} => InstanceFailure.inviteInvalid,
      {'error': 'invite_expired'} => InstanceFailure.inviteExpired,
      {'error': 'invite_used'} => InstanceFailure.inviteUsed,
      {'error': 'invite_revoked'} => InstanceFailure.inviteRevoked,
      _ => null,
    };
    if (failure != null) throw failure;
  }

  Future<Response<dynamic>> _request(
    String method,
    String path, {
    Object? data,
    Map<String, String>? query,
    String? token,
    String? contentType,
    CancelToken? cancel,
    bool allowUnavailable = false,
    bool allowServerErrorResponses = false,
  }) async {
    try {
      final response = await _dio.request<dynamic>(
        path,
        data: data,
        queryParameters: query,
        cancelToken: cancel,
        options: Options(
          method: method,
          contentType: contentType,
          followRedirects: false,
          validateStatus: (status) => status != null,
          headers: {if (token != null) 'Authorization': 'Bearer $token'},
        ),
      );
      if (response.statusCode case final int status
          when status >= 500 &&
              !allowServerErrorResponses &&
              !(allowUnavailable && status == 503)) {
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
