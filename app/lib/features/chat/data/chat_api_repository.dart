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
    required void Function(ChatMemoryProposalContent proposal) onMemoryProposal,
  });
  Future<void> confirmMemoryProposal(String proposalId);
  Future<void> dismissMemoryProposal(String proposalId);
}

// API-backed chat repository for the live stream path.
class ChatApiRepository implements ChatRepository {
  ChatApiRepository(this._client) : _conversationId = _newConversationId();

  final ApiClient _client;
  final String _conversationId;

  @override
  Future<List<ChatMessage>> loadConversation() async => const [];

  @override
  Future<void> streamAssistantReply(
    String text, {
    required void Function(String chunk) onDelta,
    required void Function(ChatRecommendationContent card) onRecommendationCard,
    required void Function(ChatMemoryProposalContent proposal) onMemoryProposal,
  }) async {
    final response = await _client.dio.post(
      '/chat/stream',
      data: {'message': text, 'conversation_id': _conversationId},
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
          final cardData = decoded['card'] as Map<String, dynamic>? ?? {};
          onRecommendationCard(
            ChatRecommendationContent(
              card: ChatRecommendationCard(
                unifiedTitleId: cardData['unified_title_id'] as String?,
                titleType: cardData['title_type'] as String?,
                canonicalName: (cardData['canonical_name'] as String?) ?? '',
                posterUrl: cardData['poster_url'] as String?,
                year: _parseInt(cardData['year']),
                shortRationale: (cardData['short_rationale'] as String?) ?? '',
                matchedSignals: _stringList(cardData['matched_signals']),
                availableActions: _stringList(cardData['available_actions']),
              ),
              feedId: decoded['feed_id'] as String?,
              sectionId: decoded['section_id'] as String?,
              sectionNarration: decoded['section_narration'] as String?,
            ),
          );
          break;
        case 'memory_proposal_card':
          final proposalData =
              decoded['memory_proposal_card'] as Map<String, dynamic>? ?? {};
          onMemoryProposal(
            ChatMemoryProposalContent(
              card: ChatMemoryProposalCard(
                proposalId: (proposalData['proposal_id'] as String?) ?? '',
                displayText:
                    (proposalData['display_text'] as String?) ??
                    'Memory proposal',
                category: (proposalData['category'] as String?) ?? '',
                sensitivity: (proposalData['sensitivity'] as String?) ?? '',
                evidenceQuote: proposalData['evidence_quote'] as String?,
                reasoning: proposalData['reasoning'] as String?,
                sourceIds: _stringList(proposalData['source_ids']),
              ),
              status: (proposalData['status'] as String?) ?? 'pending',
              acted: (proposalData['status'] as String?) != 'pending',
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

  @override
  Future<void> confirmMemoryProposal(String proposalId) {
    return _client.dio.post('/profile/memory/proposals/$proposalId/confirm');
  }

  @override
  Future<void> dismissMemoryProposal(String proposalId) {
    return _client.dio.post('/profile/memory/proposals/$proposalId/dismiss');
  }
}

int? _parseInt(Object? value) {
  if (value is num) return value.toInt();
  if (value is String) return int.tryParse(value);
  return null;
}

String _newConversationId() {
  final micros = DateTime.now().microsecondsSinceEpoch;
  final tail = (micros & 0xffffffffffff).toRadixString(16).padLeft(12, '0');
  return '00000000-0000-4000-8000-$tail';
}

List<String> _stringList(Object? value) {
  if (value is! List) return const [];
  return value
      .whereType<Object>()
      .map((item) => item.toString())
      .where((item) => item.isNotEmpty)
      .toList();
}
