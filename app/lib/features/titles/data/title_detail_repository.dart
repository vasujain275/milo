import 'title_detail_api.dart';
import 'title_detail_models.dart';

class TitleDetailRepository {
  TitleDetailRepository(this._api);

  final TitleDetailApi _api;

  Future<TitleDetail> getDetail(String titleId) => _api.getTitleDetail(titleId);
}
