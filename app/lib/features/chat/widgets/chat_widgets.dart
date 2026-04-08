import 'package:flutter/material.dart';
import '../../../app/theme/colors.dart';

class ChatBubblelessAssistantText extends StatelessWidget {
  const ChatBubblelessAssistantText({super.key, required this.text});
  final String text;
  @override
  Widget build(BuildContext context) => Padding(
    padding: const EdgeInsets.only(right: 28),
    child: Text(
      text,
      style: const TextStyle(
        fontFamily: 'Inter',
        color: MiloColors.onSurface,
        fontSize: 16,
        height: 1.55,
      ),
    ),
  );
}

class ChatUserBubble extends StatelessWidget {
  const ChatUserBubble({super.key, required this.text});
  final String text;
  @override
  Widget build(BuildContext context) => Align(
    alignment: Alignment.centerRight,
    child: Container(
      padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 12),
      decoration: BoxDecoration(
        color: MiloColors.primary,
        borderRadius: BorderRadius.circular(4),
      ),
      child: Text(
        text,
        style: const TextStyle(
          fontFamily: 'Inter',
          color: MiloColors.onPrimary,
          fontSize: 15,
          height: 1.35,
        ),
      ),
    ),
  );
}

class RecommendationCard extends StatelessWidget {
  const RecommendationCard({
    super.key,
    required this.title,
    required this.metadata,
    required this.rationale,
  });
  final String title;
  final String metadata;
  final String rationale;
  @override
  Widget build(BuildContext context) => Container(
    margin: const EdgeInsets.only(top: 14),
    decoration: BoxDecoration(
      gradient: const LinearGradient(
        begin: Alignment.topLeft,
        end: Alignment.bottomRight,
        colors: [Color(0xFF131313), Color(0xFF101010)],
      ),
      borderRadius: BorderRadius.circular(4),
      border: Border.all(
        color: MiloColors.outlineVariant.withValues(alpha: 0.15),
      ),
    ),
    child: Padding(
      padding: const EdgeInsets.all(16),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          const Text(
            'RECOMMENDATION',
            style: TextStyle(
              fontFamily: 'Inter',
              color: MiloColors.onSurfaceVariant,
              fontSize: 10,
              fontWeight: FontWeight.w600,
              letterSpacing: 1.5,
            ),
          ),
          const SizedBox(height: 10),
          Text(
            title,
            style: const TextStyle(
              fontFamily: 'Manrope',
              color: MiloColors.onSurface,
              fontSize: 18,
              fontWeight: FontWeight.w600,
              letterSpacing: 0.5,
            ),
          ),
          const SizedBox(height: 4),
          Text(
            metadata,
            style: const TextStyle(
              fontFamily: 'Inter',
              color: MiloColors.onSurfaceVariant,
              fontSize: 12,
            ),
          ),
          const SizedBox(height: 16),
          Text(
            rationale,
            style: const TextStyle(
              fontFamily: 'Inter',
              color: MiloColors.onSurface,
              fontSize: 14,
              height: 1.5,
            ),
          ),
        ],
      ),
    ),
  );
}

class GraphSnippet extends StatelessWidget {
  const GraphSnippet({super.key, required this.snippet});
  final String snippet;
  @override
  Widget build(BuildContext context) => Container(
    margin: const EdgeInsets.only(top: 10),
    padding: const EdgeInsets.all(14),
    decoration: BoxDecoration(
      color: MiloColors.surfaceContainerLowest,
      borderRadius: BorderRadius.circular(4),
      border: Border.all(
        color: MiloColors.outlineVariant.withValues(alpha: 0.15),
      ),
    ),
    child: Text(
      snippet,
      style: const TextStyle(
        fontFamily: 'Inter',
        color: MiloColors.onSurfaceVariant,
        fontSize: 13,
        height: 1.45,
      ),
    ),
  );
}

class ChatComposer extends StatefulWidget {
  const ChatComposer({
    super.key,
    required this.controller,
    required this.onSend,
  });
  final TextEditingController controller;
  final ValueChanged<String> onSend;

  @override
  State<ChatComposer> createState() => _ChatComposerState();
}

class _ChatComposerState extends State<ChatComposer> {
  final FocusNode _focusNode = FocusNode();
  bool _isFocused = false;

  @override
  void initState() {
    super.initState();
    _focusNode.addListener(() {
      setState(() {
        _isFocused = _focusNode.hasFocus;
      });
    });
  }

  @override
  void dispose() {
    _focusNode.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) => Padding(
    padding: const EdgeInsets.fromLTRB(16, 10, 16, 24),
    child: Row(
      crossAxisAlignment: CrossAxisAlignment.end,
      children: [
        Expanded(
          child: AnimatedContainer(
            duration: const Duration(milliseconds: 200),
            padding: const EdgeInsets.symmetric(horizontal: 0),
            decoration: BoxDecoration(
              border: Border(
                bottom: BorderSide(
                  color: _isFocused
                      ? MiloColors.primary
                      : MiloColors.outlineVariant.withValues(alpha: 0.5),
                  width: _isFocused ? 1.5 : 0.5,
                ),
              ),
              boxShadow: _isFocused
                  ? [
                      BoxShadow(
                        color: MiloColors.primary.withValues(alpha: 0.15),
                        blurRadius: 8,
                        offset: const Offset(0, 4),
                      ),
                    ]
                  : [],
            ),
            child: TextField(
              controller: widget.controller,
              focusNode: _focusNode,
              minLines: 1,
              maxLines: 4,
              style: const TextStyle(
                color: MiloColors.onSurface,
                fontSize: 16,
                letterSpacing: 0,
              ),
              decoration: const InputDecoration(
                border: InputBorder.none,
                isDense: true,
                contentPadding: EdgeInsets.symmetric(vertical: 12),
                hintText: 'Ask Milo anything…',
                hintStyle: TextStyle(
                  color: MiloColors.onSurfaceVariant,
                  fontSize: 16,
                ),
              ),
            ),
          ),
        ),
        const SizedBox(width: 16),
        GestureDetector(
          onTap: () => widget.onSend(widget.controller.text),
          child: Container(
            padding: const EdgeInsets.all(12),
            decoration: const BoxDecoration(
              color: Colors.transparent,
              shape: BoxShape.circle,
            ),
            child: const Icon(
              Icons.send_rounded,
              size: 20,
              color: MiloColors.primary,
            ),
          ),
        ),
      ],
    ),
  );
}
