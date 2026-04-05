# 00-Layout: Global App Chrome Implementation

**Version:** 0.1 (MVP)  
**Status:** Implementation Guide  
**Last Updated:** April 2026

---

## Overview

This directory contains implementation specifications for the persistent UI chrome that appears across all main screens in Milo:

1. **Top Bar** (`milo_top_bar.dart`) — Minimal wordmark header with connection status
2. **Bottom Navigation Bar** (`milo_bottom_nav.dart`) — Glassmorphic 4-tab navigation
3. **Main Shell** (`main_shell.dart`) — App scaffold integrating both with go_router

These components follow the Cinematic Noir design system and work together to create the consistent app frame.

---

## Files in This Directory

| File | Purpose |
|------|---------|
| `README.md` | This overview document |
| `TOP_BAR.md` | Milo top bar implementation details |
| `BOTTOM_NAV.md` | Glassmorphic bottom navigation implementation |
| `MAIN_SHELL.md` | Main shell scaffold and routing integration |

---

## Design References

- **SCREENS.md** Section 1: Global Layout specifications
- **DESIGN.md**: Cinematic Noir design system rules
- **MOBILE.md** Section 12: Navigation and routing patterns

---

## Implementation Location

All widgets will be implemented in:

```
lib/
├── app/
│   └── shell/
│       ├── main_shell.dart           # Main scaffold with routing
│       ├── milo_top_bar.dart         # Top bar widget
│       ├── milo_bottom_nav.dart      # Bottom navigation widget
│       └── connection_indicator.dart # Status dot with animation
```

---

## Dependencies

| Package | Purpose |
|---------|---------|
| `flutter_riverpod` | State management for connection status |
| `go_router` | Navigation with StatefulShellRoute |
| `google_fonts` | Manrope font for wordmark |

---

## Quick Reference: Design Tokens

### Colors (from `MiloColors`)

| Token | Hex | Usage |
|-------|-----|-------|
| `surface` | `#0E0E0E` | Top bar background |
| `surfaceContainerLow` | `#131313` | Bottom nav base (at 70% opacity) |
| `primary` | `#84ADFF` | Active tab, indicators |
| `onSurface` | `#FFFFFF` | Wordmark, active labels |
| `onSurfaceVariant` | `#ADAAAA` | Inactive labels, status dot |
| `outlineVariant` | `#2A2A2A` | Border accents (at 12% opacity) |

### Typography

| Element | Font | Weight | Size |
|---------|------|--------|------|
| Wordmark | Manrope | Bold (700) | 22px |
| Nav labels | Inter | Medium (500) | 12px |

### Dimensions

| Element | Value |
|---------|-------|
| Top bar height | 56px (excl. safe area) |
| Bottom nav height | 72px (excl. safe area) |
| Status dot size | 7px |
| Active indicator radius | 20px |
| Backdrop blur | 18px |
