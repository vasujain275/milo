# Milo Project Report

_Working draft intended to be pasted into Google Docs later, with generated/inserted images._

**Figure prompt convention:** Figure prompts are written as visible report text with a bold title line, a detailed generation prompt, and a short communication sentence.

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

## List of Figures

- Figure 1.1 — Milo App Overview
- Figure 1.2 — Recommendation Flow
- Figure 2.1 — Fragmented Watch Identity
- Figure 2.2 — Scope Boundaries
- Figure 3.1 — End-to-End System Architecture
- Figure 3.2 — Flutter Frontend Module Structure
- Figure 3.3 — Backend Integration Layer
- Figure 3.4 — Authentication and Bootstrap Flow
- Figure 3.5 — Client-Server Responsibility Split
- Figure 4.1 — Visual Design System
- Figure 4.2 — Core Screen Flow
- Figure 4.3 — Progressive Disclosure Interactions
- Figure 4.4 — Offline Continuity and Feedback
- Figure 4.5 — Reusable UI Components
- Figure 4.6 — UX Strengths and Current Limits
- Figure 5.1 — Onboarding and Gating Flow
- Figure 5.2 — Discover Recommendation Surface
- Figure 5.3 — Title Detail and Action Flow
- Figure 5.4 — Chat Subsystem
- Figure 5.5 — Library Surface
- Figure 5.6 — Profile and Taste Context
- Figure 5.7 — Offline Snapshot Support
- Figure 5.8 — Cross-Cutting Implementation Patterns
- Figure 6.1 — Intelligence Signal Pipeline
- Figure 6.2 — Shared Recommendation Context
- Figure 6.3 — Feedback Loop
- Figure 6.4 — Structured Chat Intelligence
- Figure 6.5 — Data Normalization and Shaping
- Figure 6.6 — Integrated Intelligence System
- Figure 7.1 — Backend Integration Backbone
- Figure 7.2 — Backend Module Map
- Figure 7.3 — External Integrations
- Figure 7.4 — Authentication and Provider Linking
- Figure 7.5 — Data Ownership and Persistence
- Figure 7.6 — Chat Backend Orchestration
- Figure 7.7 — Caching and Refresh Strategy
- Figure 7.8 — Backend Strengths and Trade-offs
- Figure 8.1 — Insights Overview
- Figure 8.2 — Profile Taste Mix
- Figure 8.3 — Taste-Memory Breakdown Details
- Figure 8.4 — Taste Mix Data Inputs
- Figure 8.5 — Recommendation Rationale Card
- Figure 8.6 — Discover Explanation Surface
- Figure 8.7 — Insight to Action Flow
- Figure 8.8 — Insight Layer Value
- Figure 9.1 — Testing Pyramid
- Figure 9.2 — Unit Test Coverage
- Figure 9.3 — Widget Test Coverage
- Figure 9.4 — Manual Validation Paths
- Figure 9.5 — DoD Confidence Summary
- Figure 9.6 — Known Gaps in Validation
- Figure 9.7 — Testing Summary
- Figure 10.1 — Performance Optimization Stack
- Figure 10.2 — Feature Snapshot Fallback
- Figure 10.3 — Perceived Performance States
- Figure 10.4 — Feature-Level Caching Layers
- Figure 10.5 — Graceful Degradation vs Blank Screen
- Figure 10.6 — Request Lifecycle and UI Responses
- Figure 11.1 — Full Demo Flow
- Figure 11.2 — Onboarding and Intent Capture
- Figure 11.3 — Provider Linking State
- Figure 11.4 — Discover Hero Feed
- Figure 11.5 — Title Detail to Action
- Figure 11.6 — Profile Taste Visualization
- Figure 11.7 — Library Filtering and Empty State
- Figure 11.8 — Chat Presence
- Figure 11.9 — Offline Continuity Comparison
- Figure 11.10 — Submission Demo Board
- Figure 12.1 — AI-Assisted Development Pipeline
- Figure 12.2 — Human-in-the-Loop Review
- Figure 12.3 — Slice-Based Subagent Workflow
- Figure 12.4 — Toolchain Disclosure Map
- Figure 13.1 — Repository Structure
- Figure 13.2 — Feature Modularity
- Figure 13.3 — Shared Infrastructure
- Figure 13.4 — Testing and Validation Support
- Figure 13.5 — Documentation Workflow
- Figure 13.6 — Incremental Slice Timeline
- Figure 13.7 — Code Modularity and Maintainability
- Figure 14.1 — Milo as a Complete Recommendation Companion
- Figure 14.2 — Achievements vs Future Scope
- Figure 14.3 — Future Roadmap
- Figure 14.4 — Closing Reflection

## 1. Project Overview

Milo is an Android-first Flutter application designed as a taste-aware recommendation companion for anime and western media discovery. The project focuses on helping users move from broad browsing to more intentional viewing choices by combining onboarding, personalized discovery, title-level actions, and lightweight conversational guidance in a single mobile experience.

At its core, Milo is built around a graded flow that starts with onboarding, continues into the Discover surface, and then leads users into specific title actions such as opening details, reviewing recommendations, and taking follow-up actions on a title. The currently implemented product surfaces include onboarding, Discover, Library, Profile, title details and actions, provider linking, and chat. Chat is a real feature in the current application and supports the broader discovery experience rather than serving as a placeholder concept.

The app is implemented with a Flutter frontend and a custom Go backend. It integrates with Google Sign-In, AniList, Trakt, and TMDb to support authentication, catalog data, and cross-provider media discovery. This structure keeps the experience focused on practical recommendation workflows while remaining extensible for future personalization and content-management features.

Milo also supports limited offline use: users can still browse cached content when network access is unavailable. In this sense, the project aims to provide a polished, dependable companion for media discovery rather than a fully offline media library.


**Figure 1.1 — Milo App Overview**
White background, neutral academic palette, high-detail professional 2D vector concept diagram of Milo as a connected product ecosystem, not a phone mockup collage. Compose the figure around a central Milo core labeled “Milo” with four surrounding zones: onboarding and identity capture, recommendation/discovery engine, title actions and follow-up, and supporting surfaces such as Library, Profile, and chat. Make provider/platform logos highly prominent as the external foundation layer: Flutter, Google Sign-In, AniList, Trakt, and TMDb should appear as clearly labeled logo nodes or badges with stronger visual weight than the surrounding text. Use explicit labels, clean left-to-right or radial flow, visible connector arrows that show how authentication and provider data feed the core, and a restrained technical-illustration style with white background, neutral academic palette, and only limited accent color for logos, arrows, and state cues. Keep the composition abstract and systems-oriented, with no device collage, no marketing mockup feel, and clear hierarchy between the core app, provider ecosystem, and user-facing surfaces.
This figure should communicate the app’s overall system shape, the linked provider ecosystem, and the way the major product surfaces connect around the Milo core.


**Figure 1.2 — Recommendation Flow**
White background, neutral academic palette, high-detail professional 2D vector flow diagram showing the graded recommendation path as an abstract pipeline, not a UI board. Use a left-to-right or top-to-bottom composition with distinct stages: onboarding and intent capture, provider linking and identity enrichment, recommendation generation, Discover browsing, and title-level actions. Include an explicit side branch for offline continuity: cached snapshot content should be shown as a fallback path that returns the user to the same discovery flow when live access is unavailable. Provider linking should be visually emphasized with prominent provider logos and arrows flowing into the profile/context layer before recommendations are surfaced. Add concise labels for the key relationships such as “captured taste,” “linked provider history,” “feed generation,” “title detail,” and “action path,” and keep the overall style technical and academic with white background, neutral palette, thin but clear arrows, strong alignment, and restrained accent color only for logos, arrows, and status states. Avoid screen mockups; the figure should read as a structured recommendation system diagram.
This figure should communicate the full recommendation path from onboarding through discovery to title actions, including provider-linking context and offline continuity.



## 2. Problem Framing & Scope

### Problem Framing
Modern media discovery is often fragmented across multiple platforms, recommendation systems, and tracking services. For users who watch anime and western media through different apps and providers, their viewing identity becomes split across tools such as AniList and Trakt, along with separate streaming histories and watchlists. As a result, it becomes difficult to maintain a coherent sense of what has already been seen, what is currently of interest, and what should be watched next.

Milo addresses this problem as a hybrid solution: it unifies fragmented cross-platform watch identity with guided next-watch support. Rather than treating discovery as a passive browsing task, the application uses onboarding signals, linked provider history, and a structured discovery surface to help users move from general preference capture to specific title-level actions. This approach is intended to reduce decision friction while still leaving final choice and control with the user.

The intended user group is broad and general. Milo is designed for media viewers who want a more organized, taste-aware way to navigate recommendations, especially when their viewing habits are spread across multiple services and content types. The project therefore focuses on usability for everyday users rather than a narrow expert or niche audience.

### Scope
The implemented scope concentrates on the parts of the experience that directly support discovery and decision-making. This includes onboarding and intent capture, provider connection and watch-history linking, the Discover surface, title detail and action views, Library, Profile, and chat as a real feature rather than a concept placeholder. The application also includes limited offline snapshot support and is delivered as an Android-first product.

The scope is intentionally bounded to keep the system practical for a course project and to preserve a clear relationship between the user problem and the implemented features. Accordingly, full durable offline persistence is not treated as a deliverable goal, iOS delivery is out of scope, and social or community-oriented features are not part of the current build. Likewise, infinite-feed behavior and exaggerated AI or autonomous-agent claims are avoided in favor of a more realistic, utility-focused recommendation companion.


**Figure 2.1 — Fragmented Watch Identity**
White background, neutral academic palette, high-detail professional 2D vector concept diagram showing fragmented watch identity merging into a single Milo profile. Arrange the composition in three source columns or clusters representing AniList, Trakt, and streaming services, each with its own isolated watch history, watchlist, ratings, and saved-item signals, then route those separate identity fragments through labeled arrows into one central Milo profile node. Make the provider logos highly prominent and visually distinct so the viewer immediately sees that AniList, Trakt, and the streaming layer are the origin points of the fragmented identity. Use explicit labels such as “watched,” “planned,” “ratings,” “watchlist,” and “history,” plus a small merged legend or summary panel showing how Milo consolidates them into one taste profile. Keep the layout abstract and analytical rather than UI-like, with a clean academic technical style, white background, neutral palette, and restrained accent color only for provider logos, merge arrows, and the final unified profile state.
This figure should communicate how separate provider identities and history signals converge into one unified Milo profile.


**Figure 2.2 — Scope Boundaries**
White background, neutral academic palette, high-detail professional 2D vector boundary diagram that clearly separates in-scope and out-of-scope parts of Milo. Use a strong central frame or dashed boundary labeled “Implemented in Milo” containing onboarding, provider linking, Discover, title actions, Library, Profile, chat, limited offline snapshot support, and Android-first delivery. Place intentionally excluded items outside that boundary in a lighter, crossed-out or muted zone labeled “Out of Scope,” such as full offline-first persistence, iOS delivery, social/community features, infinite-feed behavior, and exaggerated autonomous AI claims. Keep the in-scope region visually dominant and more saturated, with provider/platform logos and core modules given the strongest emphasis, while the out-of-scope region is subdued but still readable. Add precise labels and a simple legend to distinguish implemented, limited, and excluded capabilities, using a white background, neutral academic palette, crisp arrows or brackets where needed, and an abstract technical presentation rather than a UI board.
This figure should communicate the report’s scope boundaries by separating implemented modules from intentionally excluded features.


## 3. Solution Design & Architecture

Milo is built as a two-runtime system: a Flutter mobile client and a custom Go API. The Flutter side owns the user experience, navigation, local presentation state, and cached fallback behavior. The Go service owns canonical media data, provider coordination, and the backend integration surface that ties authentication and provider-linked content together. This split keeps the mobile app responsive and modular while allowing the backend to remain the authoritative layer for data shaping and provider-aware orchestration.

The backend is designed around explicit service ownership rather than a managed mobile-backend abstraction. Milo uses a custom application server with PostgreSQL and Redis so that data modeling, provider coordination, and runtime behavior remain under direct application control. PostgreSQL acts as the durable source of truth for user and media state, while Redis supports caching and short-lived infrastructure needs where faster reads or transient session data are useful.

### Architecture at a Glance
The app shell is organized around four primary destinations: Discover, Chat, Library, and Profile. These are reached through routed navigation and are gated by authentication, onboarding completion, and provider connection state. The gating model is part of the architecture rather than a UI shortcut: it ensures that a user only reaches the main shell once the app has enough identity and preference context to produce a useful experience.

Discover is the main recommendation surface, but it is not isolated from the rest of the product. The shell design allows the user to move between browsing, conversation, saved content, and account settings without losing context. Chat is a visible, first-class part of that shell. It is a major implemented subsystem, while the more advanced runtime behavior around conversation quality, tool use, and recommendation interplay can continue to evolve over time.


**Figure 3.1 — End-to-End System Architecture**
White background, neutral academic palette, high-detail professional 2D vector system architecture diagram showing Flutter mobile client, Go API, PostgreSQL, Redis, Google Sign-In, AniList, Trakt, and TMDb connected with labeled arrows; restrained accent-color logos/icons, clear labels, and a clean 2D technical style. Use explicit labels, clear hierarchy, tightly grouped elements, and restrained accent colors only where they clarify logos, icons, states, or arrows.
This figure should communicate the full end-to-end system split between the mobile runtime, the backend runtime, and external provider dependencies.


### Frontend Layer
The Flutter client follows a feature-first modular structure, which keeps related screens, controllers, repositories, and widgets together instead of forcing all code into a single presentation layer. State is managed with Riverpod, routing is handled with go_router, and network access is centralized through Dio. That combination gives the app a consistent pattern for loading data, reacting to async state, and keeping navigation logic separate from UI composition.

Within each feature, Riverpod controllers coordinate repository calls and convert raw API responses into UI-ready state. Repositories isolate network and persistence concerns from widgets, so the screens can stay focused on rendering and interaction. Custom theming ties the experience together across Discover, Chat, Library, and Profile, which is important because the app is built as a coherent product rather than a set of unrelated screens.

The frontend also carries the limited offline fallback behavior. When network access is unavailable, the client can surface cached content instead of hard-failing the experience. This is not presented as full offline-first architecture; it is a deliberate degradation pattern that preserves basic browsing continuity without pretending that all product flows are locally available.


**Figure 3.2 — Flutter Frontend Module Structure**
White background, neutral academic palette, high-detail professional 2D vector module diagram of the Flutter frontend showing feature-first folders, Riverpod controllers, repositories, go_router, Dio, theming, and the Discover/Chat/Library/Profile screens; restrained accent-color icons, clear labels, polished 2D layout. Use explicit labels, clear hierarchy, tightly grouped elements, and restrained accent colors only where they clarify logos, icons, states, or arrows.
This figure should explain how the client is decomposed into reusable modules and how state, routing, and data access are separated.


### Backend Layer
The Go backend provides the canonical application surface. It is responsible for user-facing API endpoints, provider-linked aggregation, and the service layer that transforms provider data into a consistent format for the client. PostgreSQL stores durable records such as user state, linked-provider metadata, and persisted application data, while Redis supports cacheable reads and other transient backend concerns.

Provider integrations are a major backend responsibility. Google Sign-In supports authentication, while AniList, Trakt, and TMDb contribute the media-ecosystem data that makes Milo useful across anime and western catalogs. Rather than exposing each provider directly to the mobile client, the backend acts as the orchestration layer that normalizes provider-specific behavior into a single application model.

This backend is already a substantive implemented subsystem, including the pathways needed for discovery, linking, and content retrieval. At the same time, the architecture leaves room for advanced runtime behavior to continue maturing, especially around conversational orchestration and any future provider-aware decision logic that may be layered on top of the current service structure.


**Figure 3.3 — Backend Integration Layer**
White background, neutral academic palette, high-detail professional 2D vector backend and integration diagram with Go API at the center, PostgreSQL and Redis on one side, and Google Sign-In, AniList, Trakt, and TMDb on the other; restrained accent-color logos/icons, clear labels, clean technical style. Use explicit labels, clear hierarchy, tightly grouped elements, and restrained accent colors only where they clarify logos, icons, states, or arrows.
This figure should show the backend as the canonical integration hub and clarify which systems provide identity, catalog data, and cache support.


### Key Data Flows
The primary bootstrap flow starts with authentication and then checks onboarding and provider connection state. If the user is not ready for the shell, the client routes them through the required setup screens before exposing the main app. Once the gating conditions are satisfied, the Discover surface can request a feed from the backend and render it through the client state layer.

Discover actions are built around fast, title-level interactions. A user can open a title, inspect more details, and continue into a follow-up path without losing the feed context. That flow is important because the product is designed to reduce decision friction, not merely present a list of cards. Library and Profile reuse the same authenticated app context but focus on persistence, saved items, account state, and provider-linked metadata rather than the transient recommendation feed.

Chat follows the same architectural principles as the rest of the app: client-side state orchestration, API-backed responses, and consistent routing inside the shell. It is treated as part of the discovery ecosystem, not as a detached chatbot experiment. The implementation is intentionally grounded in the app’s recommendation workflow, while leaving space for future runtime refinements in how chat responds to user context and backend data.

Offline fallback is handled as a read-path degradation flow. If the live request path is unavailable, the client can present cached content to preserve continuity. That approach protects the user from total failure while still keeping the system honest about which parts are live, synced, or fully durable.


**Figure 3.4 — Authentication and Bootstrap Flow**
White background, neutral academic palette, high-detail professional 2D vector flow diagram showing auth/bootstrap, onboarding gating, provider linking, Discover feed/actions, Library/Profile access, Chat, and offline cached fallback; restrained accent-color icons, clear labels, and an organized 2D report style. Use explicit labels, clear hierarchy, tightly grouped elements, and restrained accent colors only where they clarify logos, icons, states, or arrows.
This figure should explain the main user journey and show where gating, live data, and cached fallback appear in the experience.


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


**Figure 3.5 — Client-Server Responsibility Split**
White background, neutral academic palette, high-detail professional 2D vector comparison diagram of responsibility split between Flutter client tasks and Go backend tasks, with PostgreSQL and Redis in the backend column and Riverpod/go_router/Dio in the client column; restrained accent-color icons, clear labels, polished technical layout. Use explicit labels, clear hierarchy, tightly grouped elements, and restrained accent colors only where they clarify logos, icons, states, or arrows.
This figure should summarize ownership boundaries so the report can explain which logic lives on-device and which logic lives on the server.


## 4. UI/UX Design

### Design Philosophy
Milo’s UI/UX approach combines premium visual polish with guided usability. The experience is intentionally dark-first and cinematic, using a noir-inspired tone that suits entertainment discovery while still keeping the interface readable and task-oriented. Rather than relying on dense menus, the app guides users through a clear progression: onboarding, Discover, title details, and follow-up actions.

This balance is important because the product is meant to feel refined without becoming difficult to use. The visual layer creates atmosphere, but the interaction layer keeps the app approachable for first-time users and efficient for repeat visits. The overall goal is to reduce decision friction while preserving a sense of quality and identity across the app.


**Figure 4.1 — Visual Design System**
White background, neutral academic palette, high-detail professional 2D vector design system board for Milo showing the dark-first theme, typography hierarchy, rounded cards, glassmorphism overlays, and minimal chrome; restrained accent-color logos/icons and clear labels. Use explicit labels, clear hierarchy, tightly grouped elements, and restrained accent colors only where they clarify logos, icons, states, or arrows.
This figure should communicate the overall visual language and the premium-but-guided tone of the interface.


### Visual Language
The interface uses typography-led hierarchy, rounded cards, blur or glassmorphism-style overlays, and minimal chrome to keep attention on content. The design language is strongest on the Discover surface, title detail views, and chat, where cards and layered surfaces create a structured but modern presentation. Motion is used sparingly, mainly to reinforce identity through title animation and state changes rather than to decorate every screen.

The color strategy and surface treatment are designed to work well in a dark-first environment. This helps images, badges, and key actions stand out, while maintaining a consistent premium feel across onboarding, Discover, Library, Profile, and chat. The result is more cinematic than utilitarian, but still organized enough for daily use.


**Figure 4.2 — Core Screen Flow**
White background, neutral academic palette, high-detail professional 2D vector screen-flow montage showing onboarding, Discover, title details, Library, Profile, and Chat with numbered arrows and clear labels; restrained accent-color logos/icons and a clean professional layout. Use explicit labels, clear hierarchy, tightly grouped elements, and restrained accent colors only where they clarify logos, icons, states, or arrows.
This figure should communicate how the core screens connect into a single guided experience.


### Interaction Design
Interaction design in Milo is centered on progressive disclosure. The user is first guided through onboarding and account setup, then into the Discover card feed, and from there into popups or detail views when a title deserves more attention. This Discover card → popup/detail flow keeps the first screen lightweight while still making deeper information easy to reach.

The same philosophy extends across the rest of the app. Library and Profile surface secondary account and history information without competing with the main discovery journey, and chat is designed as a structured, card-driven conversational surface rather than a plain text thread. The title-level interaction model is therefore consistent: show enough context to act, then reveal detail only when requested.


**Figure 4.3 — Progressive Disclosure Interactions**
White background, neutral academic palette, high-detail professional 2D vector microinteraction diagram showing onboarding steps, Discover card tap, popup/detail expansion, connection indicator pulse, and sign-in button state changes; restrained accent-color icons, clear labels, professional 2D style. Use explicit labels, clear hierarchy, tightly grouped elements, and restrained accent colors only where they clarify logos, icons, states, or arrows.
This figure should communicate the app’s key microinteractions and the way guidance is layered into the flow.


### Feedback & Resilience
Milo uses a clear feedback model so users can understand what the app is doing at all times. Loading states, retry affordances, stale snapshot hints, success and failure banners, and a pulsing connection dot all help reduce uncertainty during network-dependent actions. This is especially important in Discover and chat, where data may be live, cached, or temporarily unavailable.

Offline continuity is handled in a practical, honest way. Discover, Profile, and Library can continue to present snapshot-based content when connectivity is lost, but the interface signals that the data may be stale rather than pretending it is fully current. This approach preserves usability without overstating resilience.


**Figure 4.4 — Offline Continuity and Feedback**
White background, neutral academic palette, high-detail professional 2D vector offline continuity illustration showing live state, cached snapshot state, loading, retry, success banner, failure banner, and a pulsing connection dot; restrained accent-color icons, clear labels, and polished technical annotation. Use explicit labels, clear hierarchy, tightly grouped elements, and restrained accent colors only where they clarify logos, icons, states, or arrows.
This figure should communicate how the UI keeps users oriented when the connection changes.


### Reusability
Several UI elements are designed as reusable pieces rather than one-off screen decorations. The app theme, color treatment, title motion, connection indicator, chat cards, discover rails, and sign-in button create a shared component vocabulary across the product. This improves consistency and makes the experience feel like one app instead of separate feature silos.

Reusable components are especially visible in the Discover and chat surfaces, where card layouts and state indicators recur in predictable ways. That consistency also supports implementation efficiency, because the same design primitives can be adapted across onboarding, title detail, Library, and Profile with limited visual drift.


**Figure 4.5 — Reusable UI Components**
White background, neutral academic palette, high-detail professional 2D vector component library board showing reusable Milo UI pieces such as app theme, colors, title motion, connection indicator, chat cards, discover rails, and sign-in button; restrained accent-color logos/icons, clear labels. Use explicit labels, clear hierarchy, tightly grouped elements, and restrained accent colors only where they clarify logos, icons, states, or arrows.
This figure should communicate the shared design components that make the interface consistent across screens.


### UX Strengths
The strongest UX quality in Milo is the combination of atmosphere and direction. The app feels polished, but it does not leave the user to figure everything out alone. Guided onboarding, clear state feedback, and progressive disclosure all help maintain momentum from first launch to title-level action.

A second strength is that the experience acknowledges different kinds of content surfaces. Discover is optimized for exploration, title details for deeper inspection, Library for persistence, Profile for account context, and chat for guided support. Each surface has its own role without losing the common visual language.

### Current Limitations
The design should be described carefully as a strong product interface, not a formal documented design system. While the reusable components and theme elements create consistency, the project does not yet claim a full enterprise-grade design-system process or governance model.

There are also some polish and accessibility caveats to keep in mind. The dark-first style and layered blur effects are visually strong, but they must be handled carefully for contrast, readability, and motion comfort. In addition, offline behavior is snapshot-based rather than fully durable offline persistence, so the UI should continue to signal freshness and availability honestly.


**Figure 4.6 — UX Strengths and Current Limits**
White background, neutral academic palette, high-detail professional 2D vector comparison diagram of UX strengths and limitations, showing premium polish, guided onboarding, reusable components, and snapshot-based offline caveats with restrained accent-color icons and clear labels. Use explicit labels, clear hierarchy, tightly grouped elements, and restrained accent colors only where they clarify logos, icons, states, or arrows.
This figure should communicate the balance between polished presentation, usability, and the current implementation limits.


## 5. Feature Implementation Breakdown

Milo’s implemented feature set is organized around a graded user journey rather than a flat collection of screens. The core flow is intentionally preserved as onboarding -> Discover -> title actions, because that is where the product’s recommendation value is proven in practice. Supporting surfaces then extend that flow: Chat provides conversational guidance, Library preserves history and synced context, Profile exposes account and taste state, and offline snapshot support keeps the app usable when live data is unavailable.

### 5.1 Onboarding & Gating
Onboarding is the first substantive implementation layer in the app, because it captures user intent before the main shell is exposed. The flow is not just a welcome screen; it is part of the routing model. Riverpod-managed state tracks whether a user has completed onboarding, authenticated successfully, and satisfied the provider-linking prerequisites needed to make the recommendation experience meaningful. The router then uses that state to redirect users into the correct step instead of letting them fall into an empty home screen.

This gating matters because Milo is not designed as a generic browse-only app. The app becomes useful once it knows enough about the user’s taste, identity, and linked services to personalize discovery and keep later surfaces coherent. In other words, onboarding is a functional dependency of the product, not a cosmetic introduction.


**Figure 5.1 — Onboarding and Gating Flow**
White background, neutral academic palette, high-detail professional 2D vector diagram of Milo onboarding and gating, showing sign-in, preference capture, provider linking, and a route gate before the main shell; restrained accent-color logos/icons, clear labels, clean academic layout. Use explicit labels, clear hierarchy, tightly grouped elements, and restrained accent colors only where they clarify logos, icons, states, or arrows.
This figure should communicate how onboarding collects intent and controls entry into the main app.


### 5.2 Discover
Discover is the main recommendation surface and the center of day-to-day usage. It presents a feed of titles shaped by backend data and provider-linked context, with the Flutter client responsible for rendering cards, handling loading states, and keeping the interaction fast enough for repeated browsing. The implementation follows the app’s feature-first structure: a Riverpod controller requests data through a repository, transforms the result into UI-ready state, and drives the feed without forcing the UI to know about network details.

The surface is intentionally built to support quick scanning and quick judgment. Cards emphasize imagery, basic metadata, and short labels so the user can decide what deserves a closer look. That design choice is important because the app’s job is not simply to display recommendations; it is to reduce the work needed to move from broad browsing into a concrete title decision.


**Figure 5.2 — Discover Recommendation Surface**
White background, neutral academic palette, high-detail professional 2D vector flow diagram of onboarding feeding into the Discover recommendation surface, with arrows from captured taste and provider data into a card-based feed; restrained accent-color logos/icons, clear labels, polished 2D style. Use explicit labels, clear hierarchy, tightly grouped elements, and restrained accent colors only where they clarify logos, icons, states, or arrows.
This figure should communicate the transition from user setup into personalized discovery.


### 5.3 Title Actions & Detail Flow
Title actions are what make Milo more than a browsing shell. From Discover, a user can open a title detail view, inspect richer metadata, and continue into follow-up actions without losing the broader browsing context. The implementation uses routed navigation and focused controllers so that title-specific data can be loaded independently of the feed, instead of collapsing the entire page into a single monolithic state.

This detail flow is important because it turns discovery into decision-making. Discover establishes interest, but the detail layer provides the depth needed to act on that interest. The app therefore moves the user from high-level browsing to a more deliberate title-level view while keeping the path lightweight enough to feel responsive.


**Figure 5.3 — Title Detail and Action Flow**
White background, neutral academic palette, high-detail professional 2D vector diagram of Discover to title detail to title actions flow, showing a card tap expanding into a detail sheet and action buttons; restrained accent-color logos/icons, clear labels, clear arrows, 2D technical illustration. Use explicit labels, clear hierarchy, tightly grouped elements, and restrained accent colors only where they clarify logos, icons, states, or arrows.
This figure should communicate how the app moves from browsing to concrete title-level decision making.


### 5.4 Chat
Chat is a real shell feature and a major subsystem, not a placeholder concept. It sits alongside Discover in the primary navigation because conversational guidance is part of the intended product experience. The implementation uses a custom Milo chat shell (not `flutter_chat_ui`), with routed access, controller-managed message state, and backend-backed responses that keep the client focused on presentation rather than on conversational orchestration.

Chat should be described carefully and honestly. It is a substantial implemented surface that helps users ask for guidance, interpret recommendations, and continue the discovery flow, but it is not presented as an autonomous assistant with unlimited reasoning or hidden capabilities. Its importance comes from how it supports the app’s broader recommendation journey rather than from exaggerated AI claims.


**Figure 5.4 — Chat Subsystem**
White background, neutral academic palette, high-detail professional 2D vector diagram of the Milo chat subsystem in the main shell, showing user messages, backend response path, controller state, and links back to Discover/title detail; restrained accent-color logos/icons, clear labels, professional 2D style. Use explicit labels, clear hierarchy, tightly grouped elements, and restrained accent colors only where they clarify logos, icons, states, or arrows.
This figure should communicate that chat is a first-class product surface integrated with the rest of the app.


### 5.5 Library
Library supports synced and history-oriented browsing. It gives the user a place to return to previously seen, saved, or tracked items, which complements Discover’s more transient recommendation feed. Implementation-wise, Library reuses the same controller/repository separation as the rest of the client so that filtering, grouping, and list presentation remain isolated from API details.

This surface matters because discovery tools are only useful when users can revisit context. Library provides that continuity by turning previous activity into an organized browseable state instead of leaving all history buried in provider accounts or external services. It also supports a calmer, more retrospective interaction model than Discover, which makes the overall app feel more complete.


**Figure 5.5 — Library Surface**
White background, neutral academic palette, high-detail professional 2D vector illustration of the Library surface with synced items, history content, filters, and watch-state badges; restrained accent-color logos/icons, clear labels, clean professional layout. Use explicit labels, clear hierarchy, tightly grouped elements, and restrained accent colors only where they clarify logos, icons, states, or arrows.
This figure should communicate Library as the organized history and saved-content surface.


### 5.6 Profile
Profile exposes account state, linked provider status, and the user’s taste mix in a compact but informative way. It is not just a settings page. The implementation brings together identity, provider linkage, and summary-level personalization data so the user can see how the system understands their media profile. That makes Profile a context surface that reinforces trust in the rest of the recommendation experience.

The taste visualization aspect matters because it makes the app’s personalization logic visible instead of opaque. By showing provider/account state together with a taste-oriented summary, the screen explains why Discover is populated the way it is and where the current data comes from. This is especially important in a cross-provider app, where identity and preference are split across multiple external services.


**Figure 5.6 — Profile and Taste Context**
White background, neutral academic palette, high-detail professional 2D vector diagram of the Profile surface showing provider/account state, taste mix visualization, and linked-service indicators; restrained accent-color logos/icons, clear labels, polished 2D style. Use explicit labels, clear hierarchy, tightly grouped elements, and restrained accent colors only where they clarify logos, icons, states, or arrows.
This figure should communicate how Profile ties together identity, providers, and taste visualization.


### 5.7 Offline Snapshot Support
Offline support in Milo is intentionally limited and should be described as snapshot-based continuity rather than full offline-first persistence. Discover, Profile, and Library can present cached content when the network is unavailable, which helps the app remain usable during temporary connectivity issues. The implementation is a fallback read path, not a complete local replica of every feature.

A key part of the design is that network failure is treated differently from authentication failure. If the network is down, the client can fall back to cached snapshots and signal that the data may be stale. If the user is not authenticated or has not completed onboarding/provider setup, the app should route them through the appropriate gating flow instead. That distinction keeps the experience honest about why data is missing and what the user can do next.


**Figure 5.7 — Offline Snapshot Support**
White background, neutral academic palette, high-detail professional 2D vector diagram showing Discover, Profile, and Library using cached snapshot cards when offline, with a distinct network-failure path separate from auth/onboarding gating; restrained accent-color logos/icons, clear labels, clean technical layout. Use explicit labels, clear hierarchy, tightly grouped elements, and restrained accent colors only where they clarify logos, icons, states, or arrows.
This figure should communicate the limited offline behavior and the difference between network failure and auth gating.


### 5.8 Cross-Cutting Patterns / Why the Implementation Is Substantial
The implementation is substantial because the same architectural patterns recur across multiple major features. Riverpod provides state management, repositories isolate data access, controllers own feature behavior, and go_router enforces the navigation and gating model. This keeps each feature focused while still allowing the app to behave as a single connected product.

Custom theming is another cross-cutting layer. It keeps Discover, Chat, Library, Profile, onboarding, and title detail visually coherent, which matters because the app is intentionally framed as one guided experience rather than a set of separate tools. Backend integration is equally important: the client does not fake provider-linked behavior locally, but instead relies on the Go service and the provider ecosystem to shape real application state.

Taken together, these patterns show why the implementation is more than a UI prototype. Milo has real product surfaces, real routing and gating logic, real provider-backed discovery, real chat, and a deliberate fallback strategy for limited offline continuity.


**Figure 5.8 — Cross-Cutting Implementation Patterns**
White background, neutral academic palette, high-detail professional 2D vector feature map of Milo showing onboarding, Discover, title actions, Chat, Library, Profile, and offline snapshot support connected by shared Riverpod, repository, routing, theme, and backend integration layers; restrained accent-color logos/icons, clear labels, professional 2D layout. Use explicit labels, clear hierarchy, tightly grouped elements, and restrained accent colors only where they clarify logos, icons, states, or arrows.
This figure should communicate the whole feature ecosystem and the shared implementation patterns that connect it.


## 6. Custom Logic / Intelligence Layer

### Overview of the Intelligence Layer
Milo’s intelligence layer is best understood as a practical personalization pipeline rather than a single opaque “AI feature.” It combines onboarding intent capture, provider-linked watch history, preference signals, feed ranking context, and structured chat support into one coherent decision-making layer. The goal is to make discovery feel adaptive and context-aware while still remaining transparent about where the signals come from and how they are used.

This layer matters because Milo is not trying to generate recommendations from scratch in isolation. Instead, it assembles a recommendation context from user-provided inputs, linked-provider history, and action feedback, then uses that context to shape what appears in Discover, what gets surfaced in title detail views, and what the chat surface can present back to the user. In practice, the intelligence story is shared across browsing and conversation: Discover provides ranked options, while chat provides a structured way to explain them, continue them, or convert them into follow-up actions.

### Input Signals
Milo collects a small but meaningful set of user signals that are sufficient for practical personalization without overclaiming. The first signal source is onboarding intent capture, where the app asks users what they like, what they want more of, and how they generally discover media. The second source is the taste quiz and preference flow, which helps create an initial taste profile before the app has much behavioral history.

The third source is provider linking. Once AniList, Trakt, or other supported services are connected, Milo can draw on watch-history and library context that the user already has elsewhere. This matters because the app does not rely on a blank-slate profile; it can immediately ground recommendations in existing media behavior. A fourth source is in-app interaction feedback, such as opening a title, dismissing a recommendation, saving an item, or asking for related suggestions in chat.

These signals are intentionally complementary. Onboarding gives explicit intent, provider history gives real behavior, and in-app actions show what the user is responding to right now. Together they produce a more stable personalization profile than any one input alone.


**Figure 6.1 — Intelligence Signal Pipeline**
White background, neutral academic palette, high-detail professional 2D vector illustration of the intelligence pipeline from onboarding intent capture, taste quiz, and provider linking into a unified personalization layer; restrained accent-color logos/icons, clear labels, and a clean technical layout. Use explicit labels, clear hierarchy, tightly grouped elements, and restrained accent colors only where they clarify logos, icons, states, or arrows.
This figure should communicate how Milo gathers explicit and implicit user signals before recommendation generation.


### Recommendation Context Generation
After inputs are collected, Milo shapes them into recommendation context models that can be reused by multiple surfaces. The important idea is that the app does not treat each screen as an isolated request. Instead, it builds a shared context that can summarize taste direction, provider-linked history, recent engagement, and title-level affinity signals in a form the rest of the system can use.

That context drives the Discover feed, title enrichment, and chat responses in different ways. In Discover, it helps the backend determine which cards should appear and which signals should be surfaced as rationale. In title detail views, it helps enrich the page with context such as why a title is relevant or what part of the user’s history makes it a good match. In chat, it allows the assistant surface to present recommendations and follow-up options without needing to rediscover the user’s preferences from zero every time.

The implementation is therefore less about a single magical ranking pass and more about maintaining a consistent context model that other parts of the app can rely on. That keeps the experience coherent: the feed, the detail view, and the chat surface all speak the same personalization language.


**Figure 6.2 — Shared Recommendation Context**
White background, neutral academic palette, high-detail professional 2D vector diagram of signal fusion into recommendation context models, showing taste profile, watch history, recent actions, and title affinity converging into shared context objects; restrained accent-color logos/icons, clear labels, and a polished 2D style. Use explicit labels, clear hierarchy, tightly grouped elements, and restrained accent colors only where they clarify logos, icons, states, or arrows.
This figure should communicate how multiple signals are fused into reusable context for the app’s recommendation surfaces.


### Feedback and Action Loop
A major part of Milo’s intelligence layer is that it learns from actions, not only from static profile data. Discover is action-aware: when a user opens a title, saves it, dismisses it, or continues toward a detail screen, that action can be used to update the experience. This creates a feedback loop where the feed becomes more aligned with what the user actually does, not just what they said they liked during onboarding.

The feedback loop is deliberately lightweight and transparent. The app does not need to claim autonomous reasoning to be useful here. It only needs to recognize that positive and negative interactions are informative, then use those interactions to tune subsequent recommendations and reduce repeated mismatches. That is enough to improve relevance while preserving user control.

This same loop extends into chat. Chat can present recommendation cards, memory proposals, and action confirmations, then use those responses as additional context for future interactions. In that sense, chat is not an isolated feature; it is part of the same behavioral feedback system that powers the feed.


**Figure 6.3 — Feedback Loop**
White background, neutral academic palette, high-detail professional 2D vector illustration of the feedback loop with Discover card actions, save/dismiss/open events, update arrows, and a return path into improved recommendations; restrained accent-color logos/icons, clear labels, and a technical 2D layout. Use explicit labels, clear hierarchy, tightly grouped elements, and restrained accent colors only where they clarify logos, icons, states, or arrows.
This figure should communicate how user actions feed back into personalization over time.


### Structured Chat Intelligence
Chat is treated as an equal component of the intelligence story, not as a side feature. Its role is to provide a structured assistant surface that can present recommendations, memory proposals, and follow-up actions while receiving handoff context from other parts of the app. This means chat is most useful when it has access to the same personalization and history context that powers the rest of Milo.

The chat implementation is intentionally structured rather than free-form. The payloads are shaped so the UI can render recommendation cards, confirmation prompts, and context-aware suggestions in a predictable way. That makes chat feel like a product surface instead of a raw message dump. It also allows the app to stay honest about what the assistant is doing: rendering guided responses, summarizing known context, and exposing actions the user can take next.

Because chat and Discover share the same broader intelligence layer, the user can move from exploration to explanation without switching mental models. Discover can surface a candidate title, while chat can explain why it surfaced, ask for clarification, or propose a next action. This gives the app a more complete guidance loop without overstating the system as autonomous.


**Figure 6.4 — Structured Chat Intelligence**
White background, neutral academic palette, high-detail professional 2D vector diagram of structured chat payload rendering, showing assistant context handoff, recommendation cards, memory proposals, and action confirmations as discrete UI blocks; restrained accent-color logos/icons, clear labels, and professional 2D styling. Use explicit labels, clear hierarchy, tightly grouped elements, and restrained accent colors only where they clarify logos, icons, states, or arrows.
This figure should communicate how chat receives context and renders structured, actionable responses.


### Normalization and Data Shaping
A large part of the intelligence work happens before any recommendation is shown. Milo normalizes provider histories, library records, and title details into consistent internal shapes so the UI and recommendation logic can work across anime and western media without special-casing every source. This is especially important because upstream services do not share identical metadata conventions, watch-state semantics, or catalog structures.

Watch-history normalization ensures that provider-linked records can be compared consistently. Library normalization and filtering make it possible to present a clean, relevant browse surface even when the underlying data is messy or incomplete. Title detail enrichment adds context to individual items so the user sees more than a raw card: they get a richer, more legible explanation of why the title matters in their profile.

This shaping work is not flashy, but it is the reason the app feels stable. Good personalization depends on clean input objects, consistent field naming, and predictable fallbacks. Without that layer, the recommendation surfaces would become fragmented and difficult to trust.


**Figure 6.5 — Data Normalization and Shaping**
White background, neutral academic palette, high-detail professional 2D vector illustration of data normalization showing provider-specific watch histories, library items, and title metadata being converted into a single clean internal schema; restrained accent-color logos/icons, clear labels, and a polished technical look. Use explicit labels, clear hierarchy, tightly grouped elements, and restrained accent colors only where they clarify logos, icons, states, or arrows.
This figure should communicate how Milo standardizes heterogeneous provider data before it reaches the UI.


### Honest Scope Notes / What It Does Not Claim
Milo’s intelligence layer should be described as balanced and practical. It is personalized, context-aware, and feedback-driven, but it is not positioned as fully autonomous, deeply reasoned, or self-directed. The system uses structured product logic to connect signals and actions, not hype-heavy claims about hidden intelligence.

It is also important not to overstate the recommendation engine as a black-box miracle. The useful behavior comes from a combination of explicit onboarding inputs, linked-history normalization, and action-aware feed updates. That is a strong product approach because it is explainable and debuggable, and users can understand why the app is making a suggestion.

In short, the intelligence layer is real and meaningful, but it remains grounded in practical app logic. The value is in personalization that feels responsive, grounded, and consistent across the feed and chat, not in pretending the system does more than it actually does.

### Section Summary
Milo’s Custom Logic / Intelligence Layer is a hybrid of practical personalization pipeline, recommendation context generation, action-aware feed updates, and structured chat support. Onboarding and provider history create the initial signal base, normalization turns those signals into usable app data, Discover and title detail views consume the resulting context, and chat provides an equally important assistant surface for explanation and follow-through.

This design makes the app feel intelligent in a grounded way: it responds to what users tell it, what their linked services already know, and what they do inside the app. That combination is what gives Milo its recommendation quality and its conversational usefulness without requiring exaggerated claims.


**Figure 6.6 — Integrated Intelligence System**
White background, neutral academic palette, high-detail professional 2D vector summary diagram combining the intelligence pipeline, signal fusion, feedback loop, structured chat payloads, data normalization, and title detail enrichment into one cohesive system; restrained accent-color logos/icons, clear labels, and a clean academic layout. Use explicit labels, clear hierarchy, tightly grouped elements, and restrained accent colors only where they clarify logos, icons, states, or arrows.
This figure should communicate the whole intelligence layer as one integrated personalization and support system.


## 7. Backend & Integration

Milo’s backend is best understood as a hybrid of integration backbone and product logic layer. It is the system that turns multiple upstream identities and catalogs into one coherent app state, and it is also the layer that decides how onboarding, discovery, memory, and chat should behave once those inputs are available. That makes the backend more than a transport tier: it is the canonical authority for identity, provider linkage, entity resolution, and the state transitions that connect the app’s major features.

The implementation is centered on Go with chi for routing, PostgreSQL for durable storage, pgx and sqlc for typed data access, Redis for cache acceleration, goose for migrations, JWT-based session handling, Google identity verification, and encrypted provider tokens for third-party access. External integrations currently include Google, AniList, Trakt, TMDb, OpenAI, and Tavily Search (for the read-only `web_search` tool when local/provider data is insufficient). The overall shape is deliberately practical: the backend keeps the app honest about what is canonical, what is linked, what is cached, and what is only a transient runtime concern.

### Backend as the Integration Backbone
The backend owns the parts of the product that need a single source of truth. That includes authentication and session lifecycle, provider link state, canonicalization of provider IDs into unified titles, watch history import and persistence, onboarding completion state, profile and memory retrieval, Discover feed generation and action recording, and chat orchestration. In other words, the backend is where the app decides who the user is, what services are connected, which titles refer to the same entity across providers, and how those facts should shape the user experience.

This integration role is visible in the route design as well. The API groups together auth, provider connections, titles, watch history, onboarding, metadata, profile, discover, and chat under one authenticated application surface. That arrangement keeps cross-cutting product logic close to the data it depends on, rather than scattering the same rules across multiple isolated services.


**Figure 7.1 — Backend Integration Backbone**
White background, neutral academic palette, high-detail professional 2D vector system overview of the Milo backend showing Go API at the center connected to PostgreSQL, Redis, Google identity verification, AniList, Trakt, TMDb, onboarding, memory, Discover, and chat; restrained accent-color logos/icons, clear labels, clean technical layout. Use explicit labels, clear hierarchy, tightly grouped elements, and restrained accent colors only where they clarify logos, icons, states, or arrows.
This figure should communicate the backend as the integration backbone and product logic layer.


### Core Stack and Runtime Services
Milo’s backend stack is intentionally conservative and typed. Go provides the service runtime; chi handles HTTP routing and middleware; pgx and sqlc keep database access explicit; PostgreSQL holds the durable state; Redis accelerates cacheable reads and short-lived backend work; and goose manages schema evolution in a repeatable way. That combination is well suited to a product that depends on persistent user state, provider-linked records, and a number of API surfaces that need to stay consistent with each other.

The runtime services are organized around clear domains rather than one large monolith. Auth handles Google verification and JWT/session lifecycle. Providers manages OAuth linking and token refresh. Entities resolves provider-specific IDs into unified titles and canonical metadata. Onboarding captures preference and readiness state. Watch history imports and persists provider activity. Discover generates and refreshes feeds, while profile and memory expose the current understanding of the user. Chat sits on top of the same services so that conversations can see the same canonical data that powers the feed.


**Figure 7.2 — Backend Module Map**
White background, neutral academic palette, high-detail professional 2D vector module map of the Milo backend showing Go, chi, pgx, sqlc, PostgreSQL, Redis, goose, JWT, and service domains such as auth, providers, entities, onboarding, discover, profile, memory, watch history, and chat; restrained accent-color logos/icons, clear labels. Use explicit labels, clear hierarchy, tightly grouped elements, and restrained accent colors only where they clarify logos, icons, states, or arrows.
This figure should communicate the backend module layout and the role of each runtime service.


### External Integrations
The external integration surface is intentionally narrow and purposeful. Google is used for identity verification, while AniList, Trakt, and TMDb supply the media ecosystem data that makes Milo useful across anime and western catalogs. The backend mediates those integrations so the client does not need to understand provider-specific authentication quirks, title ID formats, or metadata inconsistencies.

This mediation is especially important for entity resolution. A title may be known through one provider, imported from another, and enriched through TMDb, but the application still needs one unified record. Milo therefore treats provider integrations as inputs to the application model rather than as independent features exposed directly to the mobile client.

For chat, the external model runtime is optional and configuration-driven. When enabled, it works inside the backend’s orchestration layer instead of bypassing it, which keeps the conversation surface subject to the same identity, memory, and action rules as the rest of the app.


**Figure 7.3 — External Integrations**
White background, neutral academic palette, high-detail professional 2D vector integration diagram showing Google, AniList, Trakt, TMDb, Tavily Search, and an optional OpenAI-backed chat runtime feeding into the Milo backend via labeled arrows; restrained accent-color logos/icons, clear labels, polished 2D style. Use explicit labels, clear hierarchy, tightly grouped elements, and restrained accent colors only where they clarify logos, icons, states, or arrows.
This figure should communicate how external services feed the backend without being exposed directly to the client.


### Authentication and Provider Linking
The authentication flow is intentionally structured as Google login → backend verification → JWT/session issuance → provider OAuth linking → encrypted token storage. That sequence matters because Milo treats backend-authenticated identity as the source of truth. The mobile client may store tokens locally for convenience, but the backend decides whether a session is valid, which providers are linked, and whether the user is ready to enter the main shell.

Provider linking is first-class rather than an afterthought. Once the user is authenticated, the backend can direct the app through AniList or Trakt connection flows, persist encrypted provider tokens, and later refresh those tokens without exposing secrets to the frontend. That design keeps sensitive provider credentials off the device as much as possible and makes the linked-provider state durable across app restarts.

This flow also supports the app’s gating model. Onboarding and provider connection are not merely onboarding screens; they are stateful checkpoints that determine whether the user has enough identity and taste context for the rest of the app to function well.


**Figure 7.4 — Authentication and Provider Linking**
White background, neutral academic palette, high-detail professional 2D vector flow diagram of Google login, backend verification, JWT/session issuance, provider OAuth link, and encrypted token storage; restrained accent-color logos/icons, clear labels, clean technical layout. Use explicit labels, clear hierarchy, tightly grouped elements, and restrained accent colors only where they clarify logos, icons, states, or arrows.
This figure should communicate the auth and provider-link lifecycle end to end.


### Data Ownership and Persistence Model
PostgreSQL is the canonical source of truth for durable Milo state. That includes users, sessions, provider tokens, linked-provider metadata, unified titles, watch history, onboarding state, profile data, memory records, Discover action records, and chat messages or pending actions. The database is therefore not just a storage detail; it is the foundation that keeps the product coherent across repeated sessions and multiple connected services.

Redis plays a narrower but still important role. It accelerates provider data reads, feed refresh support, and other short-lived cache paths, but it is not treated as the canonical record. That distinction matters because the backend still depends on PostgreSQL for durable correctness, while Redis is used to reduce latency and avoid repeated expensive provider calls.

The frontend/backend split follows the same ownership model. The backend owns auth truth, provider link state, canonicalization, onboarding, recommendations, memory, chat state, and backend-generated events. The frontend owns rendering, local token storage, navigation, and limited offline fallback caching. That separation keeps the authoritative data on the server while still allowing the mobile app to remain responsive and tolerant of temporary network loss.


**Figure 7.5 — Data Ownership and Persistence**
White background, neutral academic palette, high-detail professional 2D vector responsibility split diagram showing backend-owned truth, persistence, canonicalization, recommendations, memory, and chat state versus frontend-owned rendering, local token storage, navigation, and offline fallback caching; restrained accent-color logos/icons, clear labels. Use explicit labels, clear hierarchy, tightly grouped elements, and restrained accent colors only where they clarify logos, icons, states, or arrows.
This figure should communicate the ownership boundary between the server and the client.


### Chat Backend Integration
Chat is the most integration-heavy part of the backend and the subsection where Milo’s product logic becomes most visible. The chat API exposes authenticated routes for message creation and listing, run event streaming over SSE, stop controls for active runs, and confirm/cancel actions for pending product operations. That route shape is important because it lets the client treat chat as a stateful run model rather than as a simple request/response endpoint.

The backend persists messages and pending actions so the conversation can continue across sessions and so the UI can render actionable state instead of ephemeral text alone. Chat runs are streamed through SSE, which gives the frontend incremental updates without requiring a bespoke socket protocol. The backend can emit status changes, partial outputs, and action prompts while keeping a single authenticated HTTP boundary.

More importantly, chat is integrated with the same domain services that power the rest of the app. It can access memory services, profile data, Discover context, and tool-backed helpers through the backend’s internal service layer. That means a conversation can be grounded in the user’s linked providers, current profile state, and known memory records instead of starting from zero on every message.

This is also where the product’s cautious tone matters. The chat backend is real, useful, and structurally substantial, but it should still be described as an evolving orchestration surface rather than an unlimited assistant. Its quality depends on the underlying memory, entity, and recommendation services, and on the configured model runtime when chat generation is enabled. The architecture is solid, but the most advanced conversational behavior remains the area most likely to evolve over time.


**Figure 7.6 — Chat Backend Orchestration**
White background, neutral academic palette, high-detail professional 2D vector chat pipeline showing authenticated chat routes, message creation/listing, SSE run streaming, stop/confirm/cancel actions, persisted messages, pending actions, and shared memory/profile/discover tool access; restrained accent-color logos/icons, clear labels, polished technical layout. Use explicit labels, clear hierarchy, tightly grouped elements, and restrained accent colors only where they clarify logos, icons, states, or arrows.
This figure should communicate how the chat backend orchestrates runs, streams events, and binds into shared app services.


### Caching and Refresh Strategy
Milo uses a cache-aware refresh model rather than pretending every request should hit an upstream provider in real time. Redis supports feed refresh and provider-data caching, while provider-specific cache layers and refresh logic reduce unnecessary work against third-party APIs. This is especially relevant for Discover and metadata retrieval, where repeated requests can otherwise become expensive or inconsistent.

The refresh strategy is pragmatic: PostgreSQL holds the durable record, Redis absorbs transient acceleration, and provider clients are wrapped with cache-aware behavior where it is safe to do so. That approach improves responsiveness and resilience without elevating Redis into a second source of truth. It also keeps the backend honest about freshness, which matters when the client may fall back to local cache for limited offline continuity.


**Figure 7.7 — Caching and Refresh Strategy**
White background, neutral academic palette, high-detail professional 2D vector caching and refresh architecture showing PostgreSQL as canonical storage, Redis as acceleration, provider caches, refresh jobs, and feed rebuild paths; restrained accent-color logos/icons, clear labels, clean 2D technical style. Use explicit labels, clear hierarchy, tightly grouped elements, and restrained accent colors only where they clarify logos, icons, states, or arrows.
This figure should communicate how durable state, cache acceleration, and provider refresh work together.


### Strengths and Trade-offs
The strongest backend quality is the separation of concerns. Milo’s server is not a thin proxy, and the mobile client is not pretending to own durable truth. Instead, the backend centralizes the rules that actually need to be shared: authentication, provider linking, canonical entity resolution, onboarding state, recommendation generation, memory retrieval, and chat orchestration. That makes the system easier to reason about and gives the product a stable core.

A second strength is that provider linking is treated as a core product capability. Encrypted provider tokens, provider-aware entity resolution, and watch history import/persistence all make the app feel grounded in real user data rather than synthetic placeholders.

A third strength is the reuse of shared services across features. The same normalization and memory layers inform both Discover and chat, which helps the product feel coherent instead of fragmented into disconnected features.

The trade-offs are real as well. This backend is necessarily more complex than a simple mobile API because it owns identity, persistence, caching, provider orchestration, and chat event streaming at the same time. Chat in particular is the most ambitious and integration-heavy surface, so it deserves careful validation and should be understood as a system that can still mature.

There are also explicit limits to the caching model. Redis is an accelerator, not a canonical store, and the mobile app’s offline fallback is not a full synchronization engine. That is a sensible trade-off for the current scope, but it means the report should describe the offline story as limited continuity rather than complete local parity.


**Figure 7.8 — Backend Strengths and Trade-offs**
White background, neutral academic palette, high-detail professional 2D vector comparison board summarizing backend strengths and trade-offs, including separation of concerns, encrypted provider tokens, shared services, backend complexity, chat maturity caution, and Redis-not-canonical note; restrained accent-color logos/icons, clear labels. Use explicit labels, clear hierarchy, tightly grouped elements, and restrained accent colors only where they clarify logos, icons, states, or arrows.
This figure should communicate the backend’s strengths alongside the practical limits that remain.


## 8. Data Visualization & Insights

### Purpose of Insights
Milo’s insight surfaces are designed to make personalization visible, not to pretend the app has a full analytics suite. The report-worthy value here is that the product exposes meaningful, user-facing summaries of taste and recommendation reasoning in the same places where people make decisions: the Profile screen and the Discover surface. That keeps the experience grounded in the app’s core purpose, which is helping users understand what they like and why a title is being surfaced to them.

The implementation is intentionally balanced. The Profile screen provides a compact but expressive summary of taste composition through the Taste Mix visualization, while Discover provides explanation surfaces that help users read a recommendation as a guided suggestion rather than a black box. Together, these two areas create a practical insight layer that supports trust, exploration, and follow-through.


**Figure 8.1 — Insights Overview**
White background, neutral academic palette, high-detail professional 2D vector illustration of the Milo insights story with a Profile Taste Mix card on one side and Discover explanation cards on the other, connected by arrows showing “taste summary” and “recommendation reasoning”; restrained accent-color logos/icons, clear labels, clean report layout. Use explicit labels, clear hierarchy, tightly grouped elements, and restrained accent colors only where they clarify logos, icons, states, or arrows.
This figure should communicate that Milo’s insights are split between profile-level taste visibility and discover-level recommendation explanation.


### Profile Taste Mix
The strongest built visualization is the Taste Mix on the Profile screen. It presents a proportional colored bar with category labels, percentages, item counts, and tooltips tied to taste-memory categories. This makes the user’s taste profile readable at a glance while still allowing the screen to carry enough detail for a meaningful summary. Rather than showing a decorative chart, the component communicates which categories currently dominate the user’s stored taste signals.

This is valuable because it turns an otherwise hidden personalization model into something the user can inspect. If one category has most of the signal, the bar and percentage labels make that dominance visible. If several categories are represented, the distribution shows a more balanced taste profile. The design is simple, but it is still a real visualization because it encodes relative share, category identity, and signal magnitude in one compact UI element.


**Figure 8.2 — Profile Taste Mix**
White background, neutral academic palette, high-detail professional 2D vector illustration of the Profile Taste Mix bar with multiple colored segments, percentage labels, category names, counts, and tooltip callouts for taste-memory categories; restrained accent-color logos/icons, clear labels, polished 2D style. Use explicit labels, clear hierarchy, tightly grouped elements, and restrained accent colors only where they clarify logos, icons, states, or arrows.
This figure should communicate how the Taste Mix summarizes a user’s current taste composition at a glance.



**Figure 8.3 — Taste-Memory Breakdown Details**
White background, neutral academic palette, high-detail professional 2D vector taste-memory breakdown card showing category chips, counts, and a proportional bar with clear labels and hover tooltips; restrained accent-color logos/icons, clean professional layout. Use explicit labels, clear hierarchy, tightly grouped elements, and restrained accent colors only where they clarify logos, icons, states, or arrows.
This figure should communicate the supporting detail behind the Taste Mix summary card.


### What Data Powers It
The Taste Mix is powered by taste-memory categories and the total signal count available in the user profile. The key point is that it uses populated categories rather than inventing values for empty states. That keeps the visualization defensible: only categories with real data contribute to the displayed mix, and the total is based on the current signal set instead of a fabricated score.

This makes the component easy to explain in a report. The bar is not an abstract “preference score”; it is a proportional representation of how the current taste-memory categories are distributed. The labels and tooltips provide the supporting metadata, while the percentages make the relative composition legible for the user.


**Figure 8.4 — Taste Mix Data Inputs**
White background, neutral academic palette, high-detail professional 2D vector data flow diagram from taste-memory categories and total signal count into the Profile Taste Mix visualization; restrained accent-color logos/icons, clear labels, and a clean technical style. Use explicit labels, clear hierarchy, tightly grouped elements, and restrained accent colors only where they clarify logos, icons, states, or arrows.
This figure should communicate the data inputs that feed the profile visualization.


### How It Is Computed
The Taste Mix computation is intentionally straightforward and transparent. The app reads the populated taste-memory categories, totals their signal counts, and calculates each category’s share as a percentage of the full signal set. In other words, the visualization is based on category share over total signal count, not on hidden weighting, predictive scoring, or advanced modeling claims.

That simplicity is a strength because it keeps the result explainable. If the user’s profile contains more signals in one category, that category occupies a larger portion of the bar. If the distribution changes over time, the visualization can reflect that shift without needing any opaque transformation. The report can therefore describe the feature as meaningful computation, but not as analytics beyond what the implementation actually performs.

### Discover Recommendation Explanations
Discover adds the second major insight layer through explanation surfaces attached to recommendations. Instead of showing only a card grid, the app can present structured context such as rationale, matchedSignals, sectionNarration, and contextual handoff prompts. These fields help the interface explain why a title appears and how the user can continue interacting with it.

This is a strong product choice because the feed becomes easier to trust. A rationale can summarize the match in plain language, matchedSignals can point to the specific signals that informed the suggestion, sectionNarration can frame a group of recommendations as a coherent section, and handoff prompts can move the user toward a title action or follow-up conversation. The result is not a predictive dashboard; it is an explanation layer that makes recommendation decisions legible inside the app.

Recommendation context models already exist in the data models and UI surfaces, so this is not just a conceptual note in the report. The implementation supports a structured handoff between the backend’s recommendation context and the client’s visible explanation components, which keeps the user-facing story consistent across Discover and related screens.


**Figure 8.5 — Recommendation Rationale Card**
White background, neutral academic palette, high-detail professional 2D vector diagram of a recommendation rationale card showing rationale text, matchedSignals chips, sectionNarration header, and contextual handoff prompt button; restrained accent-color logos/icons, clear labels, polished 2D style. Use explicit labels, clear hierarchy, tightly grouped elements, and restrained accent colors only where they clarify logos, icons, states, or arrows.
This figure should communicate how Discover explains a recommendation using structured context fields.



**Figure 8.6 — Discover Explanation Surface**
White background, neutral academic palette, high-detail professional 2D vector illustration of the Discover explanation surface inside a card-based feed, with a recommendation card, rationale callout, matched signal badges, and a handoff prompt leading to title detail; restrained accent-color logos/icons, clear labels. Use explicit labels, clear hierarchy, tightly grouped elements, and restrained accent colors only where they clarify logos, icons, states, or arrows.
This figure should communicate the user-facing explanation layer that sits directly in Discover.


### User Value
These two insight surfaces serve different but complementary purposes. Profile Taste Mix helps users understand themselves: it summarizes the current composition of their taste memory and gives them a quick, visual sense of where their preferences are concentrated. Discover explanations help users understand the system: they show why a title is being recommended and which signals made it relevant.

That combination is important because it supports both confidence and action. Users can verify that the app’s idea of their taste makes sense, then immediately see how that taste influences recommendations. This reduces the feeling that Milo is merely pushing content and instead frames it as a guided companion with visible reasoning.

A practical side effect is that these surfaces can help users refine their own inputs. If the Taste Mix does not reflect what they expected, they have a clear signal that their profile or linked data may need attention. If a Discover explanation highlights unexpected matched signals, the user can better understand how the app is interpreting their history.


**Figure 8.7 — Insight to Action Flow**
White background, neutral academic palette, high-detail professional 2D vector before/after storytelling illustration showing a user inspecting the Taste Mix, then seeing a Discover recommendation explanation and taking action toward a title detail page; restrained accent-color logos/icons, clear labels, clean report composition. Use explicit labels, clear hierarchy, tightly grouped elements, and restrained accent colors only where they clarify logos, icons, states, or arrows.
This figure should communicate how insight turns into a concrete user action flow.



**Figure 8.8 — Insight Layer Value**
White background, neutral academic palette, high-detail professional 2D vector concept board showing “insight to action” with Taste Mix, recommendation rationale, title detail, and action buttons connected in sequence; restrained accent-color logos/icons, clear labels, professional 2D style. Use explicit labels, clear hierarchy, tightly grouped elements, and restrained accent colors only where they clarify logos, icons, states, or arrows.
This figure should communicate how the insight layer supports movement from understanding to decision-making.


### Limitations
The current implementation should be described honestly as a focused insight layer, not a data-science dashboard. It does not claim advanced analytics, ML experimentation, predictive modeling, or autonomous insight generation. The Taste Mix is a clear and useful proportional summary, but it is still a summary of available categories and counts rather than a deeper behavioral model.

The Discover explanation surfaces are similarly bounded. They can explain recommendation context in a structured way, but they do not guarantee a complete causal explanation for every ranking decision. Some nuance still depends on backend data availability and the quality of the signals that were captured in the first place.

These limits are acceptable because the feature is aligned with the app’s real goals. Milo needs to make recommendation logic understandable and useful, not to overpromise a machine-learning analytics platform that it does not actually implement.

### Summary
Section 8 shows that Milo’s data visualization and insight layer is small in scope but high in product relevance. The Profile Taste Mix turns taste-memory categories into a readable proportional visualization, and Discover uses explanation surfaces to make recommendation context visible at the moment of choice. Both are grounded in existing implementation details and both contribute directly to the app’s core purpose.

In short, the insight layer is meaningful because it helps users see their taste, understand recommendation context, and move forward with confidence. That makes it a real custom contribution to the product rather than a decorative chart or an overstated analytics feature.

## 9. Testing & Validation

### Testing Strategy Overview
Milo uses a balanced layered validation approach. The codebase relies on automated unit tests for correctness at the model and utility layer, automated widget tests for key interactive surfaces, and documented manual scenarios for end-to-end user flow validation. That combination is a good fit for the current implementation because it validates both internal behavior and the actual graded experience that users will see.

The confidence story is therefore split intentionally. Automated tests give strong coverage of deterministic logic and screen-level state behavior, while manual validation confirms that the onboarding-to-Discover-to-title-action path still works as a coherent product flow. The repository does not show a visible dedicated integration or full end-to-end suite, so the report should be honest about that while still emphasizing the breadth of the existing layered coverage.


**Figure 9.1 — Testing Pyramid**
White background, neutral academic palette, high-detail professional 2D vector testing pyramid with unit tests at the base, widget tests in the middle, and manual validation at the top; restrained accent-color icons, clear labels, and a clean professional report layout. Use explicit labels, clear hierarchy, tightly grouped elements, and restrained accent colors only where they clarify logos, icons, states, or arrows.
This figure should communicate the layered validation strategy and why the report relies on more than one test type.


### Automated Unit Tests
The automated unit test coverage is strongest in the core data and utility layers. Existing tests cover string utilities, title detail models, discover models, and library models. These tests are valuable because they check the kinds of code that must stay correct regardless of device state or screen composition.

In practical terms, these unit tests validate:
- string formatting and helper behavior used across the app,
- model parsing and mapping for title detail data,
- discover model behavior that feeds the recommendation surface,
- library model behavior that supports saved and history-oriented content.

This level of coverage matters because it catches regression risk where it is cheapest to fix: in pure logic and data-shaping code. It also supports the report’s claim that the app has a real backend/client contract, because model-level behavior is not left entirely to manual inspection.


**Figure 9.2 — Unit Test Coverage**
White background, neutral academic palette, high-detail professional 2D vector coverage matrix for unit tests, mapping string utils, title detail models, discover models, and library models to the kinds of behavior they validate; restrained accent-color icons, clear labels, clean report style. Use explicit labels, clear hierarchy, tightly grouped elements, and restrained accent colors only where they clarify logos, icons, states, or arrows.
This figure should communicate which pure logic areas are already protected by automated tests.


### Automated Widget Tests
Widget tests cover the main interactive UI surfaces that carry real user value. The existing widget suite includes the Google Sign-In button, the Discover screen, and the Profile screen. That selection is appropriate because these screens represent the app’s entry point, its core browsing surface, and its account/taste context surface.

These widget tests validate that the UI composes correctly around state changes and user-visible controls. More specifically, they help ensure that:
- the sign-in call-to-action renders and behaves as expected,
- Discover can display its states without breaking composition,
- Profile renders provider and taste context in a stable UI structure.

This is a meaningful layer of validation because Milo is a UI-heavy Flutter app. Widget tests make sure the screens that define the product’s first impression and daily usage remain stable as implementation details change underneath them.


**Figure 9.3 — Widget Test Coverage**
White background, neutral academic palette, high-detail professional 2D vector diagram of widget test coverage showing the Google Sign-In button, Discover screen, and Profile screen as tested UI nodes with state arrows; restrained accent-color icons, clear labels, polished 2D style. Use explicit labels, clear hierarchy, tightly grouped elements, and restrained accent colors only where they clarify logos, icons, states, or arrows.
This figure should communicate that the most important interactive surfaces have direct automated UI coverage.


### Manual Validation Plan
The project includes a dedicated manual validation document at docs/manual-testing-scenarios.md. That document is important because it captures the user-facing flows that are difficult to prove with unit tests alone, especially when the goal is to validate the application as a graded experience rather than as disconnected components.

The manual scenarios cover the most important real-world paths:
- onboarding happy path,
- quiz failure and retry,
- network failure versus authentication failure,
- Discover loading, empty state, title actions, and offline fallback,
- Library filter behavior, no-match behavior, and offline fallback,
- Profile stale snapshot behavior, taste mix rendering, and offline fallback.

This manual plan is strong because it tests the product’s actual decision points. It checks that failure states are distinct, that retries are supported, and that cached snapshot behavior appears where the report claims it should. Just as importantly, it validates that the app can still guide the user through the graded flow even when network conditions are imperfect.


**Figure 9.4 — Manual Validation Paths**
White background, neutral academic palette, high-detail professional 2D vector manual validation path diagram showing onboarding happy path, quiz retry, network failure vs auth failure, Discover actions, Library filter/no-match, and Profile stale snapshot/taste mix flows; restrained accent-color icons, clear labels. Use explicit labels, clear hierarchy, tightly grouped elements, and restrained accent colors only where they clarify logos, icons, states, or arrows.
This figure should communicate the real user scenarios used to validate the application’s main journeys.


### Professor DoD Coverage
The testing plan maps well to the professor-facing definition of done because it checks the features that matter most in a submission: a working onboarding gate, a usable Discover experience, stable title and account surfaces, and honest fallback behavior when the network is unavailable. The combination of unit tests, widget tests, and manual scenarios is enough to show that the project was validated at multiple levels rather than only at the surface.

The DoD coverage is especially strong for:
- correct feature state handling,
- stable screen rendering,
- distinct handling of network failure versus auth failure,
- offline snapshot fallback on the supported surfaces,
- the continuity of the onboarding-to-main-shell flow.

In report terms, this is the key point: the validation approach matches the scope of the app. It does not pretend to certify the system as enterprise-grade or fully end-to-end tested, but it does show that the implemented features were checked in the ways that matter for a course project submission.


**Figure 9.5 — DoD Confidence Summary**
White background, neutral academic palette, high-detail professional 2D vector DoD confidence summary board with checkmarked items for onboarding, Discover, title actions, Library, Profile, offline fallback, and failure-state clarity; restrained accent-color icons, clear labels, polished 2D report style. Use explicit labels, clear hierarchy, tightly grouped elements, and restrained accent colors only where they clarify logos, icons, states, or arrows.
This figure should communicate how the test plan covers the professor-facing acceptance criteria.


### Summary of Confidence
Overall, the current validation story gives strong confidence in correctness and in the real user journey. Automated unit tests protect the model and utility logic, automated widget tests protect the main Flutter surfaces, and manual scenarios verify the full graded flow with realistic network and state changes.

That layered approach is a strength because it balances technical rigor with product realism. The app is not merely passing isolated tests; it is also being checked as an experience that must behave coherently when users onboard, browse, retry, and recover from connectivity problems.


**Figure 9.6 — Known Gaps in Validation**
White background, neutral academic palette, high-detail professional 2D vector summary dashboard showing high confidence across correctness, UI stability, and real-flow validation with colorful gauges/icons and clear labels. Use explicit labels, clear hierarchy, tightly grouped elements, and restrained accent colors only where they clarify logos, icons, states, or arrows.
This figure should communicate the overall confidence level produced by the layered validation approach.


### Brief Known Gaps
The main gap is the absence of a visible integration or full end-to-end suite in the repository. That means some cross-layer behavior is still validated through a mix of widget tests and manual scenarios rather than through an automated system-level pipeline.

A second limitation is that offline validation is snapshot-based. That is intentional and honest, but it means the app’s resilience should be described as practical fallback support rather than complete offline independence. These gaps are real, but they are limited and do not undermine the overall credibility of the testing story.


**Figure 9.7 — Testing Summary**
White background, neutral academic palette, high-detail professional 2D vector known-gaps diagram showing a small, clearly labeled gap for integration/e2e coverage and a snapshot-based offline fallback note; restrained accent-color icons, clear labels, honest academic style. Use explicit labels, clear hierarchy, tightly grouped elements, and restrained accent colors only where they clarify logos, icons, states, or arrows.
This figure should communicate the limited remaining validation gaps without overstating them.


## 10. Performance & Optimization

### Performance Goals
The primary performance goal for Milo is perceived performance: the app should feel fast, predictable, and responsive even when it is waiting on network-backed data. That means users should always see a clear state for loading, success, empty results, or failure instead of being left with a blank or ambiguous screen.

### Frontend Responsiveness
The frontend is structured to keep update scope narrow. Scoped Riverpod state limits rebuilds to the parts of the UI that actually depend on changing data, while AsyncValue-driven rendering makes loading and error states explicit at the widget level. Shell routes also help the main app stay stable while individual feature areas change, and short transitions keep navigation changes feeling smooth rather than disruptive.

Cached image loading further improves the impression of responsiveness by avoiding unnecessary visual resets when content is revisited. The result is a UI that can present data, placeholders, and refreshed content in a controlled way without making the user wait for the entire screen to recompose.

### Caching Strategy
Milo uses feature-level snapshot fallback caches for Discover, Profile, and Library. These caches are not framed as full offline persistence; instead, they preserve useful content when live requests are unavailable and give the user a stale-data hint so the app remains honest about freshness.

This approach improves continuity in the screens users visit most often. When refreshes succeed, the interface can update in place. When refreshes fail, the app can still keep previously visible content on screen instead of blanking the view and forcing the user to start over.

### Network Resilience
Network failure is treated as a different condition from authentication failure. If the network is unavailable, the app can fall back to cached snapshots and present a separate failure state that explains the connectivity issue. If the user is not authenticated or has not completed the required setup flow, the app routes them through the appropriate onboarding or sign-in path instead.

That distinction keeps the experience readable and prevents one kind of problem from being mistaken for another. It also makes recovery clearer, because the user can tell whether they need to retry a request, restore connectivity, or complete account setup.

### Perceived Performance
Several UI choices are aimed directly at making the app feel responsive during normal use. Progress indicators and skeleton/loading states show that work is happening, stale-data banners explain when cached content is being shown, and local action feedback makes saves, dismissals, and other title actions feel immediate.

This immediate feedback is especially important in recommendation and library flows, where the user expects a quick response after an interaction. Even when the app must wait for network confirmation in the background, the interface can reflect the user’s intent right away and reconcile the final state once the request completes.

### Limits and Trade-offs
The implementation deliberately avoids unsupported performance claims. There are no fabricated benchmark numbers here, and the report should not imply FPS targets, server throughput guarantees, or predictive prefetching behavior that is not part of the current build.

The chosen optimization strategy is practical rather than maximal. It prioritizes visible responsiveness, controlled rebuilds, safe caching, and graceful degradation over more aggressive techniques that would add complexity without a clear product benefit for the current scope.

### Summary
Overall, Milo is optimized to feel steady under ordinary app use. Scoped client state, explicit loading and error handling, cached imagery, feature-level snapshot caches, and clear network-state handling combine to keep the app usable and understandable while avoiding unsupported claims about raw speed.


**Figure 10.1 — Performance Optimization Stack**
White background, neutral academic palette, high-detail professional 2D vector illustration of a performance optimization stack for Milo showing scoped Riverpod state, shell routes, AsyncValue rendering, cached images, and short transitions; restrained accent-color logos/icons, clear labels, polished technical style. Use explicit labels, clear hierarchy, tightly grouped elements, and restrained accent colors only where they clarify logos, icons, states, or arrows.
This figure should communicate the frontend techniques that make the app feel responsive without relying on benchmark claims.



**Figure 10.2 — Feature Snapshot Fallback**
White background, neutral academic palette, high-detail professional 2D vector flow diagram of offline fallback behavior for Discover, Profile, and Library, showing live data, snapshot cache, stale-data banner, and retry path; restrained accent-color logos/icons, clear labels, polished 2D style. Use explicit labels, clear hierarchy, tightly grouped elements, and restrained accent colors only where they clarify logos, icons, states, or arrows.
This figure should communicate how cached snapshots preserve continuity when live requests fail.



**Figure 10.3 — Perceived Performance States**
White background, neutral academic palette, high-detail professional 2D vector UI collage of perceived performance states with skeletons, progress indicators, stale-data banners, and immediate local action feedback after saves or dismissals; restrained accent-color logos/icons, clear labels, professional layout. Use explicit labels, clear hierarchy, tightly grouped elements, and restrained accent colors only where they clarify logos, icons, states, or arrows.
This figure should communicate the user-facing cues that make the app feel fast and reassuring.



**Figure 10.4 — Feature-Level Caching Layers**
White background, neutral academic palette, high-detail professional 2D vector diagram of caching layers by feature, separating Discover, Profile, and Library snapshot caches from live network requests and refresh updates; restrained accent-color logos/icons, clear labels, clean technical layout. Use explicit labels, clear hierarchy, tightly grouped elements, and restrained accent colors only where they clarify logos, icons, states, or arrows.
This figure should communicate that caching is implemented per feature rather than as a single vague app-wide fallback.



**Figure 10.5 — Graceful Degradation vs Blank Screen**
White background, neutral academic palette, high-detail professional 2D vector comparison diagram of resilience versus blank screen behavior, showing network failure with cached content on one side and an empty failed screen on the other; restrained accent-color logos/icons, clear labels, polished report style. Use explicit labels, clear hierarchy, tightly grouped elements, and restrained accent colors only where they clarify logos, icons, states, or arrows.
This figure should communicate why the app prefers graceful degradation over a hard failure state.



**Figure 10.6 — Request Lifecycle and UI Responses**
White background, neutral academic palette, high-detail professional 2D vector request lifecycle diagram showing request start, loading state, success update, classified network failure, classified auth failure, and local UI reconciliation; restrained accent-color logos/icons, clear labels, clean professional style. Use explicit labels, clear hierarchy, tightly grouped elements, and restrained accent colors only where they clarify logos, icons, states, or arrows.
This figure should communicate the lifecycle of a typical request and how the UI responds to each outcome.


## 11. Output (Screenshots + Flow)

### Demo Flow Overview
This section should read as a guided product walkthrough, not a raw screenshot dump. The main story is the graded user journey: splash/start -> intent capture -> taste quiz -> provider linking -> populated Discover feed -> title popup/detail -> title action state. That order matters because it shows how the app becomes useful only after onboarding and provider context are in place.

Chat should appear only as a brief supporting presence in the overall output, because the strongest demonstration is the discovery-to-decision flow. Likewise, offline continuity should be shown as a pragmatic fallback rather than a headline feature. The screenshots should stay grounded in real screens and real app states, with no staged or empty views presented as if they were core outcomes.


**Figure 11.1 — Full Demo Flow**
White background, neutral academic palette, high-detail professional 2D vector main flow strip showing splash/start -> intent capture -> taste quiz -> provider linking -> Discover populated feed -> title popup/detail -> title action state; restrained accent-color logos/icons, clear labels, and a clean report-ready layout. Use explicit labels, clear hierarchy, tightly grouped elements, and restrained accent colors only where they clarify logos, icons, states, or arrows.
This figure should communicate the full graded story in one horizontal walkthrough and establish the primary sequence of the report.


### Core Graded Flow Screens
The highest-value screenshots should cover the core screens that prove the product works end to end: onboarding intent, taste quiz, provider linking, Discover with populated recommendations, title popup/detail, and the title action state after the user engages with a card. Together, these shots show that Milo is not just a UI shell; it guides a user from setup into a live recommendation experience and then into a concrete title decision.

Each screenshot should be framed to explain what it proves. Onboarding proves entry gating and intent capture. The taste quiz proves preference collection. Provider linking proves that external identity and watch context are being connected. Discover proves that the feed is populated and personalized. Title detail and title action state prove that the app supports follow-through, not just browsing.


**Figure 11.2 — Onboarding and Intent Capture**
White background, neutral academic palette, high-detail professional 2D vector onboarding sequence board showing app entry, intent capture, and taste quiz steps with clear labels and restrained accent-color icons/logos; polished professional 2D style. Use explicit labels, clear hierarchy, tightly grouped elements, and restrained accent colors only where they clarify logos, icons, states, or arrows.
This figure should communicate how Milo captures initial user intent before unlocking the main app.



**Figure 11.3 — Provider Linking State**
White background, neutral academic palette, high-detail professional 2D vector provider linking screen board with connected-service cards, status labels, and clear authentication/link states; restrained accent-color logos/icons, clear labels, polished 2D style. Use explicit labels, clear hierarchy, tightly grouped elements, and restrained accent colors only where they clarify logos, icons, states, or arrows.
This figure should communicate how external account linkage grounds the experience in real provider context.



**Figure 11.4 — Discover Hero Feed**
White background, neutral academic palette, high-detail professional 2D vector Discover hero mock showing a populated recommendation feed with prominent cards, labels, and tasteful imagery; restrained accent-color logos/icons, clear labels, clean professional layout. Use explicit labels, clear hierarchy, tightly grouped elements, and restrained accent colors only where they clarify logos, icons, states, or arrows.
This figure should communicate that the main feed is populated, readable, and ready for browsing.



**Figure 11.5 — Title Detail to Action**
White background, neutral academic palette, high-detail professional 2D vector title popup/detail and title action flow showing a card expanding into a detail sheet, metadata area, and an active action state; restrained accent-color logos/icons, clear labels, polished 2D style. Use explicit labels, clear hierarchy, tightly grouped elements, and restrained accent colors only where they clarify logos, icons, states, or arrows.
This figure should communicate how browsing turns into a concrete title-level decision.


### Supporting Product Screens
Supporting screenshots should extend the story without taking focus away from the main graded flow. Library is important because it shows organized persistence and filtering behavior, especially when the user needs to narrow a larger set of saved or tracked items. Profile is important because it makes the taste mix visible and helps explain why Discover is populated the way it is. Chat may be shown as a small supporting screen or inset, but only to demonstrate that it exists as a real companion surface inside the shell.

These screenshots should be selective. The report should avoid weak, empty, duplicate, or debug-looking states, because those do not strengthen the product story. The goal is to show the best grounded evidence of the implemented surfaces, not every possible screen variant.


**Figure 11.6 — Profile Taste Visualization**
White background, neutral academic palette, high-detail professional 2D vector Profile taste visualization close-up with a taste mix chart, provider badges, and short explanatory labels; restrained accent-color logos/icons, clear labels, polished 2D style. Use explicit labels, clear hierarchy, tightly grouped elements, and restrained accent colors only where they clarify logos, icons, states, or arrows.
This figure should communicate how Profile summarizes taste identity and linked-service context.



**Figure 11.7 — Library Filtering and Empty State**
White background, neutral academic palette, high-detail professional 2D vector Library filters and no-match state board showing filter chips, grouped items, and a clean empty-result message; restrained accent-color logos/icons, clear labels, professional 2D style. Use explicit labels, clear hierarchy, tightly grouped elements, and restrained accent colors only where they clarify logos, icons, states, or arrows.
This figure should communicate that Library supports practical filtering and clear feedback when no items match.



**Figure 11.8 — Chat Presence**
White background, neutral academic palette, high-detail professional 2D vector chat presence inset showing a brief message exchange beside the main shell navigation; restrained accent-color logos/icons, clear labels, minimal but polished 2D style. Use explicit labels, clear hierarchy, tightly grouped elements, and restrained accent colors only where they clarify logos, icons, states, or arrows.
This figure should communicate that chat is present as a supporting companion surface, not the main visual story.


### Offline Continuity Screens
Offline screenshots should show continuity across the real product surfaces: Discover, Profile, and Library can continue to render cached content when the network is unavailable. These images should be clearly labeled as cached fallback states so the report stays honest about what is live and what is stored. The point is not to claim full offline-first behavior; it is to show graceful degradation and continued usability.

A good comparison is a side-by-side or before/after view that contrasts a live populated screen with its cached offline equivalent. That makes the continuity easy to understand while also reinforcing that the app handles network loss without collapsing into a blank or broken experience.


**Figure 11.9 — Offline Continuity Comparison**
White background, neutral academic palette, high-detail professional 2D vector offline continuity comparison showing live Discover/Profile/Library screens beside cached fallback versions with clear offline labels; restrained accent-color logos/icons, clear labels, polished 2D style. Use explicit labels, clear hierarchy, tightly grouped elements, and restrained accent colors only where they clarify logos, icons, states, or arrows.
This figure should communicate that the app preserves continuity when connectivity drops without overstating full offline support.


### What the Output Demonstrates
Taken together, the screenshots should prove four things: the app has a real onboarding gate, the Discover feed is meaningfully populated, title actions turn browsing into decision-making, and the broader shell remains coherent through Library, Profile, chat, and cached fallback states. That combination is what makes the output section feel like a working product narrative rather than a collection of isolated images.

The report should also show the submission as a polished demo board or end-to-end showcase page so the reviewer can understand the app in one pass. That final board should emphasize the main graded flow first and keep the supporting screens visually subordinate.


**Figure 11.10 — Submission Demo Board**
White background, neutral academic palette, high-detail professional 2D vector submission demo board combining the main flow strip, onboarding sequence, Discover hero, title action, Profile taste close-up, Library filters, offline continuity comparison, and a small chat inset; restrained accent-color logos/icons, clear labels, polished report-ready layout. Use explicit labels, clear hierarchy, tightly grouped elements, and restrained accent colors only where they clarify logos, icons, states, or arrows.
This figure should communicate the final submission as a complete but clearly prioritized product walkthrough.


### Summary
Section 11 should feel like the visual proof of the report. The best output is a guided demo story that starts with onboarding intent and ends with title action, then uses supporting screens only where they reinforce the main flow. Chat remains a brief support note, while offline continuity is shown honestly as a cached fallback.

The result should be grounded, professional, and easy to follow: a reviewer should be able to look at the screenshots and immediately understand how Milo moves from first launch to a personalized, title-aware discovery experience.

## 12. AI Usage Disclosure

### Disclosure Overview
AI tools were used in a limited, task-specific support role during planning, exploration, wireframing, UI/UX ideation, code generation, debugging, and documentation assistance. They supported the work, but they did not replace authorship, judgment, or final decision-making. All final content, implementation choices, and report wording were reviewed and controlled by a human.

### Tools and Models Used
The work used the following tools and models explicitly:

- **Pi** — the main orchestration harness used to coordinate the overall workflow.
- **OpenAI GPT-5.5** — used for brainstorming and business use case planning.
- **OpenAI GPT-5.4** — used for implementation planning, drafting, and refinement support.
- **OpenAI GPT-5.4-mini** — used for smaller bounded assistance tasks and quick iterations.
- **Google Stitch / Stitch MCP** — used for UI/UX ideation and wireframing support.
- **Context7 MCP** — used for reference-oriented context support during technical work.
- **Explorer agents** — used to gather read-only evidence and inspect repository material.
- **Fixer agents** — used to handle small, scoped task execution and edits.

### Workflow and Slice-Based Process
The workflow followed a bounded, human-supervised pattern. OpenAI GPT-5.5 was used first to help brainstorm the business use case and frame the project direction. That was followed by creating markdown files for architecture and tech stack planning. After that, the main agent coordinated slice-by-slice planning, and bounded worker slices were assigned only for narrow, clearly defined tasks.

Explorer agents were used only for read-only evidence gathering. Fixer agents handled scoped edits and implementation support inside tight boundaries. This kept the process traceable and prevented the AI tools from taking ownership of the project direction.

### UI/UX Wireframing Support
UI/UX ideation went through a Stitch and wireframing workflow before implementation. That process was used to explore layout ideas, screen structure, and visual organization, but the resulting direction was still manually reviewed and adjusted before any implementation decisions were finalized.

### Human Review and Final Control
Human review remained the controlling step in every stage. All AI outputs were manually reviewed, some were directly edited by hand, and final decisions remained under human control. AI assistance could suggest, summarize, or draft, but it could not approve its own work or merge its own output.

### Scope and Limits of AI Assistance
The AI usage in this project was intentionally narrow. It helped with planning, exploration, wireframing, UI/UX ideation, code generation, debugging, and documentation support, but it did not act as an autonomous product owner, architect, or reviewer. It also did not replace domain judgment, implementation verification, or report authorship.

The disclosure should be understood as support for a human-led project workflow, not as a claim that the system itself relies on AI at runtime. This section describes the development process only.

### Summary
AI assisted the project in a bounded and reviewable way, while human authorship and control remained primary throughout. Pi coordinated the process, OpenAI GPT-5.5 supported early planning, OpenAI GPT-5.4 and OpenAI GPT-5.4-mini supported smaller drafting and implementation tasks, Google Stitch / Stitch MCP supported wireframing, Context7 MCP supported reference context, and Explorer/Fixer agents handled narrow evidence and edit work. Every meaningful output was reviewed before use.


**Figure 12.1 — AI-Assisted Development Pipeline**
White background, neutral academic palette, high-detail professional 2D vector workflow diagram of the AI-assisted development pipeline showing Pi as the orchestration hub connected to GPT-5.5, GPT-5.4, GPT-5.4-mini, Google Stitch, Context7 MCP, Explorer, and Fixer; restrained accent-color logos/icons, clear labels, and a clean professional layout. Use explicit labels, clear hierarchy, tightly grouped elements, and restrained accent colors only where they clarify logos, icons, states, or arrows.
This figure should communicate the approved AI-assisted workflow and the tools used under human orchestration.


**Figure 12.2 — Human-in-the-Loop Review**
White background, neutral academic palette, high-detail professional 2D vector human-in-the-loop review diagram showing AI drafts flowing into manual review, hand edits, approval checkpoints, and final human control; restrained accent-color logos/icons, clear labels, professional 2D style. Use explicit labels, clear hierarchy, tightly grouped elements, and restrained accent colors only where they clarify logos, icons, states, or arrows.
This figure should communicate the human review checkpoints that kept AI output editable, correctable, and controlled.


**Figure 12.3 — Slice-Based Subagent Workflow**
White background, neutral academic palette, high-detail professional 2D vector slice-based subagent workflow board showing a main agent coordinating bounded slices, Explorer evidence gathering, and Fixer scoped edits; restrained accent-color logos/icons, clear labels, clear arrows, polished 2D layout. Use explicit labels, clear hierarchy, tightly grouped elements, and restrained accent colors only where they clarify logos, icons, states, or arrows.
This figure should communicate the slice-based subagent workflow and the separation between evidence gathering and scoped fixes.


**Figure 12.4 — Toolchain Disclosure Map**
White background, neutral academic palette, high-detail professional 2D vector toolchain disclosure board with labeled nodes for Pi, GPT-5.5, GPT-5.4, GPT-5.4-mini, Google Stitch, Context7 MCP, Explorer, and Fixer, connected to a central human reviewer node; restrained accent-color logos/icons, clear labels, academic presentation style. Use explicit labels, clear hierarchy, tightly grouped elements, and restrained accent colors only where they clarify logos, icons, states, or arrows.
This figure should communicate the complete toolchain map and the central role of human review in the disclosure process.

## 13. GitHub & Code Quality

### Repository Organization
The repository is organized into clear top-level areas for the mobile app, backend API, documentation, and project planning assets: `app/`, `api/`, `docs/`, and `project-dods/`. That separation keeps implementation, reference material, and submission planning from becoming tangled in one place. It also makes the codebase easier to navigate during development because the location of a change usually matches the problem domain it belongs to.

This structure supports code quality in a practical way. Instead of treating the repository as one large surface, the project keeps product code, supporting documentation, and delivery checklists in separate lanes. That reduces accidental coupling between code and process material and makes it easier to reason about what changed and why.


**Figure 13.1 — Repository Structure**
White background, neutral academic palette, high-detail professional 2D vector repository structure diagram showing separate lanes for app/, api/, docs/, and project-dods/ with restrained accent-color folder icons and clear labels. Use explicit labels, clear hierarchy, tightly grouped elements, and restrained accent colors only where they clarify logos, icons, states, or arrows.
This figure should communicate the high-level repository split and how each top-level area supports a different part of the project.


### Feature Modularity
Inside the mobile app, the structure is feature-based and modular. Major areas such as onboarding, discover, library, profile, chat, and titles are grouped by feature rather than flattened into a single presentation layer. That choice encourages separation of concerns: screens, controllers, repositories, and widgets stay close to the feature they serve, which makes the code easier to extend and easier to debug.

The feature layout also helps each area evolve at its own pace. For example, onboarding, discover, and title details can change without forcing unrelated parts of the app to be rewritten. Clear naming and feature boundaries make the implementation easier to follow for anyone reading the code later.


**Figure 13.2 — Feature Modularity**
White background, neutral academic palette, high-detail professional 2D vector modular architecture diagram showing feature-based app modules for onboarding, discover, library, profile, chat, and titles with clear labels and restrained accent-color icons. Use explicit labels, clear hierarchy, tightly grouped elements, and restrained accent colors only where they clarify logos, icons, states, or arrows.
This figure should communicate that the app is organized by feature modules rather than by a single monolithic UI layer.


### Shared Infrastructure
Shared infrastructure is kept separate from feature code in `app/lib/app` and `app/lib/core`, which prevents common bootstrapping, configuration, and utility logic from leaking into feature implementations. That split is important because it gives the project a clean place for app-wide concerns while preserving feature autonomy.

This is a strong code-quality signal because it limits duplication and keeps shared behavior in one obvious location. When common infrastructure is isolated, feature modules can stay focused on their own responsibilities instead of carrying repeated setup or helper logic.


**Figure 13.3 — Shared Infrastructure**
White background, neutral academic palette, high-detail professional 2D vector layered architecture diagram showing app/lib/app and app/lib/core as shared infrastructure beneath feature modules, with restrained accent-color icons and clear labels. Use explicit labels, clear hierarchy, tightly grouped elements, and restrained accent colors only where they clarify logos, icons, states, or arrows.
This figure should communicate how shared app-wide concerns are separated from feature-specific code.


### Testing and Validation Support
The test structure mirrors the feature layout, which is a good sign for maintainability. Unit and widget tests exist alongside the same domain areas they validate, including feature-oriented tests for discover, library, onboarding, profile, titles, and shared utilities. That mirroring makes it easier to locate tests, understand what behavior is covered, and add new checks when a feature changes.

The testing approach is targeted rather than exaggerated. The codebase supports practical validation of models, widgets, and feature behavior, but the report should present this as focused test support rather than as exhaustive coverage of every possible scenario. That is a more honest and defensible claim, and it still shows that the project treats correctness as part of the implementation process.


**Figure 13.4 — Testing and Validation Support**
White background, neutral academic palette, high-detail professional 2D vector testing pyramid graphic showing unit tests, widget tests, and feature-level validation with restrained accent-color icons, coverage labels, and clear hierarchy. Use explicit labels, clear hierarchy, tightly grouped elements, and restrained accent colors only where they clarify logos, icons, states, or arrows.
This figure should communicate that the project uses targeted testing across models, widgets, and feature behavior.


### Documentation and Workflow Discipline
Documentation is a major part of the project’s quality story. The `docs/` directory includes architecture notes, manual testing guidance, AI disclosure material, and other implementation references. The `project-dods/` directory adds process artifacts such as the README, gap checklist, execution plan, and submission assets checklist. Together, these files create a paper trail for what was planned, what was implemented, and what still needed attention.

The workflow itself was intentionally incremental and reviewable. Work was broken into small slices, progress was tracked in documentation, and changes were merged incrementally instead of being bundled into one opaque block. That approach helps quality because it reduces the chance of large, hard-to-audit changes and makes each step easier to verify before moving on.


**Figure 13.5 — Documentation Workflow**
White background, neutral academic palette, high-detail professional 2D vector documentation workflow board showing docs/, project-dods/, manual testing notes, execution plan, gap checklist, and submission checklist with restrained accent-color icons and clear labels. Use explicit labels, clear hierarchy, tightly grouped elements, and restrained accent colors only where they clarify logos, icons, states, or arrows.
This figure should communicate the documentation-driven workflow that kept the project organized and auditable.



**Figure 13.6 — Incremental Slice Timeline**
White background, neutral academic palette, high-detail professional 2D vector incremental slice timeline showing small reviewable work slices moving through plan, implement, verify, and document stages with clear labels and restrained accent-color icons. Use explicit labels, clear hierarchy, tightly grouped elements, and restrained accent colors only where they clarify logos, icons, states, or arrows.
This figure should communicate the slice-based development process and the emphasis on small, reviewable steps.


### Why This Improved Code Quality
This structure improved code quality in four concrete ways. First, modular organization reduced cognitive load by keeping related code together. Second, shared infrastructure boundaries prevented repetition and made common behavior easier to maintain. Third, the mirrored test layout made validation easier to locate and extend. Fourth, documentation and workflow discipline ensured that implementation decisions were recorded instead of being lost in ad hoc changes.

The result is not a claim of perfection; it is a claim of clarity. The project is easier to understand, safer to modify, and more traceable than it would be if all code, notes, and planning artifacts were mixed together.


**Figure 13.7 — Code Modularity and Maintainability**
White background, neutral academic palette, high-detail professional 2D vector code modularity map showing how features, shared core, tests, and docs connect into one maintainable project with restrained accent-color icons and clear labels. Use explicit labels, clear hierarchy, tightly grouped elements, and restrained accent colors only where they clarify logos, icons, states, or arrows.
This figure should communicate how modularity, tests, and documentation combine to support maintainable code.


### Current Limits
The codebase should still be described with appropriate caution. The testing strategy is helpful but targeted, so it should not be presented as exhaustive. The architecture is modular, but it is still an active project and not a finished enterprise platform. Some subsystems, especially around more advanced runtime behavior, remain areas for continued refinement.

The workflow also does not imply unproven process claims. This report should not suggest CI/CD, formal code review, or perfect release governance where those things are not explicitly established. The defensible point is simpler: the project used disciplined, incremental work with clear documentation and practical validation.

### Summary
Section 13 shows that the project’s quality comes from a combination of modular architecture, targeted testing, and documented workflow discipline. The repository is split by responsibility, the app is organized by feature, shared infrastructure is isolated, tests mirror the implementation layout, and planning material keeps the process understandable.

That combination makes the codebase more maintainable and easier to review in practice. It also keeps the report honest: Milo demonstrates strong structure and workflow maturity, but it does so without claiming unproven automation, exhaustive test coverage, or a finished production governance model.

## 14. Conclusion & Future Scope

### 14.1 Conclusion Summary
Milo has been developed as a coherent recommendation companion rather than a collection of disconnected app screens. The final build brings together onboarding, provider-linked discovery, title actions, chat, Library, and Profile into a guided experience that helps users move from broad taste setup to concrete viewing decisions with clarity and continuity.

What makes the project successful is not only the presence of individual features, but the way they reinforce one another. The onboarding flow captures intent, the Discover surface turns that intent into actionable recommendations, title-level actions help users respond immediately, and Profile and Library preserve identity and history so the experience stays grounded over time. In that sense, Milo already reads as a complete product vision: practical, personalized, and intentionally designed around real media usage.


**Figure 14.1 — Milo as a Complete Recommendation Companion**
White background, neutral academic palette, high-detail professional 2D vector illustration of Milo as a complete recommendation companion, showing onboarding, Discover, title actions, chat, Library, and Profile connected in one coherent flow; restrained accent-color logos/icons, clear labels, and a polished academic layout. Use explicit labels, clear hierarchy, tightly grouped elements, and restrained accent colors only where they clarify logos, icons, states, or arrows.
This figure should communicate the project as one unified end-to-end product experience.


### 14.2 Key Achievements
The strongest achievements of the project are architectural and experiential at the same time. The onboarding to Discover to title actions flow has been hardened so the first-use journey feels deliberate and complete. Provider-linked recommendations connect the app to real media ecosystems, while personalization and taste memory make the experience feel aware of user preference instead of generic.

The app also demonstrates practical resilience through offline snapshot support for Discover, Profile, and Library, allowing the interface to remain useful when connectivity is limited. Profile’s taste mix visualization makes personalization visible and understandable, and the modular structure of the client, backend, and slice workflow shows that the project is organized for maintainability rather than assembled as a one-off prototype. Tests, documentation, report writing, disclosure, and manual validation further strengthen the credibility of the work.


**Figure 14.2 — Achievements vs Future Scope**
White background, neutral academic palette, high-detail professional 2D vector comparison diagram showing current achievements on one side and future scope on the other; restrained accent-color logos/icons, clear labels, and a clean academic layout. Use explicit labels, clear hierarchy, tightly grouped elements, and restrained accent colors only where they clarify logos, icons, states, or arrows.
This figure should communicate the gap between the solid implemented foundation and the planned next-stage enhancements.


### 14.3 Future Scope
The future scope for Milo is best understood as a natural expansion of an already strong foundation. A primary next step is durable offline persistence so the app can move beyond snapshot continuity and retain selected state more robustly across sessions. That would deepen resilience without changing the product’s current honest offline model.

A second area is release readiness and visual polish. Final icon, splash, and screenshot work, together with APK packaging and final validation, would help convert the current implementation into a release-ready artifact. These steps are not about fixing missing basics; they are about finishing the product presentation to match the quality of the underlying system.

A third area is smarter personalization and chat maturity. Milo already demonstrates a meaningful recommendation story, but future iterations can refine memory, broaden UX refinement, strengthen test coverage, and make chat interactions richer, more context-aware, and more adaptive. Taken together, these steps point toward a more durable, polished, and intelligent companion experience.


**Figure 14.3 — Future Roadmap**
White background, neutral academic palette, high-detail professional 2D vector roadmap diagram showing durable offline persistence, final visual polish, APK/release validation, richer chat personalization, broader testing, and UX refinement as connected next steps; restrained accent-color logos/icons, clear labels, and a polished 2D style. Use explicit labels, clear hierarchy, tightly grouped elements, and restrained accent colors only where they clarify logos, icons, states, or arrows.
This figure should communicate the future roadmap as a confident extension of the existing product foundation.


### 14.4 Closing Reflection
Overall, Milo stands as a well-structured media recommendation companion with a clear product identity and a convincing implementation story. It already delivers a strong balance of personalization, guidance, and practicality, and its future direction is equally clear: deepen resilience, refine the release experience, and make the intelligent surfaces even more helpful and expressive.

That combination gives the project a strong ending and an ambitious next chapter. Milo is not just an app that works; it is a platform with a clear trajectory toward becoming a more polished, durable, and personalized recommendation companion.


**Figure 14.4 — Closing Reflection**
White background, neutral academic palette, high-detail professional 2D vector thesis closure visual of Milo with a completed shield/checkmark, upward arrow, and linked app modules forming a polished circle; restrained accent-color logos/icons, clear labels, and a refined academic presentation. Use explicit labels, clear hierarchy, tightly grouped elements, and restrained accent colors only where they clarify logos, icons, states, or arrows.
This figure should communicate closure, confidence, and a forward-looking trajectory for the project.

