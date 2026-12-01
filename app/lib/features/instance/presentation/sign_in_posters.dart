import 'package:material_ui/material_ui.dart';

import '../../../app/theme/colors.dart';

class SignInPosters extends StatelessWidget {
  const SignInPosters({super.key});

  @override
  Widget build(BuildContext context) {
    return ExcludeSemantics(
      child: IgnorePointer(
        child: Stack(
          fit: StackFit.expand,
          children: [
            Transform.scale(
              scale: 1.15,
              child: Transform.rotate(
                angle: -0.05,
                child: Opacity(
                  opacity: 0.3,
                  child: LayoutBuilder(
                    builder: (context, constraints) {
                      const gap = 8.0;
                      final width = (constraints.maxWidth - gap * 2) / 3;
                      final height = width * 1.5;
                      final rows = (constraints.maxHeight / (height + gap))
                          .ceil();
                      return ClipRect(
                        child: OverflowBox(
                          alignment: Alignment.topCenter,
                          maxHeight: double.infinity,
                          child: Column(
                            spacing: gap,
                            children: [
                              for (var row = 0; row < rows; row++)
                                Row(
                                  mainAxisSize: MainAxisSize.min,
                                  spacing: gap,
                                  children: [
                                    for (var column = 0; column < 3; column++)
                                      SizedBox(
                                        width: width,
                                        height: height,
                                        child: _PosterTile(
                                          index: (row * 3 + column) % 12,
                                        ),
                                      ),
                                  ],
                                ),
                            ],
                          ),
                        ),
                      );
                    },
                  ),
                ),
              ),
            ),
            DecoratedBox(
              decoration: BoxDecoration(
                gradient: LinearGradient(
                  begin: Alignment.bottomCenter,
                  end: Alignment.topCenter,
                  stops: const [0, 0.5, 0.8],
                  colors: [
                    MiloColors.surface.withValues(alpha: 0.95),
                    MiloColors.surface.withValues(alpha: 0.6),
                    Colors.transparent,
                  ],
                ),
              ),
            ),
          ],
        ),
      ),
    );
  }
}

class _PosterTile extends StatelessWidget {
  const _PosterTile({required this.index});

  final int index;

  @override
  Widget build(BuildContext context) {
    // Each cell occupies a 280px square in the bundled 3-by-4 atlas.
    const cell = 280.0;
    return ClipRRect(
      borderRadius: BorderRadius.circular(4),
      child: FittedBox(
        fit: BoxFit.cover,
        clipBehavior: Clip.hardEdge,
        child: SizedBox.square(
          dimension: cell,
          child: Stack(
            children: [
              Positioned(
                left: -(index % 3) * cell,
                top: -(index ~/ 3) * cell,
                width: cell * 3,
                height: cell * 4,
                child: const Image(
                  image: AssetImage('assets/images/sign_in_posters.webp'),
                  fit: BoxFit.fill,
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }
}
