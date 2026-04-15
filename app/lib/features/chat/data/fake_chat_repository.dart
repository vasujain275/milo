import '../models/chat_models.dart';

abstract class ChatRepository {
  Future<List<ChatMessage>> loadConversation();
  Future<ChatMessage> sendUserMessage(String text);
}

// Intentional fake chat until backend chat routes exist.
class FakeChatRepository implements ChatRepository {
  FakeChatRepository()
    : _conversation = [
        ChatMessage(
          id: 'milo-1',
          role: ChatMessageRole.assistant,
          createdAt: DateTime(2026, 4, 8, 19, 0),
          contents: const [
            ChatTextContent(
              'I kept the lane cinematic for tonight. Tell me what mood you want and I will build from there.',
            ),
          ],
        ),
        ChatMessage(
          id: 'user-1',
          role: ChatMessageRole.user,
          createdAt: DateTime(2026, 4, 8, 19, 1),
          contents: const [
            ChatTextContent('Something tense, stylish, and not too long.'),
          ],
        ),
        ChatMessage(
          id: 'milo-2',
          role: ChatMessageRole.assistant,
          createdAt: DateTime(2026, 4, 8, 19, 1, 20),
          contents: const [
            ChatTextContent('That points me toward a sharp, contained watch.'),
            ChatRecommendationContent(
              title: 'Vinland Saga',
              metadata: '2019 • Anime • 48 episodes',
              rationale:
                  'Because you liked brutal character arcs and slow-burn momentum.',
            ),
            ChatGraphSnippetContent(
              snippet:
                  'Shinichiro Watanabe → Cowboy Bebop → your 9/10 rating forms a clean style bridge.',
            ),
          ],
        ),
      ];

  final List<ChatMessage> _conversation;

  @override
  Future<List<ChatMessage>> loadConversation() async =>
      List.unmodifiable(_conversation);

  @override
  Future<ChatMessage> sendUserMessage(String text) async {
    final message = ChatMessage(
      id: 'user-${_conversation.length + 1}',
      role: ChatMessageRole.user,
      createdAt: DateTime.now(),
      contents: [ChatTextContent(text)],
    );
    _conversation.add(message);
    return message;
  }
}
