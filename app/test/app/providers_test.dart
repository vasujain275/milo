import 'package:google_sign_in/google_sign_in.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:milo/app/providers.dart';
import 'package:milo/core/api/api_client.dart';
import 'package:milo/core/api/auth_api.dart';
import 'package:milo/core/auth/auth_service.dart';
import 'package:milo/core/auth/auth_state.dart';
import 'package:milo/core/auth/token_storage.dart';

class _TestAuthNotifier extends AuthNotifier {
  @override
  Future<AuthState> build() async {
    return const AuthState.unauthenticated();
  }
}

class _FakeAuthApi extends AuthApi {
  _FakeAuthApi() : super(ApiClient(tokenStorage: TokenStorage()));

  var logoutCalled = false;

  @override
  Future<void> logout() async {
    logoutCalled = true;
  }
}

class _FakeAuthService extends AuthService {
  _FakeAuthService()
    : super(googleSignIn: GoogleSignIn(), tokenStorage: TokenStorage());

  var signOutCalled = false;

  @override
  Future<void> signOut() async {
    signOutCalled = true;
  }
}

void main() {
  test(
    'signOut clears cache best-effort and still completes when cache clear fails',
    () async {
      final authApi = _FakeAuthApi();
      final authService = _FakeAuthService();
      var clearAllOfflineCacheCalled = false;

      final container = ProviderContainer(
        overrides: [
          authProvider.overrideWith(() => _TestAuthNotifier()),
          authApiProvider.overrideWithValue(authApi),
          authServiceProvider.overrideWithValue(authService),
          clearAllOfflineCacheProvider.overrideWithValue(() async {
            clearAllOfflineCacheCalled = true;
            throw StateError('cache clear failed');
          }),
        ],
      );
      addTearDown(container.dispose);

      final notifier = container.read(authProvider.notifier);

      await expectLater(notifier.signOut(), completes);

      expect(authApi.logoutCalled, isTrue);
      expect(authService.signOutCalled, isTrue);
      expect(clearAllOfflineCacheCalled, isTrue);
      expect(
        container.read(authProvider).value,
        const AuthState.unauthenticated(),
      );
    },
  );
}
