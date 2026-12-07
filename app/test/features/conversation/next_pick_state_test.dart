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
  testWidgets(
    'renders next-pick result states with refine and Tonight actions',
    (tester) async {
      const session = 'next-pick-states';
      const thread = '452755e1-6335-482e-b078-ff300e7200dd';
      final key = (session: session as Object, thread: thread);
      const states = ['pick', 'no_fit', 'uncertain'];
      final turns = [
        for (var index = 0; index < states.length; index++)
          (
            text: 'Find one thing to watch ${index + 1}',
            result: (
              id: '452755e1-6335-482e-b078-ff300e7200d${index + 1}',
              state: 'completed',
              reply: '',
              proposal: null,
              tasteProposal: null,
              nextPickState: states[index],
              nextPickSource: null,
              nextPickStatus: null,
              cards:
                  const <
                    ({
                      DiscoveryItem item,
                      String reason,
                      String? candidateImpressionId,
                    })
                  >[],
            ),
          ),
      ];

      await tester.pumpWidget(
        ProviderScope(
          overrides: [
            conversationModelProvider(session)
                .overrideWith((ref) async => ConversationProvider.compatible),
            savedConversationProvider(key).overrideWith((ref) async => turns),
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

      expect(
        find.text('One pick, based on the filters you chose.'),
        findsNothing,
      );
      expect(
        find.text('Milo couldn’t show a verified pick for this turn.'),
        findsOneWidget,
      );
      expect(
        find.text('I couldn’t find a verified fit for those filters.'),
        findsOneWidget,
      );
      expect(
        find.text('I couldn’t verify enough to make a safe pick.'),
        findsOneWidget,
      );
      expect(find.text('Refine filters'), findsNWidgets(3));
      expect(find.text('Browse Tonight options'), findsNWidgets(3));
    },
  );
}
