import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_svg/flutter_svg.dart';
import 'package:flutter_web_auth_2/flutter_web_auth_2.dart';
import 'package:go_router/go_router.dart';
import '../../../app/providers.dart';
import '../../../app/theme/colors.dart';
import '../../onboarding/widgets/poster_background.dart';

/// Provider Integrations Screen - Connect AniList and Trakt accounts
/// Cinematic design with smooth staggered animations
class IntegrationsScreen extends ConsumerStatefulWidget {
  const IntegrationsScreen({super.key});

  @override
  ConsumerState<IntegrationsScreen> createState() => _IntegrationsScreenState();
}

class _IntegrationsScreenState extends ConsumerState<IntegrationsScreen>
    with TickerProviderStateMixin {
  // Staggered entrance animation controller
  late AnimationController _entranceController;
  late Animation<double> _wordmarkAnimation;
  late Animation<double> _traktButtonAnimation;
  late Animation<double> _anilistButtonAnimation;
  late Animation<double> _footerAnimation;

  @override
  void initState() {
    super.initState();
    _setupEntranceAnimations();
  }

  void _setupEntranceAnimations() {
    _entranceController = AnimationController(
      vsync: this,
      duration: const Duration(milliseconds: 1200),
    );

    // Staggered intervals for each element
    _wordmarkAnimation = CurvedAnimation(
      parent: _entranceController,
      curve: const Interval(0.0, 0.4, curve: Curves.easeOutCubic),
    );

    _traktButtonAnimation = CurvedAnimation(
      parent: _entranceController,
      curve: const Interval(0.2, 0.6, curve: Curves.easeOutCubic),
    );

    _anilistButtonAnimation = CurvedAnimation(
      parent: _entranceController,
      curve: const Interval(0.35, 0.75, curve: Curves.easeOutCubic),
    );

    _footerAnimation = CurvedAnimation(
      parent: _entranceController,
      curve: const Interval(0.5, 0.9, curve: Curves.easeOutCubic),
    );

    // Start the entrance animation
    _entranceController.forward();
  }

  @override
  void dispose() {
    _entranceController.dispose();
    super.dispose();
  }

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
                  // Top spacing + Wordmark with animation
                  const SizedBox(height: 32),
                  _SlideUpFadeIn(
                    animation: _wordmarkAnimation,
                    slideOffset: 20,
                    child: const _MiloWordmark(),
                  ),

                  // Flexible spacer pushes buttons to center
                  const Spacer(),

                  // Provider buttons (centered) with staggered animations
                  ConstrainedBox(
                    constraints: const BoxConstraints(maxWidth: 384),
                    child: Column(
                      mainAxisSize: MainAxisSize.min,
                      children: [
                        // Trakt button
                        _SlideUpFadeIn(
                          animation: _traktButtonAnimation,
                          slideOffset: 30,
                          child: _ProviderButton(
                            label: 'Connect Trakt',
                            svgAsset: 'assets/icons/trakt.svg',
                            backgroundColor: const Color(0xFFA855F7),
                            isConnected: isTraktConnected,
                            isConnecting: connectingProvider == 'trakt',
                            onTap: () => _connectProvider('trakt'),
                          ),
                        ),
                        const SizedBox(height: 16),
                        // AniList button
                        _SlideUpFadeIn(
                          animation: _anilistButtonAnimation,
                          slideOffset: 30,
                          child: _ProviderButton(
                            label: 'Connect AniList',
                            svgAsset: 'assets/icons/anilist.svg',
                            backgroundColor: const Color(0xFF3DB4F2),
                            isConnected: isAnilistConnected,
                            isConnecting: connectingProvider == 'anilist',
                            onTap: () => _connectProvider('anilist'),
                          ),
                        ),
                      ],
                    ),
                  ),

                  // Flexible spacer
                  const Spacer(),

                  // Footer: Skip button + Fine print with animation
                  _SlideUpFadeIn(
                    animation: _footerAnimation,
                    slideOffset: 20,
                    child: Column(
                      children: [
                        _SkipButton(onTap: _skip),
                        const SizedBox(height: 40),
                        const _FinePrint(),
                      ],
                    ),
                  ),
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

/// Reusable slide-up + fade-in animation widget
class _SlideUpFadeIn extends StatelessWidget {
  final Animation<double> animation;
  final double slideOffset;
  final Widget child;

  const _SlideUpFadeIn({
    required this.animation,
    required this.slideOffset,
    required this.child,
  });

  @override
  Widget build(BuildContext context) {
    return AnimatedBuilder(
      animation: animation,
      builder: (context, child) {
        return Opacity(
          opacity: animation.value,
          child: Transform.translate(
            offset: Offset(0, slideOffset * (1 - animation.value)),
            child: child,
          ),
        );
      },
      child: child,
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

/// Branded provider button with smooth state transitions and press animation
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
    with TickerProviderStateMixin {
  // Press animation
  late AnimationController _pressController;
  late Animation<double> _scaleAnimation;

  // Glow pulse animation
  late AnimationController _glowController;
  late Animation<double> _glowAnimation;

  // Success bounce animation
  late AnimationController _successController;
  late Animation<double> _successScaleAnimation;
  late Animation<double> _checkmarkAnimation;

  bool _wasConnected = false;

  @override
  void initState() {
    super.initState();
    _setupPressAnimation();
    _setupGlowAnimation();
    _setupSuccessAnimation();
    _wasConnected = widget.isConnected;
  }

  void _setupPressAnimation() {
    _pressController = AnimationController(
      vsync: this,
      duration: const Duration(milliseconds: 150),
    );
    _scaleAnimation = Tween<double>(begin: 1.0, end: 0.96).animate(
      CurvedAnimation(parent: _pressController, curve: Curves.easeOutCubic),
    );
  }

  void _setupGlowAnimation() {
    _glowController = AnimationController(
      vsync: this,
      duration: const Duration(milliseconds: 2000),
    );
    _glowAnimation = Tween<double>(begin: 0.2, end: 0.4).animate(
      CurvedAnimation(parent: _glowController, curve: Curves.easeInOut),
    );
    // Only pulse if not connected
    if (!widget.isConnected) {
      _glowController.repeat(reverse: true);
    }
  }

  void _setupSuccessAnimation() {
    _successController = AnimationController(
      vsync: this,
      duration: const Duration(milliseconds: 600),
    );
    _successScaleAnimation = TweenSequence<double>([
      TweenSequenceItem(
        tween: Tween(
          begin: 1.0,
          end: 1.08,
        ).chain(CurveTween(curve: Curves.easeOut)),
        weight: 40,
      ),
      TweenSequenceItem(
        tween: Tween(
          begin: 1.08,
          end: 1.0,
        ).chain(CurveTween(curve: Curves.elasticOut)),
        weight: 60,
      ),
    ]).animate(_successController);

    _checkmarkAnimation = CurvedAnimation(
      parent: _successController,
      curve: const Interval(0.0, 0.6, curve: Curves.elasticOut),
    );
  }

  @override
  void didUpdateWidget(_ProviderButton oldWidget) {
    super.didUpdateWidget(oldWidget);
    // Trigger success animation when connection completes
    if (widget.isConnected && !_wasConnected) {
      _glowController.stop();
      _successController.forward(from: 0);
    }
    _wasConnected = widget.isConnected;

    // Manage glow animation based on state
    if (!widget.isConnected && !widget.isConnecting) {
      if (!_glowController.isAnimating) {
        _glowController.repeat(reverse: true);
      }
    } else {
      _glowController.stop();
    }
  }

  @override
  void dispose() {
    _pressController.dispose();
    _glowController.dispose();
    _successController.dispose();
    super.dispose();
  }

  void _onTapDown(TapDownDetails details) {
    _pressController.forward();
  }

  void _onTapUp(TapUpDetails details) {
    _pressController.reverse();
  }

  void _onTapCancel() {
    _pressController.reverse();
  }

  @override
  Widget build(BuildContext context) {
    return AnimatedBuilder(
      animation: Listenable.merge([
        _scaleAnimation,
        _glowAnimation,
        _successScaleAnimation,
      ]),
      builder: (context, child) {
        final scale = widget.isConnected
            ? _successScaleAnimation.value
            : _scaleAnimation.value;

        return Transform.scale(scale: scale, child: _buildButtonContent());
      },
    );
  }

  Widget _buildButtonContent() {
    // Connected state with animated checkmark
    if (widget.isConnected) {
      return AnimatedBuilder(
        animation: _checkmarkAnimation,
        builder: (context, _) {
          return Container(
            height: 60,
            decoration: BoxDecoration(
              color: MiloColors.success.withValues(alpha: 0.15),
              borderRadius: BorderRadius.circular(100),
            ),
            child: Padding(
              padding: const EdgeInsets.symmetric(horizontal: 24),
              child: Row(
                mainAxisAlignment: MainAxisAlignment.center,
                children: [
                  Transform.scale(
                    scale: _checkmarkAnimation.value,
                    child: Icon(
                      Icons.check_circle,
                      color: MiloColors.success,
                      size: 24,
                    ),
                  ),
                  const SizedBox(width: 14),
                  Text(
                    '${widget.label.replaceFirst('Connect ', '')} Connected',
                    style: TextStyle(
                      fontFamily: 'Inter',
                      fontSize: 16,
                      fontWeight: FontWeight.w600,
                      color: MiloColors.success,
                    ),
                  ),
                ],
              ),
            ),
          );
        },
      );
    }

    // Connecting state with spinner
    if (widget.isConnecting) {
      return Container(
        height: 60,
        decoration: BoxDecoration(
          color: MiloColors.surfaceContainerHigh,
          borderRadius: BorderRadius.circular(100),
          boxShadow: [
            BoxShadow(
              color: widget.backgroundColor.withValues(alpha: 0.3),
              blurRadius: 24,
              spreadRadius: 0,
            ),
          ],
        ),
        child: Padding(
          padding: const EdgeInsets.symmetric(horizontal: 24),
          child: Row(
            mainAxisAlignment: MainAxisAlignment.center,
            children: [
              SizedBox(
                width: 22,
                height: 22,
                child: CircularProgressIndicator(
                  strokeWidth: 2.5,
                  color: widget.backgroundColor,
                ),
              ),
              const SizedBox(width: 14),
              Text(
                'Connecting...',
                style: TextStyle(
                  fontFamily: 'Inter',
                  fontSize: 16,
                  fontWeight: FontWeight.w600,
                  color: MiloColors.onSurface,
                ),
              ),
            ],
          ),
        ),
      );
    }

    // Default state with animated glow
    return GestureDetector(
      onTapDown: _onTapDown,
      onTapUp: _onTapUp,
      onTapCancel: _onTapCancel,
      onTap: widget.onTap,
      child: Container(
        height: 60,
        decoration: BoxDecoration(
          color: MiloColors.surfaceContainerHigh,
          borderRadius: BorderRadius.circular(100),
          boxShadow: [
            BoxShadow(
              color: widget.backgroundColor.withValues(
                alpha: _glowAnimation.value,
              ),
              blurRadius: 24,
              spreadRadius: 0,
            ),
          ],
        ),
        child: Padding(
          padding: const EdgeInsets.symmetric(horizontal: 24),
          child: Row(
            mainAxisAlignment: MainAxisAlignment.center,
            children: [
              SvgPicture.asset(
                widget.svgAsset,
                width: 22,
                height: 22,
                colorFilter: ColorFilter.mode(
                  widget.backgroundColor,
                  BlendMode.srcIn,
                ),
              ),
              const SizedBox(width: 14),
              Text(
                widget.label,
                style: TextStyle(
                  fontFamily: 'Inter',
                  fontSize: 16,
                  fontWeight: FontWeight.w600,
                  color: MiloColors.onSurface,
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }
}

/// Skip button with hover effect
class _SkipButton extends StatefulWidget {
  final VoidCallback onTap;

  const _SkipButton({required this.onTap});

  @override
  State<_SkipButton> createState() => _SkipButtonState();
}

class _SkipButtonState extends State<_SkipButton>
    with SingleTickerProviderStateMixin {
  late AnimationController _controller;
  late Animation<double> _opacityAnimation;

  @override
  void initState() {
    super.initState();
    _controller = AnimationController(
      vsync: this,
      duration: const Duration(milliseconds: 150),
    );
    _opacityAnimation = Tween<double>(
      begin: 0.6,
      end: 1.0,
    ).animate(CurvedAnimation(parent: _controller, curve: Curves.easeOut));
  }

  @override
  void dispose() {
    _controller.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    return GestureDetector(
      onTapDown: (_) => _controller.forward(),
      onTapUp: (_) => _controller.reverse(),
      onTapCancel: () => _controller.reverse(),
      onTap: widget.onTap,
      child: AnimatedBuilder(
        animation: _opacityAnimation,
        builder: (context, child) {
          return Opacity(opacity: _opacityAnimation.value, child: child);
        },
        child: Padding(
          padding: const EdgeInsets.symmetric(vertical: 12, horizontal: 24),
          child: Text(
            'SKIP',
            style: TextStyle(
              fontFamily: 'Inter',
              fontSize: 12,
              fontWeight: FontWeight.w500,
              color: MiloColors.onSurfaceVariant,
              letterSpacing: 2.0,
            ),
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
