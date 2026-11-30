import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../../catalog/data/catalog_repository.dart';
import '../../instance/controller/instance_controller.dart';
import '../data/discovery_repository.dart';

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
      appBar: AppBar(title: const Text('Discovery')),
      body: SafeArea(
        child: Align(
          alignment: Alignment.topCenter,
          child: ConstrainedBox(
            constraints: const BoxConstraints(maxWidth: 720),
            child: Column(
              children: [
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
    return ListView(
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
          for (final entry in section.items) _DiscoveryCard(item: entry),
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
          _DiscoveryCard(item: entry.item, reason: entry.reason),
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

class _DiscoveryCard extends StatelessWidget {
  const _DiscoveryCard({required this.item, this.reason});

  final DiscoveryItem item;
  final String? reason;

  @override
  Widget build(BuildContext context) {
    final identity = catalogTitleIdentity(item.title);
    final explanation = reason;
    return Card(
      margin: const EdgeInsets.only(bottom: 8),
      clipBehavior: Clip.antiAlias,
      child: ListTile(
        horizontalTitleGap: 12,
        leading: _DiscoveryPoster(type: item.title.key.type, url: item.poster),
        title: Text(item.title.title),
        subtitle: explanation == null
            ? Text(identity)
            : Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                mainAxisSize: MainAxisSize.min,
                children: [Text(identity), Text(explanation)],
              ),
        trailing: const Icon(Icons.chevron_right),
        onTap: () => context.pushNamed(
          'title-details',
          pathParameters: {
            'type': item.title.key.type.name,
            'id': item.title.key.id,
          },
        ),
      ),
    );
  }
}

class _DiscoveryPoster extends StatelessWidget {
  const _DiscoveryPoster({required this.type, required this.url});

  final CatalogMedia type;
  final String? url;

  @override
  Widget build(BuildContext context) {
    final fallback = Center(
      child: Icon(switch (type) {
        CatalogMedia.movie => Icons.movie_outlined,
        CatalogMedia.show => Icons.tv_outlined,
        CatalogMedia.anime => Icons.animation,
      }),
    );
    return ExcludeSemantics(
      child: ClipRRect(
        borderRadius: BorderRadius.circular(4),
        child: SizedBox(
          width: 36,
          height: 48,
          child: ColoredBox(
            color: Theme.of(context).colorScheme.surfaceContainerHighest,
            child: url == null
                ? fallback
                : Image.network(
                    url!,
                    fit: BoxFit.cover,
                    cacheWidth: 144,
                    frameBuilder: (_, child, frame, _) =>
                        frame == null ? fallback : child,
                    errorBuilder: (_, _, _) => fallback,
                  ),
          ),
        ),
      ),
    );
  }
}
