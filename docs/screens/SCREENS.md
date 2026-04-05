# Milo — Screen Specifications

**Version:** 0.1 (MVP)  
**Status:** Pre-development  
**Last Updated:** April 2026

---

## Table of Contents

1. [Global Layout](#1-global-layout)
   - 1.1 [Top Bar](#11-top-bar)
   - 1.2 [Bottom Navigation Bar](#12-bottom-navigation-bar)
   - 1.3 [Safe Areas & System UI](#13-safe-areas--system-ui)
2. [Onboarding Flow](#2-onboarding-flow)
   - 2.1 [Splash Screen](#21-splash-screen)
   - 2.2 [Auth Screen](#22-auth-screen)
   - 2.3 [Taste Quiz Flow](#23-taste-quiz-flow)
   - 2.4 [Provider Connect Screen](#24-provider-connect-screen)
3. [Main Tab Navigation](#3-main-tab-navigation)
4. [Chat Tab](#4-chat-tab)
   - 4.1 [Chat Screen](#41-chat-screen)
   - 4.2 [User Message Bubble](#42-user-message-bubble)
   - 4.3 [Assistant Message Bubble](#43-assistant-message-bubble)
   - 4.4 [Recommendation Card](#44-recommendation-card)
   - 4.5 [Graph Snippet](#45-graph-snippet)
   - 4.6 [Chat Input Bar](#46-chat-input-bar)
   - 4.7 [Streaming Behavior](#47-streaming-behavior)
5. [Discover Tab](#5-discover-tab)
   - 5.1 [Discover Screen](#51-discover-screen)
   - 5.2 [Milo-Narrated Section](#52-milo-narrated-section)
   - 5.3 [Title Card](#53-title-card)
   - 5.4 [Section Refresh](#54-section-refresh)
6. [Library Tab](#6-library-tab)
   - 6.1 [Library Screen](#61-library-screen)
   - 6.2 [Status Filter Tabs](#62-status-filter-tabs)
   - 6.3 [Content Type Toggle](#63-content-type-toggle)
   - 6.4 [Library Title Card](#64-library-title-card)
7. [Profile Tab](#7-profile-tab)
   - 7.1 [Profile Screen](#71-profile-screen)
   - 7.2 [Taste Memory Section](#72-taste-memory-section)
   - 7.3 [Connected Providers Section](#73-connected-providers-section)
   - 7.4 [Account Section](#74-account-section)
8. [Title Detail Screens](#8-title-detail-screens)
   - 8.1 [Title Detail Sheet (Peek)](#81-title-detail-sheet-peek)
   - 8.2 [Title Full Detail (Expanded)](#82-title-full-detail-expanded)
9. [Search](#9-search)
   - 9.1 [Search Bar](#91-search-bar)
   - 9.2 [Search Results](#92-search-results)
10. [Supporting Screens](#10-supporting-screens)
    - 10.1 [Settings Screen](#101-settings-screen)
    - 10.2 [Provider OAuth WebView](#102-provider-oauth-webview)
11. [Empty States](#11-empty-states)
12. [Loading States](#12-loading-states)
13. [Navigation Flows](#13-navigation-flows)

---

## 1. Global Layout

The global layout defines the persistent UI chrome that appears across all main screens. This includes the Milo wordmark header and the bottom navigation bar.

### 1.1 Top Bar

The top bar is a minimal, brand-focused header that appears on all main tab screens. It features only the Milo wordmark and a connection status indicator.

#### Specifications

| Property | Value |
|----------|-------|
| Height | 56px (excluding safe area) |
| Background | `#0E0E0E` (surface / The Void) |
| Alignment | Center (both wordmark and dot centered as a unit) |
| Elevation | None (flat, no shadow) |
| Blur | None |

#### Wordmark

| Property | Value |
|----------|-------|
| Text | `milo` (lowercase, no capitalization) |
| Font Family | Manrope |
| Font Weight | Bold (700) |
| Font Size | 22px |
| Color | `#FFFFFF` (on-surface / Pure White) |
| Letter Spacing | +0.3px |

#### Status Indicator Dot

| Property | Value |
|----------|-------|
| Position | 6px to the right of the wordmark's trailing edge |
| Vertical Alignment | Centered with wordmark baseline |
| Size | 7px × 7px |
| Shape | Circle |
| Color (Connected) | `#7C8FA3` (Muted Grey-Blue) |
| Color (Disconnected) | `#4A4A4A` (Dim Grey) |
| Color (Error) | `#FF6B6B` (Soft Red) |

#### Behavior

| Context | Behavior |
|---------|----------|
| Main tabs | Wordmark + dot visible |
| Modal screens | Top bar hidden, screen-specific header shown |
| Title detail (expanded) | Top bar replaced with back navigation |
| Onboarding screens | Top bar hidden |

#### Status Dot States

| State | Dot Color | Meaning |
|-------|-----------|---------|
| Connected | `#7C8FA3` | Normal operation, backend reachable |
| Connecting | `#7C8FA3` (pulsing) | Establishing connection |
| Disconnected | `#4A4A4A` | No network or backend unreachable |
| Error | `#FF6B6B` | Connection error requiring attention |

The dot should pulse gently (opacity 50% → 100% over 1s) when in "Connecting" state.

---

### 1.2 Bottom Navigation Bar

The bottom navigation bar provides access to the four main sections of the app. It follows a glassmorphic design per the Cinematic Noir design system.

#### Specifications

| Property | Value |
|----------|-------|
| Height | 72px (excluding safe area) |
| Background | `surface-container-low` (`#131313`) @ 70% opacity |
| Blur | 18px backdrop blur |
| Border | `outline-variant` @ 12% opacity, 1px top edge only |
| Corner Radius | None (full-width bar) |
| Position | Fixed to bottom, above system navigation |

#### Tab Structure

| Index | Tab | Icon (Inactive) | Icon (Active) | Label |
|-------|-----|-----------------|---------------|-------|
| 0 | Discover | `explore_outlined` | `explore` | Discover |
| 1 | Chat | `chat_bubble_outline` | `chat_bubble` | Chat |
| 2 | Library | `menu_book_outlined` | `menu_book` | Library |
| 3 | Profile | `person_outline` | `person` | Profile |

#### Default Tab

The default tab on app launch (for authenticated users) is **Chat (index 1)**. Chat is the home screen per the product specification.

#### Icon States

| State | Icon Color | Label Color | Indicator |
|-------|------------|-------------|-----------|
| Inactive | `on-surface-variant` (`#ADAAAA`) @ 50% | `on-surface-variant` @ 50% | None |
| Active | `primary` (`#84ADFF`) | `primary` (`#84ADFF`) | Soft pill background |

#### Active Indicator

| Property | Value |
|----------|-------|
| Shape | Pill (rounded rectangle) |
| Size | Icon width + 28px horizontal padding, icon height + 8px vertical |
| Background | `primary` (`#84ADFF`) @ 18% opacity |
| Corner Radius | 20px |
| Animation | 250ms ease-out transition |

#### Label Typography

| Property | Value |
|----------|-------|
| Font Family | Inter |
| Font Weight | Medium (500) |
| Font Size | 12px |
| Letter Spacing | +0.02em |

#### Behavior

| Context | Behavior |
|---------|----------|
| Tab tap | Switch to tab, scroll to top if already on tab |
| Tab state | Each tab maintains independent scroll position |
| Hidden contexts | Bottom bar hidden during onboarding, OAuth flows, and full-screen modals |

---

### 1.3 Safe Areas & System UI

#### Status Bar

| Property | Value |
|----------|-------|
| Style | Light content (white icons/text) |
| Background | Transparent (content renders edge-to-edge) |

#### Navigation Bar (Android)

| Property | Value |
|----------|-------|
| Style | Edge-to-edge with gesture navigation support |
| Background | Transparent or `#0E0E0E` for button navigation |

#### Safe Area Handling

| Area | Treatment |
|------|-----------|
| Top | Content starts below status bar; top bar sits within safe area |
| Bottom | Bottom nav sits above system navigation; content scrolls behind |
| Left/Right | Full bleed on most screens; 16px padding for text content |

---

## 2. Onboarding Flow

The onboarding flow guides new users from first launch through authentication, taste profiling, and optional provider connection. The flow is linear and cannot be skipped, though provider connection can be deferred.

### Flow Sequence

```
App Launch (New User)
       │
       ▼
   Splash Screen
       │
       ▼
   Auth Screen (Google Sign-In)
       │
       ▼
   Taste Quiz Flow (5-10 questions)
       │
       ▼
   Provider Connect Screen (skippable)
       │
       ▼
   Main App (Chat Tab)
```

---

### 2.1 Splash Screen

The splash screen displays the Milo branding while the app initializes and checks authentication state.

#### Layout

| Element | Specification |
|---------|---------------|
| Background | `#0E0E0E` (surface) |
| Logo | Milo wordmark centered vertically and horizontally |
| Loading Indicator | None visible (implicit loading) |

#### Logo Specifications

| Property | Value |
|----------|-------|
| Text | `milo` (lowercase) |
| Font Family | Manrope |
| Font Weight | Bold (700) |
| Font Size | 48px |
| Color | `#FFFFFF` |
| Letter Spacing | +0.5px |

#### Behavior

| Condition | Action |
|-----------|--------|
| Authenticated + Onboarded | Transition to Chat Tab (fade, 300ms) |
| Authenticated + Not Onboarded | Transition to Taste Quiz |
| Not Authenticated | Transition to Auth Screen |
| Error | Show retry prompt after 5s timeout |

#### Duration

| Context | Duration |
|---------|----------|
| Minimum display | 800ms (brand impression) |
| Maximum display | 3s (then show error state) |

---

### 2.2 Auth Screen

The auth screen presents Google Sign-In as the sole authentication method.

#### Layout

| Region | Content |
|--------|---------|
| Top (40%) | Milo logo + tagline |
| Center | Illustration or brand visual (optional) |
| Bottom (30%) | Sign-in button + terms text |

#### Logo Section

| Element | Specification |
|---------|---------------|
| Wordmark | `milo` in Manrope Bold, 36px, white |
| Tagline | "Your personal guide to what's worth watching" |
| Tagline Style | Inter Regular, 16px, `on-surface-variant` |
| Spacing | 12px between wordmark and tagline |

#### Sign-In Button

| Property | Value |
|----------|-------|
| Type | Google Sign-In branded button |
| Style | Standard Google branding (white background, Google logo) |
| Width | Full width minus 32px horizontal padding |
| Height | 56px |
| Corner Radius | 28px (pill shape) |
| Position | 48px from bottom safe area |

#### Terms Text

| Property | Value |
|----------|-------|
| Text | "By continuing, you agree to our Terms of Service and Privacy Policy" |
| Font | Inter Regular, 12px |
| Color | `on-surface-variant` @ 60% |
| Links | Underlined, `primary` color on tap |
| Position | 16px below sign-in button |

#### Error States

| Error | Display |
|-------|---------|
| Sign-in cancelled | No message (user-initiated) |
| Network error | "Unable to connect. Please check your internet connection." |
| Auth failed | "Sign-in failed. Please try again." |
| Account error | "There was a problem with your account. Please contact support." |

Error messages appear as a snackbar from the bottom, dismissible, with retry action.

---

### 2.3 Taste Quiz Flow

The taste quiz is a conversational onboarding experience where Milo asks questions and the user responds by tapping cards or buttons. This establishes initial taste signals before the user has any watch history.

#### Overall Structure

| Property | Value |
|----------|-------|
| Format | Conversational (Milo asks, user responds) |
| Questions | 7-10 total |
| Progress | Linear indicator at top |
| Navigation | Forward only (no back button) |
| Skip | Individual questions cannot be skipped |

#### Layout

| Region | Content |
|--------|---------|
| Top | Progress indicator (linear) |
| Center (60%) | Milo's question + response options |
| Bottom | Implicit (responses are inline) |

#### Progress Indicator

| Property | Value |
|----------|-------|
| Type | Linear progress bar |
| Height | 3px |
| Background | `surface-container-low` |
| Fill | `primary` gradient (left to right) |
| Position | Top of screen, below safe area |

#### Milo Question Display

| Property | Value |
|----------|-------|
| Avatar | Small Milo icon (24px) or subtle brand mark |
| Text Style | Inter Medium, 20px, white |
| Max Width | 85% of screen width |
| Alignment | Left-aligned |
| Animation | Fade in + slide up (300ms, staggered) |

#### Question Types

**Type 1: Single Choice (Buttons)**

Used for simple categorical questions.

| Property | Value |
|----------|-------|
| Options | 2-4 text buttons |
| Layout | Vertical stack, 12px gap |
| Button Style | `surface-container-high` background, white text, 16px vertical padding |
| Selected State | `primary` background, white text |
| Animation | Options appear staggered (100ms delay each) |

Example Questions:
- "Do you watch more anime, western shows, or both equally?"
- "What kind of pacing do you prefer?"

**Type 2: Multi-Select Grid (Title Cards)**

Used for selecting favorite titles.

| Property | Value |
|----------|-------|
| Options | 12-20 title cards |
| Layout | 3-column grid, 8px gap |
| Card Size | ~100px width, poster aspect ratio (2:3) |
| Selection | Tap to toggle, checkmark overlay when selected |
| Minimum Selection | 3 titles |
| Maximum Selection | 10 titles |

Example Questions:
- "Pick a few shows you've loved recently"
- "Select any titles you've already seen"

**Type 3: Multi-Select Chips (Tags)**

Used for mood, theme, or genre preferences.

| Property | Value |
|----------|-------|
| Options | 8-15 chips |
| Layout | Wrap flow, 8px gap |
| Chip Style | `surface-container-low` background, `on-surface-variant` text |
| Selected Style | `primary` @ 20% background, `primary` text, subtle border |
| Minimum Selection | 2 |
| Maximum Selection | 6 |

Example Questions:
- "What moods are you drawn to?"
- "Any themes you particularly enjoy?"

#### Question Flow

| # | Question | Type | Options |
|---|----------|------|---------|
| 1 | Content type preference | Single Choice | Anime / Western / Both |
| 2 | Favorite titles (seeded by Q1) | Multi-Select Grid | 15-20 popular titles |
| 3 | Pacing preference | Single Choice | Slow-burn / Fast-paced / Depends |
| 4 | Mood preferences | Multi-Select Chips | Dark, Uplifting, Tense, Cozy, Mind-bending, Romantic, etc. |
| 5 | Theme preferences | Multi-Select Chips | Revenge, Coming-of-age, Found family, Mystery, etc. |
| 6 | Titles to avoid (optional) | Multi-Select Grid | Titles similar to Q2 |
| 7 | Episode count preference | Single Choice | Short (< 13), Medium (13-26), Long (50+), No preference |

#### Milo Reactions

After each answer, Milo responds with a brief acknowledgment before the next question. These should feel natural, not robotic.

| Context | Example Reactions |
|---------|-------------------|
| After title selection | "Great taste. I can see a pattern forming already." |
| After mood selection | "Interesting mix. I'll keep that in mind." |
| After pacing choice | "Got it. Let's keep going." |
| After completion | "I think I have a good sense of your taste now." |

Reactions appear briefly (1.5s) then transition to the next question.

#### Transitions

| Transition | Animation |
|------------|-----------|
| Question exit | Fade out + slide left (200ms) |
| Question enter | Fade in + slide from right (300ms) |
| Milo reaction | Fade in (200ms), hold 1.5s, fade out (200ms) |
| Progress bar | Smooth fill animation (300ms) |

#### Completion

Upon completing all questions, display a brief confirmation before transitioning to Provider Connect:

| Element | Content |
|---------|---------|
| Milo Message | "Perfect. I've got enough to start making recommendations. One more thing—" |
| Transition | Auto-advance to Provider Connect after 2s, or tap to continue |

---

### 2.4 Provider Connect Screen

The provider connect screen allows users to optionally link their AniList and/or Trakt accounts to import existing watch history.

#### Layout

| Region | Content |
|--------|---------|
| Top | Milo explanation message |
| Center | Provider cards (AniList, Trakt) |
| Bottom | Skip button |

#### Milo Message

| Property | Value |
|----------|-------|
| Text | "Want to import your watch history? This helps me understand you even better, but you can always do this later." |
| Style | Inter Regular, 16px, `on-surface-variant` |
| Position | 32px below safe area |

#### Provider Cards

Each provider is displayed as a tappable card.

| Property | Value |
|----------|-------|
| Layout | Vertical stack, 16px gap |
| Card Background | `surface-container-low` |
| Card Padding | 20px |
| Card Corner Radius | 16px |
| Card Width | Full width minus 32px horizontal padding |

**Card Content:**

| Element | Specification |
|---------|---------------|
| Provider Logo | 32px height, left-aligned |
| Provider Name | Inter SemiBold, 18px, white |
| Description | "Import your anime watch history" / "Import movies & TV shows" |
| Description Style | Inter Regular, 14px, `on-surface-variant` |
| Action | "Connect" text, `primary` color, right-aligned |

**Card States:**

| State | Appearance |
|-------|------------|
| Default | As specified above |
| Tapped | Slight scale down (0.98), surface brightness increase |
| Connected | Checkmark icon, "Connected" text in green, username displayed |
| Syncing | Spinner icon, "Syncing..." text |

#### Skip Button

| Property | Value |
|----------|-------|
| Text | "Skip for now" |
| Style | Text button, Inter Medium, 16px, `on-surface-variant` |
| Position | Centered, 32px from bottom safe area |
| Tap Area | Full width, 48px height |

#### Post-Connection Behavior

| Action | Result |
|--------|--------|
| Provider connected | Show "Connected" state, begin background sync |
| Both providers connected | Show "Continue" button replacing Skip |
| Skip tapped | Transition to main app immediately |
| Continue tapped | Transition to main app |

#### Transition to Main App

| Property | Value |
|----------|-------|
| Animation | Fade out onboarding, fade in main shell |
| Duration | 400ms |
| Destination | Chat Tab with Milo's first message |

---

## 3. Main Tab Navigation

The main app uses a 4-tab bottom navigation structure. All tabs share the global top bar (Milo wordmark) and bottom navigation bar.

### Tab Configuration

| Property | Value |
|----------|-------|
| Tab Count | 4 |
| Default Tab | Chat (index 1) |
| Tab Order | Discover (0), Chat (1), Library (2), Profile (3) |
| Persistence | Each tab maintains scroll position independently |

### Tab Switching Behavior

| Action | Behavior |
|--------|----------|
| Tap inactive tab | Switch to tab, maintain scroll position |
| Tap active tab | Scroll to top of current tab |
| System back | Exit app (from any tab) or close modal |

### Deep Link Mapping

| URI Pattern | Destination |
|-------------|-------------|
| `milo://discover` | Discover Tab |
| `milo://chat` | Chat Tab |
| `milo://library` | Library Tab |
| `milo://profile` | Profile Tab |
| `milo://title/{id}` | Title Detail Sheet over current tab |

### State Preservation

| Context | Behavior |
|---------|----------|
| Tab switch | Preserve scroll position, preserve any in-progress actions |
| App background | Preserve all tab states |
| App termination | Restore last active tab on next launch |
| Memory pressure | May discard non-visible tab states (restore on switch) |

---

## 4. Chat Tab

The Chat tab is the primary interface of Milo. It presents a single, continuous conversation between the user and Milo. Chat is the home screen—users land here by default.

### 4.1 Chat Screen

#### Layout Structure

| Region | Content |
|--------|---------|
| Top | Global top bar (Milo wordmark) |
| Center | Message list (scrollable) |
| Bottom | Chat input bar (sticky) |

#### Message List

| Property | Value |
|----------|-------|
| Scroll Direction | Reverse (newest messages at bottom) |
| Padding | 16px horizontal, 8px between messages |
| Top Padding | 16px below top bar |
| Bottom Padding | Height of input bar + 16px |

#### Scroll Behavior

| Action | Behavior |
|--------|----------|
| New message (at bottom) | Auto-scroll to show new message |
| New message (scrolled up) | Do not auto-scroll; show "New message" indicator |
| User scrolls up | Disable auto-scroll until user returns to bottom |
| Tap "New message" indicator | Scroll to bottom |

#### New Message Indicator

| Property | Value |
|----------|-------|
| Visibility | Shown when new messages arrive while scrolled up |
| Position | Floating, centered, 80px above input bar |
| Style | Pill shape, `surface-container-high` background, `primary` text |
| Text | "New message" or "↓ New messages" |
| Tap Action | Animate scroll to bottom |

#### First Message (Milo Speaks First)

Every chat session opens with Milo having already said something. The first message should be contextual and relevant.

| Context | Example Opening |
|---------|-----------------|
| Brand new user | "Welcome! I've been looking forward to helping you find your next favorite. What are you in the mood for?" |
| Returning user (same day) | "Back already? I like your enthusiasm. Anything specific on your mind?" |
| Returning user (new day) | "Good to see you again. I noticed [title] just released a new season—interested?" |
| After provider sync | "I've finished importing your history from [provider]. I found some interesting patterns in what you've watched." |

---

### 4.2 User Message Bubble

User messages appear on the right side of the screen.

#### Layout

| Property | Value |
|----------|-------|
| Alignment | Right (trailing) |
| Max Width | 82% of screen width |
| Margin | 16px from right edge |
| Margin Bottom | 8px |

#### Bubble Style

| Property | Value |
|----------|-------|
| Background | `primary` (`#84ADFF`) |
| Corner Radius | 18px (all corners) |
| Padding | 12px horizontal, 10px vertical |

#### Text Style

| Property | Value |
|----------|-------|
| Font Family | Inter |
| Font Weight | Regular (400) |
| Font Size | 15px |
| Color | `#FFFFFF` (white) |
| Line Height | 1.4 |

#### Timestamp

| Property | Value |
|----------|-------|
| Visibility | Hidden by default, shown on message tap |
| Position | Below bubble, right-aligned |
| Style | Inter Regular, 11px, `on-surface-variant` @ 60% |
| Format | "2:34 PM" or "Yesterday, 2:34 PM" |

---

### 4.3 Assistant Message Bubble

Milo's messages appear on the left side and can contain rich content including text, recommendation cards, and graph snippets.

#### Layout

| Property | Value |
|----------|-------|
| Alignment | Left (leading) |
| Max Width | 82% of screen width |
| Margin | 16px from left edge |
| Margin Bottom | 8px |

#### Bubble Style

| Property | Value |
|----------|-------|
| Background | `surface-container-high` (`#262626`) |
| Corner Radius | 18px (all corners) |
| Padding | 12px horizontal, 10px vertical |
| Border | None (per "No-Line" rule) |

#### Text Style

| Property | Value |
|----------|-------|
| Font Family | Inter |
| Font Weight | Regular (400) |
| Font Size | 15px |
| Color | `on-surface` (`#FFFFFF`) |
| Line Height | 1.4 |

#### Rich Content Structure

Milo's messages can contain multiple content types in sequence:

```
AssistantBubble
├── Text (optional, markdown supported)
├── RecommendationCard[] (0 or more)
├── GraphSnippet (optional)
└── Text (optional, closing remarks)
```

Each content block has 12px vertical spacing between them.

#### Markdown Support

| Element | Rendering |
|---------|-----------|
| **Bold** | Inter SemiBold |
| *Italic* | Inter Italic |
| `Code` | Monospace, `surface-container-low` background |
| Links | `primary` color, underlined |
| Lists | Indented with bullet/number |

---

### 4.4 Recommendation Card

Recommendation cards are embedded within assistant message bubbles. They present a title recommendation with rationale.

#### Layout

| Property | Value |
|----------|-------|
| Width | Full bubble width (stretches to max width) |
| Min Height | 100px |
| Margin | 8px vertical (within bubble content) |

#### Card Structure

```
RecommendationCard
├── Poster (left, 70px width)
├── Content (right)
│   ├── Title
│   ├── Metadata (year, type, episodes)
│   ├── Rationale
│   └── Confidence (optional)
└── Tap Target (full card)
```

#### Poster

| Property | Value |
|----------|-------|
| Width | 70px |
| Aspect Ratio | 2:3 (vertical poster) |
| Corner Radius | 8px |
| Placeholder | `surface-container-highest` with film icon |

#### Content Area

| Element | Style |
|---------|-------|
| Title | Inter SemiBold, 15px, white |
| Metadata | Inter Regular, 12px, `on-surface-variant` |
| Rationale | Inter Regular, 13px, `on-surface-variant`, italic |
| Confidence | Inter Medium, 11px, `primary` (e.g., "High match") |

#### Rationale Text

The rationale explains why Milo recommended this title. It must always be present (per product spec).

| Property | Value |
|----------|-------|
| Max Lines | 2 (truncate with ellipsis) |
| Examples | "Because you rated Vinland Saga 9/10", "Similar themes to Monster", "From the director of Cowboy Bebop" |

#### Confidence Indicator

| Level | Display | Color |
|-------|---------|-------|
| High | "High match" | `primary` |
| Medium | "Good match" | `on-surface-variant` |
| Low | "Worth exploring" | `on-surface-variant` @ 60% |

#### Tap Behavior

| Action | Result |
|--------|--------|
| Tap card | Open Title Detail Sheet |
| Long press | No action (reserved for future) |

---

### 4.5 Graph Snippet

Graph snippets surface relationship context inline—showing connections between titles, creators, or user preferences.

#### Layout

| Property | Value |
|----------|-------|
| Width | Full bubble width |
| Background | `surface-container-low` @ 50% |
| Corner Radius | 12px |
| Padding | 12px |
| Margin | 8px vertical (within bubble) |

#### Content Structure

```
GraphSnippet
├── Icon (relationship type)
├── Text (relationship description)
└── Entities (tappable links)
```

#### Icon

| Relationship | Icon |
|--------------|------|
| Director connection | Film/director icon |
| Actor connection | Person icon |
| Theme connection | Tag icon |
| Sequel/prequel | Link icon |

#### Text Style

| Property | Value |
|----------|-------|
| Font | Inter Regular, 13px |
| Color | `on-surface-variant` |
| Entity Names | Inter SemiBold, `primary` color |

#### Examples

- "Directed by **Shinichiro Watanabe**, who also directed **Cowboy Bebop** which you rated 9/10"
- "From **Studio MAPPA**, the same studio behind **Jujutsu Kaisen**"
- "Features **revenge** themes like **Vinland Saga** and **Monster**"

#### Tap Behavior

| Element | Action |
|---------|--------|
| Entity name | Open Title Detail Sheet for that title |
| Person name | No action MVP (future: open person detail) |

---

### 4.6 Chat Input Bar

The chat input bar is fixed at the bottom of the screen, always visible when the keyboard is not open.

#### Layout

| Property | Value |
|----------|-------|
| Position | Fixed to bottom, above safe area |
| Height | 56px (excluding safe area) |
| Background | `surface-container-low` |
| Border | `outline-variant` @ 10% opacity, 1px top |
| Padding | 8px horizontal, 8px vertical |

#### Structure

```
ChatInputBar
├── TextField (flex)
└── SendButton (fixed)
```

#### TextField

| Property | Value |
|----------|-------|
| Placeholder | "Ask Milo anything..." |
| Placeholder Color | `on-surface-variant` @ 40% |
| Text Color | `on-surface` (white) |
| Font | Inter Regular, 15px |
| Background | `surface-container-high` |
| Corner Radius | 24px |
| Padding | 12px horizontal |
| Max Lines | 5 (expands as user types) |
| Min Lines | 1 |

#### Send Button

| Property | Value |
|----------|-------|
| Size | 40px × 40px |
| Icon | Send arrow (right-pointing) |
| Icon Size | 20px |
| Background | `primary` |
| Corner Radius | 20px (circle) |
| Margin Left | 8px |

#### Send Button States

| State | Appearance |
|-------|------------|
| Empty input | Disabled, `primary` @ 30% opacity |
| Has input | Enabled, full `primary` background |
| Sending | Loading spinner replaces icon |
| Error | Red tint, tap to retry |

#### Keyboard Handling

| Event | Behavior |
|-------|----------|
| Keyboard opens | Input bar moves above keyboard, message list scrolls to show latest |
| Keyboard closes | Input bar returns to bottom |
| Send while keyboard open | Keep keyboard open, clear input |

---

### 4.7 Streaming Behavior

Milo's responses stream in real-time via Server-Sent Events (SSE). The UI must handle partial content gracefully.

#### Streaming Text

| Property | Value |
|----------|-------|
| Batching | Word-level (not character-level) |
| Update Frequency | Every 50-100ms |
| Animation | None (text simply appends) |
| Cursor | Blinking cursor at end while streaming |

#### Streaming Cursor

| Property | Value |
|----------|-------|
| Shape | Vertical bar, 2px wide, 16px tall |
| Color | `primary` |
| Animation | Blink (opacity 0 → 100%) every 500ms |
| Position | Inline, immediately after last character |
| Removal | Fade out when streaming completes |

#### Streaming Cards

Recommendation cards and graph snippets appear atomically—they do not stream in partially.

| Event | Behavior |
|-------|----------|
| `card` SSE event | Insert card at current position, animate in (fade + scale) |
| `graph_snippet` event | Insert snippet at current position |

#### Interruption Handling

| Scenario | Behavior |
|----------|----------|
| User sends message while streaming | Queue user message, continue streaming, then process queue |
| Network disconnect | Show "Reconnecting..." inline, resume from last event ID |
| Stream error | Show error message in bubble, offer "Retry" action |

#### Reconnection

| Property | Value |
|----------|-------|
| Backoff | Exponential (1s, 2s, 4s, 8s, max 15s) |
| Jitter | Random 0-500ms added |
| Max Attempts | 5 before showing persistent error |
| Resume | Use `Last-Event-ID` header to resume from last received event |

---

## 5. Discover Tab

The Discover tab presents curated recommendations organized into Milo-narrated sections. It is deliberately finite—not an infinite scroll feed.

### 5.1 Discover Screen

#### Layout Structure

| Region | Content |
|--------|---------|
| Top | Global top bar (Milo wordmark) |
| Below Top Bar | Search bar |
| Center | Scrollable sections |
| Bottom | Refresh button + bottom nav |

#### Scroll Container

| Property | Value |
|----------|-------|
| Type | Vertical scroll (CustomScrollView) |
| Pull-to-Refresh | Enabled |
| Bounce | iOS-style overscroll |

#### Content Structure

```
DiscoverScreen
├── SearchBar
├── Section[] (3-5 sections)
│   ├── MiloNarration (header text)
│   └── HorizontalCarousel (title cards)
└── RefreshButton
```

#### Section Count

| Property | Value |
|----------|-------|
| Minimum Sections | 3 |
| Maximum Sections | 5 |
| Finite | Yes (no infinite scroll) |

---

### 5.2 Milo-Narrated Section

Each section begins with Milo's "thought"—a personalized header that explains why these titles are being shown.

#### Section Header

| Property | Value |
|----------|-------|
| Padding | 16px horizontal, 24px top, 12px bottom |
| Text | Milo's narration |
| Font | Inter Medium, 16px |
| Color | `on-surface` (white) |
| Max Lines | 2 |

#### Narration Examples

| User Context | Example Narration |
|--------------|-------------------|
| New user (from onboarding) | "Based on your love of slow-burn dramas, you might be ready for..." |
| Has watch history | "Since you finished Monster, here's something with similar psychological depth..." |
| Director affinity | "You've watched everything by Shinichiro Watanabe—here's what his collaborators made..." |
| Generic fallback | "Popular with viewers who share your taste..." |
| Editorial | "Staff picks this season..." |

#### Horizontal Carousel

| Property | Value |
|----------|-------|
| Height | 200px (card height) |
| Scroll Direction | Horizontal |
| Padding | 16px left padding, cards extend to right edge |
| Gap | 12px between cards |
| Snap | None (free scroll) |
| Item Count | 5-10 per section |

---

### 5.3 Title Card

Title cards in Discover are poster-focused with minimal metadata.

#### Dimensions

| Property | Value |
|----------|-------|
| Width | 128px |
| Height | 192px (2:3 aspect ratio) |
| Corner Radius | 12px |

#### Structure

```
TitleCard
├── Poster (full bleed)
├── GradientScrim (bottom 40%)
└── Title (positioned at bottom)
```

#### Poster

| Property | Value |
|----------|-------|
| Fit | Cover |
| Placeholder | `surface-container-highest` with centered film icon |
| Loading | Shimmer animation |

#### Gradient Scrim

| Property | Value |
|----------|-------|
| Gradient | Linear, bottom to top |
| Colors | `#000000` @ 80% (bottom) to transparent (40% up) |
| Height | 40% of card height |

#### Title Text

| Property | Value |
|----------|-------|
| Position | Bottom-left, 8px padding |
| Font | Inter SemiBold, 12px |
| Color | White |
| Max Lines | 2 |
| Overflow | Ellipsis |

#### Tap Behavior

| Action | Result |
|--------|--------|
| Tap | Open Title Detail Sheet |
| Long Press | No action (reserved) |

---

### 5.4 Section Refresh

The Discover screen has a manual refresh mechanism at the bottom.

#### Refresh Button

| Property | Value |
|----------|-------|
| Position | Centered, 24px below last section |
| Style | Text button |
| Text | "Refresh suggestions" |
| Font | Inter Medium, 14px |
| Color | `primary` |
| Tap Area | Full width, 48px height |

#### Refresh Behavior

| Action | Result |
|--------|--------|
| Tap refresh | Show loading indicator, fetch new sections |
| Pull-to-refresh | Same as tap refresh |
| Success | Replace all sections with new content |
| Error | Show snackbar with error, keep existing content |

#### Loading State

| Property | Value |
|----------|-------|
| Indicator | Circular progress, `primary` color |
| Position | Replaces refresh button during load |
| Sections | Keep showing previous sections (don't clear) |

---

## 6. Library Tab

The Library tab displays the user's watch history and tracked titles. It supports filtering by status and content type.

### 6.1 Library Screen

#### Layout Structure

| Region | Content |
|--------|---------|
| Top | Global top bar (Milo wordmark) |
| Below Top Bar | Search bar |
| Below Search | Status filter tabs |
| Below Filters | Content type toggle |
| Center | Title grid (scrollable) |
| Bottom | Bottom navigation |

#### Content Structure

```
LibraryScreen
├── SearchBar
├── StatusFilterTabs
├── ContentTypeToggle
└── TitleGrid
```

---

### 6.2 Status Filter Tabs

A horizontally scrollable row of filter chips to filter by watch status.

#### Layout

| Property | Value |
|----------|-------|
| Height | 48px |
| Scroll | Horizontal |
| Padding | 16px horizontal |
| Gap | 8px between chips |

#### Filter Options

| Status | Label | Filter Behavior |
|--------|-------|-----------------|
| All | "All" | Show all tracked titles |
| Watching | "Watching" | Currently in progress |
| Completed | "Completed" | Finished watching |
| Plan to Watch | "Plan to Watch" | Saved for later |
| On Hold | "On Hold" | Paused |
| Dropped | "Dropped" | Stopped watching |

#### Chip Style (Inactive)

| Property | Value |
|----------|-------|
| Background | `surface-container-low` |
| Text Color | `on-surface-variant` |
| Font | Inter Medium, 13px |
| Padding | 12px horizontal, 8px vertical |
| Corner Radius | 16px |

#### Chip Style (Active)

| Property | Value |
|----------|-------|
| Background | `primary` @ 20% |
| Text Color | `primary` |
| Border | `primary` @ 40%, 1px |

#### Behavior

| Action | Result |
|--------|--------|
| Tap chip | Select that filter, deselect others |
| Tap active chip | No change (always one selected) |
| Default | "All" selected on tab open |

---

### 6.3 Content Type Toggle

A segmented control to filter between anime and western content.

#### Layout

| Property | Value |
|----------|-------|
| Position | Below status tabs, 12px margin |
| Width | Centered, auto-width based on content |
| Height | 36px |

#### Options

| Option | Label |
|--------|-------|
| All | "All" |
| Anime | "Anime" |
| Western | "Western" |

#### Style

| Property | Value |
|----------|-------|
| Background | `surface-container-low` |
| Corner Radius | 18px |
| Segment Padding | 16px horizontal |

#### Segment States

| State | Background | Text Color |
|-------|------------|------------|
| Inactive | Transparent | `on-surface-variant` |
| Active | `primary` @ 20% | `primary` |

---

### 6.4 Library Title Card

Library cards show more metadata than Discover cards, including status and progress.

#### Grid Layout

| Property | Value |
|----------|-------|
| Columns | 3 |
| Gap | 12px |
| Padding | 16px horizontal |

#### Card Dimensions

| Property | Value |
|----------|-------|
| Width | Calculated (screen width - 32px padding - 24px gaps) / 3 |
| Aspect Ratio | 2:3 (poster) + 48px metadata area |
| Corner Radius | 12px (poster only) |

#### Card Structure

```
LibraryTitleCard
├── Poster
│   ├── Image
│   ├── StatusBadge (top-left)
│   └── ProgressBar (bottom, if applicable)
├── Title
└── Rating (if set)
```

#### Status Badge

| Property | Value |
|----------|-------|
| Position | Top-left, 6px inset |
| Size | Auto-width, 20px height |
| Background | Status color @ 90% |
| Text | Status abbreviation |
| Font | Inter SemiBold, 10px |
| Corner Radius | 4px |

#### Status Colors

| Status | Color | Abbreviation |
|--------|-------|--------------|
| Watching | `#4CAF50` (green) | "NOW" |
| Completed | `#2196F3` (blue) | "DONE" |
| Plan to Watch | `#9E9E9E` (grey) | "PLAN" |
| On Hold | `#FF9800` (orange) | "HOLD" |
| Dropped | `#F44336` (red) | "DROP" |

#### Progress Bar

| Property | Value |
|----------|-------|
| Visibility | Only for "Watching" status |
| Position | Bottom of poster, inside card |
| Height | 3px |
| Background | `surface` @ 50% |
| Fill | `primary` |
| Fill Width | (episodes watched / total episodes) × 100% |

#### Title Text

| Property | Value |
|----------|-------|
| Position | Below poster, 6px margin top |
| Font | Inter Medium, 12px |
| Color | `on-surface` |
| Max Lines | 2 |
| Overflow | Ellipsis |

#### Rating Display

| Property | Value |
|----------|-------|
| Position | Below title |
| Format | "★ 8.5" |
| Font | Inter Regular, 11px |
| Color | `on-surface-variant` |
| Visibility | Only if user has rated |

---

## 7. Profile Tab

The Profile tab provides access to user settings, taste memory, and provider connections.

### 7.1 Profile Screen

#### Layout Structure

| Region | Content |
|--------|---------|
| Top | Global top bar (Milo wordmark) |
| Below Top Bar | User header |
| Center | Scrollable sections |
| Bottom | Bottom navigation |

#### Content Structure

```
ProfileScreen
├── UserHeader
├── TasteMemorySection
├── ConnectedProvidersSection
└── AccountSection
```

#### User Header

| Property | Value |
|----------|-------|
| Height | 80px |
| Padding | 16px horizontal, 16px vertical |
| Background | `surface-container-low` |

| Element | Specification |
|---------|---------------|
| Avatar | 48px circle, user's Google profile image |
| Name | Inter SemiBold, 18px, white |
| Email | Inter Regular, 14px, `on-surface-variant` |
| Layout | Avatar left, name/email stacked right |

---

### 7.2 Taste Memory Section

Displays what Milo has learned about the user's preferences, organized into categories.

#### Section Header

| Property | Value |
|----------|-------|
| Text | "What I know about your taste" |
| Font | Manrope SemiBold, 18px |
| Color | `on-surface` |
| Padding | 16px horizontal, 24px top, 12px bottom |

#### Category Cards

Each preference category is displayed as a card with chips inside.

| Property | Value |
|----------|-------|
| Background | `surface-container-low` |
| Corner Radius | 16px |
| Padding | 16px |
| Margin | 8px vertical, 16px horizontal |

#### Categories

| Category | Example Content |
|----------|-----------------|
| Genres | Action, Drama, Sci-Fi, Psychological |
| Themes | Revenge, Coming-of-age, Found family, Mind-bending |
| Pacing | Slow-burn |
| Creators | Shinichiro Watanabe, Makoto Shinkai |
| Dislikes | Isekai with OP protagonists, Excessive fan service |

#### Preference Chip

| Property | Value |
|----------|-------|
| Background | `surface-container-high` |
| Text Color | `on-surface` |
| Font | Inter Regular, 13px |
| Padding | 10px horizontal, 6px vertical |
| Corner Radius | 8px |
| Gap | 8px between chips |

#### Confidence Indicator

Each preference has a confidence level, shown as chip opacity:

| Confidence | Opacity |
|------------|---------|
| High | 100% |
| Medium | 70% |
| Low | 40% |

#### Category Header

| Property | Value |
|----------|-------|
| Font | Inter SemiBold, 14px |
| Color | `on-surface-variant` |
| Margin Bottom | 8px |

---

### 7.3 Connected Providers Section

Displays status of AniList and Trakt connections.

#### Section Header

| Property | Value |
|----------|-------|
| Text | "Connected accounts" |
| Font | Manrope SemiBold, 18px |
| Color | `on-surface` |
| Padding | 16px horizontal, 24px top, 12px bottom |

#### Provider Row

Each provider is displayed as a row.

| Property | Value |
|----------|-------|
| Height | 64px |
| Padding | 16px horizontal |
| Background | `surface-container-low` (first row has top radius, last has bottom) |
| Separator | None (per "No-Line" rule, use spacing or tonal shift) |

#### Row Content

| Element | Specification |
|---------|---------------|
| Logo | 32px, provider brand logo |
| Name | Inter SemiBold, 16px, white |
| Status | Inter Regular, 13px, `on-surface-variant` |
| Action | "Connect" or "Disconnect" text button, `primary` |

#### Status Text

| State | Text |
|-------|------|
| Not connected | "Not connected" |
| Connected | "Connected as @username" |
| Syncing | "Syncing..." with spinner |
| Last sync | "Last synced 2 hours ago" |

---

### 7.4 Account Section

Account management and app information.

#### Section Header

| Property | Value |
|----------|-------|
| Text | "Account" |
| Font | Manrope SemiBold, 18px |
| Color | `on-surface` |
| Padding | 16px horizontal, 24px top, 12px bottom |

#### Menu Items

| Item | Icon | Action |
|------|------|--------|
| Settings | Gear icon | Navigate to Settings screen |
| Help & Feedback | Question mark | Open feedback form or email |
| About Milo | Info icon | Show about dialog |
| Sign Out | Exit icon | Confirm and sign out |

#### Menu Item Style

| Property | Value |
|----------|-------|
| Height | 56px |
| Padding | 16px horizontal |
| Icon Size | 24px |
| Icon Color | `on-surface-variant` |
| Text | Inter Regular, 16px, white |
| Background | `surface-container-low` |
| Tap Feedback | Ripple effect |

#### Sign Out Confirmation

| Property | Value |
|----------|-------|
| Type | Modal dialog |
| Title | "Sign out?" |
| Message | "You'll need to sign in again to use Milo." |
| Actions | "Cancel" (secondary), "Sign Out" (primary/destructive) |

#### App Version

| Property | Value |
|----------|-------|
| Position | Bottom of section, centered |
| Text | "Milo v0.1.0" |
| Font | Inter Regular, 12px |
| Color | `on-surface-variant` @ 50% |

---

## 8. Title Detail Screens

Title details are presented in a two-stage modal: an initial bottom sheet "peek" that can be expanded to a full-screen detail view.

### 8.1 Title Detail Sheet (Peek)

The peek state shows essential information and key actions.

#### Sheet Properties

| Property | Value |
|----------|-------|
| Initial Height | 35% of screen height |
| Min Height | 35% (cannot collapse further) |
| Max Height | 100% (full screen) |
| Background | `surface-container-low` |
| Corner Radius | 24px (top corners only) |
| Drag Handle | Visible, centered |

#### Drag Handle

| Property | Value |
|----------|-------|
| Width | 40px |
| Height | 4px |
| Color | `on-surface-variant` @ 30% |
| Corner Radius | 2px |
| Position | Centered, 12px from top |

#### Peek Content Structure

```
TitleDetailSheet (Peek)
├── DragHandle
├── Header
│   ├── Poster (Hero animated)
│   ├── Title
│   ├── Metadata (year, type, episodes)
│   └── Rating
├── Synopsis (truncated)
└── ActionButtons
```

#### Header Layout

| Property | Value |
|----------|-------|
| Poster Width | 100px |
| Poster Position | Left |
| Content Position | Right of poster |
| Padding | 20px horizontal, 8px below drag handle |

#### Poster (Hero)

| Property | Value |
|----------|-------|
| Width | 100px |
| Aspect Ratio | 2:3 |
| Corner Radius | 12px |
| Hero Tag | `title_poster_{id}` |

#### Title

| Property | Value |
|----------|-------|
| Font | Manrope SemiBold, 20px |
| Color | `on-surface` |
| Max Lines | 2 |

#### Metadata Row

| Property | Value |
|----------|-------|
| Format | "2023 • Anime • 24 episodes" |
| Font | Inter Regular, 13px |
| Color | `on-surface-variant` |

#### Synopsis (Truncated)

| Property | Value |
|----------|-------|
| Font | Inter Regular, 14px |
| Color | `on-surface-variant` |
| Max Lines | 3 |
| Overflow | Ellipsis with "more" link |
| Position | Below header, 16px top margin |
| Padding | 20px horizontal |

#### Action Buttons

| Property | Value |
|----------|-------|
| Layout | Horizontal row, equal spacing |
| Position | Bottom of sheet, 20px padding |
| Button Style | Vertical icon + label |

#### Actions

| Action | Icon | Label |
|--------|------|-------|
| Ask Milo | Chat bubble | "Ask Milo" |
| Watch Status | Bookmark | "Add to List" or current status |
| Share | Share icon | "Share" |

#### Action Button Style

| Property | Value |
|----------|-------|
| Icon Size | 24px |
| Icon Color | `primary` |
| Label Font | Inter Medium, 12px |
| Label Color | `on-surface-variant` |
| Tap Area | 64px × 64px |

---

### 8.2 Title Full Detail (Expanded)

When the sheet is dragged to full height, additional content becomes visible.

#### Transition

| Property | Value |
|----------|-------|
| Trigger | Drag sheet past 70% height |
| Animation | Continue drag or snap to full |
| Corner Radius | Animate from 24px to 0px |

#### Full Detail Content

```
TitleDetailSheet (Expanded)
├── Header (same as peek, but larger poster)
├── GenreChips
├── SynopsisFull
├── GraphContext
├── CastCrew
├── RelatedTitles
└── ActionBar (sticky bottom)
```

#### Expanded Poster

| Property | Value |
|----------|-------|
| Width | 140px (larger than peek) |
| Transition | Smooth scale during expansion |

#### Genre Chips

| Property | Value |
|----------|-------|
| Layout | Horizontal wrap |
| Chip Style | `surface-container-high` background |
| Font | Inter Regular, 12px |
| Padding | 8px horizontal, 4px vertical |
| Gap | 6px |

#### Full Synopsis

| Property | Value |
|----------|-------|
| Max Lines | None (full text) |
| Font | Inter Regular, 14px |
| Line Height | 1.6 |
| Padding | 20px horizontal, 16px vertical |

#### Graph Context

A section showing relationship context from the knowledge graph.

| Property | Value |
|----------|-------|
| Header | "Why you might like this" |
| Header Font | Inter SemiBold, 14px |
| Content | Graph snippet text |
| Background | `surface-container-low` @ 50% |
| Corner Radius | 12px |
| Padding | 16px |

#### Cast & Crew

| Property | Value |
|----------|-------|
| Header | "Cast & Crew" |
| Layout | Horizontal scroll |
| Item Width | 80px |
| Item Content | Avatar/photo + name + role |

#### Related Titles

| Property | Value |
|----------|-------|
| Header | "Similar titles" |
| Layout | Horizontal scroll |
| Card Style | Same as Discover title cards |
| Tap Behavior | Replace current sheet with new title |

#### Sticky Action Bar

| Property | Value |
|----------|-------|
| Position | Fixed to bottom of expanded sheet |
| Height | 72px |
| Background | `surface-container-low` with blur |
| Content | Primary action button |

#### Primary Action Button

| Property | Value |
|----------|-------|
| Text | "Ask Milo about this" |
| Style | Primary button (full `primary` background) |
| Width | Full width minus 32px padding |
| Height | 48px |
| Corner Radius | 24px |

---

## 9. Search

Search allows users to find titles in Discover (all titles) or Library (their tracked titles).

### 9.1 Search Bar

#### Placement

| Screen | Position |
|--------|----------|
| Discover | Below top bar, sticky |
| Library | Below top bar, sticky |

#### Specifications

| Property | Value |
|----------|-------|
| Height | 48px |
| Margin | 16px horizontal, 8px vertical |
| Background | `surface-container-high` |
| Corner Radius | 24px |
| Padding | 16px horizontal |

#### Content

| Element | Specification |
|---------|---------------|
| Search Icon | 20px, `on-surface-variant` @ 50%, left |
| Placeholder | "Search titles..." |
| Placeholder Color | `on-surface-variant` @ 40% |
| Text | Inter Regular, 15px, white |
| Clear Button | X icon, appears when text present, right |

#### Focus State

| Property | Value |
|----------|-------|
| Border | `primary` @ 60%, 1.5px |
| Background | `surface-container-highest` |
| Keyboard | Text input, search action |

---

### 9.2 Search Results

Search results appear inline, replacing the normal screen content.

#### Layout

| Property | Value |
|----------|-------|
| Position | Below search bar, full remaining height |
| Background | Same as parent screen |

#### Results List

| Property | Value |
|----------|-------|
| Layout | Vertical list |
| Item Height | 72px |
| Divider | None (use vertical spacing) |
| Gap | 4px between items |

#### Result Item

```
SearchResultItem
├── Poster (48px width)
├── Title
├── Metadata (year, type)
└── TapTarget (full row)
```

#### Result Item Style

| Element | Specification |
|---------|---------------|
| Poster | 48px × 72px, 8px corner radius |
| Title | Inter SemiBold, 15px, white |
| Metadata | Inter Regular, 13px, `on-surface-variant` |
| Padding | 16px horizontal, 8px vertical |

#### Empty Results

| Property | Value |
|----------|-------|
| Icon | Search icon, 48px, `on-surface-variant` @ 30% |
| Message | "No results for '[query]'" |
| Suggestion | "Try a different search or ask Milo" |
| Font | Inter Regular, 14px, `on-surface-variant` |

#### Scoping

| Screen | Search Scope |
|--------|--------------|
| Discover | All titles in catalog |
| Library | User's tracked titles only |

---

## 10. Supporting Screens

### 10.1 Settings Screen

The settings screen is accessed from Profile and contains app preferences.

#### Navigation

| Property | Value |
|----------|-------|
| Entry | Profile → Settings row |
| Transition | Push (slide from right) |
| Back | Top-left back arrow or system back |

#### Header

| Property | Value |
|----------|-------|
| Title | "Settings" |
| Font | Manrope SemiBold, 20px |
| Back Icon | Left arrow, 24px |

#### Sections

**About Section**

| Item | Content |
|------|---------|
| Version | "0.1.0 (MVP)" |
| Build | Build number |

**Legal Section**

| Item | Action |
|------|--------|
| Terms of Service | Open web link |
| Privacy Policy | Open web link |
| Open Source Licenses | Open licenses screen |

**Danger Zone Section**

| Item | Action |
|------|--------|
| Delete Account | Confirm dialog → delete account flow |

#### Delete Account Flow

| Step | Content |
|------|---------|
| Tap | Show confirmation dialog |
| Dialog Title | "Delete your account?" |
| Dialog Message | "This will permanently delete all your data including watch history, preferences, and conversations. This cannot be undone." |
| Cancel | Dismiss dialog |
| Confirm | Require re-authentication, then delete |

---

### 10.2 Provider OAuth WebView

OAuth flows for AniList and Trakt open in an in-app WebView.

#### WebView Properties

| Property | Value |
|----------|-------|
| Presentation | Full screen modal |
| Background | `surface` |
| Navigation Bar | Visible with close button |

#### Navigation Bar

| Element | Specification |
|---------|---------------|
| Title | "Connect [Provider]" |
| Close Button | X icon, top-right |
| Loading Indicator | Linear progress bar below nav |

#### Flow

| Step | Screen |
|------|--------|
| 1 | Show WebView with provider auth URL |
| 2 | User logs in / authorizes |
| 3 | Redirect captured by app |
| 4 | WebView closes |
| 5 | Return to previous screen with success/failure |

#### Success Handling

| Action | Result |
|--------|--------|
| Auth success | Close WebView, show success toast, begin sync |
| Auth cancelled | Close WebView, no toast |
| Auth error | Close WebView, show error toast |

---

## 11. Empty States

Per the product spec, Milo speaks first—empty states should feel like Milo talking, not generic placeholders.

### Empty State Structure

```
EmptyState
├── Icon (optional)
├── MiloMessage
└── ActionButton (optional)
```

### Empty State Style

| Property | Value |
|----------|-------|
| Icon Size | 48px |
| Icon Color | `on-surface-variant` @ 30% |
| Message Font | Inter Regular, 16px |
| Message Color | `on-surface-variant` |
| Message Max Width | 280px |
| Alignment | Center |
| Position | Centered in available space |

### Screen-Specific Empty States

#### Chat

Chat is never empty. Milo always has an opening message.

#### Discover (No Recommendations Yet)

| Element | Content |
|---------|---------|
| Icon | Compass/explore icon |
| Message | "I'm still learning your taste. Let's chat first, and I'll start curating recommendations just for you." |
| Action | "Start a conversation" → Switch to Chat tab |

#### Library (No Tracked Titles)

| Element | Content |
|---------|---------|
| Icon | Book/collection icon |
| Message | "Your library is empty. Tell me what you've been watching, or search to find something to track." |
| Action | "Search titles" → Focus search bar |

#### Library (Filtered to Empty)

| Element | Content |
|---------|---------|
| Icon | Filter icon |
| Message | "Nothing matches this filter. Try 'All' to see everything you've tracked." |
| Action | "Clear filter" → Reset to "All" |

#### Search (No Results)

| Element | Content |
|---------|---------|
| Icon | Search icon |
| Message | "No results for '[query]'. Try something else, or ask me—I might know it by another name." |
| Action | "Ask Milo" → Open chat with "What is [query]?" |

#### Taste Memory (New User)

| Element | Content |
|---------|---------|
| Icon | Brain/lightbulb icon |
| Message | "I haven't learned much about your taste yet. The more we talk, the better I'll understand you." |
| Action | "Let's chat" → Switch to Chat tab |

#### Provider Sync (No History Found)

| Element | Content |
|---------|---------|
| Icon | Sync icon |
| Message | "I connected to [Provider], but didn't find any watch history. That's okay—we can build your library together." |
| Action | None (dismiss only) |

---

## 12. Loading States

Loading states should maintain layout stability and communicate progress.

### Skeleton Loading

Skeletons match the exact dimensions of the content they replace.

#### Skeleton Style

| Property | Value |
|----------|-------|
| Background | `surface-container-low` |
| Animation | Shimmer (subtle light sweep, 1.5s duration) |
| Corner Radius | Match target element |

### Screen-Specific Loading

#### Discover Sections

| Element | Skeleton |
|---------|----------|
| Section header | 120px × 20px rectangle |
| Title cards | 128px × 192px rectangles, 6 per row |
| Rows | 3 skeleton sections |

#### Library Grid

| Element | Skeleton |
|---------|----------|
| Filter tabs | 60px × 32px pills, 4 count |
| Title cards | Grid of card-sized rectangles |

#### Title Detail Sheet

| Element | Skeleton |
|---------|----------|
| Poster | 100px × 150px rectangle |
| Title | 180px × 24px rectangle |
| Metadata | 120px × 16px rectangle |
| Synopsis | 3 lines of varying widths |

#### Chat (Loading History)

| Element | Skeleton |
|---------|----------|
| Messages | Alternating left/right bubble shapes |
| Bubble sizes | Varied widths (40%-80%) |

### Streaming Loading

#### Chat (Waiting for Response)

| State | Display |
|-------|---------|
| Sending | User bubble appears immediately |
| Waiting | Typing indicator in assistant bubble position |
| Streaming | Text appears progressively with cursor |

#### Typing Indicator

| Property | Value |
|----------|-------|
| Style | Three dots animation |
| Dot Size | 6px |
| Dot Color | `on-surface-variant` |
| Animation | Sequential bounce (0.4s per dot) |
| Position | Left-aligned, assistant bubble area |

### Provider Sync Loading

| State | Display |
|-------|---------|
| Initial | "Connecting to [Provider]..." with spinner |
| Fetching | "Importing your watch history..." |
| Processing | "Found X titles, processing..." with progress |
| Complete | "Done! I've added X titles to your library." |

---

## 13. Navigation Flows

This section documents the key navigation paths through the app.

### App Launch Flow

```
App Launch
    │
    ├── Check Auth State
    │       │
    │       ├── (Not Authenticated)
    │       │       │
    │       │       └── Auth Screen
    │       │               │
    │       │               └── (Auth Success)
    │       │                       │
    │       │                       └── Check Onboarding State
    │       │                               │
    │       │                               ├── (Not Onboarded)
    │       │                               │       │
    │       │                               │       └── Taste Quiz → Provider Connect → Chat Tab
    │       │                               │
    │       │                               └── (Onboarded)
    │       │                                       │
    │       │                                       └── Chat Tab
    │       │
    │       └── (Authenticated)
    │               │
    │               └── Chat Tab
```

### Title Discovery Flow

```
Discover Tab
    │
    └── Tap Title Card
            │
            └── Title Detail Sheet (Peek)
                    │
                    ├── Tap "Ask Milo"
                    │       │
                    │       └── Chat Tab (with context: "Tell me about [Title]")
                    │
                    ├── Drag to Expand
                    │       │
                    │       └── Title Detail (Full)
                    │               │
                    │               ├── Tap Related Title
                    │               │       │
                    │               │       └── Replace with new Title Detail
                    │               │
                    │               └── Tap "Ask Milo about this"
                    │                       │
                    │                       └── Chat Tab (with context)
                    │
                    └── Swipe Down / Tap Outside
                            │
                            └── Dismiss Sheet
```

### Chat Interaction Flow

```
Chat Tab
    │
    ├── Type and Send Message
    │       │
    │       └── User Bubble Appears
    │               │
    │               └── Milo Streams Response
    │                       │
    │                       ├── (Contains Recommendation Card)
    │                       │       │
    │                       │       └── Tap Card → Title Detail Sheet
    │                       │
    │                       └── (Contains Graph Snippet)
    │                               │
    │                               └── Tap Entity → Title Detail Sheet
    │
    └── (External Entry: "Ask Milo" from Title Detail)
            │
            └── Prepopulated Context in Input
                    │
                    └── Auto-send or User Edits and Sends
```

### Provider Connection Flow

```
Profile Tab
    │
    └── Connected Providers Section
            │
            └── Tap "Connect" on Provider
                    │
                    └── OAuth WebView Opens
                            │
                            ├── (User Authorizes)
                            │       │
                            │       └── WebView Closes
                            │               │
                            │               └── "Connected" Status Shown
                            │                       │
                            │                       └── Background Sync Begins
                            │                               │
                            │                               └── Sync Complete Toast
                            │
                            └── (User Cancels / Error)
                                    │
                                    └── WebView Closes
                                            │
                                            └── Error Toast (if error)
```

### Library Management Flow

```
Library Tab
    │
    ├── Filter by Status
    │       │
    │       └── Grid Updates to Show Filtered Titles
    │
    ├── Filter by Content Type
    │       │
    │       └── Grid Updates
    │
    ├── Tap Title Card
    │       │
    │       └── Title Detail Sheet
    │               │
    │               └── Update Status
    │                       │
    │                       └── Sheet Closes, Grid Reflects Change
    │
    └── Search
            │
            └── Results Appear
                    │
                    └── Tap Result → Title Detail Sheet
```

---

## Cross-References

This document references and should be read alongside:

- **[DESIGN.md](../DESIGN.md)** — Color tokens, typography, component styles
- **[MOBILE.md](./MOBILE.md)** — Flutter architecture, state management, data layer
- **[MILO.md](../MILO.md)** — Product specification, user flows, design principles
- **[ARCHITECTURE.md](./ARCHITECTURE.md)** — System architecture, API contracts

---

*This document covers screen layouts, components, and interactions. Flutter implementation details are in MOBILE.md. Design system tokens are in DESIGN.md.*
