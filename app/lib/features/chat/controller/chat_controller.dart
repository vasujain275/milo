import 'package:flutter_riverpod/flutter_riverpod.dart';
import '../data/fake_chat_repository.dart';
import '../models/chat_models.dart';

final chatRepositoryProvider = Provider<ChatRepository>(
  (ref) => FakeChatRepository(),
);

/// One-shot prefill for Ask Milo handoff from other surfaces.
final chatComposerDraftProvider = StateProvider<AskMiloDraft?>((ref) => null);

class AskMiloDraft {
  const AskMiloDraft({required this.text, required this.nonce});

  final String text;
  // Forces Riverpod listeners to treat repeated same-text drafts as new events.
  final int nonce;
}

final chatControllerProvider = StateNotifierProvider<ChatController, ChatState>(
  (ref) {
    return ChatController(ref.watch(chatRepositoryProvider));
  },
);

class ChatState {
  const ChatState({this.messages = const [], this.isLoading = true});
  final List<ChatMessage> messages;
  final bool isLoading;
  ChatState copyWith({List<ChatMessage>? messages, bool? isLoading}) =>
      ChatState(
        messages: messages ?? this.messages,
        isLoading: isLoading ?? this.isLoading,
      );
}

class ChatController extends StateNotifier<ChatState> {
  ChatController(this._repository) : super(const ChatState()) {
    loadConversation();
  }
  final ChatRepository _repository;
  Future<void> loadConversation() async {
    state = state.copyWith(isLoading: true);
    final messages = await _repository.loadConversation();
    state = state.copyWith(messages: messages, isLoading: false);
  }

  Future<void> sendMessage(String text) async {
    if (text.trim().isEmpty) return;
    final message = await _repository.sendUserMessage(text.trim());
    state = state.copyWith(messages: [...state.messages, message]);
  }
}
