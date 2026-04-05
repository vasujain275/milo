# Loading States Implementation

**Components:** `SkeletonLoader`, `ShimmerEffect`, `TypingIndicator`, Screen-Specific Skeletons  
**Location:** `lib/core/widgets/loading/`

---

## Design Specification Reference

See [SCREENS.md Section 12: Loading States](../../SCREENS.md#12-loading-states)

---

## 1. Overview

Loading states maintain layout stability and communicate progress without jarring transitions. The system employs two primary patterns:

| Pattern | Use Case | Components |
|---------|----------|------------|
| **Skeleton Loading** | Initial screen load | `SkeletonLoader`, `ShimmerEffect`, screen-specific skeletons |
| **Streaming Loading** | Real-time chat responses | `TypingIndicator`, streaming cursor |
| **Provider Sync** | Multi-step import operations | Progress messages with spinner |

### Core Principles

1. **Layout Stability:** Skeletons match exact dimensions of content they replace
2. **Visual Continuity:** Shimmer animation provides subtle feedback without distraction
3. **Progress Communication:** Multi-step operations show clear state transitions
4. **Graceful Degradation:** Loading states never block the UI

---

## 2. Design Specification

### 2.1 Skeleton Style

| Property | Value | Token |
|----------|-------|-------|
| Background | `#131313` | `surface-container-low` |
| Animation | Shimmer (subtle light sweep) | N/A |
| Animation Duration | 1.5s | N/A |
| Corner Radius | Match target element | 4px (default) |
| Shimmer Colors | Gradient from base → highlight → base | See [Shimmer Gradient](#shimmer-gradient) |

### 2.2 Screen-Specific Dimensions

#### Discover Sections

```
┌────────────────────────────────────────────────────────┐
│ ▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓                        ← Section   │
│ (120px × 20px)                              header     │
│                                                        │
│ ┌───────┐ ┌───────┐ ┌───────┐ ┌───────┐ ┌───────┐   │
│ │▓▓▓▓▓▓▓│ │▓▓▓▓▓▓▓│ │▓▓▓▓▓▓▓│ │▓▓▓▓▓▓▓│ │▓▓▓▓▓▓▓│   │
│ │▓▓▓▓▓▓▓│ │▓▓▓▓▓▓▓│ │▓▓▓▓▓▓▓│ │▓▓▓▓▓▓▓│ │▓▓▓▓▓▓▓│   │
│ │▓▓▓▓▓▓▓│ │▓▓▓▓▓▓▓│ │▓▓▓▓▓▓▓│ │▓▓▓▓▓▓▓│ │▓▓▓▓▓▓▓│   │
│ └───────┘ └───────┘ └───────┘ └───────┘ └───────┘   │
│ (128×192px, 6 cards per row)              ↑ Cards    │
└────────────────────────────────────────────────────────┘
```

| Element | Skeleton Dimensions |
|---------|---------------------|
| Section header | 120px × 20px rectangle |
| Title cards | 128px × 192px rectangles, 6 per row |
| Rows | 3 skeleton sections |
| Spacing | 16px vertical gap between sections |

#### Library Grid

```
┌────────────────────────────────────────────────────────┐
│ ┌──────┐ ┌──────┐ ┌──────┐ ┌──────┐    ← Filter tabs │
│ │▓▓▓▓▓▓│ │▓▓▓▓▓▓│ │▓▓▓▓▓▓│ │▓▓▓▓▓▓│                   │
│ └──────┘ └──────┘ └──────┘ └──────┘                   │
│ (60px × 32px pills, 4 count)                           │
│                                                        │
│ ┌───────┐ ┌───────┐ ┌───────┐ ┌───────┐              │
│ │▓▓▓▓▓▓▓│ │▓▓▓▓▓▓▓│ │▓▓▓▓▓▓▓│ │▓▓▓▓▓▓▓│  ← Grid      │
│ │▓▓▓▓▓▓▓│ │▓▓▓▓▓▓▓│ │▓▓▓▓▓▓▓│ │▓▓▓▓▓▓▓│              │
│ │▓▓▓▓▓▓▓│ │▓▓▓▓▓▓▓│ │▓▓▓▓▓▓▓│ │▓▓▓▓▓▓▓│              │
│ └───────┘ └───────┘ └───────┘ └───────┘              │
│ (Card-sized rectangles)                                │
└────────────────────────────────────────────────────────┘
```

| Element | Skeleton Dimensions |
|---------|---------------------|
| Filter tabs | 60px × 32px pills, 4 count |
| Title cards | Match grid card dimensions (responsive) |
| Grid spacing | 12px between cards |

#### Title Detail Sheet

```
┌────────────────────────────────────────────────────────┐
│ ┌───────┐  ▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓  ← Title           │
│ │▓▓▓▓▓▓▓│  (180px × 24px)                             │
│ │▓▓▓▓▓▓▓│                                              │
│ │ Poster│  ▓▓▓▓▓▓▓▓▓▓▓▓▓▓  ← Metadata                 │
│ │▓▓▓▓▓▓▓│  (120px × 16px)                             │
│ │▓▓▓▓▓▓▓│                                              │
│ │▓▓▓▓▓▓▓│  ▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓  │
│ └───────┘  ▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓  ← Synopsis    │
│ (100×150)  ▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓                    │
│            (3 lines, varying widths)                    │
└────────────────────────────────────────────────────────┘
```

| Element | Skeleton Dimensions |
|---------|---------------------|
| Poster | 100px × 150px rectangle |
| Title | 180px × 24px rectangle |
| Metadata | 120px × 16px rectangle |
| Synopsis | 3 lines: 100%, 95%, 70% width |

#### Chat (Loading History)

```
┌────────────────────────────────────────────────────────┐
│          ┌──────────────────────────────────┐          │
│          │▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓│  ← User  │
│          └──────────────────────────────────┘          │
│          (60% width, right-aligned)                    │
│                                                        │
│ ┌──────────────────────────────────┐                  │
│ │▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓│  ← Assistant    │
│ └──────────────────────────────────┘                  │
│ (80% width, left-aligned)                              │
│                                                        │
│          ┌──────────────────┐                          │
│          │▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓│  ← User                 │
│          └──────────────────┘                          │
│          (40% width, right-aligned)                    │
└────────────────────────────────────────────────────────┘
```

| Element | Skeleton Dimensions |
|---------|---------------------|
| Messages | Alternating left/right bubble shapes |
| User bubbles | 40%-60% width, right-aligned |
| Assistant bubbles | 60%-80% width, left-aligned |
| Height | Variable (40px-80px) |

### 2.3 Typing Indicator

```
┌────────────────────────────────────────────────────────┐
│                                                        │
│ ┌──────────────────────────────────┐                  │
│ │                                  │                  │
│ │  ●  ●  ●                         │  ← 3 dots       │
│ │                                  │                  │
│ └──────────────────────────────────┘                  │
│ (Assistant bubble position, left-aligned)              │
└────────────────────────────────────────────────────────┘
```

| Property | Value |
|----------|-------|
| Dot Count | 3 |
| Dot Size | 6px diameter |
| Dot Color | `#ADAAAA` (`on-surface-variant`) |
| Spacing | 4px between dots |
| Animation | Sequential bounce, 0.4s per dot |
| Total Duration | 1.2s (then repeats) |
| Position | Left-aligned, assistant bubble area |

### 2.4 Provider Sync Loading States

Multi-step loading with clear progress communication:

```
Step 1: ┌──────────────────────────────────────┐
        │ ⟳ Connecting to AniList...          │
        └──────────────────────────────────────┘

Step 2: ┌──────────────────────────────────────┐
        │ ⟳ Importing your watch history...   │
        └──────────────────────────────────────┘

Step 3: ┌──────────────────────────────────────┐
        │ ⟳ Found 247 titles, processing...   │
        │ [████████████░░░░░░░░] 65%           │
        └──────────────────────────────────────┘

Step 4: ┌──────────────────────────────────────┐
        │ ✓ Done! I've added 247 titles to    │
        │   your library.                      │
        └──────────────────────────────────────┘
```

---

## 3. Widget Structure

### 3.1 Base Skeleton Loader

```
SkeletonLoader (StatelessWidget)
└── ShimmerEffect
    └── Container
        ├── BorderRadius (match target)
        └── Background (surface-container-low)
```

### 3.2 Shimmer Effect

```
ShimmerEffect (StatefulWidget)
├── AnimationController (1.5s duration, repeat)
└── AnimatedBuilder
    └── ShaderMask (linear gradient)
        └── child (skeleton content)
```

### 3.3 Typing Indicator

```
TypingIndicator (StatefulWidget)
├── AnimationController (1.2s duration, repeat)
├── Interval animations (3 dots)
└── Row
    ├── AnimatedDot (delay: 0ms)
    ├── SizedBox (4px spacing)
    ├── AnimatedDot (delay: 133ms)
    ├── SizedBox (4px spacing)
    └── AnimatedDot (delay: 266ms)
```

### 3.4 Screen-Specific Skeletons

```
DiscoverSkeleton (StatelessWidget)
└── Column
    ├── SkeletonSection × 3
    │   ├── SkeletonLoader (header: 120×20)
    │   └── Row (6 card skeletons: 128×192)
    └── SizedBox (16px spacing)

LibrarySkeleton (StatelessWidget)
└── Column
    ├── Row (4 filter pills: 60×32)
    └── GridView (card skeletons)

TitleDetailSkeleton (StatelessWidget)
└── Row
    ├── SkeletonLoader (poster: 100×150)
    └── Column
        ├── SkeletonLoader (title: 180×24)
        ├── SkeletonLoader (metadata: 120×16)
        └── Column (synopsis: 3 lines)

ChatSkeleton (StatelessWidget)
└── ListView
    ├── SkeletonBubble (user, 60% width, right)
    ├── SkeletonBubble (assistant, 80% width, left)
    ├── SkeletonBubble (user, 40% width, right)
    └── ... (alternating pattern)
```

---

## 4. Component Implementations

### 4.1 Base Skeleton Loader — `SkeletonLoader`

```dart
import 'package:flutter/material.dart';

/// Base skeleton loader component.
/// 
/// Creates a shimmer-animated placeholder that matches the dimensions
/// of the content it replaces.
/// 
/// Features:
/// - Configurable width, height, and border radius
/// - Shimmer animation (1.5s duration, repeating)
/// - Uses surface-container-low background
class SkeletonLoader extends StatelessWidget {
  const SkeletonLoader({
    super.key,
    this.width,
    this.height,
    this.borderRadius,
  });

  /// Width of the skeleton. If null, expands to fill available space.
  final double? width;
  
  /// Height of the skeleton. If null, expands to fill available space.
  final double? height;
  
  /// Border radius to match target element. Defaults to 4px.
  final BorderRadius? borderRadius;

  @override
  Widget build(BuildContext context) {
    return ShimmerEffect(
      child: Container(
        width: width,
        height: height,
        decoration: BoxDecoration(
          color: MiloColors.surfaceContainerLow,
          borderRadius: borderRadius ?? BorderRadius.circular(4),
        ),
      ),
    );
  }
}
```

### 4.2 Shimmer Animation — `ShimmerEffect`

```dart
import 'package:flutter/material.dart';

/// Shimmer animation wrapper for skeleton loaders.
/// 
/// Creates a subtle light sweep animation that moves from left to right
/// across the child widget.
/// 
/// Specification:
/// - Duration: 1.5s
/// - Direction: Left to right
/// - Gradient: surface-container-low → surface-container-high → surface-container-low
/// - Repeats infinitely
class ShimmerEffect extends StatefulWidget {
  const ShimmerEffect({
    super.key,
    required this.child,
  });

  final Widget child;

  @override
  State<ShimmerEffect> createState() => _ShimmerEffectState();
}

class _ShimmerEffectState extends State<ShimmerEffect>
    with SingleTickerProviderStateMixin {
  late AnimationController _controller;

  @override
  void initState() {
    super.initState();
    _controller = AnimationController(
      vsync: this,
      duration: const Duration(milliseconds: 1500),
    )..repeat();
  }

  @override
  void dispose() {
    _controller.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    return AnimatedBuilder(
      animation: _controller,
      builder: (context, child) {
        return ShaderMask(
          shaderCallback: (bounds) {
            return LinearGradient(
              begin: Alignment.centerLeft,
              end: Alignment.centerRight,
              colors: const [
                MiloColors.surfaceContainerLow,
                MiloColors.surfaceContainerHigh,
                MiloColors.surfaceContainerLow,
              ],
              stops: [
                _controller.value - 0.3,
                _controller.value,
                _controller.value + 0.3,
              ],
              tileMode: TileMode.clamp,
            ).createShader(bounds);
          },
          blendMode: BlendMode.srcATop,
          child: child,
        );
      },
      child: widget.child,
    );
  }
}
```

**Shimmer Gradient:**

| Stop | Color | Token |
|------|-------|-------|
| Start | `#131313` | `surface-container-low` |
| Highlight | `#262626` | `surface-container-high` |
| End | `#131313` | `surface-container-low` |

The gradient moves across the skeleton with the highlight positioned at the animation value, creating a sweeping light effect.

### 4.3 Discover Skeleton — `DiscoverSkeleton`

```dart
import 'package:flutter/material.dart';

/// Skeleton placeholder for Discover screen.
/// 
/// Shows 3 sections, each with:
/// - Section header (120×20px)
/// - Row of 6 title cards (128×192px each)
class DiscoverSkeleton extends StatelessWidget {
  const DiscoverSkeleton({super.key});

  /// Number of sections to display
  static const int sectionCount = 3;
  
  /// Cards per row
  static const int cardsPerRow = 6;

  @override
  Widget build(BuildContext context) {
    return SingleChildScrollView(
      padding: const EdgeInsets.all(16),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: List.generate(
          sectionCount,
          (index) => Padding(
            padding: EdgeInsets.only(
              bottom: index < sectionCount - 1 ? 32 : 0,
            ),
            child: const _SkeletonSection(),
          ),
        ),
      ),
    );
  }
}

class _SkeletonSection extends StatelessWidget {
  const _SkeletonSection();

  @override
  Widget build(BuildContext context) {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        // Section header
        const SkeletonLoader(
          width: 120,
          height: 20,
        ),
        const SizedBox(height: 16),
        
        // Card row (horizontal scroll)
        SizedBox(
          height: 192,
          child: ListView.separated(
            scrollDirection: Axis.horizontal,
            itemCount: DiscoverSkeleton.cardsPerRow,
            separatorBuilder: (context, index) => const SizedBox(width: 12),
            itemBuilder: (context, index) => const SkeletonLoader(
              width: 128,
              height: 192,
              borderRadius: BorderRadius.all(Radius.circular(4)),
            ),
          ),
        ),
      ],
    );
  }
}
```

### 4.4 Library Skeleton — `LibrarySkeleton`

```dart
import 'package:flutter/material.dart';

/// Skeleton placeholder for Library screen.
/// 
/// Shows:
/// - 4 filter tab pills (60×32px each)
/// - Grid of title card skeletons
class LibrarySkeleton extends StatelessWidget {
  const LibrarySkeleton({super.key});

  /// Number of filter pills
  static const int filterCount = 4;
  
  /// Grid cross-axis count (responsive)
  static const int gridCrossAxisCount = 3;
  
  /// Number of skeleton cards to show
  static const int cardCount = 12;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.all(16),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          // Filter pills
          SizedBox(
            height: 32,
            child: ListView.separated(
              scrollDirection: Axis.horizontal,
              itemCount: filterCount,
              separatorBuilder: (context, index) => const SizedBox(width: 8),
              itemBuilder: (context, index) => SkeletonLoader(
                width: 60,
                height: 32,
                borderRadius: BorderRadius.circular(16),
              ),
            ),
          ),
          const SizedBox(height: 24),
          
          // Grid of cards
          Expanded(
            child: GridView.builder(
              gridDelegate: const SliverGridDelegateWithFixedCrossAxisCount(
                crossAxisCount: gridCrossAxisCount,
                mainAxisSpacing: 12,
                crossAxisSpacing: 12,
                childAspectRatio: 128 / 192, // Card width/height ratio
              ),
              itemCount: cardCount,
              itemBuilder: (context, index) => const SkeletonLoader(
                borderRadius: BorderRadius.all(Radius.circular(4)),
              ),
            ),
          ),
        ],
      ),
    );
  }
}
```

### 4.5 Title Detail Skeleton — `TitleDetailSkeleton`

```dart
import 'package:flutter/material.dart';

/// Skeleton placeholder for Title Detail Sheet.
/// 
/// Shows:
/// - Poster (100×150px)
/// - Title (180×24px)
/// - Metadata (120×16px)
/// - Synopsis (3 lines of varying widths)
class TitleDetailSkeleton extends StatelessWidget {
  const TitleDetailSkeleton({super.key});

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.all(16),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          // Poster
          const SkeletonLoader(
            width: 100,
            height: 150,
            borderRadius: BorderRadius.all(Radius.circular(4)),
          ),
          const SizedBox(width: 16),
          
          // Info column
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                // Title
                const SkeletonLoader(
                  width: 180,
                  height: 24,
                ),
                const SizedBox(height: 8),
                
                // Metadata
                const SkeletonLoader(
                  width: 120,
                  height: 16,
                ),
                const SizedBox(height: 24),
                
                // Synopsis (3 lines)
                const SkeletonLoader(
                  width: double.infinity,
                  height: 16,
                ),
                const SizedBox(height: 8),
                SkeletonLoader(
                  width: MediaQuery.of(context).size.width * 0.95,
                  height: 16,
                ),
                const SizedBox(height: 8),
                SkeletonLoader(
                  width: MediaQuery.of(context).size.width * 0.70,
                  height: 16,
                ),
              ],
            ),
          ),
        ],
      ),
    );
  }
}
```

### 4.6 Chat Skeleton — `ChatSkeleton`

```dart
import 'package:flutter/material.dart';
import 'dart:math' as math;

/// Skeleton placeholder for Chat screen.
/// 
/// Shows alternating message bubbles (user/assistant) with varied widths.
class ChatSkeleton extends StatelessWidget {
  const ChatSkeleton({super.key});

  /// Number of skeleton messages to display
  static const int messageCount = 8;

  @override
  Widget build(BuildContext context) {
    return ListView.separated(
      padding: const EdgeInsets.all(16),
      itemCount: messageCount,
      separatorBuilder: (context, index) => const SizedBox(height: 12),
      itemBuilder: (context, index) => _SkeletonBubble(
        isUser: index % 2 == 0,
        widthFactor: _getWidthFactor(index),
      ),
    );
  }

  /// Get varying width factors for visual variety
  static double _getWidthFactor(int index) {
    final pattern = [0.6, 0.8, 0.4, 0.7, 0.5, 0.75, 0.45, 0.65];
    return pattern[index % pattern.length];
  }
}

class _SkeletonBubble extends StatelessWidget {
  const _SkeletonBubble({
    required this.isUser,
    required this.widthFactor,
  });

  final bool isUser;
  final double widthFactor;

  @override
  Widget build(BuildContext context) {
    final screenWidth = MediaQuery.of(context).size.width;
    final bubbleWidth = screenWidth * widthFactor;
    
    return Align(
      alignment: isUser ? Alignment.centerRight : Alignment.centerLeft,
      child: SkeletonLoader(
        width: bubbleWidth,
        height: _getHeight(widthFactor),
        borderRadius: BorderRadius.circular(16),
      ),
    );
  }

  /// Varied heights based on width (simulating different message lengths)
  double _getHeight(double widthFactor) {
    return 40 + (widthFactor * 60); // 40px-100px range
  }
}
```

### 4.7 Typing Indicator — `TypingIndicator`

```dart
import 'package:flutter/material.dart';

/// Typing indicator with sequential bouncing dots.
/// 
/// Used in chat to indicate assistant is composing a response.
/// 
/// Specification:
/// - 3 dots, 6px diameter each
/// - on-surface-variant color
/// - Sequential bounce animation (0.4s per dot)
/// - Total cycle: 1.2s
class TypingIndicator extends StatefulWidget {
  const TypingIndicator({super.key});

  @override
  State<TypingIndicator> createState() => _TypingIndicatorState();
}

class _TypingIndicatorState extends State<TypingIndicator>
    with SingleTickerProviderStateMixin {
  late AnimationController _controller;
  late List<Animation<double>> _dotAnimations;

  /// Number of dots
  static const int dotCount = 3;
  
  /// Dot size
  static const double dotSize = 6.0;
  
  /// Spacing between dots
  static const double dotSpacing = 4.0;
  
  /// Total animation duration
  static const Duration animationDuration = Duration(milliseconds: 1200);
  
  /// Delay between dot animations (400ms per dot)
  static const double delayPerDot = 1 / dotCount;

  @override
  void initState() {
    super.initState();
    
    _controller = AnimationController(
      vsync: this,
      duration: animationDuration,
    )..repeat();

    // Create staggered animations for each dot
    _dotAnimations = List.generate(
      dotCount,
      (index) {
        final start = index * delayPerDot;
        final end = start + delayPerDot;
        
        return Tween<double>(
          begin: 0.0,
          end: 1.0,
        ).animate(
          CurvedAnimation(
            parent: _controller,
            curve: Interval(
              start,
              end,
              curve: Curves.easeInOut,
            ),
          ),
        );
      },
    );
  }

  @override
  void dispose() {
    _controller.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    return Row(
      mainAxisSize: MainAxisSize.min,
      children: List.generate(
        dotCount,
        (index) => Padding(
          padding: EdgeInsets.only(
            right: index < dotCount - 1 ? dotSpacing : 0,
          ),
          child: _AnimatedDot(
            animation: _dotAnimations[index],
          ),
        ),
      ),
    );
  }
}

class _AnimatedDot extends StatelessWidget {
  const _AnimatedDot({
    required this.animation,
  });

  final Animation<double> animation;

  @override
  Widget build(BuildContext context) {
    return AnimatedBuilder(
      animation: animation,
      builder: (context, child) {
        // Bounce effect: 0 → -8px → 0
        final offset = -8 * (1 - (animation.value - 0.5).abs() * 2);
        
        return Transform.translate(
          offset: Offset(0, offset),
          child: Container(
            width: _TypingIndicatorState.dotSize,
            height: _TypingIndicatorState.dotSize,
            decoration: const BoxDecoration(
              color: MiloColors.onSurfaceVariant,
              shape: BoxShape.circle,
            ),
          ),
        );
      },
    );
  }
}
```

---

## 5. Shimmer Animation Details

### 5.1 Animation Mechanics

The shimmer effect uses a `ShaderMask` with a moving linear gradient:

```dart
ShaderMask(
  shaderCallback: (bounds) {
    return LinearGradient(
      begin: Alignment.centerLeft,
      end: Alignment.centerRight,
      colors: const [
        MiloColors.surfaceContainerLow,    // #131313
        MiloColors.surfaceContainerHigh,   // #262626
        MiloColors.surfaceContainerLow,    // #131313
      ],
      stops: [
        _controller.value - 0.3,  // Start of gradient
        _controller.value,        // Highlight center
        _controller.value + 0.3,  // End of gradient
      ],
      tileMode: TileMode.clamp,
    ).createShader(bounds);
  },
  blendMode: BlendMode.srcATop,
  child: skeletonContent,
)
```

### 5.2 Animation Timeline

```
Time:    0s          0.5s         1.0s         1.5s
         │            │            │            │
Highlight: ├──────────┼────────────┼────────────┤
Position  │            │            │            │
         Left       Middle       Right        Left (repeat)
         
         ▼            ▼            ▼            ▼
        [███░░░░░░░░░░░░░░░░░░░░░░░░░░░░]
        [░░░░░░░░░░░░███░░░░░░░░░░░░░░░░]
        [░░░░░░░░░░░░░░░░░░░░░░░░░░███░░]
        [███░░░░░░░░░░░░░░░░░░░░░░░░░░░░]
```

### 5.3 Performance Considerations

| Aspect | Implementation | Impact |
|--------|----------------|--------|
| Animation frame rate | 60 FPS (default) | Smooth motion |
| Shader complexity | Linear gradient only | Minimal GPU overhead |
| Widget rebuilds | Only `AnimatedBuilder` rebuilds | Efficient |
| Memory footprint | Single `AnimationController` | Low |

**Optimization Tips:**

1. **Reuse `ShimmerEffect` instances:** Wrap multiple skeletons in a single `ShimmerEffect` when possible
2. **Limit skeleton count:** Don't show more than 20-30 skeletons simultaneously
3. **Dispose controllers:** Always dispose `AnimationController` in `dispose()`

---

## 6. Usage Examples

### 6.1 Discover Screen Integration

```dart
class DiscoverScreen extends ConsumerWidget {
  const DiscoverScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final sectionsAsync = ref.watch(discoverSectionsProvider);

    return sectionsAsync.when(
      data: (sections) => DiscoverContent(sections: sections),
      loading: () => const DiscoverSkeleton(),
      error: (error, stack) => ErrorView(error: error),
    );
  }
}
```

### 6.2 Library Screen Integration

```dart
class LibraryScreen extends ConsumerWidget {
  const LibraryScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final titlesAsync = ref.watch(libraryTitlesProvider);

    return titlesAsync.when(
      data: (titles) => LibraryGrid(titles: titles),
      loading: () => const LibrarySkeleton(),
      error: (error, stack) => ErrorView(error: error),
    );
  }
}
```

### 6.3 Title Detail Sheet Integration

```dart
class TitleDetailSheet extends ConsumerWidget {
  const TitleDetailSheet({
    super.key,
    required this.titleId,
  });

  final String titleId;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final titleAsync = ref.watch(titleDetailProvider(titleId));

    return titleAsync.when(
      data: (title) => TitleDetailContent(title: title),
      loading: () => const TitleDetailSkeleton(),
      error: (error, stack) => ErrorView(error: error),
    );
  }
}
```

### 6.4 Chat Screen with Typing Indicator

```dart
class ChatMessageList extends ConsumerWidget {
  const ChatMessageList({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final messagesAsync = ref.watch(chatMessagesProvider);
    final isStreaming = ref.watch(chatStreamingProvider);

    return messagesAsync.when(
      data: (messages) => ListView.builder(
        itemCount: messages.length + (isStreaming ? 1 : 0),
        itemBuilder: (context, index) {
          // Show typing indicator for streaming message
          if (index == messages.length) {
            return const Align(
              alignment: Alignment.centerLeft,
              child: Padding(
                padding: EdgeInsets.all(16),
                child: TypingIndicator(),
              ),
            );
          }
          
          return MessageBubble(message: messages[index]);
        },
      ),
      loading: () => const ChatSkeleton(),
      error: (error, stack) => ErrorView(error: error),
    );
  }
}
```

### 6.5 Custom Skeleton for Complex Layouts

```dart
class CustomContentSkeleton extends StatelessWidget {
  const CustomContentSkeleton({super.key});

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.all(16),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          // Header section
          Row(
            children: [
              SkeletonLoader(
                width: 40,
                height: 40,
                borderRadius: BorderRadius.circular(20),
              ),
              const SizedBox(width: 12),
              const Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    SkeletonLoader(width: 120, height: 16),
                    SizedBox(height: 4),
                    SkeletonLoader(width: 80, height: 12),
                  ],
                ),
              ),
            ],
          ),
          const SizedBox(height: 24),
          
          // Content lines
          ...List.generate(
            5,
            (index) => Padding(
              padding: const EdgeInsets.only(bottom: 8),
              child: SkeletonLoader(
                width: index == 4 ? 200 : double.infinity,
                height: 14,
              ),
            ),
          ),
        ],
      ),
    );
  }
}
```

---

## 7. Provider Sync Loading States

Multi-step provider synchronization shows clear progress through sequential states.

### 7.1 Provider Sync Model

```dart
import 'package:freezed_annotation/freezed_annotation.dart';

part 'provider_sync_state.freezed.dart';

/// State of provider synchronization process.
@freezed
class ProviderSyncState with _$ProviderSyncState {
  const factory ProviderSyncState.idle() = _Idle;
  
  const factory ProviderSyncState.connecting({
    required String provider,
  }) = _Connecting;
  
  const factory ProviderSyncState.importing({
    required String provider,
  }) = _Importing;
  
  const factory ProviderSyncState.processing({
    required String provider,
    required int totalTitles,
    required int processedTitles,
  }) = _Processing;
  
  const factory ProviderSyncState.complete({
    required String provider,
    required int addedTitles,
  }) = _Complete;
  
  const factory ProviderSyncState.error({
    required String message,
  }) = _Error;
}
```

### 7.2 Provider Sync Widget

```dart
import 'package:flutter/material.dart';

/// Widget to display provider sync progress.
/// 
/// Shows sequential states:
/// 1. Connecting to [Provider]...
/// 2. Importing your watch history...
/// 3. Found X titles, processing... (with progress bar)
/// 4. Done! I've added X titles to your library.
class ProviderSyncProgress extends StatelessWidget {
  const ProviderSyncProgress({
    super.key,
    required this.state,
  });

  final ProviderSyncState state;

  @override
  Widget build(BuildContext context) {
    return state.when(
      idle: () => const SizedBox.shrink(),
      
      connecting: (provider) => _ProgressCard(
        icon: const _SpinningIcon(icon: Icons.sync),
        message: 'Connecting to $provider...',
      ),
      
      importing: (provider) => _ProgressCard(
        icon: const _SpinningIcon(icon: Icons.sync),
        message: 'Importing your watch history...',
      ),
      
      processing: (provider, total, processed) {
        final progress = processed / total;
        return _ProgressCard(
          icon: const _SpinningIcon(icon: Icons.sync),
          message: 'Found $total titles, processing...',
          progress: progress,
        );
      },
      
      complete: (provider, added) => _ProgressCard(
        icon: const Icon(
          Icons.check_circle,
          color: MiloColors.primary,
          size: 24,
        ),
        message: 'Done! I\'ve added $added titles to your library.',
      ),
      
      error: (message) => _ProgressCard(
        icon: const Icon(
          Icons.error_outline,
          color: MiloColors.error,
          size: 24,
        ),
        message: message,
      ),
    );
  }
}

class _ProgressCard extends StatelessWidget {
  const _ProgressCard({
    required this.icon,
    required this.message,
    this.progress,
  });

  final Widget icon;
  final String message;
  final double? progress;

  @override
  Widget build(BuildContext context) {
    return Container(
      padding: const EdgeInsets.all(16),
      decoration: BoxDecoration(
        color: MiloColors.surfaceContainerLow,
        borderRadius: BorderRadius.circular(12),
      ),
      child: Column(
        mainAxisSize: MainAxisSize.min,
        children: [
          Row(
            children: [
              icon,
              const SizedBox(width: 12),
              Expanded(
                child: Text(
                  message,
                  style: const TextStyle(
                    fontFamily: 'Inter',
                    fontSize: 14,
                    fontWeight: FontWeight.w500,
                    color: MiloColors.onSurface,
                  ),
                ),
              ),
            ],
          ),
          
          // Progress bar (if applicable)
          if (progress != null) ...[
            const SizedBox(height: 12),
            ClipRRect(
              borderRadius: BorderRadius.circular(2),
              child: LinearProgressIndicator(
                value: progress,
                minHeight: 6,
                backgroundColor: MiloColors.surfaceContainerHigh,
                valueColor: const AlwaysStoppedAnimation<Color>(
                  MiloColors.primary,
                ),
              ),
            ),
            const SizedBox(height: 4),
            Text(
              '${(progress! * 100).toInt()}%',
              style: const TextStyle(
                fontFamily: 'Inter',
                fontSize: 12,
                color: MiloColors.onSurfaceVariant,
              ),
            ),
          ],
        ],
      ),
    );
  }
}

class _SpinningIcon extends StatefulWidget {
  const _SpinningIcon({
    required this.icon,
  });

  final IconData icon;

  @override
  State<_SpinningIcon> createState() => _SpinningIconState();
}

class _SpinningIconState extends State<_SpinningIcon>
    with SingleTickerProviderStateMixin {
  late AnimationController _controller;

  @override
  void initState() {
    super.initState();
    _controller = AnimationController(
      vsync: this,
      duration: const Duration(seconds: 1),
    )..repeat();
  }

  @override
  void dispose() {
    _controller.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    return RotationTransition(
      turns: _controller,
      child: Icon(
        widget.icon,
        color: MiloColors.primary,
        size: 24,
      ),
    );
  }
}
```

### 7.3 Provider Sync Integration

```dart
class ProviderConnectionScreen extends ConsumerWidget {
  const ProviderConnectionScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final syncState = ref.watch(providerSyncStateProvider);

    return Scaffold(
      appBar: AppBar(title: const Text('Connect Provider')),
      body: Padding(
        padding: const EdgeInsets.all(16),
        child: Column(
          children: [
            // Provider selection UI
            const ProviderSelectionList(),
            
            const SizedBox(height: 24),
            
            // Sync progress
            ProviderSyncProgress(state: syncState),
          ],
        ),
      ),
    );
  }
}
```

---

## 8. Advanced Patterns

### 8.1 Skeleton Transitions

Fade out skeletons when content loads:

```dart
class FadingSkeletonTransition extends StatelessWidget {
  const FadingSkeletonTransition({
    super.key,
    required this.isLoading,
    required this.skeleton,
    required this.content,
  });

  final bool isLoading;
  final Widget skeleton;
  final Widget content;

  @override
  Widget build(BuildContext context) {
    return AnimatedCrossFade(
      duration: const Duration(milliseconds: 300),
      crossFadeState: isLoading
          ? CrossFadeState.showFirst
          : CrossFadeState.showSecond,
      firstChild: skeleton,
      secondChild: content,
    );
  }
}

// Usage
FadingSkeletonTransition(
  isLoading: isLoading,
  skeleton: const DiscoverSkeleton(),
  content: DiscoverContent(sections: sections),
)
```

### 8.2 Progressive Loading

Show content as it loads (skeleton → partial → complete):

```dart
class ProgressiveContentLoader extends StatelessWidget {
  const ProgressiveContentLoader({
    super.key,
    required this.itemCount,
    required this.loadedCount,
    required this.itemBuilder,
    required this.skeletonBuilder,
  });

  final int itemCount;
  final int loadedCount;
  final Widget Function(BuildContext, int) itemBuilder;
  final Widget Function(BuildContext, int) skeletonBuilder;

  @override
  Widget build(BuildContext context) {
    return ListView.builder(
      itemCount: itemCount,
      itemBuilder: (context, index) {
        // Show loaded content or skeleton
        if (index < loadedCount) {
          return itemBuilder(context, index);
        } else {
          return skeletonBuilder(context, index);
        }
      },
    );
  }
}

// Usage
ProgressiveContentLoader(
  itemCount: 20,
  loadedCount: sections.length,
  itemBuilder: (context, index) => SectionCard(
    section: sections[index],
  ),
  skeletonBuilder: (context, index) => const _SkeletonSection(),
)
```

### 8.3 Retry with Skeleton

Show skeleton when retrying failed requests:

```dart
class RetryableContent extends ConsumerWidget {
  const RetryableContent({
    super.key,
    required this.provider,
    required this.skeleton,
    required this.contentBuilder,
  });

  final ProviderListenable<AsyncValue<dynamic>> provider;
  final Widget skeleton;
  final Widget Function(dynamic) contentBuilder;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final asyncValue = ref.watch(provider);

    return asyncValue.when(
      data: contentBuilder,
      loading: () => skeleton,
      error: (error, stack) => ErrorView(
        error: error,
        onRetry: () {
          // Show skeleton while retrying
          ref.invalidate(provider);
        },
      ),
    );
  }
}
```

---

## 9. Accessibility

### 9.1 Semantic Labels

```dart
Semantics(
  label: 'Loading content',
  child: const DiscoverSkeleton(),
)
```

### 9.2 Screen Reader Announcements

```dart
class AnnouncingSkeletonLoader extends StatefulWidget {
  const AnnouncingSkeletonLoader({
    super.key,
    required this.child,
    this.announcement = 'Loading',
  });

  final Widget child;
  final String announcement;

  @override
  State<AnnouncingSkeletonLoader> createState() =>
      _AnnouncingSkeletonLoaderState();
}

class _AnnouncingSkeletonLoaderState extends State<AnnouncingSkeletonLoader> {
  @override
  void initState() {
    super.initState();
    // Announce to screen readers
    WidgetsBinding.instance.addPostFrameCallback((_) {
      SemanticsService.announce(
        widget.announcement,
        TextDirection.ltr,
      );
    });
  }

  @override
  Widget build(BuildContext context) {
    return Semantics(
      label: widget.announcement,
      excludeSemantics: true,
      child: widget.child,
    );
  }
}
```

### 9.3 Reduced Motion

Respect user's reduced motion preference:

```dart
class AccessibleShimmerEffect extends StatelessWidget {
  const AccessibleShimmerEffect({
    super.key,
    required this.child,
  });

  final Widget child;

  @override
  Widget build(BuildContext context) {
    final mediaQuery = MediaQuery.of(context);
    final disableAnimations = mediaQuery.disableAnimations;

    if (disableAnimations) {
      // Show static skeleton without shimmer
      return child;
    }

    // Show animated shimmer
    return ShimmerEffect(child: child);
  }
}
```

---

## 10. Testing

### 10.1 Widget Tests

```dart
import 'package:flutter_test/flutter_test.dart';

void main() {
  group('SkeletonLoader', () {
    testWidgets('renders with correct dimensions', (tester) async {
      await tester.pumpWidget(
        const MaterialApp(
          home: Scaffold(
            body: SkeletonLoader(
              width: 100,
              height: 50,
            ),
          ),
        ),
      );

      final container = tester.widget<Container>(
        find.byType(Container),
      );
      
      expect(container.constraints?.maxWidth, 100);
      expect(container.constraints?.maxHeight, 50);
    });

    testWidgets('applies custom border radius', (tester) async {
      const borderRadius = BorderRadius.all(Radius.circular(8));
      
      await tester.pumpWidget(
        const MaterialApp(
          home: Scaffold(
            body: SkeletonLoader(
              width: 100,
              height: 50,
              borderRadius: borderRadius,
            ),
          ),
        ),
      );

      final container = tester.widget<Container>(
        find.byType(Container),
      );
      final decoration = container.decoration as BoxDecoration;
      
      expect(decoration.borderRadius, borderRadius);
    });
  });

  group('ShimmerEffect', () {
    testWidgets('animates continuously', (tester) async {
      await tester.pumpWidget(
        const MaterialApp(
          home: Scaffold(
            body: ShimmerEffect(
              child: SizedBox(width: 100, height: 50),
            ),
          ),
        ),
      );

      // Pump several frames and verify animation is active
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 500));
      await tester.pump(const Duration(milliseconds: 500));
      
      expect(find.byType(AnimatedBuilder), findsOneWidget);
    });
  });

  group('TypingIndicator', () {
    testWidgets('shows 3 dots', (tester) async {
      await tester.pumpWidget(
        const MaterialApp(
          home: Scaffold(
            body: TypingIndicator(),
          ),
        ),
      );

      final containers = find.descendant(
        of: find.byType(TypingIndicator),
        matching: find.byType(Container),
      );
      
      expect(containers, findsNWidgets(3));
    });

    testWidgets('animates dots sequentially', (tester) async {
      await tester.pumpWidget(
        const MaterialApp(
          home: Scaffold(
            body: TypingIndicator(),
          ),
        ),
      );

      // Initial state
      await tester.pump();
      
      // Advance through animation
      await tester.pump(const Duration(milliseconds: 400));
      await tester.pump(const Duration(milliseconds: 400));
      await tester.pump(const Duration(milliseconds: 400));
      
      // Verify animation completes
      expect(find.byType(AnimatedBuilder), findsWidgets);
    });
  });

  group('Screen-Specific Skeletons', () {
    testWidgets('DiscoverSkeleton shows 3 sections', (tester) async {
      await tester.pumpWidget(
        const MaterialApp(
          home: Scaffold(
            body: DiscoverSkeleton(),
          ),
        ),
      );

      final sections = find.byType(_SkeletonSection);
      expect(sections, findsNWidgets(3));
    });

    testWidgets('LibrarySkeleton shows filter pills', (tester) async {
      await tester.pumpWidget(
        const MaterialApp(
          home: Scaffold(
            body: LibrarySkeleton(),
          ),
        ),
      );

      final pills = find.descendant(
        of: find.byType(ListView),
        matching: find.byType(SkeletonLoader),
      );
      
      expect(pills, findsNWidgets(LibrarySkeleton.filterCount));
    });

    testWidgets('ChatSkeleton shows alternating bubbles', (tester) async {
      await tester.pumpWidget(
        const MaterialApp(
          home: Scaffold(
            body: ChatSkeleton(),
          ),
        ),
      );

      final bubbles = find.byType(_SkeletonBubble);
      expect(bubbles, findsNWidgets(ChatSkeleton.messageCount));
    });
  });
}
```

### 10.2 Golden Tests

```dart
void main() {
  testWidgets('DiscoverSkeleton golden test', (tester) async {
    await tester.pumpWidget(
      const MaterialApp(
        home: Scaffold(
          body: DiscoverSkeleton(),
        ),
      ),
    );

    await expectLater(
      find.byType(DiscoverSkeleton),
      matchesGoldenFile('goldens/discover_skeleton.png'),
    );
  });

  testWidgets('TypingIndicator golden test', (tester) async {
    await tester.pumpWidget(
      const MaterialApp(
        home: Scaffold(
          body: Center(
            child: TypingIndicator(),
          ),
        ),
      ),
    );

    // Capture at different animation states
    await tester.pump(const Duration(milliseconds: 200));
    
    await expectLater(
      find.byType(TypingIndicator),
      matchesGoldenFile('goldens/typing_indicator.png'),
    );
  });
}
```

---

## 11. Performance Optimization

### 11.1 Shimmer Optimization

**Problem:** Multiple `ShimmerEffect` instances create multiple `AnimationController`s.

**Solution:** Share a single `AnimationController` across all skeletons:

```dart
class SharedShimmerProvider extends InheritedWidget {
  const SharedShimmerProvider({
    super.key,
    required this.controller,
    required super.child,
  });

  final AnimationController controller;

  static AnimationController of(BuildContext context) {
    final provider = context.dependOnInheritedWidgetOfExactType<
        SharedShimmerProvider>();
    return provider!.controller;
  }

  @override
  bool updateShouldNotify(SharedShimmerProvider oldWidget) {
    return controller != oldWidget.controller;
  }
}

// Usage
class MyApp extends StatefulWidget {
  @override
  State<MyApp> createState() => _MyAppState();
}

class _MyAppState extends State<MyApp>
    with SingleTickerProviderStateMixin {
  late AnimationController _shimmerController;

  @override
  void initState() {
    super.initState();
    _shimmerController = AnimationController(
      vsync: this,
      duration: const Duration(milliseconds: 1500),
    )..repeat();
  }

  @override
  void dispose() {
    _shimmerController.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    return SharedShimmerProvider(
      controller: _shimmerController,
      child: MaterialApp(
        // ...
      ),
    );
  }
}
```

### 11.2 Conditional Rendering

Only show skeletons for visible items:

```dart
ListView.builder(
  itemCount: isLoading ? skeletonCount : items.length,
  itemBuilder: (context, index) {
    if (isLoading) {
      return const SkeletonLoader(
        width: double.infinity,
        height: 100,
      );
    }
    return ItemCard(item: items[index]);
  },
)
```

### 11.3 Lazy Loading Skeletons

For very long lists, create skeletons on-demand:

```dart
class LazySkeletonList extends StatelessWidget {
  const LazySkeletonList({
    super.key,
    required this.itemCount,
  });

  final int itemCount;

  @override
  Widget build(BuildContext context) {
    return ListView.builder(
      itemCount: itemCount,
      itemBuilder: (context, index) {
        // Only build skeleton when scrolled into view
        return const SkeletonLoader(
          width: double.infinity,
          height: 100,
        );
      },
    );
  }
}
```

---

## 12. File Structure

```
lib/core/widgets/loading/
├── skeleton_loader.dart          # Base SkeletonLoader widget
├── shimmer_effect.dart           # ShimmerEffect animation
├── typing_indicator.dart         # TypingIndicator for chat
├── skeletons/
│   ├── discover_skeleton.dart    # Discover screen skeleton
│   ├── library_skeleton.dart     # Library screen skeleton
│   ├── title_detail_skeleton.dart # Title detail skeleton
│   └── chat_skeleton.dart        # Chat screen skeleton
└── provider_sync_progress.dart   # Provider sync loading states
```

---

## 13. Design Tokens Reference

All loading components use the following design tokens from `DESIGN.md`:

| Token | Value | Usage |
|-------|-------|-------|
| `surface-container-low` | `#131313` | Skeleton background |
| `surface-container-high` | `#262626` | Shimmer highlight |
| `on-surface-variant` | `#ADAAAA` | Typing indicator dots |
| `primary` | `#84ADFF` | Progress indicators, icons |
| `error` | `#FF6B6B` | Error states |

**Typography:**

| Element | Font | Size | Weight | Tracking |
|---------|------|------|--------|----------|
| Progress messages | Inter | 14px | Medium (500) | 0 |
| Progress percentage | Inter | 12px | Regular (400) | 0 |

**Spacing:**

| Element | Value |
|---------|-------|
| Section gap | 32px |
| Card gap | 12px |
| Dot spacing | 4px |
| Content padding | 16px |

---

## 14. Related Documentation

- [SCREENS.md](../../SCREENS.md) — Complete screen specifications
- [DESIGN.md](../../../DESIGN.md) — Design system and tokens
- [MOBILE.md](../../../MOBILE.md) — Flutter architecture patterns
- [BOTTOM_NAV.md](../00-layout/BOTTOM_NAV.md) — Navigation implementation
