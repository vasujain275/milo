import 'dart:ui' as ui;

import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart' hide Color, Size;
import 'package:milo/app/theme/app_theme.dart';
import 'package:milo/features/commands/data/voice_input.dart';
import 'package:milo/features/conversation/data/conversation_proposal.dart';
import 'package:milo/features/conversation/data/conversation_repository.dart';
import 'package:milo/features/conversation/presentation/conversation_thread_screen.dart';
import 'package:milo/features/discovery/data/discovery_repository.dart';
import 'package:milo/features/instance/data/instance_api.dart';

import 'support/fixture_voice_input.dart';

void main() {
  setUpAll(() async {
    for (final name in ['Inter', 'Manrope']) {
      await (FontLoader(
        name,
      )..addFont(rootBundle.load('assets/fonts/$name.ttf'))).load();
    }
    await (FontLoader(
      'MaterialIcons',
    )..addFont(rootBundle.load('fonts/MaterialIcons-Regular.otf'))).load();
  });

  for (final (name, size) in [
    ('compact', const Size(390, 844)),
    ('wide', const Size(1024, 768)),
    ('exact_action', const Size(390, 844)),
  ]) {
    testWidgets('conversation $name', (tester) async {
      const session = 'golden';
      const thread = '452755e1-6335-482e-b078-ff300e7200dd';
      final key = (session: session as Object, thread: thread);
      final exact = name == 'exact_action';
      _viewport(tester, size);
      const poster = 'https://simkl.in/posters/12/fixture_m.jpg';
      await tester.runAsync(() => _cachePoster(poster));
      await tester.pumpWidget(
        ProviderScope(
          overrides: [
            conversationModelProvider(session)
                .overrideWith((ref) async => ConversationProvider.compatible),
            savedConversationProvider(key).overrideWith(
              (ref) async => [
                (
                  text: exact
                      ? 'Mark Signal from Europa S2E4 watched.'
                      : 'Give me a short sci-fi show.',
                  result: (
                    id: 'a81f6010-7691-4b0f-9f9c-efe1bac695a6',
                    state: 'completed',
                    proposal: exact
                        ? parseConversationProposal({
                            'id': thread,
                            'state': 'pending',
                            'action': 'episode_watched',
                            'expires_at': DateTime.now()
                                .add(const Duration(minutes: 2))
                                .toIso8601String(),
                            'target': {
                              'type': 'show',
                              'id': '9111',
                              'title': 'Signal from Europa',
                              'year': 2024,
                              'numbering': 'season',
                              'season': 2,
                              'number': 4,
                              'episode_title': 'The Long Transmission',
                            },
                          })
                        : null,
                    tasteProposal: null,
                    nextPickState: null,
                    nextPickSource: null,
                    nextPickStatus: null,
                    reply: exact
                        ? 'Review this episode before you confirm.'
                        : 'Start with Signal from Europa for a focused mystery. '
                              'If you want a lighter tone, try Orbit Café.',
                    cards: exact
                        ? []
                        : [
                            (
                              item: parseDiscoveryItem({
                                'id': '9111',
                                'type': 'show',
                                'title': 'Signal from Europa',
                                'year': 2024,
                                'poster': poster,
                              }),
                              reason:
                                  'A short season built around one mystery.',
                              candidateImpressionId: null,
                            ),
                            (
                              item: parseDiscoveryItem({
                                'id': '9112',
                                'type': 'anime',
                                'title': 'Orbit Café',
                                'year': 2025,
                              }),
                              reason: 'A lighter take on first contact.',
                              candidateImpressionId: null,
                            ),
                          ],
                  ),
                ),
              ],
            ),
            voiceInputProvider.overrideWithValue(FixtureVoiceInput()),
          ],
          child: MaterialApp(
            debugShowCheckedModeBanner: false,
            theme: MiloTheme.dark,
            home: const ConversationThreadScreen(
              session: session,
              thread: thread,
            ),
          ),
        ),
      );
      await tester.pumpAndSettle();
      expect(find.text('Signal from Europa'), findsOneWidget);
      if (exact) {
        expect(find.text('Season 2, Episode 4'), findsOneWidget);
        expect(find.text('Confirm'), findsOneWidget);
        expect(find.text('Cancel'), findsOneWidget);
      } else {
        expect(find.text('Orbit Café'), findsOneWidget);
      }
      expect(tester.takeException(), isNull);
      await expectLater(
        find.byType(MaterialApp),
        matchesGoldenFile('goldens/conversation_$name.png'),
      );
    });
  }
}

void _viewport(WidgetTester tester, Size size) {
  tester.view.devicePixelRatio = 1;
  tester.view.physicalSize = size;
  addTearDown(tester.view.resetDevicePixelRatio);
  addTearDown(tester.view.resetPhysicalSize);
}

Future<void> _cachePoster(String url) async {
  final recorder = ui.PictureRecorder();
  final canvas = ui.Canvas(recorder);
  final paint = ui.Paint()..color = const ui.Color(0xFF332444);
  canvas.drawRect(const ui.Rect.fromLTWH(0, 0, 144, 192), paint);
  paint.color = const ui.Color(0xFFFFA574);
  canvas.drawCircle(const ui.Offset(72, 78), 36, paint);
  paint.color = const ui.Color(0xFF8F86AF);
  canvas.drawRect(const ui.Rect.fromLTWH(28, 126, 88, 4), paint);
  final picture = recorder.endRecording();
  final image = await picture.toImage(144, 192);
  picture.dispose();
  final provider = ResizeImage.resizeIfNeeded(144, null, NetworkImage(url));
  final key = await provider.obtainKey(ImageConfiguration.empty);
  final cache = PaintingBinding.instance.imageCache;
  cache.putIfAbsent(
    key,
    () => OneFrameImageStreamCompleter(Future.value(ImageInfo(image: image))),
  );
  addTearDown(() => cache.evict(key));
}
