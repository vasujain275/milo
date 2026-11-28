import 'package:material_ui/material_ui.dart';
import 'package:flutter/services.dart';

import 'colors.dart';
import 'typography.dart';

/// Milo App Theme: Cinematic Noir
/// Dark-first design with no borders, tonal layering, and glassmorphism
class MiloTheme {
  static ThemeData get dark => ThemeData(
    useMaterial3: true,
    brightness: Brightness.dark,

    // Colors
    colorScheme: const ColorScheme.dark(
      surface: MiloColors.surface,
      primary: MiloColors.primary,
      onPrimary: MiloColors.onPrimary,
      secondary: MiloColors.primaryDim,
      onSecondary: MiloColors.onSurface,
      error: MiloColors.error,
      onError: MiloColors.onSurface,
      onSurface: MiloColors.onSurface,
      onSurfaceVariant: MiloColors.onSurfaceVariant,
      surfaceContainerLowest: MiloColors.surfaceContainerLowest,
      surfaceContainerLow: MiloColors.surfaceContainerLow,
      surfaceContainer: MiloColors.surfaceContainer,
      surfaceContainerHigh: MiloColors.surfaceContainerHigh,
      surfaceContainerHighest: MiloColors.surfaceContainerHighest,
      outline: MiloColors.outline,
      outlineVariant: MiloColors.outlineVariant,
    ),

    // Typography
    textTheme: MiloTypography.textTheme,

    // Scaffold
    scaffoldBackgroundColor: MiloColors.surface,

    // AppBar - transparent, no elevation
    appBarTheme: const AppBarTheme(
      backgroundColor: Colors.transparent,
      elevation: 0,
      scrolledUnderElevation: 0,
      systemOverlayStyle: SystemUiOverlayStyle.light,
      iconTheme: IconThemeData(color: MiloColors.onSurface),
      titleTextStyle: TextStyle(
        fontFamily: 'Manrope',
        fontSize: 20,
        fontWeight: FontWeight.w600,
        color: MiloColors.onSurface,
      ),
    ),

    // Cards - no borders, tonal layering
    cardTheme: CardThemeData(
      color: MiloColors.surfaceContainerHigh,
      elevation: 0,
      shape: RoundedRectangleBorder(
        borderRadius: BorderRadius.circular(4), // 0.25rem
      ),
      margin: EdgeInsets.zero,
    ),

    // Elevated buttons - primary with glow
    elevatedButtonTheme: ElevatedButtonThemeData(
      style: ElevatedButton.styleFrom(
        backgroundColor: MiloColors.primary,
        foregroundColor: MiloColors.onPrimary,
        elevation: 0,
        padding: const EdgeInsets.symmetric(horizontal: 24, vertical: 16),
        shape: RoundedRectangleBorder(
          borderRadius: BorderRadius.circular(100), // Fully rounded
        ),
        textStyle: const TextStyle(
          fontFamily: 'Inter',
          fontSize: 16,
          fontWeight: FontWeight.w600,
        ),
      ),
    ),

    // Outlined buttons - ghost style
    outlinedButtonTheme: OutlinedButtonThemeData(
      style: OutlinedButton.styleFrom(
        foregroundColor: MiloColors.onSurface,
        side: BorderSide(
          color: MiloColors.outlineVariant.withValues(alpha: 0.2),
        ),
        padding: const EdgeInsets.symmetric(horizontal: 24, vertical: 16),
        shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(100)),
      ),
    ),

    // Text buttons
    textButtonTheme: TextButtonThemeData(
      style: TextButton.styleFrom(
        foregroundColor: MiloColors.primary,
        textStyle: const TextStyle(
          fontFamily: 'Inter',
          fontSize: 14,
          fontWeight: FontWeight.w500,
          letterSpacing: 1.4, // +10%
        ),
      ),
    ),

    // Input decoration - minimalist with bottom border
    inputDecorationTheme: InputDecorationTheme(
      filled: false,
      border: UnderlineInputBorder(
        borderSide: BorderSide(color: MiloColors.outlineVariant, width: 0.5),
      ),
      enabledBorder: UnderlineInputBorder(
        borderSide: BorderSide(color: MiloColors.outlineVariant, width: 0.5),
      ),
      focusedBorder: const UnderlineInputBorder(
        borderSide: BorderSide(color: MiloColors.primary, width: 1),
      ),
      labelStyle: const TextStyle(color: MiloColors.onSurfaceVariant),
      hintStyle: const TextStyle(color: MiloColors.onSurfaceVariant),
    ),

    // Bottom navigation - transparent for custom glass effect
    bottomNavigationBarTheme: const BottomNavigationBarThemeData(
      backgroundColor: Colors.transparent,
      elevation: 0,
      selectedItemColor: MiloColors.primary,
      unselectedItemColor: MiloColors.onSurfaceVariant,
      showSelectedLabels: false,
      showUnselectedLabels: false,
    ),

    // Divider - use spacing not lines
    dividerTheme: const DividerThemeData(color: Colors.transparent, space: 16),

    // Dialog
    dialogTheme: DialogThemeData(
      backgroundColor: MiloColors.surfaceContainerHighest,
      elevation: 0,
      shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(16)),
    ),

    // Bottom sheet
    bottomSheetTheme: const BottomSheetThemeData(
      backgroundColor: MiloColors.surfaceContainerHigh,
      elevation: 0,
      shape: RoundedRectangleBorder(
        borderRadius: BorderRadius.vertical(top: Radius.circular(16)),
      ),
    ),

    // Snackbar
    snackBarTheme: SnackBarThemeData(
      backgroundColor: MiloColors.surfaceContainerHighest,
      contentTextStyle: const TextStyle(
        color: MiloColors.onSurface,
        fontFamily: 'Inter',
      ),
      shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(8)),
      behavior: SnackBarBehavior.floating,
    ),

    // Icon theme
    iconTheme: const IconThemeData(color: MiloColors.onSurface, size: 24),

    // Splash and highlight
    splashColor: MiloColors.primary.withValues(alpha: 0.1),
    highlightColor: MiloColors.primary.withValues(alpha: 0.05),
  );
}
