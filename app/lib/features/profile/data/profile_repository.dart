import 'profile_api.dart';
import 'profile_models.dart';

class ProfileRepository {
  final ProfileApi _api;

  ProfileRepository(this._api);

  Future<ProfileResponse> getProfile() => _api.getProfile();
}
