import 'dart:convert';
import 'dart:io';

import '../../features/library/data/library_models.dart';

class LibraryCache {
  LibraryCache({File? file}) : _file = file ?? _defaultFile();

  final File _file;

  static File _defaultFile() {
    return File(
      '${Directory.systemTemp.path}/milo_library_watch_history_cache.json',
    );
  }

  Future<List<WatchHistoryItemDto>?> readHistory() async {
    if (!await _file.exists()) return null;

    try {
      final json = jsonDecode(await _file.readAsString());
      if (json is! List) return null;
      return json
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
    await _file.parent.create(recursive: true);
    await _file.writeAsString(
      jsonEncode(history.map((item) => item.toJson()).toList()),
    );
  }
}
