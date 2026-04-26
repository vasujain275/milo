import 'dart:ui';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../../app/theme/colors.dart';
import '../../controller/discover_controller.dart';
import '../../data/discover_models.dart';

class DiscoverCardSheet extends ConsumerWidget {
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
  Widget build(BuildContext context, WidgetRef ref) {
    final bottomInset = MediaQuery.viewInsetsOf(context).bottom;
    final discoverState = ref.watch(discoverControllerProvider);
    final activeAction = discoverState.activeAction;
    final isSubmittingAnyAction = activeAction != null;
    final availableActions = card.availableActions.isNotEmpty
        ? card.availableActions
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
                  card.canonicalName,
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
                if (card.shortRationale.isNotEmpty) ...[
                  const SizedBox(height: 16),
                  Text(
                    card.shortRationale,
                    style: const TextStyle(
                      fontFamily: 'Inter',
                      fontSize: 14,
                      height: 1.5,
                      color: MiloColors.onSurface,
                    ),
                  ),
                ],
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
                            activeAction?.matches(
                              actionType: action,
                              unifiedTitleId: card.unifiedTitleId,
                            ) ??
                            false,
                        isEnabled: !isSubmittingAnyAction,
                        onPressed: () => _submitAction(context, ref, action),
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
      if (card.year != null) card.year.toString(),
      if (card.titleType.isNotEmpty) _formatLabel(card.titleType),
    ];
    return values.join(' • ');
  }

  Future<void> _submitAction(
    BuildContext context,
    WidgetRef ref,
    String action,
  ) async {
    final messenger = ScaffoldMessenger.of(scaffoldContext);
    final controller = ref.read(discoverControllerProvider.notifier);
    final result = await controller.submitAction(
      actionType: action,
      unifiedTitleId: card.unifiedTitleId,
      feedId: feedId,
      sectionId: sectionId,
    );

    if (!context.mounted) return;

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
