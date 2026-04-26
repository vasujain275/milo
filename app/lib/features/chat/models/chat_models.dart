import 'package:flutter/foundation.dart';

enum ChatMessageRole { user, assistant }

sealed class ChatMessageContent {
  const ChatMessageContent();
}

class ChatTextContent extends ChatMessageContent {
  const ChatTextContent(this.text);
  final String text;
}

class ChatRecommendationContent extends ChatMessageContent {
  const ChatRecommendationContent({
    this.unifiedTitleId,
    this.titleType,
    required this.title,
    required this.metadata,
    required this.rationale,
    this.posterUrl,
    this.year,
    this.matchedSignals = const [],
    this.availableActions = const [],
    this.feedId,
    this.sectionId,
    this.sectionNarration,
  });

  final String? unifiedTitleId;
  final String? titleType;
  final String title;
  final String metadata;
  final String rationale;
  final String? posterUrl;
  final int? year;
  final List<String> matchedSignals;
  final List<String> availableActions;
  final String? feedId;
  final String? sectionId;
  final String? sectionNarration;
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
