import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:milo/features/next_up/data/episode_watched.dart';
import 'package:milo/features/next_up/data/next_up_repository.dart';
import 'package:milo/features/next_up/presentation/episode_watch_widgets.dart';

void main() {
  testWidgets('confirmation replaces the previous action during its fade', (
    tester,
  ) async {
    await tester.binding.setSurfaceSize(const Size(320, 640));
    addTearDown(() => tester.binding.setSurfaceSize(null));
    final confirming = ValueNotifier(false);
    addTearDown(confirming.dispose);
    var submissions = 0;
    await tester.pumpWidget(
      MaterialApp(
        builder: (context, child) => MediaQuery(
          data: MediaQuery.of(context)
              .copyWith(textScaler: const TextScaler.linear(2)),
          child: child!,
        ),
        home: Scaffold(
          body: ListView(
            padding: const EdgeInsets.all(16),
            children: [
              ValueListenableBuilder(
                valueListenable: confirming,
                builder: (context, isConfirming, _) => EpisodeCard(
                  series: _series,
                  episode: _episode,
                  actions: isConfirming
                      ? WatchConfirmation(
                          onConfirm: () => submissions++,
                          onCancel: () => confirming.value = false,
                        )
                      : FilledButton(
                          onPressed: () => confirming.value = true,
                          child: const Text('Mark watched'),
                        ),
                ),
              ),
            ],
          ),
        ),
      ),
    );

    await tester.tap(find.text('Mark watched'));
    await tester.pump();
    expect(find.text('Mark watched'), findsNothing);
    expect(find.text('Fixture Series'), findsOneWidget);
    expect(find.text('Season 2, Episode 7'), findsOneWidget);
    expect(submissions, 0);
    await tester.pumpAndSettle();
    expect(
      tester.getSize(find.byType(WatchConfirmation)).width,
      lessThanOrEqualTo(288),
    );

    await tester.ensureVisible(find.text('Confirm watched'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Confirm watched'));
    expect(submissions, 1);
    expect(tester.takeException(), isNull);
  });

  testWidgets('watch feedback fits large text with reduced motion', (
    tester,
  ) async {
    await tester.binding.setSurfaceSize(const Size(320, 640));
    addTearDown(() => tester.binding.setSurfaceSize(null));
    var verifyCalls = 0;
    final verified = ValueNotifier(false);
    addTearDown(verified.dispose);
    await tester.pumpWidget(
      MaterialApp(
        builder: (context, child) => MediaQuery(
          data: MediaQuery.of(context).copyWith(
            disableAnimations: true,
            textScaler: const TextScaler.linear(2),
          ),
          child: child!,
        ),
        home: Scaffold(
          body: ListView(
            padding: const EdgeInsets.all(16),
            children: [
              EpisodeCard(
                series: _series,
                episode: _episode,
                actions: ValueListenableBuilder(
                  valueListenable: verified,
                  builder: (context, isVerified, _) => WatchResult(
                    outcome: (
                      state: isVerified
                          ? WatchState.alreadyWatched
                          : WatchState.accepted,
                      canVerify: !isVerified,
                      canRetry: false,
                      retryAt: null,
                    ),
                    onVerify: () {
                      verifyCalls++;
                      verified.value = true;
                    },
                    onRetry: () {},
                    onConfirm: null,
                    onDone: () {},
                  ),
                ),
              ),
            ],
          ),
        ),
      ),
    );

    expect(find.text('Update sent'), findsOneWidget);
    expect(find.text('Episode marked watched'), findsNothing);
    await tester.ensureVisible(find.text('Check result'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Check result'));
    await tester.pump();
    expect(verifyCalls, 1);
    expect(find.text('Episode marked watched'), findsOneWidget);
    expect(find.text('Check result'), findsNothing);
    expect(tester.takeException(), isNull);
  });
}

const _selection = (type: NextUpMedia.show, id: '123');
const _series = (selection: _selection, title: 'Fixture Series', poster: null);
const _episode = (
  target: (
    series: _selection,
    numbering: EpisodeNumbering.season,
    season: 2,
    number: 7,
  ),
  title: 'The Episode',
  airDate: null,
);
