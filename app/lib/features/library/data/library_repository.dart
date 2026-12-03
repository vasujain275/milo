import 'dart:io';

import '../../instance/data/instance_api.dart';

typedef LibraryItem = ({
  String id,
  String type,
  String title,
  String status,
  String? poster,
});

typedef LibrarySnapshot = ({
  List<LibraryItem> items,
  DateTime? lastSuccessAt,
  DateTime? lastAttemptAt,
  DateTime? retryAt,
  DateTime? autoRefreshAt,
});

Future<({LibrarySnapshot snapshot, bool rateLimited, InstanceFailure? failure})>
fetchLibrary(
  InstanceApi api,
  String token, {
  required bool refresh,
  bool automatic = false,
}) async {
  final result = await api.requestLibrary(
    token,
    refresh: refresh,
    automatic: automatic,
  );
  if (result.data case {
    'items': final List<Object?> items,
    'last_success_at': final lastSuccess,
    'last_attempt_at': final lastAttempt,
    'retry_at': final retry,
  }) {
    final retryAt = _timestamp(retry);
    final retryAfter = result.rateLimited
        ? _retryAfter(result.retryAfter)
        : null;
    return (
      snapshot: (
        items: List<LibraryItem>.unmodifiable(items.map(_item)),
        lastSuccessAt: _timestamp(lastSuccess),
        lastAttemptAt: _timestamp(lastAttempt),
        autoRefreshAt: _autoRefreshTimestamp(result.data),
        retryAt:
            retryAfter != null &&
                (retryAt == null || retryAfter.isAfter(retryAt))
            ? retryAfter
            : retryAt,
      ),
      rateLimited: result.rateLimited,
      failure: result.failure,
    );
  }
  throw InstanceFailure.unexpectedResponse;
}

LibraryItem _item(Object? data) {
  if (data
      case {
        'id': final String id,
        'type': final String type,
        'title': final String title,
        'status': final String status,
      }
      when id.isNotEmpty && type.isNotEmpty && title.isNotEmpty) {
    return (
      id: id,
      type: type,
      title: title,
      status: status,
      poster: _trustedPoster(data['poster']),
    );
  }
  throw InstanceFailure.unexpectedResponse;
}

DateTime? _autoRefreshTimestamp(Object? data) {
  if (data is Map<String, Object?>) return _timestamp(data['auto_refresh_at']);
  return null;
}

String? _trustedPoster(Object? value) {
  if (value is! String) return null;
  final uri = Uri.tryParse(value);
  if (uri == null ||
      uri.scheme != 'https' ||
      uri.host != 'simkl.in' ||
      uri.hasQuery ||
      uri.hasFragment ||
      !RegExp(r'^/posters/[0-9]{2}/[A-Za-z0-9]{1,64}_m\.jpg$')
          .hasMatch(uri.path)) {
    return null;
  }
  return value;
}

DateTime? _timestamp(Object? value) {
  if (value == null) return null;
  if (value is String) {
    final date = DateTime.tryParse(value);
    if (date != null) return date;
  }
  throw InstanceFailure.unexpectedResponse;
}

DateTime? _retryAfter(String? value) {
  if (value == null) return null;
  final seconds = int.tryParse(value);
  if (seconds != null && seconds >= 0) {
    return DateTime.now().add(Duration(seconds: seconds));
  }
  try {
    return HttpDate.parse(value);
  } on FormatException {
    return null;
  }
}
