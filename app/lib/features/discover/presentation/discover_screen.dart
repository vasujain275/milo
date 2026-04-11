import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../app/theme/colors.dart';
import '../controller/discover_controller.dart';
import '../data/discover_models.dart';
import 'widgets/discover_card_sheet.dart';
import 'widgets/discover_section_rail.dart';

class DiscoverScreen extends ConsumerWidget {
  const DiscoverScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final discoverState = ref.watch(discoverControllerProvider);
    final feedAsync = discoverState.feed;
    final controller = ref.read(discoverControllerProvider.notifier);
    final feed = feedAsync.valueOrNull;
    final isRefreshing = feedAsync.isLoading && feed != null;

    return Scaffold(
      backgroundColor: MiloColors.surface,
      body: SafeArea(
        child: RefreshIndicator(
          color: MiloColors.primary,
          onRefresh: controller.refresh,
          child: CustomScrollView(
            physics: const AlwaysScrollableScrollPhysics(),
            slivers: [
              const SliverToBoxAdapter(child: SizedBox(height: 24)),
              SliverToBoxAdapter(
                child: Padding(
                  padding: const EdgeInsets.symmetric(horizontal: 20),
                  child: feed != null
                      ? _Header(feed: feed, isRefreshing: isRefreshing)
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
                              subtitle:
                                  'Pull to refresh or try again to load your next discover feed.',
                              actionLabel: 'Refresh feed',
                              onPressed: controller.refresh,
                            ),
                          ),
                        ];
                      }

                      return [
                        for (final section in feed.sections)
                          SliverToBoxAdapter(
                            child: DiscoverSectionRail(
                              section: section,
                              onCardTap: (card) => _showCardSheet(
                                context,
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

  Future<void> _showCardSheet(
    BuildContext context,
    String feedId,
    String sectionId,
    DiscoverCard card,
  ) {
    return showModalBottomSheet<void>(
      context: context,
      isScrollControlled: true,
      backgroundColor: Colors.transparent,
      builder: (sheetContext) => DiscoverCardSheet(
        card: card,
        feedId: feedId,
        sectionId: sectionId,
        scaffoldContext: context,
      ),
    );
  }
}

class _StaticHeader extends StatelessWidget {
  const _StaticHeader();

  @override
  Widget build(BuildContext context) {
    return const Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Text(
          'Discover',
          style: TextStyle(
            fontFamily: 'Manrope',
            fontSize: 30,
            fontWeight: FontWeight.w700,
            letterSpacing: 1.5,
            color: MiloColors.onSurface,
          ),
        ),
        SizedBox(height: 8),
        Text(
          'A fresh set of curated picks for tonight.',
          style: TextStyle(
            fontFamily: 'Inter',
            color: MiloColors.onSurfaceVariant,
          ),
        ),
      ],
    );
  }
}

class _Header extends StatelessWidget {
  const _Header({required this.feed, required this.isRefreshing});

  final DiscoverFeed feed;
  final bool isRefreshing;

  @override
  Widget build(BuildContext context) {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        const Text(
          'Discover',
          style: TextStyle(
            fontFamily: 'Manrope',
            fontSize: 30,
            fontWeight: FontWeight.w700,
            letterSpacing: 1.5,
            color: MiloColors.onSurface,
          ),
        ),
        const SizedBox(height: 8),
        const Text(
          'A fresh set of curated picks for tonight.',
          style: TextStyle(
            fontFamily: 'Inter',
            color: MiloColors.onSurfaceVariant,
          ),
        ),
        if (feed.isStale) ...[
          const SizedBox(height: 14),
          Container(
            padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 8),
            decoration: BoxDecoration(
              color: MiloColors.primary.withValues(alpha: 0.14),
              borderRadius: BorderRadius.circular(999),
              border: Border.all(
                color: MiloColors.primary.withValues(alpha: 0.28),
              ),
            ),
            child: const Text(
              'Showing a stale feed while fresher picks are prepared.',
              style: TextStyle(
                fontFamily: 'Inter',
                fontSize: 12,
                fontWeight: FontWeight.w600,
                color: MiloColors.primary,
              ),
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
    return DecoratedBox(
      decoration: BoxDecoration(
        borderRadius: BorderRadius.circular(16),
        gradient: LinearGradient(
          colors: [MiloColors.primary, MiloColors.primaryContainer],
        ),
        boxShadow: [
          BoxShadow(
            color: MiloColors.primaryDim.withValues(alpha: 0.30),
            blurRadius: 20,
            spreadRadius: 1,
          ),
        ],
      ),
      child: Material(
        color: Colors.transparent,
        child: InkWell(
          onTap: onPressed,
          borderRadius: BorderRadius.circular(16),
          child: Padding(
            padding: const EdgeInsets.symmetric(vertical: 16, horizontal: 18),
            child: Center(
              child: Row(
                mainAxisSize: MainAxisSize.min,
                children: [
                  if (isRefreshing) ...[
                    const SizedBox(
                      width: 16,
                      height: 16,
                      child: CircularProgressIndicator(
                        strokeWidth: 2,
                        color: MiloColors.onSurface,
                      ),
                    ),
                    const SizedBox(width: 10),
                  ],
                  Text(
                    isRefreshing ? 'Refreshing…' : 'Refresh suggestions',
                    style: const TextStyle(
                      fontFamily: 'Inter',
                      fontWeight: FontWeight.w700,
                      color: MiloColors.onSurface,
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
}
