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
          const PosterBackground(),

          // Scrim gradient overlay
          Container(
            decoration: const BoxDecoration(
              gradient: LinearGradient(
                begin: Alignment.bottomCenter,
                end: Alignment.topCenter,
                stops: [0.0, 0.6],
                colors: [Color(0xFF0E0E0E), Colors.transparent],
              ),
            ),
          ),

          // Content
          SafeArea(
            child: Padding(
              padding: const EdgeInsets.symmetric(horizontal: 32),
              child: Column(
                children: [
                  const Spacer(flex: 3),

                  // Logo
                  Text(
                    'milo',
                    style: TextStyle(
                      fontFamily: 'Manrope',
                      fontSize: 80,
                      fontWeight: FontWeight.w700,
                      color: MiloColors.onSurface,
                      letterSpacing: 4,
                      height: 1,
                    ),
                  ),

                  const SizedBox(height: 16),

                  // Tagline
                  Text(
                    'YOUR CINEMATIC COMPANION',
                    style: TextStyle(
                      fontFamily: 'Inter',
                      fontSize: 12,
                      fontWeight: FontWeight.w500,
                      color: MiloColors.onSurfaceVariant,
                      letterSpacing: 2.4, // 0.2em
                    ),
                  ),

                  const Spacer(flex: 2),

                  // Google Sign-In button
                  const GoogleSignInButton(),

                  const SizedBox(height: 48),

                  // Bouncing arrow indicator
                  const _BouncingArrow(),

                  const SizedBox(height: 32),
                ],
              ),
            ),
          ),
        ],
      ),
    );
  }
}

class _BouncingArrow extends StatefulWidget {
  const _BouncingArrow();

  @override
  State<_BouncingArrow> createState() => _BouncingArrowState();
}

class _BouncingArrowState extends State<_BouncingArrow>
    with SingleTickerProviderStateMixin {
  late AnimationController _controller;
  late Animation<double> _animation;

  @override
  void initState() {
    super.initState();
    _controller = AnimationController(
      duration: const Duration(milliseconds: 1500),
      vsync: this,
    )..repeat(reverse: true);

    _animation = Tween<double>(
      begin: 0,
      end: 8,
    ).animate(CurvedAnimation(parent: _controller, curve: Curves.easeInOut));
  }

  @override
  void dispose() {
    _controller.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    return AnimatedBuilder(
      animation: _animation,
      builder: (context, child) {
        return Transform.translate(
          offset: Offset(0, _animation.value),
          child: Icon(
            Icons.keyboard_arrow_down_rounded,
            color: MiloColors.onSurfaceVariant.withValues(alpha: 0.5),
            size: 32,
          ),
        );
      },
    );
  }
}
