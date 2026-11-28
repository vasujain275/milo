import 'dart:convert';

import 'package:flutter_secure_storage/flutter_secure_storage.dart';

typedef StoredSession = ({Uri instance, String? token});

class TokenStorage {
  static const _key = 'milo_simkl_instance_session';

  TokenStorage({FlutterSecureStorage? storage})
    : _storage =
          storage ??
          const FlutterSecureStorage(
            aOptions: AndroidOptions(encryptedSharedPreferences: true),
            iOptions: IOSOptions(
              accessibility: KeychainAccessibility.first_unlock_this_device,
            ),
          );

  final FlutterSecureStorage _storage;

  Future<StoredSession?> read() async {
    final value = await _storage.read(key: _key);
    if (value == null) return null;

    final data = jsonDecode(value) as Map<String, Object?>;
    return (
      instance: Uri.parse(data['instance'] as String),
      token: data['session_token'] as String?,
    );
  }

  Future<void> save(StoredSession session) => _storage.write(
    key: _key,
    value: jsonEncode({
      'instance': session.instance.toString(),
      'session_token': ?session.token,
    }),
  );

  Future<void> clear() => _storage.delete(key: _key);
}
