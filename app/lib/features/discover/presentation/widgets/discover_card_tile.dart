import 'package:flutter/material.dart';

import '../../../../app/theme/colors.dart';
import '../../data/discover_models.dart';

class DiscoverCardTile extends StatelessWidget {
  const DiscoverCardTile({super.key, required this.card, required this.onTap});

  final DiscoverCard card;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    return SizedBox(
      width: 148,
      child: Ink(
        decoration: BoxDecoration(
          color: MiloColors.surfaceContainerLow,
          borderRadius: BorderRadius.circular(4),
          border: Border.all(
            color: MiloColors.outlineVariant.withValues(alpha: 0.15),
          ),
        ),
        child: InkWell(
          onTap: onTap,
          borderRadius: BorderRadius.circular(4),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Expanded(
                child: ClipRRect(
                  borderRadius: const BorderRadius.vertical(
                    top: Radius.circular(4),
                  ),
                  child: SizedBox(
                    width: double.infinity,
                    child: card.posterUrl == null || card.posterUrl!.isEmpty
                        ? const _PosterFallback(icon: Icons.movie_outlined)
                        : Image.network(
                            card.posterUrl!,
                            fit: BoxFit.cover,
                            errorBuilder: (_, _, _) => const _PosterFallback(
                              icon: Icons.broken_image_outlined,
                            ),
                          ),
                  ),
                ),
              ),
              Padding(
                padding: const EdgeInsets.all(12),
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      card.canonicalName,
                      maxLines: 2,
                      overflow: TextOverflow.ellipsis,
                      style: const TextStyle(
                        fontFamily: 'Inter',
                        fontSize: 14,
                        fontWeight: FontWeight.w600,
                        color: MiloColors.onSurface,
                      ),
                    ),
                    const SizedBox(height: 6),
                    Text(
                      _metadata,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: const TextStyle(
                        fontFamily: 'Inter',
                        fontSize: 12,
                        color: MiloColors.onSurfaceVariant,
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

  String get _metadata {
    final yearLabel = card.year?.toString();
    final typeLabel = _formatLabel(card.titleType);
    if (yearLabel == null || yearLabel.isEmpty) return typeLabel;
    if (typeLabel.isEmpty) return yearLabel;
    return '$yearLabel • $typeLabel';
  }
}

class _PosterFallback extends StatelessWidget {
  const _PosterFallback({required this.icon});

  final IconData icon;

  @override
  Widget build(BuildContext context) {
    return Container(
      color: MiloColors.surfaceContainer,
      alignment: Alignment.center,
      child: Icon(icon, color: MiloColors.onSurfaceVariant, size: 36),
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
