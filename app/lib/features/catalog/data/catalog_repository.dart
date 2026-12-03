import 'dart:async';
import 'dart:convert';

import 'package:dio/dio.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../instance/controller/instance_controller.dart';
import '../../instance/data/instance_api.dart';

enum CatalogMedia { movie, show, anime }

typedef CatalogKey = ({CatalogMedia type, String id});
typedef CatalogTitle = ({
  CatalogKey key,
  String title,
  int? year,
  String? status,
  String? poster,
});

final _catalogPoster = RegExp(
  r'^https://simkl\.in/posters/[0-9]{2}/[A-Za-z0-9]{1,64}_m\.jpg$',
);

String? parseCatalogPoster(Object? value) =>
    value is String && _catalogPoster.hasMatch(value) ? value : null;

CatalogKey? parseCatalogKey(String? type, String? id) {
  if (id == null || !RegExp(r'^[1-9][0-9]*$').hasMatch(id)) return null;
  final media = parseCatalogMedia(type);
  return media == null ? null : (type: media, id: id);
}

CatalogMedia? parseCatalogMedia(String? type) => switch (type) {
  'movie' => CatalogMedia.movie,
  'show' => CatalogMedia.show,
  'anime' => CatalogMedia.anime,
  _ => null,
};

String catalogTitleIdentity(CatalogTitle item, {bool includeId = true}) => [
  switch (item.key.type) {
    CatalogMedia.movie => 'Movie',
    CatalogMedia.show => 'TV show',
    CatalogMedia.anime => 'Anime',
  },
  if (item.year case final year?) '$year',
  if (includeId) 'SIMKL ID ${item.key.id}',
].join(' · ');

const catalogQueryHint = 'Enter a title to search SIMKL.';
const catalogMaximumPage = 20;

String? catalogQueryValidation(String query) =>
    switch (utf8.encode(query).length) {
      < 2 => catalogQueryHint,
      > 200 => 'This search is too long. Shorten the title and try again.',
      _ => null,
    };

typedef CatalogSearchKey = ({
  Object session,
  String query,
  int page,
  CancelToken cancel,
});
typedef CatalogPage = ({List<CatalogTitle> items, bool hasMore});
typedef CatalogFailure = ({String message, DateTime? retryAt});

String catalogFailureMessage(Object failure) => failure is CatalogFailure
    ? failure.message
    : 'SIMKL is unavailable. Try again.';

final catalogSearchProvider = FutureProvider.autoDispose
    .family<CatalogPage, CatalogSearchKey>((ref, key) async {
      final cancel = key.cancel;
      final delay = Completer<void>();
      final timer = Timer(const Duration(milliseconds: 350), delay.complete);
      final instance = ref.read(instanceControllerProvider.notifier);
      ref.onDispose(() {
        timer.cancel();
        cancel.cancel();
        if (!delay.isCompleted) delay.complete();
      });
      await delay.future;
      if (cancel.isCancelled) throw InstanceFailure.unavailable;

      return instance.withVerifiedSession(key.session, (api, token) async {
        final response = await api.searchCatalog(token, {
          'q': key.query,
          'type': 'all',
          'page': '${key.page}',
          'limit': '10',
        }, cancel);
        if (readCatalogResponse(response)
            case {
              'items': final List<Object?> items,
              'page': final int page,
              'has_more': final bool hasMore,
            }
            when page == key.page && items.length <= 10) {
          final titles = <CatalogKey, CatalogTitle>{};
          for (final value in items) {
            final item = parseCatalogTitle(value);
            titles.putIfAbsent(item.key, () => item);
          }
          return (
            items: titles.values.toList(growable: false),
            hasMore: hasMore,
          );
        }
        throw InstanceFailure.unexpectedResponse;
      });
    });

Object? readCatalogResponse(Response<dynamic> response) {
  switch (response.statusCode) {
    case 200:
      return response.data;
    case 404:
      throw (message: 'This title is unavailable on SIMKL.', retryAt: null);
    case 429:
      throw (
        message: 'SIMKL limited requests. Try again later.',
        retryAt: catalogRetryAfter(response.headers.value('retry-after')),
      );
    default:
      throw InstanceFailure.unavailable;
  }
}

DateTime? catalogRetryAfter(String? value) {
  final seconds = value == null ? null : int.tryParse(value);
  if (seconds == null || seconds < 0) return null;
  return DateTime.now().add(Duration(seconds: seconds));
}

CatalogTitle parseCatalogTitle(Object? data) {
  if (data
      case {
        'type': final String type,
        'id': final String id,
        'title': final String title,
        'year': final int? year,
        'status': final String? status,
      }
      when title.trim().isNotEmpty) {
    final key = parseCatalogKey(type, id);
    if (key != null) {
      return (
        key: key,
        title: title,
        year: year,
        status: status,
        poster: parseCatalogPoster(data['poster']),
      );
    }
  }
  throw InstanceFailure.unexpectedResponse;
}
