import 'dart:convert';
import 'dart:io';

import 'package:dio/dio.dart';
import 'package:dio/io.dart';
import 'package:material_ui/material_ui.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:integration_test/integration_test.dart';
import 'package:milo/app/app.dart';
import 'package:milo/core/api/api_client.dart';
import 'package:milo/core/auth/token_storage.dart';
import 'package:milo/features/instance/controller/instance_controller.dart';
import 'package:milo/features/instance/data/instance_api.dart';

void main() {
  IntegrationTestWidgetsFlutterBinding.ensureInitialized();

  testWidgets('fresh operator claims admin and reconnects after signing out', (
    tester,
  ) async {
    tester.testTextInput.register();
    addTearDown(tester.testTextInput.unregister);
    const instanceUrl = String.fromEnvironment('MILO_TEST_INSTANCE_URL');
    const oauthOrigin = String.fromEnvironment('MILO_TEST_OAUTH_ORIGIN');
    const caBase64 = String.fromEnvironment('MILO_TEST_CA_BASE64');
    const setupCredential = String.fromEnvironment(
      'MILO_TEST_SETUP_CREDENTIAL',
    );
    final instance = parseInstanceUrl(instanceUrl);
    final oauth = parseInstanceUrl(oauthOrigin);
    if (instance == null ||
        oauth == null ||
        caBase64.isEmpty ||
        setupCredential.isEmpty) {
      throw StateError('Provide all four MILO_TEST fixture Dart defines.');
    }

    final securityContext = SecurityContext(withTrustedRoots: false)
      ..setTrustedCertificatesBytes(base64Decode(caBase64));
    final http = HttpClient(context: securityContext);
    addTearDown(() => http.close(force: true));
    final expectedCallback = instance.resolve('/api/v1/auth/simkl/callback');
    final storage = TokenStorage();
    final browser = Dio(BaseOptions(followRedirects: false))
      ..httpClientAdapter = IOHttpClientAdapter(createHttpClient: () => http);
    var completedCallbacks = 0;
    await tester.pumpWidget(
      ProviderScope(
        overrides: [
          instanceApiProvider.overrideWithValue((selected) {
            expectSync(selected, instance);
            final dio = ApiClient(baseUrl: selected.origin).dio;
            dio.httpClientAdapter = IOHttpClientAdapter(
              createHttpClient: () => http,
            );
            return InstanceApi(dio);
          }),
          signInBrowserProvider.overrideWithValue((uri) async {
            expectSync(
              uri.origin == oauth.origin,
              isTrue,
              reason: 'Unexpected fixture authorization origin.',
            );
            final authorization = await browser.getUri<String>(
              uri,
              options: Options(
                responseType: ResponseType.plain,
                validateStatus: (status) => status == 302 || status == 303,
              ),
            );
            final redirect = Uri.parse(
              authorization.headers.value('location')!,
            );
            expectSync(
              redirect.origin == expectedCallback.origin &&
                  redirect.path == expectedCallback.path &&
                  !redirect.authority.contains('@') &&
                  !redirect.hasFragment,
              isTrue,
              reason: 'Unexpected HTTPS instance callback.',
            );
            await browser.getUri<String>(
              redirect,
              options: Options(responseType: ResponseType.plain),
            );
            completedCallbacks++;
            return true;
          }),
        ],
        child: const MiloApp(),
      ),
    );

    await _visible(tester, 'Instance URL');
    await tester.enterText(find.byType(TextField), instanceUrl);
    await _visible(tester, 'Connect');
    await tester.tap(find.text('Connect'));
    await _visible(tester, 'Setup credential');
    await tester.enterText(find.byType(TextField), setupCredential);
    expect(
      tester.widget<TextField>(find.byType(TextField)).controller?.text ==
          setupCredential,
      isTrue,
      reason: 'The setup credential did not reach its input.',
    );
    await _visible(tester, 'Continue with SIMKL');
    await tester.tap(find.text('Continue with SIMKL'));
    await _visible(tester, 'Instance Admin');
    expect(completedCallbacks, 1);
    final first = await storage.read();
    expect(first?.instance, instance);
    expect(first?.token?.isNotEmpty, isTrue);

    await tester.tap(find.text('Sign out'));
    await _visible(tester, 'Signed out of Milo.');
    expect(find.text('Setup credential'), findsNothing);
    expect((await storage.read())?.token, isNull);

    await tester.tap(find.text('Continue with SIMKL'));
    await _visible(tester, 'Instance Admin');
    expect(completedCallbacks, 2);
    final second = await storage.read();
    expect(second?.instance, instance);
    expect(
      second?.token?.isNotEmpty == true && second?.token != first?.token,
      isTrue,
    );
  });
}

Future<void> _visible(WidgetTester tester, String text) async {
  final deadline = Stopwatch()..start();
  final finder = find.text(text);
  while (finder.evaluate().isEmpty &&
      deadline.elapsed < const Duration(seconds: 30)) {
    await tester.pump(const Duration(milliseconds: 100));
  }
  expect(
    finder,
    findsOneWidget,
    reason: tester
        .widgetList<Text>(find.byType(Text))
        .map((widget) => widget.data)
        .whereType<String>()
        .join(' | '),
  );
  await tester.ensureVisible(finder);
}
