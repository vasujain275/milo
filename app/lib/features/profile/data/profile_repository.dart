import 'profile_api.dart';
import 'profile_models.dart';

class ProfileRepository {
  final ProfileApi _api;

  ProfileRepository(this._api);

  Future<ProfileResponse> getProfile() => _api.getProfile();

  Future<ProfileMemoryData> getMemory() => _api.getMemory();

  Future<void> updateMemoryFact(
    String id, {
    String? content,
    String? sensitivity,
  }) => _api.updateMemoryFact(id, content: content, sensitivity: sensitivity);

  Future<void> deleteMemoryFact(String id) => _api.deleteMemoryFact(id);
}
