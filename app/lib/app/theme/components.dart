import 'dart:ui';
import 'package:flutter/material.dart';
import 'colors.dart';

/// Milo Design System: Reusable Component Styles
abstract final class MiloComponents {
  /// Glassmorphic container decoration
  static BoxDecoration get glassDecoration => BoxDecoration(
    color: MiloColors.glassBackground,
    borderRadius: BorderRadius.circular(16),
  );

  /// Navigation bar glass decoration
  static BoxDecoration get navBarDecoration => BoxDecoration(
    color: MiloColors.glassBackgroundNav,
    borderRadius: BorderRadius.circular(24),
  );

  /// Primary button glow effect
  static List<BoxShadow> get primaryGlow => [
    BoxShadow(
      color: MiloColors.primaryDim.withValues(alpha: 0.3),
      blurRadius: 12,
      spreadRadius: 0,
    ),
  ];

  /// Ambient shadow for floating elements
  static List<BoxShadow> get ambientShadow => [
    BoxShadow(
      color: MiloColors.primary.withValues(alpha: 0.15),
      blurRadius: 32,
      spreadRadius: 0,
    ),
  ];

  /// Cinematic scrim gradient (bottom to top)
  static LinearGradient get scrimGradient => const LinearGradient(
    begin: Alignment.bottomCenter,
    end: Alignment.topCenter,
    stops: [0.0, 0.4],
    colors: [
      Color(0x99000000), // 60% black
      Colors.transparent,
    ],
  );

  /// Image placeholder decoration
  static BoxDecoration get imagePlaceholder => BoxDecoration(
    color: MiloColors.surfaceContainerHighest,
    borderRadius: BorderRadius.circular(4),
  );

  /// Ghost border (for accessibility fallback)
  static Border get ghostBorder => Border.all(
    color: MiloColors.outlineVariant.withValues(alpha: 0.15),
    width: 1,
  );

  /// Standard poster border radius
  static BorderRadius get posterRadius => BorderRadius.circular(4);

  /// Card border radius
  static BorderRadius get cardRadius => BorderRadius.circular(8);

  /// Button border radius (fully rounded)
  static BorderRadius get buttonRadius => BorderRadius.circular(100);
}

/// Glassmorphic container widget
class GlassContainer extends StatelessWidget {
  final Widget child;
  final EdgeInsetsGeometry? padding;
  final BorderRadius? borderRadius;

  const GlassContainer({
    super.key,
    required this.child,
    this.padding,
    this.borderRadius,
  });

  @override
  Widget build(BuildContext context) {
    return ClipRRect(
      borderRadius: borderRadius ?? BorderRadius.circular(16),
      child: BackdropFilter(
        filter: ImageFilter.blur(sigmaX: 20, sigmaY: 20),
        child: Container(
          padding: padding,
          decoration: BoxDecoration(
            color: MiloColors.glassBackground,
            borderRadius: borderRadius ?? BorderRadius.circular(16),
          ),
          child: child,
        ),
      ),
    );
  }
}
