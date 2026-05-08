import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';

import '../../../app/theme/colors.dart';
import '../../chat/controller/chat_controller.dart';
import '../controller/discover_controller.dart';
import '../data/discover_models.dart';
import '../../titles/data/title_detail_models.dart';
import '../../titles/presentation/title_motion.dart';
import 'widgets/discover_section_rail.dart';
import '../../titles/presentation/title_popup_dialog.dart';
import '../../chat/models/chat_models.dart';
import '../../../app/shell/connection_indicator.dart';

class DiscoverScreen extends ConsumerWidget {
  const DiscoverScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final connectionState = ref.watch(connectionStatusProvider);
    final discoverState = ref.watch(discoverControllerProvider);
    final feedAsync = discoverState.feed;
    final controller = ref.read(discoverControllerProvider.notifier);
    final feed = feedAsync.valueOrNull;
    final isStale = feed != null && feed.isStale == true;
    final isOffline =
        connectionState == ConnectionStatus.disconnected ||
        connectionState == ConnectionStatus.error;
    final showOfflineBanner = feed != null && (isStale || isOffline);
    final isRefreshing = feedAsync.isLoading && feed != null;
    final featuredCard = _featuredCard(feed);
    final railSections = _railSections(feed);
    final openCardSheet = featuredCard == null
        ? null
        : () => _showCardSheet(
            context,
            ref,
            feed!.feedId,
            feed.sections.first.sectionId,
            featuredCard,
          );

    return Scaffold(
      backgroundColor: MiloColors.surface,
      body: SafeArea(
        child: RefreshIndicator(
          color: MiloColors.primary,
          onRefresh: controller.refresh,
          child: CustomScrollView(
            physics: const AlwaysScrollableScrollPhysics(),
            slivers: [
              if (showOfflineBanner)
                const SliverToBoxAdapter(
                  child: Padding(
                    padding: EdgeInsets.only(bottom: 8.0),
                    child: _StaleDataBanner(
                      message:
                          'Viewing cached feed. Connect to internet to update.',
                    ),
                  ),
                ),
              const SliverToBoxAdapter(child: SizedBox(height: 24)),
              SliverToBoxAdapter(
                child: Padding(
                  padding: const EdgeInsets.symmetric(horizontal: 20),
                  child: feed != null
                      ? _Header(
                          feed: feed,
                          featuredCard: featuredCard,
                          onFeaturedTap: openCardSheet,
                          isRefreshing: isRefreshing,
                        )
                      : const _StaticHeader(),
                ),
              ),
              const SliverToBoxAdapter(child: SizedBox(height: 20)),
              ...(feed != null
                  ? () {
                      if (feed.sections.isEmpty) {
                        return [
                          SliverFillRemaining(
                            hasScrollBody: false,
                            child: _StateView(
                              title: 'No picks yet',
                              subtitle: 'Pull to refresh.',
                              actionLabel: 'Refresh feed',
                              onPressed: controller.refresh,
                            ),
                          ),
                        ];
                      }

                      return [
                        for (final section in railSections)
                          SliverToBoxAdapter(
                            child: DiscoverSectionRail(
                              section: section,
                              onCardTap: (card) => _showCardSheet(
                                context,
                                ref,
                                feed.feedId,
                                section.sectionId,
                                card,
                              ),
                            ),
                          ),
                        SliverToBoxAdapter(
                          child: Padding(
                            padding: const EdgeInsets.fromLTRB(20, 0, 20, 32),
                            child: _RefreshButton(
                              onPressed: isRefreshing
                                  ? null
                                  : controller.refresh,
                              isRefreshing: isRefreshing,
                            ),
                          ),
                        ),
                      ];
                    }()
                  : feedAsync.when(
                      data: (_) => const [],
                      loading: () => const [
                        SliverFillRemaining(
                          hasScrollBody: false,
                          child: Center(
                            child: CircularProgressIndicator(
                              color: MiloColors.primary,
                            ),
                          ),
                        ),
                      ],
                      error: (error, _) => [
                        SliverFillRemaining(
                          hasScrollBody: false,
                          child: _StateView(
                            title: 'Couldn\'t load discover',
                            subtitle: error.toString(),
                            actionLabel: 'Retry',
                            onPressed: controller.retry,
                          ),
                        ),
                      ],
                    )),
            ],
          ),
        ),
      ),
    );
  }

  DiscoverCard? _featuredCard(DiscoverFeed? feed) {
    if (feed == null || feed.sections.isEmpty) return null;
    final firstSection = feed.sections.first;
    if (firstSection.cards.isEmpty) return null;
    return firstSection.cards.first;
  }

  List<DiscoverSection> _railSections(DiscoverFeed? feed) {
    if (feed == null || feed.sections.isEmpty) return const [];
    final firstSection = feed.sections.first;
    final hasHeroCard = firstSection.cards.isNotEmpty;
    final firstRailSection = firstSection.cards.length > 1
        ? firstSection.copyWith(cards: firstSection.cards.skip(1).toList())
        : null;

    return [
      if (hasHeroCard &&
          firstRailSection != null &&
          firstRailSection.cards.isNotEmpty)
        firstRailSection,
      ...feed.sections.skip(1),
    ].where((section) => section.cards.isNotEmpty).toList();
  }

  Future<void> _showCardSheet(
    BuildContext context,
    WidgetRef ref,
    String feedId,
    String sectionId,
    DiscoverCard card,
  ) {
    return TitlePopupDialog.show(
      context: context,
      titleId: card.unifiedTitleId,
      fallbackTitle: card.canonicalName,
      fallbackTitleType: card.titleType,
      fallbackPosterUrl: card.posterUrl,
      fallbackYear: card.year,
      supportedActions: card.availableActions,
      feedId: feedId,
      sectionId: sectionId,
      discoverContext: card.recommendationContext == null
          ? null
          : TitleRecommendationContext(
              rationale: card.recommendationContext!.rationale,
              matchedSignals: card.recommendationContext!.matchedSignals,
              sectionNarration: card.recommendationContext!.sectionNarration,
            ),
      onAskMilo: () {
        final prompt = _askMiloPrompt(card);
        ref.read(chatComposerDraftProvider.notifier).state = AskMiloDraft(
          text: prompt,
          nonce: DateTime.now().microsecondsSinceEpoch,
          handoff: ChatHandoffContext(
            sourceSurface: 'discover',
            titleId: card.unifiedTitleId,
            titleName: card.canonicalName,
            mediaType: card.titleType,
            feedId: feedId,
            sectionId: sectionId,
            rationale: card.shortRationale,
            prompt: prompt,
          ),
        );
        Navigator.of(context, rootNavigator: true).pop();
        context.go('/home/chat');
      },
    );
  }

  String _askMiloPrompt(DiscoverCard card) {
    final year = card.year == null ? '' : ' (${card.year})';
    final type = card.titleType.isEmpty ? 'this title' : card.titleType;
    final rationale = card.shortRationale.trim().isEmpty
        ? 'its general vibe'
        : card.shortRationale.toLowerCase();
    return 'Milo, what should I know about ${card.canonicalName}$year, and is it a good pick for someone into $type with $rationale?';
  }
}

class _StaticHeader extends StatelessWidget {
  const _StaticHeader();

  @override
  Widget build(BuildContext context) {
    return const Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        _SearchStub(),
        SizedBox(height: 16),
        Text(
          'For Tonight',
          style: TextStyle(
            fontFamily: 'Manrope',
            fontSize: 30,
            fontWeight: FontWeight.w700,
            letterSpacing: 1.5,
            color: MiloColors.onSurface,
          ),
        ),
      ],
    );
  }
}

class _Header extends StatelessWidget {
  const _Header({
    required this.feed,
    required this.featuredCard,
    required this.onFeaturedTap,
    required this.isRefreshing,
  });

  final DiscoverFeed feed;
  final DiscoverCard? featuredCard;
  final VoidCallback? onFeaturedTap;
  final bool isRefreshing;

  @override
  Widget build(BuildContext context) {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        const _SearchStub(),
        const SizedBox(height: 16),
        if (featuredCard != null) ...[
          _DiscoverHeroCard(
            card: featuredCard!,
            section: feed.sections.isNotEmpty ? feed.sections.first : null,
            onTap: onFeaturedTap,
          ),
          const SizedBox(height: 18),
        ] else ...[
          const Text(
            'For Tonight',
            style: TextStyle(
              fontFamily: 'Manrope',
              fontSize: 30,
              fontWeight: FontWeight.w700,
              letterSpacing: 1.5,
              color: MiloColors.onSurface,
            ),
          ),
        ],
        if (isRefreshing) ...[
          const SizedBox(height: 16),
          ClipRRect(
            borderRadius: BorderRadius.circular(999),
            child: const LinearProgressIndicator(
              minHeight: 3,
              color: MiloColors.primary,
              backgroundColor: MiloColors.surfaceContainerHigh,
            ),
          ),
        ],
      ],
    );
  }
}

String _formatLabel(String raw) {
  return raw
      .split('_')
      .where((part) => part.isNotEmpty)
      .map((part) => '${part[0].toUpperCase()}${part.substring(1)}')
      .join(' ');
}

class _SearchStub extends StatelessWidget {
  const _SearchStub();

  @override
  Widget build(BuildContext context) {
    return IgnorePointer(
      child: Semantics(
        readOnly: true,
        label: 'Search titles, genres, moods, or directors',
        child: Container(
          height: 52,
          padding: const EdgeInsets.symmetric(horizontal: 16),
          decoration: BoxDecoration(
            color: MiloColors.surfaceContainerLowest,
            borderRadius: BorderRadius.circular(999),
            border: Border.all(
              color: MiloColors.outlineVariant.withValues(alpha: 0.15),
            ),
          ),
          child: Row(
            children: [
              Icon(
                Icons.search_rounded,
                size: 20,
                color: MiloColors.onSurfaceVariant.withValues(alpha: 0.5),
              ),
              const SizedBox(width: 12),
              const Expanded(
                child: Text(
                  'Find a feeling...',
                  style: TextStyle(
                    fontFamily: 'Inter',
                    fontSize: 14,
                    color: MiloColors.onSurfaceVariant,
                  ),
                ),
              ),
              const SizedBox(width: 12),
              Text(
                String.fromCharCode(Icons.auto_awesome.codePoint),
                style: TextStyle(
                  fontFamily: Icons.auto_awesome.fontFamily,
                  package: Icons.auto_awesome.fontPackage,
                  fontSize: 16,
                  color: MiloColors.primary.withValues(alpha: 0.6),
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }
}

class _DiscoverHeroCard extends StatelessWidget {
  const _DiscoverHeroCard({
    required this.card,
    required this.section,
    required this.onTap,
  });

  final DiscoverCard card;
  final DiscoverSection? section;
  final VoidCallback? onTap;

  @override
  Widget build(BuildContext context) {
    return Material(
      color: Colors.transparent,
      child: InkWell(
        onTap: onTap,
        borderRadius: BorderRadius.circular(28),
        child: Container(
          decoration: BoxDecoration(
            color: MiloColors.surfaceContainerLow,
            borderRadius: BorderRadius.circular(28),
          ),
          child: Stack(
            children: [
              Positioned.fill(
                child: ClipRRect(
                  borderRadius: BorderRadius.circular(28),
                  child: Stack(
                    fit: StackFit.expand,
                    children: [
                      if (card.posterUrl != null && card.posterUrl!.isNotEmpty)
                        Image.network(
                          card.posterUrl!,
                          fit: BoxFit.cover,
                          alignment: Alignment.topCenter,
                          errorBuilder: (_, _, _) =>
                              const _HeroBackdropFallback(),
                        )
                      else
                        const _HeroBackdropFallback(),
                      const DecoratedBox(
                        decoration: BoxDecoration(
                          gradient: LinearGradient(
                            begin: Alignment.centerLeft,
                            end: Alignment.centerRight,
                            colors: [
                              Color(0xD90E0E0E),
                              Color(0x8A0E0E0E),
                              Color(0x330E0E0E),
                            ],
                          ),
                        ),
                      ),
                      const DecoratedBox(
                        decoration: BoxDecoration(
                          gradient: LinearGradient(
                            begin: Alignment.bottomCenter,
                            end: Alignment.topCenter,
                            colors: [Color(0xCC0E0E0E), Color(0x110E0E0E)],
                            stops: [0.0, 0.78],
                          ),
                        ),
                      ),
                    ],
                  ),
                ),
              ),
              Padding(
                padding: const EdgeInsets.fromLTRB(18, 18, 18, 18),
                child: Row(
                  crossAxisAlignment: CrossAxisAlignment.end,
                  children: [
                    Expanded(
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        mainAxisAlignment: MainAxisAlignment.end,
                        children: [
                          if (section != null) ...[
                            Text(
                              section!.title,
                              style: const TextStyle(
                                fontFamily: 'Inter',
                                fontSize: 12,
                                height: 1.35,
                                fontWeight: FontWeight.w600,
                                color: MiloColors.onSurfaceVariant,
                              ),
                            ),
                            const SizedBox(height: 10),
                          ],
                          Text(
                            card.canonicalName,
                            maxLines: 3,
                            overflow: TextOverflow.ellipsis,
                            style: const TextStyle(
                              fontFamily: 'Manrope',
                              fontSize: 28,
                              fontWeight: FontWeight.w700,
                              letterSpacing: 1.0,
                              color: MiloColors.onSurface,
                            ),
                          ),
                          if (card.shortRationale.isNotEmpty) ...[
                            const SizedBox(height: 10),
                            Text(
                              card.shortRationale,
                              maxLines: 3,
                              overflow: TextOverflow.ellipsis,
                              style: const TextStyle(
                                fontFamily: 'Inter',
                                height: 1.45,
                                color: MiloColors.onSurfaceVariant,
                              ),
                            ),
                          ],
                          const SizedBox(height: 14),
                          Wrap(
                            spacing: 8,
                            runSpacing: 8,
                            children: [
                              if (card.year != null)
                                _HeroPill(label: card.year.toString()),
                              if (card.titleType.isNotEmpty)
                                _HeroPill(label: _formatLabel(card.titleType)),
                            ],
                          ),
                        ],
                      ),
                    ),
                    const SizedBox(width: 18),
                    SizedBox(
                      width: 112,
                      child: AspectRatio(
                        aspectRatio: 2 / 3,
                        child: Hero(
                          tag: titlePosterHeroTag(card.unifiedTitleId),
                          createRectTween: createTitleHeroRectTween,
                          flightShuttleBuilder: titlePosterFlightShuttleBuilder,
                          child: ClipRRect(
                            borderRadius: BorderRadius.circular(18),
                            child:
                                card.posterUrl == null ||
                                    card.posterUrl!.isEmpty
                                ? const _HeroPosterFallback()
                                : Image.network(
                                    card.posterUrl!,
                                    fit: BoxFit.cover,
                                    errorBuilder: (_, _, _) =>
                                        const _HeroPosterFallback(),
                                  ),
                          ),
                        ),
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
}

class _HeroBackdropFallback extends StatelessWidget {
  const _HeroBackdropFallback();

  @override
  Widget build(BuildContext context) {
    return const DecoratedBox(
      decoration: BoxDecoration(
        gradient: LinearGradient(
          begin: Alignment.topLeft,
          end: Alignment.bottomRight,
          colors: [
            MiloColors.surfaceContainerHigh,
            MiloColors.surfaceContainerLow,
            MiloColors.surface,
          ],
        ),
      ),
    );
  }
}

class _HeroPosterFallback extends StatelessWidget {
  const _HeroPosterFallback();

  @override
  Widget build(BuildContext context) {
    return Container(
      color: MiloColors.surfaceContainerHighest,
      alignment: Alignment.center,
      child: const Icon(
        Icons.movie_outlined,
        color: MiloColors.onSurfaceVariant,
        size: 34,
      ),
    );
  }
}

class _HeroPill extends StatelessWidget {
  const _HeroPill({required this.label});

  final String label;

  @override
  Widget build(BuildContext context) {
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 7),
      decoration: BoxDecoration(
        color: MiloColors.surfaceContainerHigh.withValues(alpha: 0.8),
        borderRadius: BorderRadius.circular(999),
      ),
      child: Text(
        label,
        style: const TextStyle(
          fontFamily: 'Inter',
          fontSize: 11,
          fontWeight: FontWeight.w600,
          color: MiloColors.onSurface,
        ),
      ),
    );
  }
}

class _StateView extends StatelessWidget {
  const _StateView({
    required this.title,
    required this.subtitle,
    this.actionLabel,
    this.onPressed,
  });

  final String title;
  final String subtitle;
  final String? actionLabel;
  final Future<void> Function()? onPressed;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.symmetric(horizontal: 24),
      child: Center(
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            Text(
              title,
              textAlign: TextAlign.center,
              style: const TextStyle(
                fontFamily: 'Manrope',
                fontSize: 24,
                fontWeight: FontWeight.w700,
                letterSpacing: 1.2,
                color: MiloColors.onSurface,
              ),
            ),
            const SizedBox(height: 10),
            Text(
              subtitle,
              textAlign: TextAlign.center,
              style: const TextStyle(
                fontFamily: 'Inter',
                height: 1.45,
                color: MiloColors.onSurfaceVariant,
              ),
            ),
            if (actionLabel != null && onPressed != null) ...[
              const SizedBox(height: 18),
              OutlinedButton(
                onPressed: onPressed,
                style: OutlinedButton.styleFrom(
                  foregroundColor: MiloColors.onSurface,
                  side: BorderSide(
                    color: MiloColors.outlineVariant.withValues(alpha: 0.15),
                  ),
                  padding: const EdgeInsets.symmetric(
                    horizontal: 18,
                    vertical: 14,
                  ),
                ),
                child: Text(actionLabel!),
              ),
            ],
          ],
        ),
      ),
    );
  }
}

class _RefreshButton extends StatelessWidget {
  const _RefreshButton({required this.onPressed, required this.isRefreshing});

  final Future<void> Function()? onPressed;
  final bool isRefreshing;

  @override
  Widget build(BuildContext context) {
    return Align(
      alignment: Alignment.centerLeft,
      child: TextButton.icon(
        onPressed: onPressed,
        style:
            TextButton.styleFrom(
              foregroundColor: MiloColors.onSurface,
              backgroundColor: MiloColors.surfaceContainerLow.withValues(
                alpha: 0.65,
              ),
              padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 14),
              shape: RoundedRectangleBorder(
                borderRadius: BorderRadius.circular(16),
              ),
            ).copyWith(
              overlayColor: WidgetStatePropertyAll(
                MiloColors.primary.withValues(alpha: 0.08),
              ),
            ),
        icon: isRefreshing
            ? const SizedBox(
                width: 14,
                height: 14,
                child: CircularProgressIndicator(
                  strokeWidth: 2,
                  color: MiloColors.onSurface,
                ),
              )
            : const Icon(Icons.refresh_rounded, size: 18),
        label: Text(isRefreshing ? 'Refreshing…' : 'Refresh suggestions'),
      ),
    );
  }
}

class _StaleDataBanner extends StatelessWidget {
  const _StaleDataBanner({required this.message});

  final String message;

  @override
  Widget build(BuildContext context) {
    return Container(
      width: double.infinity,
      color: MiloColors.surfaceContainerHighest,
      padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 8),
      child: Row(
        mainAxisAlignment: MainAxisAlignment.center,
        children: [
          const Icon(
            Icons.offline_bolt_rounded,
            size: 16,
            color: MiloColors.onSurfaceVariant,
          ),
          const SizedBox(width: 8),
          Flexible(
            child: Text(
              message,
              style: const TextStyle(
                fontFamily: 'Inter',
                fontSize: 12,
                color: MiloColors.onSurfaceVariant,
              ),
            ),
          ),
        ],
      ),
    );
  }
}
