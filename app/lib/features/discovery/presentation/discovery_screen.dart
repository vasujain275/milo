import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../../../app/shell/milo_bottom_nav.dart';
import '../../../app/shell/milo_top_bar.dart';
import '../../../app/theme/colors.dart';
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
                  padding: const EdgeInsets.fromLTRB(16, 4, 16, 8),
                  child: Wrap(
                    alignment: WrapAlignment.center,
                    spacing: 6,
                    children: [
                      _tab('Trending', false),
                      _tab('Recommendations', true),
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

  Widget _tab(String label, bool recommendations) {
    final selected = _showRecommendations == recommendations;
    return ChoiceChip(
      label: Text(label),
      selected: selected,
      showCheckmark: false,
      backgroundColor: Colors.transparent,
      selectedColor: MiloColors.onSurface,
      shape: const StadiumBorder(),
      side: selected
          ? BorderSide.none
          : const BorderSide(color: MiloColors.outline),
      labelStyle: TextStyle(
        fontFamily: 'Manrope',
        fontWeight: FontWeight.w700,
        color: selected ? MiloColors.surface : MiloColors.onSurfaceVariant,
      ),
      onSelected: (_) => setState(() => _showRecommendations = recommendations),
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
        if (feed.stale)
          const _FeedStatus('Showing the last available SIMKL charts.'),
        if (featured != null) DiscoveryCard(item: featured, hero: true),
        _FeedSource(
          label: 'SIMKL charts',
          details: [
            'Source updated ${_formatUpdatedAt(context, feed.updatedAt)}',
          ],
        ),
        if (sections.isEmpty)
          const Padding(
            padding: EdgeInsets.only(top: 16),
            child: Text('There are no titles in the SIMKL charts yet.'),
          ),
        for (final section in sections.where(
          (section) => section.items.any((item) => !identical(item, featured)),
        )) ...[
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
        _FeedSource(
          label: 'Based on SIMKL charts',
          details: [
            'Source updated ${_formatUpdatedAt(context, feed.updatedAt)}',
            if (libraryUpdatedAt != null)
              'Library synced ${_formatUpdatedAt(context, libraryUpdatedAt)}',
          ],
        ),
        if (feed.coldStart)
          const _FeedStatus(
            'SIMKL picks until you have enough viewing history.',
          ),
        if (feed.stale)
          const _FeedStatus('Using the last available SIMKL charts.'),
        if (feed.libraryStale)
          _FeedStatus(
            libraryUpdatedAt == null
                ? 'Your SIMKL library has not been synced yet.'
                : 'Using your last synced SIMKL library.',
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

class _FeedSource extends StatelessWidget {
  const _FeedSource({required this.label, required this.details});

  final String label;
  final List<String> details;

  @override
  Widget build(BuildContext context) => Align(
    child: TextButton(
      style: TextButton.styleFrom(foregroundColor: MiloColors.onSurfaceVariant),
      onPressed: () => showDialog<void>(
        context: context,
        builder: (context) => AlertDialog(
          scrollable: true,
          backgroundColor: MiloColors.surfaceContainer,
          title: const Text('Feed source', textAlign: TextAlign.center),
          content: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              for (final detail in details)
                Padding(
                  padding: const EdgeInsets.symmetric(vertical: 4),
                  child: Text(detail, textAlign: TextAlign.center),
                ),
            ],
          ),
          actionsAlignment: MainAxisAlignment.center,
          actions: [
            TextButton(
              onPressed: () => Navigator.of(context).pop(),
              child: const Text('Done'),
            ),
          ],
        ),
      ),
      child: Text(label, textAlign: TextAlign.center),
    ),
  );
}

class _FeedStatus extends StatelessWidget {
  const _FeedStatus(this.message);

  final String message;

  @override
  Widget build(BuildContext context) => Padding(
    padding: const EdgeInsets.symmetric(vertical: 6),
    child: Semantics(
      liveRegion: true,
      child: Text(
        message,
        textAlign: TextAlign.center,
        style: Theme.of(context).textTheme.bodySmall,
      ),
    ),
  );
}

String _formatUpdatedAt(BuildContext context, DateTime date) {
  final localizations = MaterialLocalizations.of(context);
  date = date.toUtc();
  final day = localizations.formatFullDate(date);
  final time = localizations.formatTimeOfDay(
    TimeOfDay.fromDateTime(date),
    alwaysUse24HourFormat: MediaQuery.alwaysUse24HourFormatOf(context),
  );
  return '$day, $time UTC';
}
