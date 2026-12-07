import 'package:dio/dio.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart' hide Color;
import 'package:milo/app/theme/app_theme.dart';
import 'package:milo/features/commands/data/voice_input.dart';
import 'package:milo/features/conversation/data/conversation_repository.dart';
import 'package:milo/features/conversation/data/taste_proposal.dart';
import 'package:milo/features/conversation/presentation/conversation_thread_screen.dart';
import 'package:milo/features/instance/controller/instance_controller.dart';
import 'package:milo/features/instance/data/instance_api.dart';

import '../../support/fixture_voice_input.dart';

void main() {
  testWidgets('failed dismissal retries dismissal, never save', (tester) async {
    const session = 'taste-retry-test';
    const thread = '452755e1-6335-482e-b078-ff300e7200dd';
    final key = (session: session as Object, thread: thread);
    final calls = <bool>[];

    await tester.pumpWidget(
      ProviderScope(
        overrides: [
          conversationModelProvider(session)
              .overrideWith((ref) async => ConversationProvider.compatible),
          savedConversationProvider(key).overrideWith(
            (ref) async => [
              (
                text: 'I prefer mysteries.',
                result: (
                  id: 'a81f6010-7691-4b0f-9f9c-efe1bac695a6',
                  state: 'completed',
                  reply: 'Would you like me to remember that?',
                  proposal: null,
                  tasteProposal: parseTasteProposal({
                    'id': 'c41f6010-7691-4b0f-9f9c-efe1bac695a6',
                    'kind': 'inferred',
                    'scope': 'all',
                    'key': 'genre',
                    'value': 'mystery',
                    'polarity': 'like',
                    'expires_at': DateTime.now()
                        .add(const Duration(minutes: 2))
                        .toIso8601String(),
                  }),
                  nextPickState: null,
                  nextPickSource: null,
                  nextPickStatus: null,
                  cards: const [],
                ),
              ),
            ],
          ),
          voiceInputProvider.overrideWithValue(FixtureVoiceInput()),
          conversationRepositoryProvider.overrideWith((ref) {
            return _FailingDismissRepository(
              ref.read(instanceControllerProvider.notifier),
              calls,
            );
          }),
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
    await tester.tap(find.text('Not now'));
    await tester.pumpAndSettle();

    expect(calls, [false]);
    expect(find.text('Retry dismiss'), findsOneWidget);
    expect(find.text('Retry save'), findsNothing);
    expect(find.text('Save preference'), findsNothing);

    await tester.tap(find.text('Retry dismiss'));
    await tester.pumpAndSettle();
    expect(calls, [false, false]);
  });
}

class _FailingDismissRepository extends ConversationRepository {
  // The inherited positional parameter is named privately by its library.
  // ignore: use_super_parameters
  _FailingDismissRepository(InstanceController controller, this.calls)
    : super(controller);

  final List<bool> calls;

  @override
  Future<void> tasteProposal(
    Object session,
    String thread,
    TasteProposal expected,
    bool confirm,
    CancelToken cancel,
  ) async {
    calls.add(confirm);
    if (calls.length == 1) throw TasteProposalFailure.unexpected;
  }
}
