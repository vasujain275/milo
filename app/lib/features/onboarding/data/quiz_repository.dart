import 'package:dio/dio.dart';
import 'package:milo/features/onboarding/data/models/onboarding_poster.dart';
import 'package:milo/features/onboarding/data/models/quiz_models.dart';
import 'package:milo/core/api/api_client.dart';

class QuizRepository {
  final ApiClient _client;

  QuizRepository(this._client);

  Dio get _dio => _client.dio;

  Future<List<QuizQuestion>> getQuestions() async {
    final response = await _dio.get('/onboarding/quiz/questions');
    final data = response.data['data'] as Map<String, dynamic>;
    final questionsJson = data['questions'] as List<dynamic>;
    return questionsJson
        .map((json) => QuizQuestion.fromJson(json as Map<String, dynamic>))
        .toList();
  }

  Future<List<OnboardingPoster>> getPosterFeed({
    String intent = 'mixed',
    int limit = 24,
  }) async {
    final response = await _dio.get(
      '/onboarding/posters',
      queryParameters: {'intent': intent, 'limit': limit},
    );
    final data = response.data['data'] as Map<String, dynamic>;
    final postersJson = data['items'] as List<dynamic>;
    return postersJson
        .map((json) => OnboardingPoster.fromJson(json as Map<String, dynamic>))
        .where((poster) => poster.posterUrl.isNotEmpty)
        .toList();
  }

  Future<List<ContentOption>> getContentOptions(
    String genre, {
    String? contentIntent,
  }) async {
    final queryParameters = <String, dynamic>{};
    if (contentIntent != null) {
      queryParameters['content_intent'] = contentIntent;
    }

    final response = await _dio.get(
      '/onboarding/quiz/content/$genre',
      queryParameters: queryParameters,
    );
    final data = response.data['data'] as Map<String, dynamic>;
    final moviesJson = data['items'] as List<dynamic>;
    return moviesJson
        .map((json) => ContentOption.fromJson(json as Map<String, dynamic>))
        .toList();
  }

  Future<void> submitQuiz(SubmitQuizRequest request) async {
    await _dio.post('/onboarding/quiz/submit', data: request.toJson());
  }

  Future<void> setContentIntent(String contentIntent) async {
    await _dio.put(
      '/onboarding/intent',
      data: {'content_intent': contentIntent},
    );
  }

  Future<OnboardingStatus> getOnboardingStatus() async {
    final response = await _dio.get('/onboarding/status');
    final data = response.data['data'] as Map<String, dynamic>;
    return OnboardingStatus.fromJson(data);
  }
}
