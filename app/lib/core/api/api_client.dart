import 'dart:async';
import 'dart:io';

import 'package:dio/dio.dart';
import 'package:device_info_plus/device_info_plus.dart';
import 'package:flutter/foundation.dart';

import '../auth/token_storage.dart';

extension DioExceptionConnectionClassification on DioException {
  bool get isNetworkFailure {
    switch (type) {
      case DioExceptionType.connectionTimeout:
      case DioExceptionType.sendTimeout:
      case DioExceptionType.receiveTimeout:
      case DioExceptionType.connectionError:
      case DioExceptionType.badCertificate:
        return true;
      case DioExceptionType.cancel:
        return false;
      case DioExceptionType.badResponse:
      case DioExceptionType.unknown:
        final error = this.error;
        return error is SocketException ||
            error is HttpException ||
            error is TimeoutException;
    }
  }

  bool get isAuthFailure => response?.statusCode == 401;

  String get userMessage {
    final responseData = response?.data;
    if (responseData is Map && responseData['error'] is String) {
      return responseData['error'] as String;
    }

    if (isNetworkFailure) {
      return 'Could not reach Milo. Check your connection and try again.';
    }

    final statusCode = response?.statusCode;
    if (statusCode == 401) {
      return 'Your session expired. Please sign in again.';
    }
    if (statusCode == 409) {
      return 'A required step is missing. Please finish it and try again.';
    }
    if (statusCode != null && statusCode >= 500) {
      return 'Milo is having trouble right now. Try again in a moment.';
    }

    return 'Something went wrong. Please try again.';
  }
}

class ApiClient {
  late final Dio _dio;
  final TokenStorage _tokenStorage;

  static const String _apiBaseUrlOverride = String.fromEnvironment(
    'API_BASE_URL',
    defaultValue: '',
  );
  static const String _androidDeviceHost = String.fromEnvironment(
    'ANDROID_DEVICE_HOST',
    defaultValue: '',
  );
  static const String _apiPort = String.fromEnvironment(
    'API_PORT',
    defaultValue: '8080',
  );

  static String get _localhostBaseUrl => 'http://localhost:$_apiPort';

  static String get _androidEmulatorBaseUrl => 'http://10.0.2.2:$_apiPort';

  static String _androidDeviceBaseUrl(String host) {
    final trimmedHost = host.trim();
    final parsedHost = Uri.tryParse(trimmedHost);
    if (parsedHost != null && parsedHost.hasScheme) {
      return trimmedHost.endsWith('/')
          ? trimmedHost.substring(0, trimmedHost.length - 1)
          : trimmedHost;
    }

    final parsedAuthority = Uri.tryParse('//$trimmedHost');
    final hostOnly = parsedAuthority?.host ?? trimmedHost;
    final hasPort = parsedAuthority?.hasPort ?? false;
    final isLocalHost = hostOnly == 'localhost' || hostOnly == '127.0.0.1';
    final isIpAddress = InternetAddress.tryParse(hostOnly) != null;

    if (isLocalHost || isIpAddress) {
      final hostWithPort = hasPort ? trimmedHost : '$trimmedHost:$_apiPort';
      return 'http://$hostWithPort';
    }

    return 'https://$trimmedHost';
  }

  ApiClient({required TokenStorage tokenStorage})
    : _tokenStorage = tokenStorage {
    final fallbackBaseUrl = kIsWeb
        ? _localhostBaseUrl
        : _androidEmulatorBaseUrl;

    _dio = Dio(
      BaseOptions(
        baseUrl: '$fallbackBaseUrl/api/v1',
        connectTimeout: const Duration(seconds: 30),
        receiveTimeout: const Duration(seconds: 30),
        headers: {
          'Content-Type': 'application/json',
          'Accept': 'application/json',
        },
      ),
    );

    _dio.interceptors.add(_BaseUrlInterceptor(_resolveBaseUrl));
    _dio.interceptors.add(_AuthInterceptor(_tokenStorage, _dio));

    if (kDebugMode) {
      _dio.interceptors.add(
        LogInterceptor(
          requestBody: false,
          responseBody: false,
          logPrint: (obj) => debugPrint(obj.toString()),
        ),
      );
    }
  }

  Future<String> _resolveBaseUrl() async {
    if (_apiBaseUrlOverride.isNotEmpty) return _apiBaseUrlOverride;

    if (kIsWeb) return _localhostBaseUrl;

    if (!Platform.isAndroid) return _localhostBaseUrl;

    final androidInfo = await DeviceInfoPlugin().androidInfo;
    if (!androidInfo.isPhysicalDevice) return _androidEmulatorBaseUrl;

    if (_androidDeviceHost.isNotEmpty) {
      return _androidDeviceBaseUrl(_androidDeviceHost);
    }

    if (kDebugMode) {
      debugPrint(
        'ANDROID_DEVICE_HOST not set for physical Android device. '
        'Falling back to emulator host 10.0.2.2.',
      );
    }
    return _androidEmulatorBaseUrl;
  }

  Dio get dio => _dio;
}

class _BaseUrlInterceptor extends Interceptor {
  final Future<String> Function() _resolveBaseUrl;
  Future<String>? _resolving;
  String? _baseUrl;

  _BaseUrlInterceptor(this._resolveBaseUrl);

  @override
  void onRequest(
    RequestOptions options,
    RequestInterceptorHandler handler,
  ) async {
    if (_baseUrl == null) {
      _resolving ??= _resolveBaseUrl();
      _baseUrl = await _resolving;
      _resolving = null;
    }

    if (!options.path.startsWith('http')) {
      options.baseUrl = '$_baseUrl/api/v1';
    }

    handler.next(options);
  }
}

class _AuthInterceptor extends Interceptor {
  final TokenStorage _tokenStorage;
  final Dio _dio;
  bool _isRefreshing = false;

  _AuthInterceptor(this._tokenStorage, this._dio);

  @override
  void onRequest(
    RequestOptions options,
    RequestInterceptorHandler handler,
  ) async {
    // Skip auth header for public endpoints
    if (_isPublicAuthPath(options.path)) {
      return handler.next(options);
    }

    final token = await _tokenStorage.getAccessToken();
    if (token != null) {
      options.headers['Authorization'] = 'Bearer $token';
    }
    handler.next(options);
  }

  @override
  void onError(DioException err, ErrorInterceptorHandler handler) async {
    if (_isPublicAuthPath(err.requestOptions.path)) {
      return handler.next(err);
    }

    if (err.response?.statusCode == 401 && !_isRefreshing) {
      _isRefreshing = true;
      try {
        final refreshToken = await _tokenStorage.getRefreshToken();
        if (refreshToken == null) {
          return handler.next(err);
        }

        final response = await _dio.post(
          '/auth/refresh',
          data: {'refresh_token': refreshToken},
        );

        if (response.statusCode == 200) {
          final data = response.data['data'];
          await _tokenStorage.saveTokens(
            accessToken: data['access_token'],
            refreshToken: data['refresh_token'],
          );

          // Retry original request
          final opts = err.requestOptions;
          opts.headers['Authorization'] = 'Bearer ${data['access_token']}';
          final retryResponse = await _dio.fetch(opts);
          return handler.resolve(retryResponse);
        }
      } catch (e) {
        await _tokenStorage.clearTokens();
      } finally {
        _isRefreshing = false;
      }
    }
    handler.next(err);
  }

  bool _isPublicAuthPath(String path) {
    return path.contains('/auth/google') || path.contains('/auth/refresh');
  }
}
