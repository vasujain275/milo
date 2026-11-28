import 'dart:async';
import 'dart:convert';
import 'dart:math';

import 'package:crypto/crypto.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:url_launcher/url_launcher.dart';

import '../../../core/auth/token_storage.dart';
import '../data/instance_api.dart';

final tokenStorageProvider = Provider((ref) => TokenStorage());

final signInBrowserProvider = Provider<Future<bool> Function(Uri)>((ref) {
  return (uri) async {
    if (uri.origin != 'https://simkl.com' || uri.path != '/oauth2/authorize') {
      throw InstanceFailure.invalidHandoff;
    }
    try {
      final customTab = await supportsLaunchMode(LaunchMode.inAppBrowserView);
      return await launchUrl(
        uri,
        mode: customTab
            ? LaunchMode.inAppBrowserView
            : LaunchMode.externalApplication,
      );
    } on PlatformException {
      return false;
    }
  };
});

enum InstancePhase {
  restoring,
  restoreFailed,
  entry,
  connecting,
  signIn,
  startingSignIn,
  waitingForBrowser,
  savingSession,
  checkingSession,
  sessionUnavailable,
  signedIn,
  signingOut,
}

typedef InstanceState = ({
  InstancePhase phase,
  Uri? instance,
  bool setupRequired,
  String? role,
  Object? verifiedSession,
  String? message,
});

typedef _AttemptProof = ({String id, String verifier});

final instanceControllerProvider =
    NotifierProvider<InstanceController, InstanceState>(InstanceController.new);

class InstanceController extends Notifier<InstanceState> {
  static const _attemptLifetime = Duration(minutes: 10);
  static const _pollInterval = Duration(seconds: 2);

  late TokenStorage _storage;
  late InstanceApi _api;
  String? _token;
  _AttemptProof? _pending;
  bool _disposed = false;

  @override
  InstanceState build() {
    _storage = ref.read(tokenStorageProvider);
    ref.onDispose(() => _disposed = true);
    unawaited(Future<void>.microtask(restore));
    return (
      phase: InstancePhase.restoring,
      instance: null,
      setupRequired: false,
      role: null,
      verifiedSession: null,
      message: null,
    );
  }

  Future<void> restore() async {
    _show(InstancePhase.restoring);
    try {
      final saved = await _storage.read();
      if (_disposed) return;
      if (saved == null) {
        _show(InstancePhase.entry);
        return;
      }
      final instance = parseInstanceUrl(saved.instance.toString());
      if (instance == null) throw const FormatException();
      if (saved.token == null) {
        await connect(instance.toString());
      } else {
        _select(instance);
        _token = saved.token;
        await checkSession();
      }
    } catch (_) {
      _show(
        InstancePhase.restoreFailed,
        message: 'Could not open saved sign-in. Try again.',
      );
    }
  }

  Future<void> clearSavedSignIn() async {
    if (_disposed || state.phase != InstancePhase.restoreFailed) return;
    _show(InstancePhase.restoring);
    try {
      await _storage.clear();
    } catch (_) {
      _show(
        InstancePhase.restoreFailed,
        message: 'Could not clear saved sign-in. Try again.',
      );
      return;
    }
    if (_disposed) return;
    _token = null;
    state = (
      phase: InstancePhase.entry,
      instance: null,
      setupRequired: false,
      role: null,
      verifiedSession: null,
      message: null,
    );
  }

  Future<void> connect(String input) async {
    if (_disposed || state.phase == InstancePhase.connecting) return;
    final instance = parseInstanceUrl(input);
    if (instance == null) {
      _show(
        InstancePhase.entry,
        message: 'Enter an HTTPS server address without a path.',
      );
      return;
    }
    _select(instance);
    _show(InstancePhase.connecting);
    try {
      final setupRequired = await _api.setupRequired();
      _show(InstancePhase.signIn, setupRequired: setupRequired);
    } on InstanceFailure catch (failure) {
      _show(InstancePhase.entry, message: instanceFailureMessage(failure));
    }
  }

  void changeInstance() {
    if (_disposed || state.phase != InstancePhase.signIn) return;
    _show(InstancePhase.entry, setupRequired: false);
  }

  Future<void> signIn({String? setupCredential, String? inviteCode}) async {
    if (_disposed || state.phase != InstancePhase.signIn) return;
    if (state.setupRequired && (setupCredential?.isEmpty ?? true)) {
      _show(InstancePhase.signIn, message: 'Enter the setup credential.');
      return;
    }
    _show(InstancePhase.startingSignIn);
    final deadline = Stopwatch()..start();
    final api = _api;
    final browser = ref.read(signInBrowserProvider);
    final random = Random.secure();
    final verifier = _base64(List.generate(32, (_) => random.nextInt(256)));
    _AttemptProof? proof;
    try {
      final attempt = await api.start(
        deviceChallenge: _base64(sha256.convert(ascii.encode(verifier)).bytes),
        setupCredential: state.setupRequired ? setupCredential : null,
        inviteCode: state.setupRequired ? null : inviteCode,
      );
      proof = (id: attempt.id, verifier: verifier);
      if (_disposed) {
        await _cancel(api, proof);
        return;
      }
      _pending = proof;
      if (!await browser(attempt.authorizationUrl)) {
        throw InstanceFailure.invalidHandoff;
      }
      if (_disposed) return;
      _show(InstancePhase.waitingForBrowser);

      while (!_disposed &&
          _pending == proof &&
          deadline.elapsed < _attemptLifetime) {
        String? token;
        try {
          token = await api.complete(proof.id, proof.verifier);
          if (!_disposed && _pending == proof && state.message != null) {
            _show(InstancePhase.waitingForBrowser);
          }
        } on InstanceFailure catch (failure) {
          if (_disposed || _pending != proof) return;
          if (failure != InstanceFailure.unavailable) rethrow;
          _show(
            InstancePhase.waitingForBrowser,
            message: 'Connection interrupted. Waiting to reconnect.',
          );
        }
        if (token != null) {
          if (_disposed || _pending != proof) {
            await _discardSession(api, token);
          } else {
            _pending = null;
            await _acceptSession(api, token);
          }
          return;
        }
        await Future<void>.delayed(_pollInterval);
      }
      if (!_disposed && _pending == proof) throw InstanceFailure.expired;
    } on InstanceFailure catch (failure) {
      if (_disposed || (proof != null && _pending != proof)) return;
      _pending = null;
      var setupRequired = state.setupRequired;
      if (setupRequired &&
          (failure == InstanceFailure.conflict ||
              failure == InstanceFailure.expired)) {
        try {
          setupRequired = await api.setupRequired();
        } on InstanceFailure {
          // Keep the previous setup status until the instance responds again.
        }
      }
      _show(
        InstancePhase.signIn,
        setupRequired: setupRequired,
        message: instanceFailureMessage(failure),
      );
      if (proof != null) await _cancel(api, proof);
    } finally {
      if (_disposed && proof != null && _pending == proof) {
        _pending = null;
        await _cancel(api, proof);
      }
    }
  }

  Future<void> cancelSignIn() async {
    final proof = _pending;
    if (_disposed ||
        proof == null ||
        state.phase != InstancePhase.waitingForBrowser) {
      return;
    }
    final api = _api;
    _pending = null;
    _show(InstancePhase.signIn, message: 'SIMKL sign-in canceled.');
    await _cancel(api, proof);
  }

  Future<void> checkSession() async {
    final token = _token;
    if (_disposed ||
        token == null ||
        state.phase == InstancePhase.checkingSession) {
      return;
    }
    _show(InstancePhase.checkingSession, role: state.role);
    try {
      final role = await _api.role(token);
      if (_disposed || _token != token) return;
      _show(InstancePhase.signedIn, role: role);
    } on InstanceFailure catch (failure) {
      if (_disposed || _token != token) return;
      if (failure == InstanceFailure.reauthenticate) {
        await _forgetSession(instanceFailureMessage(failure));
      } else {
        _show(
          InstancePhase.sessionUnavailable,
          message: instanceFailureMessage(failure),
        );
      }
    }
  }

  Future<T> withVerifiedSession<T>(
    Object session,
    Future<T> Function(InstanceApi api, String token) operation,
  ) async {
    final token = _token;
    if (_disposed ||
        token == null ||
        state.verifiedSession != session ||
        state.phase != InstancePhase.signedIn) {
      throw InstanceFailure.reauthenticate;
    }
    try {
      final result = await operation(_api, token);
      if (_disposed || _token != token || state.verifiedSession != session) {
        throw InstanceFailure.reauthenticate;
      }
      return result;
    } on InstanceFailure catch (failure) {
      if (failure == InstanceFailure.reauthenticate &&
          !_disposed &&
          _token == token &&
          state.verifiedSession == session) {
        await _forgetSession(instanceFailureMessage(failure));
      }
      rethrow;
    }
  }

  Future<T> administer<T>(
    Future<T> Function(InstanceApi api, String token) operation,
  ) async {
    final token = _token;
    if (_disposed || token == null || state.role != 'admin') {
      throw InstanceFailure.adminRequired;
    }
    try {
      final result = await operation(_api, token);
      if (_disposed || _token != token || state.role != 'admin') {
        throw InstanceFailure.adminRequired;
      }
      return result;
    } on InstanceFailure catch (failure) {
      if (!_disposed &&
          _token == token &&
          (failure == InstanceFailure.reauthenticate ||
              failure == InstanceFailure.adminRequired)) {
        await checkSession();
      }
      rethrow;
    }
  }

  Future<void> signOut() async {
    final token = _token;
    if (_disposed || token == null || state.phase != InstancePhase.signedIn) {
      return;
    }
    final role = state.role;
    _show(InstancePhase.signingOut, role: role);
    try {
      await _api.logout(token);
    } on InstanceFailure catch (failure) {
      if (_disposed || _token != token) return;
      _show(
        InstancePhase.signedIn,
        role: role,
        message: instanceFailureMessage(failure),
      );
      return;
    }
    if (_disposed || _token != token) return;
    await _forgetSession('Signed out of Milo.');
  }

  Future<void> _acceptSession(InstanceApi api, String token) async {
    final instance = state.instance!;
    _show(InstancePhase.savingSession);
    try {
      final role = await api.role(token);
      if (_disposed) {
        await _discardSession(api, token);
        return;
      }
      await _storage.save((instance: instance, token: token));
      _token = token;
      _show(InstancePhase.signedIn, setupRequired: false, role: role);
    } on InstanceFailure catch (failure) {
      _show(
        InstancePhase.signIn,
        setupRequired: false,
        message: instanceFailureMessage(failure),
      );
      await _discardSession(api, token);
    } catch (_) {
      _show(
        InstancePhase.signIn,
        setupRequired: false,
        message: 'Could not save sign-in on this device. Try again.',
      );
      await _discardSession(api, token);
    }
  }

  Future<void> _forgetSession(String message) async {
    if (_disposed || _token == null) return;
    final instance = state.instance!;
    _token = null;
    _show(InstancePhase.checkingSession, setupRequired: false);
    try {
      await _storage.save((instance: instance, token: null));
    } catch (_) {
      message = 'Signed out. Could not update saved sign-in on this device.';
    }
    _show(InstancePhase.signIn, setupRequired: false, message: message);
  }

  void _select(Uri instance) {
    _api = ref.read(instanceApiProvider)(instance);
    state = (
      phase: state.phase,
      instance: instance,
      setupRequired: false,
      role: null,
      verifiedSession: null,
      message: null,
    );
  }

  void _show(
    InstancePhase phase, {
    bool? setupRequired,
    String? role,
    String? message,
  }) {
    if (_disposed) return;
    final previousSession = state.role == role ? state.verifiedSession : null;
    state = (
      phase: phase,
      instance: state.instance,
      setupRequired: setupRequired ?? state.setupRequired,
      role: role,
      verifiedSession: role == null ? null : previousSession ?? Object(),
      message: message,
    );
  }

  static Future<void> _discardSession(InstanceApi api, String token) async {
    try {
      await api.logout(token);
    } on InstanceFailure {
      // The device has already discarded its credential.
    }
  }

  static Future<void> _cancel(InstanceApi api, _AttemptProof proof) async {
    try {
      await api.cancel(proof.id, proof.verifier);
    } on InstanceFailure {
      // The unclaimed attempt expires on the server.
    }
  }

  static String _base64(List<int> bytes) =>
      base64UrlEncode(bytes).replaceAll('=', '');
}

String instanceFailureMessage(InstanceFailure failure) => switch (failure) {
  InstanceFailure.unavailable =>
    'Could not reach your Milo server. Check your connection and try again.',
  InstanceFailure.unexpectedResponse =>
    'The server returned an unexpected response. Try again.',
  InstanceFailure.invalidSetup => 'The setup credential was rejected.',
  InstanceFailure.invalidHandoff =>
    'Could not start or verify the browser handoff. Try again.',
  InstanceFailure.conflict =>
    'This SIMKL account cannot sign in to this Milo instance.',
  InstanceFailure.denied =>
    'SIMKL sign-in was canceled or the browser redirect could not be verified.',
  InstanceFailure.inviteRequired =>
    'Ask your Milo admin for an invite code to join this instance.',
  InstanceFailure.inviteInvalid =>
    'The invite code is invalid. Check the code and try again.',
  InstanceFailure.inviteExpired =>
    'This invite expired. Ask your admin for a new code.',
  InstanceFailure.inviteUsed => 'This invite has already been used. Sign in if you already joined, or ask your admin for a new code.',
  InstanceFailure.inviteRevoked =>
    'This invite was revoked. Ask your admin for a new code.',
  InstanceFailure.adminRequired =>
    'An instance admin is required to manage invites and members.',
  InstanceFailure.expired => 'SIMKL sign-in expired. Try again.',
  InstanceFailure.reauthenticate =>
    'Your session ended. Sign in with SIMKL again.',
};
