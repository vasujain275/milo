import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../../catalog/data/catalog_repository.dart';
import '../../instance/controller/instance_controller.dart';
import '../data/discovery_repository.dart';

class DiscoveryScreen extends ConsumerWidget {
  const DiscoveryScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final session = ref.watch(
      instanceControllerProvider.select((state) => state.verifiedSession),
    );
    final provider = session == null ? null : discoveryProvider(session);
    final feed = provider == null ? null : ref.watch(provider);
    return Scaffold(
      appBar: AppBar(title: const Text('Discovery')),
      body: SafeArea(
        child: Align(
          alignment: Alignment.topCenter,
          child: ConstrainedBox(
            constraints: const BoxConstraints(maxWidth: 720),
            child: feed?.when(
              skipLoadingOnRefresh: false,
              loading: () => const Center(
                child: CircularProgressIndicator(
                  semanticsLabel: 'Loading SIMKL discovery',
                ),
              ),
              error: (_, _) => ListView(
                padding: const EdgeInsets.all(16),
                children: [
                  Semantics(
                    liveRegion: true,
                    child: const Text('SIMKL discovery is unavailable.'),
                  ),
                  Align(
                    alignment: Alignment.centerLeft,
                    child: OutlinedButton(
                      onPressed: () => ref.invalidate(provider!),
                      child: const Text('Try again'),
                    ),
                  ),
                ],
              ),
              data: (feed) => _DiscoveryList(feed: feed),
            ),
          ),
        ),
      ),
    );
  }
}

class _DiscoveryList extends StatelessWidget {
  const _DiscoveryList({required this.feed});

  final DiscoveryFeed feed;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final localizations = MaterialLocalizations.of(context);
    final updated = localizations.formatFullDate(feed.updatedAt);
    final time = localizations.formatTimeOfDay(
      TimeOfDay.fromDateTime(feed.updatedAt),
      alwaysUse24HourFormat: MediaQuery.alwaysUse24HourFormatOf(context),
    );
    final sections = feed.sections.where((section) => section.items.isNotEmpty);
    return ListView(
      padding: const EdgeInsets.fromLTRB(16, 12, 16, 24),
      children: [
        Text('Trending on SIMKL', style: theme.textTheme.titleLarge),
        const Text('The same public charts for everyone.'),
        const SizedBox(height: 8),
        Text('Source updated $updated, $time UTC'),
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
          for (final entry in section.items)
            Card(
              margin: const EdgeInsets.only(bottom: 8),
              clipBehavior: Clip.antiAlias,
              child: ListTile(
                horizontalTitleGap: 12,
                leading: _DiscoveryPoster(
                  type: section.type,
                  url: entry.poster,
                ),
                title: Text(entry.title.title),
                subtitle: Text(catalogTitleIdentity(entry.title)),
                trailing: const Icon(Icons.chevron_right),
                onTap: () => context.pushNamed(
                  'title-details',
                  pathParameters: {
                    'type': entry.title.key.type.name,
                    'id': entry.title.key.id,
                  },
                ),
              ),
            ),
        ],
      ],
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
