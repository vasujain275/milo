import 'package:freezed_annotation/freezed_annotation.dart';

part 'quiz_models.freezed.dart';
part 'quiz_models.g.dart';

enum QuestionType {
  @JsonValue('single_choice')
  singleChoice,
  @JsonValue('movie_grid')
  movieGrid,
  @JsonValue('multi_chip')
  multiChip,
}

@freezed
class QuizQuestion with _$QuizQuestion {
  const factory QuizQuestion({
    required String id,
    required QuestionType type,
    required String prompt,
    // ignore: invalid_annotation_target
    @JsonKey(name: 'milo_message') required String miloMessage,
    @Default([]) List<QuizOption> options,
    String? genre,
    // ignore: invalid_annotation_target
    @JsonKey(name: 'min_select') int? minSelect,
    // ignore: invalid_annotation_target
    @JsonKey(name: 'max_select') int? maxSelect,
  }) = _QuizQuestion;

  factory QuizQuestion.fromJson(Map<String, dynamic> json) =>
      _$QuizQuestionFromJson(json);
}

@freezed
class QuizOption with _$QuizOption {
  const factory QuizOption({
    required String value,
    required String label,
    String? icon,
    String? description,
  }) = _QuizOption;

  factory QuizOption.fromJson(Map<String, dynamic> json) =>
      _$QuizOptionFromJson(json);
}

@freezed
class ContentOption with _$ContentOption {
  const factory ContentOption({
    required String id,
    required String provider,
    // ignore: invalid_annotation_target
    @JsonKey(name: 'content_type') required String contentType,
    required String title,
    // ignore: invalid_annotation_target
    @JsonKey(name: 'poster_url') required String posterUrl,
    required int year,
  }) = _ContentOption;

  factory ContentOption.fromJson(Map<String, dynamic> json) =>
      _$ContentOptionFromJson(json);
}

@freezed
class QuizAnswer with _$QuizAnswer {
  const factory QuizAnswer({
    // ignore: invalid_annotation_target
    @JsonKey(name: 'question_id') required String questionId,
    required List<String> values,
  }) = _QuizAnswer;

  factory QuizAnswer.fromJson(Map<String, dynamic> json) =>
      _$QuizAnswerFromJson(json);
}

@freezed
class SubmitQuizRequest with _$SubmitQuizRequest {
  const factory SubmitQuizRequest({
    required String nickname,
    required List<QuizAnswer> answers,
  }) = _SubmitQuizRequest;

  factory SubmitQuizRequest.fromJson(Map<String, dynamic> json) =>
      _$SubmitQuizRequestFromJson(json);
}

@freezed
class OnboardingStatus with _$OnboardingStatus {
  const factory OnboardingStatus({
    required bool completed,
    // ignore: invalid_annotation_target
    @JsonKey(name: 'completed_at') DateTime? completedAt,
    String? nickname,
    // ignore: invalid_annotation_target
    @JsonKey(name: 'content_intent') String? contentIntent,
  }) = _OnboardingStatus;

  factory OnboardingStatus.fromJson(Map<String, dynamic> json) =>
      _$OnboardingStatusFromJson(json);
}

/// Local state for tracking quiz progress
class QuizState {
  final List<QuizQuestion> questions;
  final int currentIndex;
  final Map<String, List<String>> answers;
  final String? nickname;
  final bool isSubmitting;
  final String? error;

  const QuizState({
    this.questions = const [],
    this.currentIndex = 0,
    this.answers = const {},
    this.nickname,
    this.isSubmitting = false,
    this.error,
  });

  QuizState copyWith({
    List<QuizQuestion>? questions,
    int? currentIndex,
    Map<String, List<String>>? answers,
    String? nickname,
    bool? isSubmitting,
    String? error,
  }) {
    return QuizState(
      questions: questions ?? this.questions,
      currentIndex: currentIndex ?? this.currentIndex,
      answers: answers ?? this.answers,
      nickname: nickname ?? this.nickname,
      isSubmitting: isSubmitting ?? this.isSubmitting,
      error: error,
    );
  }

  QuizQuestion? get currentQuestion =>
      currentIndex < questions.length ? questions[currentIndex] : null;

  bool get isComplete => currentIndex >= questions.length;

  double get progress =>
      questions.isEmpty ? 0 : (currentIndex / questions.length);
}
