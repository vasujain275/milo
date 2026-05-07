import 'dart:ui';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../app/theme/colors.dart';
import '../../../app/shell/connection_indicator.dart';
import '../../discover/controller/discover_controller.dart';
import '../../discover/data/discover_models.dart';
import '../data/title_detail_models.dart';
import '../data/title_detail_providers.dart';
import 'title_motion.dart';
import 'title_detail_screen.dart';
import '../../../core/utils/string_utils.dart';

class TitlePopupDialog extends ConsumerStatefulWidget {
  const TitlePopupDialog({
    super.key,
    required this.titleId,
    required this.fallbackTitle,
    required this.fallbackTitleType,
    required this.fallbackPosterUrl,
    required this.fallbackYear,
    required this.supportedActions,
    required this.feedId,
    required this.sectionId,
    this.discoverContext,
    this.onAskMilo,
  });

  final String titleId;
  final String fallbackTitle;
  final String fallbackTitleType;
  final String? fallbackPosterUrl;
  final int? fallbackYear;
  final List<String> supportedActions;
  final String feedId;
  final String sectionId;
  final TitleRecommendationContext? discoverContext;
  final VoidCallback? onAskMilo;

  static Future<void> show({
    required BuildContext context,
    required String titleId,
    required String fallbackTitle,
    required String fallbackTitleType,
    required String? fallbackPosterUrl,
    required int? fallbackYear,
    required List<String> supportedActions,
    required String feedId,
    required String sectionId,
    TitleRecommendationContext? discoverContext,
    VoidCallback? onAskMilo,
  }) {
    return showGeneralDialog(
      context: context,
      barrierDismissible: true,
      barrierLabel: 'Dismiss',
      barrierColor: Colors.black.withValues(alpha: 0.6),
      transitionDuration: kTitlePopupTransitionDuration,
      pageBuilder: (context, animation, secondaryAnimation) {
        return AnimatedBuilder(
          animation: animation,
          builder: (context, child) {
            return BackdropFilter(
              filter: ImageFilter.blur(
                sigmaX: titlePopupBlurSigma(animation),
                sigmaY: titlePopupBlurSigma(animation),
              ),
              child: child,
            );
          },
          child: TitlePopupDialog(
            titleId: titleId,
            fallbackTitle: fallbackTitle,
            fallbackTitleType: fallbackTitleType,
            fallbackPosterUrl: fallbackPosterUrl,
            fallbackYear: fallbackYear,
            supportedActions: supportedActions,
            feedId: feedId,
            sectionId: sectionId,
            discoverContext: discoverContext,
            onAskMilo: onAskMilo,
          ),
        );
      },
      transitionBuilder: (context, animation, secondaryAnimation, child) {
        return buildTitlePopupTransition(animation: animation, child: child);
      },
    );
  }

  @override
  ConsumerState<TitlePopupDialog> createState() => _TitlePopupDialogState();
}

class _TitlePopupDialogState extends ConsumerState<TitlePopupDialog> {
  double _dragOffset = 0;

  void _onExpand() {
    Navigator.of(context).push(
      PageRouteBuilder(
        pageBuilder: (context, animation, secondaryAnimation) {
          return TitleDetailScreen(
            titleId: widget.titleId,
            fallbackTitle: widget.fallbackTitle,
            fallbackTitleType: widget.fallbackTitleType,
            fallbackPosterUrl: widget.fallbackPosterUrl,
            fallbackYear: widget.fallbackYear,
            supportedActions: widget.supportedActions,
            feedId: widget.feedId,
            sectionId: widget.sectionId,
            discoverContext: widget.discoverContext,
            onAskMilo: widget.onAskMilo,
          );
        },
        transitionsBuilder: (context, animation, secondaryAnimation, child) {
          return buildTitleRouteTransition(animation: animation, child: child);
        },
        transitionDuration: kTitleRouteTransitionDuration,
        reverseTransitionDuration: kTitleRouteTransitionDuration,
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    final detailAsync = ref.watch(titleDetailProvider(widget.titleId));
    final detail = detailAsync.valueOrNull;

    final title = detail?.title ?? widget.fallbackTitle;
    final titleType = detail?.titleType ?? widget.fallbackTitleType;
    final posterUrl = detail?.posterUrl ?? widget.fallbackPosterUrl;
    final year = detail?.year ?? widget.fallbackYear;
    final synopsis = (detail?.synopsis ?? '').cleanHtml();
    final metadataLabels =
        (detail?.displayMetadata ?? _fallbackMetadata(titleType, year))
            .map((e) => e.cleanHtml())
            .toList();
    final rationale =
        ((detail?.recommendationContext?.rationale ??
                    widget.discoverContext?.rationale) ??
                '')
            .cleanHtml();

    final screenHeight = MediaQuery.of(context).size.height;
    final connectionState = ref.watch(connectionStatusProvider);
    final isOffline =
        connectionState == ConnectionStatus.disconnected ||
        connectionState == ConnectionStatus.error;

    return Material(
      color: Colors.transparent,
      child: Center(
        child: GestureDetector(
          onVerticalDragUpdate: (details) {
            setState(() {
              _dragOffset += details.primaryDelta!;
            });
          },
          onVerticalDragEnd: (details) {
            if (_dragOffset < -80 || details.primaryVelocity! < -500) {
              setState(() {
                _dragOffset = 0;
              });
              _onExpand();
            } else if (_dragOffset > 100 || details.primaryVelocity! > 500) {
              Navigator.of(context).pop();
            } else {
              setState(() {
                _dragOffset = 0;
              });
            }
          },
          child: Transform.translate(
            offset: Offset(0, _dragOffset > 0 ? _dragOffset : _dragOffset / 2),
            child: Opacity(
              opacity: (1 - (_dragOffset.abs() / 300)).clamp(0.0, 1.0),
              child: Padding(
                padding: const EdgeInsets.symmetric(horizontal: 16),
                child: Container(
                  width: double.infinity,
                  constraints: BoxConstraints(maxHeight: screenHeight * 0.85),
                  decoration: BoxDecoration(
                    color: MiloColors.surfaceContainerLow.withValues(
                      alpha: 0.95,
                    ),
                    borderRadius: BorderRadius.circular(32),
                    border: Border.all(
                      color: MiloColors.outlineVariant.withValues(alpha: 0.15),
                    ),
                    boxShadow: [
                      BoxShadow(
                        color: Colors.black.withValues(alpha: 0.4),
                        blurRadius: 40,
                        spreadRadius: 10,
                      ),
                    ],
                  ),
                  child: ClipRRect(
                    borderRadius: BorderRadius.circular(32),
                    child: BackdropFilter(
                      filter: ImageFilter.blur(sigmaX: 20, sigmaY: 20),
                      child: Column(
                        mainAxisSize: MainAxisSize.min,
                        children: [
                          Flexible(
                            child: GestureDetector(
                              behavior: HitTestBehavior.opaque,
                              onTap: _onExpand,
                              child: Stack(
                                children: [
                                  Positioned(
                                    top: 0,
                                    left: 0,
                                    right: 0,
                                    height: 200,
                                    child: Hero(
                                      tag: titleBackdropHeroTag(widget.titleId),
                                      createRectTween: createTitleHeroRectTween,
                                      child: _PopupBackdrop(
                                        posterUrl: posterUrl,
                                      ),
                                    ),
                                  ),
                                  SingleChildScrollView(
                                    physics: const ClampingScrollPhysics(),
                                    child: Column(
                                      mainAxisSize: MainAxisSize.min,
                                      children: [
                                        Padding(
                                          padding: const EdgeInsets.fromLTRB(
                                            20,
                                            48,
                                            20,
                                            16,
                                          ),
                                          child: Row(
                                            crossAxisAlignment:
                                                CrossAxisAlignment.start,
                                            children: [
                                              Hero(
                                                tag: titlePosterHeroTag(
                                                  widget.titleId,
                                                ),
                                                createRectTween:
                                                    createTitleHeroRectTween,
                                                flightShuttleBuilder:
                                                    titlePosterFlightShuttleBuilder,
                                                child: _PosterArt(
                                                  posterUrl: posterUrl,
                                                  title: title,
                                                ),
                                              ),
                                              const SizedBox(width: 16),
                                              Expanded(
                                                child: Padding(
                                                  padding:
                                                      const EdgeInsets.only(
                                                        top: 80,
                                                      ),
                                                  child: Column(
                                                    crossAxisAlignment:
                                                        CrossAxisAlignment
                                                            .start,
                                                    children: [
                                                      if (isOffline)
                                                        Container(
                                                          margin:
                                                              const EdgeInsets.only(
                                                                bottom: 8,
                                                              ),
                                                          padding:
                                                              const EdgeInsets.symmetric(
                                                                horizontal: 8,
                                                                vertical: 4,
                                                              ),
                                                          decoration: BoxDecoration(
                                                            color: MiloColors
                                                                .surfaceContainerHigh,
                                                            borderRadius:
                                                                BorderRadius.circular(
                                                                  6,
                                                                ),
                                                          ),
                                                          child: const Row(
                                                            mainAxisSize:
                                                                MainAxisSize
                                                                    .min,
                                                            children: [
                                                              Icon(
                                                                Icons.cloud_off,
                                                                size: 12,
                                                                color: MiloColors
                                                                    .onSurfaceVariant,
                                                              ),
                                                              SizedBox(
                                                                width: 4,
                                                              ),
                                                              Text(
                                                                'Offline',
                                                                style: TextStyle(
                                                                  fontFamily:
                                                                      'Inter',
                                                                  fontSize: 10,
                                                                  fontWeight:
                                                                      FontWeight
                                                                          .w600,
                                                                  color: MiloColors
                                                                      .onSurfaceVariant,
                                                                ),
                                                              ),
                                                            ],
                                                          ),
                                                        ),
                                                      Text(
                                                        title,
                                                        maxLines: 3,
                                                        overflow: TextOverflow
                                                            .ellipsis,
                                                        style: const TextStyle(
                                                          fontFamily: 'Manrope',
                                                          fontSize: 24,
                                                          fontWeight:
                                                              FontWeight.w700,
                                                          letterSpacing: 1.0,
                                                          color: MiloColors
                                                              .onSurface,
                                                          shadows: [
                                                            Shadow(
                                                              color: Colors
                                                                  .black54,
                                                              blurRadius: 8,
                                                            ),
                                                          ],
                                                        ),
                                                      ),
                                                      const SizedBox(height: 6),
                                                      Text(
                                                        metadataLabels.join(
                                                          ' • ',
                                                        ),
                                                        style: const TextStyle(
                                                          fontFamily: 'Inter',
                                                          fontSize: 13,
                                                          color: MiloColors
                                                              .onSurfaceVariant,
                                                          shadows: [
                                                            Shadow(
                                                              color: Colors
                                                                  .black87,
                                                              blurRadius: 4,
                                                            ),
                                                          ],
                                                        ),
                                                      ),
                                                    ],
                                                  ),
                                                ),
                                              ),
                                            ],
                                          ),
                                        ),
                                        Padding(
                                          padding: const EdgeInsets.symmetric(
                                            horizontal: 20,
                                          ),
                                          child: Column(
                                            crossAxisAlignment:
                                                CrossAxisAlignment.start,
                                            children: [
                                              if (rationale.isNotEmpty) ...[
                                                const SizedBox(height: 16),
                                                Row(
                                                  crossAxisAlignment:
                                                      CrossAxisAlignment.start,
                                                  children: [
                                                    const Icon(
                                                      Icons.auto_awesome,
                                                      size: 16,
                                                      color: MiloColors.primary,
                                                    ),
                                                    const SizedBox(width: 8),
                                                    Expanded(
                                                      child: Text(
                                                        rationale,
                                                        maxLines: 2,
                                                        overflow: TextOverflow
                                                            .ellipsis,
                                                        style: const TextStyle(
                                                          fontFamily: 'Inter',
                                                          fontSize: 13,
                                                          fontWeight:
                                                              FontWeight.w600,
                                                          color: MiloColors
                                                              .onSurface,
                                                        ),
                                                      ),
                                                    ),
                                                  ],
                                                ),
                                              ],
                                              if (synopsis.isNotEmpty) ...[
                                                const SizedBox(height: 16),
                                                Text(
                                                  synopsis,
                                                  maxLines: 4,
                                                  overflow:
                                                      TextOverflow.ellipsis,
                                                  style: const TextStyle(
                                                    fontFamily: 'Inter',
                                                    fontSize: 14,
                                                    height: 1.5,
                                                    color: MiloColors
                                                        .onSurfaceVariant,
                                                  ),
                                                ),
                                              ],
                                              const SizedBox(height: 16),
                                              Center(
                                                child: Icon(
                                                  Icons
                                                      .keyboard_arrow_up_rounded,
                                                  size: 24,
                                                  color: MiloColors
                                                      .onSurfaceVariant
                                                      .withValues(alpha: 0.5),
                                                ),
                                              ),
                                            ],
                                          ),
                                        ),
                                      ],
                                    ),
                                  ),
                                  const Positioned(
                                    top: 12,
                                    left: 0,
                                    right: 0,
                                    child: _DragHandle(),
                                  ),
                                ],
                              ),
                            ),
                          ),
                          Container(
                            height: 1,
                            color: MiloColors.outlineVariant.withValues(
                              alpha: 0.1,
                            ),
                          ),
                          Padding(
                            padding: const EdgeInsets.fromLTRB(20, 16, 20, 20),
                            child: _ActionArea(
                              titleId: widget.titleId,
                              feedId: widget.feedId,
                              sectionId: widget.sectionId,
                              supportedActions: widget.supportedActions,
                              onAskMilo: widget.onAskMilo,
                              onOpenDetails: _onExpand,
                            ),
                          ),
                        ],
                      ),
                    ),
                  ),
                ),
              ),
            ),
          ),
        ),
      ),
    );
  }

  List<String> _fallbackMetadata(String titleType, int? year) {
    final values = <String>[
      if (year != null) year.toString(),
      if (titleType.isNotEmpty) _formatLabel(titleType),
    ];
    return values;
  }
}

class _DragHandle extends StatelessWidget {
  const _DragHandle();
  @override
  Widget build(BuildContext context) {
    return Center(
      child: Container(
        width: 40,
        height: 5,
        decoration: BoxDecoration(
          color: Colors.white.withValues(alpha: 0.4),
          borderRadius: BorderRadius.circular(999),
          boxShadow: [
            BoxShadow(
              color: Colors.white.withValues(alpha: 0.1),
              blurRadius: 4,
              spreadRadius: 1,
            ),
          ],
        ),
      ),
    );
  }
}

class _PopupBackdrop extends StatelessWidget {
  const _PopupBackdrop({required this.posterUrl});
  final String? posterUrl;

  @override
  Widget build(BuildContext context) {
    return Stack(
      fit: StackFit.expand,
      children: [
        if (posterUrl != null && posterUrl!.isNotEmpty)
          Image.network(
            posterUrl!,
            fit: BoxFit.cover,
            alignment: Alignment.topCenter,
            errorBuilder: (context, error, stackTrace) =>
                const _BackdropFallback(),
          )
        else
          const _BackdropFallback(),
        DecoratedBox(
          decoration: BoxDecoration(
            gradient: LinearGradient(
              begin: Alignment.topCenter,
              end: Alignment.bottomCenter,
              colors: [
                Colors.black.withValues(alpha: 0.3),
                MiloColors.surface.withValues(alpha: 0.1),
                MiloColors.surface,
              ],
              stops: const [0.0, 0.6, 1.0],
            ),
          ),
        ),
      ],
    );
  }
}

class _BackdropFallback extends StatelessWidget {
  const _BackdropFallback();
  @override
  Widget build(BuildContext context) {
    return const DecoratedBox(
      decoration: BoxDecoration(
        gradient: LinearGradient(
          begin: Alignment.topCenter,
          end: Alignment.bottomCenter,
          colors: [MiloColors.surfaceContainerHigh, MiloColors.surface],
        ),
      ),
    );
  }
}

class _PosterArt extends StatelessWidget {
  const _PosterArt({required this.posterUrl, required this.title});

  final String? posterUrl;
  final String title;

  @override
  Widget build(BuildContext context) {
    return SizedBox(
      width: 110,
      child: AspectRatio(
        aspectRatio: 2 / 3,
        child: DecoratedBox(
          decoration: BoxDecoration(
            borderRadius: BorderRadius.circular(16),
            boxShadow: [
              BoxShadow(
                color: Colors.black.withValues(alpha: 0.4),
                blurRadius: 20,
                spreadRadius: 2,
              ),
            ],
          ),
          child: ClipRRect(
            borderRadius: BorderRadius.circular(16),
            child: posterUrl == null || posterUrl!.isEmpty
                ? Container(
                    color: MiloColors.surfaceContainerHigh,
                    alignment: Alignment.center,
                    child: const Icon(
                      Icons.movie_outlined,
                      color: MiloColors.onSurfaceVariant,
                    ),
                  )
                : Image.network(
                    posterUrl!,
                    fit: BoxFit.cover,
                    errorBuilder: (context, error, stackTrace) => Container(
                      color: MiloColors.surfaceContainerHigh,
                      alignment: Alignment.center,
                      child: const Icon(
                        Icons.broken_image_outlined,
                        color: MiloColors.onSurfaceVariant,
                      ),
                    ),
                  ),
          ),
        ),
      ),
    );
  }
}

class _ActionArea extends ConsumerStatefulWidget {
  const _ActionArea({
    required this.titleId,
    required this.feedId,
    required this.sectionId,
    required this.supportedActions,
    required this.onAskMilo,
    this.onOpenDetails,
  });

  final String titleId;
  final String feedId;
  final String sectionId;
  final List<String> supportedActions;
  final VoidCallback? onAskMilo;
  final VoidCallback? onOpenDetails;

  @override
  ConsumerState<_ActionArea> createState() => _ActionAreaState();
}

class _ActionAreaState extends ConsumerState<_ActionArea> {
  String? _statusMessage;
  bool _statusIsError = false;
  String? _pendingAction;

  @override
  Widget build(BuildContext context) {
    final activeAction = ref.watch(discoverControllerProvider).activeAction;
    final supported = widget.supportedActions.isNotEmpty
        ? widget.supportedActions
        : _defaultDiscoverActions;

    final isAnyActionActive = activeAction != null;

    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        if (_statusMessage != null) ...[
          _ActionStatusBanner(
            message: _statusMessage!,
            isError: _statusIsError,
          ),
          const SizedBox(height: 10),
        ],
        Wrap(
          spacing: 8,
          runSpacing: 8,
          children: [
            for (final action in supported)
              _ActionButton(
                label: _formatActionLabel(action),
                isSubmitting:
                    (_pendingAction == action &&
                    activeAction?.matches(
                          actionType: action,
                          unifiedTitleId: widget.titleId,
                        ) ==
                        true),
                isEnabled: !isAnyActionActive,
                onPressed: () => _submitAction(context, action),
              ),
            DecoratedBox(
              decoration: BoxDecoration(
                gradient: LinearGradient(
                  colors: [
                    MiloColors.primary.withValues(alpha: 0.9),
                    MiloColors.primaryDim,
                  ],
                ),
                borderRadius: BorderRadius.circular(14),
                border: Border.all(
                  color: MiloColors.primary.withValues(alpha: 0.4),
                  width: 1,
                ),
                boxShadow: [
                  BoxShadow(
                    color: MiloColors.primary.withValues(alpha: 0.2),
                    blurRadius: 16,
                    spreadRadius: 1,
                  ),
                ],
              ),
              child: TextButton.icon(
                onPressed: isAnyActionActive ? null : widget.onAskMilo,
                style: TextButton.styleFrom(
                  foregroundColor: MiloColors.onSurface,
                  padding: const EdgeInsets.symmetric(
                    vertical: 14,
                    horizontal: 16,
                  ),
                  shape: RoundedRectangleBorder(
                    borderRadius: BorderRadius.circular(14),
                  ),
                ),
                icon: const Icon(Icons.auto_awesome_rounded, size: 15),
                label: const Text(
                  'Ask Milo',
                  style: TextStyle(
                    fontFamily: 'Inter',
                    fontSize: 13,
                    fontWeight: FontWeight.w700,
                    letterSpacing: 0.2,
                  ),
                ),
              ),
            ),
          ],
        ),
        if (widget.onOpenDetails != null) ...[
          const SizedBox(height: 12),
          OutlinedButton.icon(
            onPressed: isAnyActionActive ? null : widget.onOpenDetails,
            style: OutlinedButton.styleFrom(
              foregroundColor: MiloColors.onSurface,
              side: BorderSide(
                color: MiloColors.outlineVariant.withValues(alpha: 0.15),
              ),
              padding: const EdgeInsets.symmetric(vertical: 14, horizontal: 16),
            ),
            icon: const Icon(Icons.open_in_full_rounded, size: 16),
            label: const Text('Open details'),
          ),
        ],
      ],
    );
  }

  Future<void> _submitAction(BuildContext context, String action) async {
    setState(() {
      _pendingAction = action;
      _statusMessage = null;
    });

    final controller = ref.read(discoverControllerProvider.notifier);
    final result = await controller.submitAction(
      actionType: action,
      unifiedTitleId: widget.titleId,
      feedId: widget.feedId,
      sectionId: widget.sectionId,
    );
    if (!context.mounted) return;

    setState(() {
      _pendingAction = null;
      _statusMessage = result.message;
      _statusIsError = !result.isSuccess;
    });

    ScaffoldMessenger.of(context)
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
          color: MiloColors.outlineVariant.withValues(alpha: 0.2),
        ),
        padding: const EdgeInsets.symmetric(vertical: 14, horizontal: 16),
        shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(14)),
      ),
      child: isSubmitting
          ? const SizedBox(
              width: 14,
              height: 14,
              child: CircularProgressIndicator(strokeWidth: 2),
            )
          : Text(
              label,
              style: const TextStyle(
                fontFamily: 'Inter',
                fontSize: 13,
                fontWeight: FontWeight.w600,
              ),
            ),
    );
  }
}

String _formatLabel(String raw) {
  return raw
      .split('_')
      .where((p) => p.isNotEmpty)
      .map((p) => '${p[0].toUpperCase()}${p.substring(1)}')
      .join(' ');
}

const _defaultDiscoverActions = [
  DiscoverActionTypes.addToWatchlist,
  DiscoverActionTypes.markWatched,
  DiscoverActionTypes.hide,
  DiscoverActionTypes.blockTitle,
  DiscoverActionTypes.moreLikeThis,
  DiscoverActionTypes.lessLikeThis,
];

String _formatActionLabel(String raw) {
  switch (raw) {
    case DiscoverActionTypes.addToWatchlist:
      return 'Watchlist';
    case DiscoverActionTypes.markWatched:
      return 'Watched';
    case DiscoverActionTypes.hide:
      return 'Hide';
    case DiscoverActionTypes.blockTitle:
      return 'Block';
    case DiscoverActionTypes.moreLikeThis:
      return 'More like this';
    case DiscoverActionTypes.lessLikeThis:
      return 'Less like this';
    default:
      return _formatLabel(raw);
  }
}
