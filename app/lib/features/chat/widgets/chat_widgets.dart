import 'dart:ui';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import '../../../app/theme/colors.dart';
import '../../titles/data/title_detail_models.dart';
import '../../titles/presentation/title_popup_dialog.dart';
import '../controller/chat_controller.dart';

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

class RecommendationCard extends ConsumerWidget {
  const RecommendationCard({
    super.key,
    this.unifiedTitleId,
    this.titleType,
    required this.title,
    required this.metadata,
    required this.rationale,
    this.posterUrl,
    this.year,
    this.matchedSignals = const [],
    this.availableActions = const [],
    this.feedId,
    this.sectionId,
    this.sectionNarration,
  });
  final String? unifiedTitleId;
  final String? titleType;
  final String title;
  final String metadata;
  final String rationale;
  final String? posterUrl;
  final int? year;
  final List<String> matchedSignals;
  final List<String> availableActions;
  final String? feedId;
  final String? sectionId;
  final String? sectionNarration;

  String get _displayMetadata {
    final value = metadata.trim();
    if (value.isNotEmpty) return value;
    final parts = <String>[
      if (titleType != null && titleType!.trim().isNotEmpty)
        _readableTitleType(titleType!),
      if (year != null) year.toString(),
    ].where((part) => part.isNotEmpty).toList();
    return parts.join(' • ');
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final canOpen = unifiedTitleId != null && unifiedTitleId!.isNotEmpty;
    final displayMetadata = _displayMetadata;
    return GestureDetector(
      onTap: canOpen ? () => _openTitle(context, ref) : null,
      child: Container(
        margin: const EdgeInsets.only(top: 16),
        decoration: BoxDecoration(
          color: MiloColors.surfaceContainerHigh.withValues(alpha: 0.6),
          border: Border.all(
            color: MiloColors.onSurface.withValues(alpha: 0.08),
            width: 1,
          ),
          borderRadius: BorderRadius.circular(16),
        ),
        clipBehavior: Clip.antiAlias,
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            if (posterUrl != null && posterUrl!.isNotEmpty)
              AspectRatio(
                aspectRatio: 16 / 9,
                child: Image.network(
                  posterUrl!,
                  fit: BoxFit.cover,
                  errorBuilder: (context, error, stackTrace) => Container(
                    color: MiloColors.surfaceContainerHigh,
                    child: const Center(
                      child: Icon(
                        Icons.movie_creation_outlined,
                        color: MiloColors.onSurfaceVariant,
                        size: 32,
                      ),
                    ),
                  ),
                ),
              ),
            Padding(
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
                  if (displayMetadata.isNotEmpty) ...[
                    const SizedBox(height: 6),
                    Text(
                      displayMetadata,
                      style: const TextStyle(
                        fontFamily: 'Inter',
                        color: MiloColors.onSurfaceVariant,
                        fontSize: 13,
                      ),
                    ),
                  ],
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
          ],
        ),
      ),
    );
  }

  void _openTitle(BuildContext context, WidgetRef ref) {
    final id = unifiedTitleId;
    if (id == null || id.isEmpty) return;
    TitlePopupDialog.show(
      context: context,
      titleId: id,
      fallbackTitle: title,
      fallbackTitleType: titleType ?? '',
      fallbackPosterUrl: posterUrl,
      fallbackYear: year,
      supportedActions: availableActions,
      feedId: feedId ?? '',
      sectionId: sectionId ?? '',
      discoverContext: TitleRecommendationContext(
        rationale: rationale,
        matchedSignals: matchedSignals,
        sectionNarration: sectionNarration ?? '',
      ),
      onAskMilo: () {
        Navigator.of(context).pop();
        ref.read(chatComposerDraftProvider.notifier).state = AskMiloDraft(
          text: 'Tell me more about $title',
          nonce: DateTime.now().millisecondsSinceEpoch,
        );
      },
    );
  }
}

String _readableTitleType(String titleType) {
  switch (titleType.trim().toLowerCase()) {
    case 'anime':
      return 'Anime';
    case 'movie':
      return 'Movie';
    case 'series':
    case 'tv':
    case 'show':
      return 'Series';
    default:
      return titleType.trim();
  }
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
    child: AnimatedContainer(
      duration: const Duration(milliseconds: 300),
      curve: Curves.easeOutCubic,
      decoration: BoxDecoration(
        borderRadius: BorderRadius.circular(30),
        boxShadow: [
          BoxShadow(
            color: Colors.black.withValues(alpha: 0.25),
            blurRadius: 24,
            offset: const Offset(0, 8),
          ),
        ],
      ),
      child: ClipRRect(
        borderRadius: BorderRadius.circular(30),
        child: BackdropFilter(
          filter: ImageFilter.blur(sigmaX: 24, sigmaY: 24),
          child: AnimatedContainer(
            duration: const Duration(milliseconds: 300),
            curve: Curves.easeOutCubic,
            padding: const EdgeInsets.only(
              left: 20,
              right: 8,
              top: 4,
              bottom: 4,
            ),
            decoration: BoxDecoration(
              color: _isFocused
                  ? MiloColors.surfaceContainerHigh.withValues(alpha: 0.65)
                  : MiloColors.surfaceContainerLow.withValues(alpha: 0.45),
              borderRadius: BorderRadius.circular(30),
              // Subtle unified glass rim instead of a harsh line
              border: Border.all(
                color: MiloColors.onSurface.withValues(
                  alpha: _isFocused ? 0.08 : 0.04,
                ),
                width: 1,
              ),
            ),
            child: Row(
              crossAxisAlignment: CrossAxisAlignment.end,
              children: [
                Expanded(
                  child: TextField(
                    controller: widget.controller,
                    focusNode: _focusNode,
                    minLines: 1,
                    maxLines: 5,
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
                        color: MiloColors.onSurfaceVariant,
                        fontSize: 16,
                        fontWeight: FontWeight.w400,
                      ),
                    ),
                  ),
                ),
                const SizedBox(width: 8),
                Padding(
                  padding: const EdgeInsets.only(bottom: 2),
                  child: GestureDetector(
                    onTap: () {
                      if (widget.isSending) return;
                      if (widget.controller.text.trim().isNotEmpty) {
                        widget.onSend(widget.controller.text);
                      }
                    },
                    child: AnimatedContainer(
                      duration: const Duration(milliseconds: 200),
                      padding: const EdgeInsets.all(12),
                      decoration: BoxDecoration(
                        color: (_isFocused && !widget.isSending)
                            ? MiloColors.onSurface.withValues(alpha: 0.08)
                            : Colors.transparent,
                        shape: BoxShape.circle,
                      ),
                      child: widget.isSending
                          ? const SizedBox(
                              width: 20,
                              height: 20,
                              child: CircularProgressIndicator(
                                strokeWidth: 2,
                                color: MiloColors.onSurface,
                              ),
                            )
                          : Icon(
                              Icons.arrow_upward_rounded,
                              size: 20,
                              color: _isFocused
                                  ? MiloColors.onSurface
                                  : MiloColors.onSurfaceVariant.withValues(
                                      alpha: 0.5,
                                    ),
                            ),
                    ),
                  ),
                ),
              ],
            ),
          ),
        ),
      ),
    ),
  );
}
