import 'package:freezed_annotation/freezed_annotation.dart';

part 'provider_models.freezed.dart';
part 'provider_models.g.dart';

/// Supported provider types
enum ProviderType {
  @JsonValue('anilist')
  anilist,
  @JsonValue('trakt')
  trakt,
}

@freezed
class AuthUrlResponse with _$AuthUrlResponse {
  const factory AuthUrlResponse({
    @JsonKey(name: 'auth_url') required String authUrl,
    required String state,
  }) = _AuthUrlResponse;

  factory AuthUrlResponse.fromJson(Map<String, dynamic> json) =>
      _$AuthUrlResponseFromJson(json);
}

@freezed
class ProviderConnection with _$ProviderConnection {
  const factory ProviderConnection({
    required String provider,
    required String username,
    @JsonKey(name: 'connected_at') required DateTime connectedAt,
    @JsonKey(name: 'expires_at') DateTime? expiresAt,
  }) = _ProviderConnection;

  factory ProviderConnection.fromJson(Map<String, dynamic> json) =>
      _$ProviderConnectionFromJson(json);
}
