import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_svg/flutter_svg.dart';
import 'package:flutter_web_auth_2/flutter_web_auth_2.dart';
import 'package:go_router/go_router.dart';
import '../../../app/providers.dart';
import '../../../app/theme/colors.dart';
import '../../onboarding/widgets/poster_background.dart';

/// Provider Integrations Screen - Connect AniList and Trakt accounts
/// Cinematic design matching Stitch wireframe: minimal layout with branded buttons
class IntegrationsScreen extends ConsumerStatefulWidget {
  const IntegrationsScreen({super.key});

  @override
  ConsumerState<IntegrationsScreen> createState() => _IntegrationsScreenState();
}

class _IntegrationsScreenState extends ConsumerState<IntegrationsScreen> {
  Future<void> _connectProvider(String provider) async {
    final notifier = ref.read(providerConnectionsProvider.notifier);

    // Get OAuth URL from backend
    final authUrl = await notifier.startOAuthFlow(provider);
    if (authUrl == null) return;

    try {
      // Open WebView and get callback URL
      const callbackUrlScheme = 'milo';
      final result = await FlutterWebAuth2.authenticate(
        url: authUrl,
        callbackUrlScheme: callbackUrlScheme,
      );

      // Parse the callback URL to get code and state
      final uri = Uri.parse(result);
      final code = uri.queryParameters['code'];
      final state = uri.queryParameters['state'];

      if (code != null && state != null) {
        await notifier.completeOAuthFlow(provider, code, state);
      }
    } catch (e) {
      // User cancelled or error occurred
      debugPrint('OAuth error: $e');
    }
  }

  void _skip() {
    context.go('/dashboard');
  }

  @override
  Widget build(BuildContext context) {
    final connectionsAsync = ref.watch(providerConnectionsProvider);

    return connectionsAsync.when(
      data: (connectionsState) => _buildContent(connectionsState),
      loading: () => _buildShell(
        child: Center(
          child: CircularProgressIndicator(color: MiloColors.primary),
        ),
      ),
      error: (error, _) => _buildShell(
        child: Center(
          child: Padding(
            padding: const EdgeInsets.all(24),
            child: Text(
              'Failed to load: $error',
              style: TextStyle(
                fontFamily: 'Inter',
                fontSize: 14,
                color: MiloColors.onSurfaceVariant,
              ),
              textAlign: TextAlign.center,
            ),
          ),
        ),
      ),
    );
  }

  Widget _buildShell({required Widget child}) {
    return Scaffold(
      body: Stack(
        fit: StackFit.expand,
        children: [const PosterBackground(), const _CinematicVignette(), child],
      ),
    );
  }

  Widget _buildContent(ProviderConnectionsState connectionsState) {
    final isAnilistConnected = connectionsState.isConnected('anilist');
    final isTraktConnected = connectionsState.isConnected('trakt');
    final connectingProvider = connectionsState.connectingProvider;

    return Scaffold(
      body: Stack(
        fit: StackFit.expand,
        children: [
          // Poster background grid
          const PosterBackground(),

          // Cinematic vignette overlay
          const _CinematicVignette(),

          // Content with spaced layout
          SafeArea(
            child: Padding(
              padding: const EdgeInsets.symmetric(horizontal: 24),
              child: Column(
                children: [
                  // Top spacing + Wordmark
                  const SizedBox(height: 32),
                  const _MiloWordmark(),

                  // Flexible spacer pushes buttons to center
                  const Spacer(),

                  // Provider buttons (centered)
                  ConstrainedBox(
                    constraints: const BoxConstraints(maxWidth: 384),
                    child: Column(
                      mainAxisSize: MainAxisSize.min,
                      children: [
                        // Trakt button
                        _ProviderButton(
                          label: 'Connect Trakt',
                          svgAsset: 'assets/icons/trakt.svg',
                          backgroundColor: const Color(0xFFA855F7),
                          isConnected: isTraktConnected,
                          isConnecting: connectingProvider == 'trakt',
                          onTap: () => _connectProvider('trakt'),
                        ),
                        const SizedBox(height: 16),
                        // AniList button
                        _ProviderButton(
                          label: 'Connect AniList',
                          svgAsset: 'assets/icons/anilist.svg',
                          backgroundColor: const Color(0xFF3DB4F2),
                          isConnected: isAnilistConnected,
                          isConnecting: connectingProvider == 'anilist',
                          onTap: () => _connectProvider('anilist'),
                        ),
                      ],
                    ),
                  ),

                  // Flexible spacer
                  const Spacer(),

                  // Footer: Skip button + Fine print
                  _SkipButton(onTap: _skip),
                  const SizedBox(height: 40),
                  const _FinePrint(),
                  const SizedBox(height: 48),
                ],
              ),
            ),
          ),
        ],
      ),
    );
  }
}

/// Cinematic vignette overlay - gradient from top to bottom
class _CinematicVignette extends StatelessWidget {
  const _CinematicVignette();

  @override
  Widget build(BuildContext context) {
    return Container(
      decoration: const BoxDecoration(
        gradient: LinearGradient(
          begin: Alignment.topCenter,
          end: Alignment.bottomCenter,
          stops: [0.0, 0.5, 1.0],
          colors: [
            Color(0x660E0E0E), // 40% opacity at top
            Color(0xCC0E0E0E), // 80% opacity at middle
            Color(0xFF0E0E0E), // 100% opacity at bottom
          ],
        ),
      ),
    );
  }
}

/// Milo wordmark with dot
class _MiloWordmark extends StatelessWidget {
  const _MiloWordmark();

  @override
  Widget build(BuildContext context) {
    return Row(
      mainAxisAlignment: MainAxisAlignment.center,
      children: [
        const Text(
          'milo',
          style: TextStyle(
            fontFamily: 'Manrope',
            fontSize: 30,
            fontWeight: FontWeight.w700,
            color: Colors.white,
            letterSpacing: 4.5, // 0.15em equivalent
          ),
        ),
        const SizedBox(width: 8),
        Container(
          width: 8,
          height: 8,
          decoration: BoxDecoration(
            color: Colors.grey.withValues(alpha: 0.5),
            shape: BoxShape.circle,
          ),
        ),
      ],
    );
  }
}

/// Branded provider button with press animation
class _ProviderButton extends StatefulWidget {
  final String label;
  final String svgAsset;
  final Color backgroundColor;
  final bool isConnected;
  final bool isConnecting;
  final VoidCallback onTap;

  const _ProviderButton({
    required this.label,
    required this.svgAsset,
    required this.backgroundColor,
    required this.isConnected,
    required this.isConnecting,
    required this.onTap,
  });

  @override
  State<_ProviderButton> createState() => _ProviderButtonState();
}

class _ProviderButtonState extends State<_ProviderButton>
    with SingleTickerProviderStateMixin {
  late AnimationController _controller;
  late Animation<double> _scaleAnimation;

  @override
  void initState() {
    super.initState();
    _controller = AnimationController(
      vsync: this,
      duration: const Duration(milliseconds: 100),
    );
    _scaleAnimation = Tween<double>(
      begin: 1.0,
      end: 0.95,
    ).animate(CurvedAnimation(parent: _controller, curve: Curves.easeInOut));
  }

  @override
  void dispose() {
    _controller.dispose();
    super.dispose();
  }

  void _onTapDown(TapDownDetails details) {
    _controller.forward();
  }

  void _onTapUp(TapUpDetails details) {
    _controller.reverse();
  }

  void _onTapCancel() {
    _controller.reverse();
  }

  @override
  Widget build(BuildContext context) {
    // Connected state
    if (widget.isConnected) {
      return Container(
        height: 60,
        decoration: BoxDecoration(
          color: MiloColors.success.withValues(alpha: 0.15),
          borderRadius: BorderRadius.circular(12),
        ),
        child: Row(
          mainAxisAlignment: MainAxisAlignment.center,
          children: [
            Icon(Icons.check_circle, color: MiloColors.success, size: 24),
            const SizedBox(width: 12),
            Text(
              '${widget.label.replaceFirst('Connect ', '')} Connected',
              style: TextStyle(
                fontFamily: 'Manrope',
                fontSize: 18,
                fontWeight: FontWeight.w700,
                color: MiloColors.success,
                letterSpacing: 0.5,
              ),
            ),
          ],
        ),
      );
    }

    // Connecting state
    if (widget.isConnecting) {
      return Container(
        height: 60,
        decoration: BoxDecoration(
          color: widget.backgroundColor.withValues(alpha: 0.7),
          borderRadius: BorderRadius.circular(12),
          boxShadow: [
            BoxShadow(
              color: widget.backgroundColor.withValues(alpha: 0.1),
              blurRadius: 16,
              offset: const Offset(0, 4),
            ),
          ],
        ),
        child: Row(
          mainAxisAlignment: MainAxisAlignment.center,
          children: [
            SizedBox(
              width: 20,
              height: 20,
              child: CircularProgressIndicator(
                strokeWidth: 2.5,
                color: Colors.white,
              ),
            ),
            const SizedBox(width: 12),
            const Text(
              'Connecting...',
              style: TextStyle(
                fontFamily: 'Manrope',
                fontSize: 18,
                fontWeight: FontWeight.w700,
                color: Colors.white,
                letterSpacing: 0.5,
              ),
            ),
          ],
        ),
      );
    }

    // Default state - interactive button
    return GestureDetector(
      onTapDown: _onTapDown,
      onTapUp: _onTapUp,
      onTapCancel: _onTapCancel,
      onTap: widget.onTap,
      child: AnimatedBuilder(
        animation: _scaleAnimation,
        builder: (context, child) {
          return Transform.scale(scale: _scaleAnimation.value, child: child);
        },
        child: Container(
          height: 60,
          decoration: BoxDecoration(
            color: widget.backgroundColor,
            borderRadius: BorderRadius.circular(12),
            boxShadow: [
              BoxShadow(
                color: widget.backgroundColor.withValues(alpha: 0.1),
                blurRadius: 16,
                offset: const Offset(0, 4),
              ),
            ],
          ),
          child: Row(
            mainAxisAlignment: MainAxisAlignment.center,
            children: [
              SvgPicture.asset(
                widget.svgAsset,
                width: 20,
                height: 20,
                colorFilter: const ColorFilter.mode(
                  Colors.white,
                  BlendMode.srcIn,
                ),
              ),
              const SizedBox(width: 12),
              Text(
                widget.label,
                style: const TextStyle(
                  fontFamily: 'Manrope',
                  fontSize: 18,
                  fontWeight: FontWeight.w700,
                  color: Colors.white,
                  letterSpacing: 0.5,
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }
}

/// Skip button - uppercase, subtle
class _SkipButton extends StatelessWidget {
  final VoidCallback onTap;

  const _SkipButton({required this.onTap});

  @override
  Widget build(BuildContext context) {
    return GestureDetector(
      onTap: onTap,
      child: Padding(
        padding: const EdgeInsets.symmetric(vertical: 12, horizontal: 24),
        child: Text(
          'SKIP',
          style: TextStyle(
            fontFamily: 'Inter',
            fontSize: 12,
            fontWeight: FontWeight.w500,
            color: MiloColors.onSurfaceVariant,
            letterSpacing: 2.0, // tracking-widest
          ),
        ),
      ),
    );
  }
}

/// Fine print disclaimer
class _FinePrint extends StatelessWidget {
  const _FinePrint();

  @override
  Widget build(BuildContext context) {
    return ConstrainedBox(
      constraints: const BoxConstraints(maxWidth: 280),
      child: Text(
        'Milo only reads your watch history. Nothing is posted without your confirmation.',
        style: TextStyle(
          fontFamily: 'Inter',
          fontSize: 11,
          fontWeight: FontWeight.w400,
          color: MiloColors.onSurfaceVariant.withValues(alpha: 0.5),
          height: 1.4,
          letterSpacing: -0.2,
        ),
        textAlign: TextAlign.center,
      ),
    );
  }
}
