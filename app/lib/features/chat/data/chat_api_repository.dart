import 'dart:convert';
import 'package:dio/dio.dart';

import '../../../core/api/api_client.dart';
import '../models/chat_models.dart';

abstract class ChatRepository {
  Future<ChatConversationHistory> loadConversation();
  Future<ChatSendMessageResponse> sendMessage(
    String text, {
    String? conversationId,
    ChatHandoffContext? handoff,
  });
  Future<void> streamRunEvents(
    String runId, {
    required void Function(String status) onRunStatus,
    required void Function(String chunk) onMessageDelta,
    required void Function(List<ChatMessageContent> contents)
    onMessageCompleted,
    required void Function(String message) onRunError,
  });
  Future<void> stopRun(String runId);
  Future<void> confirmMemoryProposal(String proposalId);
  Future<void> dismissMemoryProposal(String proposalId);
  Future<String?> confirmAction(String actionId);
  Future<String?> cancelAction(String actionId);
}

class ChatApiRepository implements ChatRepository {
  ChatApiRepository(this._client);

  final ApiClient _client;

  @override
  Future<ChatConversationHistory> loadConversation() async {
    final response = await _client.dio.get('/chat/messages');
    final data = _apiData(response.data);
    var conversationId = _stringValue(
      data['conversation_id'] ?? data['conversationId'],
    );
    final messages = _parseMessages(data['messages']);
    conversationId ??= _conversationIdFromMessages(data['messages']);
    return ChatConversationHistory(
      conversationId: conversationId,
      messages: messages,
    );
  }

  @override
  Future<ChatSendMessageResponse> sendMessage(
    String text, {
    String? conversationId,
    ChatHandoffContext? handoff,
  }) async {
    final body = <String, dynamic>{'message': text};
    if (conversationId != null && conversationId.isNotEmpty) {
      body['conversation_id'] = conversationId;
    }
    if (handoff != null) {
      body['handoff'] = handoff.toJson();
    }

    final response = await _client.dio.post('/chat/messages', data: body);
    final data = _apiData(response.data);
    return ChatSendMessageResponse(
      runId: _stringValue(data['run_id'] ?? data['runId']) ?? '',
      conversationId: _stringValue(
        data['conversation_id'] ?? data['conversationId'],
      ),
      userMessage: _parseMessage(
        data['user_message'] ?? data['userMessage'] ?? data['message'],
        fallbackRole: ChatMessageRole.user,
        fallbackText: text,
      ),
      status: _stringValue(data['status']),
    );
  }

  @override
  Future<void> streamRunEvents(
    String runId, {
    required void Function(String status) onRunStatus,
    required void Function(String chunk) onMessageDelta,
    required void Function(List<ChatMessageContent> contents)
    onMessageCompleted,
    required void Function(String message) onRunError,
  }) async {
    final response = await _client.dio.get<ResponseBody>(
      '/chat/runs/$runId/events',
      options: Options(
        responseType: ResponseType.stream,
        headers: const {'Accept': 'text/event-stream'},
        receiveTimeout: const Duration(minutes: 5),
      ),
    );

    final body = response.data;
    if (body == null) return;

    final lines = utf8.decoder
        .bind(body.stream.cast<List<int>>())
        .transform(const LineSplitter());
    var eventName = '';
    final dataLines = <String>[];

    Future<void> flush() async {
      if (eventName.isEmpty && dataLines.isEmpty) return;

      final payload = dataLines.join('\n');
      dataLines.clear();
      final decoded = _decodeEventPayload(payload);

      switch (eventName) {
        case chatRunStatusEventName:
          onRunStatus(_stringValue(decoded['status']) ?? payload);
          break;
        case chatMessageDeltaEventName:
          onMessageDelta(_stringValue(decoded['text']) ?? payload);
          break;
        case chatMessageCompletedEventName:
          onMessageCompleted(_completedContents(decoded, payload));
          break;
        case chatRunErrorEventName:
          onRunError(_stringValue(decoded['message']) ?? payload);
          break;
      }
    }

    await for (final line in lines) {
      if (line.isEmpty) {
        await flush();
        eventName = '';
        continue;
      }
      if (line.startsWith('event:')) {
        eventName = line.substring(6).trim();
        continue;
      }
      if (line.startsWith('data:')) {
        dataLines.add(_sseDataValue(line));
      }
    }

    await flush();
  }

  @override
  Future<void> stopRun(String runId) {
    return _client.dio.post('/chat/runs/$runId/stop');
  }

  @override
  Future<void> confirmMemoryProposal(String proposalId) {
    return _client.dio.post('/profile/memory/proposals/$proposalId/confirm');
  }

  @override
  Future<void> dismissMemoryProposal(String proposalId) {
    return _client.dio.post('/profile/memory/proposals/$proposalId/dismiss');
  }

  @override
  Future<String?> confirmAction(String actionId) async {
    final response = await _client.dio.post('/chat/actions/$actionId/confirm');
    final data = _apiData(response.data);
    return _stringValue(data['status']);
  }

  @override
  Future<String?> cancelAction(String actionId) async {
    final response = await _client.dio.post('/chat/actions/$actionId/cancel');
    final data = _apiData(response.data);
    return _stringValue(data['status']);
  }
}

Map<String, dynamic> _apiData(Object? responseData) {
  if (responseData is Map<String, dynamic>) {
    final data = responseData['data'];
    if (data is Map<String, dynamic>) return data;
    return responseData;
  }
  return const <String, dynamic>{};
}

Map<String, dynamic> _decodeEventPayload(String payload) {
  if (payload.trim().isEmpty) return const <String, dynamic>{};
  try {
    final decoded = jsonDecode(payload);
    if (decoded is Map<String, dynamic>) return decoded;
  } catch (_) {
    return <String, dynamic>{
      'text': payload,
      'message': payload,
      'status': payload,
    };
  }
  return const <String, dynamic>{};
}

List<ChatMessage> _parseMessages(Object? rawMessages) {
  if (rawMessages is! List) return const [];
  return rawMessages
      .whereType<Object>()
      .map(_parseMessage)
      .whereType<ChatMessage>()
      .toList();
}

List<ChatMessageContent> _messageContents(
  Map<String, dynamic> map,
  String? fallbackText,
) {
  final content = map['content'] ?? map['text'];
  final parts = map['parts'];
  if (parts is! List) {
    if (content is String && content.isNotEmpty) {
      return [ChatTextContent(content)];
    }
    if (fallbackText != null && fallbackText.isNotEmpty) {
      return [ChatTextContent(fallbackText)];
    }
    return [];
  }

  final contents = <ChatMessageContent>[];
  final buffer = StringBuffer();
  List<ChatTitleCardItem>? currentTitleCards;

  for (final part in parts.whereType<Map>()) {
    final type = _stringValue(part['type']);
    if (type == 'text') {
      final text = _stringValue(part['text']);
      if (text != null) buffer.write(text);
    } else if (type == 'title_cards') {
      final items = part['items'];
      if (items is List) {
        currentTitleCards ??= [];
        for (final item in items.whereType<Map>()) {
          final titleId = _stringValue(item['title_id']);
          final title = _stringValue(item['title']);
          final mediaType = _stringValue(item['media_type']);
          if (titleId != null && title != null && mediaType != null) {
            final providers = item['provider_ids'];
            currentTitleCards.add(
              ChatTitleCardItem(
                titleId: titleId,
                mediaType: mediaType,
                title: title,
                year: item['year'] is num
                    ? (item['year'] as num).toInt()
                    : null,
                posterUrl: _stringValue(item['poster_url']),
                quickReason: _stringValue(item['quick_reason']),
                providerIds: _providerIds(providers),
              ),
            );
          }
        }
      }
    } else if (type == 'confirm_action') {
      final actionId = _stringValue(part['action_id']);
      final kind = _stringValue(part['kind']);
      final label = _stringValue(part['label']);
      final confirmText = _stringValue(part['confirm_text']);
      final cancelText = _stringValue(part['cancel_text']);
      if (actionId != null &&
          kind != null &&
          label != null &&
          confirmText != null &&
          cancelText != null) {
        contents.add(
          ChatConfirmActionContent(
            actionId: actionId,
            kind: kind,
            titleId: _stringValue(part['title_id']),
            label: label,
            confirmText: confirmText,
            cancelText: cancelText,
            status: _stringValue(part['status']) ?? 'pending',
          ),
        );
      }
    }
  }

  if (buffer.isNotEmpty) {
    contents.add(ChatTextContent(buffer.toString()));
  }
  if (currentTitleCards != null && currentTitleCards.isNotEmpty) {
    contents.add(ChatTitleCardsContent(items: currentTitleCards));
  }

  if (contents.isEmpty && fallbackText != null && fallbackText.isNotEmpty) {
    contents.add(ChatTextContent(fallbackText));
  }

  return contents;
}

ChatMessage? _parseMessage(
  Object? rawMessage, {
  ChatMessageRole fallbackRole = ChatMessageRole.assistant,
  String? fallbackText,
}) {
  if (rawMessage is String) {
    final text = rawMessage.trim().isEmpty ? fallbackText ?? '' : rawMessage;
    return ChatMessage(
      id: 'message-${DateTime.now().microsecondsSinceEpoch}',
      role: fallbackRole,
      createdAt: DateTime.now(),
      contents: [ChatTextContent(text)],
    );
  }

  if (rawMessage is! Map) return null;
  final map = rawMessage.cast<String, dynamic>();
  final roleString = _stringValue(map['role']);
  final role = roleString == 'user'
      ? ChatMessageRole.user
      : roleString == 'assistant'
      ? ChatMessageRole.assistant
      : fallbackRole;
  final createdAt = _parseDateTime(map['created_at'] ?? map['createdAt']);
  return ChatMessage(
    id:
        _stringValue(map['id']) ??
        'message-${DateTime.now().microsecondsSinceEpoch}',
    role: role,
    createdAt: createdAt ?? DateTime.now(),
    contents: _messageContents(map, fallbackText),
  );
}

List<ChatMessageContent> _completedContents(
  Map<String, dynamic> decoded,
  String fallback,
) {
  final data = decoded['data'];
  if (data is Map<String, dynamic>) {
    final contents = _messageContents(data, fallback);
    if (contents.isNotEmpty) return contents;
  }
  return [ChatTextContent(_stringValue(decoded['text']) ?? fallback)];
}

DateTime? _parseDateTime(Object? value) {
  if (value is DateTime) return value;
  if (value is String) return DateTime.tryParse(value);
  return null;
}

List<String> _providerIds(Object? value) {
  if (value is List) return value.whereType<String>().toList();
  if (value is Map) {
    return value.values
        .map(_stringValue)
        .whereType<String>()
        .where((id) => id.isNotEmpty)
        .toList();
  }
  return const [];
}

String? _stringValue(Object? value) {
  if (value == null) return null;
  if (value is String) return value;
  if (value is num || value is bool) return value.toString();
  return null;
}

String? _conversationIdFromMessages(Object? rawMessages) {
  if (rawMessages is! List || rawMessages.isEmpty) return null;
  final first = rawMessages.first;
  if (first is! Map) return null;
  final map = first.cast<String, dynamic>();
  return _stringValue(map['conversation_id'] ?? map['conversationId']);
}

String _sseDataValue(String line) {
  final value = line.substring(5);
  if (value.startsWith(' ')) return value.substring(1);
  return value;
}
