import 'dart:convert';
import 'package:dio/dio.dart';

import '../../../core/api/api_client.dart';
import '../models/chat_models.dart';

abstract class ChatRepository {
  Future<ChatConversationHistory> loadConversation();
  Future<ChatSendMessageResponse> sendMessage(
    String text, {
    String? conversationId,
  });
  Future<void> streamRunEvents(
    String runId, {
    required void Function(String status) onRunStatus,
    required void Function(String chunk) onMessageDelta,
    required void Function(String text) onMessageCompleted,
    required void Function(String message) onRunError,
  });
  Future<void> stopRun(String runId);
  Future<void> confirmMemoryProposal(String proposalId);
  Future<void> dismissMemoryProposal(String proposalId);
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
  }) async {
    final body = <String, dynamic>{'message': text};
    if (conversationId != null && conversationId.isNotEmpty) {
      body['conversation_id'] = conversationId;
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
    required void Function(String text) onMessageCompleted,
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
          onMessageCompleted(_completedText(decoded, payload));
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
  final content = _messageText(map) ?? fallbackText ?? '';
  return ChatMessage(
    id:
        _stringValue(map['id']) ??
        'message-${DateTime.now().microsecondsSinceEpoch}',
    role: role,
    createdAt: createdAt ?? DateTime.now(),
    contents: [ChatTextContent(content)],
  );
}

String? _messageText(Map<String, dynamic> map) {
  final content = map['content'] ?? map['text'];
  if (content is String) return content;

  final parts = map['parts'];
  if (parts is! List) return null;

  final textParts = parts.whereType<Map>().where((part) {
    final type = _stringValue(part['type']);
    return type == 'text';
  });
  final buffer = StringBuffer();
  for (final part in textParts) {
    final text = _stringValue(part['text']);
    if (text != null) buffer.write(text);
  }
  return buffer.isEmpty ? null : buffer.toString();
}

String _completedText(Map<String, dynamic> decoded, String fallback) {
  final data = decoded['data'];
  if (data is Map<String, dynamic>) {
    final parts = data['parts'];
    if (parts is List) {
      final buffer = StringBuffer();
      for (final part in parts.whereType<Map>()) {
        final type = _stringValue(part['type']);
        if (type != 'text') continue;
        final text = _stringValue(part['text']);
        if (text != null) buffer.write(text);
      }
      if (buffer.isNotEmpty) return buffer.toString();
    }
  }

  return _stringValue(decoded['text']) ?? fallback;
}

DateTime? _parseDateTime(Object? value) {
  if (value is DateTime) return value;
  if (value is String) return DateTime.tryParse(value);
  return null;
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
