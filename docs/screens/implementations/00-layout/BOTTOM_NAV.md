# Bottom Navigation Bar Implementation

**Component:** `MiloBottomNav`  
**Location:** `lib/app/shell/milo_bottom_nav.dart`

---

## Design Specification Reference

See [SCREENS.md Section 1.2: Bottom Navigation Bar](../../SCREENS.md#12-bottom-navigation-bar)

---

## Visual Specification

```
┌─────────────────────────────────────────────────────────────┐
│ ╭─────────────────────────────────────────────────────────╮ │
│ │                                                         │ │
│ │   ◇          ●            ◇            ◇               │ │
│ │ Discover    Chat        Library      Profile             │ │
│ ╰─────────────────────────────────────────────────────────╯ │
│        Docked bar (solid backing + subtle blur)            │
│                         72px height                          │
├─────────────────────────────────────────────────────────────┤
│                      ← Safe Area →                          │
└─────────────────────────────────────────────────────────────┘
```

---

## Component Structure

```
MiloBottomNav
└── Padding (bottom safe area)
    └── ClipRect (for blur containment)
        └── BackdropFilter (subtle blur)
            └── Container (72px, solid backing)
                └── Border (top edge only, 12% opacity)
                    └── Row
                        └── _NavItem × 4
                            └── Stack
                                ├── AnimatedContainer (active tab marker)
                                └── Column
                                    ├── AnimatedSwitcher (icon)
                                    └── Text (label)
```

---

## Tab Configuration

| Index | Tab | Route | Icon (Inactive) | Icon (Active) |
|-------|-----|-------|-----------------|---------------|
| 0 | Discover | `/home/discover` | `Icons.explore_outlined` | `Icons.explore` |
| 1 | Chat | `/home/chat` | `Icons.chat_bubble_outline` | `Icons.chat_bubble` |
| 2 | Library | `/home/library` | `Icons.menu_book_outlined` | `Icons.menu_book` |
| 3 | Profile | `/home/profile` | `Icons.person_outline` | `Icons.person` |

**Default Tab:** Chat (index 1) — This is the home screen per product spec.

---

## Implementation Details

### 1. Tab Data Model

```dart
/// Configuration for a single navigation tab
class NavTab {
  const NavTab({
    required this.label,
    required this.outlinedIcon,
    required this.filledIcon,
    required this.route,
  });

  final String label;
  final IconData outlinedIcon;
  final IconData filledIcon;
  final String route;
}

/// All navigation tabs in display order
const kNavTabs = [
  NavTab(
    label: 'Discover',
    outlinedIcon: Icons.explore_outlined,
    filledIcon: Icons.explore,
    route: '/home/discover',
  ),
  NavTab(
    label: 'Chat',
    outlinedIcon: Icons.chat_bubble_outline,
    filledIcon: Icons.chat_bubble,
    route: '/home/chat',
  ),
  NavTab(
    label: 'Library',
    outlinedIcon: Icons.menu_book_outlined,
    filledIcon: Icons.menu_book,
    route: '/home/library',
  ),
  NavTab(
    label: 'Profile',
    outlinedIcon: Icons.person_outline,
    filledIcon: Icons.person,
    route: '/home/profile',
  ),
];

/// Default tab index (Chat)
const kDefaultTabIndex = 1;
```

### 2. Main Widget — `MiloBottomNav`

```dart
import 'dart:ui';

/// Docked bottom navigation bar for main app tabs.
/// 
/// Features:
/// - Solid backing with subtle blur and top border
/// - Animated active tab marker
/// - Icon transitions between outlined/filled variants
/// - Proper safe area handling
class MiloBottomNav extends StatelessWidget {
  const MiloBottomNav({
    super.key,
    required this.currentIndex,
    required this.onTap,
  });

  /// Currently selected tab index
  final int currentIndex;
  
  /// Callback when a tab is tapped
  final ValueChanged<int> onTap;

  /// Fixed bar height (excluding safe area)
  static const double barHeight = 72.0;
  
  /// Backdrop blur sigma
  static const double blurSigma = 12.0;

  @override
  Widget build(BuildContext context) {
    final bottomPadding = MediaQuery.paddingOf(context).bottom;

    return Padding(
      padding: EdgeInsets.only(bottom: bottomPadding),
      child: ClipRect(
        child: BackdropFilter(
          filter: ImageFilter.blur(sigmaX: blurSigma, sigmaY: blurSigma),
          child: Container(
            height: barHeight,
            decoration: BoxDecoration(
              color: MiloColors.surfaceContainerLow,
              border: Border(
                top: BorderSide(
                  color: MiloColors.outlineVariant.withOpacity(0.12),
                  width: 1,
                ),
              ),
            ),
            child: Row(
              children: [
                for (int i = 0; i < kNavTabs.length; i++)
                  Expanded(
                    child: _NavItem(
                      tab: kNavTabs[i],
                      isSelected: i == currentIndex,
                      onTap: () => onTap(i),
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

### 3. Navigation Item — `_NavItem`

```dart
class _NavItem extends StatelessWidget {
  const _NavItem({
    required this.tab,
    required this.isSelected,
    required this.onTap,
  });

  final NavTab tab;
  final bool isSelected;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    return GestureDetector(
      onTap: onTap,
      behavior: HitTestBehavior.opaque,
      child: Center(
        child: Stack(
          alignment: Alignment.center,
          children: [
            // Pill indicator (behind)
            _PillIndicator(isVisible: isSelected),
            // Icon + Label (foreground)
            Padding(
              padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 8),
              child: Column(
                mainAxisSize: MainAxisSize.min,
                children: [
                  _AnimatedIcon(
                    outlinedIcon: tab.outlinedIcon,
                    filledIcon: tab.filledIcon,
                    isSelected: isSelected,
                  ),
                  const SizedBox(height: 4),
                  _Label(
                    text: tab.label,
                    isSelected: isSelected,
                  ),
                ],
              ),
            ),
          ],
        ),
      ),
    );
  }
}
```

### 4. Pill Indicator — `_PillIndicator`

```dart
/// Animated pill background for active tab.
/// 
/// Specification:
/// - Size: icon width + 28px horizontal, icon height + 8px vertical
/// - Background: primary @ 18% opacity
/// - Corner radius: 20px
/// - Animation: 250ms ease-out
class _PillIndicator extends StatelessWidget {
  const _PillIndicator({required this.isVisible});

  final bool isVisible;

  @override
  Widget build(BuildContext context) {
    return AnimatedContainer(
      duration: const Duration(milliseconds: 250),
      curve: Curves.easeOut,
      width: isVisible ? 64 : 0,
      height: isVisible ? 32 : 0,
      decoration: BoxDecoration(
        color: isVisible
            ? MiloColors.primary.withOpacity(0.18)
            : Colors.transparent,
        borderRadius: BorderRadius.circular(20),
      ),
    );
  }
}
```

**Pill Indicator Specification:**

| Property | Value |
|----------|-------|
| Width | 64px (icon + padding) |
| Height | 32px |
| Background | `#84ADFF` @ 18% opacity |
| Corner Radius | 20px |
| Animation Duration | 250ms |
| Animation Curve | `Curves.easeOut` |

### 5. Animated Icon — `_AnimatedIcon`

```dart
/// Icon that transitions between outlined and filled variants.
class _AnimatedIcon extends StatelessWidget {
  const _AnimatedIcon({
    required this.outlinedIcon,
    required this.filledIcon,
    required this.isSelected,
  });

  final IconData outlinedIcon;
  final IconData filledIcon;
  final bool isSelected;

  @override
  Widget build(BuildContext context) {
    final icon = isSelected ? filledIcon : outlinedIcon;
    final color = isSelected
        ? MiloColors.primary
        : MiloColors.onSurfaceVariant.withOpacity(0.5);

    return AnimatedSwitcher(
      duration: const Duration(milliseconds: 250),
      child: Icon(
        icon,
        key: ValueKey(isSelected),
        size: 24,
        color: color,
      ),
    );
  }
}
```

**Icon States:**

| State | Icon Variant | Color |
|-------|--------------|-------|
| Inactive | Outlined | `#ADAAAA` @ 50% opacity |
| Active | Filled | `#84ADFF` (primary) |

### 6. Label — `_Label`

```dart
/// Tab label text with animated color transition.
class _Label extends StatelessWidget {
  const _Label({
    required this.text,
    required this.isSelected,
  });

  final String text;
  final bool isSelected;

  @override
  Widget build(BuildContext context) {
    final color = isSelected
        ? MiloColors.primary
        : MiloColors.onSurfaceVariant.withOpacity(0.5);

    return AnimatedDefaultTextStyle(
      duration: const Duration(milliseconds: 250),
      style: TextStyle(
        fontFamily: 'Inter',
        fontSize: 12,
        fontWeight: FontWeight.w500,
        letterSpacing: 0.24, // +0.02em
        color: color,
      ),
      child: Text(text),
    );
  }
}
```

**Label Typography:**

| Property | Value |
|----------|-------|
| Font Family | Inter |
| Font Weight | Medium (500) |
| Font Size | 12px |
| Letter Spacing | +0.02em (0.24px) |
| Color (Inactive) | `#ADAAAA` @ 50% opacity |
| Color (Active) | `#84ADFF` (primary) |

---

## Docked Bar Details

The persistent bottom nav uses a quiet docked-bar treatment with a solid backing, contained blur, and top border:

| Property | Value |
|----------|-------|
| Background Color | `surfaceContainerLow` (#131313) |
| Background Opacity | solid or near-solid backing |
| Backdrop Blur | subtle, contained blur |
| Top Border | `outlineVariant` @ 12% opacity, 1px |
| Corner Radius | None (full-width bar) |

**Implementation Pattern:**

```dart
ClipRect(
  child: BackdropFilter(
    filter: ImageFilter.blur(sigmaX: 12, sigmaY: 12),
    child: Container(
      decoration: BoxDecoration(
        color: MiloColors.surfaceContainerLow,
        border: Border(
          top: BorderSide(
            color: MiloColors.outlineVariant.withOpacity(0.12),
            width: 1,
          ),
        ),
      ),
      // ...
    ),
  ),
)
```

**Why `ClipRect` wrapping `BackdropFilter`:**
- Limits blur effect to the nav bar area only
- Prevents blur from affecting the entire screen
- Better performance than unbounded blur

---

## Tap Behavior

| Action | Result |
|--------|--------|
| Tap inactive tab | Switch to that tab |
| Tap active tab | Scroll to top of current tab content |
| Double tap | No special behavior |
| Long press | No action (reserved for future) |

### Scroll-to-Top on Active Tab Tap

```dart
// In main_shell.dart or tab screen
void _handleNavTap(int index) {
  if (index == currentIndex) {
    // Already on this tab — scroll to top
    _scrollToTop();
  } else {
    // Switch to new tab
    navigationShell.goBranch(index);
  }
}

void _scrollToTop() {
  // Use a ScrollController or PrimaryScrollController
  if (_scrollController.hasClients) {
    _scrollController.animateTo(
      0,
      duration: const Duration(milliseconds: 300),
      curve: Curves.easeOut,
    );
  }
}
```

---

## Safe Area Handling

The bottom navigation must account for system navigation (Android) and home indicator (iOS).
It stays docked to the bottom edge and uses safe-area padding instead of floating above content.

```dart
final bottomPadding = MediaQuery.paddingOf(context).bottom;

return Padding(
  padding: EdgeInsets.only(bottom: bottomPadding),
  child: /* 72px bar content */,
);
```

This ensures:
- Bar content is always 72px tall
- System UI area is clear below the bar
- Content scrolls behind the bar (with `extendBody: true`)

---

## Visibility Rules

| Context | Bottom Nav Visible |
|---------|--------------------|
| Main tabs (Chat, Discover, Library, Profile) | ✅ Yes |
| Nested routes within tabs | ✅ Yes |
| Onboarding screens | ❌ No |
| OAuth WebView | ❌ No |
| Full-screen modals | ❌ No |
| Title detail sheet (peek) | ✅ Yes (visible below sheet) |
| Title detail sheet (expanded) | ❌ No (covered by sheet) |

---

## Integration with go_router

### In Main Shell

```dart
class MainShell extends StatelessWidget {
  const MainShell({
    super.key,
    required this.navigationShell,
  });

  final StatefulNavigationShell navigationShell;

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      backgroundColor: MiloColors.surface,
      extendBody: true, // Content extends behind nav bar
      body: Column(
        children: [
          const MiloTopBar(),
          Expanded(child: navigationShell),
        ],
      ),
      bottomNavigationBar: MiloBottomNav(
        currentIndex: navigationShell.currentIndex,
        onTap: (index) => _handleTap(context, index),
      ),
    );
  }

  void _handleTap(BuildContext context, int index) {
    navigationShell.goBranch(
      index,
      // If already on this branch, go to initial location
      initialLocation: index == navigationShell.currentIndex,
    );
  }
}
```

### Router Configuration

See [MAIN_SHELL.md](./MAIN_SHELL.md) for complete router setup.

---

## Keyboard Handling

When the keyboard opens, the bottom nav should remain docked and visible while the body resizes.

```dart
Scaffold(
  resizeToAvoidBottomInset: true, // Body resizes above keyboard
  extendBody: true, // Content extends behind nav when keyboard closed
  // ...
)
```

If you need the nav bar to lift above the keyboard (not typical for nav bars):

```dart
bottomNavigationBar: AnimatedPadding(
  duration: const Duration(milliseconds: 200),
  padding: EdgeInsets.only(
    bottom: MediaQuery.viewInsetsOf(context).bottom,
  ),
  child: MiloBottomNav(...),
)
```

---

## Accessibility

```dart
Semantics(
  label: '${tab.label} tab${isSelected ? ", selected" : ""}',
  button: true,
  selected: isSelected,
  child: _NavItem(...),
)
```

| Aspect | Implementation |
|--------|----------------|
| Labels | Each tab has a semantic label |
| Selection | Announces "selected" state |
| Button role | Marked as interactive button |
| Focus traversal | Tabs focusable in order |

---

## Performance Considerations

1. **Blur Performance:** `BackdropFilter` can be expensive. The `ClipRect` wrapper limits the blur area, improving performance.

2. **Animation Efficiency:** Use `AnimatedContainer` and `AnimatedSwitcher` which are optimized for simple transitions.

3. **Rebuild Scope:** Only `_NavItem` widgets rebuild when selection changes, not the entire bar.

4. **Icon Caching:** Material icons are cached by Flutter's icon system.

---

## Testing Considerations

### Widget Tests

```dart
testWidgets('renders all four tabs', (tester) async {
  await tester.pumpWidget(
    MaterialApp(
      home: Scaffold(
        bottomNavigationBar: MiloBottomNav(
          currentIndex: 0,
          onTap: (_) {},
        ),
      ),
    ),
  );

  expect(find.text('Discover'), findsOneWidget);
  expect(find.text('Chat'), findsOneWidget);
  expect(find.text('Library'), findsOneWidget);
  expect(find.text('Profile'), findsOneWidget);
});

testWidgets('calls onTap with correct index', (tester) async {
  int? tappedIndex;
  
  await tester.pumpWidget(
    MaterialApp(
      home: Scaffold(
        bottomNavigationBar: MiloBottomNav(
          currentIndex: 0,
          onTap: (index) => tappedIndex = index,
        ),
      ),
    ),
  );

  await tester.tap(find.text('Chat'));
  expect(tappedIndex, 1);
});

testWidgets('shows active tab marker on selected tab', (tester) async {
  await tester.pumpWidget(
    MaterialApp(
      home: Scaffold(
        bottomNavigationBar: MiloBottomNav(
          currentIndex: 1,
          onTap: (_) {},
        ),
      ),
    ),
  );

  // Verify Chat tab has active styling
  final chatIcon = tester.widget<Icon>(
    find.byIcon(Icons.chat_bubble),
  );
  expect(chatIcon.color, MiloColors.primary);
});
```

---

## File Structure

```
lib/app/shell/
├── milo_bottom_nav.dart    # Main navigation widget
└── nav_tab.dart            # NavTab model + kNavTabs constant
```

Or combined in a single file if preferred.
