import 'dart:io';

import 'package:path_provider/path_provider.dart';

typedef CacheDirectoryResolver = Future<Directory> Function();

class OfflineCacheStore {
  OfflineCacheStore({CacheDirectoryResolver? resolveDirectory})
    : _resolveDirectory = resolveDirectory ?? _defaultResolveDirectory;

  final CacheDirectoryResolver _resolveDirectory;

  static Future<Directory> _defaultResolveDirectory() async {
    final baseDirectory = await getApplicationSupportDirectory();
    return Directory('${baseDirectory.path}/offline_cache');
  }

  Future<Directory> directory() async {
    final directory = await _resolveDirectory();
    await directory.create(recursive: true);
    return directory;
  }

  Future<File> file(String name) async {
    final cacheDirectory = await directory();
    return File('${cacheDirectory.path}/$name');
  }

  Future<void> clearAll() async {
    final directory = await _resolveDirectory();
    if (await directory.exists()) {
      await directory.delete(recursive: true);
    }
  }
}

class OfflineCacheEnvelope {
  const OfflineCacheEnvelope({
    required this.payload,
    this.cachedAt,
    this.lastUpdated,
  });

  final Object? payload;
  final DateTime? cachedAt;
  final DateTime? lastUpdated;

  factory OfflineCacheEnvelope.fromJson(Object? json) {
    if (json is Map) {
      final map = json.cast<String, dynamic>();
      if (map.containsKey('payload')) {
        return OfflineCacheEnvelope(
          payload: map['payload'],
          cachedAt: _parseTimestamp(map['cached_at']),
          lastUpdated: _parseTimestamp(map['last_updated']),
        );
      }

      return OfflineCacheEnvelope(payload: map);
    }

    return OfflineCacheEnvelope(payload: json);
  }

  Map<String, dynamic> toJson() {
    return {
      if (cachedAt != null) 'cached_at': cachedAt!.toUtc().toIso8601String(),
      if (lastUpdated != null)
        'last_updated': lastUpdated!.toUtc().toIso8601String(),
      'payload': payload,
    };
  }
}

DateTime? _parseTimestamp(Object? raw) {
  if (raw is! String || raw.isEmpty) return null;
  return DateTime.tryParse(raw);
}

Future<void> clearAllOfflineCache({CacheDirectoryResolver? resolveDirectory}) {
  return OfflineCacheStore(resolveDirectory: resolveDirectory).clearAll();
}
