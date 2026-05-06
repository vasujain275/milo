import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';

import 'package:milo/app/providers.dart';
import 'package:milo/core/auth/auth_models.dart';
import 'package:milo/core/auth/auth_state.dart';
import 'package:milo/features/onboarding/widgets/google_sign_in_button.dart';

class FakeAuthNotifier extends AuthNotifier {
  FakeAuthNotifier(this.nextState);

  final AuthState nextState;
  int signInCalls = 0;

  @override
  Future<AuthState> build() async => nextState;

  @override
  Future<void> signInWithGoogle() async {
    signInCalls++;
  }
}

void main() {
  testWidgets('shows the Google sign-in button for unauthenticated users', (
    tester,
  ) async {
    final notifier = FakeAuthNotifier(const AuthState.unauthenticated());

    await tester.pumpWidget(
      ProviderScope(
        overrides: [authProvider.overrideWith(() => notifier)],
        child: const MaterialApp(
          home: Scaffold(body: Center(child: GoogleSignInButton())),
        ),
      ),
    );

    await tester.pump();
    await tester.pump();

    expect(find.text('Continue with Google'), findsOneWidget);
    expect(find.byType(CircularProgressIndicator), findsNothing);
    expect(notifier.signInCalls, 0);
  });

  testWidgets('shows a continuing state while authenticated redirects', (
    tester,
  ) async {
    final notifier = FakeAuthNotifier(
      const AuthState.authenticated(
        user: AuthUser(
          id: 'user-1',
          email: 'user@example.com',
          name: 'Test User',
        ),
        accessToken: 'token',
      ),
    );

    await tester.pumpWidget(
      ProviderScope(
        overrides: [authProvider.overrideWith(() => notifier)],
        child: const MaterialApp(
          home: Scaffold(body: Center(child: GoogleSignInButton())),
        ),
      ),
    );

    await tester.pump();
    await tester.pump();

    expect(find.byType(CircularProgressIndicator), findsOneWidget);
    expect(find.text('Continuing...'), findsOneWidget);
    expect(find.text('Continue with Google'), findsNothing);
  });

  testWidgets('shows a loading spinner while sign-in is loading', (
    tester,
  ) async {
    final notifier = FakeAuthNotifier(const AuthState.loading());

    await tester.pumpWidget(
      ProviderScope(
        overrides: [authProvider.overrideWith(() => notifier)],
        child: const MaterialApp(
          home: Scaffold(body: Center(child: GoogleSignInButton())),
        ),
      ),
    );

    await tester.pump();
    await tester.pump();

    expect(find.byType(CircularProgressIndicator), findsOneWidget);
    expect(find.text('Continue with Google'), findsNothing);
  });

  testWidgets('tapping the button calls signInWithGoogle', (tester) async {
    final notifier = FakeAuthNotifier(const AuthState.unauthenticated());

    await tester.pumpWidget(
      ProviderScope(
        overrides: [authProvider.overrideWith(() => notifier)],
        child: const MaterialApp(
          home: Scaffold(body: Center(child: GoogleSignInButton())),
        ),
      ),
    );

    await tester.pump();
    await tester.pump();

    await tester.tap(
      find.descendant(
        of: find.byType(GoogleSignInButton),
        matching: find.byType(InkWell),
      ),
    );
    await tester.pump();

    expect(notifier.signInCalls, 1);
  });
}
