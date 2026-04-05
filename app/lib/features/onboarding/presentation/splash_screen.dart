import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:milo/app/theme/colors.dart';
import 'package:milo/app/providers.dart';
import 'package:milo/core/auth/auth_state.dart';
import 'package:milo/features/onboarding/data/quiz_repository.dart';

/// Provider for quiz repository
final quizRepositoryProvider = Provider<QuizRepository>((ref) {
  final apiClient = ref.watch(apiClientProvider);
  return QuizRepository(apiClient);
});

/// Splash Screen - Initial app entry point
/// Checks authentication and onboarding status, then routes accordingly
class SplashScreen extends ConsumerStatefulWidget {
  const SplashScreen({super.key});

  @override
  ConsumerState<SplashScreen> createState() => _SplashScreenState();
}

class _SplashScreenState extends ConsumerState<SplashScreen>
    with TickerProviderStateMixin {
  late AnimationController _animationController;
  late AnimationController _dotController;
  late Animation<double> _fadeAnimation;
  late Animation<double> _scaleAnimation;
  late Animation<double> _dotGlowAnimation;

  @override
  void initState() {
    super.initState();
    _animationController = AnimationController(
      duration: const Duration(milliseconds: 1500),
      vsync: this,
    );

    _dotController = AnimationController(
      duration: const Duration(milliseconds: 1500),
      vsync: this,
    )..repeat(reverse: true);

    _fadeAnimation = Tween<double>(begin: 0.0, end: 1.0).animate(
      CurvedAnimation(
        parent: _animationController,
        curve: const Interval(0.1, 0.8, curve: Curves.easeOut),
      ),
    );

    _scaleAnimation = Tween<double>(begin: 0.9, end: 1.0).animate(
      CurvedAnimation(
        parent: _animationController,
        curve: const Interval(0.0, 1.0, curve: Curves.easeOutCubic),
      ),
    );

    _dotGlowAnimation = Tween<double>(begin: 0.3, end: 1.0).animate(
      CurvedAnimation(parent: _dotController, curve: Curves.easeInOutSine),
    );

    _animationController.forward();
    _checkAuthAndOnboarding();
  }

  Future<void> _checkAuthAndOnboarding() async {
    // Wait for initial animation
    await Future.delayed(const Duration(milliseconds: 2000));

    if (!mounted) return;

    String nextRoute = '/';

    try {
      final authState = await ref.read(authProvider.future);
      if (authState is Authenticated) {
        final quizRepo = ref.read(quizRepositoryProvider);
        final onboardingStatus = await quizRepo.getOnboardingStatus();

        // Check if user has completed the quiz
        if (onboardingStatus.completed) {
          // Quiz completed - go to home
          nextRoute = '/home/chat';
        } else {
          // Quiz not complete - check if provider connections screen was shown
          if (onboardingStatus.providerConnectionsShown) {
            // Provider connections already shown, go to quiz
            nextRoute = '/quiz';
          } else {
            // Show AniList connection screen first
            nextRoute = '/anilist-connect';
          }
        }
      }
    } catch (e) {
      nextRoute = '/';
    }

    if (!mounted) return;

    // Smooth fade out before navigation
    await _animationController.reverse();
    if (!mounted) return;
    context.go(nextRoute);
  }

  @override
  void dispose() {
    _animationController.dispose();
    _dotController.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      backgroundColor: MiloColors.surface,
      body: Center(
        child: AnimatedBuilder(
          animation: Listenable.merge([_animationController, _dotController]),
          builder: (context, child) {
            return FadeTransition(
              opacity: _fadeAnimation,
              child: ScaleTransition(
                scale: _scaleAnimation,
                child: Row(
                  mainAxisAlignment: MainAxisAlignment.center,
                  crossAxisAlignment: CrossAxisAlignment.center,
                  children: [
                    Text(
                      'milo',
                      style: const TextStyle(
                        fontFamily: 'Manrope',
                        fontSize: 56,
                        fontWeight: FontWeight.w700,
                        color: MiloColors.onSurface,
                        letterSpacing: 0.3,
                        height: 1,
                      ),
                    ),
                    const SizedBox(width: 8),
                    Padding(
                      padding: const EdgeInsets.only(top: 8.0),
                      child: Opacity(
                        opacity: _dotGlowAnimation.value,
                        child: Container(
                          width: 10,
                          height: 10,
                          decoration: BoxDecoration(
                            shape: BoxShape.circle,
                            color: const Color(0xFF6B7280),
                            boxShadow: [
                              BoxShadow(
                                color: const Color(0xFF6B7280).withValues(
                                  alpha: 0.5 * _dotGlowAnimation.value,
                                ),
                                blurRadius: 16 * _dotGlowAnimation.value,
                                spreadRadius: 4 * _dotGlowAnimation.value,
                              ),
                            ],
                          ),
                        ),
                      ),
                    ),
                  ],
                ),
              ),
            );
          },
        ),
      ),
    );
  }
}
