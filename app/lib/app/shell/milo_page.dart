import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

CustomTransitionPage<void> miloPage(
  BuildContext context,
  GoRouterState state,
  Widget child,
) {
  final duration = MediaQuery.disableAnimationsOf(context)
      ? Duration.zero
      : const Duration(milliseconds: 280);
  return CustomTransitionPage<void>(
    key: state.pageKey,
    child: child,
    transitionDuration: duration,
    reverseTransitionDuration: duration,
    transitionsBuilder: (context, animation, _, child) {
      final fade = animation.drive(CurveTween(curve: Curves.easeOutCubic));
      return FadeTransition(
        opacity: fade,
        child: ScaleTransition(
          scale: fade.drive(Tween(begin: 0.992, end: 1)),
          child: child,
        ),
      );
    },
  );
}
