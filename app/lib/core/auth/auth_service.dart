import 'package:google_sign_in/google_sign_in.dart';
import 'token_storage.dart';

/// Google Sign-In wrapper and auth service
class AuthService {
  final GoogleSignIn _googleSignIn;
  final TokenStorage _tokenStorage;

  AuthService({GoogleSignIn? googleSignIn, TokenStorage? tokenStorage})
    : _googleSignIn =
          googleSignIn ?? GoogleSignIn(scopes: ['email', 'profile']),
      _tokenStorage = tokenStorage ?? TokenStorage();

  TokenStorage get tokenStorage => _tokenStorage;

  /// Sign in with Google
  /// Returns the Google ID token for backend exchange
  Future<String?> signInWithGoogle() async {
    try {
      final account = await _googleSignIn.signIn();
      if (account == null) return null;

      final auth = await account.authentication;
      return auth.idToken;
    } catch (e) {
      rethrow;
    }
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
