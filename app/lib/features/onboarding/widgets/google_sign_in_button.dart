import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_svg/flutter_svg.dart';
import 'package:go_router/go_router.dart';

import '../../../app/providers.dart';
import '../../../app/theme/colors.dart';
import '../../../core/auth/auth_state.dart';
import '../providers/quiz_provider.dart';

/// Custom Google Sign-In button following Milo design system
/// White background, rounded-full, with blue glow effect
class GoogleSignInButton extends ConsumerWidget {
  const GoogleSignInButton({super.key});

  Future<void> _handleSignIn(BuildContext context, WidgetRef ref) async {
    await ref.read(authProvider.notifier).signInWithGoogle();

    if (!context.mounted) return;

    final authState = ref.read(authProvider).valueOrNull;
    if (authState is! Authenticated) return;

    ref.invalidate(onboardingStatusProvider);
    ref.invalidate(providerConnectionsProvider);
    context.go('/splash');
  }

  Widget _buildButton(
    BuildContext context,
    WidgetRef ref, {
    required bool isLoading,
    required bool isContinuing,
    required String label,
  }) {
    final showSpinner = isLoading || isContinuing;

    return Container(
      decoration: BoxDecoration(
        borderRadius: BorderRadius.circular(100),
        boxShadow: [
          BoxShadow(
            color: MiloColors.primaryDim.withValues(alpha: 0.3),
            blurRadius: 16,
            spreadRadius: 0,
          ),
        ],
      ),
      child: Material(
        color: Colors.white,
        borderRadius: BorderRadius.circular(100),
        child: InkWell(
          onTap: (isLoading || isContinuing)
              ? null
              : () => _handleSignIn(context, ref),
          borderRadius: BorderRadius.circular(100),
          child: Container(
            padding: const EdgeInsets.symmetric(horizontal: 24, vertical: 16),
            child: Row(
              mainAxisSize: MainAxisSize.min,
              mainAxisAlignment: MainAxisAlignment.center,
              children: [
                if (showSpinner)
                  const SizedBox(
                    width: 24,
                    height: 24,
                    child: CircularProgressIndicator(
                      strokeWidth: 2,
                      color: Color(0xFF1A1A1A),
                    ),
                  )
                else ...[
                  SvgPicture.asset(
                    'assets/icons/google.svg',
                    width: 24,
                    height: 24,
                    semanticsLabel: 'Google',
                  ),
                  const SizedBox(width: 12),
                ],
                if (!isLoading || isContinuing) ...[
                  if (showSpinner) const SizedBox(width: 12),
                  Text(
                    label,
                    style: const TextStyle(
                      fontFamily: 'Inter',
                      fontSize: 16,
                      fontWeight: FontWeight.w600,
                      color: Color(0xFF1A1A1A),
                    ),
                  ),
                ],
              ],
            ),
          ),
        ),
      ),
    );
  }

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    ref.listen<AsyncValue<AuthState>>(authProvider, (previous, next) {
      final state = next.valueOrNull;
      final previousState = previous?.valueOrNull;
      if (state is AuthError && previousState != state) {
        final messenger = ScaffoldMessenger.maybeOf(context);
        messenger?.hideCurrentSnackBar();
        messenger?.showSnackBar(
          SnackBar(
            content: Text(state.message),
            backgroundColor: MiloColors.error,
            behavior: SnackBarBehavior.floating,
          ),
        );
      }
    });

    final authState = ref.watch(authProvider);

    return authState.when(
      data: (state) => state.when(
        initial: () => _buildButton(
          context,
          ref,
          isLoading: false,
          isContinuing: false,
          label: 'Continue with Google',
        ),
        unauthenticated: () => _buildButton(
          context,
          ref,
          isLoading: false,
          isContinuing: false,
          label: 'Continue with Google',
        ),
        loading: () => _buildButton(
          context,
          ref,
          isLoading: true,
          isContinuing: false,
          label: 'Continue with Google',
        ),
        authenticated: (user, accessToken) => _buildButton(
          context,
          ref,
          isLoading: false,
          isContinuing: true,
          label: 'Continuing...',
        ),
        error: (message) => _buildButton(
          context,
          ref,
          isLoading: false,
          isContinuing: false,
          label: 'Continue with Google',
        ),
      ),
      loading: () => _buildButton(
        context,
        ref,
        isLoading: true,
        isContinuing: false,
        label: 'Continue with Google',
      ),
      error: (error, stackTrace) => _buildButton(
        context,
        ref,
        isLoading: false,
        isContinuing: false,
        label: 'Continue with Google',
      ),
    );
  }
}
