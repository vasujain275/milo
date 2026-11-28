import 'package:material_ui/material_ui.dart';

/// Milo Design System: Cinematic Noir Color Palette
abstract final class MiloColors {
  // Core surfaces
  static const Color surface = Color(0xFF0E0E0E);
  static const Color surfaceContainerLowest = Color(0xFF0A0A0A);
  static const Color surfaceContainerLow = Color(0xFF131313);
  static const Color surfaceContainer = Color(0xFF1A1A1A);
  static const Color surfaceContainerHigh = Color(0xFF201F1F);
  static const Color surfaceContainerHighest = Color(0xFF262626);

  // Primary (Electric Blue)
  static const Color primary = Color(0xFF84ADFF);
  static const Color primaryDim = Color(0xFF0070EA);
  static const Color primaryContainer = Color(0xFF1A3A5C);
  static const Color onPrimary = Color(0xFF0E0E0E);

  // Text colors
  static const Color onSurface = Color(0xFFFFFFFF);
  static const Color onSurfaceVariant = Color(0xFFADAAAA);

  // Outline
  static const Color outline = Color(0xFF3D3D3D);
  static const Color outlineVariant = Color(0xFF2A2A2A);

  // States
  static const Color error = Color(0xFFFF6B6B);
  static const Color success = Color(0xFF4ADE80);

  // Glassmorphism
  static Color glassBackground = surfaceContainerLow.withValues(alpha: 0.6);
  static Color glassBackgroundNav = surfaceContainerLow.withValues(alpha: 0.7);

  // Scrim for overlays
  static const Color scrim = Color(0x99000000); // 60% black
}
