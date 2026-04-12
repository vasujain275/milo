import 'dart:ui';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../app/theme/colors.dart';
import '../../discover/controller/discover_controller.dart';
import '../../discover/data/discover_models.dart';
import '../data/title_detail_models.dart';
import '../data/title_detail_providers.dart';

class TitleDetailSheet extends ConsumerStatefulWidget {
  const TitleDetailSheet({
    super.key,
    required this.titleId,
    required this.fallbackTitle,
    required this.fallbackTitleType,
    required this.supportedActions,
    required this.feedId,
    required this.sectionId,
    required this.scaffoldContext,
    this.fallbackPosterUrl,
    this.fallbackYear,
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
  final BuildContext scaffoldContext;
  final TitleRecommendationContext? discoverContext;
  final VoidCallback? onAskMilo;

  @override
  ConsumerState<TitleDetailSheet> createState() => _TitleDetailSheetState();
}

class _TitleDetailSheetState extends ConsumerState<TitleDetailSheet> {
  bool _showFullSynopsis = false;

  @override
  Widget build(BuildContext context) {
    final detailAsync = ref.watch(titleDetailProvider(widget.titleId));
    final detail = detailAsync.valueOrNull;

    final title = detail?.title ?? widget.fallbackTitle;
    final titleType = detail?.titleType ?? widget.fallbackTitleType;
    final posterUrl = detail?.posterUrl ?? widget.fallbackPosterUrl;
    final year = detail?.year ?? widget.fallbackYear;
    final synopsis = detail?.synopsis ?? '';
    final genres = detail?.genres ?? const [];
    final themes = detail?.themes ?? const [];
    final metadataLabels =
        detail?.displayMetadata ?? _fallbackMetadata(titleType, year);
    final relatedTitles = detail?.relatedTitles ?? const [];
    final recommendationContext =
        detail?.recommendationContext ?? widget.discoverContext;

    return SafeArea(
      top: false,
      child: DraggableScrollableSheet(
        initialChildSize: 0.35,
        minChildSize: 0.35,
        maxChildSize: 1.0,
        builder: (context, scrollController) {
          return Padding(
            padding: const EdgeInsets.fromLTRB(16, 12, 16, 16),
            child: ClipRRect(
              borderRadius: BorderRadius.circular(28),
              child: BackdropFilter(
                filter: ImageFilter.blur(sigmaX: 24, sigmaY: 24),
                child: Container(
                  decoration: BoxDecoration(
                    gradient: LinearGradient(
                      begin: Alignment.topCenter,
                      end: Alignment.bottomCenter,
                      colors: [
                        MiloColors.surfaceContainerLow.withValues(alpha: 0.92),
                        MiloColors.surfaceContainer.withValues(alpha: 0.92),
                      ],
                    ),
                  ),
                  child: CustomScrollView(
                    controller: scrollController,
                    slivers: [
                      const SliverToBoxAdapter(child: SizedBox(height: 10)),
                      const SliverToBoxAdapter(child: _SheetHandle()),
                      SliverToBoxAdapter(
                        child: Padding(
                          padding: const EdgeInsets.fromLTRB(18, 18, 18, 0),
                          child: _DetailHeader(
                            title: title,
                            titleType: titleType,
                            posterUrl: posterUrl,
                            year: year,
                            metadataLabels: metadataLabels,
                            synopsis: synopsis,
                            showFullSynopsis: _showFullSynopsis,
                            onToggleSynopsis: synopsis.isEmpty
                                ? null
                                : () {
                                    setState(() {
                                      _showFullSynopsis = !_showFullSynopsis;
                                    });
                                  },
                          ),
                        ),
                      ),
                      if (recommendationContext != null &&
                          (recommendationContext.rationale.isNotEmpty ||
                              recommendationContext.matchedSignals.isNotEmpty ||
                              recommendationContext
                                  .sectionNarration
                                  .isNotEmpty))
                        SliverToBoxAdapter(
                          child: Padding(
                            padding: const EdgeInsets.fromLTRB(18, 20, 18, 0),
                            child: _WhyThisFitsCard(
                              context: recommendationContext,
                            ),
                          ),
                        ),
                      if (genres.isNotEmpty || themes.isNotEmpty)
                        SliverToBoxAdapter(
                          child: Padding(
                            padding: const EdgeInsets.fromLTRB(18, 20, 18, 0),
                            child: _TagSections(genres: genres, themes: themes),
                          ),
                        ),
                      if (relatedTitles.isNotEmpty)
                        SliverToBoxAdapter(
                          child: Padding(
                            padding: const EdgeInsets.fromLTRB(18, 22, 18, 0),
                            child: _RelatedTitlesRail(
                              relatedTitles: relatedTitles,
                            ),
                          ),
                        ),
                      SliverToBoxAdapter(
                        child: Padding(
                          padding: const EdgeInsets.fromLTRB(18, 24, 18, 12),
                          child: _ActionArea(
                            titleId: widget.titleId,
                            feedId: widget.feedId,
                            sectionId: widget.sectionId,
                            supportedActions: widget.supportedActions,
                            scaffoldContext: widget.scaffoldContext,
                            onAskMilo: widget.onAskMilo,
                          ),
                        ),
                      ),
                      const SliverToBoxAdapter(child: SizedBox(height: 24)),
                    ],
                  ),
                ),
              ),
            ),
          );
        },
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

class _SheetHandle extends StatelessWidget {
  const _SheetHandle();

  @override
  Widget build(BuildContext context) {
    return Center(
      child: Container(
        width: 46,
        height: 4,
        decoration: BoxDecoration(
          color: MiloColors.outlineVariant.withValues(alpha: 0.65),
          borderRadius: BorderRadius.circular(999),
        ),
      ),
    );
  }
}

class _DetailHeader extends StatelessWidget {
  const _DetailHeader({
    required this.title,
    required this.titleType,
    required this.posterUrl,
    required this.year,
    required this.metadataLabels,
    required this.synopsis,
    required this.showFullSynopsis,
    required this.onToggleSynopsis,
  });

  final String title;
  final String titleType;
  final String? posterUrl;
  final int? year;
  final List<String> metadataLabels;
  final String synopsis;
  final bool showFullSynopsis;
  final VoidCallback? onToggleSynopsis;

  @override
  Widget build(BuildContext context) {
    return Row(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        _PosterArt(posterUrl: posterUrl, title: title),
        const SizedBox(width: 16),
        Expanded(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(
                title,
                style: const TextStyle(
                  fontFamily: 'Manrope',
                  fontSize: 24,
                  fontWeight: FontWeight.w700,
                  letterSpacing: 1.1,
                  color: MiloColors.onSurface,
                ),
              ),
              const SizedBox(height: 8),
              Text(
                _metadataText(titleType, year, metadataLabels),
                style: const TextStyle(
                  fontFamily: 'Inter',
                  color: MiloColors.onSurfaceVariant,
                ),
              ),
              if (synopsis.isNotEmpty) ...[
                const SizedBox(height: 14),
                Text(
                  synopsis,
                  maxLines: showFullSynopsis ? null : 5,
                  overflow: showFullSynopsis
                      ? TextOverflow.visible
                      : TextOverflow.ellipsis,
                  style: const TextStyle(
                    fontFamily: 'Inter',
                    height: 1.5,
                    color: MiloColors.onSurface,
                  ),
                ),
                if (onToggleSynopsis != null) ...[
                  const SizedBox(height: 8),
                  TextButton(
                    onPressed: onToggleSynopsis,
                    style: TextButton.styleFrom(
                      foregroundColor: MiloColors.primary,
                      padding: EdgeInsets.zero,
                      tapTargetSize: MaterialTapTargetSize.shrinkWrap,
                    ),
                    child: Text(showFullSynopsis ? 'Show less' : 'Read more'),
                  ),
                ],
              ],
            ],
          ),
        ),
      ],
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
      width: 108,
      child: AspectRatio(
        aspectRatio: 2 / 3,
        child: DecoratedBox(
          decoration: BoxDecoration(
            borderRadius: BorderRadius.circular(18),
            boxShadow: [
              BoxShadow(
                color: MiloColors.primaryDim.withValues(alpha: 0.22),
                blurRadius: 28,
                spreadRadius: 1,
              ),
              BoxShadow(
                color: MiloColors.primary.withValues(alpha: 0.08),
                blurRadius: 48,
                spreadRadius: 4,
              ),
            ],
          ),
          child: ClipRRect(
            borderRadius: BorderRadius.circular(18),
            child: posterUrl == null || posterUrl!.isEmpty
                ? _PosterFallback(title: title)
                : Image.network(
                    posterUrl!,
                    fit: BoxFit.cover,
                    errorBuilder: (_, _, _) => _PosterFallback(title: title),
                  ),
          ),
        ),
      ),
    );
  }
}

class _PosterFallback extends StatelessWidget {
  const _PosterFallback({required this.title});

  final String title;

  @override
  Widget build(BuildContext context) {
    return Container(
      decoration: const BoxDecoration(
        gradient: LinearGradient(
          begin: Alignment.topCenter,
          end: Alignment.bottomCenter,
          colors: [
            MiloColors.surfaceContainerHigh,
            MiloColors.surfaceContainer,
          ],
        ),
      ),
      alignment: Alignment.center,
      padding: const EdgeInsets.all(14),
      child: Text(
        title,
        textAlign: TextAlign.center,
        style: const TextStyle(
          fontFamily: 'Inter',
          fontSize: 12,
          fontWeight: FontWeight.w600,
          color: MiloColors.onSurfaceVariant,
        ),
      ),
    );
  }
}

class _WhyThisFitsCard extends StatelessWidget {
  const _WhyThisFitsCard({required this.context});

  final TitleRecommendationContext context;

  @override
  Widget build(BuildContext context) {
    return Container(
      padding: const EdgeInsets.all(16),
      decoration: BoxDecoration(
        color: MiloColors.surfaceContainerHigh.withValues(alpha: 0.72),
        borderRadius: BorderRadius.circular(20),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          const Text(
            'Why this fits',
            style: TextStyle(
              fontFamily: 'Inter',
              fontSize: 13,
              fontWeight: FontWeight.w700,
              color: MiloColors.primary,
            ),
          ),
          if (this.context.rationale.isNotEmpty) ...[
            const SizedBox(height: 10),
            Text(
              this.context.rationale,
              style: const TextStyle(
                fontFamily: 'Inter',
                height: 1.45,
                color: MiloColors.onSurface,
              ),
            ),
          ],
          if (this.context.matchedSignals.isNotEmpty) ...[
            const SizedBox(height: 12),
            Wrap(
              spacing: 8,
              runSpacing: 8,
              children: [
                for (final signal in this.context.matchedSignals)
                  _SignalChip(label: signal),
              ],
            ),
          ],
        ],
      ),
    );
  }
}

class _TagSections extends StatelessWidget {
  const _TagSections({required this.genres, required this.themes});

  final List<String> genres;
  final List<String> themes;

  @override
  Widget build(BuildContext context) {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        if (genres.isNotEmpty) ...[
          const Text(
            'Genres',
            style: TextStyle(
              fontFamily: 'Inter',
              fontSize: 13,
              fontWeight: FontWeight.w700,
              color: MiloColors.onSurfaceVariant,
            ),
          ),
          const SizedBox(height: 10),
          Wrap(
            spacing: 8,
            runSpacing: 8,
            children: [for (final genre in genres) _SignalChip(label: genre)],
          ),
        ],
        if (themes.isNotEmpty) ...[
          const SizedBox(height: 18),
          const Text(
            'Themes',
            style: TextStyle(
              fontFamily: 'Inter',
              fontSize: 13,
              fontWeight: FontWeight.w700,
              color: MiloColors.onSurfaceVariant,
            ),
          ),
          const SizedBox(height: 10),
          Wrap(
            spacing: 8,
            runSpacing: 8,
            children: [for (final theme in themes) _SignalChip(label: theme)],
          ),
        ],
      ],
    );
  }
}

class _RelatedTitlesRail extends StatelessWidget {
  const _RelatedTitlesRail({required this.relatedTitles});

  final List<TitleRelatedTitle> relatedTitles;

  @override
  Widget build(BuildContext context) {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        const Text(
          'Related titles',
          style: TextStyle(
            fontFamily: 'Inter',
            fontSize: 13,
            fontWeight: FontWeight.w700,
            color: MiloColors.onSurfaceVariant,
          ),
        ),
        const SizedBox(height: 12),
        SizedBox(
          height: 214,
          child: ListView.separated(
            scrollDirection: Axis.horizontal,
            itemCount: relatedTitles.length,
            separatorBuilder: (_, _) => const SizedBox(width: 12),
            itemBuilder: (context, index) {
              final related = relatedTitles[index];
              return _RelatedTitleCard(related: related);
            },
          ),
        ),
      ],
    );
  }
}

class _RelatedTitleCard extends StatelessWidget {
  const _RelatedTitleCard({required this.related});

  final TitleRelatedTitle related;

  @override
  Widget build(BuildContext context) {
    return SizedBox(
      width: 150,
      child: Container(
        decoration: BoxDecoration(
          color: MiloColors.surfaceContainerLow.withValues(alpha: 0.92),
          borderRadius: BorderRadius.circular(18),
        ),
        child: ClipRRect(
          borderRadius: BorderRadius.circular(18),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Expanded(
                child: related.posterUrl == null || related.posterUrl!.isEmpty
                    ? Container(
                        alignment: Alignment.center,
                        color: MiloColors.surfaceContainerHigh,
                        child: const Icon(
                          Icons.movie_outlined,
                          color: MiloColors.onSurfaceVariant,
                          size: 34,
                        ),
                      )
                    : Image.network(
                        related.posterUrl!,
                        fit: BoxFit.cover,
                        width: double.infinity,
                        errorBuilder: (_, _, _) => Container(
                          alignment: Alignment.center,
                          color: MiloColors.surfaceContainerHigh,
                          child: const Icon(
                            Icons.broken_image_outlined,
                            color: MiloColors.onSurfaceVariant,
                            size: 34,
                          ),
                        ),
                      ),
              ),
              Padding(
                padding: const EdgeInsets.all(12),
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      related.title,
                      maxLines: 2,
                      overflow: TextOverflow.ellipsis,
                      style: const TextStyle(
                        fontFamily: 'Inter',
                        fontSize: 13,
                        fontWeight: FontWeight.w600,
                        color: MiloColors.onSurface,
                      ),
                    ),
                    const SizedBox(height: 4),
                    Text(
                      _metadata(related),
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: const TextStyle(
                        fontFamily: 'Inter',
                        fontSize: 11,
                        color: MiloColors.onSurfaceVariant,
                      ),
                    ),
                    const SizedBox(height: 8),
                    Text(
                      related.reason,
                      maxLines: 3,
                      overflow: TextOverflow.ellipsis,
                      style: const TextStyle(
                        fontFamily: 'Inter',
                        fontSize: 11,
                        height: 1.4,
                        color: MiloColors.onSurfaceVariant,
                      ),
                    ),
                  ],
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }

  String _metadata(TitleRelatedTitle related) {
    final values = <String>[
      if (related.year != null) related.year.toString(),
      if (related.titleType.isNotEmpty) _formatLabel(related.titleType),
    ];
    return values.join(' • ');
  }
}

class _ActionArea extends ConsumerWidget {
  const _ActionArea({
    required this.titleId,
    required this.feedId,
    required this.sectionId,
    required this.supportedActions,
    required this.scaffoldContext,
    required this.onAskMilo,
  });

  final String titleId;
  final String feedId;
  final String sectionId;
  final List<String> supportedActions;
  final BuildContext scaffoldContext;
  final VoidCallback? onAskMilo;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final activeAction = ref.watch(discoverControllerProvider).activeAction;
    final actionOrder = [
      DiscoverActionTypes.addToWatchlist,
      DiscoverActionTypes.markWatched,
      DiscoverActionTypes.hide,
    ];

    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        const Text(
          'Actions',
          style: TextStyle(
            fontFamily: 'Inter',
            fontSize: 13,
            fontWeight: FontWeight.w700,
            color: MiloColors.onSurfaceVariant,
          ),
        ),
        const SizedBox(height: 12),
        Wrap(
          spacing: 10,
          runSpacing: 10,
          children: [
            for (final action in actionOrder)
              _ActionButton(
                label: _formatActionLabel(action),
                isSubmitting:
                    activeAction?.matches(
                      actionType: action,
                      unifiedTitleId: titleId,
                    ) ??
                    false,
                isEnabled:
                    supportedActions.isEmpty ||
                    supportedActions.contains(action),
                onPressed: () => _submitAction(context, ref, action),
              ),
          ],
        ),
        const SizedBox(height: 14),
        SizedBox(
          width: double.infinity,
          child: DecoratedBox(
            decoration: BoxDecoration(
              gradient: const LinearGradient(
                colors: [MiloColors.primary, MiloColors.primaryContainer],
              ),
              borderRadius: BorderRadius.circular(16),
              boxShadow: [
                BoxShadow(
                  color: MiloColors.primaryDim.withValues(alpha: 0.25),
                  blurRadius: 20,
                  spreadRadius: 1,
                ),
              ],
            ),
            child: TextButton(
              onPressed: onAskMilo,
              style: TextButton.styleFrom(
                foregroundColor: MiloColors.onSurface,
                padding: const EdgeInsets.symmetric(vertical: 14),
                shape: RoundedRectangleBorder(
                  borderRadius: BorderRadius.circular(16),
                ),
              ),
              child: const Text('Ask Milo'),
            ),
          ),
        ),
      ],
    );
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
      unifiedTitleId: titleId,
      feedId: feedId,
      sectionId: sectionId,
    );

    if (!context.mounted) return;

    messenger
      ..hideCurrentSnackBar()
      ..showSnackBar(
        SnackBar(
          content: Text(result.message ?? ''),
          backgroundColor: result.isSuccess ? null : Colors.red,
        ),
      );

    if (result.isSuccess && action == DiscoverActionTypes.hide) {
      Navigator.of(context).maybePop();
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
          color: MiloColors.outlineVariant.withValues(alpha: 0.2),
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

class _SignalChip extends StatelessWidget {
  const _SignalChip({required this.label});

  final String label;

  @override
  Widget build(BuildContext context) {
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 8),
      decoration: BoxDecoration(
        color: MiloColors.surfaceContainerLow,
        borderRadius: BorderRadius.circular(999),
      ),
      child: Text(
        label,
        style: const TextStyle(
          fontFamily: 'Inter',
          fontSize: 12,
          color: MiloColors.onSurface,
        ),
      ),
    );
  }
}

String _metadataText(String titleType, int? year, List<String> metadataLabels) {
  final values = <String>[
    if (year != null) year.toString(),
    if (titleType.isNotEmpty) _formatLabel(titleType),
    ...metadataLabels,
  ];
  return values.where((value) => value.isNotEmpty).join(' • ');
}

String _formatLabel(String raw) {
  return raw
      .split('_')
      .where((part) => part.isNotEmpty)
      .map((part) => '${part[0].toUpperCase()}${part.substring(1)}')
      .join(' ');
}

String _formatActionLabel(String raw) {
  switch (raw) {
    case DiscoverActionTypes.addToWatchlist:
      return 'Watchlist';
    case DiscoverActionTypes.markWatched:
      return 'Watched';
    case DiscoverActionTypes.hide:
      return 'Hide';
    default:
      return _formatLabel(raw);
  }
}
