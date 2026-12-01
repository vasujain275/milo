import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../../../app/shell/milo_bottom_nav.dart';
import '../../../app/shell/milo_top_bar.dart';
import '../../catalog/data/catalog_repository.dart';
import '../../instance/controller/instance_controller.dart';
import '../data/discovery_repository.dart';
import 'discovery_card.dart';

class DiscoveryScreen extends ConsumerStatefulWidget {
  const DiscoveryScreen({super.key});

  @override
  ConsumerState<DiscoveryScreen> createState() => _DiscoveryScreenState();
}

class _DiscoveryScreenState extends ConsumerState<DiscoveryScreen> {
  bool _showRecommendations = false;

  @override
  Widget build(BuildContext context) {
    final session = ref.watch(
      instanceControllerProvider.select((state) => state.verifiedSession),
    );
    return Scaffold(
      extendBody: true,
      appBar: const MiloTopBar(),
      bottomNavigationBar: const MiloBottomNav(currentIndex: 0),
      body: SafeArea(
        child: Align(
          alignment: Alignment.topCenter,
          child: ConstrainedBox(
            constraints: const BoxConstraints(maxWidth: 720),
            child: Column(
              children: [
                Padding(
                  padding: const EdgeInsets.fromLTRB(16, 12, 16, 16),
                  child: Align(
                    alignment: Alignment.centerLeft,
                    child: Text(
                      'Discovery',
                      style: Theme.of(context).textTheme.headlineMedium,
                    ),
                  ),
                ),
                Padding(
                  padding: const EdgeInsets.symmetric(horizontal: 16),
                  child: Wrap(
                    spacing: 8,
                    children: [
                      ChoiceChip(
                        label: const Text('Trending'),
                        selected: !_showRecommendations,
                        onSelected: (_) =>
                            setState(() => _showRecommendations = false),
                      ),
                      ChoiceChip(
                        label: const Text('Recommendations'),
                        selected: _showRecommendations,
                        onSelected: (_) =>
                            setState(() => _showRecommendations = true),
                      ),
                    ],
                  ),
                ),
                if (session != null)
                  Expanded(
                    child: _showRecommendations
                        ? _feed(
                            recommendationsProvider(session),
                            'SIMKL recommendations',
                            'SIMKL recommendations are unavailable.',
                            (feed) => _RecommendationsList(feed: feed),
                          )
                        : _feed(
                            discoveryProvider(session),
                            'SIMKL discovery',
                            'SIMKL discovery is unavailable.',
                            (feed) => _DiscoveryList(feed: feed),
                          ),
                  ),
              ],
            ),
          ),
        ),
      ),
    );
  }

  Widget _feed<T>(
    AutoDisposeFutureProvider<T> provider,
    String name,
    String unavailable,
    Widget Function(T) display,
  ) => ref
      .watch(provider)
      .when(
        skipLoadingOnRefresh: false,
        loading: () => Center(
          child: CircularProgressIndicator(semanticsLabel: 'Loading $name'),
        ),
        error: (_, _) => ListView(
          padding: const EdgeInsets.all(16),
          children: [
            Semantics(liveRegion: true, child: Text(unavailable)),
            Align(
              alignment: Alignment.centerLeft,
              child: OutlinedButton(
                onPressed: () => ref.invalidate(provider),
                child: const Text('Try again'),
              ),
            ),
          ],
        ),
        data: display,
      );
}

class _DiscoveryList extends StatelessWidget {
  const _DiscoveryList({required this.feed});

  final DiscoveryFeed feed;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final sections = feed.sections.where((section) => section.items.isNotEmpty);
    final featured = sections.firstOrNull?.items.first;
    final railHeight = 268.0 + MediaQuery.textScalerOf(context).scale(36) - 36;
    return ListView(
      key: const ValueKey('trending-feed'),
      padding: const EdgeInsets.fromLTRB(16, 12, 16, 24),
      children: [
        Text('Trending on SIMKL', style: theme.textTheme.titleLarge),
        const Text('The same public charts for everyone.'),
        const SizedBox(height: 8),
        Text('Source updated ${_formatUpdatedAt(context, feed.updatedAt)}'),
        if (feed.stale)
          Semantics(
            liveRegion: true,
            child: const Text('Showing the last available SIMKL charts.'),
          ),
        if (sections.isEmpty)
          const Padding(
            padding: EdgeInsets.only(top: 16),
            child: Text('There are no titles in the SIMKL charts yet.'),
          ),
        for (final section in sections) ...[
          Padding(
            padding: const EdgeInsets.only(top: 20, bottom: 4),
            child: Semantics(
              header: true,
              child: Text(switch (section.type) {
                CatalogMedia.movie => 'Movies',
                CatalogMedia.show => 'TV shows',
                CatalogMedia.anime => 'Anime',
              }, style: theme.textTheme.titleMedium),
            ),
          ),
          if (identical(section.items.first, featured)) ...[
            const SizedBox(height: 8),
            DiscoveryCard(item: featured!, hero: true),
          ],
          if (section.items.any((entry) => !identical(entry, featured)))
            SizedBox(
              height: railHeight,
              child: ListView(
                scrollDirection: Axis.horizontal,
                children: [
                  for (final item in section.items)
                    if (!identical(item, featured))
                      Padding(
                        padding: const EdgeInsets.only(right: 12),
                        child: SizedBox(
                          width: 138,
                          child: DiscoveryCard(item: item, posterTile: true),
                        ),
                      ),
                ],
              ),
            ),
        ],
      ],
    );
  }
}

class _RecommendationsList extends StatelessWidget {
  const _RecommendationsList({required this.feed});

  final Recommendations feed;

  @override
  Widget build(BuildContext context) {
    final libraryUpdatedAt = feed.libraryUpdatedAt;
    return ListView(
      padding: const EdgeInsets.fromLTRB(16, 12, 16, 24),
      children: [
        Text(
          'Recommendations from SIMKL charts',
          style: Theme.of(context).textTheme.titleLarge,
        ),
        if (feed.coldStart)
          const Text(
            'There is not enough viewing history for personalized suggestions. '
            'These suggestions come from the public SIMKL charts.',
          ),
        Text('Source updated ${_formatUpdatedAt(context, feed.updatedAt)}'),
        if (libraryUpdatedAt != null)
          Text('Library synced ${_formatUpdatedAt(context, libraryUpdatedAt)}'),
        if (feed.stale || feed.libraryStale)
          Semantics(
            liveRegion: true,
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                if (feed.stale)
                  const Text('Using the last available SIMKL charts.'),
                if (feed.libraryStale)
                  Text(
                    libraryUpdatedAt == null
                        ? 'Your SIMKL library has not been synced yet.'
                        : 'Using your last synced SIMKL library.',
                  ),
              ],
            ),
          ),
        const SizedBox(height: 16),
        if (feed.items.isEmpty)
          const Text('There are no recommendations to show right now.'),
        for (final entry in feed.items)
          DiscoveryCard(item: entry.item, reason: entry.reason),
      ],
    );
  }
}

String _formatUpdatedAt(BuildContext context, DateTime date) {
  final localizations = MaterialLocalizations.of(context);
  final day = localizations.formatFullDate(date);
  final time = localizations.formatTimeOfDay(
    TimeOfDay.fromDateTime(date),
    alwaysUse24HourFormat: MediaQuery.alwaysUse24HourFormatOf(context),
  );
  return '$day, $time UTC';
}
