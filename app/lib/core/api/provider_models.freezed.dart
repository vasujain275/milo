// coverage:ignore-file
// GENERATED CODE - DO NOT MODIFY BY HAND
// ignore_for_file: type=lint
// ignore_for_file: unused_element, deprecated_member_use, deprecated_member_use_from_same_package, use_function_type_syntax_for_parameters, unnecessary_const, avoid_init_to_null, invalid_override_different_default_values_named, prefer_expression_function_bodies, annotate_overrides, invalid_annotation_target, unnecessary_question_mark

part of 'provider_models.dart';

// **************************************************************************
// FreezedGenerator
// **************************************************************************

T _$identity<T>(T value) => value;

final _privateConstructorUsedError = UnsupportedError(
  'It seems like you constructed your class using `MyClass._()`. This constructor is only meant to be used by freezed and you are not supposed to need it nor use it.\nPlease check the documentation here for more information: https://github.com/rrousselGit/freezed#adding-getters-and-methods-to-our-models',
);

AuthUrlResponse _$AuthUrlResponseFromJson(Map<String, dynamic> json) {
  return _AuthUrlResponse.fromJson(json);
}

/// @nodoc
mixin _$AuthUrlResponse {
  @JsonKey(name: 'auth_url')
  String get authUrl => throw _privateConstructorUsedError;
  String get state => throw _privateConstructorUsedError;

  /// Serializes this AuthUrlResponse to a JSON map.
  Map<String, dynamic> toJson() => throw _privateConstructorUsedError;

  /// Create a copy of AuthUrlResponse
  /// with the given fields replaced by the non-null parameter values.
  @JsonKey(includeFromJson: false, includeToJson: false)
  $AuthUrlResponseCopyWith<AuthUrlResponse> get copyWith =>
      throw _privateConstructorUsedError;
}

/// @nodoc
abstract class $AuthUrlResponseCopyWith<$Res> {
  factory $AuthUrlResponseCopyWith(
    AuthUrlResponse value,
    $Res Function(AuthUrlResponse) then,
  ) = _$AuthUrlResponseCopyWithImpl<$Res, AuthUrlResponse>;
  @useResult
  $Res call({@JsonKey(name: 'auth_url') String authUrl, String state});
}

/// @nodoc
class _$AuthUrlResponseCopyWithImpl<$Res, $Val extends AuthUrlResponse>
    implements $AuthUrlResponseCopyWith<$Res> {
  _$AuthUrlResponseCopyWithImpl(this._value, this._then);

  // ignore: unused_field
  final $Val _value;
  // ignore: unused_field
  final $Res Function($Val) _then;

  /// Create a copy of AuthUrlResponse
  /// with the given fields replaced by the non-null parameter values.
  @pragma('vm:prefer-inline')
  @override
  $Res call({Object? authUrl = null, Object? state = null}) {
    return _then(
      _value.copyWith(
            authUrl: null == authUrl
                ? _value.authUrl
                : authUrl // ignore: cast_nullable_to_non_nullable
                      as String,
            state: null == state
                ? _value.state
                : state // ignore: cast_nullable_to_non_nullable
                      as String,
          )
          as $Val,
    );
  }
}

/// @nodoc
abstract class _$$AuthUrlResponseImplCopyWith<$Res>
    implements $AuthUrlResponseCopyWith<$Res> {
  factory _$$AuthUrlResponseImplCopyWith(
    _$AuthUrlResponseImpl value,
    $Res Function(_$AuthUrlResponseImpl) then,
  ) = __$$AuthUrlResponseImplCopyWithImpl<$Res>;
  @override
  @useResult
  $Res call({@JsonKey(name: 'auth_url') String authUrl, String state});
}

/// @nodoc
class __$$AuthUrlResponseImplCopyWithImpl<$Res>
    extends _$AuthUrlResponseCopyWithImpl<$Res, _$AuthUrlResponseImpl>
    implements _$$AuthUrlResponseImplCopyWith<$Res> {
  __$$AuthUrlResponseImplCopyWithImpl(
    _$AuthUrlResponseImpl _value,
    $Res Function(_$AuthUrlResponseImpl) _then,
  ) : super(_value, _then);

  /// Create a copy of AuthUrlResponse
  /// with the given fields replaced by the non-null parameter values.
  @pragma('vm:prefer-inline')
  @override
  $Res call({Object? authUrl = null, Object? state = null}) {
    return _then(
      _$AuthUrlResponseImpl(
        authUrl: null == authUrl
            ? _value.authUrl
            : authUrl // ignore: cast_nullable_to_non_nullable
                  as String,
        state: null == state
            ? _value.state
            : state // ignore: cast_nullable_to_non_nullable
                  as String,
      ),
    );
  }
}

/// @nodoc
@JsonSerializable()
class _$AuthUrlResponseImpl implements _AuthUrlResponse {
  const _$AuthUrlResponseImpl({
    @JsonKey(name: 'auth_url') required this.authUrl,
    required this.state,
  });

  factory _$AuthUrlResponseImpl.fromJson(Map<String, dynamic> json) =>
      _$$AuthUrlResponseImplFromJson(json);

  @override
  @JsonKey(name: 'auth_url')
  final String authUrl;
  @override
  final String state;

  @override
  String toString() {
    return 'AuthUrlResponse(authUrl: $authUrl, state: $state)';
  }

  @override
  bool operator ==(Object other) {
    return identical(this, other) ||
        (other.runtimeType == runtimeType &&
            other is _$AuthUrlResponseImpl &&
            (identical(other.authUrl, authUrl) || other.authUrl == authUrl) &&
            (identical(other.state, state) || other.state == state));
  }

  @JsonKey(includeFromJson: false, includeToJson: false)
  @override
  int get hashCode => Object.hash(runtimeType, authUrl, state);

  /// Create a copy of AuthUrlResponse
  /// with the given fields replaced by the non-null parameter values.
  @JsonKey(includeFromJson: false, includeToJson: false)
  @override
  @pragma('vm:prefer-inline')
  _$$AuthUrlResponseImplCopyWith<_$AuthUrlResponseImpl> get copyWith =>
      __$$AuthUrlResponseImplCopyWithImpl<_$AuthUrlResponseImpl>(
        this,
        _$identity,
      );

  @override
  Map<String, dynamic> toJson() {
    return _$$AuthUrlResponseImplToJson(this);
  }
}

abstract class _AuthUrlResponse implements AuthUrlResponse {
  const factory _AuthUrlResponse({
    @JsonKey(name: 'auth_url') required final String authUrl,
    required final String state,
  }) = _$AuthUrlResponseImpl;

  factory _AuthUrlResponse.fromJson(Map<String, dynamic> json) =
      _$AuthUrlResponseImpl.fromJson;

  @override
  @JsonKey(name: 'auth_url')
  String get authUrl;
  @override
  String get state;

  /// Create a copy of AuthUrlResponse
  /// with the given fields replaced by the non-null parameter values.
  @override
  @JsonKey(includeFromJson: false, includeToJson: false)
  _$$AuthUrlResponseImplCopyWith<_$AuthUrlResponseImpl> get copyWith =>
      throw _privateConstructorUsedError;
}

ProviderConnection _$ProviderConnectionFromJson(Map<String, dynamic> json) {
  return _ProviderConnection.fromJson(json);
}

/// @nodoc
mixin _$ProviderConnection {
  String get provider => throw _privateConstructorUsedError;
  String get username => throw _privateConstructorUsedError;
  @JsonKey(name: 'connected_at')
  DateTime get connectedAt => throw _privateConstructorUsedError;
  @JsonKey(name: 'expires_at')
  DateTime? get expiresAt => throw _privateConstructorUsedError;

  /// Serializes this ProviderConnection to a JSON map.
  Map<String, dynamic> toJson() => throw _privateConstructorUsedError;

  /// Create a copy of ProviderConnection
  /// with the given fields replaced by the non-null parameter values.
  @JsonKey(includeFromJson: false, includeToJson: false)
  $ProviderConnectionCopyWith<ProviderConnection> get copyWith =>
      throw _privateConstructorUsedError;
}

/// @nodoc
abstract class $ProviderConnectionCopyWith<$Res> {
  factory $ProviderConnectionCopyWith(
    ProviderConnection value,
    $Res Function(ProviderConnection) then,
  ) = _$ProviderConnectionCopyWithImpl<$Res, ProviderConnection>;
  @useResult
  $Res call({
    String provider,
    String username,
    @JsonKey(name: 'connected_at') DateTime connectedAt,
    @JsonKey(name: 'expires_at') DateTime? expiresAt,
  });
}

/// @nodoc
class _$ProviderConnectionCopyWithImpl<$Res, $Val extends ProviderConnection>
    implements $ProviderConnectionCopyWith<$Res> {
  _$ProviderConnectionCopyWithImpl(this._value, this._then);

  // ignore: unused_field
  final $Val _value;
  // ignore: unused_field
  final $Res Function($Val) _then;

  /// Create a copy of ProviderConnection
  /// with the given fields replaced by the non-null parameter values.
  @pragma('vm:prefer-inline')
  @override
  $Res call({
    Object? provider = null,
    Object? username = null,
    Object? connectedAt = null,
    Object? expiresAt = freezed,
  }) {
    return _then(
      _value.copyWith(
            provider: null == provider
                ? _value.provider
                : provider // ignore: cast_nullable_to_non_nullable
                      as String,
            username: null == username
                ? _value.username
                : username // ignore: cast_nullable_to_non_nullable
                      as String,
            connectedAt: null == connectedAt
                ? _value.connectedAt
                : connectedAt // ignore: cast_nullable_to_non_nullable
                      as DateTime,
            expiresAt: freezed == expiresAt
                ? _value.expiresAt
                : expiresAt // ignore: cast_nullable_to_non_nullable
                      as DateTime?,
          )
          as $Val,
    );
  }
}

/// @nodoc
abstract class _$$ProviderConnectionImplCopyWith<$Res>
    implements $ProviderConnectionCopyWith<$Res> {
  factory _$$ProviderConnectionImplCopyWith(
    _$ProviderConnectionImpl value,
    $Res Function(_$ProviderConnectionImpl) then,
  ) = __$$ProviderConnectionImplCopyWithImpl<$Res>;
  @override
  @useResult
  $Res call({
    String provider,
    String username,
    @JsonKey(name: 'connected_at') DateTime connectedAt,
    @JsonKey(name: 'expires_at') DateTime? expiresAt,
  });
}

/// @nodoc
class __$$ProviderConnectionImplCopyWithImpl<$Res>
    extends _$ProviderConnectionCopyWithImpl<$Res, _$ProviderConnectionImpl>
    implements _$$ProviderConnectionImplCopyWith<$Res> {
  __$$ProviderConnectionImplCopyWithImpl(
    _$ProviderConnectionImpl _value,
    $Res Function(_$ProviderConnectionImpl) _then,
  ) : super(_value, _then);

  /// Create a copy of ProviderConnection
  /// with the given fields replaced by the non-null parameter values.
  @pragma('vm:prefer-inline')
  @override
  $Res call({
    Object? provider = null,
    Object? username = null,
    Object? connectedAt = null,
    Object? expiresAt = freezed,
  }) {
    return _then(
      _$ProviderConnectionImpl(
        provider: null == provider
            ? _value.provider
            : provider // ignore: cast_nullable_to_non_nullable
                  as String,
        username: null == username
            ? _value.username
            : username // ignore: cast_nullable_to_non_nullable
                  as String,
        connectedAt: null == connectedAt
            ? _value.connectedAt
            : connectedAt // ignore: cast_nullable_to_non_nullable
                  as DateTime,
        expiresAt: freezed == expiresAt
            ? _value.expiresAt
            : expiresAt // ignore: cast_nullable_to_non_nullable
                  as DateTime?,
      ),
    );
  }
}

/// @nodoc
@JsonSerializable()
class _$ProviderConnectionImpl implements _ProviderConnection {
  const _$ProviderConnectionImpl({
    required this.provider,
    required this.username,
    @JsonKey(name: 'connected_at') required this.connectedAt,
    @JsonKey(name: 'expires_at') this.expiresAt,
  });

  factory _$ProviderConnectionImpl.fromJson(Map<String, dynamic> json) =>
      _$$ProviderConnectionImplFromJson(json);

  @override
  final String provider;
  @override
  final String username;
  @override
  @JsonKey(name: 'connected_at')
  final DateTime connectedAt;
  @override
  @JsonKey(name: 'expires_at')
  final DateTime? expiresAt;

  @override
  String toString() {
    return 'ProviderConnection(provider: $provider, username: $username, connectedAt: $connectedAt, expiresAt: $expiresAt)';
  }

  @override
  bool operator ==(Object other) {
    return identical(this, other) ||
        (other.runtimeType == runtimeType &&
            other is _$ProviderConnectionImpl &&
            (identical(other.provider, provider) ||
                other.provider == provider) &&
            (identical(other.username, username) ||
                other.username == username) &&
            (identical(other.connectedAt, connectedAt) ||
                other.connectedAt == connectedAt) &&
            (identical(other.expiresAt, expiresAt) ||
                other.expiresAt == expiresAt));
  }

  @JsonKey(includeFromJson: false, includeToJson: false)
  @override
  int get hashCode =>
      Object.hash(runtimeType, provider, username, connectedAt, expiresAt);

  /// Create a copy of ProviderConnection
  /// with the given fields replaced by the non-null parameter values.
  @JsonKey(includeFromJson: false, includeToJson: false)
  @override
  @pragma('vm:prefer-inline')
  _$$ProviderConnectionImplCopyWith<_$ProviderConnectionImpl> get copyWith =>
      __$$ProviderConnectionImplCopyWithImpl<_$ProviderConnectionImpl>(
        this,
        _$identity,
      );

  @override
  Map<String, dynamic> toJson() {
    return _$$ProviderConnectionImplToJson(this);
  }
}

abstract class _ProviderConnection implements ProviderConnection {
  const factory _ProviderConnection({
    required final String provider,
    required final String username,
    @JsonKey(name: 'connected_at') required final DateTime connectedAt,
    @JsonKey(name: 'expires_at') final DateTime? expiresAt,
  }) = _$ProviderConnectionImpl;

  factory _ProviderConnection.fromJson(Map<String, dynamic> json) =
      _$ProviderConnectionImpl.fromJson;

  @override
  String get provider;
  @override
  String get username;
  @override
  @JsonKey(name: 'connected_at')
  DateTime get connectedAt;
  @override
  @JsonKey(name: 'expires_at')
  DateTime? get expiresAt;

  /// Create a copy of ProviderConnection
  /// with the given fields replaced by the non-null parameter values.
  @override
  @JsonKey(includeFromJson: false, includeToJson: false)
  _$$ProviderConnectionImplCopyWith<_$ProviderConnectionImpl> get copyWith =>
      throw _privateConstructorUsedError;
}
