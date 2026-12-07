import 'package:dio/dio.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart' hide Color;
import 'package:milo/app/theme/app_theme.dart';
import 'package:milo/features/commands/data/voice_input.dart';
import 'package:milo/features/conversation/data/conversation_repository.dart';
import 'package:milo/features/conversation/presentation/conversation_thread_screen.dart';
import 'package:milo/features/discovery/data/discovery_repository.dart';
import 'package:milo/features/instance/controller/instance_controller.dart';
import 'package:milo/features/instance/data/instance_api.dart';

import '../../support/fixture_voice_input.dart';

void main() {
  test(
    'discussion draft serializes exact title and absolute anime episode',
    () {
      const draft = ConversationDraft(
        id: 'turn-1',
        text: 'Can you recap this?',
        contextConsent: false,
        libraryConsent: false,
        spoilers: false,
        discussion: ConversationDiscussion(
          type: 'anime',
          title: 'Signal from Europa',
          year: 2024,
          episode: ConversationEpisodeDiscussion(
            numbering: 'absolute',
            number: 4,
          ),
        ),
        nextPick: ConversationNextPick(
          genre: 'Comedy',
          mediaType: 'movie',
          useTasteProfile: true,
        ),
      );

      expect(draft.toJson(), {
        'turn_id': 'turn-1',
        'text': 'Can you recap this?',
        'context_consent': false,
        'library_consent': false,
        'spoilers_allowed': false,
        'next_pick': {
          'genre': 'Comedy',
          'media_type': 'movie',
          'use_taste_profile': true,
        },
        'discussion': {
          'type': 'anime',
          'title': 'Signal from Europa',
          'year': 2024,
          'episode': {'numbering': 'absolute', 'number': 4},
        },
      });
    },
  );

  test('AI next pick adds top-level mode and separate library consent', () {
    const draft = ConversationDraft(
      id: 'turn-ai',
      text: 'What should I watch next?',
      contextConsent: false,
      libraryConsent: false,
      spoilers: false,
      nextPick: ConversationNextPick(
        mode: TonightMode.ai,
        useLibraryEvidence: true,
        useTasteProfile: true,
      ),
    );
    expect(draft.toJson(), {
      'turn_id': 'turn-ai',
      'text': 'What should I watch next?',
      'context_consent': false,
      'library_consent': false,
      'spoilers_allowed': false,
      'next_pick': {'use_taste_profile': true},
      'next_pick_mode': 'ai',
      'use_library_evidence': true,
    });
  });

  test(
    'AI mode without selected filters leaves the literal prompt unstructured',
    () {
      const draft = ConversationDraft(
        id: 'turn-ai-literal',
        text: 'What should I watch next?',
        contextConsent: false,
        libraryConsent: false,
        spoilers: false,
        nextPick: ConversationNextPick(mode: TonightMode.ai),
      );
      expect(draft.toJson(), {
        'turn_id': 'turn-ai-literal',
        'text': 'What should I watch next?',
        'context_consent': false,
        'library_consent': false,
        'spoilers_allowed': false,
        'next_pick_mode': 'ai',
        'use_library_evidence': false,
      });
    },
  );

  test('conversation result maps typed AI source and failure status', () {
    final result = parseConversationResult({
      'turn_id': '452755e1-6335-482e-b078-ff300e7200dd',
      'state': 'completed',
      'reply': 'The model is unavailable.',
      'next_pick_state': 'uncertain',
      'next_pick_source': 'ai',
      'next_pick_status': 'provider_unavailable',
      'recommendations': [],
    });
    expect(result.nextPickSource, ConversationNextPickSource.ai);
    expect(
      result.nextPickStatus,
      ConversationNextPickStatus.providerUnavailable,
    );
    expect(result.cards, isEmpty);
  });

  testWidgets('typed target and spoiler permission survive retry unchanged', (
    tester,
  ) async {
    const session = 'discussion-retry';
    const thread = '452755e1-6335-482e-b078-ff300e7200dd';
    final key = (session: session as Object, thread: thread);
    final container = ProviderContainer();
    addTearDown(container.dispose);
    final repository = _RetryRepository(
      container.read(instanceControllerProvider.notifier),
    );
    tester.view.devicePixelRatio = 1;
    tester.view.physicalSize = const Size(440, 960);
    addTearDown(tester.view.resetDevicePixelRatio);
    addTearDown(tester.view.resetPhysicalSize);

    await tester.pumpWidget(
      ProviderScope(
        overrides: [
          conversationModelProvider(session)
              .overrideWith((ref) async => ConversationProvider.compatible),
          savedConversationProvider(key).overrideWith((ref) async => []),
          voiceInputProvider.overrideWithValue(FixtureVoiceInput()),
          conversationRepositoryProvider.overrideWith((ref) => repository),
        ],
        child: MaterialApp(
          theme: MiloTheme.dark,
          home: const ConversationThreadScreen(
            session: session,
            thread: thread,
          ),
        ),
      ),
    );
    await tester.pumpAndSettle();
    await tester.tap(find.byTooltip('Conversation options'));
    await tester.pumpAndSettle();
    await tester.tap(find.byType(DropdownButtonFormField<String>));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Show').last);
    await tester.pumpAndSettle();

    final nextPickToggle = find.widgetWithText(
      SwitchListTile,
      'Find one thing to watch',
    );
    await tester.ensureVisible(nextPickToggle);
    await tester.pumpAndSettle();
    await tester.tap(nextPickToggle);
    await tester.pumpAndSettle();
    final genreField = find.byWidgetPredicate(
      (widget) =>
          widget is DropdownButtonFormField<String> &&
          widget.decoration.labelText == 'Genre (optional)',
    );
    await tester.ensureVisible(genreField);
    await tester.pumpAndSettle();
    await tester.tap(genreField);
    await tester.pumpAndSettle();
    await tester.tap(find.text('Comedy').last);
    await tester.pumpAndSettle();
    final useSavedTaste = find.widgetWithText(
      SwitchListTile,
      'Use saved taste',
    );
    await tester.ensureVisible(useSavedTaste);
    await tester.pumpAndSettle();
    await tester.tap(useSavedTaste);
    await tester.pumpAndSettle();

    await tester.enterText(_field('Exact title'), 'Europa Signal');
    await tester.enterText(_field('Release year (optional)'), '2024');
    await tester.enterText(_field('Season (optional)'), '2');
    await tester.enterText(_field('Episode number (optional)'), '4');
    final spoilerSwitch = find.widgetWithText(
      SwitchListTile,
      'Allow spoilers for Europa Signal',
    );
    await tester.ensureVisible(spoilerSwitch);
    await tester.pumpAndSettle();
    await tester.tap(spoilerSwitch);
    await tester.pump();
    await tester.enterText(_field('Exact title'), 'Signal from Europa');
    await tester.pump();
    expect(
      tester
          .widget<SwitchListTile>(
            find.widgetWithText(
              SwitchListTile,
              'Allow spoilers for Signal from Europa',
            ),
          )
          .value,
      isFalse,
    );
    final updatedSpoilerSwitch = find.widgetWithText(
      SwitchListTile,
      'Allow spoilers for Signal from Europa',
    );
    await tester.ensureVisible(updatedSpoilerSwitch);
    await tester.pumpAndSettle();
    await tester.tap(updatedSpoilerSwitch);
    await tester.pump();
    await tester.tap(find.text('Done'));
    await tester.pumpAndSettle();

    await tester.enterText(find.byType(TextField).last, 'What happens next?');
    await tester.tap(find.byTooltip('Send message'));
    await tester.pumpAndSettle();
    expect(find.text('Retry message'), findsOneWidget);
    final first = repository.drafts.single;
    expect(first.discussion?.toJson(), {
      'type': 'show',
      'title': 'Signal from Europa',
      'year': 2024,
      'episode': {'numbering': 'season', 'season': 2, 'number': 4},
    });
    expect(first.spoilers, isTrue);
    expect(first.nextPick!.toJson(), {
      'genre': 'Comedy',
      'use_taste_profile': true,
    });

    await tester.tap(find.text('Retry message'));
    await tester.pumpAndSettle();
    expect(repository.drafts, [first, first]);
    expect(tester.takeException(), isNull);
  });
}

class _RetryRepository extends ConversationRepository {
  _RetryRepository(super.controller);

  final drafts = <ConversationDraft>[];

  @override
  Future<ConversationResult> submit(
    Object session,
    String thread,
    ConversationDraft draft,
    CancelToken cancel,
  ) async {
    drafts.add(draft);
    final ConversationResult result = (
      id: draft.id,
      state: drafts.length == 1 ? 'failed' : 'completed',
      reply: drafts.length == 1 ? '' : 'Done.',
      proposal: null,
      tasteProposal: null,
      nextPickState: null,
      nextPickSource: null,
      nextPickStatus: null,
      cards:
          <
            ({DiscoveryItem item, String reason, String? candidateImpressionId})
          >[],
    );
    return result;
  }
}

Finder _field(String label) => find.byWidgetPredicate(
  (widget) => widget is TextField && widget.decoration?.labelText == label,
);
