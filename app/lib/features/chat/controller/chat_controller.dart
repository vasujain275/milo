import 'dart:async';

import 'package:dio/dio.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../app/providers.dart';
import '../../../core/api/api_client.dart';
import '../../discover/data/discover_models.dart';
import '../data/chat_api_repository.dart';
import '../models/chat_models.dart';

final chatRepositoryProvider = Provider<ChatRepository>(
  (ref) => ChatApiRepository(ref.watch(apiClientProvider)),
);

/// One-shot prefill for Ask Milo handoff from other surfaces.
final chatComposerDraftProvider = StateProvider<AskMiloDraft?>((ref) => null);

class AskMiloDraft {
  const AskMiloDraft({required this.text, required this.nonce, this.handoff});

  final String text;
  // Forces Riverpod listeners to treat repeated same-text drafts as new events.
  final int nonce;
  final ChatHandoffContext? handoff;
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
  final List<ChatConfirmActionContent> _assistantConfirmActions = [];
  String? _activeRunId;
  String? _assistantMessageId;
  String? _conversationId;
  ChatHandoffContext? _pendingHandoff;

  void setPendingHandoff(ChatHandoffContext? handoff) {
    if (handoff != null) {
      _pendingHandoff = handoff;
    }
  }

  Future<void> loadConversation() async {
    state = state.copyWith(isLoading: true, error: null);
    try {
      final conversation = await _repository.loadConversation();
      _conversationId = conversation.conversationId ?? _conversationId;
      state = state.copyWith(messages: conversation.messages, isLoading: false);
    } catch (e) {
      state = state.copyWith(isLoading: false, error: _friendlyError(e));
    }
  }

  Future<void> sendMessage(String text) async {
    final trimmed = text.trim();
    if (trimmed.isEmpty || state.isSending) return;

    final now = DateTime.now();
    final optimisticUserMessage = ChatMessage(
      id: 'user-${now.microsecondsSinceEpoch}',
      role: ChatMessageRole.user,
      createdAt: now,
      contents: [ChatTextContent(trimmed)],
    );

    state = state.copyWith(
      messages: [...state.messages, optimisticUserMessage],
      isSending: true,
      error: null,
    );

    _assistantText = '';
    _pendingAssistantDelta = '';
    _assistantRecommendationCards.clear();
    _assistantMemoryProposals.clear();
    _assistantConfirmActions.clear();
    _flushTimer?.cancel();
    _flushTimer = null;
    _assistantMessageId = null;
    _activeRunId = null;

    final handoffToSend = _pendingHandoff;
    _pendingHandoff = null;

    try {
      final response = await _repository.sendMessage(
        trimmed,
        conversationId: _conversationId,
        handoff: handoffToSend,
      );
      _conversationId = response.conversationId ?? _conversationId;

      if (!mounted) return;

      final userMessage = response.userMessage ?? optimisticUserMessage;
      state = _replaceMessageById(optimisticUserMessage.id, userMessage);

      final runId = response.runId;
      if (runId.isEmpty) {
        state = state.copyWith(
          error: 'Chat run did not start.',
          isSending: false,
        );
        return;
      }

      final assistantMessageId = 'assistant-$runId';
      _assistantMessageId = assistantMessageId;
      _activeRunId = runId;
      state = state.copyWith(
        messages: [
          ...state.messages,
          ChatMessage(
            id: assistantMessageId,
            role: ChatMessageRole.assistant,
            createdAt: DateTime.now(),
            contents: const [ChatTextContent('')],
          ),
        ],
      );

      await _repository.streamRunEvents(
        runId,
        onRunStatus: (status) {
          if (!_isCurrentRun(runId)) return;
          if (status == chatRunCompletedStatus ||
              status == chatRunStoppedStatus) {
            return;
          }
        },
        onMessageDelta: (chunk) {
          if (!_isCurrentRun(runId)) return;
          _pendingAssistantDelta += chunk;
          _flushTimer ??= Timer(
            const Duration(milliseconds: 40),
            _flushAssistantDelta,
          );
        },
        onMessageCompleted: (contents) {
          if (!_isCurrentRun(runId)) return;
          _flushAssistantDelta();
          _finalizeAssistantContents(contents);
        },
        onRunError: (message) {
          if (!_isCurrentRun(runId)) return;
          _flushAssistantDelta();
          state = state.copyWith(error: message);
        },
      );

      _flushAssistantDelta();
    } catch (e) {
      _flushAssistantDelta();
      if (handoffToSend != null) {
        _pendingHandoff = handoffToSend;
      }
      if (mounted) {
        state = state.copyWith(error: _friendlyError(e));
      }
    } finally {
      _flushTimer?.cancel();
      _flushTimer = null;
      _assistantMessageId = null;
      _activeRunId = null;
      if (mounted) {
        state = state.copyWith(isSending: false);
      }
    }
  }

  void _flushAssistantDelta() {
    _flushTimer?.cancel();
    _flushTimer = null;
    if (_pendingAssistantDelta.isEmpty) return;
    if (_assistantMessageId == null || !mounted) return;

    _assistantText += _pendingAssistantDelta;
    _pendingAssistantDelta = '';
    _syncAssistantMessage();
  }

  void _finalizeAssistantContents(List<ChatMessageContent> contents) {
    if (_assistantMessageId == null || !mounted) return;

    final msgs = List<ChatMessage>.from(state.messages);
    final idx = msgs.indexWhere((m) => m.id == _assistantMessageId);
    if (idx != -1) {
      final old = msgs[idx];
      msgs[idx] = ChatMessage(
        id: old.id,
        role: old.role,
        createdAt: old.createdAt,
        contents: contents,
      );
      state = state.copyWith(messages: msgs);
    }
  }

  void _syncAssistantMessage() {
    final assistantId = _assistantMessageId;
    if (assistantId == null || !mounted) return;

    final contents = <ChatMessageContent>[
      ChatTextContent(_assistantText),
      ..._assistantRecommendationCards,
      ..._assistantMemoryProposals,
      ..._assistantConfirmActions,
    ];
    state = state.copyWith(
      messages: state.messages.map((message) {
        if (message.id != assistantId) return message;
        return ChatMessage(
          id: assistantId,
          role: ChatMessageRole.assistant,
          createdAt: message.createdAt,
          contents: contents,
        );
      }).toList(),
    );
  }

  ChatState _replaceMessageById(String messageId, ChatMessage replacement) {
    var replaced = false;
    final messages = state.messages.map((message) {
      if (message.id != messageId) return message;
      replaced = true;
      return replacement;
    }).toList();

    if (!replaced) {
      messages.add(replacement);
    }

    return state.copyWith(messages: messages);
  }

  bool _isCurrentRun(String runId) {
    return mounted && _activeRunId == runId;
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
      state = state.copyWith(error: _friendlyError(e));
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

  Future<void> confirmAction(ChatConfirmActionContent target) async {
    await _actOnConfirmAction(target, true);
  }

  Future<void> cancelAction(ChatConfirmActionContent target) async {
    await _actOnConfirmAction(target, false);
  }

  Future<void> _actOnConfirmAction(
    ChatConfirmActionContent target,
    bool isConfirm,
  ) async {
    if (!mounted || target.status != 'pending') return;
    try {
      final status = isConfirm
          ? await _repository.confirmAction(target.actionId)
          : await _repository.cancelAction(target.actionId);

      final updatedTarget = target.copyWith(
        status: status ?? (isConfirm ? 'confirmed' : 'canceled'),
      );
      _replaceConfirmActionContentInStreamingBuffer(target, updatedTarget);
      _replaceConfirmActionInMessages(target, updatedTarget);
    } catch (e) {
      state = state.copyWith(error: _friendlyError(e));
      final failedTarget = target.copyWith(status: 'failed');
      _replaceConfirmActionContentInStreamingBuffer(target, failedTarget);
      _replaceConfirmActionInMessages(target, failedTarget);
    }
  }

  void _replaceConfirmActionContentInStreamingBuffer(
    ChatConfirmActionContent target,
    ChatConfirmActionContent replacement,
  ) {
    final index = _assistantConfirmActions.indexWhere(
      (content) => content.actionId == target.actionId,
    );
    if (index == -1) return;
    _assistantConfirmActions[index] = replacement;
  }

  void _replaceConfirmActionInMessages(
    ChatConfirmActionContent target,
    ChatConfirmActionContent replacement,
  ) {
    var replaced = false;
    final updatedMessages = state.messages.map((message) {
      final updatedContents = message.contents.map((content) {
        if (!replaced &&
            content is ChatConfirmActionContent &&
            content.actionId == target.actionId) {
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

  String _friendlyError(Object error) {
    if (error is DioException) return error.userMessage;
    return 'Something went wrong. Please try again.';
  }

  @override
  void dispose() {
    _flushTimer?.cancel();
    super.dispose();
  }

  void stopSending() {
    final runId = _activeRunId;
    _flushAssistantDelta();
    _flushTimer?.cancel();
    _flushTimer = null;
    _pendingAssistantDelta = '';
    _activeRunId = null;
    _assistantMessageId = null;
    if (mounted) {
      state = state.copyWith(isSending: false);
    }
    if (runId == null) return;

    unawaited(
      _repository.stopRun(runId).catchError((Object error) {
        if (!mounted) return;
        state = state.copyWith(error: _friendlyError(error));
      }),
    );
  }
}
