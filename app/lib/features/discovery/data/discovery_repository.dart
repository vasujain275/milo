import 'package:dio/dio.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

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

final _simklPoster = RegExp(
  r'^https://simkl\.in/posters/[0-9]{2}/[A-Za-z0-9]{1,64}_m\.jpg$',
);

final discoveryProvider = FutureProvider.autoDispose
    .family<DiscoveryFeed, Object>((ref, session) async {
      final cancel = CancelToken();
      ref.onDispose(cancel.cancel);
      final instance = ref.read(instanceControllerProvider.notifier);
      return instance.withVerifiedSession(session, (api, token) async {
        final response = await api.requestDiscovery(token, cancel);
        if (response.statusCode != 200) throw InstanceFailure.unavailable;
        return _parseDiscovery(response.data);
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
    final updatedAt = DateTime.tryParse(updated);
    if (updatedAt == null || !updatedAt.isUtc) {
      throw InstanceFailure.unexpectedResponse;
    }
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
          final item = parseCatalogTitle({...rawItem, 'status': null});
          if (item.key.type != type) throw InstanceFailure.unexpectedResponse;
          final poster = rawItem['poster'];
          items.putIfAbsent(
            item.key,
            () => (
              title: item,
              poster: poster is String && _simklPoster.hasMatch(poster)
                  ? poster
                  : null,
            ),
          );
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
