import 'package:flutter_riverpod/flutter_riverpod.dart';
import '../core/api/api_client.dart';
import '../core/api/auth_api.dart';
import '../core/auth/auth_service.dart';
import '../core/auth/auth_state.dart';
import '../core/auth/token_storage.dart';

/// Token storage provider
final tokenStorageProvider = Provider<TokenStorage>((ref) {
  return TokenStorage();
});

/// API client provider
final apiClientProvider = Provider<ApiClient>((ref) {
  final tokenStorage = ref.watch(tokenStorageProvider);
  return ApiClient(tokenStorage: tokenStorage);
});

/// Auth API provider
final authApiProvider = Provider<AuthApi>((ref) {
  final client = ref.watch(apiClientProvider);
  return AuthApi(client);
});

/// Auth service provider (Google Sign-In)
final authServiceProvider = Provider<AuthService>((ref) {
  final tokenStorage = ref.watch(tokenStorageProvider);
  return AuthService(tokenStorage: tokenStorage);
});

/// Auth state notifier
class AuthNotifier extends AsyncNotifier<AuthState> {
  @override
  Future<AuthState> build() async {
    final tokenStorage = ref.watch(tokenStorageProvider);

    // Check for existing session
    final hasTokens = await tokenStorage.hasTokens();
    if (hasTokens) {
      // Try to refresh and get user info
      try {
        final authApi = ref.read(authApiProvider);
        final refreshToken = await tokenStorage.getRefreshToken();
        if (refreshToken != null) {
          final response = await authApi.refresh(refreshToken);
          await tokenStorage.saveTokens(
            accessToken: response.accessToken,
            refreshToken: response.refreshToken,
          );
          return AuthState.authenticated(
            user: response.user,
            accessToken: response.accessToken,
          );
        }
      } catch (e) {
        // Refresh failed, clear tokens and show login
        await tokenStorage.clearTokens();
      }
    }

    return const AuthState.unauthenticated();
  }

  Future<void> signInWithGoogle() async {
    state = const AsyncValue.data(AuthState.loading());

    try {
      final authService = ref.read(authServiceProvider);
      final authApi = ref.read(authApiProvider);
      final tokenStorage = ref.read(tokenStorageProvider);

      // 1. Get Google ID token
      final idToken = await authService.signInWithGoogle();
      if (idToken == null) {
        state = const AsyncValue.data(AuthState.unauthenticated());
        return;
      }

      // 2. Exchange with backend
      final response = await authApi.googleAuth(idToken: idToken);

      // 3. Store tokens
      await tokenStorage.saveTokens(
        accessToken: response.accessToken,
        refreshToken: response.refreshToken,
      );

      // 4. Update state with authenticated user
      state = AsyncValue.data(
        AuthState.authenticated(
          user: response.user,
          accessToken: response.accessToken,
        ),
      );
    } on Exception catch (e) {
      state = AsyncValue.data(AuthState.error(e.toString()));
    }
  }

  Future<void> signOut() async {
    try {
      final authApi = ref.read(authApiProvider);
      final authService = ref.read(authServiceProvider);

      // Logout from backend (ignore errors - we're logging out anyway)
      try {
        await authApi.logout();
      } catch (_) {}

      // Clear local state
      await authService.signOut();
    } finally {
      state = const AsyncValue.data(AuthState.unauthenticated());
    }
  }
}

/// Auth state provider
final authProvider = AsyncNotifierProvider<AuthNotifier, AuthState>(() {
  return AuthNotifier();
});
