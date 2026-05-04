import 'package:dio/dio.dart';

import '../../../core/api/api_client.dart';
import '../../../core/cache/discover_cache.dart';
import 'discover_api.dart';
import 'discover_models.dart';

class DiscoverRepository {
  DiscoverRepository(this._api, {DiscoverCache? cache})
    : _cache = cache ?? DiscoverCache();

  final DiscoverApi _api;
  final DiscoverCache _cache;

  Future<DiscoverFeed> getFeed() async {
    return _getFeed(fetch: _api.getDiscoverFeed);
  }

  Future<DiscoverFeed> refreshFeed() async {
    return _getFeed(fetch: _api.refreshDiscoverFeed);
  }

  Future<DiscoverActionResponse> postAction(DiscoverActionRequest request) {
    return _api.postDiscoverAction(request);
  }

  Future<DiscoverFeed> _getFeed({
    required Future<DiscoverFeed> Function() fetch,
  }) async {
    try {
      final feed = await fetch();
      try {
        await _cache.writeFeed(feed);
      } catch (_) {}
      return feed;
    } on DioException catch (error) {
      if (!error.isNetworkFailure) rethrow;

      final cachedFeed = await _cache.readFeed();
      if (cachedFeed != null) {
        return cachedFeed.copyWith(isStale: true);
      }

      rethrow;
    }
  }
}
