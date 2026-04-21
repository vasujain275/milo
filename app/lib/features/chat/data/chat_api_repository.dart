import 'dart:convert';

import 'package:dio/dio.dart';

import '../../../core/api/api_client.dart';
import '../models/chat_models.dart';

abstract class ChatRepository {
  Future<List<ChatMessage>> loadConversation();
  Future<void> streamAssistantReply(
    String text, {
    required void Function(String chunk) onDelta,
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
      if (eventName == 'error') {
        final decoded = jsonDecode(payload) as Map<String, dynamic>;
        throw Exception(decoded['message'] ?? 'Chat stream failed');
      }
      final decoded = jsonDecode(payload) as Map<String, dynamic>;
      if (decoded['type'] == 'delta' && decoded['text'] is String) {
        onDelta(decoded['text'] as String);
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
