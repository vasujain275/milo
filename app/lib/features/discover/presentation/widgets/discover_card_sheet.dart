import 'dart:ui';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../../app/theme/colors.dart';
import '../../../titles/data/title_detail_models.dart';
import '../../../titles/presentation/title_popup_dialog.dart';
import '../../controller/discover_controller.dart';
import '../../data/discover_models.dart';

class DiscoverCardSheet extends ConsumerStatefulWidget {
  const DiscoverCardSheet({
    super.key,
    required this.card,
    required this.feedId,
    required this.sectionId,
    required this.scaffoldContext,
  });

  final DiscoverCard card;
  final String feedId;
  final String sectionId;
  final BuildContext scaffoldContext;

  @override
  ConsumerState<DiscoverCardSheet> createState() => _DiscoverCardSheetState();
}

class _DiscoverCardSheetState extends ConsumerState<DiscoverCardSheet> {
  String? _statusMessage;
  bool _statusIsError = false;
  String? _pendingAction;

  @override
  Widget build(BuildContext context) {
    final bottomInset = MediaQuery.viewInsetsOf(context).bottom;
    final discoverState = ref.watch(discoverControllerProvider);
    final activeAction = discoverState.activeAction;
    final isSubmittingAnyAction = activeAction != null;
    final availableActions = widget.card.availableActions.isNotEmpty
        ? widget.card.availableActions
        : _defaultDiscoverActions;

    return Padding(
      padding: EdgeInsets.fromLTRB(20, 20, 20, 20 + bottomInset),
      child: ClipRRect(
        borderRadius: BorderRadius.circular(16),
        child: BackdropFilter(
          filter: ImageFilter.blur(sigmaX: 20, sigmaY: 20),
          child: Container(
            decoration: BoxDecoration(
              color: MiloColors.surfaceContainerLow.withValues(alpha: 0.6),
              borderRadius: BorderRadius.circular(16),
              border: Border.all(
                color: MiloColors.outlineVariant.withValues(alpha: 0.15),
              ),
            ),
            padding: const EdgeInsets.all(20),
            child: Column(
              mainAxisSize: MainAxisSize.min,
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Center(
                  child: Container(
                    width: 44,
                    height: 4,
                    decoration: BoxDecoration(
                      color: MiloColors.outlineVariant.withValues(alpha: 0.5),
                      borderRadius: BorderRadius.circular(999),
                    ),
                  ),
                ),
                const SizedBox(height: 20),
                Text(
                  widget.card.canonicalName,
                  style: const TextStyle(
                    fontFamily: 'Manrope',
                    fontSize: 24,
                    fontWeight: FontWeight.w700,
                    letterSpacing: 1.2,
                    color: MiloColors.onSurface,
                  ),
                ),
                const SizedBox(height: 8),
                Text(
                  _metadata,
                  style: const TextStyle(
                    fontFamily: 'Inter',
                    color: MiloColors.onSurfaceVariant,
                  ),
                ),
                if (widget.card.shortRationale.isNotEmpty) ...[
                  const SizedBox(height: 16),
                  Text(
                    widget.card.shortRationale,
                    style: const TextStyle(
                      fontFamily: 'Inter',
                      fontSize: 14,
                      height: 1.5,
                      color: MiloColors.onSurface,
                    ),
                  ),
                ],
                const SizedBox(height: 16),
                if (_statusMessage != null) ...[
                  _ActionStatusBanner(
                    message: _statusMessage!,
                    isError: _statusIsError,
                  ),
                  const SizedBox(height: 16),
                ],
                SizedBox(
                  width: double.infinity,
                  child: OutlinedButton.icon(
                    onPressed: isSubmittingAnyAction ? null : _openTitle,
                    style: OutlinedButton.styleFrom(
                      foregroundColor: MiloColors.onSurface,
                      side: BorderSide(
                        color: MiloColors.outlineVariant.withValues(
                          alpha: 0.15,
                        ),
                      ),
                      padding: const EdgeInsets.symmetric(
                        horizontal: 16,
                        vertical: 14,
                      ),
                    ),
                    icon: const Icon(Icons.open_in_new_rounded, size: 18),
                    label: const Text('Open title'),
                  ),
                ),
                const SizedBox(height: 20),
                const Text(
                  'Available actions',
                  style: TextStyle(
                    fontFamily: 'Inter',
                    fontSize: 13,
                    fontWeight: FontWeight.w600,
                    color: MiloColors.onSurfaceVariant,
                  ),
                ),
                const SizedBox(height: 12),
                Wrap(
                  spacing: 10,
                  runSpacing: 10,
                  children: [
                    for (final action in availableActions)
                      _ActionButton(
                        label: _formatLabel(action),
                        isSubmitting:
                            (_pendingAction == action &&
                            activeAction?.matches(
                                  actionType: action,
                                  unifiedTitleId: widget.card.unifiedTitleId,
                                ) ==
                                true),
                        isEnabled: !isSubmittingAnyAction,
                        onPressed: () => _submitAction(context, action),
                      ),
                  ],
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }

  String get _metadata {
    final values = <String>[
      if (widget.card.year != null) widget.card.year.toString(),
      if (widget.card.titleType.isNotEmpty) _formatLabel(widget.card.titleType),
    ];
    return values.join(' • ');
  }

  void _openTitle() {
    final card = widget.card;
    TitlePopupDialog.show(
      context: context,
      titleId: card.unifiedTitleId,
      fallbackTitle: card.canonicalName,
      fallbackTitleType: card.titleType,
      fallbackPosterUrl: card.posterUrl,
      fallbackYear: card.year,
      supportedActions: card.availableActions,
      feedId: widget.feedId,
      sectionId: widget.sectionId,
      discoverContext: card.recommendationContext == null
          ? null
          : TitleRecommendationContext(
              rationale: card.recommendationContext!.rationale,
              matchedSignals: card.recommendationContext!.matchedSignals,
              sectionNarration: card.recommendationContext!.sectionNarration,
            ),
    );
  }

  Future<void> _submitAction(BuildContext context, String action) async {
    setState(() {
      _pendingAction = action;
      _statusMessage = null;
    });

    final messenger = ScaffoldMessenger.of(widget.scaffoldContext);
    final controller = ref.read(discoverControllerProvider.notifier);
    final result = await controller.submitAction(
      actionType: action,
      unifiedTitleId: widget.card.unifiedTitleId,
      feedId: widget.feedId,
      sectionId: widget.sectionId,
    );

    if (!context.mounted) return;

    setState(() {
      _pendingAction = null;
      _statusMessage = result.message;
      _statusIsError = !result.isSuccess;
    });

    messenger
      ..hideCurrentSnackBar()
      ..showSnackBar(
        SnackBar(
          content: Text(result.message ?? ''),
          backgroundColor: result.isSuccess ? null : MiloColors.error,
          behavior: SnackBarBehavior.floating,
        ),
      );

    if (result.isSuccess) {
      Navigator.of(context).pop();
    }
  }
}

class _ActionStatusBanner extends StatelessWidget {
  const _ActionStatusBanner({required this.message, required this.isError});

  final String message;
  final bool isError;

  @override
  Widget build(BuildContext context) {
    return Container(
      width: double.infinity,
      padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 12),
      decoration: BoxDecoration(
        color: isError
            ? MiloColors.error.withValues(alpha: 0.12)
            : MiloColors.primary.withValues(alpha: 0.12),
        borderRadius: BorderRadius.circular(14),
        border: Border.all(
          color: isError
              ? MiloColors.error.withValues(alpha: 0.3)
              : MiloColors.primary.withValues(alpha: 0.25),
        ),
      ),
      child: Text(
        message,
        style: TextStyle(
          fontFamily: 'Inter',
          fontSize: 13,
          height: 1.35,
          color: isError ? MiloColors.error : MiloColors.primary,
          fontWeight: FontWeight.w600,
        ),
      ),
    );
  }
}

class _ActionButton extends StatelessWidget {
  const _ActionButton({
    required this.label,
    required this.isSubmitting,
    required this.isEnabled,
    required this.onPressed,
  });

  final String label;
  final bool isSubmitting;
  final bool isEnabled;
  final VoidCallback onPressed;

  @override
  Widget build(BuildContext context) {
    return OutlinedButton(
      onPressed: isEnabled ? onPressed : null,
      style: OutlinedButton.styleFrom(
        foregroundColor: MiloColors.onSurfaceVariant,
        side: BorderSide(
          color: MiloColors.outlineVariant.withValues(alpha: 0.15),
        ),
        disabledForegroundColor: MiloColors.onSurfaceVariant,
        disabledBackgroundColor: MiloColors.surfaceContainerLow.withValues(
          alpha: 0.45,
        ),
        padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 12),
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          if (isSubmitting) ...[
            const SizedBox(
              width: 14,
              height: 14,
              child: CircularProgressIndicator(strokeWidth: 2),
            ),
            const SizedBox(width: 8),
          ],
          Text(label),
        ],
      ),
    );
  }
}

const _defaultDiscoverActions = [
  DiscoverActionTypes.addToWatchlist,
  DiscoverActionTypes.markWatched,
  DiscoverActionTypes.hide,
  DiscoverActionTypes.blockTitle,
  DiscoverActionTypes.moreLikeThis,
  DiscoverActionTypes.lessLikeThis,
];

String _formatLabel(String raw) {
  return raw
      .split('_')
      .where((part) => part.isNotEmpty)
      .map((part) => '${part[0].toUpperCase()}${part.substring(1)}')
      .join(' ');
}
