import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';

import 'package:milo/features/discover/controller/discover_controller.dart';
import 'package:milo/features/discover/data/discover_models.dart';
import 'package:milo/features/discover/data/discover_repository.dart';
import 'package:milo/features/discover/presentation/discover_screen.dart';

class FakeDiscoverRepository implements DiscoverRepository {
  FakeDiscoverRepository({
    required Future<DiscoverFeed> Function() getFeed,
    Future<DiscoverFeed> Function()? refreshFeed,
  })  : _getFeed = getFeed,
        _refreshFeed = refreshFeed ?? getFeed;

  final Future<DiscoverFeed> Function() _getFeed;
  final Future<DiscoverFeed> Function() _refreshFeed;

  @override
  Future<DiscoverFeed> getFeed() => _getFeed();

  @override
  Future<DiscoverFeed> refreshFeed() => _refreshFeed();

  @override
  Future<DiscoverActionResponse> postAction(DiscoverActionRequest request) {
    throw UnimplementedError('postAction is not used in this test slice.');
  }
}

void main() {
  testWidgets('shows a loading spinner while the discover feed loads', (
    tester,
  ) async {
    final completer = Completer<DiscoverFeed>();
    final repository = FakeDiscoverRepository(
      getFeed: () => completer.future,
    );

    await tester.pumpWidget(
      ProviderScope(
        overrides: [
          discoverRepositoryProvider.overrideWithValue(repository),
        ],
        child: const MaterialApp(home: DiscoverScreen()),
      ),
    );

    await tester.pump();

    expect(find.byType(CircularProgressIndicator), findsOneWidget);
    expect(find.text('No picks yet'), findsNothing);
    expect(find.text('For Tonight'), findsOneWidget);

    completer.complete(_feedWithSections(const []));
    await tester.pumpAndSettle();
  });

  testWidgets('shows the empty state when discover has no sections', (
    tester,
  ) async {
    final repository = FakeDiscoverRepository(
      getFeed: () async => _feedWithSections(const []),
    );

    await tester.pumpWidget(
      ProviderScope(
        overrides: [
          discoverRepositoryProvider.overrideWithValue(repository),
        ],
        child: const MaterialApp(home: DiscoverScreen()),
      ),
    );

    await tester.pumpAndSettle();

    expect(find.text('No picks yet'), findsOneWidget);
    expect(find.text('Pull to refresh.'), findsOneWidget);
    expect(find.text('Refresh feed'), findsOneWidget);
    expect(find.byType(CircularProgressIndicator), findsNothing);
  });

  testWidgets('shows populated discover content when feed has cards', (
    tester,
  ) async {
    final repository = FakeDiscoverRepository(
      getFeed: () async => _feedWithSections([
        DiscoverSection(
          sectionId: 'section-1',
          sectionType: 'recommended',
          title: 'Because you watched',
          narration: 'Hand-picked for tonight.',
          cards: const [
            DiscoverCard(
              unifiedTitleId: 'title-1',
              titleType: 'film',
              canonicalName: 'Skybound Echo',
              posterUrl: null,
              year: 2024,
              shortRationale: 'Strong overlap with your recent picks.',
              matchedSignals: ['space', 'teamwork'],
              availableActions: ['add_to_watchlist'],
            ),
          ],
        ),
      ]),
    );

    await tester.pumpWidget(
      ProviderScope(
        overrides: [
          discoverRepositoryProvider.overrideWithValue(repository),
        ],
        child: const MaterialApp(home: DiscoverScreen()),
      ),
    );

    await tester.pumpAndSettle();

    expect(find.text('Skybound Echo'), findsOneWidget);
    expect(find.text('Because you watched'), findsOneWidget);
    expect(find.text('Refresh suggestions'), findsOneWidget);
    expect(find.text('No picks yet'), findsNothing);
    expect(find.byType(CircularProgressIndicator), findsNothing);
  });
}

DiscoverFeed _feedWithSections(List<DiscoverSection> sections) {
  return DiscoverFeed(
    feedId: 'discover-feed-1',
    feedVersion: 'v1',
    generatedAt: null,
    expiresAt: null,
    isStale: false,
    sections: sections,
  );
}
