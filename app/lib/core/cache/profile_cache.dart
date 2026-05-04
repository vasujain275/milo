import 'dart:convert';
import 'dart:io';

import '../../features/profile/data/profile_models.dart';

class ProfileCache {
  ProfileCache({File? file}) : _file = file ?? _defaultFile();

  final File _file;

  static File _defaultFile() {
    return File(
      '${Directory.systemTemp.path}/milo_profile_snapshot_cache.json',
    );
  }

  Future<ProfileResponse?> readProfile() async {
    if (!await _file.exists()) return null;

    try {
      final json = jsonDecode(await _file.readAsString());
      if (json is! Map<String, dynamic>) return null;
      return ProfileResponse.fromJson(json);
    } catch (_) {
      return null;
    }
  }

  Future<void> writeProfile(ProfileResponse profile) async {
    await _file.parent.create(recursive: true);
    await _file.writeAsString(jsonEncode(_encodeProfile(profile)));
  }

  Map<String, dynamic> _encodeProfile(ProfileResponse profile) {
    return {
      'user': _encodeUser(profile.user),
      'taste_memory': _encodeTasteMemory(profile.tasteMemory),
      'memory': _encodeMemory(profile.memory),
      'providers': {
        for (final entry in profile.providers.entries)
          entry.key: _encodeConnection(entry.value),
      },
    };
  }

  Map<String, dynamic> _encodeUser(ProfileUser user) {
    return {
      'name': user.name,
      if (user.email != null) 'email': user.email,
      if (user.avatarUrl != null) 'avatar_url': user.avatarUrl,
    };
  }

  Map<String, dynamic> _encodeTasteMemory(ProfileTasteMemory tasteMemory) {
    return {
      'categories': tasteMemory.categories.map(_encodeTasteCategory).toList(),
    };
  }

  Map<String, dynamic> _encodeTasteCategory(ProfileTasteCategory category) {
    return {'label': category.label, 'items': category.items};
  }

  Map<String, dynamic> _encodeMemory(ProfileMemoryData memory) {
    return {
      'summaries': memory.summaries,
      'facts': memory.facts.map(_encodeMemoryFact).toList(),
    };
  }

  Map<String, dynamic> _encodeMemoryFact(ProfileMemoryFact fact) {
    return {
      'id': fact.id,
      'content': fact.content,
      'sensitivity': fact.sensitivity,
      if (fact.category != null) 'category': fact.category,
    };
  }

  Map<String, dynamic> _encodeConnection(ProfileConnection connection) {
    return {
      'provider': connection.provider,
      if (connection.username != null) 'username': connection.username,
      'connected': connection.connected,
    };
  }
}
