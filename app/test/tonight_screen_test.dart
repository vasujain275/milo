import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:milo/app/router.dart';
import 'package:milo/features/catalog/data/catalog_repository.dart';
import 'package:milo/features/catalog/data/watchlist_operations.dart';
import 'package:milo/features/discovery/data/discovery_repository.dart';
import 'package:milo/features/instance/controller/instance_controller.dart';
import 'package:milo/features/taste_memory/data/taste_memory_repository.dart';

const _movie = TonightItem(
  candidateImpressionId: '20000000-0000-4000-8000-000000000001',
  id: '17',
  type: CatalogMedia.movie,
  title: 'The Long Way Home',
  year: 2024,
  poster: null,
  url: 'https://simkl.com/movies/17',
  reason: 'A compact mystery with a hopeful ending.',
  reasonKey: 'genre_match',
  evidenceIds: ['genre:drama'],
  constraintMatch: {'available_minutes': 'matched'},
);

const _show = TonightItem(
  candidateImpressionId: '20000000-0000-4000-8000-000000000002',
  id: '18',
  type: CatalogMedia.show,
  title: 'Small Town Signals',
  year: 2023,
  poster: null,
  url: 'https://simkl.com/tv/18',
  reason: 'A short, character-led series.',
  reasonKey: 'catalog_match',
  evidenceIds: ['catalog:episodes'],
  constraintMatch: {'episode_count': 'unknown'},
);

TonightResponse _response({
  String impressionId = '10000000-0000-4000-8000-000000000001',
  TonightStatus status = TonightStatus.ready,
  bool stale = false,
  bool libraryStale = false,
  List<TonightItem> items = const [_movie, _show],
  List<String> noFitAxes = const [],
}) => TonightResponse(
  status: status,
  impressionId: impressionId,
  source: 'SIMKL',
  updatedAt: DateTime.utc(2026, 12, 5),
  stale: stale,
  libraryUpdatedAt: DateTime.utc(2026, 12, 4),
  libraryStale: libraryStale,
  tasteProfileUsed: false,
  noFitAxes: noFitAxes,
  items: items,
);

class _Session extends InstanceController {
  @override
  InstanceState build() => (
    phase: InstancePhase.signedIn,
    instance: Uri.parse('https://milo.example'),
    setupRequired: false,
    role: 'member',
    verifiedSession: 'tonight-test-session',
    message: null,
  );
}

class _TestApp extends ConsumerWidget {
  const _TestApp();

  @override
  Widget build(BuildContext context, WidgetRef ref) =>
      MaterialApp.router(routerConfig: ref.watch(routerProvider));
}

void main() {
  testWidgets(
    'signed-in route, consent, ready pick, alternatives and details',
    (tester) async {
      final requests = <TonightRequest>[];
      await _pump(tester, [
        tonightProvider.overrideWith((ref, key) async {
          requests.add(key.request);
          return _response();
        }),
        catalogDetailsProvider.overrideWith(
          (ref, key) async => (
            title: (
              key: key.title,
              title: _movie.title,
              year: _movie.year,
              status: null,
              poster: null,
            ),
            pending: null,
            overview: 'A synthetic overview.',
            genres: ['Drama'],
            runtime: 103,
            rating: 8.1,
            episodes: null,
          ),
        ),
      ], taste: _taste(enabled: true));

      final router = ProviderScope.containerOf(
        tester.element(find.byType(_TestApp)),
      ).read(routerProvider);
      router.go('/discover/tonight');
      await tester.pumpAndSettle();
      expect(find.text("Tonight's pick"), findsOneWidget);
      expect(find.text('Use my saved taste preferences'), findsOneWidget);
      await _tapTonightSubmit(tester);
      await tester.pumpAndSettle();
      expect(find.text('The Long Way Home'), findsOneWidget);
      expect(
        find.text('A compact mystery with a hopeful ending.'),
        findsOneWidget,
      );
      expect(find.text('Show alternatives'), findsOneWidget);
      expect(requests.single.useTasteProfile, isFalse);

      await tester.ensureVisible(
        find.byKey(const ValueKey('tonight-use-taste')),
      );
      await tester.pumpAndSettle();
      await tester.tap(find.byKey(const ValueKey('tonight-use-taste')));
      await tester.pumpAndSettle();
      await tester.ensureVisible(find.byKey(const ValueKey('tonight-submit')));
      await tester.pumpAndSettle();
      await _tapTonightSubmit(tester);
      await tester.pumpAndSettle();
      expect(requests, hasLength(2));
      expect(requests.last.useTasteProfile, isTrue);
      expect(requests.last.requestId, isNot(requests.first.requestId));

      await tester.tap(find.byKey(const ValueKey('tonight-show-alternatives')));
      await tester.pumpAndSettle();
      expect(find.text('Small Town Signals'), findsOneWidget);
      await tester.tap(find.byKey(const ValueKey('tonight-try-another')));
      await tester.pumpAndSettle();
      expect(find.text('Small Town Signals'), findsOneWidget);

      await tester.ensureVisible(
        find.byKey(const ValueKey('tonight-title-details')),
      );
      await tester.tap(find.byKey(const ValueKey('tonight-title-details')));
      await tester.pumpAndSettle();
      expect(find.text('Title details'), findsOneWidget);
      await tester.pageBack();
      await tester.pumpAndSettle();
      expect(
        router.routeInformationProvider.value.uri.path,
        '/discover/tonight',
      );
      await tester.tap(find.byTooltip('Back to Discover'));
      await tester.pumpAndSettle();
      expect(router.routeInformationProvider.value.uri.path, '/discover');
      expect(find.byKey(const ValueKey('tonight-open')), findsOneWidget);
    },
  );

  testWidgets('episodic no-fit explains unknown runtime and removes limits', (
    tester,
  ) async {
    final requests = <TonightRequest>[];
    await _pump(tester, [
      tonightProvider.overrideWith((ref, key) async {
        requests.add(key.request);
        if (key.request.episodeCount != null ||
            key.request.availableMinutes != null) {
          return _response(
            status: TonightStatus.noFit,
            items: const [],
            noFitAxes: [
              if (key.request.availableMinutes != null) 'available_minutes',
              if (key.request.episodeCount != null) 'episode_count',
            ],
          );
        }
        return _response(items: const [_show]);
      }),
    ]);
    final router = ProviderScope.containerOf(
      tester.element(find.byType(_TestApp)),
    ).read(routerProvider);
    router.go('/discover/tonight');
    await tester.pumpAndSettle();
    await tester.tap(find.text('Series'));
    await tester.pumpAndSettle();
    expect(
      find.textContaining('Episode runtime is not verified yet'),
      findsNothing,
    );
    await tester.tap(find.text('One episode'));
    await tester.pumpAndSettle();
    expect(
      find.textContaining('Episode runtime is not verified yet'),
      findsOneWidget,
    );
    final screenScroll = find
        .descendant(
          of: find.byKey(const ValueKey('tonight-screen')),
          matching: find.byType(Scrollable),
        )
        .first;
    await tester.scrollUntilVisible(
      find.byKey(const ValueKey('tonight-submit')),
      120,
      scrollable: screenScroll,
    );
    await _tapTonightSubmit(tester);
    await tester.pumpAndSettle();
    expect(find.text('No verified titles fit those limits.'), findsOneWidget);
    expect(find.textContaining('episode_count'), findsOneWidget);
    await tester.tap(find.text('Remove episode limit'));
    await tester.pumpAndSettle();
    expect(find.text('No verified titles fit those limits.'), findsOneWidget);
    await tester.scrollUntilVisible(
      find.byKey(const ValueKey('tonight-submit')),
      -120,
      scrollable: screenScroll,
    );
    await _tapTonightSubmit(tester);
    await tester.pumpAndSettle();
    expect(find.text('Small Town Signals'), findsOneWidget);
    expect(requests.map((request) => request.episodeCount), [1, null]);
  });

  testWidgets(
    'large text at narrow width keeps taste copy and action reachable',
    (tester) async {
      tester.view.physicalSize = const Size(320, 640);
      tester.view.devicePixelRatio = 1;
      tester.platformDispatcher.textScaleFactorTestValue = 2;
      addTearDown(tester.view.resetPhysicalSize);
      addTearDown(tester.view.resetDevicePixelRatio);
      addTearDown(tester.platformDispatcher.clearTextScaleFactorTestValue);

      await _pump(tester, [
        tonightProvider.overrideWith(
          (ref, key) async => _response(items: const [_movie]),
        ),
      ]);
      final router = ProviderScope.containerOf(
        tester.element(find.byType(_TestApp)),
      ).read(routerProvider);
      router.go('/discover/tonight');
      await tester.pumpAndSettle();

      final tasteStatus = find.textContaining('Taste preferences');
      final screenScroll = find
          .descendant(
            of: find.byKey(const ValueKey('tonight-screen')),
            matching: find.byType(Scrollable),
          )
          .first;
      await tester.scrollUntilVisible(
        tasteStatus,
        120,
        scrollable: screenScroll,
      );
      await tester.pumpAndSettle();
      expect(tasteStatus, findsOneWidget);

      final submit = find.byKey(const ValueKey('tonight-submit'));
      await tester.scrollUntilVisible(submit, 120, scrollable: screenScroll);
      await tester.pumpAndSettle();
      expect(
        tester.getRect(submit).overlaps(const Rect.fromLTWH(0, 0, 320, 640)),
        isTrue,
      );
      await tester.tap(submit);
      await tester.pumpAndSettle();
      expect(find.text('The Long Way Home'), findsOneWidget);
      expect(tester.takeException(), isNull);
    },
  );

  testWidgets('large text switch copy stays readable at standard phone width', (
    tester,
  ) async {
    tester.view.physicalSize = const Size(411, 820);
    tester.view.devicePixelRatio = 1;
    tester.platformDispatcher.textScaleFactorTestValue = 2;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    addTearDown(tester.platformDispatcher.clearTextScaleFactorTestValue);

    await _pump(tester, [
      tonightProvider.overrideWith((ref, key) async => _response()),
    ], taste: _taste(enabled: true));
    final router = ProviderScope.containerOf(
      tester.element(find.byType(_TestApp)),
    ).read(routerProvider);
    router.go('/discover/tonight');
    await tester.pumpAndSettle();

    final label = find.text('Use my saved taste preferences');
    final screenScroll = find
        .descendant(
          of: find.byKey(const ValueKey('tonight-screen')),
          matching: find.byType(Scrollable),
        )
        .first;
    await tester.scrollUntilVisible(label, 120, scrollable: screenScroll);
    await tester.pumpAndSettle();
    expect(label, findsOneWidget);
    expect(find.byKey(const ValueKey('tonight-use-taste')), findsOneWidget);
    final semantics = tester.ensureSemantics();
    try {
      expect(
        find.bySemanticsLabel('Use my saved taste preferences'),
        findsOneWidget,
      );
    } finally {
      semantics.dispose();
    }
    expect(tester.takeException(), isNull);
  });

  testWidgets('stale state is visible and retry reuses the request ID', (
    tester,
  ) async {
    final requestIds = <String>[];
    var attempts = 0;
    await _pump(tester, [
      tonightProvider.overrideWith((ref, key) async {
        requestIds.add(key.request.requestId);
        attempts++;
        if (attempts == 1) throw TonightFailure.transport;
        return _response(
          stale: true,
          libraryStale: true,
          items: const [_movie],
        );
      }),
    ]);
    final router = ProviderScope.containerOf(
      tester.element(find.byType(_TestApp)),
    ).read(routerProvider);
    router.go('/discover/tonight');
    await tester.pumpAndSettle();
    await _tapTonightSubmit(tester);
    await tester.pumpAndSettle();
    expect(
      find.textContaining('Could not get a pick right now'),
      findsOneWidget,
    );
    await tester.tap(find.byKey(const ValueKey('tonight-retry')));
    await tester.pumpAndSettle();
    expect(requestIds, [requestIds.first, requestIds.first]);
    expect(
      find.textContaining('Showing the last available recommendation data'),
      findsOneWidget,
    );
    expect(
      find.textContaining('library snapshot may be out of date'),
      findsOneWidget,
    );
    expect(find.text('The Long Way Home'), findsOneWidget);
  });

  testWidgets('no-fit state keeps both stale freshness notices visible', (
    tester,
  ) async {
    await _pump(tester, [
      tonightProvider.overrideWith(
        (ref, key) async => _response(
          status: TonightStatus.noFit,
          stale: true,
          libraryStale: true,
          items: const [],
          noFitAxes: const ['available_minutes'],
        ),
      ),
    ]);
    final router = ProviderScope.containerOf(
      tester.element(find.byType(_TestApp)),
    ).read(routerProvider);
    router.go('/discover/tonight');
    await tester.pumpAndSettle();
    await _tapTonightSubmit(tester);
    await tester.pumpAndSettle();

    expect(
      find.text('Showing the last available recommendation data.'),
      findsOneWidget,
    );
    expect(
      find.text('Your library snapshot may be out of date.'),
      findsOneWidget,
    );
    expect(find.text('No verified titles fit those limits.'), findsOneWidget);
  });

  testWidgets('revoked taste consent offers a choice-only request', (
    tester,
  ) async {
    final requests = <TonightRequest>[];
    await _pump(tester, [
      tonightProvider.overrideWith((ref, key) async {
        requests.add(key.request);
        if (key.request.useTasteProfile) {
          throw TonightFailure.tasteMemoryDisabled;
        }
        return _response(items: const [_movie]);
      }),
    ], taste: _taste(enabled: true));
    final router = ProviderScope.containerOf(
      tester.element(find.byType(_TestApp)),
    ).read(routerProvider);
    router.go('/discover/tonight');
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const ValueKey('tonight-use-taste')));
    await tester.pumpAndSettle();
    await _tapTonightSubmit(tester);
    await tester.pumpAndSettle();
    expect(find.textContaining('Taste memory was turned off'), findsOneWidget);
    await tester.tap(find.text('Use choices only'));
    await tester.pumpAndSettle();
    await _tapTonightSubmit(tester);
    await tester.pumpAndSettle();
    expect(requests.map((request) => request.useTasteProfile), [true, false]);
    expect(find.text('The Long Way Home'), findsOneWidget);
  });

  testWidgets('refinement keeps its source and retries the same request', (
    tester,
  ) async {
    final requests = <TonightRequest>[];
    var refinementAttempts = 0;
    await _pump(tester, [
      tonightProvider.overrideWith((ref, key) async {
        requests.add(key.request);
        if (key.request.refineFrom != null) {
          refinementAttempts++;
          if (refinementAttempts == 1) {
            throw TonightFailure.refinementRuntimeUnknown;
          }
          return _response(
            impressionId: '10000000-0000-4000-8000-000000000009',
            items: const [
              TonightItem(
                candidateImpressionId: '20000000-0000-4000-8000-000000000009',
                id: '19',
                type: CatalogMedia.movie,
                title: 'The Shorter Way Home',
                year: 2025,
                poster: null,
                url: 'https://simkl.com/movies/19',
                reason: 'A verified shorter runtime.',
                reasonKey: 'refinement_shorter',
                evidenceIds: ['genre:drama'],
                constraintMatch: {},
              ),
            ],
          );
        }
        return _response(items: const [_movie]);
      }),
    ]);
    final router = ProviderScope.containerOf(
      tester.element(find.byType(_TestApp)),
    ).read(routerProvider);
    router.go('/discover/tonight');
    await tester.pumpAndSettle();
    await _tapTonightSubmit(tester);
    await tester.pumpAndSettle();
    await tester.ensureVisible(
      find.byKey(const ValueKey('tonight-refine-open')),
    );
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const ValueKey('tonight-refine-open')));
    await tester.pumpAndSettle();
    await tester.ensureVisible(
      find.byKey(const ValueKey('tonight-refinement-shorter')),
    );
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const ValueKey('tonight-refinement-shorter')));
    await tester.pumpAndSettle();
    await _scrollTonightTo(
      tester,
      find.byKey(const ValueKey('tonight-refine-submit')),
    );
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const ValueKey('tonight-refine-submit')));
    await tester.pumpAndSettle();

    final refinement = requests.last;
    expect(refinement.refinementKind, TonightRefinementKind.shorter);
    expect(refinement.mood, 'shorter');
    expect(refinement.refineFrom?.impressionId, _response().impressionId);
    expect(
      refinement.refineFrom?.candidateImpressionId,
      _movie.candidateImpressionId,
    );
    expect(
      find.text('I can’t verify a shorter runtime for this title.'),
      findsOneWidget,
    );
    expect(find.text('The Long Way Home'), findsOneWidget);
    expect(find.text('shorter'), findsOneWidget);

    await tester.tap(find.byKey(const ValueKey('tonight-retry')));
    await tester.pumpAndSettle();
    expect(requests.last.requestId, refinement.requestId);
    expect(requests.last.toJson(), refinement.toJson());
    expect(find.text('The Shorter Way Home'), findsOneWidget);
    expect(
      requests.last.refineFrom?.impressionId,
      '10000000-0000-4000-8000-000000000001',
    );
    expect(tester.takeException(), isNull);
  });

  testWidgets('adjusting choices refines by explicit override and clear', (
    tester,
  ) async {
    final requests = <TonightRequest>[];
    await _pump(tester, [
      tonightProvider.overrideWith((ref, key) async {
        requests.add(key.request);
        return _response(items: const [_movie]);
      }),
    ]);
    final router = ProviderScope.containerOf(
      tester.element(find.byType(_TestApp)),
    ).read(routerProvider);
    router.go('/discover/tonight');
    await tester.pumpAndSettle();
    await tester.tap(find.text('Movie'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('60 min'));
    await tester.pumpAndSettle();
    await _tapTonightSubmit(tester);
    await tester.pumpAndSettle();
    await tester.tap(find.byKey(const ValueKey('tonight-adjust-choices')));
    await tester.pumpAndSettle();
    await _scrollTonightTo(tester, find.text('Series'), delta: -100);
    await tester.tap(find.text('Series'));
    await tester.pumpAndSettle();
    await _scrollTonightTo(tester, find.text('No limit').first);
    await tester.tap(find.text('No limit').first);
    await tester.pumpAndSettle();
    await _scrollTonightTo(tester, find.text('One episode'));
    await tester.tap(find.text('One episode'));
    await tester.pumpAndSettle();
    await _scrollTonightTo(
      tester,
      find.byKey(const ValueKey('tonight-refine-open')),
    );
    await tester.tap(find.byKey(const ValueKey('tonight-refine-open')));
    await tester.pumpAndSettle();
    await _scrollTonightTo(
      tester,
      find.byKey(const ValueKey('tonight-refine-submit')),
    );
    await tester.tap(find.byKey(const ValueKey('tonight-refine-submit')));
    await tester.pumpAndSettle();

    final refined = requests.last.toJson();
    expect(refined['media_types'], ['show']);
    expect(refined['constraints'], {'episode_count': 1});
    expect(refined['clear_constraints'], ['available_minutes']);
    expect(refined['refine_from'], {
      'impression_id': '10000000-0000-4000-8000-000000000001',
      'candidate_impression_id': _movie.candidateImpressionId,
    });
  });

  testWidgets('together constraints stay session-only and clear for solo', (
    tester,
  ) async {
    final requests = <TonightRequest>[];
    await _pump(tester, [
      tonightProvider.overrideWith((ref, key) async {
        requests.add(key.request);
        if (key.request.contentLimits.isNotEmpty) {
          return _response(
            status: TonightStatus.noFit,
            items: const [],
            noFitAxes: const ['content_limits'],
          );
        }
        return _response(items: const [_movie]);
      }),
    ], taste: _taste(enabled: true));
    final router = ProviderScope.containerOf(
      tester.element(find.byType(_TestApp)),
    ).read(routerProvider);
    router.go('/discover/tonight');
    await tester.pumpAndSettle();
    expect(find.text('Use my saved taste preferences'), findsOneWidget);

    await _scrollTonightTo(
      tester,
      find.byKey(const ValueKey('tonight-together-toggle')),
      delta: -100,
    );
    await tester.tap(find.byKey(const ValueKey('tonight-together-toggle')));
    await tester.pumpAndSettle();
    expect(
      find.text('Group constraints apply to this pick only.'),
      findsOneWidget,
    );
    expect(find.byKey(const ValueKey('tonight-viewer-count')), findsOneWidget);
    expect(find.text('A genre everyone might enjoy'), findsOneWidget);

    await tester.enterText(
      find.byKey(const ValueKey('tonight-group-prompt')),
      'Mystery and comedy',
    );
    await _tapTonightSubmit(tester);
    expect(requests, isEmpty);
    await _scrollTonightTo(
      tester,
      find.byKey(const ValueKey('tonight-group-prompt')),
      delta: -100,
    );
    expect(
      find.text('Enter one supported genre, such as Mystery or Comedy.'),
      findsOneWidget,
    );
    expect(
      tester
          .widget<TextField>(find.byKey(const ValueKey('tonight-group-prompt')))
          .controller
          ?.text,
      'Mystery and comedy',
    );
    await tester.enterText(
      find.byKey(const ValueKey('tonight-group-prompt')),
      'Mystery',
    );
    await tester.tap(
      find.byKey(const ValueKey('tonight-content-limit-frightening')),
    );
    await _scrollTonightTo(
      tester,
      find.byKey(const ValueKey('tonight-submit')),
    );
    await tester.pumpAndSettle();
    await _tapTonightSubmit(tester);
    await tester.pumpAndSettle();

    expect(requests.last.together, isTrue);
    expect(requests.last.viewerCount, 2);
    expect(requests.last.contentLimits, {'frightening'});
    expect(requests.last.groupPrompt, 'Mystery');
    expect(requests.last.useTasteProfile, isFalse);
    expect(
      find.byKey(const ValueKey('tonight-clear-content-limits')),
      findsOneWidget,
    );
    await tester.tap(
      find.byKey(const ValueKey('tonight-clear-content-limits')),
    );
    await _scrollTonightTo(
      tester,
      find.byKey(const ValueKey('tonight-submit')),
    );
    await _tapTonightSubmit(tester);
    await tester.pumpAndSettle();
    expect(requests.last.contentLimits, isEmpty);

    await _scrollTonightTo(
      tester,
      find.byKey(const ValueKey('tonight-refine-open')),
    );
    await tester.tap(find.byKey(const ValueKey('tonight-refine-open')));
    await tester.pumpAndSettle();
    await tester.enterText(
      find.byKey(const ValueKey('tonight-refinement-text')),
      'Scarier',
    );

    await _scrollTonightTo(
      tester,
      find.byKey(const ValueKey('tonight-together-toggle')),
      delta: -100,
    );
    await tester.tap(find.byKey(const ValueKey('tonight-together-toggle')));
    await tester.pumpAndSettle();
    expect(find.byKey(const ValueKey('tonight-group-prompt')), findsNothing);
    await _scrollTonightTo(
      tester,
      find.byKey(const ValueKey('tonight-submit')),
    );
    await _tapTonightSubmit(tester);
    await tester.pumpAndSettle();
    expect(requests.last.together, isFalse);
    expect(requests.last.viewerCount, isNull);
    expect(requests.last.contentLimits, isEmpty);
    expect(requests.last.groupPrompt, isNull);
    await _scrollTonightTo(
      tester,
      find.byKey(const ValueKey('tonight-refine-open')),
    );
    await tester.tap(find.byKey(const ValueKey('tonight-refine-open')));
    await tester.pumpAndSettle();
    expect(
      tester
          .widget<TextField>(
            find.byKey(const ValueKey('tonight-refinement-text')),
          )
          .controller
          ?.text,
      isEmpty,
    );
  });
}

TasteMemory _taste({required bool enabled}) => (
  enabled: enabled,
  preferences: const <TastePreference>[],
  preferencesError: null,
);

Future<void> _pump(
  WidgetTester tester,
  List<Override> featureOverrides, {
  TasteMemory? taste,
}) async {
  await tester.pumpWidget(
    ProviderScope(
      overrides: [
        instanceControllerProvider.overrideWith(_Session.new),
        discoveryProvider.overrideWith(
          (ref, session) async => (
            updatedAt: DateTime.utc(2026, 12, 5),
            stale: false,
            sections: const <DiscoverySection>[],
          ),
        ),
        recommendationsProvider.overrideWith(
          (ref, session) async => (
            updatedAt: DateTime.utc(2026, 12, 5),
            stale: false,
            libraryUpdatedAt: null,
            libraryStale: false,
            coldStart: false,
            items: const <Recommendation>[],
          ),
        ),
        tasteMemoryProvider.overrideWith(
          (ref, session) async => taste ?? _taste(enabled: false),
        ),
        ...featureOverrides,
      ],
      child: const _TestApp(),
    ),
  );
}

Future<void> _tapTonightSubmit(WidgetTester tester) async {
  final submit = find.byKey(const ValueKey('tonight-submit'));
  final scrollable = find
      .descendant(
        of: find.byKey(const ValueKey('tonight-screen')),
        matching: find.byType(Scrollable),
      )
      .first;
  await tester.scrollUntilVisible(submit, 100, scrollable: scrollable);
  await tester.pumpAndSettle();
  await tester.tap(submit);
  await tester.pumpAndSettle();
}

Future<void> _scrollTonightTo(
  WidgetTester tester,
  Finder target, {
  double delta = 100,
}) async {
  final scrollable = find
      .descendant(
        of: find.byKey(const ValueKey('tonight-screen')),
        matching: find.byType(Scrollable),
      )
      .first;
  await tester.scrollUntilVisible(target, delta, scrollable: scrollable);
  await tester.pumpAndSettle();
}
