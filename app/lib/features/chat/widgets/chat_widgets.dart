import 'dart:ui';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import '../../../app/theme/colors.dart';
import '../../titles/data/title_detail_models.dart';
import '../../titles/presentation/title_popup_dialog.dart';
import '../../discover/controller/discover_controller.dart';
import '../../discover/data/discover_models.dart';
import '../controller/chat_controller.dart';
import '../models/chat_models.dart';

class TitleCardsList extends StatelessWidget {
  const TitleCardsList({super.key, required this.content});
  final ChatTitleCardsContent content;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.only(top: 8.0, bottom: 8.0, right: 16.0),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        mainAxisSize: MainAxisSize.min,
        children: content.items.map((item) {
          return Padding(
            padding: const EdgeInsets.only(bottom: 8.0),
            child: _CompactTitleCard(item: item),
          );
        }).toList(),
      ),
    );
  }
}

class _CompactTitleCard extends StatelessWidget {
  const _CompactTitleCard({required this.item});
  final ChatTitleCardItem item;

  String get _semanticsLabel {
    final details = <String>[item.title];
    final metadata = [
      if (item.mediaType.trim().isNotEmpty) item.mediaType,
      if (item.year != null) item.year.toString(),
    ].join(', ');
    if (metadata.isNotEmpty) details.add(metadata);
    final reason = item.quickReason?.trim();
    if (reason != null && reason.isNotEmpty) {
      details.add(reason);
    }
    details.add('Double tap to open details');
    return details.join('. ');
  }

  @override
  Widget build(BuildContext context) {
    return Semantics(
      button: true,
      label: _semanticsLabel,
      child: InkWell(
        onTap: () {
          TitlePopupDialog.show(
            context: context,
            titleId: item.titleId,
            fallbackTitle: item.title,
            fallbackTitleType: item.mediaType,
            fallbackPosterUrl: item.posterUrl,
            fallbackYear: item.year,
            feedId: '',
            sectionId: '',
            supportedActions: const [],
          );
        },
        borderRadius: BorderRadius.circular(12),
        child: Ink(
          decoration: BoxDecoration(
            color: MiloColors.surfaceContainerHigh,
            borderRadius: BorderRadius.circular(12),
            border: Border.all(
              color: MiloColors.outline.withValues(alpha: 0.2),
            ),
          ),
          child: Padding(
            padding: const EdgeInsets.all(8.0),
            child: Row(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                ClipRRect(
                  borderRadius: BorderRadius.circular(8),
                  child: Container(
                    width: 60,
                    height: 90,
                    color: MiloColors.surfaceContainerHighest,
                    child: item.posterUrl != null
                        ? Image.network(
                            item.posterUrl!,
                            fit: BoxFit.cover,
                            errorBuilder: (context, error, stackTrace) =>
                                const Icon(
                                  Icons.movie,
                                  color: MiloColors.onSurfaceVariant,
                                ),
                          )
                        : const Icon(
                            Icons.movie,
                            color: MiloColors.onSurfaceVariant,
                          ),
                  ),
                ),
                const SizedBox(width: 12),
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(
                        item.title,
                        style: const TextStyle(
                          color: MiloColors.onSurface,
                          fontSize: 16,
                          fontWeight: FontWeight.w600,
                        ),
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                      ),
                      const SizedBox(height: 4),
                      Text(
                        '${item.year ?? ''} • ${item.mediaType}'.trim(),
                        style: const TextStyle(
                          color: MiloColors.onSurfaceVariant,
                          fontSize: 12,
                        ),
                      ),
                      if (item.quickReason != null &&
                          item.quickReason!.isNotEmpty) ...[
                        const SizedBox(height: 6),
                        Text(
                          item.quickReason!,
                          style: const TextStyle(
                            color: MiloColors.onSurfaceVariant,
                            fontSize: 13,
                            fontStyle: FontStyle.italic,
                          ),
                          maxLines: 2,
                          overflow: TextOverflow.ellipsis,
                        ),
                      ],
                    ],
                  ),
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }
}

class ChatBubblelessAssistantText extends StatelessWidget {
  const ChatBubblelessAssistantText({super.key, required this.text});
  final String text;

  @override
  Widget build(BuildContext context) => Padding(
    padding: const EdgeInsets.only(top: 4, bottom: 4, right: 36),
    child: _MiloInlineText(
      text: text,
      baseStyle: const TextStyle(
        fontFamily: 'Inter',
        color: MiloColors.onSurface,
        fontSize: 16,
        fontWeight: FontWeight.w400,
        height: 1.6,
        letterSpacing: 0.1,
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
    child: ConstrainedBox(
      constraints: BoxConstraints(
        maxWidth: MediaQuery.sizeOf(context).width * 0.78,
      ),
      child: Container(
        margin: const EdgeInsets.only(left: 52, top: 4, bottom: 4),
        padding: const EdgeInsets.symmetric(horizontal: 18, vertical: 12),
        decoration: BoxDecoration(
          color: MiloColors.primary,
          borderRadius: const BorderRadius.only(
            topLeft: Radius.circular(22),
            topRight: Radius.circular(22),
            bottomLeft: Radius.circular(22),
            bottomRight: Radius.circular(6),
          ),
        ),
        child: _MiloInlineText(
          text: text,
          baseStyle: const TextStyle(
            fontFamily: 'Inter',
            color: MiloColors.onPrimary,
            fontSize: 16,
            fontWeight: FontWeight.w500,
            height: 1.45,
          ),
        ),
      ),
    ),
  );
}

class _MiloInlineText extends StatelessWidget {
  const _MiloInlineText({required this.text, required this.baseStyle});

  final String text;
  final TextStyle baseStyle;

  @override
  Widget build(BuildContext context) {
    return Text.rich(
      TextSpan(children: _spans()),
      style: baseStyle,
      softWrap: true,
    );
  }

  List<TextSpan> _spans() {
    final spans = <TextSpan>[];
    var index = 0;
    var bold = false;

    while (index < text.length) {
      final marker = text.indexOf('**', index);
      if (marker == -1) {
        spans.add(_span(text.substring(index), bold));
        break;
      }
      if (marker > index) {
        spans.add(_span(text.substring(index, marker), bold));
      }
      bold = !bold;
      index = marker + 2;
    }

    if (spans.isEmpty) return [TextSpan(text: text)];
    return spans;
  }

  TextSpan _span(String value, bool bold) {
    return TextSpan(
      text: value,
      style: bold ? const TextStyle(fontWeight: FontWeight.w700) : null,
    );
  }
}

class RecommendationCard extends ConsumerWidget {
  const RecommendationCard({super.key, required this.content});
  final ChatRecommendationContent content;

  String get _displayMetadata {
    final titleType = content.card.titleType;
    final year = content.card.year;

    final parts = <String>[
      if (titleType != null && titleType.trim().isNotEmpty)
        _readableTitleType(titleType),
      if (year != null) year.toString(),
    ].where((part) => part.isNotEmpty).toList();
    return parts.join(' • ');
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final canOpen =
        content.card.unifiedTitleId != null &&
        content.card.unifiedTitleId!.isNotEmpty;
    final displayMetadata = _displayMetadata;
    final activeAction = ref.watch(discoverControllerProvider).activeAction;
    final isAnyActionActive = activeAction != null;
    final availableActions = content.card.availableActions;
    final isHiddenOrBlocked =
        content.actedActions.contains(DiscoverActionTypes.hide) ||
        content.actedActions.contains(DiscoverActionTypes.blockTitle);
    final lastActedAction = content.actedActions.isEmpty
        ? null
        : content.actedActions.last;
    final statusText = _actionStatusText(lastActedAction);

    return GestureDetector(
      onTap: canOpen ? () => _openTitle(context, ref) : null,
      child: AnimatedOpacity(
        duration: const Duration(milliseconds: 180),
        opacity: isHiddenOrBlocked ? 0.45 : 1,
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
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Row(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  if (content.card.posterUrl != null &&
                      content.card.posterUrl!.isNotEmpty)
                    Container(
                      width: 100,
                      margin: const EdgeInsets.all(16),
                      child: AspectRatio(
                        aspectRatio: 2 / 3,
                        child: ClipRRect(
                          borderRadius: BorderRadius.circular(8),
                          child: Image.network(
                            content.card.posterUrl!,
                            fit: BoxFit.cover,
                            alignment: Alignment.topCenter,
                            errorBuilder: (context, error, stackTrace) =>
                                Container(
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
                      ),
                    ),
                  Expanded(
                    child: Padding(
                      padding: EdgeInsets.only(
                        top: 16,
                        right: 16,
                        bottom: 16,
                        left:
                            (content.card.posterUrl != null &&
                                content.card.posterUrl!.isNotEmpty)
                            ? 0
                            : 16,
                      ),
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
                            content.card.canonicalName,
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
                          const SizedBox(height: 12),
                          Text(
                            content.card.shortRationale,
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
                  ),
                ],
              ),
              if (availableActions.isNotEmpty && canOpen)
                Padding(
                  padding: const EdgeInsets.only(
                    left: 16,
                    right: 16,
                    bottom: 16,
                  ),
                  child: Wrap(
                    spacing: 8,
                    runSpacing: 8,
                    children: [
                      for (final action in availableActions)
                        _InlineActionChip(
                          action: action,
                          isSubmitting:
                              activeAction?.matches(
                                actionType: action,
                                unifiedTitleId:
                                    content.card.unifiedTitleId ?? '',
                              ) ??
                              false,
                          isEnabled:
                              !content.actedActions.contains(action) &&
                              !isAnyActionActive &&
                              content.feedId != null &&
                              content.sectionId != null,
                          onPressed: () =>
                              _submitInlineAction(context, ref, action),
                        ),
                    ],
                  ),
                ),
              if (statusText != null)
                Padding(
                  padding: const EdgeInsets.fromLTRB(16, 0, 16, 16),
                  child: _RecommendationActionStatus(
                    text: statusText,
                    isDestructive: isHiddenOrBlocked,
                  ),
                ),
            ],
          ),
        ),
      ),
    );
  }

  Future<void> _submitInlineAction(
    BuildContext context,
    WidgetRef ref,
    String action,
  ) async {
    final titleId = content.card.unifiedTitleId;
    final feedId = content.feedId;
    final sectionId = content.sectionId;

    if (titleId == null || feedId == null || sectionId == null) return;

    final controller = ref.read(discoverControllerProvider.notifier);
    final result = await controller.submitAction(
      actionType: action,
      unifiedTitleId: titleId,
      feedId: feedId,
      sectionId: sectionId,
    );

    if (!context.mounted) return;

    if (result.isSuccess) {
      ref
          .read(chatControllerProvider.notifier)
          .recordRecommendationAction(target: content, actionType: action);
      return;
    }

    ScaffoldMessenger.of(context)
      ..hideCurrentSnackBar()
      ..showSnackBar(
        SnackBar(
          content: Text(result.message ?? ''),
          backgroundColor: MiloColors.error,
          behavior: SnackBarBehavior.floating,
        ),
      );
  }

  void _openTitle(BuildContext context, WidgetRef ref) {
    final id = content.card.unifiedTitleId;
    if (id == null || id.isEmpty) return;
    TitlePopupDialog.show(
      context: context,
      titleId: id,
      fallbackTitle: content.card.canonicalName,
      fallbackTitleType: content.card.titleType ?? '',
      fallbackPosterUrl: content.card.posterUrl,
      fallbackYear: content.card.year,
      supportedActions: content.card.availableActions,
      feedId: content.feedId ?? '',
      sectionId: content.sectionId ?? '',
      discoverContext: TitleRecommendationContext(
        rationale: content.card.shortRationale,
        matchedSignals: content.card.matchedSignals,
        sectionNarration: content.sectionNarration ?? '',
      ),
      onAskMilo: () {
        Navigator.of(context, rootNavigator: true).pop();
        ref.read(chatComposerDraftProvider.notifier).state = AskMiloDraft(
          text: 'Tell me more about ${content.card.canonicalName}',
          nonce: DateTime.now().millisecondsSinceEpoch,
        );
      },
    );
  }
}

class _RecommendationActionStatus extends StatelessWidget {
  const _RecommendationActionStatus({
    required this.text,
    required this.isDestructive,
  });

  final String text;
  final bool isDestructive;

  @override
  Widget build(BuildContext context) {
    final color = isDestructive ? MiloColors.error : MiloColors.primary;
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 8),
      decoration: BoxDecoration(
        color: color.withValues(alpha: 0.08),
        borderRadius: BorderRadius.circular(12),
        border: Border.all(color: color.withValues(alpha: 0.18)),
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          Icon(
            isDestructive ? Icons.visibility_off_rounded : Icons.check_rounded,
            color: color,
            size: 15,
          ),
          const SizedBox(width: 8),
          Flexible(
            child: Text(
              text,
              style: const TextStyle(
                fontFamily: 'Inter',
                color: MiloColors.onSurfaceVariant,
                fontSize: 12,
                fontWeight: FontWeight.w600,
              ),
            ),
          ),
        ],
      ),
    );
  }
}

String? _actionStatusText(String? action) {
  switch (action) {
    case DiscoverActionTypes.addToWatchlist:
      return 'Added to watchlist';
    case DiscoverActionTypes.markWatched:
      return 'Marked watched';
    case DiscoverActionTypes.hide:
      return 'Hidden';
    case DiscoverActionTypes.blockTitle:
      return 'Blocked';
    case DiscoverActionTypes.moreLikeThis:
      return 'More like this';
    case DiscoverActionTypes.lessLikeThis:
      return 'Less like this';
    default:
      return null;
  }
}

class _InlineActionChip extends StatelessWidget {
  const _InlineActionChip({
    required this.action,
    required this.isSubmitting,
    required this.isEnabled,
    required this.onPressed,
  });

  final String action;
  final bool isSubmitting;
  final bool isEnabled;
  final VoidCallback onPressed;

  @override
  Widget build(BuildContext context) {
    String label = action;
    late final IconData icon;

    switch (action) {
      case DiscoverActionTypes.addToWatchlist:
        label = 'Watchlist';
        icon = Icons.add_rounded;
        break;
      case DiscoverActionTypes.markWatched:
        label = 'Watched';
        icon = Icons.check_rounded;
        break;
      case DiscoverActionTypes.hide:
        label = 'Hide';
        icon = Icons.visibility_off_rounded;
        break;
      case DiscoverActionTypes.blockTitle:
        label = 'Block';
        icon = Icons.block_rounded;
        break;
      case DiscoverActionTypes.moreLikeThis:
        label = 'More like this';
        icon = Icons.thumb_up_alt_outlined;
        break;
      case DiscoverActionTypes.lessLikeThis:
        label = 'Less like this';
        icon = Icons.thumb_down_alt_outlined;
        break;
      default:
        label = action
            .split('_')
            .where((p) => p.isNotEmpty)
            .map((p) => '${p[0].toUpperCase()}${p.substring(1)}')
            .join(' ');
        icon = Icons.tune_rounded;
    }

    return ActionChip(
      onPressed: isEnabled ? onPressed : null,
      backgroundColor: MiloColors.surfaceContainerLow.withValues(alpha: 0.5),
      disabledColor: MiloColors.surfaceContainerLow.withValues(alpha: 0.2),
      side: BorderSide(color: MiloColors.outlineVariant.withValues(alpha: 0.2)),
      shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(12)),
      label: isSubmitting
          ? const SizedBox(
              width: 14,
              height: 14,
              child: CircularProgressIndicator(strokeWidth: 2),
            )
          : Text(
              label,
              style: const TextStyle(
                fontFamily: 'Inter',
                fontSize: 12,
                fontWeight: FontWeight.w600,
                color: MiloColors.onSurfaceVariant,
              ),
            ),
      avatar: isSubmitting
          ? null
          : Icon(icon, size: 16, color: MiloColors.onSurfaceVariant),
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

class MemoryProposalCard extends ConsumerWidget {
  const MemoryProposalCard({super.key, required this.content});

  final ChatMemoryProposalContent content;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final isPending = content.status == 'pending' && !content.acted;
    final statusText = content.status == 'confirmed'
        ? 'Saved to memory'
        : content.status == 'dismissed'
        ? 'Dismissed'
        : null;

    return Container(
      margin: const EdgeInsets.only(top: 16),
      padding: const EdgeInsets.all(16),
      decoration: BoxDecoration(
        color: MiloColors.surfaceContainerHigh.withValues(alpha: 0.55),
        borderRadius: BorderRadius.circular(16),
        border: Border.all(color: MiloColors.primary.withValues(alpha: 0.18)),
      ),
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
                'MEMORY SUGGESTION',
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
            content.card.displayText,
            style: const TextStyle(
              fontFamily: 'Manrope',
              color: MiloColors.onSurface,
              fontSize: 18,
              fontWeight: FontWeight.w600,
            ),
          ),
          const SizedBox(height: 8),
          Text(
            '${_readableMemoryCategory(content.card.category)} • ${_readableMemorySensitivity(content.card.sensitivity)}',
            style: const TextStyle(
              fontFamily: 'Inter',
              color: MiloColors.onSurfaceVariant,
              fontSize: 12,
              fontWeight: FontWeight.w600,
            ),
          ),
          if (content.card.evidenceQuote != null &&
              content.card.evidenceQuote!.trim().isNotEmpty) ...[
            const SizedBox(height: 12),
            Text(
              '“${content.card.evidenceQuote!.trim()}”',
              style: const TextStyle(
                fontFamily: 'Inter',
                color: MiloColors.onSurface,
                fontSize: 14,
                height: 1.5,
              ),
            ),
          ],
          const SizedBox(height: 14),
          if (isPending)
            Wrap(
              spacing: 8,
              children: [
                ActionChip(
                  onPressed: () => ref
                      .read(chatControllerProvider.notifier)
                      .confirmMemoryProposal(content),
                  avatar: const Icon(Icons.check_rounded, size: 16),
                  label: const Text('Save'),
                ),
                ActionChip(
                  onPressed: () => ref
                      .read(chatControllerProvider.notifier)
                      .dismissMemoryProposal(content),
                  avatar: const Icon(Icons.close_rounded, size: 16),
                  label: const Text('Dismiss'),
                ),
              ],
            )
          else if (statusText != null)
            _RecommendationActionStatus(
              text: statusText,
              isDestructive: content.status == 'dismissed',
            ),
        ],
      ),
    );
  }
}

String _readableMemoryCategory(String category) => category
    .split('_')
    .where((part) => part.isNotEmpty)
    .map((part) => '${part[0].toUpperCase()}${part.substring(1)}')
    .join(' ');

String _readableMemorySensitivity(String sensitivity) {
  final trimmed = sensitivity.trim();
  if (trimmed.isEmpty) return 'Normal';
  return '${trimmed[0].toUpperCase()}${trimmed.substring(1)}';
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

class ConfirmActionCard extends ConsumerWidget {
  const ConfirmActionCard({super.key, required this.content});

  final ChatConfirmActionContent content;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final isPending = content.status == 'pending';
    final hasFailed = content.status == 'failed';

    String? statusText;
    if (content.status == 'confirmed') {
      statusText = 'Confirmed';
    } else if (content.status == 'canceled') {
      statusText = 'Canceled';
    } else if (hasFailed) {
      statusText = 'Failed to process';
    }

    return Container(
      margin: const EdgeInsets.only(top: 16),
      padding: const EdgeInsets.all(16),
      decoration: BoxDecoration(
        color: MiloColors.surfaceContainerHigh.withValues(alpha: 0.55),
        borderRadius: BorderRadius.circular(16),
        border: Border.all(
          color: (hasFailed ? MiloColors.error : MiloColors.primary).withValues(
            alpha: 0.18,
          ),
        ),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              Container(
                width: 4,
                height: 12,
                decoration: BoxDecoration(
                  color: hasFailed ? MiloColors.error : MiloColors.primary,
                  borderRadius: BorderRadius.circular(2),
                ),
              ),
              const SizedBox(width: 8),
              const Text(
                'ACTION REQUIRED',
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
            content.label,
            style: const TextStyle(
              fontFamily: 'Manrope',
              color: MiloColors.onSurface,
              fontSize: 16,
              fontWeight: FontWeight.w600,
              height: 1.4,
            ),
          ),
          const SizedBox(height: 14),
          if (isPending)
            Wrap(
              spacing: 8,
              runSpacing: 8,
              children: [
                ActionChip(
                  onPressed: () => ref
                      .read(chatControllerProvider.notifier)
                      .confirmAction(content),
                  avatar: const Icon(Icons.check_rounded, size: 16),
                  label: Text(
                    content.confirmText.isNotEmpty
                        ? content.confirmText
                        : 'Confirm',
                  ),
                  backgroundColor: MiloColors.primary.withValues(alpha: 0.15),
                  side: BorderSide.none,
                ),
                ActionChip(
                  onPressed: () => ref
                      .read(chatControllerProvider.notifier)
                      .cancelAction(content),
                  avatar: const Icon(Icons.close_rounded, size: 16),
                  label: Text(
                    content.cancelText.isNotEmpty
                        ? content.cancelText
                        : 'Cancel',
                  ),
                  backgroundColor: MiloColors.surfaceContainerHigh,
                ),
              ],
            )
          else if (statusText != null)
            _RecommendationActionStatus(
              text: statusText,
              isDestructive: content.status == 'canceled' || hasFailed,
            ),
        ],
      ),
    );
  }
}

class ChatComposer extends ConsumerStatefulWidget {
  const ChatComposer({
    super.key,
    required this.controller,
    required this.onSend,
    this.isSending = false,
    this.isOffline = false,
  });
  final TextEditingController controller;
  final ValueChanged<String> onSend;
  final bool isSending;
  final bool isOffline;

  @override
  ConsumerState<ChatComposer> createState() => _ChatComposerState();
}

class _ChatComposerState extends ConsumerState<ChatComposer> {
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
  Widget build(BuildContext context) => Container(
    width: double.infinity,
    decoration: BoxDecoration(
      color: MiloColors.surfaceContainerLow.withValues(alpha: 0.8),
      border: Border(
        top: BorderSide(color: MiloColors.onSurface.withValues(alpha: 0.08)),
      ),
    ),
    child: ClipRect(
      child: BackdropFilter(
        filter: ImageFilter.blur(sigmaX: 16, sigmaY: 16),
        child: Padding(
          padding: const EdgeInsets.fromLTRB(16, 12, 16, 12),
          child: Row(
            crossAxisAlignment: CrossAxisAlignment.end,
            children: [
              Expanded(
                child: Container(
                  decoration: BoxDecoration(
                    color: MiloColors.surfaceContainerHighest.withValues(
                      alpha: 0.5,
                    ),
                    borderRadius: BorderRadius.circular(18),
                    border: Border.all(
                      color: MiloColors.onSurface.withValues(alpha: 0.05),
                    ),
                  ),
                  padding: const EdgeInsets.symmetric(
                    horizontal: 16,
                    vertical: 2,
                  ),
                  child: TextField(
                    controller: widget.controller,
                    focusNode: _focusNode,
                    minLines: 1,
                    maxLines: 5,
                    textInputAction: TextInputAction.send,
                    enabled: !widget.isOffline,
                    onSubmitted: (text) {
                      if (!widget.isSending &&
                          !widget.isOffline &&
                          text.trim().isNotEmpty) {
                        widget.onSend(text);
                      }
                    },
                    style: TextStyle(
                      fontFamily: 'Inter',
                      color: widget.isOffline
                          ? MiloColors.onSurfaceVariant
                          : MiloColors.onSurface,
                      fontSize: 16,
                      height: 1.4,
                      letterSpacing: 0,
                    ),
                    decoration: InputDecoration(
                      border: InputBorder.none,
                      isDense: true,
                      contentPadding: const EdgeInsets.symmetric(vertical: 10),
                      hintText: widget.isOffline
                          ? 'Offline'
                          : 'Message Milo...',
                      hintStyle: const TextStyle(
                        fontFamily: 'Inter',
                        color: MiloColors.onSurfaceVariant,
                        fontSize: 16,
                        fontWeight: FontWeight.w400,
                      ),
                    ),
                  ),
                ),
              ),
              const SizedBox(width: 8),
              Padding(
                padding: const EdgeInsets.only(bottom: 2),
                child: widget.isSending
                    ? Semantics(
                        label: 'Stop generating',
                        button: true,
                        child: Tooltip(
                          message: 'Stop generating',
                          child: GestureDetector(
                            onTap: () {
                              ref
                                  .read(chatControllerProvider.notifier)
                                  .stopSending();
                            },
                            child: Container(
                              padding: const EdgeInsets.all(10),
                              decoration: const BoxDecoration(
                                color: MiloColors.surfaceContainerHighest,
                                shape: BoxShape.circle,
                              ),
                              child: const Icon(
                                Icons.stop_circle_outlined,
                                size: 24,
                                color: MiloColors.onSurface,
                              ),
                            ),
                          ),
                        ),
                      )
                    : Semantics(
                        label: 'Send message',
                        button: true,
                        child: Tooltip(
                          message: 'Send message',
                          child: GestureDetector(
                            onTap: widget.isOffline
                                ? null
                                : () {
                                    if (widget.controller.text
                                        .trim()
                                        .isNotEmpty) {
                                      widget.onSend(widget.controller.text);
                                    }
                                  },
                            child: AnimatedContainer(
                              duration: const Duration(milliseconds: 200),
                              padding: const EdgeInsets.all(10),
                              decoration: BoxDecoration(
                                color: widget.isOffline
                                    ? MiloColors.surfaceContainerHighest
                                    : (_isFocused
                                          ? MiloColors.primary
                                          : MiloColors.surfaceContainerHighest),
                                shape: BoxShape.circle,
                              ),
                              child: Icon(
                                Icons.arrow_upward_rounded,
                                size: 24,
                                color: widget.isOffline
                                    ? MiloColors.onSurfaceVariant.withValues(
                                        alpha: 0.3,
                                      )
                                    : (_isFocused
                                          ? MiloColors.onPrimary
                                          : MiloColors.onSurfaceVariant),
                              ),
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
  );
}
