// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'provider_models.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

_$AuthUrlResponseImpl _$$AuthUrlResponseImplFromJson(
  Map<String, dynamic> json,
) => _$AuthUrlResponseImpl(
  authUrl: json['auth_url'] as String,
  state: json['state'] as String,
);

Map<String, dynamic> _$$AuthUrlResponseImplToJson(
  _$AuthUrlResponseImpl instance,
) => <String, dynamic>{'auth_url': instance.authUrl, 'state': instance.state};

_$ProviderConnectionImpl _$$ProviderConnectionImplFromJson(
  Map<String, dynamic> json,
) => _$ProviderConnectionImpl(
  provider: json['provider'] as String,
  username: json['username'] as String,
  connectedAt: DateTime.parse(json['connected_at'] as String),
  expiresAt: json['expires_at'] == null
      ? null
      : DateTime.parse(json['expires_at'] as String),
);

Map<String, dynamic> _$$ProviderConnectionImplToJson(
  _$ProviderConnectionImpl instance,
) => <String, dynamic>{
  'provider': instance.provider,
  'username': instance.username,
  'connected_at': instance.connectedAt.toIso8601String(),
  'expires_at': instance.expiresAt?.toIso8601String(),
};
