import 'package:google_sign_in/google_sign_in.dart';
import 'token_storage.dart';

/// Web Client ID from Google Cloud Console, passed via --dart-define
const String _webClientId = String.fromEnvironment(
  'GOOGLE_WEB_CLIENT_ID',
  defaultValue: '',
);

/// Google Sign-In wrapper and auth service
class AuthService {
  final GoogleSignIn _googleSignIn;
  final TokenStorage _tokenStorage;

  AuthService({GoogleSignIn? googleSignIn, TokenStorage? tokenStorage})
    : _googleSignIn =
          googleSignIn ??
          GoogleSignIn(
            scopes: ['email', 'profile'],
            // serverClientId is required to get ID token for backend verification
            // Must be the WEB client ID (not Android client ID)
            serverClientId: _webClientId.isNotEmpty ? _webClientId : null,
          ),
      _tokenStorage = tokenStorage ?? TokenStorage();

  TokenStorage get tokenStorage => _tokenStorage;

  /// Sign in with Google
  /// Returns the Google ID token for backend exchange
  Future<String?> signInWithGoogle() async {
    final account = await _googleSignIn.signIn();
    if (account == null) return null;

    final auth = await account.authentication;
    return auth.idToken;
  }

  /// Try silent sign in (for session restoration)
  Future<String?> signInSilently() async {
    try {
      final account = await _googleSignIn.signInSilently();
      if (account == null) return null;

      final auth = await account.authentication;
      return auth.idToken;
    } catch (e) {
      return null;
    }
  }

  /// Sign out
  Future<void> signOut() async {
    await Future.wait([_googleSignIn.signOut(), _tokenStorage.clearTokens()]);
  }

  /// Get current Google user (if signed in)
  GoogleSignInAccount? get currentUser => _googleSignIn.currentUser;

  /// Check if user has valid session
  Future<bool> hasValidSession() async {
    return await _tokenStorage.hasTokens();
  }
}
