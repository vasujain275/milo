# Milo Project Report

_Working draft intended to be pasted into Google Docs later, with generated/inserted images._

**Image prompt convention:** Every future image placeholder should be written as a prompt for a white-background, professional, 2D vector diagram/illustration with colorful meaningful logos/icons and clear labels.

## Table of Contents
1. Project Overview
2. Problem Framing & Scope
3. Solution Design & Architecture
4. UI/UX Design
5. Feature Implementation Breakdown
6. Custom Logic / Intelligence Layer
7. Backend & Integration
8. Data Visualization & Insights
9. Testing & Validation
10. Performance & Optimization
11. Output (Screenshots + Flow)
12. AI Usage Disclosure
13. GitHub & Code Quality
14. Conclusion & Future Scope

## 1. Project Overview

Milo is an Android-first Flutter application designed as a taste-aware recommendation companion for anime and western media discovery. The project focuses on helping users move from broad browsing to more intentional viewing choices by combining onboarding, personalized discovery, title-level actions, and lightweight conversational guidance in a single mobile experience.

At its core, Milo is built around a graded flow that starts with onboarding, continues into the Discover surface, and then leads users into specific title actions such as opening details, reviewing recommendations, and taking follow-up actions on a title. The currently implemented product surfaces include onboarding, Discover, Library, Profile, title details and actions, provider linking, and chat. Chat is a real feature in the current application and supports the broader discovery experience rather than serving as a placeholder concept.

The app is implemented with a Flutter frontend and a custom Go backend. It integrates with Google Sign-In, AniList, Trakt, and TMDb to support authentication, catalog data, and cross-provider media discovery. This structure keeps the experience focused on practical recommendation workflows while remaining extensible for future personalization and content-management features.

Milo also supports limited offline use: users can still browse cached content when network access is unavailable. In this sense, the project aims to provide a polished, dependable companion for media discovery rather than a fully offline media library.

<!-- IMAGE PROMPT TODO: White background, professional 2D vector illustration of the Milo app overview showing Android phone, onboarding, Discover, Library, Profile, and chat screens connected by arrows; colorful meaningful logos/icons for Flutter, Google Sign-In, AniList, Trakt, and TMDb; clear labels and a clean academic layout. -->
<!-- IMAGE PROMPT TODO: White background, professional 2D vector diagram of the Milo recommendation flow from onboarding to discovery to title actions, with colorful meaningful icons for anime and western media, cache/offline browsing, and provider linking; clear labels, minimal shadows, polished 2D vector style. -->


## 2. Problem Framing & Scope

### Problem Framing
Modern media discovery is often fragmented across multiple platforms, recommendation systems, and tracking services. For users who watch anime and western media through different apps and providers, their viewing identity becomes split across tools such as AniList and Trakt, along with separate streaming histories and watchlists. As a result, it becomes difficult to maintain a coherent sense of what has already been seen, what is currently of interest, and what should be watched next.

Milo addresses this problem as a hybrid solution: it unifies fragmented cross-platform watch identity with guided next-watch support. Rather than treating discovery as a passive browsing task, the application uses onboarding signals, linked provider history, and a structured discovery surface to help users move from general preference capture to specific title-level actions. This approach is intended to reduce decision friction while still leaving final choice and control with the user.

The intended user group is broad and general. Milo is designed for media viewers who want a more organized, taste-aware way to navigate recommendations, especially when their viewing habits are spread across multiple services and content types. The project therefore focuses on usability for everyday users rather than a narrow expert or niche audience.

### Scope
The implemented scope concentrates on the parts of the experience that directly support discovery and decision-making. This includes onboarding and intent capture, provider connection and watch-history linking, the Discover surface, title detail and action views, Library, Profile, and chat as a real feature rather than a concept placeholder. The application also includes limited offline snapshot support and is delivered as an Android-first product.

The scope is intentionally bounded to keep the system practical for a course project and to preserve a clear relationship between the user problem and the implemented features. Accordingly, full durable offline persistence is not treated as a deliverable goal, iOS delivery is out of scope, and social or community-oriented features are not part of the current build. Likewise, infinite-feed behavior and exaggerated AI or autonomous-agent claims are avoided in favor of a more realistic, utility-focused recommendation companion.

<!-- IMAGE PROMPT TODO: White background, professional 2D vector diagram showing fragmented watch identity across AniList, Trakt, and streaming services merging into a single Milo profile; colorful meaningful logos/icons, clear labels, clean academic layout. -->
<!-- IMAGE PROMPT TODO: White background, professional 2D vector illustration of Milo scope boundaries with in-scope modules (onboarding, provider linking, Discover, title actions, Library, Profile, chat, limited offline snapshot, Android) and out-of-scope items crossed out; colorful meaningful icons, clear labels, polished style. -->

## 3. Solution Design & Architecture

Milo is built as a two-runtime system: a Flutter mobile client and a custom Go API. The Flutter side owns the user experience, navigation, local presentation state, and cached fallback behavior. The Go service owns canonical media data, provider coordination, and the backend integration surface that ties authentication and provider-linked content together. This split keeps the mobile app responsive and modular while allowing the backend to remain the authoritative layer for data shaping and provider-aware orchestration.

The backend is designed around explicit service ownership rather than a managed mobile-backend abstraction. Milo uses a custom application server with PostgreSQL and Redis so that data modeling, provider coordination, and runtime behavior remain under direct application control. PostgreSQL acts as the durable source of truth for user and media state, while Redis supports caching and short-lived infrastructure needs where faster reads or transient session data are useful.

### Architecture at a Glance
The app shell is organized around four primary destinations: Discover, Chat, Library, and Profile. These are reached through routed navigation and are gated by authentication, onboarding completion, and provider connection state. The gating model is part of the architecture rather than a UI shortcut: it ensures that a user only reaches the main shell once the app has enough identity and preference context to produce a useful experience.

Discover is the main recommendation surface, but it is not isolated from the rest of the product. The shell design allows the user to move between browsing, conversation, saved content, and account settings without losing context. Chat is a visible, first-class part of that shell. It is a major implemented subsystem, while the more advanced runtime behavior around conversation quality, tool use, and recommendation interplay can continue to evolve over time.

<!-- IMAGE PROMPT TODO: White background, professional 2D vector system architecture diagram showing Flutter mobile client, Go API, PostgreSQL, Redis, Google Sign-In, AniList, Trakt, and TMDb connected with labeled arrows; colorful meaningful logos/icons, clear labels, and a clean 2D technical style. -->
_This figure should communicate the full end-to-end system split between the mobile runtime, the backend runtime, and external provider dependencies._

### Frontend Layer
The Flutter client follows a feature-first modular structure, which keeps related screens, controllers, repositories, and widgets together instead of forcing all code into a single presentation layer. State is managed with Riverpod, routing is handled with go_router, and network access is centralized through Dio. That combination gives the app a consistent pattern for loading data, reacting to async state, and keeping navigation logic separate from UI composition.

Within each feature, Riverpod controllers coordinate repository calls and convert raw API responses into UI-ready state. Repositories isolate network and persistence concerns from widgets, so the screens can stay focused on rendering and interaction. Custom theming ties the experience together across Discover, Chat, Library, and Profile, which is important because the app is built as a coherent product rather than a set of unrelated screens.

The frontend also carries the limited offline fallback behavior. When network access is unavailable, the client can surface cached content instead of hard-failing the experience. This is not presented as full offline-first architecture; it is a deliberate degradation pattern that preserves basic browsing continuity without pretending that all product flows are locally available.

<!-- IMAGE PROMPT TODO: White background, professional 2D vector module diagram of the Flutter frontend showing feature-first folders, Riverpod controllers, repositories, go_router, Dio, theming, and the Discover/Chat/Library/Profile screens; colorful meaningful icons, clear labels, polished 2D layout. -->
_This figure should explain how the client is decomposed into reusable modules and how state, routing, and data access are separated._

### Backend Layer
The Go backend provides the canonical application surface. It is responsible for user-facing API endpoints, provider-linked aggregation, and the service layer that transforms provider data into a consistent format for the client. PostgreSQL stores durable records such as user state, linked-provider metadata, and persisted application data, while Redis supports cacheable reads and other transient backend concerns.

Provider integrations are a major backend responsibility. Google Sign-In supports authentication, while AniList, Trakt, and TMDb contribute the media-ecosystem data that makes Milo useful across anime and western catalogs. Rather than exposing each provider directly to the mobile client, the backend acts as the orchestration layer that normalizes provider-specific behavior into a single application model.

This backend is already a substantive implemented subsystem, including the pathways needed for discovery, linking, and content retrieval. At the same time, the architecture leaves room for advanced runtime behavior to continue maturing, especially around conversational orchestration and any future provider-aware decision logic that may be layered on top of the current service structure.

<!-- IMAGE PROMPT TODO: White background, professional 2D vector backend and integration diagram with Go API at the center, PostgreSQL and Redis on one side, and Google Sign-In, AniList, Trakt, and TMDb on the other; colorful meaningful logos/icons, clear labels, clean technical style. -->
_This figure should show the backend as the canonical integration hub and clarify which systems provide identity, catalog data, and cache support._

### Key Data Flows
The primary bootstrap flow starts with authentication and then checks onboarding and provider connection state. If the user is not ready for the shell, the client routes them through the required setup screens before exposing the main app. Once the gating conditions are satisfied, the Discover surface can request a feed from the backend and render it through the client state layer.

Discover actions are built around fast, title-level interactions. A user can open a title, inspect more details, and continue into a follow-up path without losing the feed context. That flow is important because the product is designed to reduce decision friction, not merely present a list of cards. Library and Profile reuse the same authenticated app context but focus on persistence, saved items, account state, and provider-linked metadata rather than the transient recommendation feed.

Chat follows the same architectural principles as the rest of the app: client-side state orchestration, API-backed responses, and consistent routing inside the shell. It is treated as part of the discovery ecosystem, not as a detached chatbot experiment. The implementation is intentionally grounded in the app’s recommendation workflow, while leaving space for future runtime refinements in how chat responds to user context and backend data.

Offline fallback is handled as a read-path degradation flow. If the live request path is unavailable, the client can present cached content to preserve continuity. That approach protects the user from total failure while still keeping the system honest about which parts are live, synced, or fully durable.

<!-- IMAGE PROMPT TODO: White background, professional 2D vector flow diagram showing auth/bootstrap, onboarding gating, provider linking, Discover feed/actions, Library/Profile access, Chat, and offline cached fallback; colorful meaningful icons, clear labels, and an organized 2D report style. -->
_This figure should explain the main user journey and show where gating, live data, and cached fallback appear in the experience._

### Responsibility Split
The frontend is responsible for interaction design, navigation, local state, and lightweight cache presentation. The backend is responsible for truth management, provider normalization, and data shaping. That division keeps the product maintainable because each layer has a clear ownership boundary, and neither side needs to mirror the entire other side’s logic.

This split also supports testability. Client modules can be exercised through their controller and repository boundaries, while backend behavior can be validated through service and endpoint tests. The result is a system that is easier to reason about than a monolithic app because the major responsibilities are explicit.

### Strengths
The first major strength is separation of concerns. Flutter, Riverpod, go_router, Dio, and feature-first organization give the client a clear structure, while Go, PostgreSQL, and Redis give the backend a distinct and maintainable service boundary.

The second strength is the product story itself: Milo is not a generic media browser. Its architecture is shaped around provider-linked discovery, which makes the linked ecosystem part of the value proposition instead of a hidden implementation detail.

The third strength is graceful degradation. Cached content allows the app to remain usable when connectivity is poor, which is especially important for a mobile discovery companion.

The fourth strength is that the system is realistically scoped. It delivers a real chat surface, real onboarding and gating, and real provider-backed discovery without overstating the app as a fully autonomous assistant.

### Limitations
The architecture is intentionally not described as full offline-first. Cached fallback improves resilience, but it does not replace live backend access or guarantee complete local persistence.

The backend is also not presented as finished in every advanced runtime dimension. Chat is implemented and important, but the most sophisticated behavior around conversational reasoning, dynamic orchestration, and future recommendation logic should be understood as an area that can continue to evolve.

Finally, because the system depends on third-party provider integrations, some behavior is shaped by external APIs and their constraints. That is a practical tradeoff of the design: Milo gains breadth and relevance by linking to real media ecosystems, but it must also respect the limits of those upstream services.

<!-- IMAGE PROMPT TODO: White background, professional 2D vector comparison diagram of responsibility split between Flutter client tasks and Go backend tasks, with PostgreSQL and Redis in the backend column and Riverpod/go_router/Dio in the client column; colorful meaningful icons, clear labels, polished technical layout. -->
_This figure should summarize ownership boundaries so the report can explain which logic lives on-device and which logic lives on the server._

## 4. UI/UX Design

### Design Philosophy
Milo’s UI/UX approach combines premium visual polish with guided usability. The experience is intentionally dark-first and cinematic, using a noir-inspired tone that suits entertainment discovery while still keeping the interface readable and task-oriented. Rather than relying on dense menus, the app guides users through a clear progression: onboarding, Discover, title details, and follow-up actions.

This balance is important because the product is meant to feel refined without becoming difficult to use. The visual layer creates atmosphere, but the interaction layer keeps the app approachable for first-time users and efficient for repeat visits. The overall goal is to reduce decision friction while preserving a sense of quality and identity across the app.

<!-- IMAGE PROMPT TODO: White background, professional 2D vector design system board for Milo showing the dark-first theme, typography hierarchy, rounded cards, glassmorphism overlays, and minimal chrome; colorful meaningful logos/icons and clear labels. -->
_This figure should communicate the overall visual language and the premium-but-guided tone of the interface._

### Visual Language
The interface uses typography-led hierarchy, rounded cards, blur or glassmorphism-style overlays, and minimal chrome to keep attention on content. The design language is strongest on the Discover surface, title detail views, and chat, where cards and layered surfaces create a structured but modern presentation. Motion is used sparingly, mainly to reinforce identity through title animation and state changes rather than to decorate every screen.

The color strategy and surface treatment are designed to work well in a dark-first environment. This helps images, badges, and key actions stand out, while maintaining a consistent premium feel across onboarding, Discover, Library, Profile, and chat. The result is more cinematic than utilitarian, but still organized enough for daily use.

<!-- IMAGE PROMPT TODO: White background, professional 2D vector screen-flow montage showing onboarding, Discover, title details, Library, Profile, and Chat with numbered arrows and clear labels; colorful meaningful logos/icons and a clean professional layout. -->
_This figure should communicate how the core screens connect into a single guided experience._

### Interaction Design
Interaction design in Milo is centered on progressive disclosure. The user is first guided through onboarding and account setup, then into the Discover card feed, and from there into popups or detail views when a title deserves more attention. This Discover card → popup/detail flow keeps the first screen lightweight while still making deeper information easy to reach.

The same philosophy extends across the rest of the app. Library and Profile surface secondary account and history information without competing with the main discovery journey, and chat is designed as a structured, card-driven conversational surface rather than a plain text thread. The title-level interaction model is therefore consistent: show enough context to act, then reveal detail only when requested.

<!-- IMAGE PROMPT TODO: White background, professional 2D vector microinteraction diagram showing onboarding steps, Discover card tap, popup/detail expansion, connection indicator pulse, and sign-in button state changes; colorful meaningful icons, clear labels, professional 2D style. -->
_This figure should communicate the app’s key microinteractions and the way guidance is layered into the flow._

### Feedback & Resilience
Milo uses a clear feedback model so users can understand what the app is doing at all times. Loading states, retry affordances, stale snapshot hints, success and failure banners, and a pulsing connection dot all help reduce uncertainty during network-dependent actions. This is especially important in Discover and chat, where data may be live, cached, or temporarily unavailable.

Offline continuity is handled in a practical, honest way. Discover, Profile, and Library can continue to present snapshot-based content when connectivity is lost, but the interface signals that the data may be stale rather than pretending it is fully current. This approach preserves usability without overstating resilience.

<!-- IMAGE PROMPT TODO: White background, professional 2D vector offline continuity illustration showing live state, cached snapshot state, loading, retry, success banner, failure banner, and a pulsing connection dot; colorful meaningful icons, clear labels, and polished technical annotation. -->
_This figure should communicate how the UI keeps users oriented when the connection changes._

### Reusability
Several UI elements are designed as reusable pieces rather than one-off screen decorations. The app theme, color treatment, title motion, connection indicator, chat cards, discover rails, and sign-in button create a shared component vocabulary across the product. This improves consistency and makes the experience feel like one app instead of separate feature silos.

Reusable components are especially visible in the Discover and chat surfaces, where card layouts and state indicators recur in predictable ways. That consistency also supports implementation efficiency, because the same design primitives can be adapted across onboarding, title detail, Library, and Profile with limited visual drift.

<!-- IMAGE PROMPT TODO: White background, professional 2D vector component library board showing reusable Milo UI pieces such as app theme, colors, title motion, connection indicator, chat cards, discover rails, and sign-in button; colorful meaningful logos/icons, clear labels. -->
_This figure should communicate the shared design components that make the interface consistent across screens._

### UX Strengths
The strongest UX quality in Milo is the combination of atmosphere and direction. The app feels polished, but it does not leave the user to figure everything out alone. Guided onboarding, clear state feedback, and progressive disclosure all help maintain momentum from first launch to title-level action.

A second strength is that the experience acknowledges different kinds of content surfaces. Discover is optimized for exploration, title details for deeper inspection, Library for persistence, Profile for account context, and chat for guided support. Each surface has its own role without losing the common visual language.

### Current Limitations
The design should be described carefully as a strong product interface, not a formal documented design system. While the reusable components and theme elements create consistency, the project does not yet claim a full enterprise-grade design-system process or governance model.

There are also some polish and accessibility caveats to keep in mind. The dark-first style and layered blur effects are visually strong, but they must be handled carefully for contrast, readability, and motion comfort. In addition, offline behavior is snapshot-based rather than fully durable offline persistence, so the UI should continue to signal freshness and availability honestly.

<!-- IMAGE PROMPT TODO: White background, professional 2D vector comparison diagram of UX strengths and limitations, showing premium polish, guided onboarding, reusable components, and snapshot-based offline caveats with colorful meaningful icons and clear labels. -->
_This figure should communicate the balance between polished presentation, usability, and the current implementation limits._

## 5. Feature Implementation Breakdown
<!-- IMAGE PROMPT TODO: White-background 2D vector diagram/illustration with colorful meaningful logos/icons and clear labels. -->
_Planned content to be developed after exploration and user Q&A._

## 6. Custom Logic / Intelligence Layer
<!-- IMAGE PROMPT TODO: White-background 2D vector diagram/illustration with colorful meaningful logos/icons and clear labels. -->
_Planned content to be developed after exploration and user Q&A._

## 7. Backend & Integration
<!-- IMAGE PROMPT TODO: White-background 2D vector diagram/illustration with colorful meaningful logos/icons and clear labels. -->
_Planned content to be developed after exploration and user Q&A._

## 8. Data Visualization & Insights
<!-- IMAGE PROMPT TODO: White-background 2D vector diagram/illustration with colorful meaningful logos/icons and clear labels. -->
_Planned content to be developed after exploration and user Q&A._

## 9. Testing & Validation
<!-- IMAGE PROMPT TODO: White-background 2D vector diagram/illustration with colorful meaningful logos/icons and clear labels. -->
_Planned content to be developed after exploration and user Q&A._

## 10. Performance & Optimization
<!-- IMAGE PROMPT TODO: White-background 2D vector diagram/illustration with colorful meaningful logos/icons and clear labels. -->
_Planned content to be developed after exploration and user Q&A._

## 11. Output (Screenshots + Flow)
<!-- IMAGE PROMPT TODO: White-background 2D vector diagram/illustration with colorful meaningful logos/icons and clear labels. -->
_Planned content to be developed after exploration and user Q&A._

## 12. AI Usage Disclosure
_Planned content to be developed after exploration and user Q&A._

## 13. GitHub & Code Quality
<!-- IMAGE PROMPT TODO: White-background 2D vector diagram/illustration with colorful meaningful logos/icons and clear labels. -->
_Planned content to be developed after exploration and user Q&A._

## 14. Conclusion & Future Scope
<!-- IMAGE PROMPT TODO: White-background 2D vector diagram/illustration with colorful meaningful logos/icons and clear labels. -->
_Planned content to be developed after exploration and user Q&A._
