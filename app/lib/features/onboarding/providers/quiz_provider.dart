import 'package:dio/dio.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:milo/features/onboarding/data/models/onboarding_poster.dart';
import 'package:milo/features/onboarding/data/models/quiz_models.dart';
import 'package:milo/features/onboarding/data/quiz_repository.dart';
import 'package:milo/app/providers.dart';
import 'package:milo/core/api/api_client.dart';

/// Repository provider
final quizRepositoryProvider = Provider<QuizRepository>((ref) {
  final apiClient = ref.watch(apiClientProvider);
  return QuizRepository(apiClient);
});

/// Onboarding status provider
final onboardingStatusProvider = FutureProvider<OnboardingStatus>((ref) async {
  final repository = ref.watch(quizRepositoryProvider);
  return repository.getOnboardingStatus();
});

/// Quiz questions provider
final quizQuestionsProvider = FutureProvider<List<QuizQuestion>>((ref) async {
  final repository = ref.watch(quizRepositoryProvider);
  return repository.getQuestions();
});

final onboardingPostersProvider = FutureProvider<List<OnboardingPoster>>((
  ref,
) async {
  final repository = ref.watch(quizRepositoryProvider);
  return repository.getPosterFeed();
});

typedef ContentOptionsRequest = ({String genre, String? contentIntent});

/// Content options provider (for content grid questions)
final contentOptionsProvider =
    FutureProvider.family<List<ContentOption>, ContentOptionsRequest>((
      ref,
      request,
    ) async {
      final repository = ref.watch(quizRepositoryProvider);
      return repository.getContentOptions(
        request.genre,
        contentIntent: request.contentIntent,
      );
    });

/// Onboarding intent provider
final onboardingIntentProvider = Provider<String?>((ref) {
  return ref
      .watch(onboardingStatusProvider)
      .maybeWhen(data: (status) => status.contentIntent, orElse: () => null);
});

final setOnboardingIntentProvider = Provider<Future<void> Function(String)>((
  ref,
) {
  final repository = ref.watch(quizRepositoryProvider);
  return (intent) => repository.setContentIntent(intent);
});

/// Quiz state notifier for managing quiz flow
class QuizNotifier extends StateNotifier<QuizState> {
  final QuizRepository _repository;

  QuizNotifier(this._repository) : super(const QuizState());

  Future<void> loadQuestions() async {
    state = state.copyWith(error: null);

    try {
      final questions = await _repository.getQuestions();
      state = state.copyWith(questions: questions, currentIndex: 0);
    } on DioException catch (e) {
      state = state.copyWith(error: e.userMessage);
    } catch (_) {
      state = state.copyWith(error: 'Could not load the quiz.');
    }
  }

  void setNickname(String nickname) {
    state = state.copyWith(nickname: nickname);
  }

  void answerQuestion(String questionId, List<String> values) {
    final newAnswers = Map<String, List<String>>.from(state.answers);
    newAnswers[questionId] = values;
    state = state.copyWith(answers: newAnswers);
  }

  void nextQuestion() {
    if (state.currentIndex < state.questions.length) {
      state = state.copyWith(currentIndex: state.currentIndex + 1);
    }
  }

  void previousQuestion() {
    if (state.currentIndex > 0) {
      state = state.copyWith(currentIndex: state.currentIndex - 1);
    }
  }

  Future<bool> submitQuiz() async {
    if (state.nickname == null || state.nickname!.isEmpty) {
      state = state.copyWith(error: 'Please enter a nickname');
      return false;
    }

    state = state.copyWith(isSubmitting: true, error: null);

    try {
      final answers = state.answers.entries
          .map((e) => QuizAnswer(questionId: e.key, values: e.value))
          .toList();

      await _repository.submitQuiz(
        SubmitQuizRequest(nickname: state.nickname!, answers: answers),
      );

      state = state.copyWith(isSubmitting: false);
      return true;
    } on DioException catch (e) {
      state = state.copyWith(isSubmitting: false, error: e.userMessage);
      return false;
    } catch (_) {
      state = state.copyWith(
        isSubmitting: false,
        error: 'Could not save your taste profile. Please try again.',
      );
      return false;
    }
  }

  void reset() {
    state = const QuizState();
  }
}

/// Quiz state provider
final quizNotifierProvider = StateNotifierProvider<QuizNotifier, QuizState>((
  ref,
) {
  final repository = ref.watch(quizRepositoryProvider);
  return QuizNotifier(repository);
});
