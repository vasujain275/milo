import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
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
            Expanded(
              child: ListView.separated(
                padding: const EdgeInsets.fromLTRB(20, 24, 20, 100),
                itemCount: state.messages.length,
                separatorBuilder: (_, _) => const SizedBox(height: 32),
                itemBuilder: (context, index) =>
                    _MessageView(message: state.messages[index]),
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
                    ],
                  ),
                ),
              ),
            AnimatedPadding(
              duration: const Duration(milliseconds: 180),
              padding: EdgeInsets.only(
                bottom: MediaQuery.viewInsetsOf(context).bottom > 0
                    ? MediaQuery.viewInsetsOf(context).bottom
                    : (MediaQuery.paddingOf(context).bottom == 0
                          ? 84.0
                          : MediaQuery.paddingOf(context).bottom + 72.0),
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

                  // Restore draft if the request failed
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
}

class _MessageView extends StatelessWidget {
  const _MessageView({required this.message});
  final ChatMessage message;
  @override
  Widget build(BuildContext context) {
    final isUser = message.role == ChatMessageRole.user;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: message.contents.map((content) {
        if (content is ChatTextContent) {
          return isUser
              ? ChatUserBubble(text: content.text)
              : ChatBubblelessAssistantText(text: content.text);
        }
        if (content is ChatRecommendationContent) {
          return RecommendationCard(
            unifiedTitleId: content.unifiedTitleId,
            titleType: content.titleType,
            title: content.title,
            metadata: content.metadata,
            rationale: content.rationale,
            posterUrl: content.posterUrl,
            year: content.year,
            matchedSignals: content.matchedSignals,
            availableActions: content.availableActions,
            feedId: content.feedId,
            sectionId: content.sectionId,
            sectionNarration: content.sectionNarration,
          );
        }
        if (content is ChatGraphSnippetContent) {
          return GraphSnippet(snippet: content.snippet);
        }
        return const SizedBox.shrink();
      }).toList(),
    );
  }
}
