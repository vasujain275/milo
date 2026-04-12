import '../../../core/api/api_client.dart';
import 'title_detail_models.dart';

class TitleDetailApi {
  TitleDetailApi(this._client);

  final ApiClient _client;

  Future<TitleDetail> getTitleDetail(String titleId) async {
    final response = await _client.dio.get('/titles/$titleId/detail');
    return TitleDetail.fromJson(response.data['data'] as Map<String, dynamic>);
  }
}
