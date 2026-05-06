import 'package:flutter/foundation.dart';

enum ChatMessageRole { user, assistant }

const chatRunStatusEventName = 'run.status';
const chatMessageDeltaEventName = 'message.delta';
const chatMessageCompletedEventName = 'message.completed';
const chatRunErrorEventName = 'run.error';

const chatRunQueuedStatus = 'queued';
const chatRunRunningStatus = 'running';
const chatRunStreamingStatus = 'streaming';
const chatRunCompletedStatus = 'completed';
const chatRunStoppedStatus = 'stopped';
const chatRunFailedStatus = 'failed';

sealed class ChatMessageContent {
  const ChatMessageContent();
}

class ChatTextContent extends ChatMessageContent {
  const ChatTextContent(this.text);
  final String text;
}

class ChatHandoffContext {
  const ChatHandoffContext({
    required this.sourceSurface,
    this.prompt,
    this.titleId,
    this.titleName,
    this.mediaType,
    this.feedId,
    this.sectionId,
    this.cardId,
    this.rationale,
    this.context,
  });

  final String sourceSurface;
  final String? prompt;
  final String? titleId;
  final String? titleName;
  final String? mediaType;
  final String? feedId;
  final String? sectionId;
  final String? cardId;
  final String? rationale;
  final String? context;

  Map<String, dynamic> toJson() {
    return {
      'source_surface': sourceSurface,
      if (prompt != null) 'prompt': prompt,
      if (titleId != null) 'title_id': titleId,
      if (titleName != null) 'title_name': titleName,
      if (mediaType != null) 'media_type': mediaType,
      if (feedId != null) 'feed_id': feedId,
      if (sectionId != null) 'section_id': sectionId,
      if (cardId != null) 'card_id': cardId,
      if (rationale != null) 'rationale': rationale,
      if (context != null) 'context': context,
    };
  }
}

@immutable
class ChatConversationHistory {
  const ChatConversationHistory({required this.messages, this.conversationId});

  final String? conversationId;
  final List<ChatMessage> messages;
}

@immutable
class ChatSendMessageResponse {
  const ChatSendMessageResponse({
    required this.runId,
    this.conversationId,
    this.userMessage,
    this.status,
  });

  final String runId;
  final String? conversationId;
  final ChatMessage? userMessage;
  final String? status;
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

class ChatMemoryProposalCard {
  const ChatMemoryProposalCard({
    required this.proposalId,
    required this.displayText,
    required this.category,
    required this.sensitivity,
    this.evidenceQuote,
    this.reasoning,
    this.sourceIds = const [],
  });

  final String proposalId;
  final String displayText;
  final String category;
  final String sensitivity;
  final String? evidenceQuote;
  final String? reasoning;
  final List<String> sourceIds;
}

class ChatMemoryProposalContent extends ChatMessageContent {
  const ChatMemoryProposalContent({
    required this.card,
    this.status = 'pending',
    this.acted = false,
  });

  final ChatMemoryProposalCard card;
  final String status;
  final bool acted;

  ChatMemoryProposalContent copyWith({
    ChatMemoryProposalCard? card,
    String? status,
    bool? acted,
  }) {
    return ChatMemoryProposalContent(
      card: card ?? this.card,
      status: status ?? this.status,
      acted: acted ?? this.acted,
    );
  }
}

class ChatGraphSnippetContent extends ChatMessageContent {
  const ChatGraphSnippetContent({required this.snippet});
  final String snippet;
}

class ChatConfirmActionContent extends ChatMessageContent {
  const ChatConfirmActionContent({
    required this.actionId,
    required this.kind,
    this.titleId,
    required this.label,
    required this.confirmText,
    required this.cancelText,
    this.status = 'pending',
  });

  final String actionId;
  final String kind;
  final String? titleId;
  final String label;
  final String confirmText;
  final String cancelText;
  final String status;

  ChatConfirmActionContent copyWith({
    String? actionId,
    String? kind,
    String? titleId,
    String? label,
    String? confirmText,
    String? cancelText,
    String? status,
  }) {
    return ChatConfirmActionContent(
      actionId: actionId ?? this.actionId,
      kind: kind ?? this.kind,
      titleId: titleId ?? this.titleId,
      label: label ?? this.label,
      confirmText: confirmText ?? this.confirmText,
      cancelText: cancelText ?? this.cancelText,
      status: status ?? this.status,
    );
  }
}

class ChatTitleCardItem {
  const ChatTitleCardItem({
    required this.titleId,
    required this.mediaType,
    required this.title,
    this.year,
    this.posterUrl,
    this.quickReason,
    this.providerIds = const [],
  });

  final String titleId;
  final String mediaType;
  final String title;
  final int? year;
  final String? posterUrl;
  final String? quickReason;
  final List<String> providerIds;
}

class ChatTitleCardsContent extends ChatMessageContent {
  const ChatTitleCardsContent({required this.items});
  final List<ChatTitleCardItem> items;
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
