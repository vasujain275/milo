import '../../catalog/data/catalog_repository.dart';
import '../../instance/controller/instance_controller.dart';
import 'discovery_repository.dart';

enum RecommendationFeedbackAction { loved, notForMe, notTonight }

enum RecommendationFeedbackReason {
  tooSlow,
  tooDark,
  tooLong,
  wrongMood,
  notMyGenre,
}

String recommendationFeedbackActionName(RecommendationFeedbackAction action) =>
    switch (action) {
      RecommendationFeedbackAction.loved => 'loved',
      RecommendationFeedbackAction.notForMe => 'not_for_me',
      RecommendationFeedbackAction.notTonight => 'not_tonight',
    };

String recommendationFeedbackReasonName(RecommendationFeedbackReason reason) =>
    switch (reason) {
      RecommendationFeedbackReason.tooSlow => 'too_slow',
      RecommendationFeedbackReason.tooDark => 'too_dark',
      RecommendationFeedbackReason.tooLong => 'too_long',
      RecommendationFeedbackReason.wrongMood => 'wrong_mood',
      RecommendationFeedbackReason.notMyGenre => 'not_my_genre',
    };

enum RecommendationFeedbackFailure {
  unavailable,
  rejected,
  alreadyRecorded,
  invalidResponse,
}

Future<void> submitRecommendationFeedback({
  required InstanceController instance,
  required Object session,
  required String requestId,
  required String candidateImpressionId,
  required CatalogMedia mediaType,
  required String simklItemId,
  required RecommendationFeedbackAction action,
  RecommendationFeedbackReason? reason,
}) async {
  if (normalizeCandidateImpressionId(requestId) != requestId ||
      normalizeCandidateImpressionId(candidateImpressionId) !=
          candidateImpressionId ||
      !RegExp(r'^[1-9][0-9]*$').hasMatch(simklItemId) ||
      (reason != null && action != RecommendationFeedbackAction.notForMe)) {
    throw RecommendationFeedbackFailure.invalidResponse;
  }
  await instance.withVerifiedSession(session, (api, token) async {
    final response = await api.submitRecommendationFeedback(token, {
      'request_id': requestId,
      'candidate_impression_id': candidateImpressionId,
      'media_type': mediaType.name,
      'simkl_item_id': simklItemId,
      'action': recommendationFeedbackActionName(action),
      if (reason != null) 'reason': recommendationFeedbackReasonName(reason),
    });
    if (response.statusCode != null && response.statusCode! >= 500) {
      throw RecommendationFeedbackFailure.unavailable;
    }
    if (response.statusCode == 404 || response.statusCode == 409) {
      throw RecommendationFeedbackFailure.alreadyRecorded;
    }
    if (response.statusCode != 200) {
      throw RecommendationFeedbackFailure.rejected;
    }
    final data = response.data;
    if (data is! Map ||
        data['request_id'] != requestId ||
        data['candidate_impression_id'] != candidateImpressionId ||
        data['action'] != recommendationFeedbackActionName(action) ||
        !const {'solo', 'group_session'}.contains(data['scope']) ||
        data['expires_at'] is! String ||
        DateTime.tryParse(data['expires_at'] as String) == null) {
      throw RecommendationFeedbackFailure.invalidResponse;
    }
  });
}
