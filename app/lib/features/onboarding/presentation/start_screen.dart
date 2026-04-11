import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import '../widgets/poster_background.dart';
import '../widgets/google_sign_in_button.dart';
import '../../../app/theme/colors.dart';

/// Start Screen - The entry point for new users
/// Features grayscale poster background, logo, and Google Sign-In
class StartScreen extends ConsumerWidget {
  const StartScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    return Scaffold(
      body: Stack(
        fit: StackFit.expand,
        children: [
          // Poster background grid
          Transform.scale(
            scale: 1.15,
            child: Transform.rotate(
              angle: -0.05,
              child: const PosterBackground(),
            ),
          ),

          // Scrim gradient overlay
          Container(
            decoration: BoxDecoration(
              gradient: LinearGradient(
                begin: Alignment.bottomCenter,
                end: Alignment.topCenter,
                stops: const [0.0, 0.5, 0.8],
                colors: [
                  MiloColors.surface.withValues(alpha: 0.95),
                  MiloColors.surface.withValues(alpha: 0.6),
                  Colors.transparent,
                ],
              ),
            ),
          ),

          // Content
          SafeArea(
            child: Padding(
              padding: const EdgeInsets.symmetric(horizontal: 24),
              child: Column(
                children: [
                  const Spacer(flex: 3),

                  // Logo
                  Text(
                    'milo',
                    style: TextStyle(
                      fontFamily: 'Manrope',
                      fontSize: 56,
                      fontWeight: FontWeight.w700,
                      color: MiloColors.onSurface,
                      letterSpacing: 4,
                      height: 1,
                    ),
                  ),

                  const SizedBox(height: 12),

                  // Tagline
                  Text(
                    'YOUR CINEMATIC COMPANION',
                    style: TextStyle(
                      fontFamily: 'Inter',
                      fontSize: 10,
                      fontWeight: FontWeight.w500,
                      color: MiloColors.onSurfaceVariant,
                      letterSpacing: 2.0,
                    ),
                  ),

                  const Spacer(flex: 2),

                  // Google Sign-In button
                  const GoogleSignInButton(),

                  const SizedBox(height: 32),

                  const SizedBox(height: 24),
                ],
              ),
            ),
          ),
        ],
      ),
    );
  }
}
