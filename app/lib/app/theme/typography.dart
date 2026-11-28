import 'package:material_ui/material_ui.dart';

import 'colors.dart';

/// Milo Design System: Editorial Typography
/// Manrope for headlines, Inter for body
abstract final class MiloTypography {
  static TextTheme get textTheme => const TextTheme(
    // Display - Manrope with generous tracking
    displayLarge: TextStyle(
      fontFamily: 'Manrope',
      fontSize: 56,
      fontWeight: FontWeight.w700,
      letterSpacing: 5.6, // +10%
      color: MiloColors.onSurface,
    ),
    displayMedium: TextStyle(
      fontFamily: 'Manrope',
      fontSize: 45,
      fontWeight: FontWeight.w600,
      letterSpacing: 4.5,
      color: MiloColors.onSurface,
    ),
    displaySmall: TextStyle(
      fontFamily: 'Manrope',
      fontSize: 36,
      fontWeight: FontWeight.w600,
      letterSpacing: 3.6,
      color: MiloColors.onSurface,
    ),

    // Headlines - Manrope
    headlineLarge: TextStyle(
      fontFamily: 'Manrope',
      fontSize: 32,
      fontWeight: FontWeight.w600,
      letterSpacing: 1.6, // +5%
      color: MiloColors.onSurface,
    ),
    headlineMedium: TextStyle(
      fontFamily: 'Manrope',
      fontSize: 28,
      fontWeight: FontWeight.w600,
      letterSpacing: 1.4,
      color: MiloColors.onSurface,
    ),
    headlineSmall: TextStyle(
      fontFamily: 'Manrope',
      fontSize: 24,
      fontWeight: FontWeight.w500,
      letterSpacing: 1.2,
      color: MiloColors.onSurface,
    ),

    // Titles - Inter
    titleLarge: TextStyle(
      fontFamily: 'Inter',
      fontSize: 22,
      fontWeight: FontWeight.w600,
      color: MiloColors.onSurface,
    ),
    titleMedium: TextStyle(
      fontFamily: 'Inter',
      fontSize: 16,
      fontWeight: FontWeight.w500,
      letterSpacing: 0.15,
      color: MiloColors.onSurface,
    ),
    titleSmall: TextStyle(
      fontFamily: 'Inter',
      fontSize: 14,
      fontWeight: FontWeight.w500,
      letterSpacing: 0.1,
      color: MiloColors.onSurface,
    ),

    // Body - Inter
    bodyLarge: TextStyle(
      fontFamily: 'Inter',
      fontSize: 16,
      fontWeight: FontWeight.w400,
      letterSpacing: 0.5,
      color: MiloColors.onSurface,
    ),
    bodyMedium: TextStyle(
      fontFamily: 'Inter',
      fontSize: 14,
      fontWeight: FontWeight.w400,
      letterSpacing: 0.25,
      color: MiloColors.onSurface,
    ),
    bodySmall: TextStyle(
      fontFamily: 'Inter',
      fontSize: 12,
      fontWeight: FontWeight.w400,
      letterSpacing: 0.4,
      color: MiloColors.onSurfaceVariant,
    ),

    // Labels - Inter
    labelLarge: TextStyle(
      fontFamily: 'Inter',
      fontSize: 14,
      fontWeight: FontWeight.w500,
      letterSpacing: 0.1,
      color: MiloColors.onSurface,
    ),
    labelMedium: TextStyle(
      fontFamily: 'Inter',
      fontSize: 12,
      fontWeight: FontWeight.w500,
      letterSpacing: 0.5,
      color: MiloColors.onSurface,
    ),
    labelSmall: TextStyle(
      fontFamily: 'Inter',
      fontSize: 11,
      fontWeight: FontWeight.w500,
      letterSpacing: 0.5,
      color: MiloColors.onSurfaceVariant,
    ),
  );
}
