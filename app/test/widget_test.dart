import 'dart:convert';

import 'package:crypto/crypto.dart';
import 'package:dio/dio.dart';
import 'package:flutter_secure_storage/flutter_secure_storage.dart';
import 'package:material_ui/material_ui.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:milo/app/app.dart';
import 'package:milo/app/theme/colors.dart';
import 'package:milo/core/auth/token_storage.dart';
import 'package:milo/features/instance/controller/instance_controller.dart';
import 'package:milo/features/instance/data/instance_api.dart';

void main() {
  setUp(() => FlutterSecureStorage.setMockInitialValues({}));
  testWidgets('Milo opens instance entry at large text scale', (tester) async {
    tester.view.devicePixelRatio = 1;
    tester.view.physicalSize = const Size(320, 540);
    tester.platformDispatcher.textScaleFactorTestValue = 2;
    addTearDown(tester.view.resetDevicePixelRatio);
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.platformDispatcher.clearTextScaleFactorTestValue);

    await tester.pumpWidget(const ProviderScope(child: MiloApp()));
    await tester.pumpAndSettle();

    final input = find.byType(TextField);
    expect(find.text('Your Milo instance'), findsOneWidget);
    expect(find.text('Instance URL'), findsOneWidget);
    expect(
      Theme.of(tester.element(input)).colorScheme.primary,
      MiloColors.primary,
    );

    tester.view.viewInsets = const FakeViewPadding(bottom: 260);
    addTearDown(tester.view.resetViewInsets);
    await tester.pumpAndSettle();
    await tester.ensureVisible(input);
    await tester.enterText(input, 'https://milo.example');
    await tester.pumpAndSettle();

    expect(find.text('https://milo.example'), findsOneWidget);
    expect(tester.takeException(), isNull);
  });

  testWidgets('setup binds browser completion to this device and logs out', (
    tester,
  ) async {
    final requests = <RequestOptions>[];
    final opened = <Uri>[];
    await _open(
      tester,
      requests,
      opened,
      (request) => switch ((request.method, request.path)) {
        ('GET', '/api/v1/instance') => (200, {'setup_required': true}),
        ('POST', '/api/v1/auth/attempts') => (201, _attempt),
        ('POST', '/api/v1/auth/attempts/attempt-one/complete') => (
          200,
          {'session_token': 'milo-session'},
        ),
        ('GET', '/api/v1/session') => (200, {'role': 'admin'}),
        ('POST', '/api/v1/session/logout') => (204, null),
        _ => throw StateError('Unexpected request'),
      },
    );

    await _connect(tester, 'http://milo.example');
    expect(
      find.text('Enter an HTTPS server address without a path.'),
      findsOneWidget,
    );
    expect(requests, isEmpty);

    await _connect(tester, 'https://milo.example');
    expect(find.text('Set up Milo'), findsOneWidget);
    await tester.enterText(find.byType(TextField), 'single-use-credential');
    await tester.tap(find.text('Continue with SIMKL'));
    await tester.pumpAndSettle();

    expect(opened, [Uri.parse(_attempt['authorization_url']!)]);
    expect(find.text('Instance Admin'), findsOneWidget);
    final start = requests[1].data as Map;
    final complete = requests[2].data as Map;
    final verifier = complete['device_verifier'] as String;
    expect(start['setup_credential'], 'single-use-credential');
    expect(
      start['device_challenge'],
      base64UrlEncode(sha256.convert(ascii.encode(verifier)).bytes)
          .replaceAll('=', ''),
    );
    expect(requests[3].headers['Authorization'], 'Bearer milo-session');
    expect(await TokenStorage().read(), (
      instance: Uri.parse('https://milo.example'),
      token: 'milo-session',
    ));

    await tester.tap(find.text('Sign out'));
    await tester.pumpAndSettle();
    expect(find.text('Signed out of Milo.'), findsOneWidget);
    expect(find.text('Setup credential'), findsNothing);
    expect(requests.last.headers['Authorization'], 'Bearer milo-session');
    expect(await TokenStorage().read(), (
      instance: Uri.parse('https://milo.example'),
      token: null,
    ));
  });

  testWidgets('cancel stops device polling and preserves its proof', (
    tester,
  ) async {
    final requests = <RequestOptions>[];
    await _open(
      tester,
      requests,
      [],
      (request) => switch ((request.method, request.path)) {
        ('GET', '/api/v1/instance') => (200, {'setup_required': false}),
        ('POST', '/api/v1/auth/attempts') => (201, _attempt),
        ('POST', '/api/v1/auth/attempts/attempt-one/complete') => (202, null),
        ('DELETE', '/api/v1/auth/attempts/attempt-one') => (204, null),
        _ => throw StateError('Unexpected request'),
      },
    );
    await _connect(tester, 'https://milo.example');
    await tester.tap(find.text('Continue with SIMKL'));
    final cancel = find.text('Cancel sign-in');
    for (var frame = 0; frame < 10 && cancel.evaluate().isEmpty; frame++) {
      await tester.pump(const Duration(milliseconds: 10));
    }
    await tester.tap(cancel);
    await tester.pump(const Duration(seconds: 3));
    await tester.pumpAndSettle();

    expect(find.text('SIMKL sign-in canceled.'), findsOneWidget);
    expect(requests.length, 4);
    expect(requests.last.data, requests[2].data);
    expect(await TokenStorage().read(), isNull);
  });

  for (final (status, error, message) in [
    (
      401,
      'attempt_binding_invalid',
      'Could not start or verify the browser handoff. Try again.',
    ),
    (
      409,
      'auth_denied',
      'SIMKL sign-in was canceled or the browser redirect could not be verified.',
    ),
    (
      409,
      'account_conflict',
      'This SIMKL account cannot sign in to this Milo instance.',
    ),
  ]) {
    testWidgets('failed handoff reports $error without saving a session', (
      tester,
    ) async {
      await _open(
        tester,
        [],
        [],
        (request) => switch ((request.method, request.path)) {
          ('GET', '/api/v1/instance') => (200, {'setup_required': false}),
          ('POST', '/api/v1/auth/attempts') => (201, _attempt),
          ('POST', '/api/v1/auth/attempts/attempt-one/complete') => (
            status,
            {'error': error},
          ),
          ('DELETE', '/api/v1/auth/attempts/attempt-one') => (204, null),
          _ => throw StateError('Unexpected request'),
        },
      );

      await _connect(tester, 'https://milo.example');
      await tester.tap(find.text('Continue with SIMKL'));
      await tester.pumpAndSettle();

      expect(find.text(message), findsOneWidget);
      expect(find.text('Continue with SIMKL'), findsOneWidget);
      expect(await TokenStorage().read(), isNull);
    });
  }

  testWidgets('offline instance keeps the address available to retry', (
    tester,
  ) async {
    var online = false;
    await _open(tester, [], [], (request) {
      expect(request.path, '/api/v1/instance');
      return online ? (200, {'setup_required': false}) : (503, null);
    });
    await _connect(tester, 'https://milo.example');
    expect(
      find.text(
        'Could not reach your Milo server. Check your connection and try again.',
      ),
      findsOneWidget,
    );
    expect(find.text('https://milo.example'), findsOneWidget);

    online = true;
    await tester.tap(find.text('Connect'));
    await tester.pumpAndSettle();
    expect(find.text('Sign in to Milo'), findsOneWidget);
  });

  testWidgets('malformed saved sign-in can be cleared independently', (
    tester,
  ) async {
    FlutterSecureStorage.setMockInitialValues({
      'milo_simkl_instance_session': 'invalid-json',
      'other-credential': 'keep',
    });
    await tester.pumpWidget(const ProviderScope(child: MiloApp()));
    await tester.pumpAndSettle();
    expect(
      find.text('Could not open saved sign-in. Try again.'),
      findsOneWidget,
    );

    await tester.tap(find.text('Clear saved sign-in'));
    await tester.pumpAndSettle();
    expect(find.text('Instance URL'), findsOneWidget);
    expect(await TokenStorage().read(), isNull);
    expect(
      await const FlutterSecureStorage().read(key: 'other-credential'),
      'keep',
    );
  });

  testWidgets('revoked saved session removes the token and requests sign-in', (
    tester,
  ) async {
    await TokenStorage().save((
      instance: Uri.parse('https://milo.example'),
      token: 'revoked-session',
    ));
    final requests = <RequestOptions>[];
    await _open(
      tester,
      requests,
      [],
      (request) => request.path == '/api/v1/session'
          ? (401, {'error': 'session_invalid'})
          : throw StateError('Unexpected request'),
    );
    expect(
      find.text('Your session ended. Sign in with SIMKL again.'),
      findsOneWidget,
    );
    expect(requests.single.headers['Authorization'], 'Bearer revoked-session');
    expect(await TokenStorage().read(), (
      instance: Uri.parse('https://milo.example'),
      token: null,
    ));
  });
}

const _attempt = {
  'attempt_id': 'attempt-one',
  'authorization_url': 'https://simkl.com/oauth2/authorize',
};

Future<void> _connect(WidgetTester tester, String url) async {
  await tester.enterText(find.byType(TextField), url);
  await tester.tap(find.text('Connect'));
  await tester.pumpAndSettle();
}

Future<void> _open(
  WidgetTester tester,
  List<RequestOptions> requests,
  List<Uri> opened,
  (int, Object?) Function(RequestOptions) response,
) async {
  await tester.pumpWidget(
    ProviderScope(
      overrides: [
        instanceApiProvider.overrideWithValue((instance) {
          final dio = Dio(BaseOptions(baseUrl: instance.origin));
          dio.interceptors.add(
            InterceptorsWrapper(
              onRequest: (options, handler) {
                requests.add(options);
                final (status, data) = response(options);
                handler.resolve(
                  Response(
                    requestOptions: options,
                    statusCode: status,
                    data: data,
                  ),
                );
              },
            ),
          );
          return InstanceApi(dio);
        }),
        signInBrowserProvider.overrideWithValue((uri) async {
          opened.add(uri);
          return true;
        }),
      ],
      child: const MiloApp(),
    ),
  );
  await tester.pumpAndSettle();
}
