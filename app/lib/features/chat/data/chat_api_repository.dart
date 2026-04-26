import 'dart:convert';

import 'package:dio/dio.dart';

import '../../../core/api/api_client.dart';
import '../models/chat_models.dart';

abstract class ChatRepository {
  Future<List<ChatMessage>> loadConversation();
  Future<void> streamAssistantReply(
    String text, {
    required void Function(String chunk) onDelta,
    required void Function(ChatRecommendationContent card) onRecommendationCard,
  });
}

// API-backed chat repository for the live stream path.
class ChatApiRepository implements ChatRepository {
  ChatApiRepository(this._client);

  final ApiClient _client;

  @override
  Future<List<ChatMessage>> loadConversation() async => const [];

  @override
  Future<void> streamAssistantReply(
    String text, {
    required void Function(String chunk) onDelta,
    required void Function(ChatRecommendationContent card) onRecommendationCard,
  }) async {
    final response = await _client.dio.post(
      '/chat/stream',
      data: {'message': text},
      options: Options(
        responseType: ResponseType.stream,
        headers: {'Accept': 'text/event-stream'},
        receiveTimeout: const Duration(minutes: 5),
      ),
    );

    final stream = response.data.stream.cast<List<int>>();
    final lines = utf8.decoder.bind(stream).transform(const LineSplitter());
    var eventName = '';
    final dataLines = <String>[];

    Future<void> flush() async {
      if (dataLines.isEmpty) return;
      final payload = dataLines.join('\n');
      dataLines.clear();
      final decoded = jsonDecode(payload) as Map<String, dynamic>;
      final eventType = (decoded['type'] as String?) ?? eventName;
      switch (eventType) {
        case 'error':
          throw Exception(decoded['message'] ?? 'Chat stream failed');
        case 'delta':
          if (decoded['text'] is String) {
            onDelta(decoded['text'] as String);
          }
          break;
        case 'recommendation_card':
          onRecommendationCard(
            ChatRecommendationContent(
              unifiedTitleId: decoded['unified_title_id'] as String?,
              titleType: decoded['title_type'] as String?,
              title: (decoded['title'] as String?) ?? '',
              metadata: (decoded['metadata'] as String?) ?? '',
              rationale: (decoded['rationale'] as String?) ?? '',
            ),
          );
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
        dataLines.add(line.substring(5).trim());
      }
    }

    await flush();
  }
}
