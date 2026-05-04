import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_svg/flutter_svg.dart';
import 'package:go_router/go_router.dart';
import 'package:milo/app/providers.dart';
import 'package:milo/app/theme/colors.dart';
import '../data/profile_models.dart';

class ProfileScreen extends ConsumerWidget {
  const ProfileScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final profileAsync = ref.watch(profileScreenProvider);
    final connectionsAsync = ref.watch(providerConnectionsProvider);

    return Scaffold(
      backgroundColor: MiloColors.surface,
      body: SafeArea(
        child: RefreshIndicator(
          color: MiloColors.primary,
          onRefresh: () async {
            await ref.read(profileScreenProvider.notifier).refresh();
            await ref.read(providerConnectionsProvider.notifier).refresh();
          },
          child: CustomScrollView(
            physics: const AlwaysScrollableScrollPhysics(),
            slivers: [
              SliverToBoxAdapter(
                child: Padding(
                  padding: const EdgeInsets.fromLTRB(24, 32, 24, 20),
                  child: profileAsync.when(
                    data: (state) {
                      final profile = state.profile;
                      if (profile == null) return const SizedBox.shrink();
                      return Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Text('Profile', style: _titleStyle()),
                          const SizedBox(height: 12),
                          _UserHeader(
                            name: profile.user.name,
                            email: profile.user.email,
                          ),
                          if (state.isStale) ...[
                            const SizedBox(height: 8),
                            Row(
                              children: [
                                Icon(
                                  Icons.cloud_off_outlined,
                                  size: 16,
                                  color: MiloColors.onSurfaceVariant,
                                ),
                                const SizedBox(width: 6),
                                Text(
                                  'Showing cached snapshot',
                                  style: _bodyStyle(
                                    color: MiloColors.onSurfaceVariant,
                                  ),
                                ),
                              ],
                            ),
                          ],
                          if (state.isRefreshing) ...[
                            const SizedBox(height: 12),
                            const LinearProgressIndicator(minHeight: 2),
                          ],
                        ],
                      );
                    },
                    loading: () => Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Text('Profile', style: _titleStyle()),
                        const SizedBox(height: 16),
                        const LinearProgressIndicator(minHeight: 2),
                      ],
                    ),
                    error: (error, _) => Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Text('Profile', style: _titleStyle()),
                        const SizedBox(height: 12),
                        Text(
                          'Failed to load profile',
                          style: _bodyStyle(color: MiloColors.onSurfaceVariant),
                        ),
                        const SizedBox(height: 8),
                        TextButton(
                          onPressed: () => ref
                              .read(profileScreenProvider.notifier)
                              .refresh(),
                          child: const Text('Retry'),
                        ),
                      ],
                    ),
                  ),
                ),
              ),
              SliverToBoxAdapter(
                child: Padding(
                  padding: const EdgeInsets.fromLTRB(24, 48, 24, 16),
                  child: Text('AI MEMORY', style: _sectionStyle()),
                ),
              ),
              SliverToBoxAdapter(
                child: Padding(
                  padding: const EdgeInsets.symmetric(horizontal: 24),
                  child: profileAsync.when(
                    data: (state) =>
                        _AiMemorySection(memory: state.profile?.memory),
                    loading: () => const _SectionCard(
                      child: Padding(
                        padding: EdgeInsets.all(24),
                        child: Center(child: CircularProgressIndicator()),
                      ),
                    ),
                    error: (_, _) => const _SectionCard(
                      child: Padding(
                        padding: EdgeInsets.all(24),
                        child: Text('Memory unavailable'),
                      ),
                    ),
                  ),
                ),
              ),
              SliverToBoxAdapter(
                child: Padding(
                  padding: const EdgeInsets.fromLTRB(24, 48, 24, 16),
                  child: Text('TASTE MEMORY', style: _sectionStyle()),
                ),
              ),
              SliverToBoxAdapter(
                child: Padding(
                  padding: const EdgeInsets.symmetric(horizontal: 24),
                  child: profileAsync.when(
                    data: (state) => _TasteMemorySection(
                      categories:
                          state.profile?.tasteMemory.categories ?? const [],
                    ),
                    loading: () => const _SectionCard(
                      child: Padding(
                        padding: EdgeInsets.all(24),
                        child: Center(child: CircularProgressIndicator()),
                      ),
                    ),
                    error: (_, _) => const _SectionCard(
                      child: Padding(
                        padding: EdgeInsets.all(24),
                        child: Text('Taste memory unavailable'),
                      ),
                    ),
                  ),
                ),
              ),
              SliverToBoxAdapter(
                child: Padding(
                  padding: const EdgeInsets.fromLTRB(24, 48, 24, 16),
                  child: Text('CONNECTED SERVICES', style: _sectionStyle()),
                ),
              ),
              SliverToBoxAdapter(
                child: Padding(
                  padding: const EdgeInsets.symmetric(horizontal: 24),
                  child: connectionsAsync.when(
                    data: (connections) {
                      final profileConnections =
                          profileAsync.valueOrNull?.profile?.providers ??
                          const {};
                      return Column(
                        children: [
                          _ProviderCard(
                            name: 'AniList',
                            description: 'Anime history & ratings',
                            iconAsset: 'assets/icons/anilist.svg',
                            brandColor: const Color(0xFF3DB4F2),
                            isConnected:
                                profileConnections['anilist']?.connected ??
                                connections.isConnected('anilist'),
                            username:
                                profileConnections['anilist']?.username ??
                                connections.connections
                                    .where((c) => c.provider == 'anilist')
                                    .map((c) => c.username)
                                    .firstOrNull,
                            onTap: () =>
                                context.push('/anilist-connect?from=profile'),
                          ),
                          const SizedBox(height: 12),
                          _ProviderCard(
                            name: 'Trakt',
                            description: 'Movies & TV history',
                            iconAsset: 'assets/icons/trakt.svg',
                            brandColor: const Color(0xFFA855F7),
                            isConnected:
                                profileConnections['trakt']?.connected ??
                                connections.isConnected('trakt'),
                            username:
                                profileConnections['trakt']?.username ??
                                connections.connections
                                    .where((c) => c.provider == 'trakt')
                                    .map((c) => c.username)
                                    .firstOrNull,
                            onTap: () => context.push('/trakt-connect'),
                          ),
                        ],
                      );
                    },
                    loading: () => const _SectionCard(
                      child: Padding(
                        padding: EdgeInsets.all(24),
                        child: Center(child: CircularProgressIndicator()),
                      ),
                    ),
                    error: (e, _) => _SectionCard(
                      child: Padding(
                        padding: const EdgeInsets.all(16),
                        child: Text(
                          'Failed to load connections',
                          style: _bodyStyle(color: MiloColors.onSurfaceVariant),
                        ),
                      ),
                    ),
                  ),
                ),
              ),
              SliverToBoxAdapter(
                child: Padding(
                  padding: const EdgeInsets.fromLTRB(24, 48, 24, 16),
                  child: Text('ACCOUNT', style: _sectionStyle()),
                ),
              ),
              SliverToBoxAdapter(
                child: Padding(
                  padding: const EdgeInsets.symmetric(horizontal: 24),
                  child: _SectionCard(
                    child: ListTile(
                      contentPadding: const EdgeInsets.symmetric(horizontal: 8),
                      leading: const Icon(
                        Icons.logout_rounded,
                        color: MiloColors.error,
                      ),
                      title: const Text(
                        'Sign Out',
                        style: TextStyle(color: MiloColors.error),
                      ),
                      onTap: () async {
                        await ref.read(authProvider.notifier).signOut();
                        if (context.mounted) context.go('/');
                      },
                    ),
                  ),
                ),
              ),
              const SliverToBoxAdapter(child: SizedBox(height: 100)),
            ],
          ),
        ),
      ),
    );
  }
}

TextStyle _titleStyle() => const TextStyle(
  fontFamily: 'Manrope',
  fontSize: 28,
  fontWeight: FontWeight.w700,
  color: MiloColors.onSurface,
  letterSpacing: 1.4,
);
TextStyle _sectionStyle() => const TextStyle(
  fontFamily: 'Inter',
  fontSize: 11,
  fontWeight: FontWeight.w600,
  color: MiloColors.onSurfaceVariant,
  letterSpacing: 1.5,
);
TextStyle _bodyStyle({required Color color}) =>
    TextStyle(fontFamily: 'Inter', fontSize: 14, color: color);

class _UserHeader extends StatelessWidget {
  final String name;
  final String? email;
  const _UserHeader({required this.name, required this.email});
  @override
  Widget build(BuildContext context) => Container(
    padding: const EdgeInsets.all(16),
    decoration: BoxDecoration(
      color: MiloColors.surfaceContainerLow,
      borderRadius: BorderRadius.circular(4),
    ),
    child: Row(
      children: [
        CircleAvatar(
          radius: 24,
          backgroundColor: MiloColors.primary.withValues(alpha: 0.16),
          child: Text(
            name.isNotEmpty ? name[0].toUpperCase() : '?',
            style: const TextStyle(
              color: MiloColors.onSurface,
              fontWeight: FontWeight.w700,
            ),
          ),
        ),
        const SizedBox(width: 14),
        Expanded(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(
                name,
                style: const TextStyle(
                  fontFamily: 'Inter',
                  fontSize: 16,
                  fontWeight: FontWeight.w600,
                  color: MiloColors.onSurface,
                ),
              ),
              const SizedBox(height: 4),
              Text(
                email ?? 'Signed in',
                style: const TextStyle(
                  fontFamily: 'Inter',
                  fontSize: 12,
                  color: MiloColors.onSurfaceVariant,
                ),
              ),
            ],
          ),
        ),
      ],
    ),
  );
}

class _SectionCard extends StatelessWidget {
  final Widget child;
  const _SectionCard({required this.child});
  @override
  Widget build(BuildContext context) => Container(
    decoration: BoxDecoration(
      color: MiloColors.surfaceContainerLow,
      borderRadius: BorderRadius.circular(4),
    ),
    child: child,
  );
}

class _TasteMemorySection extends StatelessWidget {
  final List<ProfileTasteCategory> categories;
  const _TasteMemorySection({required this.categories});

  @override
  Widget build(BuildContext context) {
    if (categories.isEmpty) {
      return const _SectionCard(
        child: Padding(
          padding: EdgeInsets.all(16),
          child: Text('No taste memory yet'),
        ),
      );
    }

    final populatedCategories = categories
        .where((category) => category.items.isNotEmpty)
        .toList();
    final totalItems = populatedCategories.fold<int>(
      0,
      (sum, category) => sum + category.items.length,
    );

    return _SectionCard(
      child: Padding(
        padding: const EdgeInsets.all(16),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            if (populatedCategories.isNotEmpty && totalItems > 0) ...[
              const Text(
                'Taste Mix',
                style: TextStyle(
                  fontFamily: 'Inter',
                  fontSize: 14,
                  fontWeight: FontWeight.w600,
                  color: MiloColors.onSurface,
                ),
              ),
              const SizedBox(height: 8),
              Text(
                'See which taste categories shape most of your recommendations.',
                style: TextStyle(
                  fontFamily: 'Inter',
                  fontSize: 12,
                  color: MiloColors.onSurfaceVariant,
                  height: 1.4,
                ),
              ),
              const SizedBox(height: 12),
              ClipRRect(
                borderRadius: BorderRadius.circular(999),
                child: SizedBox(
                  height: 12,
                  child: Row(
                    children: populatedCategories.map((category) {
                      final color = _tasteCategoryColor(category.label);
                      final flex = category.items.length;
                      return Expanded(
                        flex: flex,
                        child: Tooltip(
                          message:
                              '${category.label}: ${category.items.length} signals',
                          child: Container(color: color),
                        ),
                      );
                    }).toList(),
                  ),
                ),
              ),
              const SizedBox(height: 12),
              ...populatedCategories.map((category) {
                final count = category.items.length;
                final share = ((count / totalItems) * 100).round();
                final color = _tasteCategoryColor(category.label);
                return Padding(
                  padding: const EdgeInsets.only(bottom: 8),
                  child: Row(
                    children: [
                      Container(
                        width: 10,
                        height: 10,
                        decoration: BoxDecoration(
                          color: color,
                          borderRadius: BorderRadius.circular(99),
                        ),
                      ),
                      const SizedBox(width: 8),
                      Expanded(
                        child: Text(
                          category.label,
                          style: const TextStyle(
                            fontFamily: 'Inter',
                            fontSize: 13,
                            color: MiloColors.onSurface,
                          ),
                          overflow: TextOverflow.ellipsis,
                        ),
                      ),
                      const SizedBox(width: 12),
                      Text(
                        '$share%',
                        style: const TextStyle(
                          fontFamily: 'Inter',
                          fontSize: 12,
                          fontWeight: FontWeight.w600,
                          color: MiloColors.onSurfaceVariant,
                        ),
                      ),
                    ],
                  ),
                );
              }),
              const SizedBox(height: 20),
            ],
            ...categories.map((category) {
              final label = category.label;
              final items = category.items;
              return Padding(
                padding: const EdgeInsets.only(bottom: 14),
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      label,
                      style: const TextStyle(
                        fontFamily: 'Inter',
                        fontSize: 14,
                        fontWeight: FontWeight.w600,
                        color: MiloColors.onSurface,
                      ),
                    ),
                    const SizedBox(height: 8),
                    if (items.isEmpty)
                      const Text(
                        'No saved signals in this category yet.',
                        style: TextStyle(
                          fontFamily: 'Inter',
                          fontSize: 12,
                          color: MiloColors.onSurfaceVariant,
                        ),
                      )
                    else
                      Wrap(
                        spacing: 8,
                        runSpacing: 8,
                        children: items
                            .map(
                              (item) => Chip(
                                label: Text(item),
                                backgroundColor:
                                    MiloColors.surfaceContainerHigh,
                                labelStyle: const TextStyle(
                                  color: MiloColors.onSurface,
                                  fontSize: 12,
                                ),
                                side: BorderSide.none,
                                padding: EdgeInsets.zero,
                              ),
                            )
                            .toList(),
                      ),
                  ],
                ),
              );
            }),
          ],
        ),
      ),
    );
  }
}

Color _tasteCategoryColor(String label) {
  const palette = [
    MiloColors.primary,
    Color(0xFF8B5CF6),
    Color(0xFF22C55E),
    Color(0xFFF59E0B),
    Color(0xFFEF4444),
    Color(0xFF06B6D4),
  ];
  return palette[label.hashCode.abs() % palette.length];
}

class _AiMemorySection extends ConsumerWidget {
  final ProfileMemoryData? memory;

  const _AiMemorySection({this.memory});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    if (memory == null ||
        (memory!.summaries.isEmpty && memory!.facts.isEmpty)) {
      return const _SectionCard(
        child: Padding(
          padding: EdgeInsets.all(16),
          child: Text('No AI memory yet'),
        ),
      );
    }

    final factsByCategory = <String, List<ProfileMemoryFact>>{};
    for (final fact in memory!.facts) {
      final category = fact.category ?? 'Other';
      factsByCategory.putIfAbsent(category, () => []).add(fact);
    }

    return _SectionCard(
      child: Padding(
        padding: const EdgeInsets.all(16),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            if (memory!.summaries.isNotEmpty) ...[
              const Text(
                'Summary',
                style: TextStyle(
                  fontFamily: 'Inter',
                  fontSize: 14,
                  fontWeight: FontWeight.w600,
                  color: MiloColors.onSurface,
                ),
              ),
              const SizedBox(height: 8),
              ...memory!.summaries.map(
                (s) => Padding(
                  padding: const EdgeInsets.only(bottom: 8),
                  child: Text(
                    s,
                    style: const TextStyle(
                      fontFamily: 'Inter',
                      fontSize: 14,
                      color: MiloColors.onSurfaceVariant,
                    ),
                  ),
                ),
              ),
              const SizedBox(height: 16),
            ],
            if (factsByCategory.isNotEmpty)
              ...factsByCategory.entries.map((entry) {
                final category = entry.key;
                final facts = entry.value;

                return Padding(
                  padding: const EdgeInsets.only(bottom: 16),
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(
                        category,
                        style: const TextStyle(
                          fontFamily: 'Inter',
                          fontSize: 14,
                          fontWeight: FontWeight.w600,
                          color: MiloColors.onSurface,
                        ),
                      ),
                      const SizedBox(height: 8),
                      ...facts.map((fact) => _MemoryFactTile(fact: fact)),
                    ],
                  ),
                );
              }),
          ],
        ),
      ),
    );
  }
}

class _MemoryFactTile extends ConsumerWidget {
  final ProfileMemoryFact fact;

  const _MemoryFactTile({required this.fact});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    Color badgeColor;
    switch (fact.sensitivity) {
      case 'private':
        badgeColor = Colors.orange;
        break;
      case 'sensitive':
        badgeColor = MiloColors.error;
        break;
      case 'normal':
      default:
        badgeColor = MiloColors.primary;
        break;
    }

    return Padding(
      padding: const EdgeInsets.only(bottom: 8),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Container(
            margin: const EdgeInsets.only(top: 4, right: 8),
            width: 8,
            height: 8,
            decoration: BoxDecoration(
              color: badgeColor,
              shape: BoxShape.circle,
            ),
          ),
          Expanded(
            child: Text(
              fact.content,
              style: const TextStyle(
                fontFamily: 'Inter',
                fontSize: 14,
                color: MiloColors.onSurface,
              ),
            ),
          ),
          IconButton(
            icon: const Icon(Icons.delete_outline, size: 18),
            color: MiloColors.onSurfaceVariant,
            padding: EdgeInsets.zero,
            constraints: const BoxConstraints(),
            onPressed: () async {
              final confirm = await showDialog<bool>(
                context: context,
                builder: (context) => AlertDialog(
                  title: const Text('Delete Fact?'),
                  content: Text(
                    'Are you sure you want to delete this fact?\n\n"${fact.content}"',
                  ),
                  actions: [
                    TextButton(
                      onPressed: () => Navigator.pop(context, false),
                      child: const Text('Cancel'),
                    ),
                    TextButton(
                      onPressed: () => Navigator.pop(context, true),
                      style: TextButton.styleFrom(
                        foregroundColor: MiloColors.error,
                      ),
                      child: const Text('Delete'),
                    ),
                  ],
                ),
              );

              if (confirm == true && context.mounted) {
                try {
                  await ref
                      .read(apiClientProvider)
                      .dio
                      .delete(
                        '/profile/memory/facts/${fact.id}',
                        queryParameters: {'confirmed': 'true'},
                      );
                  ref.read(profileScreenProvider.notifier).refresh();
                } catch (e) {
                  if (context.mounted) {
                    ScaffoldMessenger.of(context).showSnackBar(
                      const SnackBar(content: Text('Failed to delete fact')),
                    );
                  }
                }
              }
            },
          ),
        ],
      ),
    );
  }
}

class _ProviderCard extends StatelessWidget {
  final String name;
  final String description;
  final String iconAsset;
  final Color brandColor;
  final bool isConnected;
  final String? username;
  final VoidCallback onTap;
  const _ProviderCard({
    required this.name,
    required this.description,
    required this.iconAsset,
    required this.brandColor,
    required this.isConnected,
    required this.username,
    required this.onTap,
  });
  @override
  Widget build(BuildContext context) => GestureDetector(
    onTap: onTap,
    child: _SectionCard(
      child: ListTile(
        contentPadding: const EdgeInsets.all(16),
        leading: Container(
          width: 44,
          height: 44,
          decoration: BoxDecoration(
            color: brandColor.withValues(alpha: 0.1),
            borderRadius: BorderRadius.circular(4),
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
        title: Text(
          name,
          style: const TextStyle(
            fontFamily: 'Inter',
            fontSize: 15,
            fontWeight: FontWeight.w600,
            color: MiloColors.onSurface,
          ),
        ),
        subtitle: Text(
          isConnected
              ? (username == null ? 'Connected' : 'Connected as @$username')
              : description,
          style: const TextStyle(
            fontFamily: 'Inter',
            fontSize: 12,
            color: MiloColors.onSurfaceVariant,
          ),
        ),
        trailing: Icon(
          isConnected ? Icons.check_circle : Icons.chevron_right_rounded,
          color: isConnected ? MiloColors.success : MiloColors.onSurfaceVariant,
        ),
      ),
    ),
  );
}

extension _FirstOrNull<T> on Iterable<T> {
  T? get firstOrNull => isEmpty ? null : first;
}
