import 'package:dio/dio.dart';

import '../../../core/api/api_client.dart';
import '../../../core/cache/profile_cache.dart';
import 'profile_api.dart';
import 'profile_models.dart';

class ProfileSnapshot {
  final ProfileResponse profile;
  final bool isStale;

  const ProfileSnapshot({required this.profile, required this.isStale});
}

class ProfileRepository {
  final ProfileApi _api;
  final ProfileCache _cache;

  ProfileRepository(this._api, {ProfileCache? cache})
    : _cache = cache ?? ProfileCache();

  Future<ProfileSnapshot> getProfile() async {
    try {
      final profile = await _api.getProfile();
      try {
        await _cache.writeProfile(profile);
      } catch (_) {}
      return ProfileSnapshot(profile: profile, isStale: false);
    } on DioException catch (error) {
      if (!error.isNetworkFailure) rethrow;

      final cachedProfile = await _cache.readProfile();
      if (cachedProfile != null) {
        return ProfileSnapshot(profile: cachedProfile, isStale: true);
      }

      rethrow;
    }
  }

  Future<ProfileMemoryData> getMemory() => _api.getMemory();

  Future<void> updateMemoryFact(
    String id, {
    String? content,
    String? sensitivity,
  }) => _api.updateMemoryFact(id, content: content, sensitivity: sensitivity);

  Future<void> deleteMemoryFact(String id) => _api.deleteMemoryFact(id);
}
