import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';

import 'package:milo/app/providers.dart';
import 'package:milo/features/profile/data/profile_models.dart';
import 'package:milo/features/profile/presentation/profile_screen.dart';

class FakeProfileScreenNotifier extends ProfileScreenNotifier {
  FakeProfileScreenNotifier(this._buildState);

  final Future<ProfileScreenState> Function() _buildState;

  @override
  Future<ProfileScreenState> build() => _buildState();

  @override
  Future<void> refresh() async {}
}

class FakeProviderConnectionsNotifier extends ProviderConnectionsNotifier {
  FakeProviderConnectionsNotifier(this._buildState);

  final Future<ProviderConnectionsState> Function() _buildState;

  @override
  Future<ProviderConnectionsState> build() => _buildState();

  @override
  Future<void> refresh() async {}
}

void main() {
  testWidgets('shows loading indicators while the profile screen loads', (
    tester,
  ) async {
    final profileCompleter = Completer<ProfileScreenState>();
    final connectionsCompleter = Completer<ProviderConnectionsState>();

    await tester.pumpWidget(
      ProviderScope(
        overrides: [
          profileScreenProvider.overrideWith(
            () => FakeProfileScreenNotifier(() => profileCompleter.future),
          ),
          providerConnectionsProvider.overrideWith(
            () => FakeProviderConnectionsNotifier(
              () => connectionsCompleter.future,
            ),
          ),
        ],
        child: const MaterialApp(home: ProfileScreen()),
      ),
    );

    await tester.pump();
    await tester.pump();

    expect(find.text('Profile'), findsOneWidget);
    expect(find.byType(LinearProgressIndicator), findsOneWidget);
    expect(find.byType(CircularProgressIndicator), findsWidgets);

    profileCompleter.complete(
      ProfileScreenState(profile: _profileResponse(name: 'Loading User')),
    );
    connectionsCompleter.complete(const ProviderConnectionsState());
    await tester.pump();
  });

  testWidgets('shows basic profile content when data is available', (
    tester,
  ) async {
    await tester.pumpWidget(
      ProviderScope(
        overrides: [
          profileScreenProvider.overrideWith(
            () => FakeProfileScreenNotifier(
              () async => ProfileScreenState(
                profile: _profileResponse(
                  name: 'Milo Vasquez',
                  email: 'milo@example.com',
                  providers: {
                    'anilist': const ProfileConnection(
                      provider: 'anilist',
                      username: 'milo_user',
                      connected: true,
                    ),
                  },
                ),
              ),
            ),
          ),
          providerConnectionsProvider.overrideWith(
            () => FakeProviderConnectionsNotifier(
              () async => const ProviderConnectionsState(),
            ),
          ),
        ],
        child: const MaterialApp(home: ProfileScreen()),
      ),
    );

    await tester.pump();
    await tester.pump();

    expect(find.text('Profile'), findsOneWidget);
    expect(find.text('Milo Vasquez'), findsOneWidget);
    expect(find.text('milo@example.com'), findsOneWidget);
    expect(find.text('No taste memory yet'), findsOneWidget);
    expect(find.text('AniList'), findsOneWidget);
    expect(find.text('Connected as @milo_user'), findsOneWidget);
    expect(find.text('Showing cached snapshot'), findsNothing);
  });

  testWidgets('shows the cached snapshot hint when profile data is stale', (
    tester,
  ) async {
    await tester.pumpWidget(
      ProviderScope(
        overrides: [
          profileScreenProvider.overrideWith(
            () => FakeProfileScreenNotifier(
              () async => ProfileScreenState(
                profile: _profileResponse(
                  name: 'Milo Vasquez',
                  email: 'milo@example.com',
                  providers: {
                    'anilist': const ProfileConnection(
                      provider: 'anilist',
                      username: 'milo_user',
                      connected: true,
                    ),
                  },
                ),
                isStale: true,
              ),
            ),
          ),
          providerConnectionsProvider.overrideWith(
            () => FakeProviderConnectionsNotifier(
              () async => const ProviderConnectionsState(),
            ),
          ),
        ],
        child: const MaterialApp(home: ProfileScreen()),
      ),
    );

    await tester.pump();
    await tester.pump();

    expect(find.text('Showing cached snapshot'), findsOneWidget);
    expect(find.byIcon(Icons.cloud_off_outlined), findsOneWidget);
    expect(find.text('Milo Vasquez'), findsOneWidget);
  });
}

ProfileResponse _profileResponse({
  required String name,
  String? email,
  Map<String, ProfileConnection> providers = const {},
}) {
  return ProfileResponse(
    user: ProfileUser(name: name, email: email),
    tasteMemory: const ProfileTasteMemory(categories: []),
    memory: const ProfileMemoryData(summaries: [], facts: []),
    providers: providers,
  );
}
