import 'package:dio/dio.dart';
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

  Future<List<MovieOption>> getMovieOptions(String genre) async {
    final response = await _dio.get('/onboarding/quiz/movies/$genre');
    final data = response.data['data'] as Map<String, dynamic>;
    final moviesJson = data['movies'] as List<dynamic>;
    return moviesJson
        .map((json) => MovieOption.fromJson(json as Map<String, dynamic>))
        .toList();
  }

  Future<List<MovieOption>> getContentOptions(String type, String genre) async {
    final response = await _dio.get(
      '/onboarding/quiz/movies/$genre',
      queryParameters: {'types': type},
    );
    final data = response.data['data'] as Map<String, dynamic>;
    final moviesJson = data['movies'] as List<dynamic>;
    return moviesJson
        .map((json) => MovieOption.fromJson(json as Map<String, dynamic>))
        .toList();
  }

  /// Fetches content options for multiple types in a single request
  Future<List<MovieOption>> getMixedContentOptions(
    List<String> types,
    String genre,
  ) async {
    final response = await _dio.get(
      '/onboarding/quiz/movies/$genre',
      queryParameters: {'types': types.join(',')},
    );
    final data = response.data['data'] as Map<String, dynamic>;
    final moviesJson = data['movies'] as List<dynamic>;
    return moviesJson
        .map((json) => MovieOption.fromJson(json as Map<String, dynamic>))
        .toList();
  }

  Future<void> submitQuiz(SubmitQuizRequest request) async {
    await _dio.post('/onboarding/quiz/submit', data: request.toJson());
  }

  Future<OnboardingStatus> getOnboardingStatus() async {
    final response = await _dio.get('/onboarding/status');
    final data = response.data['data'] as Map<String, dynamic>;
    return OnboardingStatus.fromJson(data);
  }
}
