import 'package:material_ui/material_ui.dart';

import '../data/catalog_repository.dart';

/// A compact Milo artwork stage that still looks intentional when SIMKL has no
/// poster URL for the current title.
class CinematicArtwork extends StatelessWidget {
  const CinematicArtwork({
    super.key,
    required this.height,
    this.posterUrl,
    this.title,
    this.icon = Icons.movie_creation_outlined,
    this.compact = false,
  });

  final double height;
  final String? posterUrl;
  final String? title;
  final IconData icon;
  final bool compact;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    return ClipRRect(
      borderRadius: BorderRadius.circular(compact ? 20 : 28),
      child: SizedBox(
        height: height,
        width: double.infinity,
        child: Stack(
          fit: StackFit.expand,
          children: [
            if (posterUrl != null)
              Image.network(
                posterUrl!,
                fit: BoxFit.cover,
                alignment: Alignment.topCenter,
                errorBuilder: (_, _, _) => const _ArtworkFallbackBackdrop(),
              )
            else
              const _ArtworkFallbackBackdrop(),
            const DecoratedBox(
              decoration: BoxDecoration(
                gradient: LinearGradient(
                  begin: Alignment.topCenter,
                  end: Alignment.bottomCenter,
                  colors: [Color(0x33000000), Color(0xE6000000)],
                ),
              ),
            ),
            Center(
              child: posterUrl == null
                  ? Container(
                      width: compact ? 54 : 68,
                      height: compact ? 54 : 68,
                      decoration: BoxDecoration(
                        color: Colors.white.withValues(alpha: .10),
                        shape: BoxShape.circle,
                        border: Border.all(color: Colors.white24),
                      ),
                      child: Icon(
                        icon,
                        color: Colors.white,
                        size: compact ? 25 : 30,
                      ),
                    )
                  : Container(
                      height: height * .72,
                      width: height * .49,
                      constraints: const BoxConstraints(maxWidth: 170),
                      clipBehavior: Clip.antiAlias,
                      decoration: BoxDecoration(
                        color: theme.colorScheme.surfaceContainerHigh,
                        borderRadius: BorderRadius.circular(14),
                        border: Border.all(color: Colors.white24),
                        boxShadow: const [
                          BoxShadow(
                            color: Colors.black54,
                            blurRadius: 24,
                            offset: Offset(0, 10),
                          ),
                        ],
                      ),
                      child: Image.network(
                        posterUrl!,
                        fit: BoxFit.cover,
                        errorBuilder: (_, _, _) => const _ArtworkFallback(),
                      ),
                    ),
            ),
            if (title != null)
              Positioned(
                left: 16,
                right: 16,
                bottom: 14,
                child: Text(
                  title!,
                  maxLines: 2,
                  overflow: TextOverflow.ellipsis,
                  textAlign: TextAlign.center,
                  style: theme.textTheme.titleMedium?.copyWith(
                    color: Colors.white,
                    fontWeight: FontWeight.w700,
                    shadows: const [Shadow(color: Colors.black, blurRadius: 8)],
                  ),
                ),
              ),
          ],
        ),
      ),
    );
  }
}

class _ArtworkFallbackBackdrop extends StatelessWidget {
  const _ArtworkFallbackBackdrop();

  @override
  Widget build(BuildContext context) => const DecoratedBox(
    decoration: BoxDecoration(
      gradient: LinearGradient(
        begin: Alignment.topLeft,
        end: Alignment.bottomRight,
        colors: [Color(0xFF252525), Color(0xFF101010), Color(0xFF1B1B1B)],
      ),
    ),
  );
}

class _ArtworkFallback extends StatelessWidget {
  const _ArtworkFallback();

  @override
  Widget build(BuildContext context) => const ColoredBox(
    color: Color(0xFF242424),
    child: Center(
      child: Icon(
        Icons.movie_creation_outlined,
        color: Colors.white70,
        size: 34,
      ),
    ),
  );
}

IconData catalogMediaIcon(CatalogMedia media) => switch (media) {
  CatalogMedia.movie => Icons.movie_creation_outlined,
  CatalogMedia.show => Icons.live_tv_outlined,
  CatalogMedia.anime => Icons.animation_outlined,
};
