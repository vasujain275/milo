import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import '../../../app/providers.dart';
import '../../discover/data/discover_models.dart';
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
  }) => ChatState(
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
  Timer? _flushTimer;
  String _pendingAssistantDelta = '';
  String _assistantText = '';
  final List<ChatRecommendationContent> _assistantRecommendationCards = [];
  final List<ChatMemoryProposalContent> _assistantMemoryProposals = [];
  String? _activeAssistantId;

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

    _activeAssistantId = assistantId;
    _assistantText = '';
    _assistantRecommendationCards.clear();
    _assistantMemoryProposals.clear();
    _pendingAssistantDelta = '';
    try {
      await _repository.streamAssistantReply(
        text.trim(),
        onDelta: (chunk) {
          _pendingAssistantDelta += chunk;
          _flushTimer ??= Timer(
            const Duration(milliseconds: 40),
            _flushAssistantDelta,
          );
        },
        onRecommendationCard: (card) {
          _assistantRecommendationCards.add(card);
          _syncAssistantMessage();
        },
        onMemoryProposal: (proposal) {
          _assistantMemoryProposals.add(proposal);
          _syncAssistantMessage();
        },
      );
      _flushAssistantDelta();
    } catch (e) {
      _flushAssistantDelta();
      state = state.copyWith(error: e.toString());
    } finally {
      _flushTimer?.cancel();
      _flushTimer = null;
      _activeAssistantId = null;
      state = state.copyWith(isSending: false);
    }
  }

  void _flushAssistantDelta() {
    _flushTimer?.cancel();
    _flushTimer = null;
    if (_pendingAssistantDelta.isEmpty || _activeAssistantId == null) return;

    _assistantText += _pendingAssistantDelta;
    _pendingAssistantDelta = '';
    _syncAssistantMessage();
  }

  void _syncAssistantMessage() {
    final assistantId = _activeAssistantId;
    if (assistantId == null || !mounted) return;

    final contents = <ChatMessageContent>[
      ChatTextContent(_assistantText),
      ..._assistantRecommendationCards,
      ..._assistantMemoryProposals,
    ];
    final updated = state.messages.map((message) {
      if (message.id != assistantId) return message;
      return ChatMessage(
        id: assistantId,
        role: ChatMessageRole.assistant,
        createdAt: message.createdAt,
        contents: contents,
      );
    }).toList();
    state = state.copyWith(messages: updated);
  }

  void recordRecommendationAction({
    required ChatRecommendationContent target,
    required String actionType,
  }) {
    if (!mounted || target.actedActions.contains(actionType)) return;

    final updatedTarget = target.copyWith(
      actedActions: [...target.actedActions, actionType],
    );
    _replaceRecommendationContentInStreamingBuffer(target, updatedTarget);

    var replaced = false;
    final updatedMessages = state.messages.map((message) {
      if (replaced) return message;

      final updatedContents = message.contents.map((content) {
        if (!replaced &&
            content is ChatRecommendationContent &&
            _sameRecommendationContent(content, target)) {
          replaced = true;
          return updatedTarget;
        }
        return content;
      }).toList();

      if (!replaced) return message;
      return ChatMessage(
        id: message.id,
        role: message.role,
        createdAt: message.createdAt,
        contents: updatedContents,
      );
    }).toList();

    if (!replaced) return;

    state = state.copyWith(
      messages: [
        ...updatedMessages,
        ChatMessage(
          id: 'assistant-action-${DateTime.now().microsecondsSinceEpoch}',
          role: ChatMessageRole.assistant,
          createdAt: DateTime.now(),
          contents: [ChatTextContent(_actionConfirmation(target, actionType))],
        ),
      ],
    );
  }

  void _replaceRecommendationContentInStreamingBuffer(
    ChatRecommendationContent target,
    ChatRecommendationContent replacement,
  ) {
    final index = _assistantRecommendationCards.indexWhere(
      (content) => _sameRecommendationContent(content, target),
    );
    if (index == -1) return;
    _assistantRecommendationCards[index] = replacement;
  }

  bool _sameRecommendationContent(
    ChatRecommendationContent current,
    ChatRecommendationContent target,
  ) {
    return current.card.unifiedTitleId == target.card.unifiedTitleId &&
        current.feedId == target.feedId &&
        current.sectionId == target.sectionId;
  }

  Future<void> confirmMemoryProposal(ChatMemoryProposalContent target) async {
    await _actOnMemoryProposal(target, 'confirmed');
  }

  Future<void> dismissMemoryProposal(ChatMemoryProposalContent target) async {
    await _actOnMemoryProposal(target, 'dismissed');
  }

  Future<void> _actOnMemoryProposal(
    ChatMemoryProposalContent target,
    String status,
  ) async {
    if (!mounted || target.acted) return;
    try {
      if (status == 'confirmed') {
        await _repository.confirmMemoryProposal(target.card.proposalId);
      } else {
        await _repository.dismissMemoryProposal(target.card.proposalId);
      }
      final updatedTarget = target.copyWith(status: status, acted: true);
      _replaceMemoryProposalContentInStreamingBuffer(target, updatedTarget);
      _replaceMemoryProposalInMessages(target, updatedTarget);
      state = state.copyWith(
        messages: [
          ...state.messages,
          ChatMessage(
            id: 'assistant-memory-${DateTime.now().microsecondsSinceEpoch}',
            role: ChatMessageRole.assistant,
            createdAt: DateTime.now(),
            contents: [
              ChatTextContent(
                status == 'confirmed'
                    ? 'Saved that memory.'
                    : 'Dismissed that memory suggestion.',
              ),
            ],
          ),
        ],
      );
    } catch (e) {
      state = state.copyWith(error: e.toString());
    }
  }

  void _replaceMemoryProposalContentInStreamingBuffer(
    ChatMemoryProposalContent target,
    ChatMemoryProposalContent replacement,
  ) {
    final index = _assistantMemoryProposals.indexWhere(
      (content) => content.card.proposalId == target.card.proposalId,
    );
    if (index == -1) return;
    _assistantMemoryProposals[index] = replacement;
  }

  void _replaceMemoryProposalInMessages(
    ChatMemoryProposalContent target,
    ChatMemoryProposalContent replacement,
  ) {
    var replaced = false;
    final updatedMessages = state.messages.map((message) {
      final updatedContents = message.contents.map((content) {
        if (!replaced &&
            content is ChatMemoryProposalContent &&
            content.card.proposalId == target.card.proposalId) {
          replaced = true;
          return replacement;
        }
        return content;
      }).toList();
      if (!replaced) return message;
      return ChatMessage(
        id: message.id,
        role: message.role,
        createdAt: message.createdAt,
        contents: updatedContents,
      );
    }).toList();
    if (replaced) {
      state = state.copyWith(messages: updatedMessages);
    }
  }

  String _actionConfirmation(
    ChatRecommendationContent target,
    String actionType,
  ) {
    final title = target.card.canonicalName;
    switch (actionType) {
      case DiscoverActionTypes.addToWatchlist:
        return 'Added $title to your watchlist.';
      case DiscoverActionTypes.markWatched:
        return 'Marked $title as watched.';
      case DiscoverActionTypes.hide:
        return 'Hidden $title from future recommendations.';
      case DiscoverActionTypes.blockTitle:
        return 'Blocked $title from future recommendations.';
      case DiscoverActionTypes.moreLikeThis:
        return 'I’ll show more like $title.';
      case DiscoverActionTypes.lessLikeThis:
        return 'I’ll show fewer like $title.';
      default:
        return 'Saved your feedback for $title.';
    }
  }

  @override
  void dispose() {
    _flushTimer?.cancel();
    super.dispose();
  }

  void stopSending() {
    _flushTimer?.cancel();
    _flushTimer = null;
    _activeAssistantId = null;
    state = state.copyWith(isSending: false);
  }
}
