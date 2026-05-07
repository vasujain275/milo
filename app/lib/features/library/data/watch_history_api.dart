import '../../../core/api/api_client.dart';
import 'library_models.dart';

class WatchHistoryApi {
  WatchHistoryApi(this._client);

  final ApiClient _client;

  Future<List<WatchHistoryItemDto>> fetchHistory() async {
    final response = await _client.dio.get('/watch/history');
    final data = response.data['data'] as List<dynamic>;
    return data
        .map(
          (item) => WatchHistoryItemDto.fromJson(item as Map<String, dynamic>),
        )
        .toList();
  }

  Future<List<WatchlistItemDto>> fetchWatchlist() async {
    final response = await _client.dio.get('/watchlist');
    final data = response.data['data'] as List<dynamic>;
    return data
        .map((item) => WatchlistItemDto.fromJson(item as Map<String, dynamic>))
        .toList();
  }

  Future<bool> deleteWatchlistItem(String titleId) async {
    final response = await _client.dio.delete('/watchlist/$titleId');
    final data = response.data['data'];
    return data is Map && data['deleted'] == true;
  }
}
