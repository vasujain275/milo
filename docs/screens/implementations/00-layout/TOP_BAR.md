# Top Bar Implementation

**Component:** `MiloTopBar`  
**Location:** `lib/app/shell/milo_top_bar.dart`

---

## Design Specification Reference

See [SCREENS.md Section 1.1: Top Bar](../../SCREENS.md#11-top-bar)

---

## Visual Specification

```
┌─────────────────────────────────────────────────────────────┐
│                      ← Safe Area →                          │
├─────────────────────────────────────────────────────────────┤
│                                                             │
│                      milo •                                 │
│                      ↑     ↑                                │
│                 wordmark   status dot                       │
│                                                             │
├─────────────────────────────────────────────────────────────┤
│                     56px height                             │
└─────────────────────────────────────────────────────────────┘
```

---

## Component Structure

```
MiloTopBar (PreferredSizeWidget)
└── SafeArea (top only)
    └── Container (56px, #0E0E0E background)
        └── Row (centered, min width)
            ├── Text ("milo" wordmark)
            └── SizedBox (6px)
            └── ConnectionIndicator (status dot)
```

---

## Implementation Details

### 1. Main Widget — `MiloTopBar`

Implements `PreferredSizeWidget` for use with `Scaffold.appBar` or as a standalone header.

```dart
/// Milo minimal top bar with wordmark and connection status indicator.
/// 
/// This bar appears on all main tab screens. It is hidden during
/// onboarding, OAuth flows, and full-screen modals.
class MiloTopBar extends StatelessWidget implements PreferredSizeWidget {
  const MiloTopBar({super.key});

  /// Fixed height excluding safe area
  static const double barHeight = 56.0;

  @override
  Size get preferredSize => const Size.fromHeight(barHeight);

  @override
  Widget build(BuildContext context) {
    return Container(
      color: MiloColors.surface,
      child: SafeArea(
        bottom: false,
        child: SizedBox(
          height: barHeight,
          child: Center(
            child: Row(
              mainAxisSize: MainAxisSize.min,
              children: const [
                _MiloWordmark(),
                SizedBox(width: 6),
                ConnectionIndicator(),
              ],
            ),
          ),
        ),
      ),
    );
  }
}
```

### 2. Wordmark Widget — `_MiloWordmark`

Private widget for the "milo" text.

```dart
class _MiloWordmark extends StatelessWidget {
  const _MiloWordmark();

  @override
  Widget build(BuildContext context) {
    return Text(
      'milo',
      style: GoogleFonts.manrope(
        fontSize: 22,
        fontWeight: FontWeight.w700,
        color: MiloColors.onSurface,
        letterSpacing: 0.3,
      ),
    );
  }
}
```

**Typography Details:**
| Property | Value | Notes |
|----------|-------|-------|
| Text | `milo` | Lowercase only, never capitalized |
| Font | Manrope | Via `google_fonts` package |
| Weight | Bold (700) | `FontWeight.w700` |
| Size | 22px | Fixed, no scaling |
| Color | `#FFFFFF` | `MiloColors.onSurface` |
| Letter Spacing | +0.3px | Slight expansion for premium feel |

### 3. Connection Indicator — `ConnectionIndicator`

Separate file: `lib/app/shell/connection_indicator.dart`

This component shows the current backend connection status with optional pulse animation.

---

## Connection Indicator Implementation

### Connection State Enum

```dart
/// Connection states for the top bar indicator
enum ConnectionStatus {
  /// Normal operation, backend reachable
  connected,
  
  /// Establishing connection (shows pulse animation)
  connecting,
  
  /// No network or backend unreachable
  disconnected,
  
  /// Connection error requiring attention
  error,
}
```

### Connection State Provider

```dart
/// Provider for current connection status
/// 
/// This should be updated by the network layer based on:
/// - SSE connection state
/// - API reachability checks
/// - Network connectivity changes
@riverpod
class ConnectionState extends _$ConnectionState {
  @override
  ConnectionStatus build() => ConnectionStatus.connected;

  void setConnected() => state = ConnectionStatus.connected;
  void setConnecting() => state = ConnectionStatus.connecting;
  void setDisconnected() => state = ConnectionStatus.disconnected;
  void setError() => state = ConnectionStatus.error;
}
```

### Status Colors

| Status | Color | Hex | Animation |
|--------|-------|-----|-----------|
| Connected | Muted Grey-Blue | `#7C8FA3` | None (static) |
| Connecting | Muted Grey-Blue | `#7C8FA3` | Pulse (0.5 → 1.0 opacity) |
| Disconnected | Dim Grey | `#4A4A4A` | None (static) |
| Error | Soft Red | `#FF6B6B` | None (static) |

### Connection Indicator Widget

```dart
/// Status indicator dot showing backend connection state.
/// 
/// Displays a 7px circle that changes color based on connection status.
/// Pulses when in "connecting" state.
class ConnectionIndicator extends ConsumerWidget {
  const ConnectionIndicator({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final status = ref.watch(connectionStateProvider);
    
    final color = switch (status) {
      ConnectionStatus.connected => const Color(0xFF7C8FA3),
      ConnectionStatus.connecting => const Color(0xFF7C8FA3),
      ConnectionStatus.disconnected => const Color(0xFF4A4A4A),
      ConnectionStatus.error => const Color(0xFFFF6B6B),
    };

    final shouldPulse = status == ConnectionStatus.connecting;

    return shouldPulse
        ? _PulsingDot(color: color)
        : _StaticDot(color: color);
  }
}
```

### Static Dot

```dart
class _StaticDot extends StatelessWidget {
  const _StaticDot({required this.color});
  
  final Color color;

  @override
  Widget build(BuildContext context) {
    return Container(
      width: 7,
      height: 7,
      decoration: BoxDecoration(
        color: color,
        shape: BoxShape.circle,
      ),
    );
  }
}
```

### Pulsing Dot Animation

```dart
/// Animated dot that pulses opacity from 50% to 100% over 1 second.
class _PulsingDot extends StatefulWidget {
  const _PulsingDot({required this.color});
  
  final Color color;

  @override
  State<_PulsingDot> createState() => _PulsingDotState();
}

class _PulsingDotState extends State<_PulsingDot>
    with SingleTickerProviderStateMixin {
  late final AnimationController _controller;
  late final Animation<double> _opacity;

  @override
  void initState() {
    super.initState();
    _controller = AnimationController(
      vsync: this,
      duration: const Duration(seconds: 1),
    )..repeat(reverse: true);

    _opacity = Tween<double>(begin: 0.5, end: 1.0).animate(
      CurvedAnimation(parent: _controller, curve: Curves.easeInOut),
    );
  }

  @override
  void dispose() {
    _controller.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    return FadeTransition(
      opacity: _opacity,
      child: Container(
        width: 7,
        height: 7,
        decoration: BoxDecoration(
          color: widget.color,
          shape: BoxShape.circle,
        ),
      ),
    );
  }
}
```

**Animation Specification:**
| Property | Value |
|----------|-------|
| Duration | 1 second (1000ms) |
| Opacity Range | 50% → 100% |
| Curve | `Curves.easeInOut` |
| Behavior | Repeat with reverse (ping-pong) |

---

## Visibility Rules

| Context | Top Bar Visible |
|---------|-----------------|
| Main tabs (Chat, Discover, Library, Profile) | ✅ Yes |
| Onboarding screens | ❌ No |
| OAuth WebView | ❌ No |
| Title detail (peek/sheet) | ✅ Yes (behind sheet) |
| Title detail (full expanded) | ❌ No (replaced with back nav) |
| Settings screen | ❌ No (has own header with back) |

---

## Integration with Main Shell

The top bar is used in `MainShell` as follows:

```dart
// In main_shell.dart
Scaffold(
  backgroundColor: MiloColors.surface,
  body: Column(
    children: [
      const MiloTopBar(),
      Expanded(child: navigationShell),
    ],
  ),
  bottomNavigationBar: const MiloBottomNav(...),
)
```

**Note:** We use a `Column` with `MiloTopBar` + `Expanded` body rather than `Scaffold.appBar` to have more control over the layout and avoid AppBar-specific behaviors.

---

## Accessibility

| Aspect | Implementation |
|--------|----------------|
| Semantics | Wordmark has `semanticsLabel: "Milo"` |
| Status dot | Has `Semantics(label: "Connection status: [status]")` |
| Touch target | N/A (non-interactive) |

```dart
Semantics(
  label: 'Connection status: ${status.name}',
  child: shouldPulse
      ? _PulsingDot(color: color)
      : _StaticDot(color: color),
)
```

---

## Testing Considerations

### Unit Tests
- `ConnectionStatus` enum values
- Color mapping for each status
- Provider state changes

### Widget Tests
- Top bar renders wordmark text
- Status dot changes color based on provider state
- Pulse animation starts/stops based on `connecting` state
- Safe area is respected

### Integration Tests
- Top bar visible on main tabs
- Top bar hidden during onboarding
- Connection status updates from SSE events

---

## File Structure

```
lib/app/shell/
├── milo_top_bar.dart          # MiloTopBar widget
├── connection_indicator.dart   # ConnectionIndicator + provider
└── connection_state.dart       # ConnectionStatus enum + provider (if separate)
```

---

## Dependencies

```yaml
# pubspec.yaml
dependencies:
  google_fonts: ^6.1.0
  flutter_riverpod: ^2.5.0
  riverpod_annotation: ^2.3.0

dev_dependencies:
  riverpod_generator: ^2.3.0
  build_runner: ^2.4.0
```
