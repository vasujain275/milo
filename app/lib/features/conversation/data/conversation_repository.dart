import 'dart:math';

import 'package:dio/dio.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../discovery/data/discovery_repository.dart';
import '../../instance/controller/instance_controller.dart';
import '../../instance/data/instance_api.dart';
import 'conversation_proposal.dart';
import 'taste_proposal.dart';

typedef ConversationThread = ({String id, DateTime updatedAt, int turns});

enum ConversationNextPickSource { ai, deterministic }

enum ConversationNextPickStatus {
  success,
  noFit,
  disabled,
  misconfigured,
  providerUnavailable,
  timeout,
  staleEvidence,
  conflict,
  inProgress,
  insufficientEvidence,
  invalidModelOutput,
  indeterminate,
}

typedef ConversationResult = ({
  String id,
  String state,
  String reply,
  ConversationProposal? proposal,
  TasteProposal? tasteProposal,
  String? nextPickState,
  ConversationNextPickSource? nextPickSource,
  ConversationNextPickStatus? nextPickStatus,
  List<({DiscoveryItem item, String reason, String? candidateImpressionId})>
  cards,
});
typedef SavedTurn = ({String text, ConversationResult result});

final conversationRepositoryProvider = Provider<ConversationRepository>(
  (ref) =>
      ConversationRepository(ref.read(instanceControllerProvider.notifier)),
);

final conversationModelProvider = FutureProvider.autoDispose
    .family<ConversationProvider, Object>(
      (ref, session) => ref
          .read(instanceControllerProvider.notifier)
          .withVerifiedSession(session, (api, _) => api.conversationProvider()),
    );

final conversationHistoryProvider = FutureProvider.autoDispose
    .family<List<ConversationThread>, Object>((ref, session) async {
      final cancel = CancelToken();
      ref.onDispose(cancel.cancel);
      return ref.read(conversationRepositoryProvider).history(session, cancel);
    });

final savedConversationProvider = FutureProvider.autoDispose
    .family<List<SavedTurn>, ({Object session, String thread})>((
      ref,
      key,
    ) async {
      final cancel = CancelToken();
      ref.onDispose(cancel.cancel);
      return ref
          .read(conversationRepositoryProvider)
          .saved(key.session, key.thread, cancel);
    });

class ConversationDraft {
  const ConversationDraft({
    required this.id,
    required this.text,
    required this.contextConsent,
    required this.libraryConsent,
    required this.spoilers,
    this.discussion,
    this.nextPick,
  });

  final String id;
  final String text;
  final bool contextConsent;
  final bool libraryConsent;
  final bool spoilers;
  final ConversationDiscussion? discussion;
  final ConversationNextPick? nextPick;

  Map<String, Object?> toJson() {
    final pick = nextPick;
    final includeStructuredPick =
        pick != null && (pick.mode != TonightMode.ai || pick.hasFilterControls);
    return {
      'turn_id': id,
      'text': text,
      'context_consent': contextConsent,
      'library_consent': libraryConsent,
      'spoilers_allowed': spoilers,
      'discussion': ?discussion?.toJson(),
      if (includeStructuredPick) 'next_pick': pick.toJson(),
      if (pick?.mode == TonightMode.ai) ...{
        'next_pick_mode': 'ai',
        'use_library_evidence': pick!.useLibraryEvidence,
      },
    };
  }
}

class ConversationNextPick {
  const ConversationNextPick({
    this.genre,
    this.mediaType,
    this.useTasteProfile = false,
    this.mode = TonightMode.deterministic,
    this.useLibraryEvidence = false,
  });

  final String? genre;
  final String? mediaType;
  final bool useTasteProfile;
  final TonightMode mode;
  final bool useLibraryEvidence;

  bool get hasFilterControls =>
      genre != null || mediaType != null || useTasteProfile;

  Map<String, Object?> toJson() => {
    'genre': ?genre,
    'media_type': ?mediaType,
    'use_taste_profile': useTasteProfile,
  };
}

class ConversationDiscussion {
  const ConversationDiscussion({
    required this.type,
    required this.title,
    this.year,
    this.episode,
  });

  final String type;
  final String title;
  final int? year;
  final ConversationEpisodeDiscussion? episode;

  Map<String, Object?> toJson() => {
    'type': type,
    'title': title,
    'year': ?year,
    'episode': ?episode?.toJson(),
  };
}

class ConversationEpisodeDiscussion {
  const ConversationEpisodeDiscussion({
    required this.numbering,
    required this.number,
    this.season,
  });

  final String numbering;
  final int? season;
  final int number;

  Map<String, Object?> toJson() => {
    'numbering': numbering,
    'season': ?season,
    'number': number,
  };
}

class ConversationRepository {
  const ConversationRepository(this._instance);

  final InstanceController _instance;

  Future<Response<dynamic>> _request(
    Object session,
    String method,
    String path, {
    Map<String, Object?>? data,
    CancelToken? cancel,
  }) => _instance.withVerifiedSession(
    session,
    (api, token) => api.conversationRequest(
      method,
      path,
      token,
      data: data,
      cancel: cancel,
    ),
  );

  Future<List<ConversationThread>> history(
    Object session,
    CancelToken cancel,
  ) async {
    final response = await _request(session, 'GET', 'threads', cancel: cancel);
    if (response case Response(
      statusCode: 200,
      data: {'threads': final List rows},
    )) {
      return [for (final row in rows) _parseThread(row)];
    }
    throw InstanceFailure.unexpectedResponse;
  }

  Future<void> create(Object session, String id, CancelToken cancel) async {
    final response = await _request(
      session,
      'POST',
      'threads',
      data: {'thread_id': id},
      cancel: cancel,
    );
    if (response
        case Response(
          statusCode: 200 || 201,
          data: {'thread_id': final String returned},
        )
        when returned == id) {
      return;
    }
    throw InstanceFailure.unexpectedResponse;
  }

  Future<List<SavedTurn>> saved(
    Object session,
    String thread,
    CancelToken cancel,
  ) async {
    final response = await _request(
      session,
      'GET',
      'threads/$thread',
      cancel: cancel,
    );
    if (response
        case Response(
          statusCode: 200,
          data: {'thread_id': final String id, 'turns': final List turns},
        )
        when id == thread) {
      return [
        for (final row in turns)
          if (row case {'text': final String text})
            (text: text, result: parseConversationResult(row)),
      ];
    }
    throw InstanceFailure.unexpectedResponse;
  }

  Future<void> delete(Object session, String thread, CancelToken cancel) async {
    final response = await _request(
      session,
      'DELETE',
      'threads/$thread',
      cancel: cancel,
    );
    if (response.statusCode != 204 && response.statusCode != 404) {
      throw InstanceFailure.unexpectedResponse;
    }
  }

  Future<ConversationResult> submit(
    Object session,
    String thread,
    ConversationDraft draft,
    CancelToken cancel,
  ) async {
    final response = await _request(
      session,
      'POST',
      'threads/$thread/turns',
      data: draft.toJson(),
      cancel: cancel,
    );
    return _turnResponse(response, draft.id);
  }

  Future<ConversationResult> cancel(
    Object session,
    String thread,
    String turn,
    CancelToken cancel,
  ) async {
    final response = await _request(
      session,
      'POST',
      'threads/$thread/turns/$turn/cancel',
      cancel: cancel,
    );
    return _turnResponse(response, turn);
  }

  Future<ConversationProposal> proposal(
    Object session,
    String thread,
    ConversationProposal expected,
    ProposalRequest action,
    CancelToken cancel,
  ) async {
    final base = 'threads/$thread/proposals/${expected.id}';
    final check = action == ProposalRequest.check;
    final response = await _request(
      session,
      check ? 'GET' : 'POST',
      check ? base : '$base/${action.name}',
      data: check ? null : const {},
      cancel: cancel,
    );
    if (response.statusCode != 200 && response.statusCode != 202) {
      throw InstanceFailure.unexpectedResponse;
    }
    final payload = response.data;
    final proposal = switch (payload) {
      {'proposal': final Object proposal} => parseConversationProposal(
        proposal,
        outcome: payload['outcome'],
      ),
      _ => parseConversationProposal(payload),
    };
    if (proposal.id != expected.id ||
        proposal.action != expected.action ||
        proposal.target != expected.target) {
      throw InstanceFailure.unexpectedResponse;
    }
    return proposal;
  }

  Future<void> tasteProposal(
    Object session,
    String thread,
    TasteProposal expected,
    bool confirm,
    CancelToken cancel,
  ) async {
    final response = await _request(
      session,
      'POST',
      'threads/$thread/taste-proposals/${expected.id}/${confirm ? 'confirm' : 'cancel'}',
      data: const {},
      cancel: cancel,
    );
    final wantedState = confirm ? 'saved' : 'cancelled';
    if (response.statusCode == 200 &&
        response.data is Map &&
        response.data['state'] == wantedState) {
      return;
    }
    if (response.data case {'error': final String code}) {
      throw switch (code) {
        'taste_memory_disabled' => TasteProposalFailure.disabled,
        'taste_proposal_expired' ||
        'taste_preference_stale' => TasteProposalFailure.stale,
        'taste_proposal_not_found' ||
        'conversation_thread_not_found' => TasteProposalFailure.unavailable,
        _ => TasteProposalFailure.unexpected,
      };
    }
    throw TasteProposalFailure.unexpected;
  }
}

enum TasteProposalFailure implements Exception {
  disabled,
  stale,
  unavailable,
  unexpected,
}

ConversationResult _turnResponse(
  Response<dynamic> response,
  String expectedId,
) {
  if (response.data case {'turn_id': final String id} when id == expectedId) {
    return parseConversationResult(response.data);
  }
  if (response.data case {'error': final String code}) {
    throw switch (code) {
      'conversation_busy' => ConversationFailure.busy,
      'conversation_rate_limited' => ConversationFailure.rateLimited,
      'conversation_turn_not_found' => ConversationFailure.turnMissing,
      'conversation_thread_not_found' => ConversationFailure.threadMissing,
      'conversation_turn_limit' => ConversationFailure.turnLimit,
      _ => ConversationFailure.unavailable,
    };
  }
  throw ConversationFailure.unavailable;
}

enum ConversationFailure implements Exception {
  unavailable,
  busy,
  rateLimited,
  turnMissing,
  threadMissing,
  turnLimit,
}

ConversationThread _parseThread(Object? value) {
  if (value
      case {
        'thread_id': final String id,
        'updated_at': final String updatedAt,
        'turn_count': final int turns,
      }
      when isConversationId(id)) {
    final date = DateTime.tryParse(updatedAt);
    if (date != null) return (id: id, updatedAt: date, turns: turns);
  }
  throw InstanceFailure.unexpectedResponse;
}

ConversationResult parseConversationResult(Object? value) {
  if (value case {'turn_id': final String id, 'state': final String state}
      when isConversationId(id)) {
    final reply = value['reply'];
    final rawCards = value['recommendations'];
    final nextPickState = switch (value['next_pick_state']) {
      'pick' => 'pick',
      'no_fit' => 'no_fit',
      'uncertain' => 'uncertain',
      _ => null,
    };
    final cards =
        <
          ({DiscoveryItem item, String reason, String? candidateImpressionId})
        >[];
    if (rawCards is List) {
      for (final card in rawCards.take(nextPickState == null ? 3 : 1)) {
        if (card case {'reason': final String reason}) {
          try {
            cards.add((
              item: parseDiscoveryItem(card),
              reason: reason,
              candidateImpressionId: normalizeCandidateImpressionId(
                card['candidate_impression_id'],
              ),
            ));
          } on InstanceFailure {
            // Ignore unverifiable cards while retaining the plain-text reply.
          }
        }
      }
    }
    ConversationProposal? proposal;
    if (value['proposal'] case final Object raw) {
      try {
        proposal = parseConversationProposal(raw);
      } on InstanceFailure {
        // An invalid target never renders confirmation controls.
      }
    }
    TasteProposal? tasteProposal;
    if (value['taste_proposal'] case final Object raw) {
      try {
        tasteProposal = parseTasteProposal(raw);
      } on FormatException {
        // An invalid optional proposal never renders confirmation controls.
      }
    }
    return (
      id: id,
      state: state,
      proposal: proposal,
      tasteProposal: tasteProposal,
      nextPickState: nextPickState,
      nextPickSource: switch (value['next_pick_source']) {
        'ai' => ConversationNextPickSource.ai,
        'deterministic' => ConversationNextPickSource.deterministic,
        _ => null,
      },
      nextPickStatus: switch (value['next_pick_status']) {
        'success' => ConversationNextPickStatus.success,
        'no_fit' => ConversationNextPickStatus.noFit,
        'disabled' => ConversationNextPickStatus.disabled,
        'misconfigured' => ConversationNextPickStatus.misconfigured,
        'provider_unavailable' =>
          ConversationNextPickStatus.providerUnavailable,
        'timeout' => ConversationNextPickStatus.timeout,
        'stale_evidence' => ConversationNextPickStatus.staleEvidence,
        'conflict' => ConversationNextPickStatus.conflict,
        'in_progress' => ConversationNextPickStatus.inProgress,
        'insufficient_evidence' =>
          ConversationNextPickStatus.insufficientEvidence,
        'invalid_model_output' => ConversationNextPickStatus.invalidModelOutput,
        'indeterminate' => ConversationNextPickStatus.indeterminate,
        _ => null,
      },
      reply: reply is String ? reply : '',
      cards: cards,
    );
  }
  throw InstanceFailure.unexpectedResponse;
}

final _conversationId = RegExp(
  r'^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$',
);
bool isConversationId(String? id) => id != null && _conversationId.hasMatch(id);

String newConversationId() {
  final random = Random.secure();
  final bytes = List<int>.generate(16, (_) => random.nextInt(256));
  bytes[6] = (bytes[6] & 0x0f) | 0x40;
  bytes[8] = (bytes[8] & 0x3f) | 0x80;
  final hex = bytes
      .map((byte) => byte.toRadixString(16).padLeft(2, '0'))
      .join();
  return '${hex.substring(0, 8)}-${hex.substring(8, 12)}-'
      '${hex.substring(12, 16)}-${hex.substring(16, 20)}-${hex.substring(20)}';
}
