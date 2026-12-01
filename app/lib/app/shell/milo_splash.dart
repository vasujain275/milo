import 'package:material_ui/material_ui.dart';

import '../theme/colors.dart';

class MiloSplash extends StatelessWidget {
  const MiloSplash({super.key, required this.child});

  final Widget child;

  @override
  Widget build(BuildContext context) {
    if (MediaQuery.disableAnimationsOf(context)) return child;

    return TweenAnimationBuilder<double>(
      tween: Tween(begin: 0, end: 3500),
      duration: const Duration(milliseconds: 3500),
      child: child,
      builder: (context, elapsed, child) {
        final progress = (elapsed <= 2000 ? elapsed : 3500 - elapsed) / 1500;
        final fade = const Interval(
          0.1,
          0.8,
          curve: Curves.easeOut,
        ).transform(progress.clamp(0.0, 1.0));
        final scale =
            0.9 + 0.1 * Curves.easeOutCubic.transform(progress.clamp(0.0, 1.0));
        final pulse = elapsed % 3000 / 1500;
        final glow =
            0.3 +
            0.7 *
                Curves.easeInOutSine.transform(pulse <= 1 ? pulse : 2 - pulse);
        const dotColor = Color(0xFF6B7280);
        return Stack(
          fit: StackFit.expand,
          children: [
            child!,
            if (elapsed < 3500)
              IgnorePointer(
                child: ExcludeSemantics(
                  child: Opacity(
                    opacity: elapsed < 2000 ? 1 : fade,
                    child: ColoredBox(
                      color: MiloColors.surface,
                      child: Center(
                        child: Opacity(
                          opacity: elapsed < 2000 ? fade : 1,
                          child: Transform.scale(
                            scale: scale,
                            child: Row(
                              mainAxisSize: MainAxisSize.min,
                              children: [
                                const Text(
                                  'milo',
                                  textScaler: TextScaler.noScaling,
                                  style: TextStyle(
                                    fontFamily: 'Manrope',
                                    fontSize: 56,
                                    fontWeight: FontWeight.w700,
                                    decoration: TextDecoration.none,
                                    color: MiloColors.onSurface,
                                    letterSpacing: 0.3,
                                    height: 1,
                                  ),
                                ),
                                const SizedBox(width: 8),
                                Padding(
                                  padding: const EdgeInsets.only(top: 8),
                                  child: Opacity(
                                    opacity: glow,
                                    child: DecoratedBox(
                                      decoration: BoxDecoration(
                                        shape: BoxShape.circle,
                                        color: dotColor,
                                        boxShadow: [
                                          BoxShadow(
                                            color: dotColor.withValues(
                                              alpha: 0.5 * glow,
                                            ),
                                            blurRadius: 16 * glow,
                                            spreadRadius: 4 * glow,
                                          ),
                                        ],
                                      ),
                                      child: const SizedBox.square(
                                        dimension: 10,
                                      ),
                                    ),
                                  ),
                                ),
                              ],
                            ),
                          ),
                        ),
                      ),
                    ),
                  ),
                ),
              ),
          ],
        );
      },
    );
  }
}
