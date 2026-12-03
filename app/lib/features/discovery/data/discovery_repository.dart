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
typedef Recommendation = ({DiscoveryItem item, String reason});
typedef Recommendations = ({
  DateTime updatedAt,
  bool stale,
  DateTime? libraryUpdatedAt,
  bool libraryStale,
  bool coldStart,
  List<Recommendation> items,
});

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
        items.add((item: parseDiscoveryItem(item), reason: reason));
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
