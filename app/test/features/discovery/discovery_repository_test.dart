import 'package:dio/dio.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:milo/features/catalog/data/catalog_repository.dart';
import 'package:milo/features/discovery/data/discovery_repository.dart';
import 'package:milo/features/discovery/data/recommendation_feedback_repository.dart';

void main() {
  test('candidate feedback IDs normalize uppercase and reject nil UUIDs', () {
    expect(
      normalizeCandidateImpressionId('A0000000-0000-4000-8000-000000000001'),
      'a0000000-0000-4000-8000-000000000001',
    );
    expect(
      normalizeCandidateImpressionId('00000000-0000-0000-0000-000000000000'),
      isNull,
    );
    expect(normalizeCandidateImpressionId('legacy'), isNull);
  });

  test('feedback values match the endpoint allowlists', () {
    expect(
      RecommendationFeedbackAction.values
          .map(recommendationFeedbackActionName)
          .toList(),
      ['loved', 'not_for_me', 'not_tonight'],
    );
    expect(
      RecommendationFeedbackReason.values
          .map(recommendationFeedbackReasonName)
          .toList(),
      ['too_slow', 'too_dark', 'too_long', 'wrong_mood', 'not_my_genre'],
    );
  });

  test('request uses a secure v4 ID and sends only selected controls', () {
    final request = TonightRequest.create(
      mediaTypes: {CatalogMedia.anime, CatalogMedia.movie},
      availableMinutes: 120,
      together: true,
      viewerCount: 3,
      contentLimits: {'violence', 'language'},
      groupPrompt: '  mYsTeRy  ',
    );

    expect(
      request.requestId,
      matches(
        RegExp(
          r'^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$',
        ),
      ),
    );
    expect(request.toJson(), {
      'request_id': request.requestId,
      'media_types': ['movie', 'anime'],
      'constraints': {
        'available_minutes': 120,
        'together': true,
        'viewer_count': 3,
        'content_limits': ['language', 'violence'],
        'group_prompt': 'mYsTeRy',
      },
      'use_taste_profile': false,
    });
  });

  test('AI mode is explicit and legacy request fields stay unchanged', () {
    final legacy = TonightRequest.create(requestId: _requestID).toJson();
    expect(legacy, {'request_id': _requestID, 'use_taste_profile': false});
    final ai = TonightRequest.create(
      requestId: _requestID,
      mode: TonightMode.ai,
      useLibraryEvidence: true,
    );
    expect(ai.mode, TonightMode.ai);
    expect(ai.toJson(), {
      'request_id': _requestID,
      'use_taste_profile': false,
      'mode': 'ai',
      'use_library_evidence': true,
    });
    expect(
      () => TonightRequest.create(useLibraryEvidence: true),
      throwsArgumentError,
    );
  });

  test('request validates canonical IDs and bounded controls', () {
    expect(TonightRequest.isAllowedGroupGenre('Science   Fiction'), isTrue);
    expect(TonightRequest.isAllowedGroupGenre('mystery stories'), isFalse);
    expect(
      TonightRequest.create(
        together: true,
        viewerCount: 2,
      ).toJson()['constraints'],
      {'together': true, 'viewer_count': 2},
    );
    expect(
      () => TonightRequest.create(requestId: 'not-a-uuid'),
      throwsArgumentError,
    );
    expect(
      () => TonightRequest.create(availableMinutes: 481),
      throwsArgumentError,
    );
    expect(
      () => TonightRequest.create(
        episodeCount: 2,
        mediaTypes: {CatalogMedia.movie},
      ),
      throwsArgumentError,
    );
    expect(() => TonightRequest.create(viewerCount: 2), throwsArgumentError);
    expect(
      () => TonightRequest.create(groupPrompt: 'Mystery'),
      throwsArgumentError,
    );
    expect(
      () => TonightRequest.create(together: true, groupPrompt: '  '),
      throwsArgumentError,
    );
    expect(
      () => TonightRequest.create(
        together: true,
        groupPrompt: 'Mystery and comedy',
      ),
      throwsArgumentError,
    );
    expect(
      () => TonightRequest.create(
        together: true,
        groupPrompt: List.filled(121, 'm').join(),
      ),
      throwsArgumentError,
    );
    expect(
      () => TonightRequest.create(contentLimits: {'unsupported'}),
      throwsArgumentError,
    );
  });

  test('refinement sends typed source, mood, kind and explicit clears', () {
    final request = TonightRequest.create(
      requestId: '00000000-0000-4000-8000-000000000003',
      availableMinutes: 90,
      mood: 'less scary',
      refinementKind: TonightRefinementKind.lessScary,
      refineFrom: const TonightRefineFrom(
        impressionId: '00000000-0000-4000-8000-000000000001',
        candidateImpressionId: '00000000-0000-4000-8000-000000000002',
      ),
      clearConstraints: const {'episode_count'},
    );

    expect(request.toJson(), {
      'request_id': '00000000-0000-4000-8000-000000000003',
      'constraints': {'available_minutes': 90, 'mood': 'less scary'},
      'use_taste_profile': false,
      'refine_from': {
        'impression_id': '00000000-0000-4000-8000-000000000001',
        'candidate_impression_id': '00000000-0000-4000-8000-000000000002',
      },
      'refinement_kind': 'less_scary',
      'clear_constraints': ['episode_count'],
    });
    expect(request.toJson(), request.toJson(), reason: 'retry is immutable');
  });

  test(
    'refinement fields validate source IDs, bounds, and clear conflicts',
    () {
      expect(() => TonightRequest.create(mood: 'shorter'), throwsArgumentError);
      expect(
        () => TonightRequest.create(
          refineFrom: const TonightRefineFrom(
            impressionId: 'bad',
            candidateImpressionId: '00000000-0000-4000-8000-000000000002',
          ),
        ),
        throwsArgumentError,
      );
      expect(
        () => TonightRequest.create(
          refineFrom: const TonightRefineFrom(
            impressionId: '00000000-0000-4000-8000-000000000001',
            candidateImpressionId: '00000000-0000-4000-8000-000000000002',
          ),
          availableMinutes: 60,
          clearConstraints: const {'available_minutes'},
        ),
        throwsArgumentError,
      );
    },
  );

  test('parses a strict ready response with canonical typed identities', () {
    final response = parseTonightResponse(
      _envelope(items: [_item()]),
      request: TonightRequest.create(
        mediaTypes: {CatalogMedia.movie},
        availableMinutes: 120,
      ),
    );

    expect(response.status, TonightStatus.ready);
    expect(response.libraryUpdatedAt, isNull);
    expect(response.items.single.id, '123');
    expect(response.items.single.type, CatalogMedia.movie);
    expect(response.items.single.constraintMatch, {
      'available_minutes': 'matched',
    });
  });

  test(
    'AI response exposes source and metadata and requires exactly one card',
    () {
      final request = TonightRequest.create(
        requestId: _requestID,
        mode: TonightMode.ai,
      );
      final item = _item()
        ..['source_class'] = 'watchlist'
        ..['uncertainty'] = 'low'
        ..['constraint_match'] = <String, String>{};
      final response = parseTonightResponse(
        _envelope(status: 'success', source: 'ai', items: [item]),
        request: request,
      );
      expect(response.mode, TonightMode.ai);
      expect(response.status, TonightStatus.aiSuccess);
      expect(response.source, 'ai');
      expect(response.items.single.sourceClass, 'watchlist');
      expect(response.items.single.uncertainty, 'low');
      expect(
        () => parseTonightResponse(
          _envelope(status: 'success', source: 'ai', items: [item, item]),
          request: request,
        ),
        throwsA(TonightFailure.unexpectedResponse),
      );
    },
  );

  test('refinement accepts verified metadata for inherited constraints', () {
    final request = TonightRequest.create(
      refinementKind: TonightRefinementKind.shorter,
      refineFrom: const TonightRefineFrom(
        impressionId: '00000000-0000-4000-8000-000000000001',
        candidateImpressionId: '00000000-0000-4000-8000-000000000002',
      ),
    );
    expect(request.availableMinutes, isNull);

    final response = parseTonightResponse(
      _envelope(items: [_item()]),
      request: request,
    );
    expect(response.items.single.constraintMatch, {
      'available_minutes': 'matched',
    });

    expect(
      () => parseTonightResponse(
        _envelope(items: [_item()]),
        request: TonightRequest.create(),
      ),
      throwsA(TonightFailure.unexpectedResponse),
    );
    final unknownAxis = _item()
      ..['constraint_match'] = {'unknown_axis': 'matched'};
    expect(
      () => parseTonightResponse(
        _envelope(items: [unknownAxis]),
        request: request,
      ),
      throwsA(TonightFailure.unexpectedResponse),
    );
  });

  test('accepts omitted optional reason evidence fields', () {
    final item = _item()
      ..remove('reason_key')
      ..remove('evidence_ids');
    final response = parseTonightResponse(
      _envelope(items: [item]),
      request: TonightRequest.create(availableMinutes: 120),
    );

    expect(response.items.single.reasonKey, isNull);
    expect(response.items.single.evidenceIds, isEmpty);
  });

  test('parses no-fit response and rejects missing nullable wire keys', () {
    final request = TonightRequest.create(
      mediaTypes: {CatalogMedia.anime},
      episodeCount: 1,
    );
    final noFit = _envelope(status: 'no_fit', axes: ['episode_count']);
    expect(
      parseTonightResponse(noFit, request: request).status,
      TonightStatus.noFit,
    );

    final missingLibraryTimestamp = Map<String, Object?>.from(noFit)
      ..remove('library_updated_at');
    expect(
      () => parseTonightResponse(missingLibraryTimestamp, request: request),
      throwsA(TonightFailure.unexpectedResponse),
    );
  });

  test(
    'rejects malformed IDs, missing null fields, unknown fields and timestamps',
    () {
      final request = TonightRequest.create();
      final missingYear = _item()..remove('year');
      expect(
        () => parseTonightResponse(
          _envelope(items: [missingYear]),
          request: request,
        ),
        throwsA(TonightFailure.unexpectedResponse),
      );

      final nonCanonicalID = _item()..['id'] = '0123';
      expect(
        () => parseTonightResponse(
          _envelope(items: [nonCanonicalID]),
          request: request,
        ),
        throwsA(TonightFailure.unexpectedResponse),
      );

      final unknown = _envelope()..['unexpected'] = true;
      expect(
        () => parseTonightResponse(unknown, request: request),
        throwsA(TonightFailure.unexpectedResponse),
      );

      final localTimestamp = _envelope()
        ..['updated_at'] = '2026-01-02T03:04:05+00:00';
      expect(
        () => parseTonightResponse(localTimestamp, request: request),
        throwsA(TonightFailure.unexpectedResponse),
      );
    },
  );

  test('maps known service errors separately from transport failures', () {
    Response<dynamic> response(int status, String code) => Response(
      requestOptions: RequestOptions(path: '/api/v1/recommendations/tonight'),
      statusCode: status,
      data: {'error': code},
    );

    expect(
      tonightFailureForResponse(response(409, 'taste_profile_changed')),
      TonightFailure.tasteProfileChanged,
    );
    expect(
      tonightFailureForResponse(response(422, 'mood_not_supported')),
      TonightFailure.unsupportedFeature,
    );
    expect(
      tonightFailureForResponse(response(422, 'refinement_runtime_unknown')),
      TonightFailure.refinementRuntimeUnknown,
    );
    expect(
      tonightFailureForResponse(response(422, 'refinement_source_unavailable')),
      TonightFailure.refinementSourceUnavailable,
    );
    expect(
      tonightFailureForResponse(response(404, 'refinement_not_found')),
      TonightFailure.refinementNotFound,
    );
    expect(
      tonightFailureForResponse(response(503, 'recommendations_unavailable')),
      TonightFailure.serviceUnavailable,
    );
    expect(
      tonightFailureForResponse(response(418, 'unknown')),
      TonightFailure.unexpectedResponse,
    );
  });

  test('maps AI statuses from typed bodies even for HTTP error responses', () {
    const statuses = {
      'no_fit': TonightFailure.noFit,
      'insufficient_evidence': TonightFailure.insufficientEvidence,
      'invalid_model_output': TonightFailure.invalidModelOutput,
      'provider_unavailable': TonightFailure.providerUnavailable,
      'timeout': TonightFailure.timeout,
      'disabled': TonightFailure.disabled,
      'misconfigured': TonightFailure.misconfigured,
      'stale_evidence': TonightFailure.staleEvidence,
      'indeterminate': TonightFailure.indeterminate,
      'in_progress': TonightFailure.inProgress,
      'conflict': TonightFailure.requestConflict,
    };
    for (final entry in statuses.entries) {
      final response = Response<dynamic>(
        requestOptions: RequestOptions(path: '/api/v1/recommendations/tonight'),
        statusCode: entry.key == 'timeout' ? 504 : 503,
        data: {'status': entry.key, 'source': 'ai', 'items': []},
      );
      expect(
        tonightFailureForResponse(response),
        entry.value,
        reason: entry.key,
      );
    }
  });
}

const _requestID = '00000000-0000-4000-8000-000000000003';

Map<String, Object?> _envelope({
  String status = 'ready',
  String source = 'SIMKL',
  List<String> axes = const [],
  List<Map<String, Object?>> items = const [],
}) => {
  'status': status,
  'impression_id': '00000000-0000-4000-8000-000000000001',
  'source': source,
  'updated_at': '2026-01-02T03:04:05Z',
  'stale': false,
  'library_updated_at': null,
  'library_stale': false,
  'taste_profile_used': false,
  'no_fit_axes': axes,
  'items': items,
};

Map<String, Object?> _item() => {
  'candidate_impression_id': '00000000-0000-4000-8000-000000000002',
  'id': '123',
  'type': 'movie',
  'title': 'Example Film',
  'year': null,
  'poster': null,
  'url': 'https://simkl.com/movies/123/example-film',
  'reason': 'Fits your available time.',
  'reason_key': 'runtime_fit',
  'evidence_ids': ['constraint:available_minutes'],
  'constraint_match': {'available_minutes': 'matched'},
};
