import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_svg/flutter_svg.dart';
import 'package:flutter_web_auth_2/flutter_web_auth_2.dart';
import 'package:go_router/go_router.dart';
import 'package:milo/app/providers.dart';
import 'package:milo/app/theme/colors.dart';

/// AniList connection screen
/// Used during onboarding (with skip option) or from Profile (with back button)
class AniListConnectionScreen extends ConsumerStatefulWidget {
  const AniListConnectionScreen({super.key, this.fromProfile = false});

  /// Whether this screen was opened from Profile (not onboarding)
  final bool fromProfile;

  @override
  ConsumerState<AniListConnectionScreen> createState() =>
      _AniListConnectionScreenState();
}

class _AniListConnectionScreenState
    extends ConsumerState<AniListConnectionScreen>
    with TickerProviderStateMixin {
  late AnimationController _entranceController;
  late Animation<double> _titleAnimation;
  late Animation<double> _descriptionAnimation;
  late Animation<double> _buttonAnimation;
  late Animation<double> _skipAnimation;

  bool _isConnecting = false;
  bool _isDisconnecting = false;

  @override
  void initState() {
    super.initState();
    _setupAnimations();
  }

  void _setupAnimations() {
    _entranceController = AnimationController(
      vsync: this,
      duration: const Duration(milliseconds: 1200),
    );

    _titleAnimation = CurvedAnimation(
      parent: _entranceController,
      curve: const Interval(0.0, 0.4, curve: Curves.easeOutCubic),
    );

    _descriptionAnimation = CurvedAnimation(
      parent: _entranceController,
      curve: const Interval(0.2, 0.6, curve: Curves.easeOutCubic),
    );

    _buttonAnimation = CurvedAnimation(
      parent: _entranceController,
      curve: const Interval(0.4, 0.8, curve: Curves.easeOutCubic),
    );

    _skipAnimation = CurvedAnimation(
      parent: _entranceController,
      curve: const Interval(0.5, 0.9, curve: Curves.easeOutCubic),
    );

    _entranceController.forward();
  }

  @override
  void dispose() {
    _entranceController.dispose();
    super.dispose();
  }

  Future<void> _connectAniList() async {
    if (_isConnecting) return;

    setState(() {
      _isConnecting = true;
    });

    try {
      final notifier = ref.read(providerConnectionsProvider.notifier);

      // Get OAuth URL from backend
      final authUrl = await notifier.startOAuthFlow('anilist');
      if (authUrl == null) {
        if (mounted) {
          setState(() {
            _isConnecting = false;
          });
        }
        return;
      }

      // Open WebView and get callback URL
      const callbackUrlScheme = 'milo';
      final result = await FlutterWebAuth2.authenticate(
        url: authUrl,
        callbackUrlScheme: callbackUrlScheme,
      );

      // Parse the callback URL to get code and state
      debugPrint('AniList OAuth callback URL: $result');
      final uri = Uri.parse(result);
      final code = uri.queryParameters['code'];
      final state = uri.queryParameters['state'];
      debugPrint('AniList OAuth code: $code, state: $state');

      if (code != null && state != null) {
        await notifier.completeOAuthFlow('anilist', code, state);

        if (mounted) {
          if (widget.fromProfile) {
            // Return to Profile after connection
            context.pop();
          } else {
            // Onboarding flow: mark shown and go to quiz
            await _markProviderConnectionsShown();
            context.go('/quiz');
          }
        }
      } else {
        // Missing code or state - show error
        debugPrint(
          'AniList OAuth missing params - code: $code, state: $state, url: $result',
        );
        if (mounted) {
          ScaffoldMessenger.of(context).showSnackBar(
            const SnackBar(
              content: Text('Connection failed. Please try again.'),
              backgroundColor: Colors.red,
            ),
          );
        }
      }
    } catch (e) {
      // User cancelled or error occurred
      debugPrint('AniList OAuth error: $e');
      if (mounted && e.toString().contains('CANCELED') == false) {
        ScaffoldMessenger.of(context).showSnackBar(
          SnackBar(
            content: Text('Connection error: ${e.toString()}'),
            backgroundColor: Colors.red,
          ),
        );
      }
    } finally {
      if (mounted) {
        setState(() {
          _isConnecting = false;
        });
      }
    }
  }

  Future<void> _skip() async {
    if (widget.fromProfile) {
      // Just go back to Profile
      if (mounted) context.pop();
    } else {
      // Onboarding flow: mark shown and go to quiz
      await _markProviderConnectionsShown();
      if (mounted) context.go('/quiz');
    }
  }

  Future<void> _disconnectAniList() async {
    if (_isDisconnecting) return;

    setState(() {
      _isDisconnecting = true;
    });

    try {
      final notifier = ref.read(providerConnectionsProvider.notifier);
      await notifier.disconnect('anilist');

      if (mounted) {
        // Return to Profile screen after disconnection
        context.pop();
      }
    } catch (e) {
      debugPrint('Failed to disconnect AniList: $e');
      if (mounted) {
        ScaffoldMessenger.of(context).showSnackBar(
          const SnackBar(
            content: Text('Failed to disconnect. Please try again.'),
            backgroundColor: Colors.red,
          ),
        );
      }
    } finally {
      if (mounted) {
        setState(() {
          _isDisconnecting = false;
        });
      }
    }
  }

  Future<void> _markProviderConnectionsShown() async {
    try {
      final apiClient = ref.read(apiClientProvider);
      await apiClient.dio.post('/onboarding/provider-connections-shown');
    } catch (e) {
      debugPrint('Failed to mark provider connections shown: $e');
    }
  }

  @override
  Widget build(BuildContext context) {
    // Check connection status when accessed from Profile
    final isConnected = widget.fromProfile
        ? ref
              .watch(providerConnectionsProvider)
              .maybeWhen(
                data: (state) => state.isConnected('anilist'),
                orElse: () => false,
              )
        : false;

    return Scaffold(
      backgroundColor: MiloColors.surface,
      appBar: widget.fromProfile
          ? AppBar(
              backgroundColor: MiloColors.surface,
              elevation: 0,
              leading: IconButton(
                icon: const Icon(Icons.arrow_back, color: MiloColors.onSurface),
                onPressed: () => context.pop(),
              ),
            )
          : null,
      body: SafeArea(
        child: Padding(
          padding: const EdgeInsets.symmetric(horizontal: 24),
          child: Column(
            children: [
              const Spacer(),

              // Title with animation
              _SlideUpFadeIn(
                animation: _titleAnimation,
                slideOffset: 20,
                child: Text(
                  widget.fromProfile
                      ? (isConnected ? 'AniList Connected' : 'Connect AniList')
                      : 'Want anime recommendations?',
                  style: Theme.of(context).textTheme.headlineSmall?.copyWith(
                    color: MiloColors.onSurface,
                    fontWeight: FontWeight.bold,
                    letterSpacing: 0.5,
                  ),
                  textAlign: TextAlign.center,
                ),
              ),

              const SizedBox(height: 16),

              // Description with animation
              _SlideUpFadeIn(
                animation: _descriptionAnimation,
                slideOffset: 20,
                child: Text(
                  isConnected
                      ? 'Your AniList account is connected. Milo will use your anime history for better recommendations.'
                      : 'Connect your AniList account to get personalized anime suggestions based on your taste.',
                  style: Theme.of(context).textTheme.bodyLarge?.copyWith(
                    color: MiloColors.onSurfaceVariant,
                    height: 1.5,
                  ),
                  textAlign: TextAlign.center,
                ),
              ),

              const SizedBox(height: 48),

              // AniList connection/connected state button with animation
              _SlideUpFadeIn(
                animation: _buttonAnimation,
                slideOffset: 30,
                child: widget.fromProfile && isConnected
                    ? _AniListConnectedState(
                        isDisconnecting: _isDisconnecting,
                        onDisconnect: _disconnectAniList,
                      )
                    : _AniListButton(
                        isConnecting: _isConnecting,
                        onTap: _connectAniList,
                      ),
              ),

              // Skip button only during onboarding
              if (!widget.fromProfile) ...[
                const SizedBox(height: 16),
                _SlideUpFadeIn(
                  animation: _skipAnimation,
                  slideOffset: 20,
                  child: TextButton(
                    onPressed: _isConnecting ? null : _skip,
                    style: TextButton.styleFrom(
                      foregroundColor: MiloColors.onSurfaceVariant,
                      padding: const EdgeInsets.symmetric(
                        horizontal: 24,
                        vertical: 12,
                      ),
                    ),
                    child: const Text(
                      'Skip for now',
                      style: TextStyle(
                        fontSize: 14,
                        fontWeight: FontWeight.w500,
                        letterSpacing: 0.5,
                      ),
                    ),
                  ),
                ),
              ],

              const Spacer(flex: 2),
            ],
          ),
        ),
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

/// AniList connection button with animated states
class _AniListButton extends StatefulWidget {
  final bool isConnecting;
  final VoidCallback onTap;

  const _AniListButton({required this.isConnecting, required this.onTap});

  @override
  State<_AniListButton> createState() => _AniListButtonState();
}

class _AniListButtonState extends State<_AniListButton>
    with SingleTickerProviderStateMixin {
  late AnimationController _pressController;
  late Animation<double> _scaleAnimation;

  @override
  void initState() {
    super.initState();
    _pressController = AnimationController(
      vsync: this,
      duration: const Duration(milliseconds: 150),
    );
    _scaleAnimation = Tween<double>(begin: 1.0, end: 0.96).animate(
      CurvedAnimation(parent: _pressController, curve: Curves.easeOutCubic),
    );
  }

  @override
  void dispose() {
    _pressController.dispose();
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
      animation: _scaleAnimation,
      builder: (context, child) {
        return Transform.scale(scale: _scaleAnimation.value, child: child);
      },
      child: widget.isConnecting
          ? _buildConnectingState()
          : _buildDefaultState(),
    );
  }

  Widget _buildConnectingState() {
    return Container(
      width: double.infinity,
      height: 56,
      decoration: BoxDecoration(
        color: MiloColors.surfaceContainerHigh,
        borderRadius: BorderRadius.circular(12),
        boxShadow: [
          BoxShadow(
            color: const Color(0xFF3DB4F2).withValues(alpha: 0.3),
            blurRadius: 24,
            spreadRadius: 0,
          ),
        ],
      ),
      child: const Row(
        mainAxisAlignment: MainAxisAlignment.center,
        children: [
          SizedBox(
            width: 24,
            height: 24,
            child: CircularProgressIndicator(
              strokeWidth: 2.5,
              color: Color(0xFF3DB4F2),
            ),
          ),
          SizedBox(width: 12),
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
    );
  }

  Widget _buildDefaultState() {
    return GestureDetector(
      onTapDown: _onTapDown,
      onTapUp: _onTapUp,
      onTapCancel: _onTapCancel,
      onTap: widget.onTap,
      child: Container(
        width: double.infinity,
        height: 56,
        decoration: BoxDecoration(
          color: const Color(0xFF3DB4F2),
          borderRadius: BorderRadius.circular(12),
          boxShadow: [
            BoxShadow(
              color: const Color(0xFF3DB4F2).withValues(alpha: 0.3),
              blurRadius: 20,
              spreadRadius: -5,
            ),
          ],
        ),
        child: Row(
          mainAxisAlignment: MainAxisAlignment.center,
          children: [
            SvgPicture.asset(
              'assets/icons/anilist.svg',
              width: 24,
              height: 24,
              colorFilter: const ColorFilter.mode(
                Colors.white,
                BlendMode.srcIn,
              ),
            ),
            const SizedBox(width: 12),
            const Text(
              'Connect AniList',
              style: TextStyle(
                fontFamily: 'Inter',
                fontSize: 16,
                fontWeight: FontWeight.w600,
                color: Colors.white,
              ),
            ),
          ],
        ),
      ),
    );
  }
}

/// Connected state showing success message and disconnect option
class _AniListConnectedState extends StatelessWidget {
  final bool isDisconnecting;
  final VoidCallback onDisconnect;

  const _AniListConnectedState({
    required this.isDisconnecting,
    required this.onDisconnect,
  });

  @override
  Widget build(BuildContext context) {
    return Column(
      children: [
        // Connected indicator
        Container(
          width: double.infinity,
          padding: const EdgeInsets.symmetric(horizontal: 24, vertical: 20),
          decoration: BoxDecoration(
            color: MiloColors.surfaceContainerHigh,
            borderRadius: BorderRadius.circular(12),
            border: Border.all(
              color: MiloColors.success.withValues(alpha: 0.3),
              width: 1,
            ),
          ),
          child: const Row(
            mainAxisAlignment: MainAxisAlignment.center,
            children: [
              Icon(Icons.check_circle, color: MiloColors.success, size: 24),
              SizedBox(width: 12),
              Text(
                'AniList Connected',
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

        const SizedBox(height: 16),

        // Disconnect button
        if (isDisconnecting)
          const SizedBox(
            width: 24,
            height: 24,
            child: CircularProgressIndicator(
              strokeWidth: 2.5,
              color: MiloColors.error,
            ),
          )
        else
          TextButton(
            onPressed: onDisconnect,
            style: TextButton.styleFrom(
              foregroundColor: MiloColors.error,
              padding: const EdgeInsets.symmetric(horizontal: 24, vertical: 12),
            ),
            child: const Text(
              'Disconnect',
              style: TextStyle(
                fontSize: 14,
                fontWeight: FontWeight.w500,
                letterSpacing: 0.5,
              ),
            ),
          ),
      ],
    );
  }
}
