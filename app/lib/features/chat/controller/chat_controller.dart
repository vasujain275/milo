import 'package:flutter_riverpod/flutter_riverpod.dart';
import '../../../app/providers.dart';
import '../data/chat_api_repository.dart';
import '../models/chat_models.dart';

final chatRepositoryProvider = Provider<ChatRepository>(
  (ref) => ChatApiRepository(ref.watch(apiClientProvider)),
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
  const ChatState({
    this.messages = const [],
    this.isLoading = true,
    this.isSending = false,
    this.error,
  });
  final List<ChatMessage> messages;
  final bool isLoading;
  final bool isSending;
  final String? error;
  static const _unset = Object();
  ChatState copyWith({
    List<ChatMessage>? messages,
    bool? isLoading,
    bool? isSending,
    Object? error = _unset,
  }) =>
      ChatState(
        messages: messages ?? this.messages,
        isLoading: isLoading ?? this.isLoading,
        isSending: isSending ?? this.isSending,
        error: identical(error, _unset) ? this.error : error as String?,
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

    final userMessage = ChatMessage(
      id: 'user-${DateTime.now().microsecondsSinceEpoch}',
      role: ChatMessageRole.user,
      createdAt: DateTime.now(),
      contents: [ChatTextContent(text.trim())],
    );
    final assistantId = 'assistant-${DateTime.now().microsecondsSinceEpoch}';
    final assistantMessage = ChatMessage(
      id: assistantId,
      role: ChatMessageRole.assistant,
      createdAt: DateTime.now(),
      contents: const [ChatTextContent('')],
    );

    state = state.copyWith(
      messages: [...state.messages, userMessage, assistantMessage],
      isSending: true,
      error: null,
    );

    var assistantText = '';
    try {
      await _repository.streamAssistantReply(
        text.trim(),
        onDelta: (chunk) {
          assistantText += chunk;
          final updated = state.messages.map((message) {
            if (message.id != assistantId) return message;
            return ChatMessage(
              id: assistantId,
              role: ChatMessageRole.assistant,
              createdAt: message.createdAt,
              contents: [ChatTextContent(assistantText)],
            );
          }).toList();
          state = state.copyWith(messages: updated);
        },
      );
    } catch (e) {
      state = state.copyWith(error: e.toString());
    } finally {
      state = state.copyWith(isSending: false);
    }
  }
}
