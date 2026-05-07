# Design System Specification: Cinematic Noir

## 1. Overview & Creative North Star: "The Digital Auteur"
This design system is engineered to disappear, placing the focus entirely on the art of cinema and animation. The Creative North Star is **"The Digital Auteur"**—an experience that feels less like a mobile app and more like a curated, high-end gallery or a private screening room.

We break the "template" look by eschewing rigid, boxy grids in favor of **Intentional Asymmetry** and **Cinematic Scale**. Large-format imagery is treated as a structural element, while typography is used with editorial precision. By layering light and shadow through tonal shifts rather than lines, we create a sense of infinite depth, mimicking the experience of a dark theater where only the screen (the content) glows.

---

## 2. Colors & Surface Philosophy
The palette is rooted in deep obsidian tones, punctuated by a high-voltage electric blue that cuts through the darkness like a projector beam.

### The Palette (Material Design Tokens)
* **Background / Surface:** `#0e0e0e` (The Void)
* **Primary:** `#84adff` / **Primary Dim:** `#0070ea` (Electric Blue)
* **Surface Container (Low to High):** `#131313` to `#262626`
* **On-Surface:** `#ffffff` (Pure White for maximum contrast)
* **On-Surface Variant:** `#adaaaa` (Muted Silver for metadata)

### The "No-Line" Rule
Traditional 1px borders are strictly prohibited for sectioning. Boundaries must be defined solely through background color shifts. To separate a featured collection from a secondary list, place a `surface-container-low` section against the `surface` background. The transition should be felt, not seen as a stroke.

### Surface Hierarchy & Nesting
Treat the UI as a series of physical layers—like stacked sheets of smoked glass.
* **Base Layer:** `surface` (The deep background).
* **Navigation/Content Blocks:** `surface-container-low` (Subtle lift).
* **Interactive Cards:** `surface-container-high` (Prominence).
* **Modals/Popovers:** `surface-container-highest` (Floating elements).

### The "Glass & Gradient" Rule
To elevate the aesthetic above "standard dark mode," use glass selectively. **Persistent bottom chrome must be docked and stable**, while modal/cinematic overlays may use softer glass and depth.
* **Persistent chrome token:** `surface-container-low` with a strong solid backing, subtle backdrop blur, and a top ghost border.
* **Overlay token:** `surface-container-low` at 60% opacity with a `20px` backdrop-blur for action sheets and transient cinematic layers.
* **Signature Texture:** Use a subtle linear gradient from `primary` to `primary_container` on main CTAs to give them a "lit from within" glow.

---

## 3. Typography: The Editorial Voice
We utilize a dual-font strategy to balance cinematic scale with functional legibility.

* **Display & Headlines (Manrope):** Chosen for its geometric precision.
* **The Tracking Rule:** All `display-lg` through `headline-sm` titles must utilize a generous letter-spacing (+5% to +10%) to evoke premium fashion and film title sequences.
* **Body & Labels (Inter):** A workhorse for high legibility at small scales.
* **The Contrast Rule:** Use `on-surface` for primary text and `on-surface-variant` for secondary metadata (year, genre, duration) to create a clear informational hierarchy.

| Level | Token | Font | Size | Tracking |
| :--- | :--- | :--- | :--- | :--- |
| **Display** | `display-lg` | Manrope | 3.5rem | +0.1em |
| **Headline** | `headline-md` | Manrope | 1.75rem | +0.05em |
| **Title** | `title-lg` | Inter | 1.375rem | 0 |
| **Body** | `body-md` | Inter | 0.875rem | 0 |
| **Label** | `label-sm` | Inter | 0.6875rem | +0.02em |

---

## 4. Elevation & Depth
Depth is achieved through **Tonal Layering** and **Atmospheric Shadows**.

### The Layering Principle
Do not use shadows for static elements. Place a `surface-container-lowest` card on a `surface-container-low` section. This "negative lift" creates a sophisticated, recessed look.

### Ambient Shadows
When a component must float (e.g., a "Watch Now" FAB), use an **Ambient Shadow**:
* **Blur:** 24px - 40px
* **Opacity:** 15% of the `surface-tint` color.
* **Result:** A blue-tinted halo that mimics the glow of a screen in a dark room.

### The "Ghost Border" Fallback
If contrast is required for accessibility, use a **Ghost Border**:
* **Token:** `outline-variant` at 15% opacity.
* **Rule:** Never use 100% opaque borders.

---

## 5. Components

### Buttons (The "Glow" Components)
* **Primary:** Solid `primary` background. No border. White text. Add a subtle outer glow (0px 0px 12px) using the `primary_dim` color at 30% opacity on hover.
* **Secondary:** Ghost style. `outline-variant` at 20% opacity border with `on-surface` text.
* **Tertiary:** Text-only, `title-sm` with +10% tracking, all-caps.

### Cards & Imagery
* **Forbid Dividers:** Use vertical white space (32px or 48px) to separate content sections.
* **Image Treatment:** All movie posters and thumbnails must have a `0.25rem` (DEFAULT) corner radius. Use a `surface-container-highest` placeholder with a centered icon for loading states.
* **Scrims:** When placing text over imagery, use a 60% black-to-transparent linear gradient starting from the bottom, extending only to 40% of the image height.

### Input Fields
* **Style:** Minimalist. No background. Only a `0.5px` `outline-variant` bottom border.
* **Focus State:** The bottom border transitions to `primary` (Electric Blue) with a `4px` soft glow underneath.

### Cinematic Navigation Bar
* **Design:** A full-width docked bar anchored to the bottom edge. It must not float above content as a capsule or island.
* **Material:** Solid `surface-container-low` backing with subtle blur and a top ghost border for separation.
* **Active State:** The active icon is `primary`, while inactive icons are `on-surface-variant` at 50% opacity. No text labels (use tooltips for accessibility).

---

## 6. Do's and Don'ts

### Do
* **DO** use extreme scale for hero images. Allow them to bleed off the edges of the grid.
* **DO** use "Negative Space" as a luxury. Breathing room is what makes the design feel expensive.
* **DO** use the `primary` blue sparingly. It is a laser, not a paint bucket.

### Don't
* **DON'T** use pure black (#000) for anything other than the `surface-container-lowest` or status bar. Near-blacks (#0E0E0E) provide better depth for layering.
* **DON'T** use standard Material Design "Drop Shadows." They look muddy on dark backgrounds.
* **DON'T** use 1px solid dividers to separate list items. Use 16px of vertical padding instead.
