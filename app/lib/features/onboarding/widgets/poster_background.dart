import 'package:flutter/material.dart';
import 'package:cached_network_image/cached_network_image.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../providers/quiz_provider.dart';
import '../../../app/theme/colors.dart';

/// 3-column grid of movie posters as background
class PosterBackground extends ConsumerWidget {
  const PosterBackground({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final postersAsync = ref.watch(onboardingPostersProvider);
    final posterUrls = postersAsync.maybeWhen(
      data: (posters) => posters.map((poster) => poster.posterUrl).toList(),
      orElse: () => const <String>[],
    );

    return Opacity(
      opacity: 0.3,
      child: GridView.builder(
        physics: const NeverScrollableScrollPhysics(),
        padding: EdgeInsets.zero,
        gridDelegate: const SliverGridDelegateWithFixedCrossAxisCount(
          crossAxisCount: 3,
          childAspectRatio: 2 / 3, // Movie poster aspect ratio
          crossAxisSpacing: 8,
          mainAxisSpacing: 8,
        ),
        itemCount: _gridItemCount(posterUrls),
        itemBuilder: (context, index) {
          if (posterUrls.isEmpty) {
            return _PosterPlaceholder(
              key: ValueKey('poster-placeholder-$index'),
            );
          }

          final posterUrl = posterUrls[index % posterUrls.length];
          return ClipRRect(
            borderRadius: BorderRadius.circular(4),
            child: CachedNetworkImage(
              imageUrl: posterUrl,
              fit: BoxFit.cover,
              placeholder: (context, url) =>
                  Container(color: MiloColors.surfaceContainerHighest),
              errorWidget: (context, url, error) =>
                  Container(color: MiloColors.surfaceContainerHigh),
            ),
          );
        },
      ),
    );
  }
}

int _gridItemCount(List<String> posterUrls) {
  if (posterUrls.isEmpty) {
    return 24;
  }
  return posterUrls.length * 2;
}

class _PosterPlaceholder extends StatelessWidget {
  const _PosterPlaceholder({super.key});

  @override
  Widget build(BuildContext context) {
    return ClipRRect(
      borderRadius: BorderRadius.circular(4),
      child: Container(color: MiloColors.surfaceContainerHighest),
    );
  }
}
