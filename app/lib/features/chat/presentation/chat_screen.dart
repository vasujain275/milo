import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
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
      backgroundColor: const Color(0xFF0E0E0E),
      resizeToAvoidBottomInset: false,
      body: SafeArea(
        bottom: false,
        child: Column(
          children: [
            Expanded(
              child: ListView.separated(
                padding: EdgeInsets.fromLTRB(16, 16, 16, 16),
                itemCount: state.messages.length,
                separatorBuilder: (_, _) => const SizedBox(height: 18),
                itemBuilder: (context, index) =>
                    _MessageView(message: state.messages[index]),
              ),
            ),
            if (state.error != null)
              Padding(
                padding: const EdgeInsets.fromLTRB(16, 0, 16, 8),
                child: Text(
                  state.error!,
                  style: const TextStyle(color: Colors.redAccent, fontSize: 12),
                ),
              ),
            AnimatedPadding(
              duration: const Duration(milliseconds: 180),
              padding: EdgeInsets.only(
                bottom: MediaQuery.viewInsetsOf(context).bottom > 0
                    ? MediaQuery.viewInsetsOf(context).bottom
                    : MediaQuery.paddingOf(context).bottom,
              ),
              child: ChatComposer(
                controller: _composerController,
                onSend: (text) async {
                  await ref
                      .read(chatControllerProvider.notifier)
                      .sendMessage(text);
                  _composerController.clear();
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
            title: content.title,
            metadata: content.metadata,
            rationale: content.rationale,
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
