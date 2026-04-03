import 'package:freezed_annotation/freezed_annotation.dart';
import 'auth_models.dart';

part 'auth_state.freezed.dart';

/// User model (alias for AuthUser for backward compatibility)
typedef User = AuthUser;

/// Authentication state
@freezed
sealed class AuthState with _$AuthState {
  const factory AuthState.initial() = AuthInitial;
  const factory AuthState.loading() = AuthLoading;
  const factory AuthState.authenticated({
    required User user,
    required String accessToken,
  }) = Authenticated;
  const factory AuthState.unauthenticated() = Unauthenticated;
  const factory AuthState.error(String message) = AuthError;
}
