import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../../catalog/data/catalog_repository.dart';
import '../data/discovery_repository.dart';

class DiscoveryCard extends StatelessWidget {
  const DiscoveryCard({
    super.key,
    required this.item,
    this.reason,
    this.featured = false,
    this.onOpen,
  });

  final DiscoveryItem item;
  final String? reason;
  final bool featured;
  final VoidCallback? onOpen;

  @override
  Widget build(BuildContext context) {
    final identity = catalogTitleIdentity(item.title, includeId: false);
    final explanation = reason;
    void open() {
      onOpen?.call();
      context.pushNamed(
        'title-details',
        pathParameters: {
          'type': item.title.key.type.name,
          'id': item.title.key.id,
        },
      );
    }

    if (featured) {
      return Card(
        margin: EdgeInsets.zero,
        clipBehavior: Clip.antiAlias,
        child: InkWell(
          onTap: open,
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Padding(
                padding: const EdgeInsets.only(top: 16),
                child: Center(
                  child: _DiscoveryPoster(
                    type: item.title.key.type,
                    url: item.poster,
                    width: 72,
                  ),
                ),
              ),
              Padding(
                padding: const EdgeInsets.fromLTRB(12, 12, 12, 16),
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      item.title.title,
                      style: Theme.of(context).textTheme.titleMedium,
                    ),
                    Text(identity),
                    if (explanation != null) Text(explanation),
                  ],
                ),
              ),
            ],
          ),
        ),
      );
    }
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
        onTap: open,
      ),
    );
  }
}

class _DiscoveryPoster extends StatelessWidget {
  const _DiscoveryPoster({
    required this.type,
    required this.url,
    this.width = 36,
  });

  final CatalogMedia type;
  final String? url;
  final double width;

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
          width: width,
          height: width * 4 / 3,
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
