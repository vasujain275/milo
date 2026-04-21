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
        fontWeight: FontWeight.w400,
        height: 1.6,
        letterSpacing: 0.2,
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
      margin: const EdgeInsets.only(left: 40),
      padding: const EdgeInsets.symmetric(horizontal: 18, vertical: 12),
      decoration: BoxDecoration(
        color: MiloColors.surfaceContainerHigh.withValues(alpha: 0.5),
        borderRadius: BorderRadius.circular(20),
      ),
      child: Text(
        text,
        style: const TextStyle(
          fontFamily: 'Inter',
          color: MiloColors.onSurface,
          fontSize: 15,
          fontWeight: FontWeight.w400,
          height: 1.5,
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
    margin: const EdgeInsets.only(top: 16),
    decoration: BoxDecoration(
      gradient: LinearGradient(
        begin: Alignment.topLeft,
        end: Alignment.bottomRight,
        colors: [
          MiloColors.surfaceContainerHigh.withValues(alpha: 0.6),
          MiloColors.surfaceContainerLow.withValues(alpha: 0.8),
        ],
      ),
      borderRadius: BorderRadius.circular(16),
    ),
    child: Padding(
      padding: const EdgeInsets.all(20),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              Container(
                width: 4,
                height: 12,
                decoration: BoxDecoration(
                  color: MiloColors.primary,
                  borderRadius: BorderRadius.circular(2),
                ),
              ),
              const SizedBox(width: 8),
              const Text(
                'RECOMMENDATION',
                style: TextStyle(
                  fontFamily: 'Inter',
                  color: MiloColors.primary,
                  fontSize: 10,
                  fontWeight: FontWeight.w700,
                  letterSpacing: 1.5,
                ),
              ),
            ],
          ),
          const SizedBox(height: 12),
          Text(
            title,
            style: const TextStyle(
              fontFamily: 'Manrope',
              color: MiloColors.onSurface,
              fontSize: 20,
              fontWeight: FontWeight.w600,
              letterSpacing: -0.5,
            ),
          ),
          const SizedBox(height: 6),
          Text(
            metadata,
            style: const TextStyle(
              fontFamily: 'Inter',
              color: MiloColors.onSurfaceVariant,
              fontSize: 13,
            ),
          ),
          const SizedBox(height: 16),
          Text(
            rationale,
            style: const TextStyle(
              fontFamily: 'Inter',
              color: MiloColors.onSurface,
              fontSize: 15,
              height: 1.6,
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
    margin: const EdgeInsets.only(top: 12),
    padding: const EdgeInsets.symmetric(horizontal: 20, vertical: 16),
    decoration: BoxDecoration(
      color: MiloColors.surfaceContainerLow.withValues(alpha: 0.5),
      borderRadius: BorderRadius.circular(12),
    ),
    child: Text(
      snippet,
      style: const TextStyle(
        fontFamily: 'Inter',
        color: MiloColors.onSurfaceVariant,
        fontSize: 13,
        height: 1.5,
      ),
    ),
  );
}

class ChatComposer extends StatefulWidget {
  const ChatComposer({
    super.key,
    required this.controller,
    required this.onSend,
    this.isSending = false,
  });
  final TextEditingController controller;
  final ValueChanged<String> onSend;
  final bool isSending;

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
    padding: const EdgeInsets.fromLTRB(20, 10, 20, 24),
    child: Row(
      crossAxisAlignment: CrossAxisAlignment.end,
      children: [
        Expanded(
          child: AnimatedContainer(
            duration: const Duration(milliseconds: 300),
            curve: Curves.easeOutExpo,
            padding: const EdgeInsets.symmetric(horizontal: 0),
            decoration: BoxDecoration(
              border: Border(
                bottom: BorderSide(
                  color: _isFocused
                      ? MiloColors.primary
                      : MiloColors.outlineVariant.withValues(alpha: 0.8),
                  width: _isFocused ? 1.0 : 0.5,
                ),
              ),
              boxShadow: _isFocused
                  ? [
                      BoxShadow(
                        color: MiloColors.primary.withValues(alpha: 0.2),
                        blurRadius: 12,
                        offset: const Offset(0, 2),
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
                fontFamily: 'Inter',
                color: MiloColors.onSurface,
                fontSize: 16,
                height: 1.4,
                letterSpacing: 0,
              ),
              decoration: const InputDecoration(
                border: InputBorder.none,
                isDense: true,
                contentPadding: EdgeInsets.symmetric(vertical: 14),
                hintText: 'Message Milo...',
                hintStyle: TextStyle(
                  fontFamily: 'Inter',
                  color: MiloColors.outline,
                  fontSize: 16,
                  fontWeight: FontWeight.w400,
                ),
              ),
            ),
          ),
        ),
        const SizedBox(width: 16),
        GestureDetector(
          onTap: () {
            if (widget.isSending) return;
            if (widget.controller.text.trim().isNotEmpty) {
              widget.onSend(widget.controller.text);
            }
          },
          child: Padding(
            padding: const EdgeInsets.only(bottom: 6),
            child: AnimatedContainer(
              duration: const Duration(milliseconds: 200),
              padding: const EdgeInsets.all(10),
              decoration: BoxDecoration(
                color: (_isFocused && !widget.isSending)
                    ? MiloColors.primary
                    : Colors.transparent,
                shape: BoxShape.circle,
                border: Border.all(
                  color: (_isFocused && !widget.isSending)
                      ? Colors.transparent
                      : MiloColors.outlineVariant,
                  width: 0.5,
                ),
              ),
              child: widget.isSending
                  ? const SizedBox(
                      width: 18,
                      height: 18,
                      child: CircularProgressIndicator(
                        strokeWidth: 2,
                        color: MiloColors.primary,
                      ),
                    )
                  : Icon(
                      Icons.arrow_upward_rounded,
                      size: 18,
                      color: _isFocused
                          ? MiloColors.onPrimary
                          : MiloColors.onSurfaceVariant,
                    ),
            ),
          ),
        ),
      ],
    ),
  );
}
