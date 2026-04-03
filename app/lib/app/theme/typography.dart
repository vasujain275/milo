import 'package:flutter/material.dart';
import 'package:google_fonts/google_fonts.dart';
import 'colors.dart';

/// Milo Design System: Editorial Typography
/// Manrope for headlines, Inter for body
abstract final class MiloTypography {
  static TextTheme get textTheme => TextTheme(
    // Display - Manrope with generous tracking
    displayLarge: GoogleFonts.manrope(
      fontSize: 56,
      fontWeight: FontWeight.w700,
      letterSpacing: 5.6, // +10%
      color: MiloColors.onSurface,
    ),
    displayMedium: GoogleFonts.manrope(
      fontSize: 45,
      fontWeight: FontWeight.w600,
      letterSpacing: 4.5,
      color: MiloColors.onSurface,
    ),
    displaySmall: GoogleFonts.manrope(
      fontSize: 36,
      fontWeight: FontWeight.w600,
      letterSpacing: 3.6,
      color: MiloColors.onSurface,
    ),

    // Headlines - Manrope
    headlineLarge: GoogleFonts.manrope(
      fontSize: 32,
      fontWeight: FontWeight.w600,
      letterSpacing: 1.6, // +5%
      color: MiloColors.onSurface,
    ),
    headlineMedium: GoogleFonts.manrope(
      fontSize: 28,
      fontWeight: FontWeight.w600,
      letterSpacing: 1.4,
      color: MiloColors.onSurface,
    ),
    headlineSmall: GoogleFonts.manrope(
      fontSize: 24,
      fontWeight: FontWeight.w500,
      letterSpacing: 1.2,
      color: MiloColors.onSurface,
    ),

    // Titles - Inter
    titleLarge: GoogleFonts.inter(
      fontSize: 22,
      fontWeight: FontWeight.w600,
      color: MiloColors.onSurface,
    ),
    titleMedium: GoogleFonts.inter(
      fontSize: 16,
      fontWeight: FontWeight.w500,
      letterSpacing: 0.15,
      color: MiloColors.onSurface,
    ),
    titleSmall: GoogleFonts.inter(
      fontSize: 14,
      fontWeight: FontWeight.w500,
      letterSpacing: 0.1,
      color: MiloColors.onSurface,
    ),

    // Body - Inter
    bodyLarge: GoogleFonts.inter(
      fontSize: 16,
      fontWeight: FontWeight.w400,
      letterSpacing: 0.5,
      color: MiloColors.onSurface,
    ),
    bodyMedium: GoogleFonts.inter(
      fontSize: 14,
      fontWeight: FontWeight.w400,
      letterSpacing: 0.25,
      color: MiloColors.onSurface,
    ),
    bodySmall: GoogleFonts.inter(
      fontSize: 12,
      fontWeight: FontWeight.w400,
      letterSpacing: 0.4,
      color: MiloColors.onSurfaceVariant,
    ),

    // Labels - Inter
    labelLarge: GoogleFonts.inter(
      fontSize: 14,
      fontWeight: FontWeight.w500,
      letterSpacing: 0.1,
      color: MiloColors.onSurface,
    ),
    labelMedium: GoogleFonts.inter(
      fontSize: 12,
      fontWeight: FontWeight.w500,
      letterSpacing: 0.5,
      color: MiloColors.onSurface,
    ),
    labelSmall: GoogleFonts.inter(
      fontSize: 11,
      fontWeight: FontWeight.w500,
      letterSpacing: 0.5,
      color: MiloColors.onSurfaceVariant,
    ),
  );
}
