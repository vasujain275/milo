import 'package:dio/dio.dart';

import '../../../core/api/api_client.dart';
import '../../../core/cache/title_detail_cache.dart';
import 'title_detail_api.dart';
import 'title_detail_models.dart';

class TitleDetailRepository {
  TitleDetailRepository(this._api, {TitleDetailCache? cache})
    : _cache = cache ?? TitleDetailCache();

  final TitleDetailApi _api;
  final TitleDetailCache _cache;

  Future<TitleDetail> getDetail(String titleId) async {
    try {
      final detail = await _api.getTitleDetail(titleId);
      try {
        await _cache.writeDetail(detail);
      } catch (_) {}
      return detail;
    } on Exception catch (error) {
      if (!_isNetworkFailure(error)) rethrow;

      final cachedDetail = await _cache.readDetail(titleId);
      if (cachedDetail != null) {
        return cachedDetail;
      }

      rethrow;
    }
  }

  Future<void> prefetchDetails(
    Iterable<String> titleIds, {
    int maxCount = 4,
  }) async {
    final uniqueTitleIds = <String>[];
    for (final titleId in titleIds) {
      if (titleId.isEmpty || uniqueTitleIds.contains(titleId)) continue;
      uniqueTitleIds.add(titleId);
      if (uniqueTitleIds.length >= maxCount) break;
    }

    for (final titleId in uniqueTitleIds) {
      try {
        await getDetail(titleId);
      } catch (_) {}
    }
  }

  bool _isNetworkFailure(Object error) {
    return error is DioException && error.isNetworkFailure;
  }
}
