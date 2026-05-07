import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import '../../../app/theme/colors.dart';
import '../controller/chat_controller.dart';
import '../models/chat_models.dart';
import '../widgets/chat_widgets.dart';
import '../../../app/shell/connection_indicator.dart';

class ChatScreen extends ConsumerStatefulWidget {
  const ChatScreen({super.key});

  @override
  ConsumerState<ChatScreen> createState() => _ChatScreenState();
}

class _ChatScreenState extends ConsumerState<ChatScreen> {
  final _composerController = TextEditingController();
  final _scrollController = ScrollController();
  int? _consumedDraftNonce;
  String _lastScrollSignature = '';

  @override
  void dispose() {
    _composerController.dispose();
    _scrollController.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final state = ref.watch(chatControllerProvider);
    final draft = ref.watch(chatComposerDraftProvider);
    final connectionState = ref.watch(connectionStatusProvider);
    final isOffline =
        connectionState == ConnectionStatus.disconnected ||
        connectionState == ConnectionStatus.error;

    if (draft != null && draft.nonce != _consumedDraftNonce) {
      _consumedDraftNonce = draft.nonce;
      _composerController.text = draft.text;
      if (draft.handoff != null) {
        ref
            .read(chatControllerProvider.notifier)
            .setPendingHandoff(draft.handoff);
      }
      WidgetsBinding.instance.addPostFrameCallback((_) {
        ref.read(chatComposerDraftProvider.notifier).state = null;
      });
    }

    _scrollToBottomWhenMessagesChange(state.messages);

    return Scaffold(
      backgroundColor: MiloColors.surface,
      resizeToAvoidBottomInset: false,
      body: SafeArea(
        bottom: false,
        child: Column(
          children: [
            if (isOffline)
              Container(
                width: double.infinity,
                color: MiloColors.surfaceContainerHighest,
                padding: const EdgeInsets.symmetric(
                  horizontal: 16,
                  vertical: 8,
                ),
                child: Row(
                  mainAxisAlignment: MainAxisAlignment.center,
                  children: [
                    const Icon(
                      Icons.offline_bolt_rounded,
                      size: 16,
                      color: MiloColors.onSurfaceVariant,
                    ),
                    const SizedBox(width: 8),
                    const Flexible(
                      child: Text(
                        'You are offline. Sending is disabled.',
                        style: TextStyle(
                          fontFamily: 'Inter',
                          fontSize: 12,
                          color: MiloColors.onSurfaceVariant,
                        ),
                      ),
                    ),
                  ],
                ),
              ),
            Expanded(child: _buildBody(state)),
            if (state.error != null) _ErrorBanner(state: state, ref: ref),
            AnimatedPadding(
              duration: const Duration(milliseconds: 180),
              curve: Curves.easeOutCubic,
              padding: EdgeInsets.only(
                bottom: MediaQuery.viewInsetsOf(context).bottom,
              ),
              child: ChatComposer(
                controller: _composerController,
                isSending: state.isSending,
                isOffline: isOffline,
                onSend: (text) async {
                  if (isOffline) return;
                  final currentText = text;
                  _composerController.clear();
                  await ref
                      .read(chatControllerProvider.notifier)
                      .sendMessage(currentText);

                  if (ref.read(chatControllerProvider).error != null &&
                      mounted &&
                      _composerController.text.isEmpty) {
                    _composerController.text = currentText;
                  }
                },
              ),
            ),
          ],
        ),
      ),
    );
  }

  Widget _buildBody(ChatState state) {
    if (state.isLoading) {
      return const Center(child: CircularProgressIndicator());
    }

    if (state.messages.isEmpty && state.error == null) {
      return const _EmptyChatState();
    }

    return ListView.builder(
      controller: _scrollController,
      keyboardDismissBehavior: ScrollViewKeyboardDismissBehavior.onDrag,
      padding: const EdgeInsets.fromLTRB(20, 12, 20, 16),
      itemCount: state.messages.length,
      itemBuilder: (context, index) {
        final message = state.messages[index];
        final previous = index > 0 ? state.messages[index - 1] : null;
        return _ChatMessageBlock(
          message: message,
          showTimestamp: _shouldShowTimestamp(previous, message),
        );
      },
    );
  }

  bool _shouldShowTimestamp(ChatMessage? previous, ChatMessage current) {
    if (previous == null) return true;
    return current.createdAt.difference(previous.createdAt).inMinutes.abs() >=
        15;
  }

  void _scrollToBottomWhenMessagesChange(List<ChatMessage> messages) {
    final signature = _scrollSignature(messages);
    if (signature == _lastScrollSignature) return;
    _lastScrollSignature = signature;
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (!_scrollController.hasClients) return;
      _scrollController.animateTo(
        _scrollController.position.maxScrollExtent,
        duration: const Duration(milliseconds: 220),
        curve: Curves.easeOutCubic,
      );
    });
  }

  String _scrollSignature(List<ChatMessage> messages) {
    if (messages.isEmpty) return 'empty';
    final last = messages.last;
    final textLength = last.contents.whereType<ChatTextContent>().fold<int>(
      0,
      (sum, content) => sum + content.text.length,
    );
    return '${messages.length}:${last.id}:$textLength:${last.contents.length}';
  }
}

class _ChatMessageBlock extends StatelessWidget {
  const _ChatMessageBlock({required this.message, required this.showTimestamp});

  final ChatMessage message;
  final bool showTimestamp;

  bool get _isUser => message.role == ChatMessageRole.user;

  @override
  Widget build(BuildContext context) {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        if (showTimestamp) _TimestampDivider(time: message.createdAt),
        ...message.contents.map(_buildContent),
        const SizedBox(height: 8),
      ],
    );
  }

  Widget _buildContent(ChatMessageContent content) {
    if (content is ChatTextContent) {
      return _isUser
          ? ChatUserBubble(text: content.text)
          : ChatBubblelessAssistantText(text: content.text);
    }
    if (content is ChatRecommendationContent) {
      return _AssistantCardShell(child: RecommendationCard(content: content));
    }
    if (content is ChatMemoryProposalContent) {
      return _AssistantCardShell(child: MemoryProposalCard(content: content));
    }
    if (content is ChatGraphSnippetContent) {
      return _AssistantCardShell(child: GraphSnippet(snippet: content.snippet));
    }
    if (content is ChatTitleCardsContent) {
      return _AssistantCardShell(child: TitleCardsList(content: content));
    }
    if (content is ChatConfirmActionContent) {
      return _AssistantCardShell(child: ConfirmActionCard(content: content));
    }
    return const SizedBox.shrink();
  }
}

class _AssistantCardShell extends StatelessWidget {
  const _AssistantCardShell({required this.child});

  final Widget child;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.only(left: 0, right: 0, top: 6, bottom: 6),
      child: Align(alignment: Alignment.centerLeft, child: child),
    );
  }
}

class _TimestampDivider extends StatelessWidget {
  const _TimestampDivider({required this.time});

  final DateTime time;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.only(top: 8, bottom: 16),
      child: Text(
        _formatTime(time),
        textAlign: TextAlign.center,
        style: TextStyle(
          fontFamily: 'Inter',
          color: MiloColors.onSurfaceVariant.withValues(alpha: 0.72),
          fontSize: 13,
          fontWeight: FontWeight.w600,
        ),
      ),
    );
  }

  String _formatTime(DateTime value) {
    final local = value.toLocal();
    final hour = local.hour == 0
        ? 12
        : local.hour > 12
        ? local.hour - 12
        : local.hour;
    final minute = local.minute.toString().padLeft(2, '0');
    return '$hour:$minute';
  }
}

class _EmptyChatState extends StatelessWidget {
  const _EmptyChatState();

  @override
  Widget build(BuildContext context) {
    return Center(
      child: Padding(
        padding: const EdgeInsets.symmetric(horizontal: 32),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            Icon(
              Icons.chat_bubble_outline_rounded,
              size: 48,
              color: MiloColors.onSurfaceVariant.withValues(alpha: 0.5),
            ),
            const SizedBox(height: 16),
            Text(
              'Start a conversation',
              style: TextStyle(
                fontFamily: 'Inter',
                color: MiloColors.onSurfaceVariant.withValues(alpha: 0.8),
                fontSize: 16,
                fontWeight: FontWeight.w500,
              ),
            ),
            const SizedBox(height: 8),
            Text(
              'Ask Milo for recommendations or chat about movies.',
              style: TextStyle(
                fontFamily: 'Inter',
                color: MiloColors.onSurfaceVariant.withValues(alpha: 0.6),
                fontSize: 14,
              ),
              textAlign: TextAlign.center,
            ),
          ],
        ),
      ),
    );
  }
}

class _ErrorBanner extends StatelessWidget {
  const _ErrorBanner({required this.state, required this.ref});

  final ChatState state;
  final WidgetRef ref;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.symmetric(horizontal: 20, vertical: 8),
      child: Container(
        padding: const EdgeInsets.all(12),
        decoration: BoxDecoration(
          color: MiloColors.error.withValues(alpha: 0.1),
          borderRadius: BorderRadius.circular(8),
        ),
        child: Row(
          children: [
            const Icon(Icons.error_outline, color: MiloColors.error, size: 16),
            const SizedBox(width: 8),
            Expanded(
              child: Text(
                state.error!,
                style: const TextStyle(
                  fontFamily: 'Inter',
                  color: MiloColors.error,
                  fontSize: 13,
                ),
              ),
            ),
            if (state.messages.isEmpty)
              IconButton(
                icon: const Icon(
                  Icons.refresh,
                  color: MiloColors.error,
                  size: 20,
                ),
                onPressed: () {
                  ref.read(chatControllerProvider.notifier).loadConversation();
                },
                padding: EdgeInsets.zero,
                constraints: const BoxConstraints(),
              ),
          ],
        ),
      ),
    );
  }
}
