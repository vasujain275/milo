import 'dart:math';

import 'package:dio/dio.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../core/cache/keep_alive.dart';
import '../../catalog/data/catalog_repository.dart';
import '../../instance/controller/instance_controller.dart';
import '../../instance/data/instance_api.dart';

typedef DiscoveryFeed = ({
  DateTime updatedAt,
  bool stale,
  List<DiscoverySection> sections,
});
typedef DiscoverySection = ({CatalogMedia type, List<DiscoveryItem> items});
typedef DiscoveryItem = ({CatalogTitle title, String? poster});
typedef Recommendation = ({
  DiscoveryItem item,
  String reason,
  String? candidateImpressionId,
});
typedef Recommendations = ({
  DateTime updatedAt,
  bool stale,
  DateTime? libraryUpdatedAt,
  bool libraryStale,
  bool coldStart,
  List<Recommendation> items,
});

enum TonightMode { deterministic, ai }

enum TonightStatus { ready, noFit, aiSuccess }

enum TonightFailure {
  transport,
  serviceUnavailable,
  invalidRequest,
  tasteMemoryDisabled,
  requestConflict,
  tasteProfileChanged,
  unsupportedFeature,
  refinementConstraintsInvalid,
  refinementRuntimeUnknown,
  refinementSourceUnavailable,
  refinementNotFound,
  noFit,
  insufficientEvidence,
  invalidModelOutput,
  providerUnavailable,
  timeout,
  disabled,
  misconfigured,
  staleEvidence,
  indeterminate,
  inProgress,
  unexpectedResponse,
}

enum TonightRefinementKind { shorter, lessScary, moreLikeThis }

class TonightRefineFrom {
  const TonightRefineFrom({
    required this.impressionId,
    required this.candidateImpressionId,
  });

  final String impressionId;
  final String candidateImpressionId;
}

class TonightRequest {
  static const _groupGenres = {
    'action',
    'adventure',
    'animation',
    'comedy',
    'documentary',
    'drama',
    'fantasy',
    'mystery',
    'romance',
    'science fiction',
    'thriller',
  };

  static bool isAllowedGroupGenre(String value) => _groupGenres.contains(
    value.trim().toLowerCase().replaceAll(RegExp(r'\s+'), ' '),
  );

  factory TonightRequest.create({
    String? requestId,
    Set<CatalogMedia>? mediaTypes,
    int? availableMinutes,
    int? episodeCount,
    bool useTasteProfile = false,
    TonightMode mode = TonightMode.deterministic,
    bool useLibraryEvidence = false,
    bool together = false,
    int? viewerCount,
    Set<String> contentLimits = const {},
    String? groupPrompt,
    String? mood,
    TonightRefinementKind? refinementKind,
    TonightRefineFrom? refineFrom,
    Set<String> clearConstraints = const {},
  }) {
    final id = requestId ?? newTonightRequestId();
    if (mode == TonightMode.deterministic && useLibraryEvidence) {
      throw ArgumentError.value(useLibraryEvidence, 'useLibraryEvidence');
    }
    if (!_isTonightUUID(id)) throw ArgumentError.value(requestId, 'requestId');
    if (mediaTypes != null &&
        (mediaTypes.isEmpty ||
            mediaTypes.any((type) => !CatalogMedia.values.contains(type)))) {
      throw ArgumentError.value(mediaTypes, 'mediaTypes');
    }
    if (availableMinutes != null &&
        (availableMinutes < 1 || availableMinutes > 480)) {
      throw ArgumentError.value(availableMinutes, 'availableMinutes');
    }
    if (episodeCount != null &&
        (episodeCount < 1 ||
            episodeCount > 3 ||
            (mediaTypes != null &&
                !mediaTypes.contains(CatalogMedia.show) &&
                !mediaTypes.contains(CatalogMedia.anime)))) {
      throw ArgumentError.value(episodeCount, 'episodeCount');
    }
    if (viewerCount != null &&
        (!together || viewerCount < 2 || viewerCount > 12)) {
      throw ArgumentError.value(viewerCount, 'viewerCount');
    }
    if (contentLimits.any((value) => !_tonightContentLimits.contains(value))) {
      throw ArgumentError.value(contentLimits, 'contentLimits');
    }
    if (groupPrompt != null &&
        (!together ||
            groupPrompt.trim().isEmpty ||
            groupPrompt.runes.length > 120 ||
            !isAllowedGroupGenre(groupPrompt))) {
      throw ArgumentError.value(groupPrompt, 'groupPrompt');
    }
    if (mood != null && (mood.trim().isEmpty || mood.runes.length > 120)) {
      throw ArgumentError.value(mood, 'mood');
    }
    if (refineFrom != null &&
        (!_isTonightUUID(refineFrom.impressionId) ||
            !_isTonightUUID(refineFrom.candidateImpressionId))) {
      throw ArgumentError.value(refineFrom, 'refineFrom');
    }
    if ((refinementKind != null ||
            mood != null ||
            clearConstraints.isNotEmpty) &&
        refineFrom == null) {
      throw ArgumentError('Refinements require a source impression and card.');
    }
    if (clearConstraints.any(
          (field) => !_tonightClearableConstraints.contains(field),
        ) ||
        clearConstraints.contains('media_types') && mediaTypes != null ||
        clearConstraints.contains('available_minutes') &&
            availableMinutes != null ||
        clearConstraints.contains('episode_count') && episodeCount != null ||
        clearConstraints.contains('together') && together ||
        clearConstraints.contains('viewer_count') && viewerCount != null ||
        clearConstraints.contains('content_limits') &&
            contentLimits.isNotEmpty) {
      throw ArgumentError.value(clearConstraints, 'clearConstraints');
    }
    return TonightRequest._(
      requestId: id,
      mediaTypes: mediaTypes == null ? null : Set.unmodifiable(mediaTypes),
      availableMinutes: availableMinutes,
      episodeCount: episodeCount,
      useTasteProfile: useTasteProfile,
      mode: mode,
      useLibraryEvidence: useLibraryEvidence,
      together: together,
      viewerCount: viewerCount,
      contentLimits: Set.unmodifiable(contentLimits),
      groupPrompt: groupPrompt?.trim(),
      mood: mood,
      refinementKind: refinementKind,
      refineFrom: refineFrom,
      clearConstraints: Set.unmodifiable(clearConstraints),
    );
  }

  const TonightRequest._({
    required this.requestId,
    required this.mediaTypes,
    required this.availableMinutes,
    required this.episodeCount,
    required this.useTasteProfile,
    required this.mode,
    required this.useLibraryEvidence,
    required this.together,
    required this.viewerCount,
    required this.contentLimits,
    required this.groupPrompt,
    required this.mood,
    required this.refinementKind,
    required this.refineFrom,
    required this.clearConstraints,
  });

  final String requestId;
  final Set<CatalogMedia>? mediaTypes;
  final int? availableMinutes;
  final int? episodeCount;
  final bool useTasteProfile;
  final TonightMode mode;
  final bool useLibraryEvidence;
  final bool together;
  final int? viewerCount;
  final Set<String> contentLimits;
  final String? groupPrompt;
  final String? mood;
  final TonightRefinementKind? refinementKind;
  final TonightRefineFrom? refineFrom;
  final Set<String> clearConstraints;

  Map<String, Object?> toJson() {
    final constraints = <String, Object?>{
      if (availableMinutes != null) 'available_minutes': availableMinutes,
      if (episodeCount != null) 'episode_count': episodeCount,
      if (together) 'together': true,
      if (viewerCount != null) 'viewer_count': viewerCount,
      if (contentLimits.isNotEmpty)
        'content_limits': contentLimits.toList()..sort(),
      if (groupPrompt != null) 'group_prompt': groupPrompt,
      if (mood != null) 'mood': mood,
    };
    return {
      'request_id': requestId,
      if (mediaTypes != null)
        'media_types': CatalogMedia.values
            .where(mediaTypes!.contains)
            .map(_catalogMediaName)
            .toList(growable: false),
      if (constraints.isNotEmpty) 'constraints': constraints,
      'use_taste_profile': useTasteProfile,
      if (mode == TonightMode.ai) ...{
        'mode': 'ai',
        'use_library_evidence': useLibraryEvidence,
      },
      if (refineFrom case final source?)
        'refine_from': {
          'impression_id': source.impressionId,
          'candidate_impression_id': source.candidateImpressionId,
        },
      if (refinementKind != null)
        'refinement_kind': _refinementKindName(refinementKind!),
      if (clearConstraints.isNotEmpty)
        'clear_constraints': clearConstraints.toList()..sort(),
    };
  }
}

typedef TonightRequestKey = ({Object session, TonightRequest request});

class TonightItem {
  const TonightItem({
    required this.candidateImpressionId,
    required this.id,
    required this.type,
    required this.title,
    required this.year,
    required this.poster,
    required this.url,
    required this.reason,
    required this.reasonKey,
    this.sourceClass,
    this.uncertainty,
    required this.evidenceIds,
    required this.constraintMatch,
  });

  final String candidateImpressionId;
  final String id;
  final CatalogMedia type;
  final String title;
  final int? year;
  final String? poster;
  final String url;
  final String reason;
  final String? reasonKey;
  final String? sourceClass;
  final String? uncertainty;
  final List<String> evidenceIds;
  final Map<String, String> constraintMatch;
}

class TonightResponse {
  const TonightResponse({
    required this.status,
    required this.mode,
    required this.impressionId,
    required this.source,
    required this.updatedAt,
    required this.stale,
    required this.libraryUpdatedAt,
    required this.libraryStale,
    required this.tasteProfileUsed,
    required this.noFitAxes,
    required this.items,
  });

  final TonightStatus status;
  final TonightMode mode;
  final String impressionId;
  final String source;
  final DateTime updatedAt;
  final bool stale;
  final DateTime? libraryUpdatedAt;
  final bool libraryStale;
  final bool tasteProfileUsed;
  final List<String> noFitAxes;
  final List<TonightItem> items;
}

const _tonightContentLimits = {
  'violence',
  'sexual_content',
  'nudity',
  'language',
  'substance_use',
  'frightening',
};

const _tonightClearableConstraints = {
  'media_types',
  'available_minutes',
  'episode_count',
  'together',
  'viewer_count',
  'content_limits',
};

String _refinementKindName(TonightRefinementKind kind) => switch (kind) {
  TonightRefinementKind.shorter => 'shorter',
  TonightRefinementKind.lessScary => 'less_scary',
  TonightRefinementKind.moreLikeThis => 'more_like_this',
};

String newTonightRequestId() {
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

String _catalogMediaName(CatalogMedia media) => switch (media) {
  CatalogMedia.movie => 'movie',
  CatalogMedia.show => 'show',
  CatalogMedia.anime => 'anime',
};

bool _isTonightUUID(String value) => RegExp(
  r'^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$',
).hasMatch(value);

final discoveryProvider = FutureProvider.autoDispose
    .family<DiscoveryFeed, Object>((ref, session) async {
      keepAliveWhileIdle(ref, const Duration(minutes: 10));
      final cancel = CancelToken();
      ref.onDispose(cancel.cancel);
      final instance = ref.read(instanceControllerProvider.notifier);
      return instance.withVerifiedSession(session, (api, token) async {
        final response = await api.requestDiscovery(token, cancel);
        if (response.statusCode != 200) throw InstanceFailure.unavailable;
        return _parseDiscovery(response.data);
      });
    });

final recommendationsProvider = FutureProvider.autoDispose
    .family<Recommendations, Object>((ref, session) async {
      keepAliveWhileIdle(ref, const Duration(minutes: 10));
      final cancel = CancelToken();
      ref.onDispose(cancel.cancel);
      final instance = ref.read(instanceControllerProvider.notifier);
      return instance.withVerifiedSession(session, (api, token) async {
        final response = await api.requestRecommendations(token, cancel);
        if (response.statusCode != 200) throw InstanceFailure.unavailable;
        return _parseRecommendations(response.data);
      });
    });

final tonightAICapabilityProvider = FutureProvider.autoDispose
    .family<AIWorkflowCapability, Object>((ref, session) async {
      keepAliveWhileIdle(ref, const Duration(minutes: 10));
      return ref
          .read(instanceControllerProvider.notifier)
          .withVerifiedSession(
            session,
            (api, _) async => (await api.aiCapabilities()).tonightAI,
          );
    });

final tonightProvider = FutureProvider.autoDispose
    .family<TonightResponse, TonightRequestKey>((ref, key) async {
      final cancel = CancelToken();
      ref.onDispose(cancel.cancel);
      final instance = ref.read(instanceControllerProvider.notifier);
      try {
        return await instance.withVerifiedSession(key.session, (
          api,
          token,
        ) async {
          final response = await api.requestTonight(
            token,
            key.request.toJson(),
            cancel,
          );
          if (response.statusCode == 200) {
            return parseTonightResponse(response.data, request: key.request);
          }
          throw tonightFailureForResponse(response);
        });
      } on InstanceFailure catch (failure) {
        if (failure == InstanceFailure.unavailable) {
          throw TonightFailure.transport;
        }
        rethrow;
      }
    });

TonightResponse parseTonightResponse(
  Object? data, {
  required TonightRequest request,
}) {
  if (data is Map && data['source'] == 'ai') {
    final status = data['status'];
    if (status != 'success') {
      throw tonightFailureForResponse(
        Response<dynamic>(
          requestOptions: RequestOptions(path: ''),
          statusCode: 200,
          data: data,
        ),
      );
    }
    if (request.mode != TonightMode.ai) {
      throw TonightFailure.unexpectedResponse;
    }
  }
  if (data is! Map ||
      !_hasOnlyKeys(data, {
        'status',
        'impression_id',
        'source',
        'updated_at',
        'stale',
        'library_updated_at',
        'library_stale',
        'taste_profile_used',
        'no_fit_axes',
        'items',
      }) ||
      !_hasRequiredKeys(data, {
        'status',
        'impression_id',
        'source',
        'updated_at',
        'stale',
        'library_updated_at',
        'library_stale',
        'taste_profile_used',
        'no_fit_axes',
        'items',
      })) {
    throw TonightFailure.unexpectedResponse;
  }
  final status = switch (data['status']) {
    'ready' => TonightStatus.ready,
    'no_fit' => TonightStatus.noFit,
    'success' => TonightStatus.aiSuccess,
    _ => null,
  };
  final impressionId = data['impression_id'];
  final source = data['source'];
  final updated = data['updated_at'];
  final stale = data['stale'];
  final libraryStale = data['library_stale'];
  final tasteProfileUsed = data['taste_profile_used'];
  final rawAxes = data['no_fit_axes'];
  final rawItems = data['items'];
  if (status == null ||
      impressionId is! String ||
      !_isTonightUUID(impressionId) ||
      source != (request.mode == TonightMode.ai ? 'ai' : 'SIMKL') ||
      updated is! String ||
      stale is! bool ||
      libraryStale is! bool ||
      tasteProfileUsed is! bool ||
      rawAxes is! List ||
      rawItems is! List ||
      rawItems.length > (request.mode == TonightMode.ai ? 1 : 3)) {
    throw TonightFailure.unexpectedResponse;
  }
  final updatedAt = _parseTonightTimestamp(updated);
  final rawLibraryUpdatedAt = data['library_updated_at'];
  final libraryUpdatedAt = rawLibraryUpdatedAt == null
      ? null
      : rawLibraryUpdatedAt is String
      ? _parseTonightTimestamp(rawLibraryUpdatedAt)
      : throw TonightFailure.unexpectedResponse;

  const allowedAxes = {
    'media_type',
    'available_minutes',
    'episode_count',
    'content_limits',
    'library_exclusion',
    'candidate_pool',
  };
  final noFitAxes = <String>[];
  for (final axis in rawAxes) {
    if (axis is! String ||
        !allowedAxes.contains(axis) ||
        noFitAxes.contains(axis)) {
      throw TonightFailure.unexpectedResponse;
    }
    noFitAxes.add(axis);
  }
  final items = <TonightItem>[];
  for (final rawItem in rawItems) {
    if (rawItem is! Map) throw TonightFailure.unexpectedResponse;
    items.add(_parseTonightItem(rawItem, request));
  }
  if ((status == TonightStatus.ready && request.mode == TonightMode.ai) ||
      (status == TonightStatus.aiSuccess &&
          (request.mode != TonightMode.ai ||
              items.length != 1 ||
              noFitAxes.isNotEmpty)) ||
      (status == TonightStatus.ready &&
          (items.isEmpty || noFitAxes.isNotEmpty)) ||
      (status == TonightStatus.noFit &&
          (items.isNotEmpty || noFitAxes.isEmpty))) {
    throw TonightFailure.unexpectedResponse;
  }
  return TonightResponse(
    status: status,
    mode: request.mode,
    impressionId: impressionId,
    source: source as String,
    updatedAt: updatedAt,
    stale: stale,
    libraryUpdatedAt: libraryUpdatedAt,
    libraryStale: libraryStale,
    tasteProfileUsed: tasteProfileUsed,
    noFitAxes: List.unmodifiable(noFitAxes),
    items: List.unmodifiable(items),
  );
}

TonightItem _parseTonightItem(
  Map<dynamic, dynamic> data,
  TonightRequest request,
) {
  if (!_hasOnlyKeys(data, {
        'candidate_impression_id',
        'id',
        'type',
        'title',
        'year',
        'poster',
        'url',
        'reason',
        'reason_key',
        'evidence_ids',
        'constraint_match',
        'source_class',
        'uncertainty',
      }) ||
      !_hasRequiredKeys(data, {
        'candidate_impression_id',
        'id',
        'type',
        'title',
        'year',
        'poster',
        'url',
        'reason',
        'constraint_match',
      })) {
    throw TonightFailure.unexpectedResponse;
  }
  final candidateId = data['candidate_impression_id'];
  final id = data['id'];
  final typeName = data['type'];
  final title = data['title'];
  final year = data['year'];
  final poster = data['poster'];
  final url = data['url'];
  final reason = data['reason'];
  final mediaType = typeName is String ? parseCatalogMedia(typeName) : null;
  final key = typeName is String && id is String
      ? parseCatalogKey(typeName, id)
      : null;
  if (candidateId is! String ||
      !_isTonightUUID(candidateId) ||
      id is! String ||
      key == null ||
      mediaType == null ||
      (request.mediaTypes != null &&
          !request.mediaTypes!.contains(mediaType)) ||
      title is! String ||
      title.trim().isEmpty ||
      (year != null && year is! int) ||
      (poster != null &&
          (poster is! String || parseCatalogPoster(poster) == null)) ||
      url is! String ||
      url.trim().isEmpty ||
      reason is! String ||
      reason.trim().isEmpty) {
    throw TonightFailure.unexpectedResponse;
  }
  final reasonKey = data['reason_key'];
  if (data.containsKey('reason_key') &&
      (reasonKey is! String || reasonKey.trim().isEmpty)) {
    throw TonightFailure.unexpectedResponse;
  }
  final sourceClass = data['source_class'];
  final uncertainty = data['uncertainty'];
  if ((sourceClass != null && sourceClass is! String) ||
      (uncertainty != null && uncertainty is! String)) {
    throw TonightFailure.unexpectedResponse;
  }
  final rawEvidence = data['evidence_ids'];
  final evidenceIds = <String>[];
  if (data.containsKey('evidence_ids')) {
    if (rawEvidence is! List) throw TonightFailure.unexpectedResponse;
    for (final evidence in rawEvidence) {
      if (evidence is! String || evidence.isEmpty) {
        throw TonightFailure.unexpectedResponse;
      }
      evidenceIds.add(evidence);
    }
  }
  final rawMatch = data['constraint_match'];
  if (rawMatch is! Map) throw TonightFailure.unexpectedResponse;
  const supportedMatches = {
    'available_minutes',
    'episode_count',
    'content_limits',
    'together',
    'viewer_count',
  };
  final constraintMatch = <String, String>{};
  for (final entry in rawMatch.entries) {
    final key = entry.key;
    final value = entry.value;
    final requested =
        request.refineFrom != null ||
        switch (key) {
          'available_minutes' => request.availableMinutes != null,
          'episode_count' => request.episodeCount != null,
          'content_limits' => request.contentLimits.isNotEmpty,
          'together' => request.together,
          'viewer_count' => request.viewerCount != null,
          _ => false,
        };
    if (key is! String ||
        !supportedMatches.contains(key) ||
        !requested ||
        value is! String ||
        !const {'matched', 'unknown'}.contains(value)) {
      throw TonightFailure.unexpectedResponse;
    }
    constraintMatch[key] = value;
  }
  return TonightItem(
    candidateImpressionId: candidateId,
    id: id,
    type: mediaType,
    title: title,
    year: year is int ? year : null,
    poster: poster is String ? poster : null,
    url: url,
    reason: reason,
    reasonKey: reasonKey is String ? reasonKey : null,
    sourceClass: sourceClass as String?,
    uncertainty: uncertainty as String?,
    evidenceIds: List.unmodifiable(evidenceIds),
    constraintMatch: Map.unmodifiable(constraintMatch),
  );
}

bool _hasOnlyKeys(Map<dynamic, dynamic> value, Set<String> allowed) =>
    value.keys.every((key) => key is String && allowed.contains(key));

bool _hasRequiredKeys(Map<dynamic, dynamic> value, Set<String> required) =>
    value.keys.toSet().containsAll(required);

DateTime _parseTonightTimestamp(String value) {
  if (!RegExp(r'^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:\.\d+)?Z$')
      .hasMatch(value)) {
    throw TonightFailure.unexpectedResponse;
  }
  final parsed = DateTime.tryParse(value);
  if (parsed == null || !parsed.isUtc) throw TonightFailure.unexpectedResponse;
  return parsed;
}

TonightFailure tonightFailureForResponse(Response<dynamic> response) {
  final error = response.data is Map ? response.data['error'] : null;
  final aiStatus = response.data is Map ? response.data['status'] : null;
  if (aiStatus is String) {
    final failure = switch (aiStatus) {
      'no_fit' => TonightFailure.noFit,
      'insufficient_evidence' => TonightFailure.insufficientEvidence,
      'invalid_model_output' => TonightFailure.invalidModelOutput,
      'provider_unavailable' ||
      'unavailable' => TonightFailure.providerUnavailable,
      'timeout' => TonightFailure.timeout,
      'disabled' => TonightFailure.disabled,
      'misconfigured' => TonightFailure.misconfigured,
      'stale_evidence' => TonightFailure.staleEvidence,
      'indeterminate' => TonightFailure.indeterminate,
      'in_progress' => TonightFailure.inProgress,
      'conflict' => TonightFailure.requestConflict,
      _ => null,
    };
    if (failure != null) return failure;
  }
  return switch ((response.statusCode, error)) {
    (400, 'invalid_request') => TonightFailure.invalidRequest,
    (403, 'taste_memory_disabled') => TonightFailure.tasteMemoryDisabled,
    (409, 'recommendation_request_conflict') => TonightFailure.requestConflict,
    (409, 'taste_profile_changed') => TonightFailure.tasteProfileChanged,
    (422, 'mood_not_supported' || 'refinement_not_supported') =>
      TonightFailure.unsupportedFeature,
    (422, 'refinement_runtime_unknown') =>
      TonightFailure.refinementRuntimeUnknown,
    (422, 'refinement_constraints_invalid') =>
      TonightFailure.refinementConstraintsInvalid,
    (422, 'refinement_source_unavailable') =>
      TonightFailure.refinementSourceUnavailable,
    (404, 'refinement_not_found') => TonightFailure.refinementNotFound,
    (final int status, _) when status >= 500 =>
      TonightFailure.serviceUnavailable,
    _ => TonightFailure.unexpectedResponse,
  };
}

DiscoveryFeed _parseDiscovery(Object? data) {
  if (data
      case {
        'source': 'SIMKL',
        'updated_at': final String updated,
        'stale': final bool stale,
        'sections': final List<Object?> rawSections,
      }
      when rawSections.length <= CatalogMedia.values.length) {
    final updatedAt = _parseUpdatedAt(updated);
    final sections = <CatalogMedia, DiscoverySection>{};
    for (final rawSection in rawSections) {
      if (rawSection
          case {
            'type': final String typeName,
            'items': final List<Object?> rawItems,
          }
          when rawItems.length <= 12) {
        final type = parseCatalogMedia(typeName);
        if (type == null || sections.containsKey(type)) {
          throw InstanceFailure.unexpectedResponse;
        }
        final items = <CatalogKey, DiscoveryItem>{};
        for (final rawItem in rawItems) {
          if (rawItem is! Map) throw InstanceFailure.unexpectedResponse;
          final item = parseDiscoveryItem(rawItem);
          if (item.title.key.type != type) {
            throw InstanceFailure.unexpectedResponse;
          }
          items.putIfAbsent(item.title.key, () => item);
        }
        sections[type] = (type: type, items: items.values.toList());
      } else {
        throw InstanceFailure.unexpectedResponse;
      }
    }
    return (
      updatedAt: updatedAt,
      stale: stale,
      sections: sections.values.toList(),
    );
  }
  throw InstanceFailure.unexpectedResponse;
}

Recommendations _parseRecommendations(Object? data) {
  if (data
      case {
        'source': 'SIMKL',
        'updated_at': final String updated,
        'stale': final bool stale,
        'library_updated_at': final String? libraryUpdated,
        'library_stale': final bool libraryStale,
        'cold_start': final bool coldStart,
        'items': final List<Object?> rawItems,
      }
      when rawItems.length <= 12) {
    final items = <Recommendation>[];
    for (final rawItem in rawItems) {
      if (rawItem case final Map item && {'reason': final String reason}
          when reason.trim().isNotEmpty) {
        items.add((
          item: parseDiscoveryItem(item),
          reason: reason,
          candidateImpressionId: normalizeCandidateImpressionId(
            item['candidate_impression_id'],
          ),
        ));
      } else {
        throw InstanceFailure.unexpectedResponse;
      }
    }
    return (
      updatedAt: _parseUpdatedAt(updated),
      stale: stale,
      libraryUpdatedAt: libraryUpdated == null
          ? null
          : _parseUpdatedAt(libraryUpdated),
      libraryStale: libraryStale,
      coldStart: coldStart,
      items: items,
    );
  }
  throw InstanceFailure.unexpectedResponse;
}

String? normalizeCandidateImpressionId(Object? value) {
  if (value is! String ||
      !RegExp(
        r'^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$',
      ).hasMatch(value) ||
      value.replaceAll('-', '').split('').every((digit) => digit == '0')) {
    return null;
  }
  return value.toLowerCase();
}

DateTime _parseUpdatedAt(String value) {
  final parsed = DateTime.tryParse(value);
  if (parsed == null || !parsed.isUtc) {
    throw InstanceFailure.unexpectedResponse;
  }
  return parsed;
}

DiscoveryItem parseDiscoveryItem(Map<dynamic, dynamic> rawItem) {
  final poster = parseCatalogPoster(rawItem['poster']);
  return (
    title: parseCatalogTitle({...rawItem, 'status': null}),
    poster: poster,
  );
}
