import 'package:flutter/foundation.dart';

enum ChatMessageRole { user, assistant }

sealed class ChatMessageContent {
  const ChatMessageContent();
}

class ChatTextContent extends ChatMessageContent {
  const ChatTextContent(this.text);
  final String text;
}

class ChatRecommendationCard {
  const ChatRecommendationCard({
    this.unifiedTitleId,
    this.titleType,
    required this.canonicalName,
    this.posterUrl,
    this.year,
    required this.shortRationale,
    this.matchedSignals = const [],
    this.availableActions = const [],
  });

  final String? unifiedTitleId;
  final String? titleType;
  final String canonicalName;
  final String? posterUrl;
  final int? year;
  final String shortRationale;
  final List<String> matchedSignals;
  final List<String> availableActions;
}

class ChatRecommendationContent extends ChatMessageContent {
  const ChatRecommendationContent({
    required this.card,
    this.feedId,
    this.sectionId,
    this.sectionNarration,
    this.actedActions = const [],
  });

  final ChatRecommendationCard card;
  final String? feedId;
  final String? sectionId;
  final String? sectionNarration;
  final List<String> actedActions;

  ChatRecommendationContent copyWith({
    ChatRecommendationCard? card,
    String? feedId,
    String? sectionId,
    String? sectionNarration,
    List<String>? actedActions,
  }) {
    return ChatRecommendationContent(
      card: card ?? this.card,
      feedId: feedId ?? this.feedId,
      sectionId: sectionId ?? this.sectionId,
      sectionNarration: sectionNarration ?? this.sectionNarration,
      actedActions: actedActions ?? this.actedActions,
    );
  }
}

class ChatGraphSnippetContent extends ChatMessageContent {
  const ChatGraphSnippetContent({required this.snippet});
  final String snippet;
}

@immutable
class ChatMessage {
  const ChatMessage({
    required this.id,
    required this.role,
    required this.createdAt,
    required this.contents,
  });

  final String id;
  final ChatMessageRole role;
  final DateTime createdAt;
  final List<ChatMessageContent> contents;
}
