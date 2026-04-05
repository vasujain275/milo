# 04-Settings: Settings & Supporting Screens

**Version:** 0.1 (MVP)  
**Status:** Not Implemented  
**Last Updated:** April 2026

---

## 1. Overview

The settings module encompasses app preferences, legal information, account management, and supporting screens that provide consistent patterns across the app. This includes:

- **Settings Screen** — App preferences, legal info, and danger zone
- **OAuth WebView** — Streaming provider authentication flows
- **Empty States** — Consistent "Milo speaks first" approach
- **Loading States** — Skeleton loaders and streaming indicators

**Entry Point:**  
Settings are accessed from the Profile Tab → Account Section → Settings row.

**Design Philosophy:**  
Per product spec, Milo speaks first—empty states should feel conversational, not generic. Loading states maintain layout stability and communicate progress clearly.

---

## 2. Implementation Status

### Core Screens & Components

| Screen/Component | Status | Notes |
|-----------------|--------|-------|
| **Settings Screen** | ❌ Not implemented | Entry from Profile tab |
| **Licenses Screen** | ❌ Not implemented | Open source licenses |
| **OAuth WebView** | ❌ Not implemented | AniList/Trakt authentication |
| **Empty States Widget** | ❌ Not implemented | Reusable across app |
| **Skeleton Loader** | ❌ Not implemented | Consistent loading pattern |
| **Typing Indicator** | ❌ Not implemented | Chat streaming state |
| **Delete Account Flow** | ❌ Not implemented | Confirmation + re-auth |

### Settings Components

| Widget | Status | Purpose |
|--------|--------|---------|
| `SettingsSection` | ❌ Needed | Grouped settings container |
| `SettingsRow` | ❌ Needed | Individual menu item |
| `DangerZone` | ❌ Needed | Destructive actions section |

### Supporting Widgets

| Widget | Status | Purpose |
|--------|--------|---------|
| `EmptyState` | ❌ Needed | Milo-narrated empty states |
| `SkeletonLoader` | ❌ Needed | Content loading placeholders |
| `TypingIndicator` | ❌ Needed | Three-dot bounce animation |

**Current State:**
- No settings code exists beyond theme definition in `app/lib/app/theme/app_theme.dart`
- Empty and loading states are not centralized
- OAuth flows exist in provider feature but lack WebView wrapper
- Delete account flow not implemented

---

## 3. File Structure (Target)

```
app/lib/features/settings/
├── presentation/
│   ├── settings_screen.dart        # Main settings interface
│   └── licenses_screen.dart        # Open source licenses
├── widgets/
│   ├── settings_section.dart       # Section container with header
│   ├── settings_row.dart           # Menu item (icon + label + chevron)
│   └── danger_zone.dart            # Destructive actions section
└── data/
    └── settings_repository.dart    # Version info, license data

app/lib/core/oauth/
├── oauth_webview.dart              # Full-screen OAuth WebView
└── oauth_result.dart               # Result model (success/cancel/error)

app/lib/core/widgets/
├── empty_state.dart                # Milo-narrated empty states
├── skeleton_loader.dart            # Shimmer loading skeletons
└── typing_indicator.dart           # Three-dot chat animation
```

---

## 4. Screens Covered

This documentation covers sections 10-12 of SCREENS.md:

### Section 10: Supporting Screens

- **10.1 Settings Screen** — App preferences and legal info
- **10.2 Provider OAuth WebView** — In-app authentication flows

### Section 11: Empty States

- Chat (always has opening message, never empty)
- Discover (no recommendations yet)
- Library (no tracked titles)
- Library (filtered to empty)
- Search (no results)
- Taste Memory (new user)
- Provider Sync (no history found)

### Section 12: Loading States

- Skeleton loading (Discover, Library, Title Detail, Chat)
- Streaming loading (Chat typing indicator)
- Provider sync loading (multi-step progress)

---

## 5. Design Tokens

All screens follow the **Cinematic Noir** design system from `DESIGN.md`.

### Colors (from `MiloColors`)

| Token | Hex | Usage in Settings |
|-------|-----|-------------------|
| `surface` | `#0E0E0E` | Screen background (The Void) |
| `surfaceContainerLow` | `#131313` | Section backgrounds, skeleton base |
| `surfaceContainerHigh` | `#262626` | Menu items, interactive elements |
| `surfaceContainerHighest` | `#2E2E2E` | OAuth WebView background |
| `primary` | `#84ADFF` | CTAs, active states, "Ask Milo" actions |
| `primaryDim` | `#0070EA` | Button gradients, loading indicators |
| `onSurface` | `#FFFFFF` | Primary text, menu labels |
| `onSurfaceVariant` | `#ADAAAA` | Empty state messages, metadata |
| `outlineVariant` | `#2A2A2A` | Section dividers (at 15% opacity) |
| `error` | `#FF6B6B` | Delete account danger zone |

### Typography

| Element | Font | Weight | Size | Usage |
|---------|------|--------|------|-------|
| **Screen Title** | Manrope | SemiBold (600) | 20px | Settings header |
| **Section Headers** | Inter | Medium (500) | 14px | "About", "Legal", "Danger Zone" |
| **Menu Item Label** | Inter | Regular (400) | 16px | Settings rows |
| **Empty State Message** | Inter | Regular (400) | 16px | Centered messages |
| **Version Footer** | Inter | Regular (400) | 12px | Bottom of settings |
| **Danger Text** | Inter | Medium (500) | 16px | Delete account label |

### Spacing & Layout

| Element | Value | Purpose |
|---------|-------|---------|
| **Screen Padding (Horizontal)** | 16px | Standard content inset |
| **Section Spacing (Vertical)** | 24px | Between settings sections |
| **Menu Item Height** | 56px | Touch target for rows |
| **Menu Item Padding** | 16px horizontal | Inner spacing |
| **Section Header Padding** | 16px horizontal, 8px vertical | Compact header |
| **Empty State Icon Size** | 48px | Centered icon |
| **Empty State Max Width** | 280px | Message container |
| **Skeleton Corner Radius** | Match target element | Maintains layout |

### Special Effects

**Glassmorphism (OAuth WebView Nav Bar):**
- Background: `surfaceContainerLow` @ 70% opacity
- Backdrop Blur: 18px
- Border: `outlineVariant` @ 12% opacity (bottom edge only)

**Skeleton Shimmer Animation:**
- Background: `surfaceContainerLow`
- Shimmer: Subtle light sweep, 1.5s duration
- Direction: Left to right
- Gradient: Lighter center, fades to edges

**Typing Indicator Animation:**
- Style: Three dots sequential bounce
- Dot Size: 6px
- Dot Color: `onSurfaceVariant`
- Animation: 0.4s per dot, infinite loop

**Danger Zone Styling:**
- Text Color: `error` (`#FF6B6B`)
- Background: `surface` (no special treatment)
- Confirmation Dialog: Standard dialog with destructive action styling

---

## 6. Settings Screen Specifications

### Navigation

| Property | Value |
|----------|-------|
| Entry | Profile → Settings row |
| Transition | Push (slide from right) |
| Back | Top-left back arrow or system back |
| Exit | Returns to Profile Tab |

### Header

```
┌──────────────────────────────────┐
│  ← Settings                      │
└──────────────────────────────────┘
```

| Property | Value |
|----------|-------|
| Title | "Settings" |
| Font | Manrope SemiBold, 20px |
| Back Icon | Left arrow, 24px |
| Background | `surface` |
| Height | 56px (excluding safe area) |

### Sections

#### About Section

```
About
┌──────────────────────────────────┐
│ Version    0.1.0 (MVP)          │
│ Build      123                  │
└──────────────────────────────────┘
```

| Item | Content Type | Behavior |
|------|--------------|----------|
| Version | Read-only text | Display semantic version |
| Build | Read-only text | Display build number |

#### Legal Section

```
Legal
┌──────────────────────────────────┐
│ Terms of Service             →  │
│ Privacy Policy               →  │
│ Open Source Licenses         →  │
└──────────────────────────────────┘
```

| Item | Action | Destination |
|------|--------|-------------|
| Terms of Service | Open web link | External browser |
| Privacy Policy | Open web link | External browser |
| Open Source Licenses | Navigate | `LicensesScreen` |

#### Danger Zone Section

```
Danger Zone
┌──────────────────────────────────┐
│ Delete Account                   │
└──────────────────────────────────┘
```

| Item | Styling | Action |
|------|---------|--------|
| Delete Account | Red text (`error`) | Show confirmation dialog |

### Delete Account Flow

**Step 1: Tap "Delete Account"**

```
┌─────────────────────────────────────┐
│ Delete your account?                │
│                                     │
│ This will permanently delete all    │
│ your data including watch history,  │
│ preferences, and conversations.     │
│ This cannot be undone.              │
│                                     │
│  [Cancel]    [Delete Account]       │
└─────────────────────────────────────┘
```

| Element | Styling |
|---------|---------|
| Dialog Title | Manrope SemiBold, 18px |
| Message | Inter Regular, 14px, `onSurfaceVariant` |
| Cancel Button | Secondary style |
| Delete Button | `error` background, white text |

**Step 2: Confirm Delete**
- Require re-authentication (Google Sign-In)
- Show loading indicator during deletion
- On success: Sign out and return to Auth Screen
- On error: Show error toast, remain on Settings

---

## 7. OAuth WebView Specifications

Used for AniList and Trakt provider authentication.

### Layout

```
┌─────────────────────────────────────┐
│  Connect AniList              ✕     │
│  ━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━  │ ← Progress bar
├─────────────────────────────────────┤
│                                     │
│  [Provider auth page loads here]   │
│                                     │
│                                     │
└─────────────────────────────────────┘
```

### WebView Properties

| Property | Value |
|----------|-------|
| Presentation | Full screen modal |
| Background | `surface` |
| Navigation Bar | Top bar with title + close button |
| Safe Area | Respected |

### Navigation Bar

| Element | Specification |
|---------|---------------|
| Title | "Connect [Provider]" (Inter SemiBold, 16px) |
| Close Button | X icon, 24px, top-right, 16px padding |
| Loading Indicator | Linear progress bar below nav, `primary` color |
| Background | `surfaceContainerLow` @ 70% + 18px blur |
| Height | 56px (excluding safe area) |

### Flow Sequence

| Step | Screen/Action |
|------|---------------|
| 1 | User taps "Connect" on provider row (Profile or Provider Connect) |
| 2 | App opens `OAuthWebView` with provider auth URL |
| 3 | User logs in and authorizes app on provider site |
| 4 | Provider redirects to app callback URL |
| 5 | WebView intercepts redirect, extracts auth code |
| 6 | WebView closes automatically |
| 7 | App exchanges code for token, begins sync |
| 8 | Return to previous screen with success/failure toast |

### Success Handling

| Outcome | Result |
|---------|--------|
| Auth success | Close WebView → Show "Connected to [Provider]" toast → Begin sync |
| Auth cancelled (X tapped) | Close WebView → No toast → No state change |
| Auth error | Close WebView → Show "Failed to connect to [Provider]" error toast |
| Network error | Show error banner inside WebView → Allow retry |

### Data Model

```dart
/// Result of OAuth flow
@freezed
class OAuthResult with _$OAuthResult {
  const factory OAuthResult.success(String code) = OAuthSuccess;
  const factory OAuthResult.cancelled() = OAuthCancelled;
  const factory OAuthResult.error(String message) = OAuthError;
}
```

---

## 8. Empty States

Per product spec: **Milo speaks first**—empty states should feel conversational, not generic.

### Structure

```
EmptyState
├── Icon (optional, 48px)
├── Message (Milo-narrated, 16px)
└── ActionButton (optional)
```

### Style Specifications

| Property | Value |
|----------|-------|
| Icon Size | 48px |
| Icon Color | `onSurfaceVariant` @ 30% |
| Message Font | Inter Regular, 16px |
| Message Color | `onSurfaceVariant` |
| Message Max Width | 280px |
| Alignment | Center (both horizontal and vertical) |
| Position | Centered in available space |
| Action Button | Primary style, optional |

### Screen-Specific States

#### Chat (Never Empty)

Chat is never empty—Milo always has an opening message.

**Initial message:** "Hey! I'm Milo. Tell me what you like, and I'll help you find your next obsession."

#### Discover (No Recommendations Yet)

```
    🧭
I'm still learning your taste.
Let's chat first, and I'll start
curating recommendations just for you.

  [Start a conversation]
```

| Element | Content |
|---------|---------|
| Icon | Compass/explore icon |
| Message | "I'm still learning your taste. Let's chat first, and I'll start curating recommendations just for you." |
| Action | "Start a conversation" → Navigate to Chat Tab |

#### Library (No Tracked Titles)

```
    📚
Your library is empty. Tell me what
you've been watching, or search to
find something to track.

  [Search titles]
```

| Element | Content |
|---------|---------|
| Icon | Book/collection icon |
| Message | "Your library is empty. Tell me what you've been watching, or search to find something to track." |
| Action | "Search titles" → Focus search bar |

#### Library (Filtered to Empty)

```
    🔍
Nothing matches this filter.
Try 'All' to see everything
you've tracked.

  [Clear filter]
```

| Element | Content |
|---------|---------|
| Icon | Filter icon |
| Message | "Nothing matches this filter. Try 'All' to see everything you've tracked." |
| Action | "Clear filter" → Reset to "All" status |

#### Search (No Results)

```
    🔍
No results for 'Your Query'.
Try something else, or ask me—
I might know it by another name.

  [Ask Milo]
```

| Element | Content |
|---------|---------|
| Icon | Search icon |
| Message | "No results for '[query]'. Try something else, or ask me—I might know it by another name." |
| Action | "Ask Milo" → Open Chat with "What is [query]?" pre-filled |

#### Taste Memory (New User)

```
    💡
I haven't learned much about your
taste yet. The more we talk,
the better I'll understand you.

  [Let's chat]
```

| Element | Content |
|---------|---------|
| Icon | Brain/lightbulb icon |
| Message | "I haven't learned much about your taste yet. The more we talk, the better I'll understand you." |
| Action | "Let's chat" → Navigate to Chat Tab |

#### Provider Sync (No History Found)

```
    🔄
I connected to [Provider], but didn't
find any watch history. That's okay—
we can build your library together.
```

| Element | Content |
|---------|---------|
| Icon | Sync icon |
| Message | "I connected to [Provider], but didn't find any watch history. That's okay—we can build your library together." |
| Action | None (auto-dismiss or close button) |

### Implementation

**Reusable widget:**

```dart
class EmptyState extends StatelessWidget {
  final IconData? icon;
  final String message;
  final String? actionLabel;
  final VoidCallback? onAction;

  // ...implementation
}
```

**Usage pattern:**

```dart
// In Discover screen when no sections
EmptyState(
  icon: Icons.explore_outlined,
  message: "I'm still learning your taste. Let's chat first, "
           "and I'll start curating recommendations just for you.",
  actionLabel: "Start a conversation",
  onAction: () => context.go('/chat'),
)
```

---

## 9. Loading States

Loading states maintain layout stability and communicate progress clearly.

### Skeleton Loading

Skeletons match the exact dimensions of the content they replace.

#### Skeleton Style

| Property | Value |
|----------|-------|
| Background | `surfaceContainerLow` |
| Animation | Shimmer (subtle light sweep) |
| Duration | 1.5s |
| Direction | Left to right |
| Corner Radius | Match target element |

#### Shimmer Gradient

- Center: Lighter (`surfaceContainerHigh`)
- Edges: Base color (`surfaceContainerLow`)
- Width: 100px
- Travels full width of element

### Screen-Specific Loading

#### Discover Sections

| Element | Skeleton Dimensions |
|---------|---------------------|
| Section header | 120px × 20px rectangle |
| Title cards | 128px × 192px rectangles, 6 per row |
| Carousel | Horizontal scroll with 6 skeletons |
| Rows | 3 skeleton sections |

**Layout:**
```
┌─ ─ ─ ─ ─ ─ ─ ─ ┐  (Section header skeleton)

░░░  ░░░  ░░░  ░░░  ░░░  ░░░  (Title card skeletons)
```

#### Library Grid

| Element | Skeleton Dimensions |
|---------|---------------------|
| Filter tabs | 60px × 32px pills, 4 count |
| Title cards | Grid of 3 columns, card-sized rectangles |
| Cards per screen | ~12 visible |

#### Title Detail Sheet

| Element | Skeleton Dimensions |
|---------|---------------------|
| Poster | 100px × 150px rectangle |
| Title | 180px × 24px rectangle |
| Metadata | 120px × 16px rectangle |
| Synopsis | 3 lines of varying widths (90%, 95%, 70% of container) |

#### Chat (Loading History)

| Element | Skeleton Dimensions |
|---------|---------------------|
| Messages | Alternating left/right bubble shapes |
| Bubble sizes | Varied widths (40%-80% of container) |
| Count | 5-7 skeleton messages |

### Streaming Loading (Chat)

#### Waiting for Response

| State | Display |
|-------|---------|
| **Sending** | User bubble appears immediately |
| **Waiting** | Typing indicator in assistant bubble position |
| **Streaming** | Text appears progressively with blinking cursor |

#### Typing Indicator

```
●  ●  ●   (animated bounce)
```

| Property | Value |
|----------|-------|
| Style | Three dots animation |
| Dot Size | 6px diameter |
| Dot Color | `onSurfaceVariant` |
| Animation | Sequential bounce, 0.4s per dot |
| Timing | Dot 1 → Dot 2 (0.15s delay) → Dot 3 (0.15s delay) |
| Loop | Infinite |
| Position | Left-aligned, assistant bubble area |

**Animation sequence:**
1. All dots at baseline
2. Dot 1 bounces up 4px over 0.2s, returns over 0.2s
3. Dot 2 bounces (starts 0.15s after Dot 1)
4. Dot 3 bounces (starts 0.15s after Dot 2)
5. Repeat

### Provider Sync Loading

Multi-step progress with status updates.

| State | Display | Duration |
|-------|---------|----------|
| **Initial** | "Connecting to [Provider]..." + spinner | Until connection |
| **Fetching** | "Importing your watch history..." + spinner | While fetching |
| **Processing** | "Found X titles, processing..." + progress % | While syncing |
| **Complete** | "Done! I've added X titles to your library." | 2s then dismiss |

**Visual pattern:**
```
    🔄

Importing your watch history...

━━━━━━━━━━━━░░░░░░  75%
```

| Element | Styling |
|---------|---------|
| Icon | Sync icon, 32px, rotating animation |
| Status Text | Inter Regular, 14px, `onSurfaceVariant` |
| Progress Bar | `primary` color, 4px height, rounded |
| Count Text | Inter Medium, 12px, `onSurfaceVariant` |

---

## 10. State Management

All settings and supporting components use **Riverpod** for state management.

### Settings Providers

```dart
// App version info
final appVersionProvider = Provider<String>((ref) => '0.1.0');

// Build number
final buildNumberProvider = Provider<String>((ref) => 'TBD');

// Settings navigation
final settingsRouteProvider = Provider<GoRouter>(...);
```

### OAuth Providers

```dart
// OAuth flow state
final oauthStateProvider = StateNotifierProvider<OAuthNotifier, OAuthState>(...);

// Current provider being authenticated
final activeOAuthProviderProvider = StateProvider<String?>(...);

// OAuth result
final oauthResultProvider = StateProvider<OAuthResult?>(...);
```

**States:**
- `OAuthState.idle` → No flow in progress
- `OAuthState.loading` → WebView loading
- `OAuthState.success(code)` → Auth successful, exchanging token
- `OAuthState.error(message)` → Auth failed

### Delete Account Providers

```dart
// Delete account flow state
final deleteAccountStateProvider = StateNotifierProvider<DeleteAccountNotifier, DeleteAccountState>(...);
```

**States:**
- `DeleteAccountState.idle` → No action
- `DeleteAccountState.confirming` → Show dialog
- `DeleteAccountState.reauth` → Require Google Sign-In
- `DeleteAccountState.deleting` → API call in progress
- `DeleteAccountState.success` → Account deleted, sign out
- `DeleteAccountState.error(message)` → Show error

---

## 11. Navigation

Settings screens use **go_router** for navigation.

### Route Definitions

```dart
// In app/lib/app/router/routes.dart

GoRoute(
  path: '/settings',
  name: 'settings',
  builder: (context, state) => const SettingsScreen(),
  routes: [
    GoRoute(
      path: 'licenses',
      name: 'licenses',
      builder: (context, state) => const LicensesScreen(),
    ),
  ],
),
```

### Navigation Flow

| From | To | Trigger | Method |
|------|-----|---------|--------|
| Profile Tab | Settings | Tap "Settings" row | `context.push('/settings')` |
| Settings | Licenses | Tap "Open Source Licenses" | `context.push('/settings/licenses')` |
| Settings | Terms (External) | Tap "Terms of Service" | `launchUrl(termsUrl)` |
| Settings | Privacy (External) | Tap "Privacy Policy" | `launchUrl(privacyUrl)` |
| Settings | Profile Tab | Back button | `context.pop()` |
| Any screen | Chat (from Empty State) | Tap "Ask Milo" action | `context.go('/chat')` |

### OAuth WebView Flow

OAuth WebView is presented as a full-screen modal, not via go_router:

```dart
// From provider connection screen
final result = await Navigator.of(context).push<OAuthResult>(
  MaterialPageRoute(
    fullscreenDialog: true,
    builder: (_) => OAuthWebView(
      provider: ProviderType.anilist,
      authUrl: 'https://anilist.co/api/v2/oauth/authorize?...',
    ),
  ),
);
```

---

## 12. Design References

| Document | Section | Content |
|----------|---------|---------|
| **SCREENS.md** | Section 10 | Supporting Screens (Settings, OAuth WebView) |
| **SCREENS.md** | Section 11 | Empty States (all variants) |
| **SCREENS.md** | Section 12 | Loading States (skeletons, streaming) |
| **DESIGN.md** | All | Cinematic Noir design system |
| **02-home/PROFILE_SCREEN.md** | Section 4.3 | Account Section (Settings entry point) |
| **01-onboarding/PROVIDER_CONNECT.md** | All | OAuth flow (reused in settings) |

---

## 13. Implementation Checklist

### Phase 1: Settings Screen
- [ ] Create `SettingsScreen` layout
- [ ] Build `SettingsSection` widget
- [ ] Build `SettingsRow` widget (menu item)
- [ ] Add About section (version, build)
- [ ] Add Legal section (terms, privacy, licenses)
- [ ] Create `LicensesScreen` using Flutter's `LicensePage`
- [ ] Build `DangerZone` widget
- [ ] Implement delete account confirmation dialog
- [ ] Wire up navigation from Profile tab

### Phase 2: OAuth WebView
- [ ] Create `OAuthWebView` widget
- [ ] Build navigation bar with close button
- [ ] Add linear progress indicator
- [ ] Implement WebView with URL interception
- [ ] Handle auth success (extract code from redirect)
- [ ] Handle auth cancellation (close button)
- [ ] Handle auth errors (network issues, provider errors)
- [ ] Add loading states
- [ ] Create `OAuthResult` model
- [ ] Test with AniList and Trakt URLs

### Phase 3: Empty States
- [ ] Create `EmptyState` reusable widget
- [ ] Add icon, message, and optional action button
- [ ] Implement Discover empty state
- [ ] Implement Library empty states (no titles, filtered)
- [ ] Implement Search no results state
- [ ] Implement Taste Memory new user state
- [ ] Implement Provider Sync no history state
- [ ] Test navigation actions ("Ask Milo", "Start conversation")

### Phase 4: Loading States
- [ ] Create `SkeletonLoader` widget
- [ ] Implement shimmer animation
- [ ] Build Discover section skeletons
- [ ] Build Library grid skeletons
- [ ] Build Title Detail sheet skeletons
- [ ] Build Chat message skeletons
- [ ] Create `TypingIndicator` widget
- [ ] Implement three-dot bounce animation
- [ ] Add provider sync loading states
- [ ] Test all loading → content transitions

### Phase 5: Delete Account Flow
- [ ] Build confirmation dialog UI
- [ ] Implement re-authentication requirement
- [ ] Add delete account API call
- [ ] Handle success (sign out, navigate to Auth)
- [ ] Handle errors (show toast, stay on Settings)
- [ ] Add loading state during deletion
- [ ] Test full flow end-to-end

### Phase 6: Testing & Polish
- [ ] Add unit tests for providers
- [ ] Add widget tests for each component
- [ ] Test OAuth flow with real providers
- [ ] Test delete account flow
- [ ] Test empty state navigation
- [ ] Test skeleton loading → content transitions
- [ ] Accessibility review (tap targets, labels, screen readers)
- [ ] Performance testing (animation smoothness)

---

## 14. Testing Strategy

### Unit Tests

**Settings:**
- Version and build number retrieval
- Navigation to external URLs
- Delete account state transitions

**OAuth:**
- URL interception logic
- Auth code extraction from redirect
- Error handling (network, provider errors)

**Empty States:**
- Conditional rendering based on data state
- Action button navigation

**Loading States:**
- Skeleton dimension calculations
- Shimmer animation timing

### Widget Tests

**Settings Screen:**
- Renders all sections correctly
- Navigation to Licenses screen
- Delete account dialog appearance
- Back navigation

**OAuth WebView:**
- Navigation bar displays correctly
- Close button dismisses WebView
- Progress indicator shows during loading
- URL loading and error states

**Empty State:**
- Icon and message display correctly
- Action button triggers navigation
- Centered alignment
- Max width constraint

**Skeleton Loader:**
- Matches target dimensions
- Shimmer animation runs
- Corner radius matches target

**Typing Indicator:**
- Three dots render
- Bounce animation timing correct
- Infinite loop

### Integration Tests

**Settings Flow:**
- Profile → Settings → Back
- Settings → Licenses → Back
- Settings → Delete Account → Confirm → Re-auth → Success

**OAuth Flow:**
- Connect Provider → WebView → Auth → Success → Sync
- Connect Provider → WebView → Close → Cancelled
- Connect Provider → WebView → Error → Toast

**Empty State Flow:**
- Discover (empty) → "Start conversation" → Chat Tab
- Library (empty) → "Search titles" → Search focused
- Search (no results) → "Ask Milo" → Chat with pre-filled query

**Test files location:**
```
test/features/settings/
├── presentation/
│   ├── settings_screen_test.dart
│   └── licenses_screen_test.dart
├── widgets/
│   ├── settings_row_test.dart
│   └── danger_zone_test.dart
└── data/
    └── settings_repository_test.dart

test/core/
├── oauth/
│   └── oauth_webview_test.dart
└── widgets/
    ├── empty_state_test.dart
    ├── skeleton_loader_test.dart
    └── typing_indicator_test.dart
```

---

## 15. Future Enhancements

**Post-MVP:**
- [ ] Theme customization (if expanding beyond Cinematic Noir)
- [ ] Notification preferences
- [ ] Language selection
- [ ] Data export (library, conversations)
- [ ] Cache management settings
- [ ] Accessibility options (font size, reduced motion)
- [ ] Analytics opt-in/out
- [ ] Beta features toggle
- [ ] Account data download (GDPR compliance)
- [ ] Session management (active devices)
- [ ] Empty state illustration variants (more personality)
- [ ] Skeleton loader color customization
- [ ] Loading progress percentages

---

## 16. Related Documentation

| Document | Purpose |
|----------|---------|
| `SCREENS.md` (Sections 10-12) | Full specifications for supporting screens |
| `DESIGN.md` | Cinematic Noir design system |
| `02-home/PROFILE_SCREEN.md` | Profile Tab (Settings entry point) |
| `01-onboarding/PROVIDER_CONNECT.md` | OAuth flow patterns |
| `00-layout/README.md` | Global chrome and navigation |

---

**Next Steps:**

1. **Start with Empty States** (Phase 3) — Highest reusability across app
2. **Implement Loading States** (Phase 4) — Needed for all async operations
3. **Build Settings Screen** (Phase 1) — Core user-facing feature
4. **Add OAuth WebView** (Phase 2) — Enables provider connections
5. **Implement Delete Account** (Phase 5) — Compliance requirement
6. **Test thoroughly** — User flows, edge cases, animations

---

*This README provides a comprehensive overview of settings and supporting screens. Refer to `SCREENS.md` sections 10-12 for detailed specifications of each component.*
