import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart' hide Color;
import 'package:milo/app/theme/app_theme.dart';
import 'package:milo/features/commands/data/voice_input.dart';
import 'package:milo/features/conversation/data/conversation_repository.dart';
import 'package:milo/features/conversation/presentation/conversation_thread_screen.dart';
import 'package:milo/features/discovery/data/discovery_repository.dart';
import 'package:milo/features/instance/data/instance_api.dart';

import '../../support/fixture_voice_input.dart';

void main() {
  testWidgets('only typed AI success receives the AI Tonight badge', (
    tester,
  ) async {
    const session = 'ai-next-pick-presentation';
    const thread = '452755e1-6335-482e-b078-ff300e7200dd';
    final key = (session: session as Object, thread: thread);
    const title = {
      'id': '117',
      'type': 'movie',
      'title': 'The Long Way Home',
      'year': 2024,
    };
    final turn = (
      text: 'What should I watch next?',
      result: (
        id: '452755e1-6335-482e-b078-ff300e7200d1',
        state: 'completed',
        reply: 'Try The Long Way Home for its hopeful mystery.',
        proposal: null,
        tasteProposal: null,
        nextPickState: 'pick',
        nextPickSource: ConversationNextPickSource.ai,
        nextPickStatus: ConversationNextPickStatus.success,
        cards: [
          (
            item: parseDiscoveryItem(title),
            reason: 'A compact mystery with a hopeful ending.',
            candidateImpressionId: '20000000-0000-4000-8000-000000000001',
          ),
        ],
      ),
    );

    await tester.pumpWidget(
      ProviderScope(
        overrides: [
          conversationModelProvider(session)
              .overrideWith((ref) async => ConversationProvider.compatible),
          savedConversationProvider(key).overrideWith((ref) async => [turn]),
          voiceInputProvider.overrideWithValue(FixtureVoiceInput()),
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

    expect(find.text('AI Tonight pick'), findsOneWidget);
    expect(
      find.byKey(const ValueKey('conversation-ai-pick-badge')),
      findsOneWidget,
    );
    expect(find.text('The Long Way Home'), findsOneWidget);
    expect(find.text('Refine filters'), findsOneWidget);
  });
}
