import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart';
import 'package:milo/features/catalog/data/catalog_repository.dart';
import 'package:milo/features/catalog/data/watchlist_operations.dart';
import 'package:milo/features/catalog/presentation/catalog_preview.dart';
import 'package:milo/features/catalog/presentation/cinematic_artwork.dart';
import 'package:milo/features/instance/controller/instance_controller.dart';

const CatalogTitle _title = (
  key: (type: CatalogMedia.movie, id: '17'),
  title: 'The Long Way Home',
  status: null,
  poster: null,
  year: 2024,
);

class _Session extends InstanceController {
  @override
  InstanceState build() => (
    phase: InstancePhase.signedIn,
    instance: Uri.parse('https://milo.example'),
    setupRequired: false,
    role: 'member',
    verifiedSession: 'test',
    message: null,
  );
}

void main() {
  for (final swipe in [false, true]) {
    testWidgets(
      'Preview shares details when ${swipe ? 'swiping both ways' : 'expanding lazily'}',
      (tester) async {
        tester.view.physicalSize = const Size(390, 820);
        tester.view.devicePixelRatio = 1;
        addTearDown(tester.view.resetPhysicalSize);
        addTearDown(tester.view.resetDevicePixelRatio);

        var detailReads = 0;
        await tester.pumpWidget(
          ProviderScope(
            overrides: [
              instanceControllerProvider.overrideWith(_Session.new),
              catalogDetailsProvider.overrideWith((_, key) async {
                expect(key, (session: 'test', title: _title.key));
                detailReads++;
                return (
                  title: _title,
                  pending: null,
                  rating: 8.3,
                  overview: 'A journey across the mountains.',
                  genres: ['Drama'],
                  runtime: 118,
                  episodes: 1,
                );
              }),
            ],
            child: MaterialApp(
              home: Scaffold(
                body: Builder(
                  builder: (context) => TextButton(
                    onPressed: () => openCatalogPreview(
                      context,
                      summary: _title,
                      reason: 'Similar to your favorite dramas.',
                      loadMetadata: swipe,
                    ),
                    child: const Text('Open preview'),
                  ),
                ),
              ),
            ),
          ),
        );

        await tester.tap(find.text('Open preview'));
        await tester.pumpAndSettle();
        expect(detailReads, swipe ? 1 : 0);
        expect(find.text('8.3 / 10'), swipe ? findsOneWidget : findsNothing);
        expect(find.text('The Long Way Home'), findsOneWidget);
        expect(find.text('Movie · 2024'), findsOneWidget);
        expect(find.text('Similar to your favorite dramas.'), findsOneWidget);

        if (swipe) {
          await tester.fling(
            find.byType(CinematicArtwork),
            const Offset(0, -90),
            500,
          );
        } else {
          await tester.tap(
            find.byKey(const ValueKey('catalog-expand-details')),
          );
        }
        await tester.pumpAndSettle();
        expect(detailReads, 1);
        expect(find.text('8.3 / 10 · 118 min · Drama'), findsOneWidget);
        expect(find.textContaining('1 episode'), findsNothing);
        expect(find.text('A journey across the mountains.'), findsOneWidget);

        if (swipe) {
          await tester.drag(
            find.byType(CinematicArtwork),
            const Offset(0, 100),
          );
          await tester.pumpAndSettle();
          expect(find.text('8.3 / 10'), findsOneWidget);
          expect(find.text('A journey across the mountains.'), findsNothing);
          await tester.tap(
            find.byKey(const ValueKey('catalog-expand-details')),
          );
          await tester.pumpAndSettle();
          expect(find.text('A journey across the mountains.'), findsOneWidget);
          expect(detailReads, 1);
        }
        await tester.pageBack();
        await tester.pumpAndSettle();
        expect(find.text('Open preview'), findsOneWidget);
        expect(find.text('The Long Way Home'), findsNothing);
      },
    );
  }
}
