import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../app/providers.dart';
import 'title_detail_api.dart';
import 'title_detail_models.dart';
import 'title_detail_repository.dart';

final titleDetailApiProvider = Provider<TitleDetailApi>((ref) {
  return TitleDetailApi(ref.watch(apiClientProvider));
});

final titleDetailRepositoryProvider = Provider<TitleDetailRepository>((ref) {
  return TitleDetailRepository(ref.watch(titleDetailApiProvider));
});

final titleDetailProvider = FutureProvider.family<TitleDetail, String>((
  ref,
  titleId,
) {
  return ref.watch(titleDetailRepositoryProvider).getDetail(titleId);
});
