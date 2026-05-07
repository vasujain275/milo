import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_chat_types/flutter_chat_types.dart' as types;
import 'package:flutter_chat_ui/flutter_chat_ui.dart';
import '../../../app/theme/colors.dart';
import '../controller/chat_controller.dart';
import '../models/chat_models.dart';
import '../widgets/chat_widgets.dart';

class ChatScreen extends ConsumerStatefulWidget {
  const ChatScreen({super.key});
  @override
  ConsumerState<ChatScreen> createState() => _ChatScreenState();
}

class _ChatScreenState extends ConsumerState<ChatScreen> {
  final _composerController = TextEditingController();
  int? _consumedDraftNonce;

  late final types.User _currentUser = const types.User(id: 'user');
  late final types.User _assistantUser = const types.User(id: 'assistant');

  @override
  void dispose() {
    _composerController.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final state = ref.watch(chatControllerProvider);
    final draft = ref.watch(chatComposerDraftProvider);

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

    return Scaffold(
      backgroundColor: MiloColors.surface,
      resizeToAvoidBottomInset: false,
      body: SafeArea(
        bottom: false,
        child: Column(
          children: [
            if (state.isLoading)
              const Expanded(child: Center(child: CircularProgressIndicator()))
            else if (state.messages.isEmpty && state.error == null)
              Expanded(
                child: Center(
                  child: Column(
                    mainAxisSize: MainAxisSize.min,
                    children: [
                      Icon(
                        Icons.chat_bubble_outline_rounded,
                        size: 48,
                        color: MiloColors.onSurfaceVariant.withValues(
                          alpha: 0.5,
                        ),
                      ),
                      const SizedBox(height: 16),
                      Text(
                        'Start a conversation',
                        style: TextStyle(
                          fontFamily: 'Inter',
                          color: MiloColors.onSurfaceVariant.withValues(
                            alpha: 0.8,
                          ),
                          fontSize: 16,
                          fontWeight: FontWeight.w500,
                        ),
                      ),
                      const SizedBox(height: 8),
                      Text(
                        'Ask Milo for recommendations or chat about movies.',
                        style: TextStyle(
                          fontFamily: 'Inter',
                          color: MiloColors.onSurfaceVariant.withValues(
                            alpha: 0.6,
                          ),
                          fontSize: 14,
                        ),
                        textAlign: TextAlign.center,
                      ),
                    ],
                  ),
                ),
              )
            else
              Expanded(
                child: Chat(
                  messages: state.messages.reversed
                      .map((msg) => _convertMessage(msg))
                      .expand((list) => list)
                      .toList(),
                  user: _currentUser,
                  onSendPressed: (_) {}, // Handled by custom composer
                  theme: const DefaultChatTheme(
                    backgroundColor: MiloColors.surface,
                    primaryColor: MiloColors.primary,
                    secondaryColor: MiloColors.surfaceContainerLow,
                    bubbleMargin: EdgeInsets.only(
                      left: 20,
                      right: 20,
                      bottom: 6,
                    ),
                    messageBorderRadius: 22,
                    messageInsetsHorizontal: 18,
                    messageInsetsVertical: 12,
                    sentMessageBodyTextStyle: TextStyle(
                      fontFamily: 'Inter',
                      color: MiloColors.onPrimary,
                      fontSize: 16,
                      fontWeight: FontWeight.w500,
                      height: 1.45,
                    ),
                    receivedMessageBodyTextStyle: TextStyle(
                      fontFamily: 'Inter',
                      color: MiloColors.onSurface,
                      fontSize: 16,
                      fontWeight: FontWeight.w400,
                      height: 1.55,
                    ),
                    receivedMessageBodyBoldTextStyle: TextStyle(
                      fontFamily: 'Inter',
                      color: MiloColors.onSurface,
                      fontSize: 16,
                      fontWeight: FontWeight.w700,
                      height: 1.55,
                    ),
                    receivedMessageBodyLinkTextStyle: TextStyle(
                      fontFamily: 'Inter',
                      color: MiloColors.primary,
                      fontSize: 16,
                      fontWeight: FontWeight.w500,
                      height: 1.55,
                    ),
                  ),
                  customMessageBuilder: (message, {required int messageWidth}) {
                    if (message.metadata?['type'] == 'recommendation') {
                      return RecommendationCard(
                        content: message.metadata!['content'],
                      );
                    }
                    if (message.metadata?['type'] == 'memory') {
                      return MemoryProposalCard(
                        content: message.metadata!['content'],
                      );
                    }
                    if (message.metadata?['type'] == 'graph') {
                      return GraphSnippet(
                        snippet: message.metadata!['snippet'],
                      );
                    }
                    if (message.metadata?['type'] == 'title_cards') {
                      return TitleCardsList(
                        content: message.metadata!['content'],
                      );
                    }
                    if (message.metadata?['type'] == 'confirm_action') {
                      return ConfirmActionCard(
                        content: message.metadata!['content'],
                      );
                    }
                    return const SizedBox.shrink();
                  },
                  customBottomWidget: const SizedBox.shrink(),
                ),
              ),
            if (state.error != null)
              Padding(
                padding: const EdgeInsets.symmetric(
                  horizontal: 20,
                  vertical: 8,
                ),
                child: Container(
                  padding: const EdgeInsets.all(12),
                  decoration: BoxDecoration(
                    color: MiloColors.error.withValues(alpha: 0.1),
                    borderRadius: BorderRadius.circular(8),
                  ),
                  child: Row(
                    children: [
                      const Icon(
                        Icons.error_outline,
                        color: MiloColors.error,
                        size: 16,
                      ),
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
                            ref
                                .read(chatControllerProvider.notifier)
                                .loadConversation();
                          },
                          padding: EdgeInsets.zero,
                          constraints: const BoxConstraints(),
                        ),
                    ],
                  ),
                ),
              ),
            AnimatedPadding(
              duration: const Duration(milliseconds: 180),
              padding: EdgeInsets.only(
                bottom: MediaQuery.viewInsetsOf(context).bottom,
              ),
              child: ChatComposer(
                controller: _composerController,
                isSending: state.isSending,
                onSend: (text) async {
                  final currentText = text;
                  _composerController.clear();
                  await ref
                      .read(chatControllerProvider.notifier)
                      .sendMessage(currentText);

                  if (ref.read(chatControllerProvider).error != null &&
                      mounted) {
                    if (_composerController.text.isEmpty) {
                      _composerController.text = currentText;
                    }
                  }
                },
              ),
            ),
          ],
        ),
      ),
    );
  }

  List<types.Message> _convertMessage(ChatMessage message) {
    final author = message.role == ChatMessageRole.user
        ? _currentUser
        : _assistantUser;

    return message.contents.map((content) {
      if (content is ChatTextContent) {
        return types.TextMessage(
          id: '${message.id}_${content.hashCode}',
          author: author,
          text: content.text,
          createdAt: message.createdAt.millisecondsSinceEpoch,
        );
      }
      return types.CustomMessage(
        id: '${message.id}_${content.hashCode}',
        author: author,
        createdAt: message.createdAt.millisecondsSinceEpoch,
        metadata: {
          'type': _getContentType(content),
          if (content is ChatRecommendationContent) 'content': content,
          if (content is ChatMemoryProposalContent) 'content': content,
          if (content is ChatGraphSnippetContent) 'snippet': content.snippet,
          if (content is ChatTitleCardsContent) 'content': content,
          if (content is ChatConfirmActionContent) 'content': content,
        },
      );
    }).toList();
  }

  String _getContentType(dynamic content) {
    if (content is ChatRecommendationContent) return 'recommendation';
    if (content is ChatMemoryProposalContent) return 'memory';
    if (content is ChatGraphSnippetContent) return 'graph';
    if (content is ChatTitleCardsContent) return 'title_cards';
    if (content is ChatConfirmActionContent) return 'confirm_action';
    return 'unknown';
  }
}
