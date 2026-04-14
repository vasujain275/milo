import 'dart:ui';

import 'package:flutter/material.dart';

const Duration kTitlePopupTransitionDuration = Duration(milliseconds: 200);
const Duration kTitleRouteTransitionDuration = Duration(milliseconds: 280);

const Curve kTitleMotionCurve = Curves.easeOutCubic;
const Curve kTitleMotionReverseCurve = Curves.easeInCubic;

String titlePosterHeroTag(String titleId) => 'poster_$titleId';

String titleBackdropHeroTag(String titleId) => 'backdrop_$titleId';

Tween<Rect?> createTitleHeroRectTween(Rect? begin, Rect? end) {
  return MaterialRectArcTween(begin: begin, end: end);
}

Widget buildTitlePopupTransition({
  required Animation<double> animation,
  required Widget child,
}) {
  final curved = CurvedAnimation(
    parent: animation,
    curve: kTitleMotionCurve,
    reverseCurve: kTitleMotionReverseCurve,
  );

  return FadeTransition(
    opacity: curved,
    child: ScaleTransition(
      scale: Tween<double>(begin: 0.98, end: 1).animate(curved),
      child: child,
    ),
  );
}

Widget buildTitleRouteTransition({
  required Animation<double> animation,
  required Widget child,
}) {
  final curved = CurvedAnimation(
    parent: animation,
    curve: kTitleMotionCurve,
    reverseCurve: kTitleMotionReverseCurve,
  );

  return FadeTransition(
    opacity: curved,
    child: ScaleTransition(
      scale: Tween<double>(begin: 0.992, end: 1).animate(curved),
      child: child,
    ),
  );
}

double titlePopupBlurSigma(Animation<double> animation) {
  final curved = CurvedAnimation(
    parent: animation,
    curve: kTitleMotionCurve,
    reverseCurve: kTitleMotionReverseCurve,
  );
  return lerpDouble(0, 10, curved.value) ?? 0;
}

Widget titlePosterFlightShuttleBuilder(
  BuildContext flightContext,
  Animation<double> animation,
  HeroFlightDirection flightDirection,
  BuildContext fromHeroContext,
  BuildContext toHeroContext,
) {
  final targetHero =
      (flightDirection == HeroFlightDirection.push
              ? toHeroContext.widget
              : fromHeroContext.widget)
          as Hero;
  final curved = CurvedAnimation(
    parent: animation,
    curve: Curves.easeInOutCubic,
    reverseCurve: Curves.easeInOutCubic,
  );

  return AnimatedBuilder(
    animation: curved,
    child: targetHero.child,
    builder: (context, child) {
      return Opacity(
        opacity: lerpDouble(0.96, 1, curved.value) ?? 1,
        child: child,
      );
    },
  );
}
