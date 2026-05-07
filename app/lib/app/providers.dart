import 'package:dio/dio.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../core/api/api_client.dart';
import '../core/api/auth_api.dart';
import '../core/api/provider_api.dart';
import '../core/api/provider_models.dart';
import '../core/auth/auth_service.dart';
import '../core/auth/auth_state.dart';
import '../core/auth/token_storage.dart';
import '../core/cache/cache_store.dart';
import 'shell/connection_indicator.dart';
import '../features/profile/data/profile_api.dart';
import '../features/profile/data/profile_repository.dart';
import '../features/profile/data/profile_models.dart';

void _setConnectionStatus(Ref ref, ConnectionStatus status) {
  ref.read(connectionStatusProvider.notifier).state = status;
}

void _markConnectionConnecting(Ref ref) {
  _setConnectionStatus(ref, ConnectionStatus.connecting);
}

void _markConnectionConnected(Ref ref) {
  _setConnectionStatus(ref, ConnectionStatus.connected);
}

void _markConnectionDisconnected(Ref ref) {
  _setConnectionStatus(ref, ConnectionStatus.disconnected);
}

void _updateConnectionStatusForError(Ref ref, Object error) {
  if (error is DioException) {
    if (error.isNetworkFailure) {
      _markConnectionDisconnected(ref);
    } else {
      _markConnectionConnected(ref);
    }
  }
}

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

/// Offline cache cleanup used during sign-out.
final clearAllOfflineCacheProvider = Provider<Future<void> Function()>((ref) {
  return clearAllOfflineCache;
});

/// Auth state notifier
class AuthNotifier extends AsyncNotifier<AuthState> {
  @override
  Future<AuthState> build() async {
    final tokenStorage = ref.watch(tokenStorageProvider);
    final authApi = ref.read(authApiProvider);

    // Build must stay side-effect free. Connection status is updated by
    // explicit user/API actions, not while Riverpod initializes providers.
    final hasTokens = await tokenStorage.hasTokens();
    if (hasTokens) {
      // Try to refresh and get user info.
      try {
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
      } on DioException catch (e) {
        if (e.isAuthFailure) {
          await tokenStorage.clearTokens();
        }
      } catch (_) {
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
      _markConnectionConnecting(ref);
      final response = await authApi.googleAuth(idToken: idToken);

      // 3. Store tokens
      await tokenStorage.saveTokens(
        accessToken: response.accessToken,
        refreshToken: response.refreshToken,
      );
      _markConnectionConnected(ref);

      // 4. Update state with authenticated user
      state = AsyncValue.data(
        AuthState.authenticated(
          user: response.user,
          accessToken: response.accessToken,
        ),
      );
    } on DioException catch (e) {
      _updateConnectionStatusForError(ref, e);
      state = AsyncValue.data(AuthState.error(e.userMessage));
    } catch (_) {
      _markConnectionConnected(ref);
      state = const AsyncValue.data(
        AuthState.error('Sign-in failed. Please try again.'),
      );
    }
  }

  Future<void> signOut() async {
    try {
      final authApi = ref.read(authApiProvider);
      final authService = ref.read(authServiceProvider);
      final clearAllOfflineCache = ref.read(clearAllOfflineCacheProvider);

      // Logout from backend (ignore errors - we're logging out anyway)
      try {
        _markConnectionConnecting(ref);
        await authApi.logout();
        _markConnectionConnected(ref);
      } on DioException catch (e) {
        _updateConnectionStatusForError(ref, e);
      } catch (_) {}

      // Clear local state
      try {
        await authService.signOut();
      } finally {
        try {
          await clearAllOfflineCache();
        } catch (_) {}
      }
    } finally {
      state = const AsyncValue.data(AuthState.unauthenticated());
    }
  }
}

/// Auth state provider
final authProvider = AsyncNotifierProvider<AuthNotifier, AuthState>(() {
  return AuthNotifier();
});

/// Provider API provider
final providerApiProvider = Provider<ProviderApi>((ref) {
  final client = ref.watch(apiClientProvider);
  return ProviderApi(client);
});

final profileApiProvider = Provider<ProfileApi>((ref) {
  final client = ref.watch(apiClientProvider);
  return ProfileApi(client);
});

final profileRepositoryProvider = Provider<ProfileRepository>((ref) {
  final api = ref.watch(profileApiProvider);
  return ProfileRepository(api);
});

class ProfileScreenState {
  final ProfileResponse? profile;
  final bool isLoading;
  final bool isRefreshing;
  final bool isStale;
  final String? error;

  const ProfileScreenState({
    this.profile,
    this.isLoading = false,
    this.isRefreshing = false,
    this.isStale = false,
    this.error,
  });

  ProfileScreenState copyWith({
    ProfileResponse? profile,
    bool? isLoading,
    bool? isRefreshing,
    bool? isStale,
    String? error,
  }) {
    return ProfileScreenState(
      profile: profile ?? this.profile,
      isLoading: isLoading ?? this.isLoading,
      isRefreshing: isRefreshing ?? this.isRefreshing,
      isStale: isStale ?? this.isStale,
      error: error,
    );
  }
}

class ProfileScreenNotifier extends AsyncNotifier<ProfileScreenState> {
  @override
  Future<ProfileScreenState> build() async {
    final repo = ref.read(profileRepositoryProvider);

    // Build must stay side-effect free. Refresh actions update connection
    // status after initialization.
    final snapshot = await repo.getProfile();
    return ProfileScreenState(
      profile: snapshot.profile,
      isStale: snapshot.isStale,
    );
  }

  Future<void> refresh() async {
    final currentState = state.valueOrNull;
    if (currentState?.profile != null) {
      state = AsyncValue.data(
        currentState!.copyWith(isRefreshing: true, error: null),
      );
    } else {
      state = const AsyncValue.loading();
    }

    _markConnectionConnecting(ref);
    try {
      final repo = ref.read(profileRepositoryProvider);
      final snapshot = await repo.getProfile();
      _markConnectionConnected(ref);
      state = AsyncValue.data(
        ProfileScreenState(
          profile: snapshot.profile,
          isStale: snapshot.isStale,
        ),
      );
    } on DioException catch (e) {
      _updateConnectionStatusForError(ref, e);
      if (currentState?.profile != null) {
        state = AsyncValue.data(
          currentState!.copyWith(
            isRefreshing: false,
            isStale: true,
            error: null,
          ),
        );
        return;
      }
      state = AsyncValue.error(e, StackTrace.current);
    } catch (e) {
      _markConnectionConnected(ref);
      if (currentState?.profile != null) {
        state = AsyncValue.data(
          currentState!.copyWith(isRefreshing: false, error: null),
        );
        return;
      }
      state = AsyncValue.error(e, StackTrace.current);
    }
  }
}

final profileScreenProvider =
    AsyncNotifierProvider<ProfileScreenNotifier, ProfileScreenState>(() {
      return ProfileScreenNotifier();
    });

const _providerConnectionsUnset = Object();

/// Provider connections state
class ProviderConnectionsState {
  final List<ProviderConnection> connections;
  final bool isLoading;
  final String? error;
  final String?
  connectingProvider; // which provider is currently being connected

  const ProviderConnectionsState({
    this.connections = const [],
    this.isLoading = false,
    this.error,
    this.connectingProvider,
  });

  ProviderConnectionsState copyWith({
    List<ProviderConnection>? connections,
    bool? isLoading,
    Object? error = _providerConnectionsUnset,
    Object? connectingProvider = _providerConnectionsUnset,
  }) {
    return ProviderConnectionsState(
      connections: connections ?? this.connections,
      isLoading: isLoading ?? this.isLoading,
      error: identical(error, _providerConnectionsUnset)
          ? this.error
          : error as String?,
      connectingProvider:
          identical(connectingProvider, _providerConnectionsUnset)
          ? this.connectingProvider
          : connectingProvider as String?,
    );
  }

  bool isConnected(String provider) =>
      connections.any((c) => c.provider == provider);
}

/// Provider connections notifier
class ProviderConnectionsNotifier
    extends AsyncNotifier<ProviderConnectionsState> {
  String? _pendingState;

  @override
  Future<ProviderConnectionsState> build() async {
    // Keep build side-effect free; connection status updates happen in actions.
    try {
      final api = ref.read(providerApiProvider);
      final connections = await api.listConnections();
      return ProviderConnectionsState(connections: connections);
    } on DioException catch (e) {
      return ProviderConnectionsState(error: e.userMessage);
    } catch (_) {
      return const ProviderConnectionsState(
        error: 'Could not load provider connections.',
      );
    }
  }

  /// Start OAuth flow and get auth URL
  /// Returns the auth URL to open in WebView
  /// Stores state for verification
  Future<String?> startOAuthFlow(String provider) async {
    try {
      // Ensure state is loaded, use empty state as fallback
      final currentState = state.valueOrNull ?? ProviderConnectionsState();

      state = AsyncValue.data(
        currentState.copyWith(
          isLoading: true,
          connectingProvider: provider,
          error: null,
        ),
      );
      _markConnectionConnecting(ref);

      final api = ref.read(providerApiProvider);
      final response = await api.getAuthUrl(provider);

      // Store state for verification in callback
      _pendingState = response.state;
      _markConnectionConnected(ref);

      state = AsyncValue.data(
        (state.valueOrNull ?? currentState).copyWith(isLoading: false),
      );

      return response.authUrl;
    } on DioException catch (e) {
      _updateConnectionStatusForError(ref, e);
      final currentState = state.valueOrNull ?? ProviderConnectionsState();
      state = AsyncValue.data(
        currentState.copyWith(
          isLoading: false,
          connectingProvider: null,
          error: e.userMessage,
        ),
      );
      return null;
    } catch (_) {
      _markConnectionConnected(ref);
      final currentState = state.valueOrNull ?? ProviderConnectionsState();
      state = AsyncValue.data(
        currentState.copyWith(
          isLoading: false,
          connectingProvider: null,
          error: 'Could not start provider connection. Please try again.',
        ),
      );
      return null;
    }
  }

  /// Complete OAuth flow after callback
  /// Exchanges code for tokens via API
  /// Updates connections state
  Future<void> completeOAuthFlow(
    String provider,
    String code,
    String receivedState,
  ) async {
    try {
      // Verify state matches
      if (_pendingState != receivedState) {
        throw Exception('Invalid OAuth state');
      }

      final currentState = state.valueOrNull ?? ProviderConnectionsState();
      state = AsyncValue.data(
        currentState.copyWith(isLoading: true, error: null),
      );
      _markConnectionConnecting(ref);

      final api = ref.read(providerApiProvider);
      await api.exchangeCode(provider, code, receivedState);

      // Clear pending state
      _pendingState = null;

      // Refresh connections list
      final connections = await api.listConnections();
      _markConnectionConnected(ref);

      state = AsyncValue.data(
        ProviderConnectionsState(
          connections: connections,
          isLoading: false,
          connectingProvider: null,
        ),
      );
    } on DioException catch (e) {
      _updateConnectionStatusForError(ref, e);
      final currentState = state.valueOrNull ?? ProviderConnectionsState();
      state = AsyncValue.data(
        currentState.copyWith(
          isLoading: false,
          connectingProvider: null,
          error: e.userMessage,
        ),
      );
      rethrow;
    } catch (_) {
      _markConnectionConnected(ref);
      final currentState = state.valueOrNull ?? ProviderConnectionsState();
      state = AsyncValue.data(
        currentState.copyWith(
          isLoading: false,
          connectingProvider: null,
          error: 'Could not complete provider connection. Please try again.',
        ),
      );
      rethrow;
    }
  }

  /// Disconnect a provider
  /// Calls API to disconnect and updates connections state
  Future<void> disconnect(String provider) async {
    try {
      final currentState = state.valueOrNull ?? ProviderConnectionsState();
      state = AsyncValue.data(
        currentState.copyWith(isLoading: true, error: null),
      );
      _markConnectionConnecting(ref);

      final api = ref.read(providerApiProvider);
      await api.disconnect(provider);

      // Refresh connections list
      final connections = await api.listConnections();
      _markConnectionConnected(ref);

      state = AsyncValue.data(
        ProviderConnectionsState(connections: connections, isLoading: false),
      );
    } on DioException catch (e) {
      _updateConnectionStatusForError(ref, e);
      final currentState = state.valueOrNull ?? ProviderConnectionsState();
      state = AsyncValue.data(
        currentState.copyWith(isLoading: false, error: e.userMessage),
      );
      rethrow;
    } catch (_) {
      _markConnectionConnected(ref);
      final currentState = state.valueOrNull ?? ProviderConnectionsState();
      state = AsyncValue.data(
        currentState.copyWith(
          isLoading: false,
          error: 'Could not disconnect provider. Please try again.',
        ),
      );
      rethrow;
    }
  }

  /// Refresh connections list from API
  Future<void> refresh() async {
    try {
      final currentState = state.valueOrNull ?? ProviderConnectionsState();
      state = AsyncValue.data(
        currentState.copyWith(isLoading: true, error: null),
      );
      _markConnectionConnecting(ref);

      final api = ref.read(providerApiProvider);
      final connections = await api.listConnections();
      _markConnectionConnected(ref);

      state = AsyncValue.data(
        ProviderConnectionsState(connections: connections, isLoading: false),
      );
    } on DioException catch (e) {
      _updateConnectionStatusForError(ref, e);
      final currentState = state.valueOrNull ?? ProviderConnectionsState();
      state = AsyncValue.data(
        currentState.copyWith(isLoading: false, error: e.userMessage),
      );
    } catch (_) {
      _markConnectionConnected(ref);
      final currentState = state.valueOrNull ?? ProviderConnectionsState();
      state = AsyncValue.data(
        currentState.copyWith(
          isLoading: false,
          error: 'Could not refresh provider connections.',
        ),
      );
    }
  }
}

/// Provider connections state provider
final providerConnectionsProvider =
    AsyncNotifierProvider<
      ProviderConnectionsNotifier,
      ProviderConnectionsState
    >(() {
      return ProviderConnectionsNotifier();
    });
