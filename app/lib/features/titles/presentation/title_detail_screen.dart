import 'dart:ui';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';

import '../../../app/theme/colors.dart';
import '../../../app/shell/connection_indicator.dart';
import '../../discover/controller/discover_controller.dart';
import '../../discover/data/discover_models.dart';
import '../data/title_detail_models.dart';
import '../data/title_detail_providers.dart';
import 'title_motion.dart';
import 'title_popup_dialog.dart';
import '../../../core/utils/string_utils.dart';
import '../../chat/controller/chat_controller.dart';
import '../../chat/models/chat_models.dart';

class TitleDetailScreen extends ConsumerStatefulWidget {
  const TitleDetailScreen({
    super.key,
    required this.titleId,
    required this.fallbackTitle,
    required this.fallbackTitleType,
    required this.supportedActions,
    required this.feedId,
    required this.sectionId,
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
  final TitleRecommendationContext? discoverContext;
  final VoidCallback? onAskMilo;

  @override
  ConsumerState<TitleDetailScreen> createState() => _TitleDetailScreenState();
}

class _TitleDetailScreenState extends ConsumerState<TitleDetailScreen> {
  bool _showFullSynopsis = false;
  bool _isPopping = false;

  bool _handleScrollNotification(ScrollNotification notification) {
    if (_isPopping) return false;

    if (notification is ScrollUpdateNotification) {
      if (notification.metrics.axis == Axis.vertical &&
          notification.metrics.pixels < -60) {
        _isPopping = true;
        Navigator.of(context).pop();
        return false;
      }
    }
    return false;
  }

  @override
  Widget build(BuildContext context) {
    final detailAsync = ref.watch(titleDetailProvider(widget.titleId));
    final detail = detailAsync.valueOrNull;

    final title = detail?.title ?? widget.fallbackTitle;
    final titleType = detail?.titleType ?? widget.fallbackTitleType;
    final posterUrl = detail?.posterUrl ?? widget.fallbackPosterUrl;
    final String? backdropUrl = null;
    final year = detail?.year ?? widget.fallbackYear;
    final synopsis = (detail?.synopsis ?? '').cleanHtml();
    final genres = (detail?.genres ?? const [])
        .map((e) => e.cleanHtml())
        .toList();
    final themes = (detail?.themes ?? const [])
        .map((e) => e.cleanHtml())
        .toList();
    final metadataLabels =
        (detail?.displayMetadata ?? _fallbackMetadata(titleType, year))
            .map((e) => e.cleanHtml())
            .toList();
    final relatedTitles = detail?.relatedTitles ?? const [];
    final recommendationContext =
        detail?.recommendationContext ?? widget.discoverContext;

    final connectionState = ref.watch(connectionStatusProvider);
    final isOffline =
        connectionState == ConnectionStatus.disconnected ||
        connectionState == ConnectionStatus.error;

    return Scaffold(
      backgroundColor: MiloColors.surface,
      body: NotificationListener<ScrollNotification>(
        onNotification: _handleScrollNotification,
        child: CustomScrollView(
          physics: const BouncingScrollPhysics(
            parent: AlwaysScrollableScrollPhysics(),
          ),
          slivers: [
            SliverAppBar(
              expandedHeight: 400,
              pinned: true,
              backgroundColor: MiloColors.surface,
              leading: Padding(
                padding: const EdgeInsets.all(8.0),
                child: ClipRRect(
                  borderRadius: BorderRadius.circular(999),
                  child: BackdropFilter(
                    filter: ImageFilter.blur(sigmaX: 10, sigmaY: 10),
                    child: Container(
                      color: Colors.black.withValues(alpha: 0.3),
                      child: IconButton(
                        icon: const Icon(
                          Icons.arrow_downward_rounded,
                          color: Colors.white,
                        ),
                        onPressed: () => Navigator.of(context).pop(),
                      ),
                    ),
                  ),
                ),
              ),
              flexibleSpace: FlexibleSpaceBar(
                background: Hero(
                  tag: titleBackdropHeroTag(widget.titleId),
                  createRectTween: createTitleHeroRectTween,
                  child: _HeroBackdrop(
                    backdropUrl: backdropUrl,
                    posterUrl: posterUrl,
                    title: title,
                  ),
                ),
              ),
            ),
            SliverToBoxAdapter(
              child: Padding(
                padding: const EdgeInsets.fromLTRB(20, 24, 20, 0),
                child: Row(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Hero(
                      tag: titlePosterHeroTag(widget.titleId),
                      createRectTween: createTitleHeroRectTween,
                      flightShuttleBuilder: titlePosterFlightShuttleBuilder,
                      child: _DetailPosterArt(
                        posterUrl: posterUrl,
                        title: title,
                      ),
                    ),
                    const SizedBox(width: 16),
                    Expanded(
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.stretch,
                        children: [
                          if (isOffline)
                            Container(
                              margin: const EdgeInsets.only(bottom: 12),
                              padding: const EdgeInsets.symmetric(
                                horizontal: 10,
                                vertical: 6,
                              ),
                              decoration: BoxDecoration(
                                color: MiloColors.surfaceContainerHigh,
                                borderRadius: BorderRadius.circular(8),
                              ),
                              child: const Row(
                                mainAxisSize: MainAxisSize.min,
                                children: [
                                  Icon(
                                    Icons.cloud_off,
                                    size: 14,
                                    color: MiloColors.onSurfaceVariant,
                                  ),
                                  SizedBox(width: 6),
                                  Expanded(
                                    child: Text(
                                      'Offline',
                                      style: TextStyle(
                                        fontFamily: 'Inter',
                                        fontSize: 12,
                                        fontWeight: FontWeight.w600,
                                        color: MiloColors.onSurfaceVariant,
                                      ),
                                    ),
                                  ),
                                ],
                              ),
                            ),
                          _ActionArea(
                            titleId: widget.titleId,
                            feedId: widget.feedId,
                            sectionId: widget.sectionId,
                            supportedActions: widget.supportedActions,
                            onAskMilo: widget.onAskMilo,
                          ),
                        ],
                      ),
                    ),
                  ],
                ),
              ),
            ),
            SliverToBoxAdapter(
              child: Padding(
                padding: const EdgeInsets.fromLTRB(20, 24, 20, 0),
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
                    recommendationContext.sectionNarration.isNotEmpty))
              SliverToBoxAdapter(
                child: Padding(
                  padding: const EdgeInsets.fromLTRB(20, 24, 20, 0),
                  child: _WhyThisFitsCard(context: recommendationContext),
                ),
              ),
            if (genres.isNotEmpty || themes.isNotEmpty)
              SliverToBoxAdapter(
                child: Padding(
                  padding: const EdgeInsets.fromLTRB(20, 24, 20, 0),
                  child: _TagSections(genres: genres, themes: themes),
                ),
              ),
            if (relatedTitles.isNotEmpty)
              SliverToBoxAdapter(
                child: Padding(
                  padding: const EdgeInsets.fromLTRB(20, 32, 20, 0),
                  child: _RelatedTitlesRail(
                    relatedTitles: relatedTitles,
                    feedId: widget.feedId,
                    sectionId: widget.sectionId,
                    onAskMilo: widget.onAskMilo,
                  ),
                ),
              ),
            const SliverToBoxAdapter(child: SizedBox(height: 64)),
          ],
        ),
      ),
    );
  }

  List<String> _fallbackMetadata(String titleType, int? year) {
    return <String>[
      if (year != null) year.toString(),
      if (titleType.isNotEmpty) _formatLabel(titleType),
    ];
  }
}

class _DetailPosterArt extends StatelessWidget {
  const _DetailPosterArt({required this.posterUrl, required this.title});

  final String? posterUrl;
  final String title;

  @override
  Widget build(BuildContext context) {
    return SizedBox(
      width: 100,
      child: AspectRatio(
        aspectRatio: 2 / 3,
        child: DecoratedBox(
          decoration: BoxDecoration(
            borderRadius: BorderRadius.circular(14),
            boxShadow: [
              BoxShadow(
                color: Colors.black.withValues(alpha: 0.3),
                blurRadius: 15,
                spreadRadius: 1,
              ),
            ],
          ),
          child: ClipRRect(
            borderRadius: BorderRadius.circular(14),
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

class _HeroBackdrop extends StatelessWidget {
  const _HeroBackdrop({
    required this.backdropUrl,
    required this.posterUrl,
    required this.title,
  });

  final String? backdropUrl;
  final String? posterUrl;
  final String title;

  @override
  Widget build(BuildContext context) {
    final heroImage = backdropUrl != null && backdropUrl!.isNotEmpty
        ? backdropUrl!
        : (posterUrl != null && posterUrl!.isNotEmpty ? posterUrl! : null);

    return Stack(
      fit: StackFit.expand,
      children: [
        if (heroImage != null)
          Image.network(
            heroImage,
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
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Text(
          title,
          style: const TextStyle(
            fontFamily: 'Manrope',
            fontSize: 32,
            fontWeight: FontWeight.w700,
            letterSpacing: 1.0,
            color: MiloColors.onSurface,
          ),
        ),
        const SizedBox(height: 10),
        Text(
          _metadataText(titleType, year, metadataLabels),
          style: const TextStyle(
            fontFamily: 'Inter',
            fontSize: 14,
            fontWeight: FontWeight.w500,
            color: MiloColors.onSurfaceVariant,
          ),
        ),
        if (synopsis.isNotEmpty) ...[
          const SizedBox(height: 20),
          Text(
            synopsis,
            maxLines: showFullSynopsis ? null : 4,
            overflow: showFullSynopsis
                ? TextOverflow.visible
                : TextOverflow.ellipsis,
            style: const TextStyle(
              fontFamily: 'Inter',
              height: 1.5,
              fontSize: 15,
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
              child: Text(
                showFullSynopsis ? 'Show less' : 'Read more',
                style: const TextStyle(fontWeight: FontWeight.w600),
              ),
            ),
          ],
        ],
      ],
    );
  }
}

class _WhyThisFitsCard extends StatelessWidget {
  const _WhyThisFitsCard({required this.context});

  final TitleRecommendationContext context;

  @override
  Widget build(BuildContext context) {
    return Container(
      padding: const EdgeInsets.all(18),
      decoration: BoxDecoration(
        color: MiloColors.surfaceContainerLow.withValues(alpha: 0.8),
        borderRadius: BorderRadius.circular(20),
        border: Border.all(
          color: MiloColors.outlineVariant.withValues(alpha: 0.1),
        ),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              Icon(
                Icons.auto_awesome_rounded,
                size: 16,
                color: MiloColors.primary.withValues(alpha: 0.8),
              ),
              const SizedBox(width: 8),
              const Text(
                'Why this fits',
                style: TextStyle(
                  fontFamily: 'Inter',
                  fontSize: 13,
                  fontWeight: FontWeight.w700,
                  color: MiloColors.primary,
                ),
              ),
            ],
          ),
          if (this.context.rationale.isNotEmpty) ...[
            const SizedBox(height: 12),
            Text(
              this.context.rationale.cleanHtml(),
              style: const TextStyle(
                fontFamily: 'Inter',
                height: 1.5,
                fontSize: 14,
                color: MiloColors.onSurface,
              ),
            ),
          ],
          if (this.context.matchedSignals.isNotEmpty) ...[
            const SizedBox(height: 16),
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
              fontSize: 14,
              fontWeight: FontWeight.w700,
              color: MiloColors.onSurfaceVariant,
            ),
          ),
          const SizedBox(height: 12),
          Wrap(
            spacing: 8,
            runSpacing: 8,
            children: [for (final genre in genres) _SignalChip(label: genre)],
          ),
        ],
        if (themes.isNotEmpty) ...[
          const SizedBox(height: 24),
          const Text(
            'Themes',
            style: TextStyle(
              fontFamily: 'Inter',
              fontSize: 14,
              fontWeight: FontWeight.w700,
              color: MiloColors.onSurfaceVariant,
            ),
          ),
          const SizedBox(height: 12),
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

class _RelatedTitlesRail extends ConsumerWidget {
  const _RelatedTitlesRail({
    required this.relatedTitles,
    required this.feedId,
    required this.sectionId,
    this.onAskMilo,
  });

  final List<TitleRelatedTitle> relatedTitles;
  final String feedId;
  final String sectionId;
  final VoidCallback? onAskMilo;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        const Text(
          'Related titles',
          style: TextStyle(
            fontFamily: 'Inter',
            fontSize: 16,
            fontWeight: FontWeight.w700,
            color: MiloColors.onSurfaceVariant,
          ),
        ),
        const SizedBox(height: 16),
        SizedBox(
          height: 214,
          child: ListView.separated(
            scrollDirection: Axis.horizontal,
            itemCount: relatedTitles.length,
            separatorBuilder: (_, _) => const SizedBox(width: 14),
            itemBuilder: (context, index) {
              final related = relatedTitles[index];
              return _RelatedTitleCard(
                related: related,
                onTap: () {
                  TitlePopupDialog.show(
                    context: context,
                    titleId: related.titleId,
                    fallbackTitle: related.title,
                    fallbackTitleType: related.titleType,
                    fallbackPosterUrl: related.posterUrl,
                    fallbackYear: related.year,
                    supportedActions: const [],
                    feedId: feedId,
                    sectionId: sectionId,
                    onAskMilo: () {
                      final prompt =
                          'Milo, what do you think about ${related.title}?';
                      ref
                          .read(chatComposerDraftProvider.notifier)
                          .state = AskMiloDraft(
                        text: prompt,
                        nonce: DateTime.now().microsecondsSinceEpoch,
                        handoff: ChatHandoffContext(
                          sourceSurface: 'title',
                          titleId: related.titleId,
                          titleName: related.title,
                          mediaType: related.titleType,
                          context: 'Related title from title detail surface',
                          prompt: prompt,
                        ),
                      );
                      Navigator.of(context).popUntil((route) => route.isFirst);
                      context.go('/home/chat');
                    },
                  );
                },
              );
            },
          ),
        ),
      ],
    );
  }
}

class _RelatedTitleCard extends StatelessWidget {
  const _RelatedTitleCard({required this.related, required this.onTap});

  final TitleRelatedTitle related;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    return SizedBox(
      width: 150,
      child: Material(
        color: Colors.transparent,
        child: InkWell(
          onTap: onTap,
          borderRadius: BorderRadius.circular(18),
          child: Container(
            decoration: BoxDecoration(
              color: MiloColors.surfaceContainerLow.withValues(alpha: 0.9),
              borderRadius: BorderRadius.circular(18),
            ),
            child: ClipRRect(
              borderRadius: BorderRadius.circular(18),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Expanded(
                    child:
                        related.posterUrl == null || related.posterUrl!.isEmpty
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
                            errorBuilder: (context, error, stackTrace) =>
                                Container(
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
                      ],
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

  String _metadata(TitleRelatedTitle related) {
    final values = <String>[
      if (related.year != null) related.year.toString(),
      if (related.titleType.isNotEmpty) _formatLabel(related.titleType),
    ];
    return values.join(' • ');
  }
}

class _ActionArea extends ConsumerStatefulWidget {
  const _ActionArea({
    required this.titleId,
    required this.feedId,
    required this.sectionId,
    required this.supportedActions,
    required this.onAskMilo,
  });

  final String titleId;
  final String feedId;
  final String sectionId;
  final List<String> supportedActions;
  final VoidCallback? onAskMilo;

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
    final actionOrder = widget.supportedActions.isNotEmpty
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
              padding: const EdgeInsets.symmetric(vertical: 14),
              shape: RoundedRectangleBorder(
                borderRadius: BorderRadius.circular(14),
              ),
            ),
            icon: const Icon(Icons.auto_awesome_rounded, size: 16),
            label: const Text(
              'Ask Milo',
              style: TextStyle(
                fontFamily: 'Inter',
                fontSize: 14,
                fontWeight: FontWeight.w700,
                letterSpacing: 0.2,
              ),
            ),
          ),
        ),
        const SizedBox(height: 10),
        Wrap(
          spacing: 8,
          runSpacing: 8,
          children: [
            for (final action in actionOrder)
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
          ],
        ),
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
        padding: const EdgeInsets.symmetric(vertical: 14),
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

class _SignalChip extends StatelessWidget {
  const _SignalChip({required this.label});

  final String label;

  @override
  Widget build(BuildContext context) {
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 8),
      decoration: BoxDecoration(
        color: MiloColors.surfaceContainerHigh.withValues(alpha: 0.6),
        borderRadius: BorderRadius.circular(8),
      ),
      child: Text(
        label,
        style: const TextStyle(
          fontFamily: 'Inter',
          fontSize: 12,
          fontWeight: FontWeight.w500,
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
