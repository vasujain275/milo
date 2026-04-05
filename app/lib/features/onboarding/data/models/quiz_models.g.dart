// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'quiz_models.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

_$QuizQuestionImpl _$$QuizQuestionImplFromJson(Map<String, dynamic> json) =>
    _$QuizQuestionImpl(
      id: json['id'] as String,
      type: $enumDecode(_$QuestionTypeEnumMap, json['type']),
      prompt: json['prompt'] as String,
      miloMessage: json['milo_message'] as String,
      options:
          (json['options'] as List<dynamic>?)
              ?.map((e) => QuizOption.fromJson(e as Map<String, dynamic>))
              .toList() ??
          const [],
      genre: json['genre'] as String?,
      minSelect: (json['min_select'] as num?)?.toInt(),
      maxSelect: (json['max_select'] as num?)?.toInt(),
    );

Map<String, dynamic> _$$QuizQuestionImplToJson(_$QuizQuestionImpl instance) =>
    <String, dynamic>{
      'id': instance.id,
      'type': _$QuestionTypeEnumMap[instance.type]!,
      'prompt': instance.prompt,
      'milo_message': instance.miloMessage,
      'options': instance.options,
      'genre': instance.genre,
      'min_select': instance.minSelect,
      'max_select': instance.maxSelect,
    };

const _$QuestionTypeEnumMap = {
  QuestionType.singleChoice: 'single_choice',
  QuestionType.movieGrid: 'movie_grid',
  QuestionType.multiChip: 'multi_chip',
};

_$QuizOptionImpl _$$QuizOptionImplFromJson(Map<String, dynamic> json) =>
    _$QuizOptionImpl(
      value: json['value'] as String,
      label: json['label'] as String,
      icon: json['icon'] as String?,
      description: json['description'] as String?,
    );

Map<String, dynamic> _$$QuizOptionImplToJson(_$QuizOptionImpl instance) =>
    <String, dynamic>{
      'value': instance.value,
      'label': instance.label,
      'icon': instance.icon,
      'description': instance.description,
    };

_$MovieOptionImpl _$$MovieOptionImplFromJson(Map<String, dynamic> json) =>
    _$MovieOptionImpl(
      id: (json['id'] as num).toInt(),
      title: json['title'] as String,
      posterUrl: json['poster_url'] as String,
      year: (json['year'] as num).toInt(),
    );

Map<String, dynamic> _$$MovieOptionImplToJson(_$MovieOptionImpl instance) =>
    <String, dynamic>{
      'id': instance.id,
      'title': instance.title,
      'poster_url': instance.posterUrl,
      'year': instance.year,
    };

_$QuizAnswerImpl _$$QuizAnswerImplFromJson(Map<String, dynamic> json) =>
    _$QuizAnswerImpl(
      questionId: json['question_id'] as String,
      values: (json['values'] as List<dynamic>)
          .map((e) => e as String)
          .toList(),
    );

Map<String, dynamic> _$$QuizAnswerImplToJson(_$QuizAnswerImpl instance) =>
    <String, dynamic>{
      'question_id': instance.questionId,
      'values': instance.values,
    };

_$SubmitQuizRequestImpl _$$SubmitQuizRequestImplFromJson(
  Map<String, dynamic> json,
) => _$SubmitQuizRequestImpl(
  nickname: json['nickname'] as String,
  answers: (json['answers'] as List<dynamic>)
      .map((e) => QuizAnswer.fromJson(e as Map<String, dynamic>))
      .toList(),
);

Map<String, dynamic> _$$SubmitQuizRequestImplToJson(
  _$SubmitQuizRequestImpl instance,
) => <String, dynamic>{
  'nickname': instance.nickname,
  'answers': instance.answers,
};

_$OnboardingStatusImpl _$$OnboardingStatusImplFromJson(
  Map<String, dynamic> json,
) => _$OnboardingStatusImpl(
  completed: json['completed'] as bool,
  completedAt: json['completed_at'] == null
      ? null
      : DateTime.parse(json['completed_at'] as String),
  nickname: json['nickname'] as String?,
  providerConnectionsShown:
      json['provider_connections_shown'] as bool? ?? false,
);

Map<String, dynamic> _$$OnboardingStatusImplToJson(
  _$OnboardingStatusImpl instance,
) => <String, dynamic>{
  'completed': instance.completed,
  'completed_at': instance.completedAt?.toIso8601String(),
  'nickname': instance.nickname,
  'provider_connections_shown': instance.providerConnectionsShown,
};
