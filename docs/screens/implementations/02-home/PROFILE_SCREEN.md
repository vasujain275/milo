# Profile Screen Implementation

**Component:** `ProfileScreen`  
**Location:** `lib/features/profile/presentation/profile_screen.dart`

---

## Design Specification Reference

See [SCREENS.md Section 7: Profile Tab](../../SCREENS.md#7-profile-tab)

---

## Visual Specification

```
┌─────────────────────────────────────────────────────────────┐
│                       MiloTopBar                            │
├─────────────────────────────────────────────────────────────┤
│                                                             │
│   ┌──────────────────────────────────────────────────┐     │
│   │  ●     John Doe                                  │     │
│   │  ↑     john@example.com                          │     │
│   │ avatar  ↑                                        │     │
│   │        user info                                 │     │
│   └──────────────────────────────────────────────────┘     │
│                                                             │
│   What I know about your taste                             │
│   ┌──────────────────────────────────────────────────┐     │
│   │  Genres                                          │     │
│   │  [Action] [Drama] [Sci-Fi] [Psychological]      │     │
│   │                                                  │     │
│   │  Themes                                          │     │
│   │  [Revenge] [Coming-of-age] [Mind-bending]       │     │
│   │                                                  │     │
│   │  Pacing                                          │     │
│   │  [Slow-burn]                                     │     │
│   └──────────────────────────────────────────────────┘     │
│                                                             │
│   Connected accounts                                        │
│   ┌──────────────────────────────────────────────────┐     │
│   │  [AniList]  Connected as @username   Disconnect  │     │
│   │  [Trakt]    Not connected            Connect     │     │
│   └──────────────────────────────────────────────────┘     │
│                                                             │
│   Account                                                   │
│   ┌──────────────────────────────────────────────────┐     │
│   │  ⚙  Settings                                  →  │     │
│   │  ?  Help & Feedback                           →  │     │
│   │  ℹ  About Milo                                →  │     │
│   │  ⎋  Sign Out                                     │     │
│   └──────────────────────────────────────────────────┘     │
│                                                             │
│                    Milo v0.1.0                              │
│                                                             │
├─────────────────────────────────────────────────────────────┤
│                   Bottom Navigation                         │
└─────────────────────────────────────────────────────────────┘
```

---

## Component Structure

```
ProfileScreen (ConsumerStatefulWidget)
└── Scaffold
    └── CustomScrollView
        ├── SliverToBoxAdapter (UserHeader)
        │   └── Container
        │       └── Row
        │           ├── CircleAvatar (profile picture)
        │           └── Column
        │               ├── Text (name)
        │               └── Text (email)
        │
        ├── SliverPadding (section gap)
        │
        ├── SliverToBoxAdapter (TasteMemorySection)
        │   ├── _SectionHeader
        │   └── Column (category cards)
        │       └── _CategoryCard[]
        │           ├── _CategoryHeader
        │           └── Wrap (preference chips)
        │               └── _PreferenceChip[]
        │
        ├── SliverPadding (section gap)
        │
        ├── SliverToBoxAdapter (ConnectedProvidersSection)
        │   ├── _SectionHeader
        │   └── Container
        │       └── Column
        │           └── _ProviderRow[]
        │               ├── Image (logo)
        │               ├── Column (name + status)
        │               └── TextButton (action)
        │
        ├── SliverPadding (section gap)
        │
        ├── SliverToBoxAdapter (AccountSection)
        │   ├── _SectionHeader
        │   └── Container
        │       └── Column
        │           ├── _MenuItem (Settings)
        │           ├── _MenuItem (Help & Feedback)
        │           ├── _MenuItem (About Milo)
        │           └── _MenuItem (Sign Out)
        │
        └── SliverToBoxAdapter (AppVersionFooter)
            └── Center
                └── Text (version)
```

---

## Data Models

### 1. User Profile Model

```dart
/// User profile information displayed in header
@freezed
class UserProfile with _$UserProfile {
  const factory UserProfile({
    required String id,
    required String name,
    required String email,
    String? avatarUrl,
    DateTime? createdAt,
  }) = _UserProfile;

  factory UserProfile.fromJson(Map<String, dynamic> json) =>
      _$UserProfileFromJson(json);
}
```

### 2. Taste Memory Model

```dart
/// Category types for taste preferences
enum TasteCategory {
  genres,
  themes,
  pacing,
  creators,
  dislikes;

  String get displayName => switch (this) {
        genres => 'Genres',
        themes => 'Themes',
        pacing => 'Pacing',
        creators => 'Creators',
        dislikes => 'Dislikes',
      };
}

/// Confidence level for a preference
enum PreferenceConfidence {
  high,
  medium,
  low;

  /// Opacity value for chip rendering
  double get opacity => switch (this) {
        high => 1.0,
        medium => 0.7,
        low => 0.4,
      };
}

/// Individual preference within a category
@freezed
class TastePreference with _$TastePreference {
  const factory TastePreference({
    required String id,
    required String label,
    required TasteCategory category,
    required PreferenceConfidence confidence,
    DateTime? learnedAt,
  }) = _TastePreference;

  factory TastePreference.fromJson(Map<String, dynamic> json) =>
      _$TastePreferenceFromJson(json);
}

/// Complete taste memory for the user
@freezed
class TasteMemory with _$TasteMemory {
  const factory TasteMemory({
    required List<TastePreference> preferences,
    DateTime? lastUpdated,
    bool? canRetakeQuiz,
  }) = _TasteMemory;

  factory TasteMemory.fromJson(Map<String, dynamic> json) =>
      _$TasteMemoryFromJson(json);

  const TasteMemory._();

  /// Get preferences grouped by category
  Map<TasteCategory, List<TastePreference>> get byCategory {
    final map = <TasteCategory, List<TastePreference>>{};
    for (final category in TasteCategory.values) {
      map[category] = preferences
          .where((p) => p.category == category)
          .toList();
    }
    return map;
  }
}
```

### 3. Connected Provider Model

```dart
/// Provider types that can be connected
enum ProviderType {
  anilist,
  trakt;

  String get displayName => switch (this) {
        anilist => 'AniList',
        trakt => 'Trakt',
      };

  String get logoAsset => switch (this) {
        anilist => 'assets/logos/anilist.png',
        trakt => 'assets/logos/trakt.png',
      };
}

/// Connection status for a provider
enum ProviderConnectionStatus {
  connected,
  notConnected,
  syncing,
  error;
}

/// Connected provider account information
@freezed
class ConnectedProvider with _$ConnectedProvider {
  const factory ConnectedProvider({
    required ProviderType type,
    required ProviderConnectionStatus status,
    String? username,
    DateTime? lastSyncedAt,
    String? errorMessage,
  }) = _ConnectedProvider;

  factory ConnectedProvider.fromJson(Map<String, dynamic> json) =>
      _$ConnectedProviderFromJson(json);

  const ConnectedProvider._();

  /// Status text to display
  String get statusText => switch (status) {
        ProviderConnectionStatus.connected when username != null =>
          'Connected as @$username',
        ProviderConnectionStatus.connected => 'Connected',
        ProviderConnectionStatus.notConnected => 'Not connected',
        ProviderConnectionStatus.syncing => 'Syncing...',
        ProviderConnectionStatus.error => errorMessage ?? 'Connection error',
      };

  /// Whether disconnect action should be shown
  bool get canDisconnect => status == ProviderConnectionStatus.connected;

  /// Whether connect action should be shown
  bool get canConnect => status == ProviderConnectionStatus.notConnected;

  /// Last sync time in relative format
  String? get lastSyncRelative {
    if (lastSyncedAt == null) return null;
    final now = DateTime.now();
    final difference = now.difference(lastSyncedAt!);

    if (difference.inMinutes < 1) {
      return 'Last synced just now';
    } else if (difference.inHours < 1) {
      return 'Last synced ${difference.inMinutes}m ago';
    } else if (difference.inDays < 1) {
      return 'Last synced ${difference.inHours}h ago';
    } else {
      return 'Last synced ${difference.inDays}d ago';
    }
  }
}
```

---

## State Management

### Profile State Provider

```dart
/// State for the profile screen
@freezed
class ProfileState with _$ProfileState {
  const factory ProfileState({
    required UserProfile profile,
    required TasteMemory tasteMemory,
    required List<ConnectedProvider> providers,
    @Default(false) bool isLoading,
    String? error,
  }) = _ProfileState;
}

/// Provider for profile screen state
@riverpod
class ProfileScreenState extends _$ProfileScreenState {
  @override
  Future<ProfileState> build() async {
    // Load all profile data in parallel
    final results = await Future.wait([
      _loadUserProfile(),
      _loadTasteMemory(),
      _loadConnectedProviders(),
    ]);

    return ProfileState(
      profile: results[0] as UserProfile,
      tasteMemory: results[1] as TasteMemory,
      providers: results[2] as List<ConnectedProvider>,
    );
  }

  Future<UserProfile> _loadUserProfile() async {
    // TODO: Fetch from API
    return const UserProfile(
      id: '1',
      name: 'John Doe',
      email: 'john@example.com',
    );
  }

  Future<TasteMemory> _loadTasteMemory() async {
    // TODO: Fetch from API
    return const TasteMemory(preferences: []);
  }

  Future<List<ConnectedProvider>> _loadConnectedProviders() async {
    // TODO: Fetch from API
    return [
      const ConnectedProvider(
        type: ProviderType.anilist,
        status: ProviderConnectionStatus.notConnected,
      ),
      const ConnectedProvider(
        type: ProviderType.trakt,
        status: ProviderConnectionStatus.notConnected,
      ),
    ];
  }

  /// Refresh all profile data
  Future<void> refresh() async {
    state = const AsyncValue.loading();
    state = await AsyncValue.guard(() => build());
  }

  /// Connect to a provider (starts OAuth flow)
  Future<void> connectProvider(ProviderType type) async {
    // TODO: Implement OAuth flow
    // 1. Open OAuth WebView
    // 2. Handle callback
    // 3. Exchange code for token
    // 4. Update provider status
    await refresh();
  }

  /// Disconnect from a provider
  Future<void> disconnectProvider(ProviderType type) async {
    // TODO: Call API to disconnect
    await refresh();
  }

  /// Sign out the user
  Future<void> signOut() async {
    // TODO: Clear auth tokens
    // TODO: Navigate to start screen
  }

  /// Navigate to retake taste quiz
  void retakeTasteQuiz() {
    // TODO: Navigate to quiz
  }
}
```

---

## Component Implementations

### 1. Main Screen — `ProfileScreen`

```dart
/// Profile screen showing user info, taste memory, and settings
class ProfileScreen extends ConsumerStatefulWidget {
  const ProfileScreen({super.key});

  @override
  ConsumerState<ProfileScreen> createState() => _ProfileScreenState();
}

class _ProfileScreenState extends ConsumerState<ProfileScreen> {
  @override
  Widget build(BuildContext context) {
    final profileState = ref.watch(profileScreenStateProvider);

    return Scaffold(
      backgroundColor: MiloColors.surface,
      body: RefreshIndicator(
        onRefresh: () async {
          await ref.read(profileScreenStateProvider.notifier).refresh();
        },
        child: profileState.when(
          data: (state) => _buildContent(state),
          loading: () => const Center(
            child: CircularProgressIndicator(
              color: MiloColors.primary,
            ),
          ),
          error: (error, stack) => _buildError(error),
        ),
      ),
    );
  }

  Widget _buildContent(ProfileState state) {
    return CustomScrollView(
      slivers: [
        // User Header
        SliverToBoxAdapter(
          child: _UserHeader(profile: state.profile),
        ),

        // Gap before sections
        const SliverPadding(padding: EdgeInsets.only(top: 24)),

        // Taste Memory Section
        SliverToBoxAdapter(
          child: _TasteMemorySection(tasteMemory: state.tasteMemory),
        ),

        // Gap between sections
        const SliverPadding(padding: EdgeInsets.only(top: 32)),

        // Connected Providers Section
        SliverToBoxAdapter(
          child: _ConnectedProvidersSection(providers: state.providers),
        ),

        // Gap between sections
        const SliverPadding(padding: EdgeInsets.only(top: 32)),

        // Account Section
        const SliverToBoxAdapter(
          child: _AccountSection(),
        ),

        // Gap before footer
        const SliverPadding(padding: EdgeInsets.only(top: 32)),

        // App Version Footer
        const SliverToBoxAdapter(
          child: _AppVersionFooter(),
        ),

        // Bottom padding for safe area
        const SliverPadding(padding: EdgeInsets.only(bottom: 24)),
      ],
    );
  }

  Widget _buildError(Object error) {
    return Center(
      child: Column(
        mainAxisAlignment: MainAxisAlignment.center,
        children: [
          Text(
            'Failed to load profile',
            style: GoogleFonts.inter(
              fontSize: 16,
              color: MiloColors.onSurface,
            ),
          ),
          const SizedBox(height: 16),
          TextButton(
            onPressed: () {
              ref.read(profileScreenStateProvider.notifier).refresh();
            },
            child: Text(
              'Retry',
              style: GoogleFonts.inter(
                fontSize: 14,
                color: MiloColors.primary,
              ),
            ),
          ),
        ],
      ),
    );
  }
}
```

### 2. User Header — `_UserHeader`

```dart
/// Header displaying user avatar, name, and email
class _UserHeader extends StatelessWidget {
  const _UserHeader({required this.profile});

  final UserProfile profile;

  @override
  Widget build(BuildContext context) {
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 16),
      color: MiloColors.surfaceContainerLow,
      child: Row(
        children: [
          // Avatar
          CircleAvatar(
            radius: 24,
            backgroundColor: MiloColors.surfaceContainerHigh,
            backgroundImage:
                profile.avatarUrl != null ? NetworkImage(profile.avatarUrl!) : null,
            child: profile.avatarUrl == null
                ? Text(
                    _getInitials(profile.name),
                    style: GoogleFonts.inter(
                      fontSize: 18,
                      fontWeight: FontWeight.w600,
                      color: MiloColors.onSurface,
                    ),
                  )
                : null,
          ),
          const SizedBox(width: 16),

          // Name and Email
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  profile.name,
                  style: GoogleFonts.inter(
                    fontSize: 18,
                    fontWeight: FontWeight.w600,
                    color: MiloColors.onSurface,
                  ),
                ),
                const SizedBox(height: 2),
                Text(
                  profile.email,
                  style: GoogleFonts.inter(
                    fontSize: 14,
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

  /// Get user initials from name
  String _getInitials(String name) {
    final parts = name.split(' ');
    if (parts.isEmpty) return '?';
    if (parts.length == 1) return parts[0][0].toUpperCase();
    return '${parts[0][0]}${parts[1][0]}'.toUpperCase();
  }
}
```

**Visual Specification:**
| Property | Value | Token/Notes |
|----------|-------|-------------|
| Height | 80px | Dynamic based on content + padding |
| Padding | 16px horizontal, 16px vertical | Fixed |
| Background | `#131313` | `MiloColors.surfaceContainerLow` |
| Avatar Size | 48px diameter (24px radius) | Fixed circle |
| Avatar Fallback | User initials | 2 letters max, uppercase |
| Name Font | Inter SemiBold, 18px | `FontWeight.w600` |
| Name Color | `#FFFFFF` | `MiloColors.onSurface` |
| Email Font | Inter Regular, 14px | Default weight |
| Email Color | `#ADAAAA` | `MiloColors.onSurfaceVariant` |
| Gap (Avatar to Text) | 16px | Horizontal spacing |

---

### 3. Section Header — `_SectionHeader`

```dart
/// Reusable section header for profile sections
class _SectionHeader extends StatelessWidget {
  const _SectionHeader({required this.title});

  final String title;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 12),
      child: Text(
        title,
        style: GoogleFonts.manrope(
          fontSize: 18,
          fontWeight: FontWeight.w600,
          color: MiloColors.onSurface,
        ),
      ),
    );
  }
}
```

**Typography:**
| Property | Value |
|----------|-------|
| Font | Manrope SemiBold |
| Size | 18px |
| Color | `#FFFFFF` (on-surface) |
| Padding | 16px horizontal, 12px vertical |

---

### 4. Taste Memory Section — `_TasteMemorySection`

```dart
/// Section displaying user's taste preferences organized by category
class _TasteMemorySection extends ConsumerWidget {
  const _TasteMemorySection({required this.tasteMemory});

  final TasteMemory tasteMemory;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final categories = tasteMemory.byCategory;
    final hasPreferences = tasteMemory.preferences.isNotEmpty;

    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        const _SectionHeader(title: 'What I know about your taste'),
        
        if (!hasPreferences)
          _buildEmptyState(context, ref)
        else
          ...categories.entries
              .where((entry) => entry.value.isNotEmpty)
              .map((entry) => _CategoryCard(
                    category: entry.key,
                    preferences: entry.value,
                  )),
      ],
    );
  }

  Widget _buildEmptyState(BuildContext context, WidgetRef ref) {
    return Container(
      margin: const EdgeInsets.symmetric(horizontal: 16, vertical: 8),
      padding: const EdgeInsets.all(24),
      decoration: BoxDecoration(
        color: MiloColors.surfaceContainerLow,
        borderRadius: BorderRadius.circular(16),
      ),
      child: Column(
        children: [
          Text(
            'I don\'t know much about your taste yet.',
            textAlign: TextAlign.center,
            style: GoogleFonts.inter(
              fontSize: 14,
              color: MiloColors.onSurfaceVariant,
            ),
          ),
          const SizedBox(height: 16),
          TextButton(
            onPressed: () {
              ref.read(profileScreenStateProvider.notifier).retakeTasteQuiz();
            },
            child: Text(
              'Take the taste quiz',
              style: GoogleFonts.inter(
                fontSize: 14,
                fontWeight: FontWeight.w500,
                color: MiloColors.primary,
              ),
            ),
          ),
        ],
      ),
    );
  }
}
```

### 5. Category Card — `_CategoryCard`

```dart
/// Card displaying preferences for a specific category
class _CategoryCard extends StatelessWidget {
  const _CategoryCard({
    required this.category,
    required this.preferences,
  });

  final TasteCategory category;
  final List<TastePreference> preferences;

  @override
  Widget build(BuildContext context) {
    return Container(
      margin: const EdgeInsets.symmetric(horizontal: 16, vertical: 8),
      padding: const EdgeInsets.all(16),
      decoration: BoxDecoration(
        color: MiloColors.surfaceContainerLow,
        borderRadius: BorderRadius.circular(16),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          // Category name
          Text(
            category.displayName,
            style: GoogleFonts.inter(
              fontSize: 14,
              fontWeight: FontWeight.w600,
              color: MiloColors.onSurfaceVariant,
            ),
          ),
          const SizedBox(height: 8),

          // Preference chips
          Wrap(
            spacing: 8,
            runSpacing: 8,
            children: preferences
                .map((pref) => _PreferenceChip(preference: pref))
                .toList(),
          ),
        ],
      ),
    );
  }
}
```

**Card Specification:**
| Property | Value |
|----------|-------|
| Background | `#131313` (surface-container-low) |
| Corner Radius | 16px |
| Padding | 16px all sides |
| Margin | 8px vertical, 16px horizontal |
| Category Header Font | Inter SemiBold, 14px |
| Category Header Color | `#ADAAAA` (on-surface-variant) |
| Gap (header to chips) | 8px |
| Chip Spacing | 8px horizontal and vertical |

### 6. Preference Chip — `_PreferenceChip`

```dart
/// Individual preference chip with confidence-based opacity
class _PreferenceChip extends StatelessWidget {
  const _PreferenceChip({required this.preference});

  final TastePreference preference;

  @override
  Widget build(BuildContext context) {
    return Opacity(
      opacity: preference.confidence.opacity,
      child: Container(
        padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 6),
        decoration: BoxDecoration(
          color: MiloColors.surfaceContainerHigh,
          borderRadius: BorderRadius.circular(8),
        ),
        child: Text(
          preference.label,
          style: GoogleFonts.inter(
            fontSize: 13,
            color: MiloColors.onSurface,
          ),
        ),
      ),
    );
  }
}
```

**Chip Specification:**
| Property | Value | Notes |
|----------|-------|-------|
| Background | `#262626` (surface-container-high) | Base color |
| Text Color | `#FFFFFF` (on-surface) | Always white |
| Font | Inter Regular, 13px | No bold |
| Padding | 10px horizontal, 6px vertical | Compact |
| Corner Radius | 8px | Rounded |
| Opacity (High Confidence) | 100% | Fully visible |
| Opacity (Medium Confidence) | 70% | Semi-transparent |
| Opacity (Low Confidence) | 40% | Very transparent |

---

### 7. Connected Providers Section — `_ConnectedProvidersSection`

```dart
/// Section displaying connected account providers
class _ConnectedProvidersSection extends ConsumerWidget {
  const _ConnectedProvidersSection({required this.providers});

  final List<ConnectedProvider> providers;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        const _SectionHeader(title: 'Connected accounts'),
        Container(
          margin: const EdgeInsets.symmetric(horizontal: 16),
          decoration: BoxDecoration(
            color: MiloColors.surfaceContainerLow,
            borderRadius: BorderRadius.circular(16),
          ),
          child: Column(
            children: providers
                .asMap()
                .entries
                .map((entry) => _ProviderRow(
                      provider: entry.value,
                      isFirst: entry.key == 0,
                      isLast: entry.key == providers.length - 1,
                    ))
                .toList(),
          ),
        ),
      ],
    );
  }
}
```

### 8. Provider Row — `_ProviderRow`

```dart
/// Single row for a provider connection
class _ProviderRow extends ConsumerWidget {
  const _ProviderRow({
    required this.provider,
    this.isFirst = false,
    this.isLast = false,
  });

  final ConnectedProvider provider;
  final bool isFirst;
  final bool isLast;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    return Material(
      color: Colors.transparent,
      child: InkWell(
        onTap: provider.canConnect
            ? () => _handleConnect(context, ref)
            : null,
        borderRadius: BorderRadius.vertical(
          top: isFirst ? const Radius.circular(16) : Radius.zero,
          bottom: isLast ? const Radius.circular(16) : Radius.zero,
        ),
        child: Container(
          height: 64,
          padding: const EdgeInsets.symmetric(horizontal: 16),
          child: Row(
            children: [
              // Provider Logo
              Image.asset(
                provider.type.logoAsset,
                width: 32,
                height: 32,
              ),
              const SizedBox(width: 12),

              // Name and Status
              Expanded(
                child: Column(
                  mainAxisAlignment: MainAxisAlignment.center,
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      provider.type.displayName,
                      style: GoogleFonts.inter(
                        fontSize: 16,
                        fontWeight: FontWeight.w600,
                        color: MiloColors.onSurface,
                      ),
                    ),
                    const SizedBox(height: 2),
                    Row(
                      children: [
                        if (provider.status == ProviderConnectionStatus.syncing)
                          const SizedBox(
                            width: 12,
                            height: 12,
                            child: CircularProgressIndicator(
                              strokeWidth: 2,
                              color: MiloColors.onSurfaceVariant,
                            ),
                          ),
                        if (provider.status == ProviderConnectionStatus.syncing)
                          const SizedBox(width: 6),
                        Flexible(
                          child: Text(
                            provider.statusText,
                            style: GoogleFonts.inter(
                              fontSize: 13,
                              color: MiloColors.onSurfaceVariant,
                            ),
                            overflow: TextOverflow.ellipsis,
                          ),
                        ),
                      ],
                    ),
                    if (provider.lastSyncRelative != null) ...[
                      const SizedBox(height: 2),
                      Text(
                        provider.lastSyncRelative!,
                        style: GoogleFonts.inter(
                          fontSize: 11,
                          color: MiloColors.onSurfaceVariant,
                        ),
                      ),
                    ],
                  ],
                ),
              ),

              // Action Button
              if (provider.canConnect)
                TextButton(
                  onPressed: () => _handleConnect(context, ref),
                  child: Text(
                    'Connect',
                    style: GoogleFonts.inter(
                      fontSize: 14,
                      fontWeight: FontWeight.w500,
                      color: MiloColors.primary,
                    ),
                  ),
                ),
              if (provider.canDisconnect)
                TextButton(
                  onPressed: () => _handleDisconnect(context, ref),
                  child: Text(
                    'Disconnect',
                    style: GoogleFonts.inter(
                      fontSize: 14,
                      fontWeight: FontWeight.w500,
                      color: MiloColors.primary,
                    ),
                  ),
                ),
            ],
          ),
        ),
      ),
    );
  }

  Future<void> _handleConnect(BuildContext context, WidgetRef ref) async {
    await ref
        .read(profileScreenStateProvider.notifier)
        .connectProvider(provider.type);
  }

  Future<void> _handleDisconnect(BuildContext context, WidgetRef ref) async {
    final confirmed = await showDialog<bool>(
      context: context,
      builder: (context) => _DisconnectDialog(provider: provider),
    );

    if (confirmed == true) {
      await ref
          .read(profileScreenStateProvider.notifier)
          .disconnectProvider(provider.type);
    }
  }
}
```

**Provider Row Specification:**
| Property | Value |
|----------|-------|
| Height | 64px |
| Padding | 16px horizontal |
| Background | `#131313` (surface-container-low) |
| Logo Size | 32px × 32px |
| Logo Gap | 12px to text |
| Name Font | Inter SemiBold, 16px, white |
| Status Font | Inter Regular, 13px, on-surface-variant |
| Action Button Color | `#84ADFF` (primary) |
| Ripple Effect | Material InkWell with border radius |

### 9. Disconnect Confirmation Dialog — `_DisconnectDialog`

```dart
/// Confirmation dialog for disconnecting a provider
class _DisconnectDialog extends StatelessWidget {
  const _DisconnectDialog({required this.provider});

  final ConnectedProvider provider;

  @override
  Widget build(BuildContext context) {
    return AlertDialog(
      backgroundColor: MiloColors.surfaceContainerHighest,
      shape: RoundedRectangleBorder(
        borderRadius: BorderRadius.circular(16),
      ),
      title: Text(
        'Disconnect ${provider.type.displayName}?',
        style: GoogleFonts.inter(
          fontSize: 18,
          fontWeight: FontWeight.w600,
          color: MiloColors.onSurface,
        ),
      ),
      content: Text(
        'Your ${provider.type.displayName} account will be disconnected. '
        'You can reconnect anytime.',
        style: GoogleFonts.inter(
          fontSize: 14,
          color: MiloColors.onSurfaceVariant,
        ),
      ),
      actions: [
        TextButton(
          onPressed: () => Navigator.of(context).pop(false),
          child: Text(
            'Cancel',
            style: GoogleFonts.inter(
              fontSize: 14,
              color: MiloColors.onSurfaceVariant,
            ),
          ),
        ),
        TextButton(
          onPressed: () => Navigator.of(context).pop(true),
          child: Text(
            'Disconnect',
            style: GoogleFonts.inter(
              fontSize: 14,
              fontWeight: FontWeight.w600,
              color: MiloColors.primary,
            ),
          ),
        ),
      ],
    );
  }
}
```

---

### 10. Account Section — `_AccountSection`

```dart
/// Section for account settings and app information
class _AccountSection extends ConsumerWidget {
  const _AccountSection();

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        const _SectionHeader(title: 'Account'),
        Container(
          margin: const EdgeInsets.symmetric(horizontal: 16),
          decoration: BoxDecoration(
            color: MiloColors.surfaceContainerLow,
            borderRadius: BorderRadius.circular(16),
          ),
          child: Column(
            children: [
              _MenuItem(
                icon: Icons.settings_outlined,
                label: 'Settings',
                onTap: () => _navigateToSettings(context),
              ),
              _MenuItem(
                icon: Icons.help_outline,
                label: 'Help & Feedback',
                onTap: () => _openFeedback(context),
              ),
              _MenuItem(
                icon: Icons.info_outline,
                label: 'About Milo',
                onTap: () => _showAbout(context),
              ),
              _MenuItem(
                icon: Icons.logout,
                label: 'Sign Out',
                isDestructive: true,
                onTap: () => _handleSignOut(context, ref),
              ),
            ],
          ),
        ),
      ],
    );
  }

  void _navigateToSettings(BuildContext context) {
    // TODO: Navigate to settings screen
  }

  void _openFeedback(BuildContext context) {
    // TODO: Open feedback form or email client
  }

  void _showAbout(BuildContext context) {
    showAboutDialog(
      context: context,
      applicationName: 'Milo',
      applicationVersion: '0.1.0',
      applicationIcon: const FlutterLogo(size: 48),
    );
  }

  Future<void> _handleSignOut(BuildContext context, WidgetRef ref) async {
    final confirmed = await showDialog<bool>(
      context: context,
      builder: (context) => const _SignOutDialog(),
    );

    if (confirmed == true) {
      await ref.read(profileScreenStateProvider.notifier).signOut();
    }
  }
}
```

### 11. Menu Item — `_MenuItem`

```dart
/// Single menu item row for account section
class _MenuItem extends StatelessWidget {
  const _MenuItem({
    required this.icon,
    required this.label,
    required this.onTap,
    this.isDestructive = false,
  });

  final IconData icon;
  final String label;
  final VoidCallback onTap;
  final bool isDestructive;

  @override
  Widget build(BuildContext context) {
    final textColor = isDestructive 
        ? const Color(0xFFFF6B6B) 
        : MiloColors.onSurface;
    final iconColor = isDestructive 
        ? const Color(0xFFFF6B6B) 
        : MiloColors.onSurfaceVariant;

    return Material(
      color: Colors.transparent,
      child: InkWell(
        onTap: onTap,
        borderRadius: BorderRadius.circular(16),
        child: Container(
          height: 56,
          padding: const EdgeInsets.symmetric(horizontal: 16),
          child: Row(
            children: [
              Icon(
                icon,
                size: 24,
                color: iconColor,
              ),
              const SizedBox(width: 12),
              Expanded(
                child: Text(
                  label,
                  style: GoogleFonts.inter(
                    fontSize: 16,
                    color: textColor,
                  ),
                ),
              ),
              if (!isDestructive)
                Icon(
                  Icons.chevron_right,
                  size: 20,
                  color: MiloColors.onSurfaceVariant,
                ),
            ],
          ),
        ),
      ),
    );
  }
}
```

**Menu Item Specification:**
| Property | Value | Notes |
|----------|-------|-------|
| Height | 56px | Fixed |
| Padding | 16px horizontal | Consistent with other rows |
| Icon Size | 24px | Material standard |
| Icon Color | `#ADAAAA` (on-surface-variant) | Normal items |
| Icon Color (Destructive) | `#FF6B6B` (soft red) | Sign out only |
| Text Font | Inter Regular, 16px | Body text |
| Text Color | `#FFFFFF` (on-surface) | Normal items |
| Text Color (Destructive) | `#FF6B6B` (soft red) | Sign out only |
| Chevron Size | 20px | Slightly smaller than icon |
| Chevron Color | `#ADAAAA` (on-surface-variant) | Not shown on destructive |

### 12. Sign Out Confirmation Dialog — `_SignOutDialog`

```dart
/// Confirmation dialog for signing out
class _SignOutDialog extends StatelessWidget {
  const _SignOutDialog();

  @override
  Widget build(BuildContext context) {
    return AlertDialog(
      backgroundColor: MiloColors.surfaceContainerHighest,
      shape: RoundedRectangleBorder(
        borderRadius: BorderRadius.circular(16),
      ),
      title: Text(
        'Sign out?',
        style: GoogleFonts.inter(
          fontSize: 18,
          fontWeight: FontWeight.w600,
          color: MiloColors.onSurface,
        ),
      ),
      content: Text(
        'You\'ll need to sign in again to use Milo.',
        style: GoogleFonts.inter(
          fontSize: 14,
          color: MiloColors.onSurfaceVariant,
        ),
      ),
      actions: [
        TextButton(
          onPressed: () => Navigator.of(context).pop(false),
          child: Text(
            'Cancel',
            style: GoogleFonts.inter(
              fontSize: 14,
              color: MiloColors.onSurfaceVariant,
            ),
          ),
        ),
        TextButton(
          onPressed: () => Navigator.of(context).pop(true),
          child: Text(
            'Sign Out',
            style: GoogleFonts.inter(
              fontSize: 14,
              fontWeight: FontWeight.w600,
              color: const Color(0xFFFF6B6B), // Destructive red
            ),
          ),
        ),
      ],
    );
  }
}
```

---

### 13. App Version Footer — `_AppVersionFooter`

```dart
/// Footer showing app version
class _AppVersionFooter extends StatelessWidget {
  const _AppVersionFooter();

  @override
  Widget build(BuildContext context) {
    return Center(
      child: Padding(
        padding: const EdgeInsets.symmetric(vertical: 16),
        child: Text(
          'Milo v0.1.0',
          style: GoogleFonts.inter(
            fontSize: 12,
            color: MiloColors.onSurfaceVariant.withOpacity(0.5),
          ),
        ),
      ),
    );
  }
}
```

---

## Actions & Navigation

### 1. Edit Profile

Not implemented in MVP. Future enhancement would show a modal sheet with editable fields.

### 2. Retake Taste Quiz

```dart
void retakeTasteQuiz() {
  // Navigate to taste quiz flow
  context.go('/onboarding/taste-quiz');
}
```

### 3. Connect Provider (OAuth Flow)

```dart
Future<void> connectProvider(ProviderType type) async {
  try {
    // 1. Get OAuth authorization URL from backend
    final authUrl = await _getAuthUrl(type);
    
    // 2. Open OAuth WebView
    final result = await FlutterWebAuth2.authenticate(
      url: authUrl,
      callbackUrlScheme: 'milo',
    );
    
    // 3. Extract authorization code from callback
    final code = Uri.parse(result).queryParameters['code'];
    if (code == null) throw Exception('No authorization code received');
    
    // 4. Exchange code for access token
    await _exchangeCodeForToken(type, code);
    
    // 5. Refresh provider list
    await refresh();
  } catch (e) {
    // Show error snackbar
    print('Failed to connect provider: $e');
  }
}
```

### 4. Disconnect Provider

```dart
Future<void> disconnectProvider(ProviderType type) async {
  try {
    // Call API to revoke token and disconnect
    await ref.read(apiClientProvider).post(
      '/api/providers/${type.name}/disconnect',
    );
    
    // Refresh provider list
    await refresh();
  } catch (e) {
    print('Failed to disconnect provider: $e');
  }
}
```

### 5. Sign Out

```dart
Future<void> signOut() async {
  try {
    // 1. Revoke tokens on backend
    await ref.read(apiClientProvider).post('/api/auth/logout');
    
    // 2. Clear local auth state
    await ref.read(authStateProvider.notifier).clearAuth();
    
    // 3. Clear secure storage
    final storage = ref.read(secureStorageProvider);
    await storage.deleteAll();
    
    // 4. Navigate to start screen
    if (context.mounted) {
      context.go('/start');
    }
  } catch (e) {
    print('Failed to sign out: $e');
  }
}
```

---

## Design Tokens Reference

### Colors

```dart
class MiloColors {
  // Core surface colors
  static const surface = Color(0xFF0E0E0E);
  static const surfaceContainerLow = Color(0xFF131313);
  static const surfaceContainerHigh = Color(0xFF262626);
  static const surfaceContainerHighest = Color(0xFF2E2E2E);
  
  // Text colors
  static const onSurface = Color(0xFFFFFFFF);
  static const onSurfaceVariant = Color(0xFFADAAAA);
  
  // Primary colors
  static const primary = Color(0xFF84ADFF);
  static const primaryDim = Color(0xFF0070EA);
  
  // Destructive actions
  static const destructive = Color(0xFFFF6B6B);
}
```

### Typography

```dart
// Section headers
GoogleFonts.manrope(
  fontSize: 18,
  fontWeight: FontWeight.w600, // SemiBold
  color: MiloColors.onSurface,
)

// User name
GoogleFonts.inter(
  fontSize: 18,
  fontWeight: FontWeight.w600,
  color: MiloColors.onSurface,
)

// User email
GoogleFonts.inter(
  fontSize: 14,
  color: MiloColors.onSurfaceVariant,
)

// Category headers
GoogleFonts.inter(
  fontSize: 14,
  fontWeight: FontWeight.w600,
  color: MiloColors.onSurfaceVariant,
)

// Preference chips
GoogleFonts.inter(
  fontSize: 13,
  color: MiloColors.onSurface,
)

// Provider names
GoogleFonts.inter(
  fontSize: 16,
  fontWeight: FontWeight.w600,
  color: MiloColors.onSurface,
)

// Provider status
GoogleFonts.inter(
  fontSize: 13,
  color: MiloColors.onSurfaceVariant,
)

// Menu items
GoogleFonts.inter(
  fontSize: 16,
  color: MiloColors.onSurface,
)

// App version
GoogleFonts.inter(
  fontSize: 12,
  color: MiloColors.onSurfaceVariant.withOpacity(0.5),
)
```

### Spacing

| Element | Spacing |
|---------|---------|
| Section gaps | 32px vertical |
| Card margins | 16px horizontal, 8px vertical |
| Card padding | 16px all sides |
| Card corner radius | 16px |
| Chip spacing | 8px horizontal and vertical |
| Chip corner radius | 8px |
| Chip padding | 10px horizontal, 6px vertical |
| Avatar to text | 16px |
| Icon to text | 12px |
| Section header padding | 16px horizontal, 12px vertical |

---

## Accessibility

### Screen Reader Support

```dart
// User header
Semantics(
  label: 'Profile: ${profile.name}, ${profile.email}',
  child: _UserHeader(profile: profile),
)

// Preference chips
Semantics(
  label: '${preference.label}, ${preference.confidence.name} confidence',
  child: _PreferenceChip(preference: preference),
)

// Provider rows
Semantics(
  label: '${provider.type.displayName}, ${provider.statusText}',
  button: true,
  child: _ProviderRow(provider: provider),
)

// Menu items
Semantics(
  label: label,
  button: true,
  child: _MenuItem(...),
)
```

### Touch Targets

All interactive elements (buttons, menu items, provider rows) have a minimum height of 48px to meet accessibility guidelines.

### Color Contrast

- White text (#FFFFFF) on dark backgrounds (#0E0E0E, #131313) provides >15:1 contrast
- On-surface-variant (#ADAAAA) on dark backgrounds provides >7:1 contrast
- Primary blue (#84ADFF) on dark backgrounds provides >8:1 contrast

---

## Testing Considerations

### Unit Tests

```dart
// Test provider state management
test('ProfileScreenState loads all data on build', () async {
  final container = ProviderContainer();
  final state = await container.read(profileScreenStateProvider.future);
  
  expect(state.profile, isNotNull);
  expect(state.tasteMemory, isNotNull);
  expect(state.providers, hasLength(2));
});

// Test preference confidence opacity
test('PreferenceConfidence returns correct opacity', () {
  expect(PreferenceConfidence.high.opacity, 1.0);
  expect(PreferenceConfidence.medium.opacity, 0.7);
  expect(PreferenceConfidence.low.opacity, 0.4);
});

// Test provider status text
test('ConnectedProvider generates correct status text', () {
  const provider = ConnectedProvider(
    type: ProviderType.anilist,
    status: ProviderConnectionStatus.connected,
    username: 'testuser',
  );
  
  expect(provider.statusText, 'Connected as @testuser');
});
```

### Widget Tests

```dart
testWidgets('ProfileScreen shows loading indicator', (tester) async {
  await tester.pumpWidget(
    ProviderScope(
      child: MaterialApp(home: ProfileScreen()),
    ),
  );
  
  expect(find.byType(CircularProgressIndicator), findsOneWidget);
});

testWidgets('UserHeader displays name and email', (tester) async {
  const profile = UserProfile(
    id: '1',
    name: 'Test User',
    email: 'test@example.com',
  );
  
  await tester.pumpWidget(
    MaterialApp(
      home: Scaffold(
        body: _UserHeader(profile: profile),
      ),
    ),
  );
  
  expect(find.text('Test User'), findsOneWidget);
  expect(find.text('test@example.com'), findsOneWidget);
});

testWidgets('MenuItem shows chevron for non-destructive items', (tester) async {
  await tester.pumpWidget(
    MaterialApp(
      home: Scaffold(
        body: _MenuItem(
          icon: Icons.settings,
          label: 'Settings',
          onTap: () {},
        ),
      ),
    ),
  );
  
  expect(find.byIcon(Icons.chevron_right), findsOneWidget);
});
```

### Integration Tests

- Load profile data from API
- Refresh profile on pull-to-refresh
- Connect provider via OAuth
- Disconnect provider with confirmation
- Sign out with confirmation
- Navigate to settings screen

---

## Performance Considerations

### Image Loading

- Use `CachedNetworkImage` for user avatars
- Provide placeholder during load
- Handle missing/broken images gracefully

### List Performance

- Use `CustomScrollView` with slivers for efficient scrolling
- Avoid nested scrollable widgets
- Keep preference chip lists reasonable (< 50 items per category)

### State Management

- Load all profile data in parallel on mount
- Cache loaded data in Riverpod state
- Only refresh on explicit user action (pull-to-refresh)

---

## Error Handling

### Network Errors

```dart
// Show error state with retry button
Widget _buildError(Object error) {
  return Center(
    child: Column(
      mainAxisAlignment: MainAxisAlignment.center,
      children: [
        Icon(Icons.error_outline, size: 48, color: MiloColors.onSurfaceVariant),
        const SizedBox(height: 16),
        Text('Failed to load profile', style: ...),
        const SizedBox(height: 16),
        TextButton(
          onPressed: () => refresh(),
          child: Text('Retry'),
        ),
      ],
    ),
  );
}
```

### OAuth Errors

```dart
// Show snackbar on OAuth failure
ScaffoldMessenger.of(context).showSnackBar(
  SnackBar(
    content: Text('Failed to connect ${provider.type.displayName}'),
    action: SnackBarAction(
      label: 'Retry',
      onPressed: () => connectProvider(provider.type),
    ),
  ),
);
```

---

## File Structure

```
lib/features/profile/
├── data/
│   ├── models/
│   │   ├── user_profile.dart
│   │   ├── user_profile.freezed.dart
│   │   ├── user_profile.g.dart
│   │   ├── taste_memory.dart
│   │   ├── taste_memory.freezed.dart
│   │   ├── taste_memory.g.dart
│   │   ├── connected_provider.dart
│   │   ├── connected_provider.freezed.dart
│   │   └── connected_provider.g.dart
│   └── repositories/
│       └── profile_repository.dart
├── domain/
│   └── usecases/
│       ├── get_profile.dart
│       ├── get_taste_memory.dart
│       ├── get_providers.dart
│       ├── connect_provider.dart
│       └── disconnect_provider.dart
└── presentation/
    ├── profile_screen.dart
    ├── profile_state.dart
    ├── profile_state.g.dart
    └── widgets/
        ├── user_header.dart
        ├── taste_memory_section.dart
        ├── category_card.dart
        ├── preference_chip.dart
        ├── connected_providers_section.dart
        ├── provider_row.dart
        ├── account_section.dart
        ├── menu_item.dart
        └── app_version_footer.dart
```

---

## Dependencies

```yaml
# pubspec.yaml
dependencies:
  google_fonts: ^6.1.0
  flutter_riverpod: ^2.5.0
  riverpod_annotation: ^2.3.0
  freezed_annotation: ^2.4.0
  json_annotation: ^4.8.0
  cached_network_image: ^3.3.0
  flutter_web_auth_2: ^3.1.0
  
dev_dependencies:
  riverpod_generator: ^2.3.0
  freezed: ^2.4.0
  json_serializable: ^6.7.0
  build_runner: ^2.4.0
```

---

## Future Enhancements

### MVP + 1

- Edit profile (name, avatar)
- Manually edit taste preferences
- More granular provider sync controls
- Export taste profile

### MVP + 2

- Share taste profile with friends
- Import taste from other services
- Taste trends over time
- Privacy controls for profile visibility
