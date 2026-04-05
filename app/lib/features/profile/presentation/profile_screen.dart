import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_svg/flutter_svg.dart';
import 'package:go_router/go_router.dart';
import 'package:milo/app/providers.dart';
import 'package:milo/app/theme/colors.dart';
import 'package:milo/core/auth/auth_state.dart';

/// Profile screen with provider connections and settings
class ProfileScreen extends ConsumerWidget {
  const ProfileScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final authState = ref.watch(authProvider);
    final connectionsAsync = ref.watch(providerConnectionsProvider);

    return Scaffold(
      backgroundColor: MiloColors.surface,
      body: SafeArea(
        child: CustomScrollView(
          slivers: [
            // Header
            SliverToBoxAdapter(
              child: Padding(
                padding: const EdgeInsets.fromLTRB(24, 32, 24, 24),
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      'Profile',
                      style: TextStyle(
                        fontFamily: 'Manrope',
                        fontSize: 28,
                        fontWeight: FontWeight.w700,
                        color: MiloColors.onSurface,
                        letterSpacing: -0.5,
                      ),
                    ),
                    const SizedBox(height: 8),
                    authState.when(
                      data: (auth) => auth is Authenticated
                          ? Text(
                              auth.user.email ?? 'Signed in',
                              style: TextStyle(
                                fontFamily: 'Inter',
                                fontSize: 14,
                                color: MiloColors.onSurfaceVariant,
                              ),
                            )
                          : const SizedBox.shrink(),
                      loading: () => const SizedBox.shrink(),
                      error: (_, _) => const SizedBox.shrink(),
                    ),
                  ],
                ),
              ),
            ),

            // Connected Services Section
            SliverToBoxAdapter(
              child: Padding(
                padding: const EdgeInsets.fromLTRB(24, 16, 24, 12),
                child: Text(
                  'CONNECTED SERVICES',
                  style: TextStyle(
                    fontFamily: 'Inter',
                    fontSize: 11,
                    fontWeight: FontWeight.w600,
                    color: MiloColors.onSurfaceVariant,
                    letterSpacing: 1.5,
                  ),
                ),
              ),
            ),

            // Provider Cards
            SliverToBoxAdapter(
              child: connectionsAsync.when(
                data: (connections) => Padding(
                  padding: const EdgeInsets.symmetric(horizontal: 24),
                  child: Column(
                    children: [
                      _ProviderCard(
                        name: 'AniList',
                        description: 'Anime watch history & ratings',
                        iconAsset: 'assets/icons/anilist.svg',
                        brandColor: const Color(0xFF3DB4F2),
                        isConnected: connections.isConnected('anilist'),
                        onTap: () =>
                            context.push('/anilist-connect?from=profile'),
                      ),
                      const SizedBox(height: 12),
                      _ProviderCard(
                        name: 'Trakt',
                        description: 'Movies & TV watch history',
                        iconAsset: 'assets/icons/trakt.svg',
                        brandColor: const Color(0xFFA855F7),
                        isConnected: connections.isConnected('trakt'),
                        onTap: () => context.push('/trakt-connect'),
                      ),
                    ],
                  ),
                ),
                loading: () => const Center(
                  child: Padding(
                    padding: EdgeInsets.all(24),
                    child: CircularProgressIndicator(),
                  ),
                ),
                error: (e, _) => Padding(
                  padding: const EdgeInsets.all(24),
                  child: Text(
                    'Failed to load connections',
                    style: TextStyle(color: MiloColors.onSurfaceVariant),
                  ),
                ),
              ),
            ),

            // Account Section
            SliverToBoxAdapter(
              child: Padding(
                padding: const EdgeInsets.fromLTRB(24, 32, 24, 12),
                child: Text(
                  'ACCOUNT',
                  style: TextStyle(
                    fontFamily: 'Inter',
                    fontSize: 11,
                    fontWeight: FontWeight.w600,
                    color: MiloColors.onSurfaceVariant,
                    letterSpacing: 1.5,
                  ),
                ),
              ),
            ),

            // Sign Out Button
            SliverToBoxAdapter(
              child: Padding(
                padding: const EdgeInsets.symmetric(horizontal: 24),
                child: _ActionCard(
                  icon: Icons.logout_rounded,
                  label: 'Sign Out',
                  color: MiloColors.error,
                  onTap: () async {
                    await ref.read(authProvider.notifier).signOut();
                    if (context.mounted) {
                      context.go('/');
                    }
                  },
                ),
              ),
            ),

            // Bottom padding
            const SliverToBoxAdapter(child: SizedBox(height: 100)),
          ],
        ),
      ),
    );
  }
}

/// Provider connection card
class _ProviderCard extends StatelessWidget {
  final String name;
  final String description;
  final String iconAsset;
  final Color brandColor;
  final bool isConnected;
  final VoidCallback onTap;

  const _ProviderCard({
    required this.name,
    required this.description,
    required this.iconAsset,
    required this.brandColor,
    required this.isConnected,
    required this.onTap,
  });

  @override
  Widget build(BuildContext context) {
    return GestureDetector(
      onTap: onTap,
      child: Container(
        padding: const EdgeInsets.all(16),
        decoration: BoxDecoration(
          color: MiloColors.surfaceContainerLow,
          borderRadius: BorderRadius.circular(12),
          border: Border.all(
            color: isConnected
                ? brandColor.withValues(alpha: 0.3)
                : MiloColors.outline.withValues(alpha: 0.1),
            width: 1,
          ),
        ),
        child: Row(
          children: [
            // Icon
            Container(
              width: 44,
              height: 44,
              decoration: BoxDecoration(
                color: brandColor.withValues(alpha: 0.1),
                borderRadius: BorderRadius.circular(10),
              ),
              child: Center(
                child: SvgPicture.asset(
                  iconAsset,
                  width: 24,
                  height: 24,
                  colorFilter: ColorFilter.mode(brandColor, BlendMode.srcIn),
                ),
              ),
            ),
            const SizedBox(width: 14),

            // Text
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(
                    name,
                    style: TextStyle(
                      fontFamily: 'Inter',
                      fontSize: 15,
                      fontWeight: FontWeight.w600,
                      color: MiloColors.onSurface,
                    ),
                  ),
                  const SizedBox(height: 2),
                  Text(
                    description,
                    style: TextStyle(
                      fontFamily: 'Inter',
                      fontSize: 12,
                      color: MiloColors.onSurfaceVariant,
                    ),
                  ),
                ],
              ),
            ),

            // Status
            if (isConnected)
              Container(
                padding: const EdgeInsets.symmetric(
                  horizontal: 10,
                  vertical: 4,
                ),
                decoration: BoxDecoration(
                  color: MiloColors.success.withValues(alpha: 0.1),
                  borderRadius: BorderRadius.circular(100),
                ),
                child: Row(
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    Icon(
                      Icons.check_circle,
                      size: 14,
                      color: MiloColors.success,
                    ),
                    const SizedBox(width: 4),
                    Text(
                      'Connected',
                      style: TextStyle(
                        fontFamily: 'Inter',
                        fontSize: 11,
                        fontWeight: FontWeight.w500,
                        color: MiloColors.success,
                      ),
                    ),
                  ],
                ),
              )
            else
              Icon(
                Icons.chevron_right_rounded,
                color: MiloColors.onSurfaceVariant,
              ),
          ],
        ),
      ),
    );
  }
}

/// Action card for settings actions
class _ActionCard extends StatelessWidget {
  final IconData icon;
  final String label;
  final Color color;
  final VoidCallback onTap;

  const _ActionCard({
    required this.icon,
    required this.label,
    required this.color,
    required this.onTap,
  });

  @override
  Widget build(BuildContext context) {
    return GestureDetector(
      onTap: onTap,
      child: Container(
        padding: const EdgeInsets.all(16),
        decoration: BoxDecoration(
          color: MiloColors.surfaceContainerLow,
          borderRadius: BorderRadius.circular(12),
        ),
        child: Row(
          children: [
            Icon(icon, color: color, size: 22),
            const SizedBox(width: 14),
            Text(
              label,
              style: TextStyle(
                fontFamily: 'Inter',
                fontSize: 15,
                fontWeight: FontWeight.w500,
                color: color,
              ),
            ),
          ],
        ),
      ),
    );
  }
}
