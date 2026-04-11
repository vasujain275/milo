import 'discover_api.dart';
import 'discover_models.dart';

class DiscoverRepository {
  DiscoverRepository(this._api);

  final DiscoverApi _api;

  Future<DiscoverFeed> getFeed() => _api.getDiscoverFeed();

  Future<DiscoverFeed> refreshFeed() => _api.refreshDiscoverFeed();

  Future<DiscoverActionResponse> postAction(DiscoverActionRequest request) {
    return _api.postDiscoverAction(request);
  }
}
