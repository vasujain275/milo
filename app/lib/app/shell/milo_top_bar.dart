import 'package:flutter/material.dart';
import 'package:google_fonts/google_fonts.dart';
import '../theme/colors.dart';
import 'connection_indicator.dart';

/// Milo minimal top bar with wordmark and connection status indicator.
///
/// Appears on all main tab screens. Hidden during onboarding, OAuth flows,
/// and full-screen modals.
class MiloTopBar extends StatelessWidget implements PreferredSizeWidget {
  const MiloTopBar({super.key});

  static const double barHeight = 40.0;

  @override
  Size get preferredSize => const Size.fromHeight(barHeight);

  @override
  Widget build(BuildContext context) {
    return Container(
      color: MiloColors.surface,
      child: SafeArea(
        bottom: false,
        child: SizedBox(
          height: barHeight,
          child: Center(
            child: Row(
              mainAxisSize: MainAxisSize.min,
              children: [
                const _MiloWordmark(),
                const SizedBox(width: 6),
                const ConnectionIndicator(),
              ],
            ),
          ),
        ),
      ),
    );
  }
}

class _MiloWordmark extends StatelessWidget {
  const _MiloWordmark();

  @override
  Widget build(BuildContext context) {
    return Semantics(
      label: 'Milo',
      child: Text(
        'milo',
        style: GoogleFonts.manrope(
          fontSize: 22,
          fontWeight: FontWeight.w700,
          color: MiloColors.onSurface,
          letterSpacing: 2.2, // +10% tracking for cinematic flair
        ),
      ),
    );
  }
}
