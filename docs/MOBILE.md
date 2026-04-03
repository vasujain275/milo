# Milo — Mobile Architecture

**Version:** 0.1 (MVP)  
**Status:** Pre-development  
**Last Updated:** April 2026

---

## Table of Contents

1. [Overview](#1-overview)
2. [Tech Stack](#2-tech-stack)
3. [Project Structure](#3-project-structure)
4. [State Management](#4-state-management)
5. [Data Layer](#5-data-layer)
6. [Authentication](#6-authentication)
7. [Real-Time Chat](#7-real-time-chat)
8. [Chat UI Architecture](#8-chat-ui-architecture)
9. [Provider OAuth](#9-provider-oauth)
10. [Theming](#10-theming)
11. [Offline & Sync](#11-offline--sync)
12. [Navigation](#12-navigation)

---

## 1. Overview

### Mobile-First Principles

Milo is designed as a mobile-first application where conversation is the primary interface. The mobile architecture reflects these principles:

| Principle | Implementation |
|-----------|----------------|
| Conversation is Home | Chat screen is the app entry point and primary surface |
| Milo Speaks First | Every screen opens with Milo-initiated content, never empty states |
| Offline Resilience | Full conversation history cached locally, graceful degradation |
| Streaming First | SSE-based real-time responses with reconnection handling |
| Memory Visibility | User preferences accessible and transparent |

### Platform Support

| Platform | Status | Notes |
|----------|--------|-------|
| Android | MVP | Primary development target, API 24+ (Android 7.0) |
| iOS | Post-v1 | Full feature parity planned |
| Web | Not planned | Native mobile experience only |

### Offline-First Strategy

The app is designed to work without network connectivity:

```
┌─────────────────────────────────────────────────────────────────────┐
│                        Offline-First Flow                           │
│                                                                     │
│  ┌─────────────┐    ┌─────────────┐    ┌─────────────┐             │
│  │   Network   │───▶│   Remote    │───▶│   Drift     │             │
│  │   Request   │    │   API       │    │   (SQLite)  │             │
│  └─────────────┘    └─────────────┘    └──────┬──────┘             │
│         │                                      │                    │
│         │ (offline)                            │                    │
│         ▼                                      ▼                    │
│  ┌─────────────┐                       ┌─────────────┐             │
│  │   Queue     │                       │   UI State  │             │
│  │   Locally   │                       │  (Riverpod) │             │
│  └─────────────┘                       └─────────────┘             │
└─────────────────────────────────────────────────────────────────────┘
```

**Capabilities when offline:**
- Browse all cached conversations and messages
- View cached recommendations and provider history
- Queue new messages for sending when online
- Access user preferences and taste memory

---

## 2. Tech Stack

### Core Packages

| Category | Package | Version | Purpose |
|----------|---------|---------|---------|
| **State** | `flutter_riverpod` | ^2.5+ | Async state management, DI |
| **State Codegen** | `riverpod_annotation` | ^2.3+ | Provider code generation |
| **Database** | `drift` | ^2.15+ | Type-safe SQLite, reactive queries |
| **Database Platform** | `drift_flutter` | ^0.1+ | Flutter platform support |
| **HTTP** | `dio` | ^5.4+ | HTTP client with interceptors |
| **Serialization** | `json_annotation` | ^4.8+ | JSON serialization |
| **Immutable State** | `freezed_annotation` | ^2.4+ | Immutable data classes, unions |
| **Navigation** | `go_router` | ^13.0+ | Declarative routing |

### Authentication & Security

| Package | Version | Purpose |
|---------|---------|---------|
| `google_sign_in` | ^6.2+ | Native Google OAuth |
| `flutter_secure_storage` | ^9.0+ | Encrypted token storage |
| `flutter_web_auth_2` | ^3.1+ | OAuth WebView (AniList/Trakt) |

### UI & Rendering

| Package | Version | Purpose |
|---------|---------|---------|
| `google_fonts` | ^6.1+ | Custom typography |
| `cached_network_image` | ^3.3+ | Image caching for posters |
| `markdown_widget` | ^2.3+ | Streaming markdown rendering |
| `shimmer` | ^3.0+ | Loading placeholders |
| `flutter_svg` | ^2.0+ | SVG icon support |

### Development & Codegen

| Package | Version | Purpose |
|---------|---------|---------|
| `build_runner` | ^2.4+ | Code generation runner |
| `freezed` | ^2.4+ | Immutable class generator |
| `json_serializable` | ^6.7+ | JSON codegen |
| `riverpod_generator` | ^2.3+ | Provider codegen |
| `drift_dev` | ^2.15+ | Drift schema codegen |

### Testing

| Package | Version | Purpose |
|---------|---------|---------|
| `flutter_test` | SDK | Widget testing |
| `mocktail` | ^1.0+ | Mocking for tests |
| `drift` (test) | — | In-memory database for tests |

---

## 3. Project Structure

### Feature-First Organization

The project follows a feature-first architecture with clear layer separation within each feature:

```
lib/
├── app/
│   ├── app.dart                    # App widget, MaterialApp.router
│   ├── router.dart                 # GoRouter configuration
│   ├── providers.dart              # App-level providers (auth, connectivity)
│   └── theme/
│       ├── app_theme.dart          # ThemeData configuration
│       ├── colors.dart             # Color palette
│       ├── typography.dart         # Text styles
│       └── components.dart         # Component themes
│
├── core/
│   ├── database/
│   │   ├── app_database.dart       # Drift database definition
│   │   ├── app_database.g.dart     # Generated
│   │   ├── tables/                 # Table definitions
│   │   ├── daos/                   # Data access objects
│   │   └── converters/             # Type converters
│   │
│   ├── network/
│   │   ├── api_client.dart         # Dio setup
│   │   ├── interceptors/           # Auth, error, logging interceptors
│   │   ├── endpoints.dart          # API endpoint constants
│   │   └── api_exception.dart      # Error types
│   │
│   ├── auth/
│   │   ├── auth_service.dart       # Google Sign-In wrapper
│   │   ├── token_storage.dart      # Secure storage wrapper
│   │   └── auth_state.dart         # Auth state model
│   │
│   ├── sse/
│   │   ├── sse_client.dart         # SSE connection manager
│   │   ├── sse_event.dart          # Event parsing
│   │   └── reconnect_strategy.dart # Backoff logic
│   │
│   ├── utils/
│   │   ├── extensions/             # Dart extensions
│   │   ├── constants.dart          # App constants
│   │   └── logger.dart             # Logging setup
│   │
│   └── widgets/
│       ├── milo_scaffold.dart      # App-wide scaffold
│       ├── loading_indicator.dart  # Consistent loader
│       ├── error_view.dart         # Error display
│       └── empty_state.dart        # Milo-speaks-first empty states
│
├── features/
│   ├── chat/
│   │   ├── data/
│   │   │   ├── chat_repository.dart
│   │   │   ├── chat_api.dart
│   │   │   └── models/
│   │   │       ├── message.dart
│   │   │       ├── message.freezed.dart
│   │   │       └── message.g.dart
│   │   │
│   │   ├── domain/
│   │   │   └── chat_service.dart   # Business logic (if needed)
│   │   │
│   │   ├── presentation/
│   │   │   ├── chat_screen.dart
│   │   │   ├── chat_controller.dart    # Riverpod AsyncNotifier
│   │   │   └── chat_providers.dart
│   │   │
│   │   └── widgets/
│   │       ├── message_list.dart
│   │       ├── message_bubble.dart
│   │       ├── streaming_text.dart
│   │       ├── recommendation_card.dart
│   │       ├── graph_snippet.dart
│   │       └── chat_input.dart
│   │
│   ├── discover/
│   │   ├── data/
│   │   ├── presentation/
│   │   └── widgets/
│   │
│   ├── profile/
│   │   ├── data/
│   │   ├── presentation/
│   │   └── widgets/
│   │
│   ├── providers/                  # AniList/Trakt connections
│   │   ├── data/
│   │   ├── presentation/
│   │   └── widgets/
│   │
│   └── onboarding/
│       ├── data/
│       ├── presentation/
│       └── widgets/
│
└── main.dart                       # Entry point
```

### Layer Responsibilities

| Layer | Location | Responsibility |
|-------|----------|----------------|
| **Presentation** | `features/*/presentation/` | Screens, controllers, UI state |
| **Widgets** | `features/*/widgets/` | Reusable feature-specific UI components |
| **Data** | `features/*/data/` | Repository, API calls, models |
| **Domain** | `features/*/domain/` | Business logic (optional, only when needed) |
| **Core** | `core/` | Shared infrastructure (DB, network, auth) |
| **App** | `app/` | App shell, routing, theming |

---

## 4. State Management

### Riverpod Architecture

Milo uses Riverpod 3 with code generation for type-safe, testable state management:

```
┌─────────────────────────────────────────────────────────────────────┐
│                      Provider Hierarchy                              │
│                                                                     │
│  ┌─────────────────────────────────────────────────────────────┐   │
│  │                    App-Level Providers                       │   │
│  │  ┌─────────────┐  ┌─────────────┐  ┌─────────────┐          │   │
│  │  │ authProvider│  │connectivity │  │ appDatabase │          │   │
│  │  │ (AsyncNot.) │  │  Provider   │  │  Provider   │          │   │
│  │  └─────────────┘  └─────────────┘  └─────────────┘          │   │
│  └─────────────────────────────────────────────────────────────┘   │
│                              │                                      │
│                              ▼                                      │
│  ┌─────────────────────────────────────────────────────────────┐   │
│  │                   Feature Providers                          │   │
│  │  ┌───────────────────────────────────────────────────────┐  │   │
│  │  │                      Chat                              │  │   │
│  │  │  ┌─────────────┐  ┌─────────────┐  ┌─────────────┐    │  │   │
│  │  │  │conversations│  │ messages    │  │ chatStream  │    │  │   │
│  │  │  │  Provider   │  │ Provider    │  │  Provider   │    │  │   │
│  │  │  │ (Async)     │  │ (family)    │  │ (Stream)    │    │  │   │
│  │  │  └─────────────┘  └─────────────┘  └─────────────┘    │  │   │
│  │  └───────────────────────────────────────────────────────┘  │   │
│  │  ┌───────────────────────────────────────────────────────┐  │   │
│  │  │                    Discover                            │  │   │
│  │  │  ┌─────────────┐  ┌─────────────┐                     │  │   │
│  │  │  │recommendations│ │ sections   │                     │  │   │
│  │  │  │  Provider   │  │  Provider   │                     │  │   │
│  │  │  └─────────────┘  └─────────────┘                     │  │   │
│  │  └───────────────────────────────────────────────────────┘  │   │
│  └─────────────────────────────────────────────────────────────┘   │
└─────────────────────────────────────────────────────────────────────┘
```

### Provider Patterns

**AsyncNotifier for Complex State:**

```dart
// Pattern: AsyncNotifier with loading/error/data states
@riverpod
class ConversationsController extends _$ConversationsController {
  @override
  Future<List<Conversation>> build() async {
    // Auto-dispose when no listeners
    ref.onDispose(() => _cleanup());
    
    // Watch dependencies
    final db = ref.watch(appDatabaseProvider);
    
    // Return cached-first, then refresh
    return db.conversationsDao.watchAll().first;
  }
  
  Future<void> refresh() async {
    state = const AsyncLoading();
    state = await AsyncValue.guard(() => _fetchFromApi());
  }
}
```

**StreamProvider for Real-Time Data:**

```dart
// Pattern: StreamProvider for SSE chat streaming
@riverpod
Stream<ChatEvent> chatStream(ChatStreamRef ref, String conversationId) {
  final sseClient = ref.watch(sseClientProvider);
  final authToken = ref.watch(authTokenProvider);
  
  ref.onDispose(() => sseClient.disconnect());
  
  return sseClient.connect(
    conversationId: conversationId,
    token: authToken,
  );
}
```

**Family Providers for Parameterized State:**

```dart
// Pattern: Family provider for per-conversation messages
@riverpod
Future<List<Message>> messages(
  MessagesRef ref,
  String conversationId,
) async {
  final db = ref.watch(appDatabaseProvider);
  
  // Watch local database for reactive updates
  return db.messagesDao.watchByConversation(conversationId).first;
}
```

### State Categories

| Category | Provider Type | Persistence |
|----------|---------------|-------------|
| Auth state | `AsyncNotifier` | Secure storage |
| Conversations | `AsyncNotifier` + `StreamProvider` | Drift |
| Messages | `FutureProvider.family` + stream | Drift |
| Active chat stream | `StreamProvider` | Memory only |
| User preferences | `AsyncNotifier` | Drift |
| Connectivity | `StreamProvider` | Memory only |
| Provider connections | `AsyncNotifier` | Drift |

### Caching Strategy

```
┌─────────────────────────────────────────────────────────────────────┐
│                     Cached-First Pattern                             │
│                                                                     │
│  1. UI requests data                                                │
│           │                                                         │
│           ▼                                                         │
│  2. Provider checks Drift cache                                     │
│           │                                                         │
│     ┌─────┴─────┐                                                  │
│     ▼           ▼                                                  │
│  Cache hit   Cache miss                                            │
│     │           │                                                  │
│     ▼           ▼                                                  │
│  Return      Fetch from API                                        │
│  cached         │                                                  │
│     │           ▼                                                  │
│     │       Store in Drift                                         │
│     │           │                                                  │
│     │           ▼                                                  │
│     └──────▶ Return data                                           │
│                 │                                                  │
│           ▼                                                         │
│  3. Background refresh (if stale)                                  │
│           │                                                         │
│           ▼                                                         │
│  4. Drift emits update → UI rebuilds                               │
└─────────────────────────────────────────────────────────────────────┘
```

---

## 5. Data Layer

### 5.1 Local Database (Drift)

**Schema Overview:**

```
┌─────────────────────────────────────────────────────────────────────┐
│                        Drift Schema                                  │
│                                                                     │
│  ┌─────────────────┐       ┌─────────────────┐                     │
│  │  conversations  │◄──────│    messages     │                     │
│  │                 │  1:N  │                 │                     │
│  │  - id (PK)      │       │  - id (PK)      │                     │
│  │  - remoteId     │       │  - conversationId│                    │
│  │  - title        │       │  - role         │                     │
│  │  - lastMessageAt│       │  - content      │                     │
│  │  - createdAt    │       │  - status       │                     │
│  │  - updatedAt    │       │  - createdAt    │                     │
│  └─────────────────┘       │  - syncState    │                     │
│                            └────────┬────────┘                     │
│                                     │ 1:N                          │
│                                     ▼                              │
│                            ┌─────────────────┐                     │
│                            │  message_cards  │                     │
│                            │                 │                     │
│                            │  - id (PK)      │                     │
│                            │  - messageId    │                     │
│                            │  - cardType     │                     │
│                            │  - payload (JSON)│                    │
│                            │  - sortOrder    │                     │
│                            └─────────────────┘                     │
│                                                                     │
│  ┌─────────────────┐       ┌─────────────────┐                     │
│  │  watch_history  │       │   preferences   │                     │
│  │                 │       │                 │                     │
│  │  - id (PK)      │       │  - id (PK)      │                     │
│  │  - unifiedTitleId│      │  - type         │                     │
│  │  - provider     │       │  - value        │                     │
│  │  - status       │       │  - confidence   │                     │
│  │  - rating       │       │  - source       │                     │
│  │  - watchedAt    │       │  - createdAt    │                     │
│  └─────────────────┘       └─────────────────┘                     │
│                                                                     │
│  ┌─────────────────┐       ┌─────────────────┐                     │
│  │provider_connections│    │  cached_titles  │                     │
│  │                 │       │                 │                     │
│  │  - id (PK)      │       │  - unifiedId(PK)│                     │
│  │  - provider     │       │  - name         │                     │
│  │  - username     │       │  - type         │                     │
│  │  - connectedAt  │       │  - posterUrl    │                     │
│  │  - lastSyncAt   │       │  - metadata(JSON)│                    │
│  └─────────────────┘       └─────────────────┘                     │
└─────────────────────────────────────────────────────────────────────┘
```

**Table Definitions Pattern:**

```dart
// Pattern: Drift table with JSON column
class Messages extends Table {
  TextColumn get id => text()();
  TextColumn get conversationId => text().references(Conversations, #id)();
  TextColumn get remoteId => text().nullable()();
  TextColumn get role => text()(); // 'user' | 'assistant'
  TextColumn get content => text()();
  IntColumn get status => intEnum<MessageStatus>()();
  IntColumn get syncState => intEnum<SyncState>()();
  DateTimeColumn get createdAt => dateTime()();
  DateTimeColumn get updatedAt => dateTime()();
  
  @override
  Set<Column> get primaryKey => {id};
  
  @override
  List<Set<Column>> get uniqueKeys => [{remoteId}];
}

// Pattern: Card type as separate table for flexibility
class MessageCards extends Table {
  TextColumn get id => text()();
  TextColumn get messageId => text().references(Messages, #id)();
  TextColumn get cardType => text()(); // 'recommendation' | 'graph_snippet'
  TextColumn get payload => text().map(const JsonConverter())();
  IntColumn get sortOrder => integer().withDefault(const Constant(0))();
  
  @override
  Set<Column> get primaryKey => {id};
}
```

**Reactive Query Patterns:**

```dart
// Pattern: DAO with reactive streams
@DriftAccessor(tables: [Messages, MessageCards])
class MessagesDao extends DatabaseAccessor<AppDatabase>
    with _$MessagesDaoMixin {
  
  MessagesDao(super.db);
  
  // Watch all messages for a conversation
  Stream<List<MessageWithCards>> watchByConversation(String conversationId) {
    final query = select(messages)
      .join([
        leftOuterJoin(messageCards, messageCards.messageId.equalsExp(messages.id))
      ])
      ..where(messages.conversationId.equals(conversationId))
      ..orderBy([OrderingTerm.asc(messages.createdAt)]);
    
    return query.watch().map(_groupMessagesWithCards);
  }
  
  // Insert with optimistic state
  Future<void> insertOptimistic(Message message) async {
    await into(messages).insert(
      message.copyWith(syncState: SyncState.pending),
      mode: InsertMode.insertOrReplace,
    );
  }
  
  // Update sync state after API response
  Future<void> markSynced(String localId, String remoteId) async {
    await (update(messages)..where((m) => m.id.equals(localId)))
      .write(MessagesCompanion(
        remoteId: Value(remoteId),
        syncState: const Value(SyncState.synced),
      ));
  }
}
```

### 5.2 Network Layer (Dio)

**API Client Setup:**

```
┌─────────────────────────────────────────────────────────────────────┐
│                      Dio Interceptor Chain                           │
│                                                                     │
│  Request ───▶ Auth ───▶ Logging ───▶ Server                        │
│                                         │                           │
│  Response ◀── Error ◀── Refresh ◀──────┘                           │
│                                                                     │
│  ┌─────────────────────────────────────────────────────────────┐   │
│  │                    Interceptors                              │   │
│  │                                                              │   │
│  │  1. AuthInterceptor                                          │   │
│  │     - Add Bearer token to requests                           │   │
│  │     - Skip for auth endpoints                                │   │
│  │                                                              │   │
│  │  2. RefreshInterceptor                                       │   │
│  │     - Catch 401 responses                                    │   │
│  │     - Refresh token with separate client                     │   │
│  │     - Retry original request                                 │   │
│  │     - Queue concurrent requests during refresh               │   │
│  │                                                              │   │
│  │  3. ErrorInterceptor                                         │   │
│  │     - Transform DioException to ApiException                 │   │
│  │     - Normalize error responses                              │   │
│  │                                                              │   │
│  │  4. LoggingInterceptor                                       │   │
│  │     - Log requests/responses (debug only)                    │   │
│  └─────────────────────────────────────────────────────────────┘   │
└─────────────────────────────────────────────────────────────────────┘
```

**Error Handling Pattern:**

```dart
// Pattern: Normalized API exceptions
sealed class ApiException implements Exception {
  String get message;
}

class UnauthorizedException extends ApiException {
  @override
  final String message = 'Session expired. Please sign in again.';
}

class NetworkException extends ApiException {
  @override
  final String message = 'No internet connection.';
}

class ServerException extends ApiException {
  @override
  final String message;
  final int statusCode;
  
  ServerException({required this.message, required this.statusCode});
}

class TimeoutException extends ApiException {
  @override
  final String message = 'Request timed out. Please try again.';
}

// Pattern: Error interceptor transforms Dio errors
class ErrorInterceptor extends Interceptor {
  @override
  void onError(DioException err, ErrorInterceptorHandler handler) {
    final apiException = switch (err.type) {
      DioExceptionType.connectionTimeout ||
      DioExceptionType.sendTimeout ||
      DioExceptionType.receiveTimeout => TimeoutException(),
      
      DioExceptionType.connectionError => NetworkException(),
      
      DioExceptionType.badResponse => _handleResponse(err.response),
      
      _ => ServerException(
        message: err.message ?? 'Unknown error',
        statusCode: 0,
      ),
    };
    
    handler.reject(DioException(
      requestOptions: err.requestOptions,
      error: apiException,
    ));
  }
  
  ApiException _handleResponse(Response? response) {
    return switch (response?.statusCode) {
      401 => UnauthorizedException(),
      >= 500 => ServerException(
        message: 'Server error. Please try again later.',
        statusCode: response!.statusCode!,
      ),
      _ => ServerException(
        message: response?.data?['error']?['message'] ?? 'Request failed',
        statusCode: response?.statusCode ?? 0,
      ),
    };
  }
}
```

---

## 6. Authentication

### Google OAuth Flow

```
┌─────────────────────────────────────────────────────────────────────┐
│                     Google Sign-In Flow                              │
│                                                                     │
│  ┌─────────────┐    ┌─────────────┐    ┌─────────────┐             │
│  │   Flutter   │    │   Google    │    │  Go Backend │             │
│  │     App     │    │   Servers   │    │             │             │
│  └──────┬──────┘    └──────┬──────┘    └──────┬──────┘             │
│         │                  │                  │                     │
│         │ 1. signIn()      │                  │                     │
│         │─────────────────▶│                  │                     │
│         │                  │                  │                     │
│         │ 2. Native OAuth  │                  │                     │
│         │◀────────────────▶│                  │                     │
│         │                  │                  │                     │
│         │ 3. ID Token      │                  │                     │
│         │◀─────────────────│                  │                     │
│         │                  │                  │                     │
│         │ 4. POST /auth/google {idToken}      │                     │
│         │─────────────────────────────────────▶                     │
│         │                  │                  │                     │
│         │                  │  5. Verify with  │                     │
│         │                  │◀─────────────────│                     │
│         │                  │                  │                     │
│         │ 6. {accessToken, refreshToken, user}│                     │
│         │◀─────────────────────────────────────                     │
│         │                  │                  │                     │
│         │ 7. Store securely│                  │                     │
│         │──────────┐       │                  │                     │
│         │          │       │                  │                     │
│         │◀─────────┘       │                  │                     │
└─────────────────────────────────────────────────────────────────────┘
```

### Auth State Model

```dart
// Pattern: Auth state with sealed class
@freezed
sealed class AuthState with _$AuthState {
  const factory AuthState.initial() = AuthInitial;
  const factory AuthState.loading() = AuthLoading;
  const factory AuthState.authenticated({
    required User user,
    required String accessToken,
  }) = Authenticated;
  const factory AuthState.unauthenticated() = Unauthenticated;
  const factory AuthState.error(String message) = AuthError;
}
```

### Session Restoration

```
┌─────────────────────────────────────────────────────────────────────┐
│                   App Launch Auth Flow                               │
│                                                                     │
│  1. App starts                                                      │
│         │                                                           │
│         ▼                                                           │
│  2. Check secure storage for refresh token                         │
│         │                                                           │
│     ┌───┴───┐                                                      │
│     ▼       ▼                                                      │
│  Found   Not found                                                 │
│     │       │                                                      │
│     ▼       │                                                      │
│  3. Refresh with backend                                           │
│     │       │                                                      │
│  ┌──┴──┐    │                                                      │
│  ▼     ▼    │                                                      │
│ Success Fail │                                                      │
│  │      │   │                                                      │
│  │      ▼   ▼                                                      │
│  │   4. Try Google signInSilently()                                │
│  │      │                                                          │
│  │   ┌──┴──┐                                                       │
│  │   ▼     ▼                                                       │
│  │ Success Fail                                                    │
│  │   │     │                                                       │
│  │   ▼     ▼                                                       │
│  │  Exchange Show login                                            │
│  │  ID token  screen                                               │
│  │   │                                                             │
│  └───┴───▶ Authenticated                                           │
└─────────────────────────────────────────────────────────────────────┘
```

### Token Storage

| Token | Storage | Notes |
|-------|---------|-------|
| Access Token | Memory + Secure Storage | Short-lived (15 min), loaded on app start |
| Refresh Token | Secure Storage only | Never exposed to UI layer |
| Google ID Token | Transient | Used only for initial exchange, not stored |

---

## 7. Real-Time Chat

### SSE Client Architecture

```
┌─────────────────────────────────────────────────────────────────────┐
│                       SSE Client Flow                                │
│                                                                     │
│  ┌─────────────────────────────────────────────────────────────┐   │
│  │                     SSEClient                                │   │
│  │                                                              │   │
│  │  State: disconnected | connecting | connected | reconnecting │   │
│  │                                                              │   │
│  │  ┌─────────────────────────────────────────────────────┐    │   │
│  │  │               HTTP Streaming Request                 │    │   │
│  │  │                                                      │    │   │
│  │  │  Headers:                                            │    │   │
│  │  │    Authorization: Bearer {token}                     │    │   │
│  │  │    Accept: text/event-stream                         │    │   │
│  │  │    Last-Event-ID: {lastEventId}                      │    │   │
│  │  └─────────────────────────────────────────────────────┘    │   │
│  │                          │                                   │   │
│  │                          ▼                                   │   │
│  │  ┌─────────────────────────────────────────────────────┐    │   │
│  │  │               Event Parser                           │    │   │
│  │  │                                                      │    │   │
│  │  │  - Buffer incoming bytes                             │    │   │
│  │  │  - Parse SSE format (event:, data:, id:)             │    │   │
│  │  │  - Emit typed ChatEvent objects                      │    │   │
│  │  └─────────────────────────────────────────────────────┘    │   │
│  │                          │                                   │   │
│  │                          ▼                                   │   │
│  │  ┌─────────────────────────────────────────────────────┐    │   │
│  │  │            Stream<ChatEvent>                         │    │   │
│  │  │                                                      │    │   │
│  │  │  - MessageStart(messageId)                           │    │   │
│  │  │  - Delta(content)                                    │    │   │
│  │  │  - Card(type, payload)                               │    │   │
│  │  │  - GraphSnippet(relationship, entities)              │    │   │
│  │  │  - MessageEnd(messageId, tokens)                     │    │   │
│  │  │  - Error(code, message)                              │    │   │
│  │  └─────────────────────────────────────────────────────┘    │   │
│  └─────────────────────────────────────────────────────────────┘   │
└─────────────────────────────────────────────────────────────────────┘
```

### Chat Event Types

```dart
// Pattern: Sealed class for SSE events
@freezed
sealed class ChatEvent with _$ChatEvent {
  const factory ChatEvent.messageStart({
    required String messageId,
  }) = MessageStart;
  
  const factory ChatEvent.delta({
    required String content,
  }) = Delta;
  
  const factory ChatEvent.card({
    required String type,
    required Map<String, dynamic> payload,
  }) = CardEvent;
  
  const factory ChatEvent.graphSnippet({
    required String relationship,
    required List<String> entities,
  }) = GraphSnippetEvent;
  
  const factory ChatEvent.messageEnd({
    required String messageId,
    required int tokensUsed,
  }) = MessageEnd;
  
  const factory ChatEvent.error({
    required String code,
    required String message,
  }) = ErrorEvent;
  
  const factory ChatEvent.disconnected() = Disconnected;
}
```

### Reconnection Strategy

```
┌─────────────────────────────────────────────────────────────────────┐
│                    Reconnection Flow                                 │
│                                                                     │
│  Connection lost                                                    │
│         │                                                           │
│         ▼                                                           │
│  Save state:                                                        │
│    - lastEventId                                                    │
│    - partialMessageContent                                          │
│    - messageId (if streaming)                                       │
│         │                                                           │
│         ▼                                                           │
│  ┌─────────────────────────────────────────────┐                   │
│  │          Exponential Backoff                 │                   │
│  │                                              │                   │
│  │  Attempt 1: wait 1s                          │                   │
│  │  Attempt 2: wait 2s                          │                   │
│  │  Attempt 3: wait 4s                          │                   │
│  │  Attempt 4: wait 8s                          │                   │
│  │  Attempt 5+: wait 15s (max)                  │                   │
│  │                                              │                   │
│  │  + Random jitter (0-500ms)                   │                   │
│  └─────────────────────────────────────────────┘                   │
│         │                                                           │
│         ▼                                                           │
│  Reconnect with Last-Event-ID header                               │
│         │                                                           │
│     ┌───┴───┐                                                      │
│     ▼       ▼                                                      │
│  Success  Fail                                                     │
│     │       │                                                      │
│     ▼       ▼                                                      │
│  Resume  Retry or                                                  │
│  stream  show error                                                │
└─────────────────────────────────────────────────────────────────────┘
```

### Background Handling

| App State | SSE Behavior | Data Handling |
|-----------|--------------|---------------|
| Foreground | Active connection | Stream events to UI |
| Background (brief) | Connection paused | Buffer partial state |
| Background (extended) | Connection closed | Persist to Drift |
| Terminated | N/A | Restore from Drift on next launch |
| Resumed | Reconnect | Fetch missed events via Last-Event-ID |

---

## 8. Chat UI Architecture

### Message List Structure

```
┌─────────────────────────────────────────────────────────────────────┐
│                   CustomScrollView Structure                         │
│                                                                     │
│  CustomScrollView                                                   │
│  │                                                                  │
│  ├── SliverPadding (top safe area)                                 │
│  │                                                                  │
│  ├── SliverList (messages)                                         │
│  │   │                                                              │
│  │   ├── DateSeparator ("Today")                                   │
│  │   │                                                              │
│  │   ├── MessageBubble (user)                                      │
│  │   │   └── Text content                                          │
│  │   │                                                              │
│  │   ├── MessageBubble (assistant)                                 │
│  │   │   ├── StreamingText (grows as content arrives)              │
│  │   │   ├── RecommendationCard                                    │
│  │   │   ├── RecommendationCard                                    │
│  │   │   └── GraphSnippet                                          │
│  │   │                                                              │
│  │   ├── MessageBubble (user)                                      │
│  │   │                                                              │
│  │   └── MessageBubble (assistant, streaming)                      │
│  │       ├── StreamingText + cursor                                │
│  │       └── TypingIndicator                                       │
│  │                                                                  │
│  └── SliverPadding (bottom, for input bar)                         │
│                                                                     │
│  ┌─────────────────────────────────────────────────────────────┐   │
│  │                      ChatInput                               │   │
│  │  [TextField                          ] [Send]                │   │
│  └─────────────────────────────────────────────────────────────┘   │
└─────────────────────────────────────────────────────────────────────┘
```

### Streaming Text Pattern

```dart
// Pattern: Streaming text with AnimatedSize
class StreamingText extends StatelessWidget {
  final String content;
  final bool isComplete;
  
  @override
  Widget build(BuildContext context) {
    return AnimatedSize(
      duration: const Duration(milliseconds: 100),
      alignment: Alignment.topLeft,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          // Markdown rendering that handles partial content
          MarkdownWidget(
            data: content,
            config: _streamingMarkdownConfig,
          ),
          
          // Typing cursor while streaming
          if (!isComplete)
            const BlinkingCursor(),
        ],
      ),
    );
  }
}
```

### Auto-Scroll Behavior

```
┌─────────────────────────────────────────────────────────────────────┐
│                    Auto-Scroll Logic                                 │
│                                                                     │
│  User scrolled up?                                                  │
│         │                                                           │
│     ┌───┴───┐                                                      │
│     ▼       ▼                                                      │
│    Yes      No (at bottom)                                         │
│     │       │                                                      │
│     ▼       ▼                                                      │
│  Show      Auto-scroll                                             │
│  "Jump to  on new                                                  │
│  latest"   content                                                 │
│  FAB                                                               │
│     │                                                              │
│     ▼                                                              │
│  User taps FAB                                                     │
│     │                                                              │
│     ▼                                                              │
│  Animate to bottom                                                 │
│  Hide FAB                                                          │
└─────────────────────────────────────────────────────────────────────┘
```

### Message Components

| Component | Content | Styling |
|-----------|---------|---------|
| `UserBubble` | Text only | Right-aligned, primary color background |
| `AssistantBubble` | Text + cards + snippets | Left-aligned, surface color |
| `RecommendationCard` | Poster, title, rationale, confidence | Card with image, inline in bubble |
| `GraphSnippet` | Relationship text | Subtle chip/badge styling |
| `DateSeparator` | Date label | Centered, muted text |
| `TypingIndicator` | Animated dots | Shows during initial streaming |

---

## 9. Provider OAuth

### OAuth Flow (AniList/Trakt)

```
┌─────────────────────────────────────────────────────────────────────┐
│                   Provider OAuth Flow                                │
│                                                                     │
│  ┌─────────────┐    ┌─────────────┐    ┌─────────────┐             │
│  │   Flutter   │    │  Go Backend │    │  Provider   │             │
│  │     App     │    │             │    │  (AniList)  │             │
│  └──────┬──────┘    └──────┬──────┘    └──────┬──────┘             │
│         │                  │                  │                     │
│         │ 1. GET /providers/anilist/auth-url  │                     │
│         │─────────────────▶│                  │                     │
│         │                  │                  │                     │
│         │ 2. {authUrl, state}                 │                     │
│         │◀─────────────────│                  │                     │
│         │                  │                  │                     │
│         │ 3. flutter_web_auth_2               │                     │
│         │  (Chrome Custom Tab)                │                     │
│         │─────────────────────────────────────▶                     │
│         │                  │                  │                     │
│         │ 4. User authorizes                  │                     │
│         │◀────────────────────────────────────│                     │
│         │                  │                  │                     │
│         │ 5. Redirect with code               │                     │
│         │◀─────────────────────────────────────                     │
│         │                  │                  │                     │
│         │ 6. POST /providers/anilist/callback │                     │
│         │     {code, state}                   │                     │
│         │─────────────────▶│                  │                     │
│         │                  │                  │                     │
│         │                  │ 7. Exchange code │                     │
│         │                  │─────────────────▶│                     │
│         │                  │                  │                     │
│         │                  │ 8. Tokens        │                     │
│         │                  │◀─────────────────│                     │
│         │                  │                  │                     │
│         │ 9. {connected: true, username}      │                     │
│         │◀─────────────────│                  │                     │
└─────────────────────────────────────────────────────────────────────┘
```

### Provider Connection State

```dart
// Pattern: Provider connection model
@freezed
class ProviderConnection with _$ProviderConnection {
  const factory ProviderConnection({
    required String provider, // 'anilist' | 'trakt'
    required String username,
    required DateTime connectedAt,
    DateTime? lastSyncAt,
    required SyncStatus syncStatus,
  }) = _ProviderConnection;
}

enum SyncStatus {
  idle,
  syncing,
  error,
}
```

---

## 10. Theming

### Design Philosophy

Milo's visual identity is **dark-first** and **cinematic** — not generic dark mode, but an intentional design language that feels premium and media-focused.

| Principle | Implementation |
|-----------|----------------|
| Dark-first | Dark theme is the only theme (no toggle) |
| Cinematic depth | Layered surfaces, not flat blacks |
| Electric accent | Blue as primary interaction color |
| Content focus | UI chrome recedes, media content pops |
| Subtle motion | Smooth transitions, no jarring animations |

### Color System

```
┌─────────────────────────────────────────────────────────────────────┐
│                       Color Palette                                  │
│                                                                     │
│  Backgrounds (Layered depth)                                        │
│  ┌─────────┬─────────┬─────────┬─────────┬─────────┐               │
│  │ Surface │ Surface │ Surface │ Surface │ Surface │               │
│  │   Dim   │  Base   │Container│ Bright  │  Tint   │               │
│  │ #070A0E │ #0B0F14 │ #111827 │ #1F2937 │ #374151 │               │
│  └─────────┴─────────┴─────────┴─────────┴─────────┘               │
│                                                                     │
│  Primary Accent (Electric Blue)                                     │
│  ┌─────────┬─────────┬─────────┬─────────┐                         │
│  │ Primary │ Primary │ Primary │ Primary │                         │
│  │  Dim    │  Base   │  Bright │Container│                         │
│  │ #1D4ED8 │ #3B82F6 │ #60A5FA │ #1E3A5F │                         │
│  └─────────┴─────────┴─────────┴─────────┘                         │
│                                                                     │
│  Text                                                               │
│  ┌─────────┬─────────┬─────────┬─────────┐                         │
│  │  Text   │  Text   │  Text   │  Text   │                         │
│  │ Primary │Secondary│ Tertiary│ Disabled│                         │
│  │ #F9FAFB │ #D1D5DB │ #9CA3AF │ #6B7280 │                         │
│  └─────────┴─────────┴─────────┴─────────┘                         │
│                                                                     │
│  Semantic                                                           │
│  ┌─────────┬─────────┬─────────┬─────────┐                         │
│  │  Error  │ Success │ Warning │  Info   │                         │
│  │ #EF4444 │ #22C55E │ #F59E0B │ #3B82F6 │                         │
│  └─────────┴─────────┴─────────┴─────────┘                         │
└─────────────────────────────────────────────────────────────────────┘
```

### Theme Configuration

```dart
// Pattern: Custom dark ColorScheme
final miloColorScheme = ColorScheme.dark(
  // Primary (Electric Blue)
  primary: const Color(0xFF3B82F6),
  onPrimary: const Color(0xFFFFFFFF),
  primaryContainer: const Color(0xFF1E3A5F),
  onPrimaryContainer: const Color(0xFFD6E4FF),
  
  // Secondary (Cool Slate)
  secondary: const Color(0xFF64748B),
  onSecondary: const Color(0xFFFFFFFF),
  secondaryContainer: const Color(0xFF334155),
  onSecondaryContainer: const Color(0xFFE2E8F0),
  
  // Surface (Layered Darks)
  surface: const Color(0xFF0B0F14),
  onSurface: const Color(0xFFF9FAFB),
  surfaceContainerLowest: const Color(0xFF070A0E),
  surfaceContainerLow: const Color(0xFF0B0F14),
  surfaceContainer: const Color(0xFF111827),
  surfaceContainerHigh: const Color(0xFF1F2937),
  surfaceContainerHighest: const Color(0xFF374151),
  
  // Disable surface tint for flat layers
  surfaceTint: Colors.transparent,
  
  // Error
  error: const Color(0xFFEF4444),
  onError: const Color(0xFFFFFFFF),
  
  // Outline
  outline: const Color(0xFF4B5563),
  outlineVariant: const Color(0xFF374151),
);

// Pattern: ThemeData with custom components
final miloTheme = ThemeData(
  useMaterial3: true,
  brightness: Brightness.dark,
  colorScheme: miloColorScheme,
  
  // Typography
  textTheme: GoogleFonts.interTextTheme(ThemeData.dark().textTheme),
  
  // Disable splash/ripple for cinematic feel
  splashFactory: NoSplash.splashFactory,
  
  // Component themes
  cardTheme: CardTheme(
    color: miloColorScheme.surfaceContainer,
    elevation: 0,
    shape: RoundedRectangleBorder(
      borderRadius: BorderRadius.circular(16),
      side: BorderSide(color: miloColorScheme.outlineVariant),
    ),
  ),
  
  inputDecorationTheme: InputDecorationTheme(
    filled: true,
    fillColor: miloColorScheme.surfaceContainerHigh,
    border: OutlineInputBorder(
      borderRadius: BorderRadius.circular(12),
      borderSide: BorderSide.none,
    ),
    focusedBorder: OutlineInputBorder(
      borderRadius: BorderRadius.circular(12),
      borderSide: BorderSide(color: miloColorScheme.primary),
    ),
  ),
  
  elevatedButtonTheme: ElevatedButtonThemeData(
    style: ElevatedButton.styleFrom(
      backgroundColor: miloColorScheme.primary,
      foregroundColor: miloColorScheme.onPrimary,
      shape: RoundedRectangleBorder(
        borderRadius: BorderRadius.circular(12),
      ),
      padding: const EdgeInsets.symmetric(horizontal: 24, vertical: 14),
    ),
  ),
);
```

### Typography Scale

| Style | Font | Weight | Size | Usage |
|-------|------|--------|------|-------|
| Display Large | Inter | 700 | 57 | — |
| Display Medium | Inter | 700 | 45 | — |
| Display Small | Inter | 700 | 36 | — |
| Headline Large | Inter | 600 | 32 | Screen titles |
| Headline Medium | Inter | 600 | 28 | Section headers |
| Headline Small | Inter | 600 | 24 | Card titles |
| Title Large | Inter | 500 | 22 | Dialog titles |
| Title Medium | Inter | 500 | 16 | List item titles |
| Title Small | Inter | 500 | 14 | Captions |
| Body Large | Inter | 400 | 16 | Primary body text |
| Body Medium | Inter | 400 | 14 | Secondary body text |
| Body Small | Inter | 400 | 12 | Tertiary text |
| Label Large | Inter | 500 | 14 | Buttons |
| Label Medium | Inter | 500 | 12 | Chips, badges |
| Label Small | Inter | 500 | 11 | Timestamps |

### Component Styling

| Component | Style |
|-----------|-------|
| **Cards** | `surfaceContainer` background, 16px radius, 1px `outlineVariant` border, no elevation |
| **Buttons (Primary)** | `primary` fill, white text, 12px radius |
| **Buttons (Secondary)** | Transparent, `primary` text, 1px `primary` border |
| **Text Fields** | `surfaceContainerHigh` fill, no border, 12px radius, `primary` focus ring |
| **Bottom Navigation** | `surface` background, `primary` active, `secondary` inactive |
| **Message Bubbles (User)** | `primaryContainer` background, right-aligned |
| **Message Bubbles (Assistant)** | `surfaceContainer` background, left-aligned |
| **Recommendation Cards** | Embedded in bubble, poster image, subtle shadow |

---

## 11. Offline & Sync

### Optimistic Updates

```
┌─────────────────────────────────────────────────────────────────────┐
│                   Optimistic Send Flow                               │
│                                                                     │
│  User sends message                                                 │
│         │                                                           │
│         ▼                                                           │
│  1. Generate local UUID                                             │
│         │                                                           │
│         ▼                                                           │
│  2. Insert to Drift with syncState = pending                        │
│         │                                                           │
│         ▼                                                           │
│  3. UI shows message immediately (optimistic)                       │
│         │                                                           │
│         ▼                                                           │
│  4. POST to API                                                     │
│         │                                                           │
│     ┌───┴───┐                                                      │
│     ▼       ▼                                                      │
│  Success  Fail                                                     │
│     │       │                                                      │
│     ▼       ▼                                                      │
│  Update   Mark as                                                  │
│  syncState failed,                                                 │
│  = synced show retry                                               │
│  + remoteId                                                        │
└─────────────────────────────────────────────────────────────────────┘
```

### Sync State Machine

```dart
enum SyncState {
  synced,     // Confirmed by server
  pending,    // Waiting to sync
  sending,    // Currently syncing
  failed,     // Sync failed, needs retry
}
```

### Conflict Resolution

| Scenario | Resolution |
|----------|------------|
| Local message, no network | Queue with `pending`, sync when online |
| Server has newer conversation | Merge, server wins for metadata |
| Message deleted on server | Soft delete locally, show "deleted" |
| Provider data conflict | Server is source of truth |

### Background Sync Strategy

| Trigger | Action |
|---------|--------|
| App launch | Fetch conversation updates since `lastSyncAt` |
| Network restored | Process pending queue, fetch updates |
| Pull-to-refresh | Full refresh of current screen data |
| Provider sync (manual) | User-triggered provider history sync |

---

## 12. Navigation

### Route Structure

```
┌─────────────────────────────────────────────────────────────────────┐
│                        Route Hierarchy                               │
│                                                                     │
│  /                                                                  │
│  ├── /onboarding                   (Onboarding flow)               │
│  │   ├── /onboarding/welcome                                       │
│  │   ├── /onboarding/taste         (Taste seeding questions)       │
│  │   ├── /onboarding/providers     (Connect AniList/Trakt)         │
│  │   └── /onboarding/complete                                      │
│  │                                                                  │
│  └── /home                          (Shell with bottom nav)        │
│      ├── /home/chat                 (Default tab)                  │
│      │   └── /home/chat/:id         (Specific conversation)        │
│      │                                                              │
│      ├── /home/discover                                            │
│      │   └── /home/discover/title/:id (Title detail → chat)        │
│      │                                                              │
│      └── /home/profile                                             │
│          ├── /home/profile/memory   (Taste memory viewer)          │
│          ├── /home/profile/providers                               │
│          │   ├── /home/profile/providers/anilist                   │
│          │   └── /home/profile/providers/trakt                     │
│          └── /home/profile/settings                                │
└─────────────────────────────────────────────────────────────────────┘
```

### Shell Route Pattern

```dart
// Pattern: ShellRoute for persistent bottom nav
GoRouter(
  routes: [
    // Onboarding (no bottom nav)
    GoRoute(
      path: '/onboarding',
      builder: (context, state) => const OnboardingShell(),
      routes: [
        GoRoute(path: 'welcome', ...),
        GoRoute(path: 'taste', ...),
        GoRoute(path: 'providers', ...),
        GoRoute(path: 'complete', ...),
      ],
    ),
    
    // Main app with bottom nav
    ShellRoute(
      builder: (context, state, child) => MainShell(child: child),
      routes: [
        GoRoute(
          path: '/home/chat',
          pageBuilder: (context, state) => NoTransitionPage(
            child: const ChatListScreen(),
          ),
          routes: [
            GoRoute(
              path: ':id',
              builder: (context, state) => ChatScreen(
                conversationId: state.pathParameters['id']!,
              ),
            ),
          ],
        ),
        GoRoute(
          path: '/home/discover',
          pageBuilder: ...,
        ),
        GoRoute(
          path: '/home/profile',
          pageBuilder: ...,
          routes: [...],
        ),
      ],
    ),
  ],
  
  // Redirect logic
  redirect: (context, state) {
    final isLoggedIn = /* check auth */;
    final isOnboarded = /* check onboarding complete */;
    
    if (!isLoggedIn) return '/onboarding/welcome';
    if (!isOnboarded) return '/onboarding/taste';
    if (state.uri.path == '/') return '/home/chat';
    return null;
  },
);
```

### Bottom Navigation

| Tab | Icon | Route | Badge |
|-----|------|-------|-------|
| Chat | `chat_bubble` | `/home/chat` | Unread count |
| Discover | `explore` | `/home/discover` | — |
| Profile | `person` | `/home/profile` | — |

### Deep Linking

| Link | Destination |
|------|-------------|
| `milo://chat/{id}` | Specific conversation |
| `milo://title/{id}` | Title detail → chat continuation |
| `milo://providers/connect` | Provider connection screen |

---

## Related Documents

- [ARCHITECTURE.md](./ARCHITECTURE.md) — System architecture overview
- [VECTOR_PIPELINE.md](./VECTOR_PIPELINE.md) — Embedding and search pipeline
- MILO.md — Product specification

---

*This document covers mobile architecture, patterns, and design decisions. Implementation details may evolve based on development learnings.*
