import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../../../app/shell/milo_bottom_nav.dart';
import '../../../app/shell/milo_top_bar.dart';
import '../../../app/theme/colors.dart';
import '../../catalog/data/catalog_repository.dart';
import '../../instance/controller/instance_controller.dart';
import '../data/discovery_repository.dart';
import 'discovery_card.dart';
import 'recommendation_feedback_controls.dart';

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
    final recommendationRequest = session != null && _showRecommendations
        ? recommendationsProvider(session)
        : null;
    final recommendations = recommendationRequest == null
        ? null
        : ref.watch(recommendationRequest).valueOrNull;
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
                  padding: const EdgeInsets.fromLTRB(16, 8, 16, 4),
                  child: ConstrainedBox(
                    constraints: const BoxConstraints(maxWidth: 360),
                    child: DecoratedBox(
                      decoration: BoxDecoration(
                        color: MiloColors.surfaceContainerLow,
                        borderRadius: BorderRadius.circular(18),
                        border: Border.all(color: MiloColors.outlineVariant),
                      ),
                      child: Padding(
                        padding: const EdgeInsets.all(4),
                        child: Row(
                          children: [
                            Expanded(child: _tab(context, 'Trending', false)),
                            Expanded(
                              child: _tab(context, 'Recommendations', true),
                            ),
                            if (recommendations case final feed?)
                              _FeedSource(
                                label: 'Based on SIMKL Trending',
                                tooltip: 'Recommendation sources',
                                details: [
                                  'Source updated ${_formatUpdatedAt(context, feed.updatedAt)}',
                                  if (feed.libraryUpdatedAt
                                      case final updatedAt?)
                                    'Library synced ${_formatUpdatedAt(context, updatedAt)}',
                                ],
                              ),
                          ],
                        ),
                      ),
                    ),
                  ),
                ),
                if (session != null)
                  Padding(
                    padding: const EdgeInsets.fromLTRB(16, 4, 16, 8),
                    child: Align(
                      alignment: Alignment.centerLeft,
                      child: FilledButton.tonalIcon(
                        key: const ValueKey('tonight-open'),
                        onPressed: () => context.push('/discover/tonight'),
                        icon: const Icon(Icons.auto_awesome_rounded),
                        label: const Text('Pick something for tonight'),
                      ),
                    ),
                  ),
                if (session != null)
                  Expanded(
                    child: recommendationRequest != null
                        ? _feed(
                            recommendationRequest,
                            'SIMKL recommendations',
                            'SIMKL recommendations are unavailable.',
                            (feed) => _RecommendationsList(
                              feed: feed,
                              session: session,
                            ),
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

  Widget _tab(BuildContext context, String label, bool recommendations) {
    final selected = _showRecommendations == recommendations;
    final motion = MediaQuery.disableAnimationsOf(context)
        ? Duration.zero
        : const Duration(milliseconds: 180);
    return Semantics(
      button: true,
      selected: selected,
      child: Material(
        animationDuration: motion,
        color: selected ? const Color(0xFF22304A) : Colors.transparent,
        borderRadius: BorderRadius.circular(14),
        child: InkWell(
          borderRadius: BorderRadius.circular(14),
          onTap: () => setState(() => _showRecommendations = recommendations),
          child: ConstrainedBox(
            constraints: const BoxConstraints(minHeight: 44),
            child: Padding(
              padding: const EdgeInsets.symmetric(vertical: 8, horizontal: 4),
              child: Center(
                child: Text(
                  label,
                  textAlign: TextAlign.center,
                  style: TextStyle(
                    fontFamily: 'Manrope',
                    fontSize: 13,
                    fontWeight: FontWeight.w700,
                    color: selected
                        ? MiloColors.onSurface
                        : MiloColors.onSurfaceVariant,
                  ),
                ),
              ),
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
  ) {
    final feed = ref.watch(provider);
    Future<void> refresh() async {
      try {
        await ref.refresh(provider.future).then<void>((_) {});
      } catch (_) {
        // The feed keeps its last data when available; the error state remains
        // visible when there was no earlier result.
      }
    }

    return feed.when(
      skipLoadingOnRefresh: true,
      skipError: true,
      loading: () => Center(
        child: CircularProgressIndicator(semanticsLabel: 'Loading $name'),
      ),
      error: (_, _) => RefreshIndicator(
        onRefresh: refresh,
        child: ListView(
          physics: const AlwaysScrollableScrollPhysics(),
          padding: const EdgeInsets.all(16),
          children: [
            Semantics(liveRegion: true, child: Text(unavailable)),
            Align(
              alignment: Alignment.centerLeft,
              child: OutlinedButton(
                onPressed: () {
                  ref.invalidate(provider);
                },
                child: const Text('Try again'),
              ),
            ),
          ],
        ),
      ),
      data: (value) =>
          RefreshIndicator(onRefresh: refresh, child: display(value)),
    );
  }
}

class _DiscoveryList extends StatelessWidget {
  const _DiscoveryList({required this.feed});

  final DiscoveryFeed feed;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final sections = feed.sections.where((section) => section.items.isNotEmpty);
    final featured = sections.firstOrNull?.items.first;
    final rails = sections
        .map(
          (section) => (
            section: section,
            items: section.items
                .where((item) => !identical(item, featured))
                .toList(growable: false),
          ),
        )
        .where((rail) => rail.items.isNotEmpty)
        .toList(growable: false);
    final railHeight = 268.0 + MediaQuery.textScalerOf(context).scale(36) - 36;
    return ListView(
      key: const ValueKey('trending-feed'),
      physics: const AlwaysScrollableScrollPhysics(),
      padding: const EdgeInsets.fromLTRB(16, 12, 16, 24),
      children: [
        if (feed.stale)
          const _FeedStatus('Showing the last available SIMKL charts.'),
        Semantics(
          header: true,
          child: _FeedSource(
            label: 'SIMKL Trending',
            details: [
              'Source updated ${_formatUpdatedAt(context, feed.updatedAt)}',
            ],
          ),
        ),
        if (featured != null) DiscoveryCard(item: featured, hero: true),
        if (sections.isEmpty)
          const Padding(
            padding: EdgeInsets.only(top: 16),
            child: Text('There are no titles in the SIMKL charts yet.'),
          ),
        for (final rail in rails) ...[
          Padding(
            padding: const EdgeInsets.only(top: 20, bottom: 4),
            child: Semantics(
              header: true,
              child: Text(switch (rail.section.type) {
                CatalogMedia.movie => 'Movies',
                CatalogMedia.show => 'TV shows',
                CatalogMedia.anime => 'Anime',
              }, style: theme.textTheme.titleMedium),
            ),
          ),
          SizedBox(
            height: railHeight,
            child: ListView.builder(
              scrollDirection: Axis.horizontal,
              itemCount: rail.items.length,
              itemBuilder: (context, index) {
                return Padding(
                  padding: EdgeInsets.only(
                    right: index == rail.items.length - 1 ? 0 : 12,
                  ),
                  child: SizedBox(
                    width: 138,
                    child: DiscoveryCard(
                      item: rail.items[index],
                      posterTile: true,
                    ),
                  ),
                );
              },
            ),
          ),
        ],
      ],
    );
  }
}

class _RecommendationsList extends StatelessWidget {
  const _RecommendationsList({required this.feed, required this.session});

  final Recommendations feed;
  final Object session;

  @override
  Widget build(BuildContext context) {
    final libraryUpdatedAt = feed.libraryUpdatedAt;
    final lead = <Widget>[
      Semantics(
        header: true,
        child: Padding(
          padding: const EdgeInsets.only(bottom: 8),
          child: Text(
            'SIMKL Trending recommendations',
            style: Theme.of(context).textTheme.titleMedium,
          ),
        ),
      ),
      if (feed.coldStart)
        const _FeedStatus('SIMKL picks until you have enough viewing history.'),
      if (feed.stale)
        const _FeedStatus('Using the last available SIMKL charts.'),
      if (feed.libraryStale)
        _FeedStatus(
          libraryUpdatedAt == null
              ? 'Your SIMKL library has not been synced yet.'
              : 'Using your last synced SIMKL library.',
        ),
      if (feed.items.isEmpty)
        const Text('There are no recommendations to show right now.'),
    ];
    return ListView.builder(
      physics: const AlwaysScrollableScrollPhysics(),
      padding: const EdgeInsets.fromLTRB(16, 12, 16, 24),
      itemCount: lead.length + feed.items.length,
      itemBuilder: (context, index) {
        if (index < lead.length) return lead[index];
        final recommendation = feed.items[index - lead.length];
        final item = recommendation.item;
        final key = ValueKey((
          session,
          recommendation.candidateImpressionId ?? item.title.key,
          item.title.key.type,
          item.title.key.id,
        ));
        return Column(
          key: key,
          children: [
            DiscoveryCard(item: item, reason: recommendation.reason),
            RecommendationFeedbackControls(
              key: ValueKey(('feedback', key.value)),
              session: session,
              candidateImpressionId: recommendation.candidateImpressionId,
              mediaType: item.title.key.type,
              simklItemId: item.title.key.id,
            ),
          ],
        );
      },
    );
  }
}

class _FeedSource extends StatelessWidget {
  const _FeedSource({required this.label, required this.details, this.tooltip});

  final String label;
  final List<String> details;
  final String? tooltip;

  @override
  Widget build(BuildContext context) {
    void showSource() => showDialog<void>(
      context: context,
      builder: (context) => AlertDialog(
        scrollable: true,
        backgroundColor: MiloColors.surfaceContainer,
        title: Text(
          tooltip == null ? 'Feed source' : label,
          textAlign: TextAlign.center,
        ),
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
    );

    if (tooltip case final message?) {
      return IconButton(
        tooltip: message,
        color: MiloColors.onSurfaceVariant,
        onPressed: showSource,
        icon: const Icon(Icons.info_outline_rounded, size: 19),
      );
    }
    return Center(
      child: TextButton(
        style: TextButton.styleFrom(
          foregroundColor: MiloColors.onSurfaceVariant,
        ),
        onPressed: showSource,
        child: Text(
          label,
          textAlign: TextAlign.center,
          style: Theme.of(context).textTheme.titleMedium,
        ),
      ),
    );
  }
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
