import 'dart:convert';
import 'dart:io';

import '../../features/library/data/library_models.dart';
import 'cache_store.dart';

class LibraryCache {
  LibraryCache({File? file, OfflineCacheStore? store})
    : _file = file,
      _store = store ?? OfflineCacheStore();

  final File? _file;
  final OfflineCacheStore _store;

  Future<File> _resolveFile() async {
    final file = _file;
    if (file != null) return file;
    return _store.file('milo_library_watch_history_cache.json');
  }

  Future<List<WatchHistoryItemDto>?> readHistory() async {
    final file = await _resolveFile();
    if (!await file.exists()) return null;

    try {
      final envelope = OfflineCacheEnvelope.fromJson(
        jsonDecode(await file.readAsString()),
      );
      final payload = envelope.payload;
      if (payload is! List) return null;
      return payload
          .whereType<Map>()
          .map(
            (item) =>
                WatchHistoryItemDto.fromJson(item.cast<String, dynamic>()),
          )
          .toList();
    } catch (_) {
      return null;
    }
  }

  Future<void> writeHistory(List<WatchHistoryItemDto> history) async {
    final file = await _resolveFile();
    await file.parent.create(recursive: true);
    await file.writeAsString(
      jsonEncode(
        OfflineCacheEnvelope(
          payload: history.map((item) => item.toJson()).toList(),
          lastUpdated: DateTime.now().toUtc(),
        ).toJson(),
      ),
    );
  }
}
