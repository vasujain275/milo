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
}
