# Settings Screen Implementation

**Component:** `SettingsScreen`  
**Location:** `lib/features/settings/presentation/settings_screen.dart`

---

## Design Specification Reference

See [SCREENS.md Section 10.1: Settings Screen](../../SCREENS.md#101-settings-screen)

---

## Visual Specification

```
┌─────────────────────────────────────────────────────────────┐
│  ← Settings                                    (AppBar)     │
├─────────────────────────────────────────────────────────────┤
│                                                             │
│  ABOUT                                     (Section Header) │
│  Version                          0.1.0 (MVP)    (Row)      │
│  Build                            123              ↓        │
│                                                             │
│  LEGAL                                     (Section Header) │
│  Terms of Service                           →    (Row)      │
│  Privacy Policy                             →      ↓        │
│  Open Source Licenses                       →      ↓        │
│                                                             │
│  DANGER ZONE                               (Section Header) │
│  ┌─────────────────────────────────────────────────────┐   │
│  │  Delete Account                                     │   │
│  │  Permanently delete all your data                   │   │
│  └─────────────────────────────────────────────────────┘   │
│                                                             │
└─────────────────────────────────────────────────────────────┘
```

---

## Navigation Flow

```
ProfileScreen
    │
    ├─ Settings Row Tap
    │
    ▼
SettingsScreen (push from right)
    │
    ├─ Back arrow → Pop
    ├─ System back → Pop
    │
    ├─ Terms of Service → url_launcher
    ├─ Privacy Policy → url_launcher
    │
    ├─ Open Source Licenses → LicensesScreen (push)
    │
    └─ Delete Account → Confirmation Dialog
                            │
                            ├─ Cancel → Dismiss
                            │
                            └─ Confirm → Re-auth Dialog
                                           │
                                           ├─ Re-auth Success → API call
                                           │                     │
                                           │                     └─ Sign out → AuthScreen
                                           │
                                           └─ Re-auth Fail → Error message
```

---

## Component Structure

```
SettingsScreen (ConsumerWidget)
└── Scaffold
    ├── AppBar
    │   ├── leading: BackButton
    │   └── title: Text ("Settings")
    │
    └── body: SafeArea
        └── ListView
            ├── SizedBox (top padding: 24px)
            │
            ├── SettingsSection (About)
            │   ├── _SectionHeader ("ABOUT")
            │   ├── SettingsRow (Version, trailing: "0.1.0 (MVP)")
            │   └── SettingsRow (Build, trailing: build number)
            │
            ├── SizedBox (section spacing: 32px)
            │
            ├── SettingsSection (Legal)
            │   ├── _SectionHeader ("LEGAL")
            │   ├── SettingsRow (Terms of Service, onTap → URL)
            │   ├── SettingsRow (Privacy Policy, onTap → URL)
            │   └── SettingsRow (Open Source Licenses, onTap → push)
            │
            ├── SizedBox (section spacing: 32px)
            │
            ├── DangerZoneSection
            │   ├── _SectionHeader ("DANGER ZONE", color: error)
            │   └── _DeleteAccountCard
            │       └── GestureDetector → showDeleteConfirmationDialog
            │
            └── SizedBox (bottom padding: 24px)
```

---

## Implementation Details

### 1. Main Screen — `SettingsScreen`

```dart
/// Settings screen accessed from Profile tab.
/// 
/// Contains app information, legal links, and account management.
/// Uses push navigation with slide-from-right transition.
class SettingsScreen extends ConsumerWidget {
  const SettingsScreen({super.key});

  /// Route name for navigation
  static const String routeName = 'settings';
  
  /// Route path for GoRouter
  static const String routePath = '/settings';

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final settingsState = ref.watch(settingsStateProvider);

    return Scaffold(
      backgroundColor: MiloColors.surface,
      appBar: AppBar(
        backgroundColor: MiloColors.surface,
        elevation: 0,
        leading: const BackButton(
          color: MiloColors.onSurface,
        ),
        title: Text(
          'Settings',
          style: GoogleFonts.manrope(
            fontSize: 20,
            fontWeight: FontWeight.w600,
            color: MiloColors.onSurface,
          ),
        ),
      ),
      body: SafeArea(
        child: ListView(
          padding: const EdgeInsets.symmetric(vertical: 24),
          children: [
            // About Section
            _SettingsSection(
              header: 'ABOUT',
              children: [
                SettingsRow(
                  label: 'Version',
                  trailing: settingsState.appVersion,
                ),
                SettingsRow(
                  label: 'Build',
                  trailing: settingsState.buildNumber,
                ),
              ],
            ),
            
            const SizedBox(height: 32),
            
            // Legal Section
            _SettingsSection(
              header: 'LEGAL',
              children: [
                SettingsRow(
                  label: 'Terms of Service',
                  showChevron: true,
                  onTap: () => _openUrl(context, _termsUrl),
                ),
                SettingsRow(
                  label: 'Privacy Policy',
                  showChevron: true,
                  onTap: () => _openUrl(context, _privacyUrl),
                ),
                SettingsRow(
                  label: 'Open Source Licenses',
                  showChevron: true,
                  onTap: () => _openLicensesScreen(context),
                ),
              ],
            ),
            
            const SizedBox(height: 32),
            
            // Danger Zone Section
            _DangerZoneSection(
              onDeleteAccount: () => _showDeleteConfirmationDialog(context, ref),
            ),
            
            const SizedBox(height: 24),
          ],
        ),
      ),
    );
  }

  // URL constants
  static const String _termsUrl = 'https://milo.app/terms';
  static const String _privacyUrl = 'https://milo.app/privacy';

  /// Opens URL in external browser
  void _openUrl(BuildContext context, String url) async {
    final uri = Uri.parse(url);
    if (await canLaunchUrl(uri)) {
      await launchUrl(
        uri,
        mode: LaunchMode.externalApplication,
      );
    } else {
      if (context.mounted) {
        ScaffoldMessenger.of(context).showSnackBar(
          const SnackBar(
            content: Text('Could not open link'),
            backgroundColor: MiloColors.error,
          ),
        );
      }
    }
  }

  /// Opens Flutter's built-in licenses screen
  void _openLicensesScreen(BuildContext context) {
    showLicensePage(
      context: context,
      applicationName: 'Milo',
      applicationVersion: '0.1.0 (MVP)',
      applicationLegalese: '© 2026 Milo Inc.',
    );
  }

  /// Shows delete account confirmation dialog
  void _showDeleteConfirmationDialog(BuildContext context, WidgetRef ref) {
    showDialog<bool>(
      context: context,
      builder: (context) => _DeleteConfirmationDialog(
        onConfirm: () => _handleDeleteAccount(context, ref),
      ),
    );
  }

  /// Handles delete account flow with re-authentication
  Future<void> _handleDeleteAccount(BuildContext context, WidgetRef ref) async {
    // Close confirmation dialog
    Navigator.of(context).pop();

    // Show re-authentication dialog
    final reAuthSuccess = await _showReAuthDialog(context);
    
    if (reAuthSuccess != true || !context.mounted) {
      return;
    }

    // Show loading
    showDialog(
      context: context,
      barrierDismissible: false,
      builder: (context) => const Center(
        child: CircularProgressIndicator(
          color: MiloColors.primary,
        ),
      ),
    );

    try {
      // Call delete account API
      await ref.read(settingsStateProvider.notifier).deleteAccount();

      if (!context.mounted) return;

      // Close loading dialog
      Navigator.of(context).pop();

      // Sign out and navigate to auth screen
      await ref.read(authStateProvider.notifier).signOut();
      
      if (!context.mounted) return;
      
      // Navigate to auth screen (replace entire stack)
      context.go('/auth');
      
    } catch (error) {
      if (!context.mounted) return;
      
      // Close loading dialog
      Navigator.of(context).pop();
      
      // Show error
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(
          content: Text('Failed to delete account: $error'),
          backgroundColor: MiloColors.error,
        ),
      );
    }
  }

  /// Shows re-authentication dialog
  Future<bool?> _showReAuthDialog(BuildContext context) {
    return showDialog<bool>(
      context: context,
      builder: (context) => _ReAuthDialog(),
    );
  }
}
```

---

### 2. Settings Section — `_SettingsSection`

Private widget for grouping related settings with a header.

```dart
/// A section of settings with a header and list of rows.
class _SettingsSection extends StatelessWidget {
  const _SettingsSection({
    required this.header,
    required this.children,
  });

  final String header;
  final List<Widget> children;

  @override
  Widget build(BuildContext context) {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        _SectionHeader(header),
        const SizedBox(height: 12),
        ...children,
      ],
    );
  }
}
```

---

### 3. Section Header — `_SectionHeader`

```dart
/// Section header with label-sm typography.
class _SectionHeader extends StatelessWidget {
  const _SectionHeader(
    this.text, {
    this.color,
  });

  final String text;
  final Color? color;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.symmetric(horizontal: 20),
      child: Text(
        text,
        style: GoogleFonts.inter(
          fontSize: 11,
          fontWeight: FontWeight.w600,
          color: color ?? MiloColors.onSurfaceVariant,
          letterSpacing: 0.5,
        ),
      ),
    );
  }
}
```

**Typography Details:**
| Property | Value | Notes |
|----------|-------|-------|
| Font | Inter | Label font per DESIGN.md |
| Size | 11px | `label-sm` token |
| Weight | SemiBold (600) | Section emphasis |
| Color | `#ADAAAA` | `onSurfaceVariant` |
| Letter Spacing | +0.5px | Uppercase spacing |
| Transform | Uppercase | Via string `.toUpperCase()` |

---

### 4. Settings Row — `SettingsRow`

Reusable row component for individual settings items.

```dart
/// Individual settings row with label, optional trailing text/chevron.
/// 
/// Can be tappable or display-only.
class SettingsRow extends StatelessWidget {
  const SettingsRow({
    super.key,
    required this.label,
    this.trailing,
    this.showChevron = false,
    this.onTap,
  });

  final String label;
  final String? trailing;
  final bool showChevron;
  final VoidCallback? onTap;

  @override
  Widget build(BuildContext context) {
    final isInteractive = onTap != null;

    return Material(
      color: Colors.transparent,
      child: InkWell(
        onTap: onTap,
        splashColor: isInteractive 
            ? MiloColors.primary.withOpacity(0.1) 
            : Colors.transparent,
        highlightColor: isInteractive
            ? MiloColors.primary.withOpacity(0.05)
            : Colors.transparent,
        child: Container(
          padding: const EdgeInsets.symmetric(
            horizontal: 20,
            vertical: 16,
          ),
          child: Row(
            children: [
              // Label
              Expanded(
                child: Text(
                  label,
                  style: GoogleFonts.inter(
                    fontSize: 15,
                    fontWeight: FontWeight.w400,
                    color: MiloColors.onSurface,
                  ),
                ),
              ),
              
              // Trailing content
              if (trailing != null)
                Text(
                  trailing!,
                  style: GoogleFonts.inter(
                    fontSize: 15,
                    fontWeight: FontWeight.w400,
                    color: MiloColors.onSurfaceVariant,
                  ),
                ),
              
              // Chevron for interactive rows
              if (showChevron) ...[
                const SizedBox(width: 8),
                Icon(
                  Icons.chevron_right,
                  size: 20,
                  color: MiloColors.onSurfaceVariant,
                ),
              ],
            ],
          ),
        ),
      ),
    );
  }
}
```

**Row Specification:**
| Property | Value | Notes |
|----------|-------|-------|
| Horizontal Padding | 20px | Aligned with section header |
| Vertical Padding | 16px | Touch-friendly height |
| Label Font | Inter Regular 15px | Body text |
| Label Color | `#FFFFFF` | `onSurface` |
| Trailing Font | Inter Regular 15px | Same as label |
| Trailing Color | `#ADAAAA` | `onSurfaceVariant` |
| Chevron Size | 20px | Material Icons chevron_right |
| Ripple Color | Primary @ 10% opacity | Interactive feedback |

---

### 5. Danger Zone Section — `_DangerZoneSection`

Special section for destructive actions.

```dart
/// Danger zone section with delete account button.
class _DangerZoneSection extends StatelessWidget {
  const _DangerZoneSection({
    required this.onDeleteAccount,
  });

  final VoidCallback onDeleteAccount;

  @override
  Widget build(BuildContext context) {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        _SectionHeader(
          'DANGER ZONE',
          color: MiloColors.error,
        ),
        const SizedBox(height: 12),
        _DeleteAccountCard(onTap: onDeleteAccount),
      ],
    );
  }
}
```

---

### 6. Delete Account Card — `_DeleteAccountCard`

```dart
/// Card-style button for delete account action.
class _DeleteAccountCard extends StatelessWidget {
  const _DeleteAccountCard({
    required this.onTap,
  });

  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.symmetric(horizontal: 20),
      child: Material(
        color: MiloColors.surfaceContainerLow,
        borderRadius: BorderRadius.circular(12),
        child: InkWell(
          onTap: onTap,
          borderRadius: BorderRadius.circular(12),
          splashColor: MiloColors.error.withOpacity(0.1),
          highlightColor: MiloColors.error.withOpacity(0.05),
          child: Container(
            padding: const EdgeInsets.all(16),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  'Delete Account',
                  style: GoogleFonts.inter(
                    fontSize: 15,
                    fontWeight: FontWeight.w600,
                    color: MiloColors.error,
                  ),
                ),
                const SizedBox(height: 4),
                Text(
                  'Permanently delete all your data',
                  style: GoogleFonts.inter(
                    fontSize: 13,
                    fontWeight: FontWeight.w400,
                    color: MiloColors.onSurfaceVariant,
                  ),
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }
}
```

**Card Specification:**
| Property | Value | Notes |
|----------|-------|-------|
| Background | `#131313` | `surfaceContainerLow` |
| Border Radius | 12px | Soft corners |
| Padding | 16px all sides | Comfortable touch target |
| Title Color | `#FF6B6B` | Error color for danger |
| Title Weight | SemiBold (600) | Emphasis |
| Subtitle Color | `#ADAAAA` | `onSurfaceVariant` |
| Subtitle Size | 13px | Smaller explanatory text |

---

### 7. Delete Confirmation Dialog — `_DeleteConfirmationDialog`

```dart
/// Confirmation dialog for delete account action.
class _DeleteConfirmationDialog extends StatelessWidget {
  const _DeleteConfirmationDialog({
    required this.onConfirm,
  });

  final VoidCallback onConfirm;

  @override
  Widget build(BuildContext context) {
    return AlertDialog(
      backgroundColor: MiloColors.surfaceContainerHigh,
      shape: RoundedRectangleBorder(
        borderRadius: BorderRadius.circular(16),
      ),
      title: Text(
        'Delete your account?',
        style: GoogleFonts.manrope(
          fontSize: 20,
          fontWeight: FontWeight.w600,
          color: MiloColors.onSurface,
        ),
      ),
      content: Text(
        'This will permanently delete all your data including watch history, '
        'preferences, and conversations. This cannot be undone.',
        style: GoogleFonts.inter(
          fontSize: 14,
          fontWeight: FontWeight.w400,
          color: MiloColors.onSurfaceVariant,
          height: 1.5,
        ),
      ),
      actions: [
        // Cancel button
        TextButton(
          onPressed: () => Navigator.of(context).pop(false),
          child: Text(
            'Cancel',
            style: GoogleFonts.inter(
              fontSize: 14,
              fontWeight: FontWeight.w600,
              color: MiloColors.onSurface,
            ),
          ),
        ),
        
        // Confirm button
        TextButton(
          onPressed: onConfirm,
          child: Text(
            'Delete',
            style: GoogleFonts.inter(
              fontSize: 14,
              fontWeight: FontWeight.w600,
              color: MiloColors.error,
            ),
          ),
        ),
      ],
    );
  }
}
```

**Dialog Specification:**
| Property | Value | Notes |
|----------|-------|-------|
| Background | `#262626` | `surfaceContainerHigh` |
| Border Radius | 16px | Soft modal corners |
| Title Font | Manrope SemiBold 20px | Headline style |
| Body Font | Inter Regular 14px | Readable paragraph |
| Line Height | 1.5 | Comfortable reading |
| Cancel Color | `#FFFFFF` | `onSurface` |
| Delete Color | `#FF6B6B` | Error color for destructive action |

---

### 8. Re-Authentication Dialog — `_ReAuthDialog`

```dart
/// Re-authentication dialog for security-sensitive actions.
/// 
/// Uses Google Sign-In to verify user identity before account deletion.
class _ReAuthDialog extends ConsumerStatefulWidget {
  const _ReAuthDialog();

  @override
  ConsumerState<_ReAuthDialog> createState() => _ReAuthDialogState();
}

class _ReAuthDialogState extends ConsumerState<_ReAuthDialog> {
  bool _isAuthenticating = false;
  String? _errorMessage;

  @override
  Widget build(BuildContext context) {
    return AlertDialog(
      backgroundColor: MiloColors.surfaceContainerHigh,
      shape: RoundedRectangleBorder(
        borderRadius: BorderRadius.circular(16),
      ),
      title: Text(
        'Confirm your identity',
        style: GoogleFonts.manrope(
          fontSize: 20,
          fontWeight: FontWeight.w600,
          color: MiloColors.onSurface,
        ),
      ),
      content: Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(
            'To delete your account, please sign in again to verify your identity.',
            style: GoogleFonts.inter(
              fontSize: 14,
              fontWeight: FontWeight.w400,
              color: MiloColors.onSurfaceVariant,
              height: 1.5,
            ),
          ),
          if (_errorMessage != null) ...[
            const SizedBox(height: 12),
            Text(
              _errorMessage!,
              style: GoogleFonts.inter(
                fontSize: 13,
                fontWeight: FontWeight.w400,
                color: MiloColors.error,
              ),
            ),
          ],
        ],
      ),
      actions: [
        // Cancel button
        TextButton(
          onPressed: _isAuthenticating 
              ? null 
              : () => Navigator.of(context).pop(false),
          child: Text(
            'Cancel',
            style: GoogleFonts.inter(
              fontSize: 14,
              fontWeight: FontWeight.w600,
              color: _isAuthenticating 
                  ? MiloColors.onSurfaceVariant 
                  : MiloColors.onSurface,
            ),
          ),
        ),
        
        // Sign in button
        TextButton(
          onPressed: _isAuthenticating ? null : _handleReAuth,
          child: _isAuthenticating
              ? const SizedBox(
                  width: 16,
                  height: 16,
                  child: CircularProgressIndicator(
                    strokeWidth: 2,
                    color: MiloColors.primary,
                  ),
                )
              : Text(
                  'Sign In',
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

  Future<void> _handleReAuth() async {
    setState(() {
      _isAuthenticating = true;
      _errorMessage = null;
    });

    try {
      final authService = ref.read(authServiceProvider);
      final success = await authService.signInSilently();
      
      if (!success) {
        // Silent sign-in failed, try interactive
        await authService.signIn();
      }

      if (!mounted) return;
      
      // Success - return true
      Navigator.of(context).pop(true);
      
    } catch (error) {
      setState(() {
        _isAuthenticating = false;
        _errorMessage = 'Authentication failed. Please try again.';
      });
    }
  }
}
```

---

## State Management

### Settings State Provider

```dart
/// Settings state including app version, build number, and delete account logic.
@riverpod
class SettingsState extends _$SettingsState {
  @override
  SettingsData build() {
    return SettingsData(
      appVersion: _getAppVersion(),
      buildNumber: _getBuildNumber(),
    );
  }

  /// Gets app version from package info
  String _getAppVersion() {
    // In production: PackageInfo.fromPlatform()
    return '0.1.0 (MVP)';
  }

  /// Gets build number from package info
  String _getBuildNumber() {
    // In production: PackageInfo.fromPlatform()
    return '123';
  }

  /// Deletes user account and all associated data
  Future<void> deleteAccount() async {
    final apiClient = ref.read(apiClientProvider);
    
    // Call DELETE /api/account endpoint
    await apiClient.delete('/account');
    
    // Clear local database
    final db = ref.read(appDatabaseProvider);
    await db.clearAllData();
    
    // Sign out handled by caller
  }
}

/// Immutable settings data
@freezed
class SettingsData with _$SettingsData {
  const factory SettingsData({
    required String appVersion,
    required String buildNumber,
  }) = _SettingsData;
}
```

**State Access Pattern:**
```dart
// In widget:
final settingsState = ref.watch(settingsStateProvider);

// Access version
Text(settingsState.appVersion);

// Delete account
await ref.read(settingsStateProvider.notifier).deleteAccount();
```

---

## Delete Account Flow

### Step-by-Step Process

```
┌─────────────────────────────────────────────────────────────────────┐
│                      Delete Account Flow                            │
│                                                                     │
│  1. User taps "Delete Account" card                                │
│           │                                                         │
│           ▼                                                         │
│  2. Show confirmation dialog                                       │
│      "Delete your account?"                                        │
│      [Cancel] [Delete]                                             │
│           │                                                         │
│           ├─ Cancel → Dismiss dialog                               │
│           │                                                         │
│           └─ Delete                                                │
│                │                                                   │
│                ▼                                                   │
│  3. Show re-authentication dialog                                 │
│      "Confirm your identity"                                       │
│      [Cancel] [Sign In]                                            │
│           │                                                         │
│           ├─ Cancel → Dismiss, abort flow                          │
│           │                                                         │
│           └─ Sign In                                               │
│                │                                                   │
│                ├─ Silent sign-in attempt                           │
│                │    │                                              │
│                │    ├─ Success → Continue                          │
│                │    └─ Fail → Interactive sign-in                  │
│                │                                                   │
│                ▼                                                   │
│  4. Re-auth success → Show loading spinner                        │
│           │                                                         │
│           ▼                                                         │
│  5. DELETE /api/account                                            │
│           │                                                         │
│           ├─ Success                                               │
│           │    │                                                   │
│           │    ├─ Clear local database                             │
│           │    ├─ Sign out                                         │
│           │    └─ Navigate to /auth                                │
│           │                                                         │
│           └─ Error                                                 │
│                │                                                   │
│                └─ Show error snackbar                              │
│                   "Failed to delete account: [error]"              │
└─────────────────────────────────────────────────────────────────────┘
```

### API Endpoint

**DELETE** `/api/account`

**Headers:**
```
Authorization: Bearer <firebase_token>
```

**Response:**
```json
{
  "success": true,
  "message": "Account deleted successfully"
}
```

**Error Codes:**
| Code | Meaning | Action |
|------|---------|--------|
| 401 | Unauthorized | Force re-authentication |
| 403 | Token expired | Refresh token and retry |
| 500 | Server error | Show error, allow retry |

---

## Navigation Integration

### Route Configuration (GoRouter)

```dart
// In app/router.dart
GoRoute(
  path: '/settings',
  name: 'settings',
  pageBuilder: (context, state) => MaterialPage(
    key: state.pageKey,
    child: const SettingsScreen(),
  ),
),
```

### Navigation from Profile

```dart
// In ProfileScreen
SettingsRow(
  label: 'Settings',
  showChevron: true,
  onTap: () => context.push('/settings'),
),
```

**Transition:**
- Type: Push (slide from right)
- Duration: Default Material (300ms)
- Curve: `Curves.easeInOut`
- Back: Top-left arrow or system back gesture

---

## External Links

### URL Launcher Configuration

**Android** (`android/app/src/main/AndroidManifest.xml`):
```xml
<queries>
  <intent>
    <action android:name="android.intent.action.VIEW" />
    <data android:scheme="https" />
  </intent>
</queries>
```

**iOS** (`ios/Runner/Info.plist`):
```xml
<key>LSApplicationQueriesSchemes</key>
<array>
  <string>https</string>
  <string>http</string>
</array>
```

### URL Constants

| Link | URL | Destination |
|------|-----|-------------|
| Terms of Service | `https://milo.app/terms` | External browser |
| Privacy Policy | `https://milo.app/privacy` | External browser |

---

## Accessibility

### Semantics

```dart
// Settings row with semantic label
Semantics(
  button: true,
  label: 'Open Terms of Service',
  child: SettingsRow(
    label: 'Terms of Service',
    onTap: () => _openUrl(_termsUrl),
  ),
)

// Delete account button
Semantics(
  button: true,
  label: 'Delete account - Warning: This is a destructive action',
  child: _DeleteAccountCard(onTap: _showDeleteDialog),
)
```

### Touch Targets

| Element | Minimum Height | Notes |
|---------|---------------|-------|
| Settings Row | 48px | 16px padding × 2 + text |
| Delete Card | 60px | Larger for emphasis |
| Dialog Buttons | 48px | Material default |

### Screen Reader

| Element | Announcement |
|---------|--------------|
| Back button | "Back button" |
| Settings row | "[Label], button" |
| Delete account | "Delete account, Warning: This is a destructive action, button" |
| Dialog | "Alert dialog: Delete your account?" |

---

## Design Tokens

### Colors

```dart
class MiloColors {
  // Surfaces
  static const Color surface = Color(0xFF0E0E0E);
  static const Color surfaceContainerLow = Color(0xFF131313);
  static const Color surfaceContainerHigh = Color(0xFF262626);
  
  // Text
  static const Color onSurface = Color(0xFFFFFFFF);
  static const Color onSurfaceVariant = Color(0xFFADAAAA);
  
  // Accent
  static const Color primary = Color(0xFF84ADFF);
  static const Color primaryDim = Color(0xFF0070EA);
  
  // Status
  static const Color error = Color(0xFFFF6B6B);
}
```

### Typography

```dart
// Section headers (label-sm)
GoogleFonts.inter(
  fontSize: 11,
  fontWeight: FontWeight.w600,
  letterSpacing: 0.5,
  color: MiloColors.onSurfaceVariant,
)

// Row labels (body-md)
GoogleFonts.inter(
  fontSize: 15,
  fontWeight: FontWeight.w400,
  color: MiloColors.onSurface,
)

// AppBar title (headline-sm)
GoogleFonts.manrope(
  fontSize: 20,
  fontWeight: FontWeight.w600,
  color: MiloColors.onSurface,
)

// Dialog title (headline-md)
GoogleFonts.manrope(
  fontSize: 20,
  fontWeight: FontWeight.w600,
  color: MiloColors.onSurface,
)
```

### Spacing

| Token | Value | Usage |
|-------|-------|-------|
| Section padding (vertical) | 24px | Top/bottom of ListView |
| Section spacing | 32px | Between sections |
| Row padding (horizontal) | 20px | Left/right edge alignment |
| Row padding (vertical) | 16px | Touch-friendly height |
| Header spacing | 12px | Header to first row |
| Card padding | 16px | All sides |
| Card border radius | 12px | Soft corners |

---

## Testing Considerations

### Unit Tests

```dart
// Test settings state
test('SettingsState provides app version', () {
  final container = ProviderContainer();
  final state = container.read(settingsStateProvider);
  
  expect(state.appVersion, isNotEmpty);
  expect(state.buildNumber, isNotEmpty);
});

// Test delete account
test('deleteAccount calls API and clears database', () async {
  final container = ProviderContainer(
    overrides: [
      apiClientProvider.overrideWithValue(mockApiClient),
      appDatabaseProvider.overrideWithValue(mockDatabase),
    ],
  );
  
  await container.read(settingsStateProvider.notifier).deleteAccount();
  
  verify(() => mockApiClient.delete('/account')).called(1);
  verify(() => mockDatabase.clearAllData()).called(1);
});
```

### Widget Tests

```dart
testWidgets('SettingsScreen displays all sections', (tester) async {
  await tester.pumpWidget(
    ProviderScope(
      child: MaterialApp(
        home: SettingsScreen(),
      ),
    ),
  );
  
  expect(find.text('ABOUT'), findsOneWidget);
  expect(find.text('LEGAL'), findsOneWidget);
  expect(find.text('DANGER ZONE'), findsOneWidget);
  expect(find.text('Version'), findsOneWidget);
  expect(find.text('Delete Account'), findsOneWidget);
});

testWidgets('Tapping Terms of Service opens URL', (tester) async {
  await tester.pumpWidget(
    ProviderScope(
      child: MaterialApp(
        home: SettingsScreen(),
      ),
    ),
  );
  
  await tester.tap(find.text('Terms of Service'));
  await tester.pump();
  
  // Verify url_launcher was called
  expect(urlLauncherCalls, contains('https://milo.app/terms'));
});

testWidgets('Delete account shows confirmation dialog', (tester) async {
  await tester.pumpWidget(
    ProviderScope(
      child: MaterialApp(
        home: SettingsScreen(),
      ),
    ),
  );
  
  await tester.tap(find.text('Delete Account'));
  await tester.pumpAndSettle();
  
  expect(find.text('Delete your account?'), findsOneWidget);
  expect(find.text('Cancel'), findsOneWidget);
  expect(find.text('Delete'), findsOneWidget);
});
```

### Integration Tests

```dart
testWidgets('Complete delete account flow', (tester) async {
  // Setup
  await tester.pumpWidget(MyApp());
  
  // Navigate to settings
  await tester.tap(find.text('Settings'));
  await tester.pumpAndSettle();
  
  // Tap delete account
  await tester.tap(find.text('Delete Account'));
  await tester.pumpAndSettle();
  
  // Confirm in first dialog
  await tester.tap(find.text('Delete'));
  await tester.pumpAndSettle();
  
  // Sign in for re-auth
  await tester.tap(find.text('Sign In'));
  await tester.pumpAndSettle();
  
  // Wait for deletion and navigation
  await tester.pumpAndSettle();
  
  // Should be on auth screen
  expect(find.byType(AuthScreen), findsOneWidget);
});
```

---

## File Structure

```
lib/features/settings/
├── data/
│   └── settings_repository.dart     # API calls for account deletion
│
├── presentation/
│   ├── settings_screen.dart          # Main screen
│   └── settings_state.dart           # Riverpod state provider
│   └── settings_state.g.dart         # Generated
│
└── widgets/
    ├── settings_section.dart         # Section grouping widget
    ├── settings_row.dart             # Individual row widget
    ├── delete_account_card.dart      # Danger zone card
    ├── delete_confirmation_dialog.dart
    └── re_auth_dialog.dart
```

**Alternative (simpler structure for MVP):**

```
lib/features/settings/
└── presentation/
    ├── settings_screen.dart          # All widgets in one file
    └── settings_state.dart           # State provider
```

---

## Dependencies

```yaml
# pubspec.yaml
dependencies:
  flutter:
    sdk: flutter
  google_fonts: ^6.1.0
  flutter_riverpod: ^2.5.0
  riverpod_annotation: ^2.3.0
  url_launcher: ^6.2.0              # External links
  package_info_plus: ^5.0.0         # App version/build number
  freezed_annotation: ^2.4.0

dev_dependencies:
  riverpod_generator: ^2.3.0
  build_runner: ^2.4.0
  freezed: ^2.4.0
```

---

## Package Info Implementation

### Getting App Version

```dart
import 'package:package_info_plus/package_info_plus.dart';

/// Settings state with real app version/build from PackageInfo
@riverpod
class SettingsState extends _$SettingsState {
  PackageInfo? _packageInfo;

  @override
  Future<SettingsData> build() async {
    _packageInfo = await PackageInfo.fromPlatform();
    
    return SettingsData(
      appVersion: '${_packageInfo!.version} (${_packageInfo!.buildSignature})',
      buildNumber: _packageInfo!.buildNumber,
    );
  }
  
  // ... rest of implementation
}
```

### Alternative: Eager Loading

```dart
/// Provider for PackageInfo (loaded at app start)
@riverpod
Future<PackageInfo> packageInfo(PackageInfoRef ref) async {
  return await PackageInfo.fromPlatform();
}

/// Settings state using eager-loaded PackageInfo
@riverpod
class SettingsState extends _$SettingsState {
  @override
  SettingsData build() {
    final packageInfo = ref.watch(packageInfoProvider).value;
    
    return SettingsData(
      appVersion: packageInfo != null
          ? '${packageInfo.version} (${packageInfo.buildSignature})'
          : 'Loading...',
      buildNumber: packageInfo?.buildNumber ?? '...',
    );
  }
}
```

---

## Error Handling

### Network Errors

```dart
Future<void> deleteAccount() async {
  try {
    final apiClient = ref.read(apiClientProvider);
    await apiClient.delete('/account');
  } on DioException catch (e) {
    if (e.response?.statusCode == 401) {
      throw AuthException('Session expired. Please sign in again.');
    } else if (e.response?.statusCode == 403) {
      throw AuthException('Permission denied. Please verify your identity.');
    } else {
      throw ApiException('Failed to delete account: ${e.message}');
    }
  }
}
```

### Re-Auth Errors

```dart
Future<void> _handleReAuth() async {
  try {
    final authService = ref.read(authServiceProvider);
    await authService.signIn();
  } on AuthException catch (e) {
    setState(() {
      _errorMessage = e.message;
    });
  } catch (e) {
    setState(() {
      _errorMessage = 'Authentication failed. Please try again.';
    });
  }
}
```

### URL Launch Errors

```dart
void _openUrl(BuildContext context, String url) async {
  try {
    final uri = Uri.parse(url);
    if (await canLaunchUrl(uri)) {
      await launchUrl(uri, mode: LaunchMode.externalApplication);
    } else {
      throw Exception('Cannot launch URL');
    }
  } catch (e) {
    if (context.mounted) {
      ScaffoldMessenger.of(context).showSnackBar(
        SnackBar(
          content: Text('Could not open link: $e'),
          backgroundColor: MiloColors.error,
        ),
      );
    }
  }
}
```

---

## Platform-Specific Considerations

### Android

**Back Button Handling:**
- System back button automatically pops the route
- No custom handling needed

**URL Launcher:**
- Requires `<queries>` declaration in `AndroidManifest.xml`
- Opens in Chrome Custom Tabs by default

### iOS

**Back Gesture:**
- Swipe from left edge to pop
- Automatically enabled with Material navigation

**URL Launcher:**
- Opens in SFSafariViewController by default
- Returns to app when done

---

## Future Enhancements

### Post-MVP Features

| Feature | Description | Priority |
|---------|-------------|----------|
| Export Data | Download user data before deletion | Medium |
| Account Suspension | Temporary suspension instead of deletion | Low |
| Notification Settings | Push notification preferences | High |
| Theme Selection | Light/dark mode toggle | Medium |
| Language Selection | Localization support | Low |

### Additional Settings Sections

```dart
// Notifications Section
_SettingsSection(
  header: 'NOTIFICATIONS',
  children: [
    SettingsRow(
      label: 'Push Notifications',
      trailing: SwitchWidget(),
    ),
    SettingsRow(
      label: 'Email Updates',
      trailing: SwitchWidget(),
    ),
  ],
),

// Preferences Section
_SettingsSection(
  header: 'PREFERENCES',
  children: [
    SettingsRow(
      label: 'Theme',
      trailing: 'Dark',
      showChevron: true,
      onTap: () => _showThemePicker(),
    ),
    SettingsRow(
      label: 'Language',
      trailing: 'English',
      showChevron: true,
      onTap: () => _showLanguagePicker(),
    ),
  ],
),
```

---

## Performance Considerations

### Lazy Loading

- Settings screen loads synchronously (no heavy operations)
- PackageInfo cached in provider (loaded once at app start)
- No image assets to load

### Memory

- Minimal state (app version + build number strings)
- Dialogs disposed automatically when popped
- No long-lived subscriptions

### Network

- Only one API call: DELETE /account
- No continuous polling or streaming
- URL launches happen outside app process

---

## Security Considerations

### Re-Authentication

**Why Required:**
- Verifies user still has access to Google account
- Prevents deletion if device is stolen/unattended
- Meets security best practices for destructive actions

**Implementation:**
1. Silent sign-in first (if token cached)
2. Interactive sign-in if silent fails
3. Fresh token ensures current session

### Token Handling

```dart
// Never log tokens
logger.debug('Deleting account for user: ${userId}'); // OK
logger.debug('Token: ${authToken}'); // NEVER

// Use secure storage
await secureStorage.delete(key: 'auth_token');
await secureStorage.delete(key: 'refresh_token');
```

### Data Deletion

**Backend Requirements:**
- Delete all user data (conversations, messages, preferences)
- Delete provider connections (AniList, Trakt tokens)
- Anonymize or delete analytics data
- Cascade delete all foreign key relationships

**Frontend Requirements:**
- Clear local database
- Delete secure storage
- Clear image cache
- Reset provider state

---

## Notes

- Settings screen uses standard Material AppBar (not MiloTopBar)
- No bottom navigation visible (push navigation)
- Back button automatically included by Material
- Licenses screen is Flutter's built-in `showLicensePage`
- Delete account is irreversible - no undo or recovery
- Re-auth uses existing Google Sign-In flow
- External links open in browser, not in-app WebView

