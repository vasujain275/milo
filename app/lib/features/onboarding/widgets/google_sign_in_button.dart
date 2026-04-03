import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import '../../../app/providers.dart';
import '../../../app/theme/colors.dart';

/// Custom Google Sign-In button following Milo design system
/// White background, rounded-full, with blue glow effect
class GoogleSignInButton extends ConsumerWidget {
  const GoogleSignInButton({super.key});

  Future<void> _handleSignIn(BuildContext context, WidgetRef ref) async {
    await ref.read(authProvider.notifier).signInWithGoogle();

    // After successful sign-in, check provider connections and navigate
    if (context.mounted) {
      // Refresh provider connections
      await ref.read(providerConnectionsProvider.notifier).refresh();

      // Get connection state
      final connectionsState = ref.read(providerConnectionsProvider).value;

      // Navigate based on connections - require BOTH providers to skip integrations
      final hasBothConnections =
          connectionsState != null &&
          connectionsState.isConnected('trakt') &&
          connectionsState.isConnected('anilist');

      if (hasBothConnections) {
        context.go('/dashboard');
      } else {
        context.go('/integrations');
      }
    }
  }

  Widget _buildButton(
    BuildContext context,
    WidgetRef ref, {
    required bool isLoading,
  }) {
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
          onTap: isLoading ? null : () => _handleSignIn(context, ref),
          borderRadius: BorderRadius.circular(100),
          child: Container(
            padding: const EdgeInsets.symmetric(horizontal: 24, vertical: 16),
            child: Row(
              mainAxisSize: MainAxisSize.min,
              mainAxisAlignment: MainAxisAlignment.center,
              children: [
                if (isLoading)
                  const SizedBox(
                    width: 24,
                    height: 24,
                    child: CircularProgressIndicator(
                      strokeWidth: 2,
                      color: Color(0xFF1A1A1A),
                    ),
                  )
                else ...[
                  // Google logo
                  Image.network(
                    'https://www.gstatic.com/firebasejs/ui/2.0.0/images/auth/google.svg',
                    width: 24,
                    height: 24,
                    errorBuilder: (context, error, stackTrace) => const Icon(
                      Icons.g_mobiledata,
                      size: 24,
                      color: Color(0xFF1A1A1A),
                    ),
                  ),
                  const SizedBox(width: 12),
                  const Text(
                    'Continue with Google',
                    style: TextStyle(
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
    final authState = ref.watch(authProvider);

    return authState.when(
      data: (state) => state.when(
        initial: () => _buildButton(context, ref, isLoading: false),
        unauthenticated: () => _buildButton(context, ref, isLoading: false),
        loading: () => _buildButton(context, ref, isLoading: true),
        authenticated: (user, accessToken) =>
            const SizedBox.shrink(), // Will navigate away
        error: (message) {
          // Show error snackbar
          WidgetsBinding.instance.addPostFrameCallback((_) {
            ScaffoldMessenger.of(context).showSnackBar(
              SnackBar(
                content: Text(message),
                backgroundColor: Colors.red,
                behavior: SnackBarBehavior.floating,
              ),
            );
          });
          return _buildButton(context, ref, isLoading: false);
        },
      ),
      loading: () => _buildButton(context, ref, isLoading: true),
      error: (error, stackTrace) =>
          _buildButton(context, ref, isLoading: false),
    );
  }
}
