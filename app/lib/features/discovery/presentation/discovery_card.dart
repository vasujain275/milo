import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../../catalog/data/catalog_repository.dart';
import '../../catalog/presentation/title_details_screen.dart';
import '../data/discovery_repository.dart';

class DiscoveryCard extends StatelessWidget {
  const DiscoveryCard({
    super.key,
    required this.item,
    this.reason,
    this.featured = false,
    this.hero = false,
    this.posterTile = false,
    this.onOpen,
    this.conversationPreview = false,
  });

  final DiscoveryItem item;
  final String? reason;
  final bool featured;
  final bool hero;
  final bool posterTile;
  final VoidCallback? onOpen;
  final bool conversationPreview;

  @override
  Widget build(BuildContext context) {
    final identity = catalogTitleIdentity(item.title, includeId: false);
    final explanation = reason;
    void open() {
      onOpen?.call();
      if (conversationPreview) {
        showModalBottomSheet<void>(
          context: context,
          useSafeArea: true,
          isScrollControlled: true,
          showDragHandle: true,
          sheetAnimationStyle: MediaQuery.disableAnimationsOf(context)
              ? AnimationStyle.noAnimation
              : null,
          builder: (_) => FractionallySizedBox(
            heightFactor: .82,
            child: TitleDetailsScreen(
              titleKey: item.title.key,
              inSheet: true,
              posterUrl: item.poster,
            ),
          ),
        );
        return;
      }
      context.pushNamed(
        'title-details',
        pathParameters: {
          'type': item.title.key.type.name,
          'id': item.title.key.id,
        },
      );
    }

    if (conversationPreview) {
      final theme = Theme.of(context);
      return Material(
        color: theme.colorScheme.surfaceContainerLow,
        shape: RoundedRectangleBorder(
          borderRadius: BorderRadius.circular(20),
          side: BorderSide(color: theme.colorScheme.outlineVariant),
        ),
        clipBehavior: Clip.antiAlias,
        child: InkWell(
          onTap: open,
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              SizedBox(
                height: 188,
                child: Stack(
                  fit: StackFit.expand,
                  children: [
                    if (item.poster != null)
                      Image.network(
                        item.poster!,
                        fit: BoxFit.cover,
                        alignment: Alignment.topCenter,
                        cacheWidth: 720,
                        errorBuilder: (_, _, _) => const SizedBox.shrink(),
                      ),
                    const DecoratedBox(
                      decoration: BoxDecoration(
                        gradient: LinearGradient(
                          begin: Alignment.topCenter,
                          end: Alignment.bottomCenter,
                          colors: [Color(0x18000000), Color(0xF0000000)],
                        ),
                      ),
                    ),
                    if (item.poster == null)
                      Center(
                        child: Icon(
                          switch (item.title.key.type) {
                            CatalogMedia.movie => Icons.movie_creation_outlined,
                            CatalogMedia.show => Icons.live_tv_outlined,
                            CatalogMedia.anime => Icons.animation_outlined,
                          },
                          size: 38,
                          color: Colors.white70,
                        ),
                      ),
                    Positioned(
                      left: 14,
                      right: 14,
                      bottom: 12,
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Text(
                            identity,
                            style: theme.textTheme.labelMedium?.copyWith(
                              color: Colors.white70,
                            ),
                          ),
                          const SizedBox(height: 3),
                          Text(
                            item.title.title,
                            maxLines: 2,
                            overflow: TextOverflow.ellipsis,
                            style: theme.textTheme.titleLarge?.copyWith(
                              color: Colors.white,
                              fontWeight: FontWeight.w700,
                              height: 1.05,
                            ),
                          ),
                        ],
                      ),
                    ),
                  ],
                ),
              ),
              Padding(
                padding: const EdgeInsets.fromLTRB(14, 12, 14, 14),
                child: Row(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Expanded(
                      child: explanation == null
                          ? Text(
                              'Explore title details',
                              style: theme.textTheme.bodySmall?.copyWith(
                                color: theme.colorScheme.onSurfaceVariant,
                              ),
                            )
                          : Text(explanation),
                    ),
                    const SizedBox(width: 8),
                    Icon(
                      Icons.arrow_outward_rounded,
                      size: 18,
                      color: theme.colorScheme.primary,
                    ),
                  ],
                ),
              ),
            ],
          ),
        ),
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
    if (hero || posterTile) {
      return Card(
        shape: RoundedRectangleBorder(
          borderRadius: BorderRadius.circular(hero ? 28 : 10),
        ),
        clipBehavior: Clip.antiAlias,
        child: InkWell(
          onTap: open,
          child: hero
              ? Stack(
                  children: [
                    Positioned.fill(
                      child: DecoratedBox(
                        decoration: BoxDecoration(
                          gradient: LinearGradient(
                            begin: Alignment.topLeft,
                            end: Alignment.bottomRight,
                            colors: [
                              Theme.of(context)
                                  .colorScheme
                                  .surfaceContainerHigh,
                              Theme.of(context).colorScheme.surfaceContainerLow,
                              Theme.of(context).colorScheme.surface,
                            ],
                          ),
                        ),
                        child: item.poster == null
                            ? null
                            : Image.network(
                                item.poster!,
                                excludeFromSemantics: true,
                                fit: BoxFit.cover,
                                alignment: Alignment.topCenter,
                                errorBuilder: (_, _, _) =>
                                    const SizedBox.shrink(),
                              ),
                      ),
                    ),
                    const Positioned.fill(
                      child: DecoratedBox(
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
                    ),
                    const Positioned.fill(
                      child: DecoratedBox(
                        decoration: BoxDecoration(
                          gradient: LinearGradient(
                            begin: Alignment.bottomCenter,
                            end: Alignment.topCenter,
                            colors: [Color(0xCC0E0E0E), Color(0x110E0E0E)],
                            stops: [0, .78],
                          ),
                        ),
                      ),
                    ),
                    Padding(
                      padding: const EdgeInsets.all(18),
                      child: Row(
                        crossAxisAlignment: CrossAxisAlignment.end,
                        children: [
                          Expanded(
                            child: _caption(context, identity, explanation),
                          ),
                          const SizedBox(width: 18),
                          _DiscoveryPoster(
                            type: item.title.key.type,
                            url: item.poster,
                            width: 112,
                            height: 168,
                            radius: 18,
                          ),
                        ],
                      ),
                    ),
                  ],
                )
              : Column(
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: [
                    Expanded(
                      child: _DiscoveryPoster(
                        type: item.title.key.type,
                        url: item.poster,
                        width: 138,
                      ),
                    ),
                    Padding(
                      padding: const EdgeInsets.all(10),
                      child: _caption(context, identity, explanation),
                    ),
                  ],
                ),
        ),
      );
    }
    return Padding(
      padding: const EdgeInsets.only(bottom: 10),
      child: Material(
        color: Theme.of(context).colorScheme.surfaceContainerLow,
        shape: RoundedRectangleBorder(
          borderRadius: BorderRadius.circular(18),
          side: BorderSide(color: Theme.of(context).colorScheme.outlineVariant),
        ),
        clipBehavior: Clip.antiAlias,
        child: InkWell(
          onTap: open,
          child: Padding(
            padding: const EdgeInsets.all(12),
            child: Row(
              children: [
                _DiscoveryPoster(
                  type: item.title.key.type,
                  url: item.poster,
                  width: 60,
                  height: 84,
                  radius: 10,
                ),
                const SizedBox(width: 14),
                Expanded(child: _caption(context, identity, explanation)),
                const SizedBox(width: 8),
                Icon(
                  Icons.arrow_forward_ios_rounded,
                  size: 14,
                  color: Theme.of(context).colorScheme.onSurfaceVariant,
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }

  Widget _caption(BuildContext context, String identity, String? explanation) {
    final theme = Theme.of(context);
    return Column(
      mainAxisSize: MainAxisSize.min,
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Text(
          item.title.title,
          maxLines: hero ? 3 : 2,
          overflow: TextOverflow.ellipsis,
          style: hero
              ? const TextStyle(
                  fontFamily: 'Manrope',
                  fontWeight: FontWeight.w700,
                  fontSize: 28,
                  letterSpacing: 1,
                )
              : theme.textTheme.titleSmall,
        ),
        const SizedBox(height: 5),
        Text(
          identity,
          maxLines: posterTile ? 1 : null,
          overflow: posterTile ? TextOverflow.ellipsis : null,
          style: theme.textTheme.bodySmall?.copyWith(
            color: theme.colorScheme.onSurfaceVariant,
          ),
        ),
        if (explanation != null) Text(explanation),
      ],
    );
  }
}

class _DiscoveryPoster extends StatelessWidget {
  const _DiscoveryPoster({
    required this.type,
    required this.url,
    this.width = 36,
    this.height,
    this.radius = 4,
  });

  final CatalogMedia type;
  final String? url;
  final double width;
  final double? height;
  final double radius;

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
        borderRadius: BorderRadius.circular(radius),
        child: SizedBox(
          width: width,
          height: height ?? width * 4 / 3,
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
