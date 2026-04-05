# Chat Screen Implementation

**Component:** `ChatScreen`  
**Location:** `lib/features/chat/presentation/chat_screen.dart`

---

## Overview

The Chat Screen is the **primary interface** of Milo. It presents a single, continuous conversation between the user and Milo. This is the home screen—users land here by default when opening the app.

### Key Characteristics

| Characteristic | Implementation |
|----------------|----------------|
| Default Tab | Chat is the home screen (center position in bottom nav) |
| First Message | Milo always speaks first with contextual greeting |
| Message Types | Text, recommendation cards, graph snippets |
| Scroll Direction | Reverse (newest messages at bottom, like iMessage) |
| Streaming | Real-time SSE word-level streaming with cursor |
| Offline | Full conversation history cached locally |

### Primary User Flows

```
┌─────────────────────────────────────────────────────────────┐
│                    Chat Screen Flows                         │
│                                                              │
│  App Launch → Chat Screen → Milo's greeting visible         │
│                                                              │
│  User types message → Send → Optimistic bubble → Stream     │
│      response → Cards appear → Auto-scroll                  │
│                                                              │
│  User scrolls up → New message arrives → Show indicator     │
│      → Tap indicator → Scroll to bottom                     │
│                                                              │
│  Tap recommendation card → Title detail sheet modal         │
│                                                              │
│  Tap graph snippet entity → Title detail sheet modal        │
└─────────────────────────────────────────────────────────────┘
```

---

## Design Specification Reference

- [SCREENS.md Section 4: Chat Tab](../../SCREENS.md#4-chat-tab) (lines 595-990)
- [DESIGN.md](../../../DESIGN.md) for design tokens
- [MOBILE.md Section 7: Real-Time Chat](../../../MOBILE.md#7-real-time-chat)
- [MOBILE.md Section 8: Chat UI Architecture](../../../MOBILE.md#8-chat-ui-architecture)

---

## Visual Layout

```
┌─────────────────────────────────────────────────────────────┐
│                      MiloTopBar                             │
│                        milo •                               │
├─────────────────────────────────────────────────────────────┤
│ ┌─────────────────────────────────────────────────────────┐ │
│ │                                                         │ │
│ │  [User bubble]                                          │ │
│ │                        Hey, what should I watch tonight?│ │
│ │                                                         │ │
│ │ [Milo bubble]                                           │ │
│ │ Based on your taste, here are some picks...            │ │
│ │                                                         │ │
│ │ ┌─────────────────────────────────────────────────┐     │ │
│ │ │ [Recommendation Card]                            │     │ │
│ │ │ [Poster] Vinland Saga                            │     │ │
│ │ │          2019 • Anime • 48 episodes              │     │ │
│ │ │          "Because you rated Monster 9/10"        │     │ │
│ │ └─────────────────────────────────────────────────┘     │ │
│ │                                                         │ │
│ │ ┌─────────────────────────────────────────────────┐     │ │
│ │ │ [Graph Snippet]                                  │     │ │
│ │ │ 🎬 Directed by Shinichiro Watanabe, who also    │     │ │
│ │ │    directed Cowboy Bebop which you rated 9/10   │     │ │
│ │ └─────────────────────────────────────────────────┘     │ │
│ │                                                         │ │
│ │  [User bubble]                                          │ │
│ │                                      Tell me more about │ │
│ │                                        Vinland Saga     │ │
│ │                                                         │ │
│ │ [Milo bubble - streaming]                              │ │
│ │ It's a historical drama about...|                       │ │
│ │                                                         │ │
│ └─────────────────────────────────────────────────────────┘ │
│                                                             │
│                    [New message ↓]                          │
│                  (indicator when scrolled up)               │
│                                                             │
├─────────────────────────────────────────────────────────────┤
│  ┌────────────────────────────────────────────┐ ┌────┐    │
│  │ Ask Milo anything...                       │ │Send│    │
│  └────────────────────────────────────────────┘ └────┘    │
│                   ChatInputBar                              │
└─────────────────────────────────────────────────────────────┘
```

---

## Widget Structure

### Component Hierarchy

```dart
ChatScreen (ConsumerStatefulWidget)
└── Scaffold
    ├── body: Column
    │   ├── Expanded (MessageList)
    │   │   └── CustomScrollView
    │   │       ├── SliverPadding (top: 16px)
    │   │       ├── SliverList (messages)
    │   │       │   └── ListView.builder(reverse: true)
    │   │       │       ├── DateSeparator (if new day)
    │   │       │       ├── UserMessageBubble
    │   │       │       │   └── Text (white text on primary blue)
    │   │       │       └── AssistantMessageBubble
    │   │       │           ├── StreamingText (markdown)
    │   │       │           │   ├── MarkdownWidget
    │   │       │           │   └── BlinkingCursor (if streaming)
    │   │       │           ├── RecommendationCard[]
    │   │       │           │   ├── Poster (70px width, 2:3 ratio)
    │   │       │           │   └── Content (title, metadata, rationale)
    │   │       │           └── GraphSnippet
    │   │       │               ├── Icon (relationship type)
    │   │       │               └── RichText (entities as tappable)
    │   │       └── SliverPadding (bottom: input bar height + 16px)
    │   │
    │   └── ChatInputBar (fixed at bottom)
    │       ├── Container (surface-container-low, top border)
    │       └── Row
    │           ├── Expanded (TextField)
    │           │   └── TextField (multi-line, expands)
    │           └── SendButton (IconButton)
    │               └── Icon (send arrow)
    │
    └── Stack (overlays)
        └── NewMessageIndicator (positioned, conditional)
            └── GestureDetector → scroll to bottom
```

---

## Data Models

### Core Models

```dart
// lib/features/chat/data/models/message.dart
import 'package:freezed_annotation/freezed_annotation.dart';

part 'message.freezed.dart';
part 'message.g.dart';

@freezed
class ChatMessage with _$ChatMessage {
  const factory ChatMessage({
    required String id,
    required String conversationId,
    required MessageRole role,
    required String content,
    required DateTime createdAt,
    @Default([]) List<RecommendationCard> cards,
    GraphSnippet? graphSnippet,
    @Default(MessageStatus.sent) MessageStatus status,
    @Default(SyncState.synced) SyncState syncState,
  }) = _ChatMessage;

  factory ChatMessage.fromJson(Map<String, dynamic> json) =>
      _$ChatMessageFromJson(json);
}

enum MessageRole {
  user,
  assistant;

  String toJson() => name;
  factory MessageRole.fromJson(String json) => values.byName(json);
}

enum MessageStatus {
  sending,   // Optimistic, not yet confirmed by server
  sent,      // Confirmed by server
  failed,    // Send failed
  streaming; // Assistant message currently streaming

  String toJson() => name;
  factory MessageStatus.fromJson(String json) => values.byName(json);
}

enum SyncState {
  pending, // Not yet synced to server
  synced,  // Confirmed on server
  failed;  // Sync failed

  String toJson() => name;
  factory SyncState.fromJson(String json) => values.byName(json);
}
```

```dart
// lib/features/chat/data/models/recommendation_card.dart
import 'package:freezed_annotation/freezed_annotation.dart';

part 'recommendation_card.freezed.dart';
part 'recommendation_card.g.dart';

@freezed
class RecommendationCard with _$RecommendationCard {
  const factory RecommendationCard({
    required String titleId,
    required String title,
    required String? posterUrl,
    required TitleMetadata metadata,
    required String rationale,
    required ConfidenceLevel confidence,
  }) = _RecommendationCard;

  factory RecommendationCard.fromJson(Map<String, dynamic> json) =>
      _$RecommendationCardFromJson(json);
}

@freezed
class TitleMetadata with _$TitleMetadata {
  const factory TitleMetadata({
    required int? year,
    required String type, // 'anime' | 'movie' | 'series'
    String? episodeCount,
    String? duration,
  }) = _TitleMetadata;

  factory TitleMetadata.fromJson(Map<String, dynamic> json) =>
      _$TitleMetadataFromJson(json);
}

enum ConfidenceLevel {
  high,
  medium,
  low;

  String get displayText => switch (this) {
        high => 'High match',
        medium => 'Good match',
        low => 'Worth exploring',
      };

  String toJson() => name;
  factory ConfidenceLevel.fromJson(String json) => values.byName(json);
}
```

```dart
// lib/features/chat/data/models/graph_snippet.dart
import 'package:freezed_annotation/freezed_annotation.dart';

part 'graph_snippet.freezed.dart';
part 'graph_snippet.g.dart';

@freezed
class GraphSnippet with _$GraphSnippet {
  const factory GraphSnippet({
    required RelationshipType type,
    required String text,
    required List<GraphEntity> entities,
  }) = _GraphSnippet;

  factory GraphSnippet.fromJson(Map<String, dynamic> json) =>
      _$GraphSnippetFromJson(json);
}

enum RelationshipType {
  director,
  actor,
  studio,
  theme,
  sequel;

  IconData get icon => switch (this) {
        director => Icons.movie,
        actor => Icons.person,
        studio => Icons.business,
        theme => Icons.tag,
        sequel => Icons.link,
      };

  String toJson() => name;
  factory RelationshipType.fromJson(String json) => values.byName(json);
}

@freezed
class GraphEntity with _$GraphEntity {
  const factory GraphEntity({
    required String id,
    required String name,
    required EntityType type,
  }) = _GraphEntity;

  factory GraphEntity.fromJson(Map<String, dynamic> json) =>
      _$GraphEntityFromJson(json);
}

enum EntityType {
  title,
  person,
  studio,
  theme;

  String toJson() => name;
  factory EntityType.fromJson(String json) => values.byName(json);
}
```

---

## State Management

### Chat State Provider

```dart
// lib/features/chat/presentation/chat_state.dart
import 'package:riverpod_annotation/riverpod_annotation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../data/chat_repository.dart';
import '../data/models/message.dart';
import '../../core/sse/sse_client.dart';

part 'chat_state.g.dart';

@riverpod
class ChatMessages extends _$ChatMessages {
  @override
  Future<List<ChatMessage>> build(String conversationId) async {
    // Watch database for reactive updates
    final repository = ref.watch(chatRepositoryProvider);
    
    // Auto-dispose SSE connection when no listeners
    ref.onDispose(() {
      final sseClient = ref.read(sseClientProvider);
      sseClient.disconnect();
    });

    // Return cached messages (offline-first)
    return repository.getMessages(conversationId);
  }

  /// Send a user message and handle streaming response
  Future<void> sendMessage(String content) async {
    final repository = ref.read(chatRepositoryProvider);
    final conversationId = this.conversationId;

    // Generate local ID for optimistic update
    final localId = _generateLocalId();
    final userMessage = ChatMessage(
      id: localId,
      conversationId: conversationId,
      role: MessageRole.user,
      content: content,
      createdAt: DateTime.now(),
      status: MessageStatus.sending,
      syncState: SyncState.pending,
    );

    // Optimistic update: add to local state immediately
    state = AsyncData([
      ...state.valueOrNull ?? [],
      userMessage,
    ]);

    // Persist to database
    await repository.insertMessage(userMessage);

    try {
      // Send to backend and get streaming response
      final sseClient = ref.read(sseClientProvider);
      await repository.sendMessage(conversationId, content);

      // Mark user message as sent
      await repository.updateMessageStatus(localId, MessageStatus.sent);

      // Listen to SSE stream for assistant response
      await _handleStreamingResponse(conversationId);
    } catch (e) {
      // Mark message as failed
      await repository.updateMessageStatus(localId, MessageStatus.failed);
      state = AsyncError(e, StackTrace.current);
    }
  }

  /// Retry a failed message
  Future<void> retryMessage(String messageId) async {
    final repository = ref.read(chatRepositoryProvider);
    final message = state.valueOrNull?.firstWhere((m) => m.id == messageId);
    
    if (message != null && message.status == MessageStatus.failed) {
      await sendMessage(message.content);
      await repository.deleteMessage(messageId);
    }
  }

  String _generateLocalId() => 'local_${DateTime.now().millisecondsSinceEpoch}';

  Future<void> _handleStreamingResponse(String conversationId) async {
    final sseClient = ref.read(sseClientProvider);
    final repository = ref.read(chatRepositoryProvider);

    String? currentMessageId;
    String accumulatedContent = '';
    List<RecommendationCard> accumulatedCards = [];
    GraphSnippet? graphSnippet;

    await for (final event in sseClient.stream) {
      event.when(
        messageStart: (messageId) {
          currentMessageId = messageId;
          accumulatedContent = '';
          accumulatedCards = [];
          graphSnippet = null;

          // Add empty assistant message to UI
          final assistantMessage = ChatMessage(
            id: messageId,
            conversationId: conversationId,
            role: MessageRole.assistant,
            content: '',
            createdAt: DateTime.now(),
            status: MessageStatus.streaming,
          );

          state = AsyncData([
            ...state.valueOrNull ?? [],
            assistantMessage,
          ]);
        },
        delta: (content) {
          if (currentMessageId == null) return;

          accumulatedContent += content;

          // Update UI with accumulated content
          state = AsyncData(
            state.valueOrNull!.map((m) {
              if (m.id == currentMessageId) {
                return m.copyWith(content: accumulatedContent);
              }
              return m;
            }).toList(),
          );
        },
        card: (type, payload) {
          if (currentMessageId == null) return;

          final card = RecommendationCard.fromJson(payload);
          accumulatedCards.add(card);

          // Update UI with card
          state = AsyncData(
            state.valueOrNull!.map((m) {
              if (m.id == currentMessageId) {
                return m.copyWith(cards: accumulatedCards);
              }
              return m;
            }).toList(),
          );
        },
        graphSnippet: (relationship, entities) {
          if (currentMessageId == null) return;

          graphSnippet = GraphSnippet.fromJson({
            'type': relationship,
            'text': '', // Filled by backend
            'entities': entities,
          });

          // Update UI with graph snippet
          state = AsyncData(
            state.valueOrNull!.map((m) {
              if (m.id == currentMessageId) {
                return m.copyWith(graphSnippet: graphSnippet);
              }
              return m;
            }).toList(),
          );
        },
        messageEnd: (messageId, tokensUsed) async {
          if (currentMessageId == null) return;

          // Mark message as complete
          state = AsyncData(
            state.valueOrNull!.map((m) {
              if (m.id == messageId) {
                return m.copyWith(status: MessageStatus.sent);
              }
              return m;
            }).toList(),
          );

          // Persist complete message to database
          final completeMessage = state.valueOrNull!
              .firstWhere((m) => m.id == messageId);
          await repository.insertMessage(completeMessage);

          currentMessageId = null;
        },
        error: (code, message) {
          state = AsyncError(Exception(message), StackTrace.current);
        },
        disconnected: () {
          // SSE reconnection handled by SSEClient
        },
      );
    }
  }
}

/// Current streaming state
@riverpod
bool isStreaming(IsStreamingRef ref, String conversationId) {
  final messages = ref.watch(chatMessagesProvider(conversationId));
  
  return messages.valueOrNull?.any(
    (m) => m.status == MessageStatus.streaming,
  ) ?? false;
}
```

---

## Screen Implementation

### ChatScreen Widget

```dart
// lib/features/chat/presentation/chat_screen.dart
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import 'chat_state.dart';
import '../widgets/message_list.dart';
import '../widgets/chat_input_bar.dart';
import '../widgets/new_message_indicator.dart';
import '../../app/theme/colors.dart';

class ChatScreen extends ConsumerStatefulWidget {
  const ChatScreen({super.key});

  @override
  ConsumerState<ChatScreen> createState() => _ChatScreenState();
}

class _ChatScreenState extends ConsumerState<ChatScreen>
    with AutomaticKeepAliveClientMixin {
  
  /// Keep state alive when switching tabs
  @override
  bool get wantKeepAlive => true;

  final ScrollController _scrollController = ScrollController();
  final String _conversationId = 'default'; // TODO: Get from provider
  bool _showNewMessageIndicator = false;
  bool _isAtBottom = true;

  @override
  void initState() {
    super.initState();
    _scrollController.addListener(_onScroll);
    
    // Auto-scroll to bottom on new message (if at bottom)
    ref.listenManual(
      chatMessagesProvider(_conversationId),
      (previous, next) {
        if (_isAtBottom && next.hasValue) {
          _scrollToBottom();
        } else if (!_isAtBottom && next.hasValue) {
          setState(() => _showNewMessageIndicator = true);
        }
      },
    );
  }

  @override
  void dispose() {
    _scrollController.dispose();
    super.dispose();
  }

  void _onScroll() {
    // Check if at bottom (within 100px)
    final isAtBottom = _scrollController.hasClients &&
        _scrollController.offset <= 100;

    if (isAtBottom != _isAtBottom) {
      setState(() {
        _isAtBottom = isAtBottom;
        if (isAtBottom) _showNewMessageIndicator = false;
      });
    }
  }

  void _scrollToBottom({bool animated = true}) {
    if (!_scrollController.hasClients) return;

    if (animated) {
      _scrollController.animateTo(
        0, // Reverse scroll: 0 is bottom
        duration: const Duration(milliseconds: 300),
        curve: Curves.easeOut,
      );
    } else {
      _scrollController.jumpTo(0);
    }
  }

  Future<void> _handleSendMessage(String content) async {
    if (content.trim().isEmpty) return;

    await ref
        .read(chatMessagesProvider(_conversationId).notifier)
        .sendMessage(content);

    // Scroll to bottom to show new message
    _scrollToBottom();
  }

  @override
  Widget build(BuildContext context) {
    super.build(context); // Required for AutomaticKeepAliveClientMixin

    final messagesAsync = ref.watch(chatMessagesProvider(_conversationId));
    final isStreaming = ref.watch(isStreamingProvider(_conversationId));

    return Scaffold(
      backgroundColor: MiloColors.surface,
      // Keyboard lifts input bar
      resizeToAvoidBottomInset: true,
      body: Column(
        children: [
          // Message list
          Expanded(
            child: Stack(
              children: [
                messagesAsync.when(
                  data: (messages) => MessageList(
                    messages: messages,
                    scrollController: _scrollController,
                    conversationId: _conversationId,
                  ),
                  loading: () => const Center(
                    child: CircularProgressIndicator(
                      color: MiloColors.primary,
                    ),
                  ),
                  error: (error, stack) => Center(
                    child: Column(
                      mainAxisAlignment: MainAxisAlignment.center,
                      children: [
                        Text(
                          'Failed to load messages',
                          style: TextStyle(
                            color: MiloColors.onSurfaceVariant,
                            fontSize: 15,
                          ),
                        ),
                        const SizedBox(height: 8),
                        TextButton(
                          onPressed: () => ref.invalidate(
                            chatMessagesProvider(_conversationId),
                          ),
                          child: const Text('Retry'),
                        ),
                      ],
                    ),
                  ),
                ),

                // "New message" indicator when scrolled up
                if (_showNewMessageIndicator)
                  NewMessageIndicator(
                    onTap: () {
                      setState(() => _showNewMessageIndicator = false);
                      _scrollToBottom();
                    },
                  ),
              ],
            ),
          ),

          // Input bar
          ChatInputBar(
            onSendMessage: _handleSendMessage,
            isEnabled: !isStreaming,
          ),
        ],
      ),
    );
  }
}
```

---

## Component Implementations

### MessageList Widget

```dart
// lib/features/chat/widgets/message_list.dart
import 'package:flutter/material.dart';
import 'package:intl/intl.dart';

import '../data/models/message.dart';
import 'user_message_bubble.dart';
import 'assistant_message_bubble.dart';
import 'date_separator.dart';

class MessageList extends StatelessWidget {
  const MessageList({
    super.key,
    required this.messages,
    required this.scrollController,
    required this.conversationId,
  });

  final List<ChatMessage> messages;
  final ScrollController scrollController;
  final String conversationId;

  @override
  Widget build(BuildContext context) {
    return CustomScrollView(
      controller: scrollController,
      // Reverse: newest at bottom
      reverse: true,
      // Physics: bouncing on iOS, default on Android
      physics: const BouncingScrollPhysics(),
      slivers: [
        // Bottom padding (for input bar)
        const SliverPadding(
          padding: EdgeInsets.only(bottom: 72), // Input bar height + margin
        ),

        // Messages
        SliverList(
          delegate: SliverChildBuilderDelegate(
            (context, index) {
              // Reverse index (newest first in reversed list)
              final reverseIndex = messages.length - 1 - index;
              final message = messages[reverseIndex];
              final previousMessage = reverseIndex > 0
                  ? messages[reverseIndex - 1]
                  : null;

              final showDateSeparator = _shouldShowDateSeparator(
                message,
                previousMessage,
              );

              return Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  if (showDateSeparator)
                    DateSeparator(date: message.createdAt),

                  // Message bubble
                  Padding(
                    padding: const EdgeInsets.symmetric(
                      horizontal: 16,
                      vertical: 4,
                    ),
                    child: message.role == MessageRole.user
                        ? UserMessageBubble(message: message)
                        : AssistantMessageBubble(message: message),
                  ),
                ],
              );
            },
            childCount: messages.length,
          ),
        ),

        // Top padding
        const SliverPadding(
          padding: EdgeInsets.only(top: 16),
        ),
      ],
    );
  }

  bool _shouldShowDateSeparator(
    ChatMessage message,
    ChatMessage? previousMessage,
  ) {
    if (previousMessage == null) return true;

    final currentDate = DateFormat('yyyy-MM-dd').format(message.createdAt);
    final previousDate = DateFormat('yyyy-MM-dd').format(
      previousMessage.createdAt,
    );

    return currentDate != previousDate;
  }
}
```

### UserMessageBubble Widget

```dart
// lib/features/chat/widgets/user_message_bubble.dart
import 'package:flutter/material.dart';

import '../data/models/message.dart';
import '../../app/theme/colors.dart';
import '../../app/theme/typography.dart';

class UserMessageBubble extends StatefulWidget {
  const UserMessageBubble({
    super.key,
    required this.message,
  });

  final ChatMessage message;

  @override
  State<UserMessageBubble> createState() => _UserMessageBubbleState();
}

class _UserMessageBubbleState extends State<UserMessageBubble> {
  bool _showTimestamp = false;

  @override
  Widget build(BuildContext context) {
    return Align(
      alignment: Alignment.centerRight,
      child: GestureDetector(
        onTap: () => setState(() => _showTimestamp = !_showTimestamp),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.end,
          children: [
            // Bubble
            ConstrainedBox(
              constraints: BoxConstraints(
                maxWidth: MediaQuery.of(context).size.width * 0.82,
              ),
              child: Container(
                decoration: BoxDecoration(
                  color: MiloColors.primary,
                  borderRadius: BorderRadius.circular(18),
                ),
                padding: const EdgeInsets.symmetric(
                  horizontal: 12,
                  vertical: 10,
                ),
                child: Row(
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    Flexible(
                      child: Text(
                        widget.message.content,
                        style: MiloTypography.bodyMedium.copyWith(
                          color: Colors.white,
                          height: 1.4,
                        ),
                      ),
                    ),

                    // Status indicator
                    if (widget.message.status == MessageStatus.sending)
                      Padding(
                        padding: const EdgeInsets.only(left: 8),
                        child: SizedBox(
                          width: 12,
                          height: 12,
                          child: CircularProgressIndicator(
                            strokeWidth: 2,
                            valueColor: AlwaysStoppedAnimation(
                              Colors.white.withOpacity(0.7),
                            ),
                          ),
                        ),
                      ),

                    if (widget.message.status == MessageStatus.failed)
                      Padding(
                        padding: const EdgeInsets.only(left: 8),
                        child: Icon(
                          Icons.error_outline,
                          size: 16,
                          color: Colors.white.withOpacity(0.7),
                        ),
                      ),
                  ],
                ),
              ),
            ),

            // Timestamp (shown on tap)
            if (_showTimestamp)
              Padding(
                padding: const EdgeInsets.only(top: 4, right: 12),
                child: Text(
                  _formatTimestamp(widget.message.createdAt),
                  style: MiloTypography.labelSmall.copyWith(
                    color: MiloColors.onSurfaceVariant.withOpacity(0.6),
                  ),
                ),
              ),
          ],
        ),
      ),
    );
  }

  String _formatTimestamp(DateTime dateTime) {
    final now = DateTime.now();
    final difference = now.difference(dateTime);

    if (difference.inDays == 0) {
      return DateFormat('h:mm a').format(dateTime);
    } else if (difference.inDays == 1) {
      return 'Yesterday, ${DateFormat('h:mm a').format(dateTime)}';
    } else {
      return DateFormat('MMM d, h:mm a').format(dateTime);
    }
  }
}
```

### AssistantMessageBubble Widget

```dart
// lib/features/chat/widgets/assistant_message_bubble.dart
import 'package:flutter/material.dart';

import '../data/models/message.dart';
import '../../app/theme/colors.dart';
import 'streaming_text.dart';
import 'recommendation_card.dart';
import 'graph_snippet.dart';

class AssistantMessageBubble extends StatelessWidget {
  const AssistantMessageBubble({
    super.key,
    required this.message,
  });

  final ChatMessage message;

  @override
  Widget build(BuildContext context) {
    final isStreaming = message.status == MessageStatus.streaming;

    return Align(
      alignment: Alignment.centerLeft,
      child: ConstrainedBox(
        constraints: BoxConstraints(
          maxWidth: MediaQuery.of(context).size.width * 0.82,
        ),
        child: Container(
          decoration: BoxDecoration(
            color: MiloColors.surfaceContainerHigh,
            borderRadius: BorderRadius.circular(18),
          ),
          padding: const EdgeInsets.symmetric(
            horizontal: 12,
            vertical: 10,
          ),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              // Text content
              if (message.content.isNotEmpty)
                StreamingText(
                  content: message.content,
                  isStreaming: isStreaming,
                ),

              // Recommendation cards
              if (message.cards.isNotEmpty) ...[
                if (message.content.isNotEmpty) const SizedBox(height: 12),
                ...message.cards.map((card) => Padding(
                      padding: const EdgeInsets.only(bottom: 8),
                      child: RecommendationCardWidget(card: card),
                    )),
              ],

              // Graph snippet
              if (message.graphSnippet != null) ...[
                if (message.content.isNotEmpty || message.cards.isNotEmpty)
                  const SizedBox(height: 12),
                GraphSnippetWidget(snippet: message.graphSnippet!),
              ],
            ],
          ),
        ),
      ),
    );
  }
}
```

### StreamingText Widget

```dart
// lib/features/chat/widgets/streaming_text.dart
import 'package:flutter/material.dart';
import 'package:markdown_widget/markdown_widget.dart';

import '../../app/theme/colors.dart';
import '../../app/theme/typography.dart';

class StreamingText extends StatelessWidget {
  const StreamingText({
    super.key,
    required this.content,
    required this.isStreaming,
  });

  final String content;
  final bool isStreaming;

  @override
  Widget build(BuildContext context) {
    return AnimatedSize(
      duration: const Duration(milliseconds: 100),
      alignment: Alignment.topLeft,
      curve: Curves.easeOut,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          // Markdown content
          MarkdownWidget(
            data: content,
            config: MarkdownConfig(
              configs: [
                // Paragraph
                PConfig(
                  textStyle: MiloTypography.bodyMedium.copyWith(
                    color: MiloColors.onSurface,
                    height: 1.4,
                  ),
                ),
                // Bold
                StrongConfig(
                  textStyle: MiloTypography.bodyMedium.copyWith(
                    color: MiloColors.onSurface,
                    fontWeight: FontWeight.w600,
                  ),
                ),
                // Italic
                EmConfig(
                  textStyle: MiloTypography.bodyMedium.copyWith(
                    color: MiloColors.onSurface,
                    fontStyle: FontStyle.italic,
                  ),
                ),
                // Code
                CodeConfig(
                  style: MiloTypography.bodyMedium.copyWith(
                    color: MiloColors.onSurface,
                    fontFamily: 'monospace',
                    backgroundColor: MiloColors.surfaceContainerLow,
                  ),
                ),
                // Links
                LinkConfig(
                  style: MiloTypography.bodyMedium.copyWith(
                    color: MiloColors.primary,
                    decoration: TextDecoration.underline,
                  ),
                ),
              ],
            ),
          ),

          // Blinking cursor while streaming
          if (isStreaming) const BlinkingCursor(),
        ],
      ),
    );
  }
}

class BlinkingCursor extends StatefulWidget {
  const BlinkingCursor({super.key});

  @override
  State<BlinkingCursor> createState() => _BlinkingCursorState();
}

class _BlinkingCursorState extends State<BlinkingCursor>
    with SingleTickerProviderStateMixin {
  late AnimationController _controller;
  late Animation<double> _animation;

  @override
  void initState() {
    super.initState();
    _controller = AnimationController(
      duration: const Duration(milliseconds: 500),
      vsync: this,
    )..repeat(reverse: true);

    _animation = Tween<double>(begin: 0.0, end: 1.0).animate(_controller);
  }

  @override
  void dispose() {
    _controller.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    return FadeTransition(
      opacity: _animation,
      child: Container(
        margin: const EdgeInsets.only(left: 2, top: 2),
        width: 2,
        height: 16,
        color: MiloColors.primary,
      ),
    );
  }
}
```

### RecommendationCard Widget

```dart
// lib/features/chat/widgets/recommendation_card.dart
import 'package:flutter/material.dart';
import 'package:cached_network_image/cached_network_image.dart';
import 'package:go_router/go_router.dart';

import '../data/models/recommendation_card.dart';
import '../../app/theme/colors.dart';
import '../../app/theme/typography.dart';

class RecommendationCardWidget extends StatelessWidget {
  const RecommendationCardWidget({
    super.key,
    required this.card,
  });

  final RecommendationCard card;

  @override
  Widget build(BuildContext context) {
    return GestureDetector(
      onTap: () => context.push('/home/discover/title/${card.titleId}'),
      child: Container(
        constraints: const BoxConstraints(minHeight: 100),
        decoration: BoxDecoration(
          color: MiloColors.surfaceContainerLow.withOpacity(0.5),
          borderRadius: BorderRadius.circular(12),
        ),
        child: Row(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            // Poster
            ClipRRect(
              borderRadius: const BorderRadius.only(
                topLeft: Radius.circular(12),
                bottomLeft: Radius.circular(12),
              ),
              child: card.posterUrl != null
                  ? CachedNetworkImage(
                      imageUrl: card.posterUrl!,
                      width: 70,
                      height: 105, // 2:3 ratio
                      fit: BoxFit.cover,
                      placeholder: (context, url) => Container(
                        width: 70,
                        height: 105,
                        color: MiloColors.surfaceContainerHighest,
                        child: Icon(
                          Icons.movie,
                          color: MiloColors.onSurfaceVariant.withOpacity(0.3),
                        ),
                      ),
                      errorWidget: (context, url, error) => Container(
                        width: 70,
                        height: 105,
                        color: MiloColors.surfaceContainerHighest,
                        child: Icon(
                          Icons.broken_image,
                          color: MiloColors.onSurfaceVariant.withOpacity(0.3),
                        ),
                      ),
                    )
                  : Container(
                      width: 70,
                      height: 105,
                      color: MiloColors.surfaceContainerHighest,
                      child: Icon(
                        Icons.movie,
                        color: MiloColors.onSurfaceVariant.withOpacity(0.3),
                      ),
                    ),
            ),

            // Content
            Expanded(
              child: Padding(
                padding: const EdgeInsets.all(12),
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    // Title
                    Text(
                      card.title,
                      style: MiloTypography.titleMedium.copyWith(
                        color: MiloColors.onSurface,
                      ),
                      maxLines: 2,
                      overflow: TextOverflow.ellipsis,
                    ),

                    const SizedBox(height: 4),

                    // Metadata
                    Text(
                      _formatMetadata(card.metadata),
                      style: MiloTypography.labelMedium.copyWith(
                        color: MiloColors.onSurfaceVariant,
                      ),
                    ),

                    const SizedBox(height: 8),

                    // Rationale
                    Text(
                      card.rationale,
                      style: MiloTypography.bodySmall.copyWith(
                        color: MiloColors.onSurfaceVariant,
                        fontStyle: FontStyle.italic,
                      ),
                      maxLines: 2,
                      overflow: TextOverflow.ellipsis,
                    ),

                    const SizedBox(height: 4),

                    // Confidence
                    Text(
                      card.confidence.displayText,
                      style: MiloTypography.labelSmall.copyWith(
                        color: card.confidence == ConfidenceLevel.high
                            ? MiloColors.primary
                            : MiloColors.onSurfaceVariant.withOpacity(
                                card.confidence == ConfidenceLevel.low
                                    ? 0.6
                                    : 1.0,
                              ),
                        fontWeight: FontWeight.w500,
                      ),
                    ),
                  ],
                ),
              ),
            ),
          ],
        ),
      ),
    );
  }

  String _formatMetadata(TitleMetadata metadata) {
    final parts = <String>[];

    if (metadata.year != null) parts.add(metadata.year.toString());
    parts.add(metadata.type);
    if (metadata.episodeCount != null) {
      parts.add('${metadata.episodeCount} episodes');
    }
    if (metadata.duration != null) parts.add(metadata.duration!);

    return parts.join(' • ');
  }
}
```

### GraphSnippet Widget

```dart
// lib/features/chat/widgets/graph_snippet.dart
import 'package:flutter/material.dart';
import 'package:go_router/go_router.dart';

import '../data/models/graph_snippet.dart';
import '../../app/theme/colors.dart';
import '../../app/theme/typography.dart';

class GraphSnippetWidget extends StatelessWidget {
  const GraphSnippetWidget({
    super.key,
    required this.snippet,
  });

  final GraphSnippet snippet;

  @override
  Widget build(BuildContext context) {
    return Container(
      width: double.infinity,
      decoration: BoxDecoration(
        color: MiloColors.surfaceContainerLow.withOpacity(0.5),
        borderRadius: BorderRadius.circular(12),
      ),
      padding: const EdgeInsets.all(12),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          // Icon
          Icon(
            snippet.type.icon,
            size: 20,
            color: MiloColors.onSurfaceVariant,
          ),

          const SizedBox(width: 12),

          // Text with tappable entities
          Expanded(
            child: _buildRichText(context),
          ),
        ],
      ),
    );
  }

  Widget _buildRichText(BuildContext context) {
    return RichText(
      text: TextSpan(
        style: MiloTypography.bodySmall.copyWith(
          color: MiloColors.onSurfaceVariant,
          height: 1.4,
        ),
        children: _buildTextSpans(context),
      ),
    );
  }

  List<InlineSpan> _buildTextSpans(BuildContext context) {
    final spans = <InlineSpan>[];
    final text = snippet.text;
    var currentIndex = 0;

    for (final entity in snippet.entities) {
      // Find entity name in text
      final entityIndex = text.indexOf(entity.name, currentIndex);
      if (entityIndex == -1) continue;

      // Add text before entity
      if (entityIndex > currentIndex) {
        spans.add(TextSpan(
          text: text.substring(currentIndex, entityIndex),
        ));
      }

      // Add entity as tappable span
      spans.add(
        WidgetSpan(
          child: GestureDetector(
            onTap: entity.type == EntityType.title
                ? () => context.push('/home/discover/title/${entity.id}')
                : null,
            child: Text(
              entity.name,
              style: MiloTypography.bodySmall.copyWith(
                color: MiloColors.primary,
                fontWeight: FontWeight.w600,
              ),
            ),
          ),
        ),
      );

      currentIndex = entityIndex + entity.name.length;
    }

    // Add remaining text
    if (currentIndex < text.length) {
      spans.add(TextSpan(
        text: text.substring(currentIndex),
      ));
    }

    return spans;
  }
}
```

### ChatInputBar Widget

```dart
// lib/features/chat/widgets/chat_input_bar.dart
import 'package:flutter/material.dart';

import '../../app/theme/colors.dart';
import '../../app/theme/typography.dart';

class ChatInputBar extends StatefulWidget {
  const ChatInputBar({
    super.key,
    required this.onSendMessage,
    this.isEnabled = true,
  });

  final void Function(String content) onSendMessage;
  final bool isEnabled;

  @override
  State<ChatInputBar> createState() => _ChatInputBarState();
}

class _ChatInputBarState extends State<ChatInputBar> {
  final TextEditingController _controller = TextEditingController();
  final FocusNode _focusNode = FocusNode();
  bool _hasText = false;

  @override
  void initState() {
    super.initState();
    _controller.addListener(_onTextChanged);
  }

  @override
  void dispose() {
    _controller.dispose();
    _focusNode.dispose();
    super.dispose();
  }

  void _onTextChanged() {
    final hasText = _controller.text.trim().isNotEmpty;
    if (hasText != _hasText) {
      setState(() => _hasText = hasText);
    }
  }

  void _handleSend() {
    if (!_hasText || !widget.isEnabled) return;

    final content = _controller.text.trim();
    widget.onSendMessage(content);
    _controller.clear();

    // Keep keyboard open
    _focusNode.requestFocus();
  }

  @override
  Widget build(BuildContext context) {
    return Container(
      decoration: BoxDecoration(
        color: MiloColors.surfaceContainerLow,
        border: Border(
          top: BorderSide(
            color: MiloColors.outlineVariant.withOpacity(0.1),
            width: 1,
          ),
        ),
      ),
      padding: EdgeInsets.only(
        left: 8,
        right: 8,
        top: 8,
        bottom: 8 + MediaQuery.of(context).padding.bottom,
      ),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.end,
        children: [
          // Text field
          Expanded(
            child: Container(
              decoration: BoxDecoration(
                color: MiloColors.surfaceContainerHigh,
                borderRadius: BorderRadius.circular(24),
              ),
              padding: const EdgeInsets.symmetric(horizontal: 16),
              child: TextField(
                controller: _controller,
                focusNode: _focusNode,
                enabled: widget.isEnabled,
                maxLines: 5,
                minLines: 1,
                textCapitalization: TextCapitalization.sentences,
                style: MiloTypography.bodyMedium.copyWith(
                  color: MiloColors.onSurface,
                ),
                decoration: InputDecoration(
                  hintText: 'Ask Milo anything...',
                  hintStyle: MiloTypography.bodyMedium.copyWith(
                    color: MiloColors.onSurfaceVariant.withOpacity(0.4),
                  ),
                  border: InputBorder.none,
                  contentPadding: const EdgeInsets.symmetric(vertical: 12),
                ),
                onSubmitted: (_) => _handleSend(),
              ),
            ),
          ),

          const SizedBox(width: 8),

          // Send button
          AnimatedOpacity(
            opacity: _hasText && widget.isEnabled ? 1.0 : 0.3,
            duration: const Duration(milliseconds: 150),
            child: GestureDetector(
              onTap: _handleSend,
              child: Container(
                width: 40,
                height: 40,
                decoration: BoxDecoration(
                  color: MiloColors.primary,
                  shape: BoxShape.circle,
                ),
                child: Icon(
                  Icons.arrow_upward,
                  size: 20,
                  color: Colors.white,
                ),
              ),
            ),
          ),
        ],
      ),
    );
  }
}
```

### NewMessageIndicator Widget

```dart
// lib/features/chat/widgets/new_message_indicator.dart
import 'package:flutter/material.dart';

import '../../app/theme/colors.dart';
import '../../app/theme/typography.dart';

class NewMessageIndicator extends StatelessWidget {
  const NewMessageIndicator({
    super.key,
    required this.onTap,
  });

  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    return Positioned(
      bottom: 88, // Above input bar (56px) + margin
      left: 0,
      right: 0,
      child: Center(
        child: GestureDetector(
          onTap: onTap,
          child: Container(
            padding: const EdgeInsets.symmetric(
              horizontal: 16,
              vertical: 8,
            ),
            decoration: BoxDecoration(
              color: MiloColors.surfaceContainerHigh,
              borderRadius: BorderRadius.circular(20),
              boxShadow: [
                BoxShadow(
                  color: Colors.black.withOpacity(0.2),
                  blurRadius: 8,
                  offset: const Offset(0, 2),
                ),
              ],
            ),
            child: Row(
              mainAxisSize: MainAxisSize.min,
              children: [
                Icon(
                  Icons.arrow_downward,
                  size: 16,
                  color: MiloColors.primary,
                ),
                const SizedBox(width: 8),
                Text(
                  'New message',
                  style: MiloTypography.labelMedium.copyWith(
                    color: MiloColors.primary,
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

### DateSeparator Widget

```dart
// lib/features/chat/widgets/date_separator.dart
import 'package:flutter/material.dart';
import 'package:intl/intl.dart';

import '../../app/theme/colors.dart';
import '../../app/theme/typography.dart';

class DateSeparator extends StatelessWidget {
  const DateSeparator({
    super.key,
    required this.date,
  });

  final DateTime date;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.symmetric(vertical: 16),
      child: Center(
        child: Container(
          padding: const EdgeInsets.symmetric(
            horizontal: 12,
            vertical: 4,
          ),
          decoration: BoxDecoration(
            color: MiloColors.surfaceContainerLow,
            borderRadius: BorderRadius.circular(12),
          ),
          child: Text(
            _formatDate(date),
            style: MiloTypography.labelSmall.copyWith(
              color: MiloColors.onSurfaceVariant,
            ),
          ),
        ),
      ),
    );
  }

  String _formatDate(DateTime date) {
    final now = DateTime.now();
    final today = DateTime(now.year, now.month, now.day);
    final yesterday = today.subtract(const Duration(days: 1));
    final dateOnly = DateTime(date.year, date.month, date.day);

    if (dateOnly == today) {
      return 'Today';
    } else if (dateOnly == yesterday) {
      return 'Yesterday';
    } else if (now.difference(date).inDays < 7) {
      return DateFormat('EEEE').format(date); // Day name
    } else {
      return DateFormat('MMMM d').format(date); // Month Day
    }
  }
}
```

---

## First Message Logic

### Contextual Greeting Implementation

```dart
// lib/features/chat/data/chat_repository.dart
class ChatRepository {
  // ...

  Future<ChatMessage> generateFirstMessage(String userId) async {
    final userState = await _getUserState(userId);
    
    final greeting = switch (userState) {
      UserState.newUser => 
        "Welcome! I've been looking forward to helping you find your next "
        "favorite. What are you in the mood for?",
      
      UserState.returningToday => 
        "Back already? I like your enthusiasm. Anything specific on your mind?",
      
      UserState.returningNewDay => 
        await _getNewDayGreeting(userId),
      
      UserState.afterProviderSync => 
        "I've finished importing your history from ${userState.provider}. "
        "I found some interesting patterns in what you've watched.",
    };

    return ChatMessage(
      id: _generateId(),
      conversationId: 'default',
      role: MessageRole.assistant,
      content: greeting,
      createdAt: DateTime.now(),
      status: MessageStatus.sent,
      syncState: SyncState.synced,
    );
  }

  Future<String> _getNewDayGreeting(String userId) async {
    // Check for new releases in user's watchlist
    final newReleases = await _checkNewReleases(userId);
    
    if (newReleases.isNotEmpty) {
      final title = newReleases.first;
      return "Good to see you again. I noticed ${title.name} just released "
             "a new season—interested?";
    }
    
    return "Good to see you again. What can I help you with today?";
  }

  Future<UserState> _getUserState(String userId) async {
    final lastVisit = await _getLastVisit(userId);
    final isNewUser = lastVisit == null;
    
    if (isNewUser) return UserState.newUser;
    
    final today = DateTime.now();
    final lastVisitDate = DateTime(
      lastVisit.year,
      lastVisit.month,
      lastVisit.day,
    );
    final todayDate = DateTime(today.year, today.month, today.day);
    
    if (lastVisitDate == todayDate) {
      return UserState.returningToday;
    } else {
      return UserState.returningNewDay;
    }
  }
}

enum UserState {
  newUser,
  returningToday,
  returningNewDay,
  afterProviderSync,
}
```

---

## Error Handling

### Network Errors

```dart
// In chat_state.dart
class ChatMessages extends _$ChatMessages {
  // ...

  Future<void> sendMessage(String content) async {
    try {
      // ... send logic
    } on NetworkException {
      // Show inline reconnecting message
      state = AsyncData([
        ...state.valueOrNull ?? [],
        ChatMessage(
          id: 'error_reconnecting',
          conversationId: conversationId,
          role: MessageRole.assistant,
          content: 'Reconnecting...',
          createdAt: DateTime.now(),
          status: MessageStatus.streaming,
        ),
      ]);

      // Retry with exponential backoff
      await _retryWithBackoff(() => _sendToServer(content));
    } catch (e) {
      // Show error bubble with retry
      state = AsyncData([
        ...state.valueOrNull ?? [],
        ChatMessage(
          id: 'error_${DateTime.now().millisecondsSinceEpoch}',
          conversationId: conversationId,
          role: MessageRole.assistant,
          content: 'Failed to send message. Please try again.',
          createdAt: DateTime.now(),
          status: MessageStatus.failed,
        ),
      ]);
    }
  }

  Future<void> _retryWithBackoff(
    Future<void> Function() operation, {
    int maxAttempts = 5,
  }) async {
    var attempt = 0;
    var delay = const Duration(seconds: 1);

    while (attempt < maxAttempts) {
      try {
        await operation();
        return; // Success
      } catch (e) {
        attempt++;
        if (attempt >= maxAttempts) rethrow;

        // Exponential backoff with jitter
        await Future.delayed(delay);
        delay *= 2;
        if (delay > const Duration(seconds: 15)) {
          delay = const Duration(seconds: 15);
        }

        // Add random jitter (0-500ms)
        await Future.delayed(
          Duration(milliseconds: Random().nextInt(500)),
        );
      }
    }
  }
}
```

---

## Testing Considerations

### Unit Tests

```dart
// test/features/chat/chat_state_test.dart
void main() {
  group('ChatMessages', () {
    test('sendMessage adds optimistic message', () async {
      final container = ProviderContainer(
        overrides: [
          chatRepositoryProvider.overrideWithValue(mockRepository),
        ],
      );

      final controller = container.read(
        chatMessagesProvider('conv1').notifier,
      );

      await controller.sendMessage('Hello');

      final messages = container.read(chatMessagesProvider('conv1'));
      expect(messages.value?.last.content, 'Hello');
      expect(messages.value?.last.status, MessageStatus.sending);
    });

    test('streaming updates accumulate content', () async {
      // Test SSE streaming behavior
    });

    test('failed message can be retried', () async {
      // Test retry logic
    });
  });
}
```

### Widget Tests

```dart
// test/features/chat/widgets/chat_screen_test.dart
void main() {
  testWidgets('displays messages in reverse order', (tester) async {
    await tester.pumpWidget(
      ProviderScope(
        overrides: [
          chatMessagesProvider('conv1').overrideWith((ref) => 
            AsyncValue.data([
              ChatMessage(id: '1', content: 'First', ...),
              ChatMessage(id: '2', content: 'Second', ...),
            ]),
          ),
        ],
        child: MaterialApp(home: ChatScreen()),
      ),
    );

    expect(find.text('First'), findsOneWidget);
    expect(find.text('Second'), findsOneWidget);
    
    // Second message should be lower on screen (newer)
    final firstFinder = find.text('First');
    final secondFinder = find.text('Second');
    expect(
      tester.getBottomLeft(secondFinder).dy,
      greaterThan(tester.getBottomLeft(firstFinder).dy),
    );
  });

  testWidgets('scrolls to bottom on new message', (tester) async {
    // Test auto-scroll behavior
  });

  testWidgets('shows new message indicator when scrolled up', (tester) async {
    // Test indicator logic
  });
}
```

---

## File Structure

```
lib/features/chat/
├── data/
│   ├── chat_repository.dart
│   ├── chat_api.dart
│   └── models/
│       ├── message.dart
│       ├── message.freezed.dart
│       ├── message.g.dart
│       ├── recommendation_card.dart
│       ├── recommendation_card.freezed.dart
│       ├── recommendation_card.g.dart
│       ├── graph_snippet.dart
│       ├── graph_snippet.freezed.dart
│       └── graph_snippet.g.dart
│
├── presentation/
│   ├── chat_screen.dart
│   ├── chat_state.dart
│   └── chat_state.g.dart
│
└── widgets/
    ├── message_list.dart
    ├── user_message_bubble.dart
    ├── assistant_message_bubble.dart
    ├── streaming_text.dart
    ├── recommendation_card.dart
    ├── graph_snippet.dart
    ├── chat_input_bar.dart
    ├── new_message_indicator.dart
    └── date_separator.dart
```

---

## Performance Optimizations

### Message List Virtualization

The `ListView.builder` with `reverse: true` efficiently handles large message lists:

```dart
SliverList(
  delegate: SliverChildBuilderDelegate(
    (context, index) => /* build message */,
    childCount: messages.length,
    // Only builds visible items
    // Recycles widgets as user scrolls
  ),
)
```

### Image Caching

Recommendation card posters are cached:

```dart
CachedNetworkImage(
  imageUrl: card.posterUrl!,
  cacheKey: 'poster_${card.titleId}',
  maxHeightDiskCache: 200,
  memCacheHeight: 200,
)
```

### Markdown Rendering

Use efficient markdown widget with limited features:

```dart
MarkdownWidget(
  data: content,
  // Only enable needed features
  config: MarkdownConfig(
    configs: [PConfig(), StrongConfig(), EmConfig()],
  ),
)
```

---

## Accessibility

| Feature | Implementation |
|---------|----------------|
| Screen reader | Semantic labels on all interactive elements |
| Message bubbles | Merge semantics for role + content + timestamp |
| Send button | Label: "Send message" |
| Cards | "Recommendation: ${card.title}. Tap to view details" |
| Scroll semantics | Announce "New message from Milo" when indicator appears |

```dart
Semantics(
  label: 'Message from ${message.role.name}. ${message.content}',
  child: /* bubble */,
)
```

---

## Migration Notes

Current state:
- `DashboardScreen` exists with basic chat UI
- No SSE integration yet
- No recommendation cards yet

Migration steps:
1. Rename `DashboardScreen` to `ChatScreen`
2. Move to `lib/features/chat/presentation/`
3. Implement SSE client in `lib/core/sse/`
4. Add message models with Freezed
5. Implement Drift tables for messages
6. Create chat repository
7. Build chat state provider
8. Implement widgets (bubbles, cards, input bar)
9. Test streaming behavior
10. Add error handling and retry logic
