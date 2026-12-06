import 'package:dio/dio.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:milo/features/catalog/data/catalog_repository.dart';
import 'package:milo/features/discovery/data/discovery_repository.dart';

void main() {
  test('request uses a secure v4 ID and sends only selected controls', () {
    final request = TonightRequest.create(
      mediaTypes: {CatalogMedia.anime, CatalogMedia.movie},
      availableMinutes: 120,
      together: true,
      viewerCount: 3,
      contentLimits: {'violence', 'language'},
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
      },
      'use_taste_profile': false,
    });
  });

  test('request validates canonical IDs and bounded controls', () {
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
      () => TonightRequest.create(contentLimits: {'unsupported'}),
      throwsArgumentError,
    );
  });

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
      tonightFailureForResponse(response(503, 'recommendations_unavailable')),
      TonightFailure.serviceUnavailable,
    );
    expect(
      tonightFailureForResponse(response(418, 'unknown')),
      TonightFailure.unexpectedResponse,
    );
  });
}

Map<String, Object?> _envelope({
  String status = 'ready',
  List<String> axes = const [],
  List<Map<String, Object?>> items = const [],
}) => {
  'status': status,
  'impression_id': '00000000-0000-4000-8000-000000000001',
  'source': 'SIMKL',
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
