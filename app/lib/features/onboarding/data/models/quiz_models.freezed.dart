// coverage:ignore-file
// GENERATED CODE - DO NOT MODIFY BY HAND
// ignore_for_file: type=lint
// ignore_for_file: unused_element, deprecated_member_use, deprecated_member_use_from_same_package, use_function_type_syntax_for_parameters, unnecessary_const, avoid_init_to_null, invalid_override_different_default_values_named, prefer_expression_function_bodies, annotate_overrides, invalid_annotation_target, unnecessary_question_mark

part of 'quiz_models.dart';

// **************************************************************************
// FreezedGenerator
// **************************************************************************

T _$identity<T>(T value) => value;

final _privateConstructorUsedError = UnsupportedError(
  'It seems like you constructed your class using `MyClass._()`. This constructor is only meant to be used by freezed and you are not supposed to need it nor use it.\nPlease check the documentation here for more information: https://github.com/rrousselGit/freezed#adding-getters-and-methods-to-our-models',
);

QuizQuestion _$QuizQuestionFromJson(Map<String, dynamic> json) {
  return _QuizQuestion.fromJson(json);
}

/// @nodoc
mixin _$QuizQuestion {
  String get id => throw _privateConstructorUsedError;
  QuestionType get type => throw _privateConstructorUsedError;
  String get prompt =>
      throw _privateConstructorUsedError; // ignore: invalid_annotation_target
  @JsonKey(name: 'milo_message')
  String get miloMessage => throw _privateConstructorUsedError;
  List<QuizOption> get options => throw _privateConstructorUsedError;
  String? get genre =>
      throw _privateConstructorUsedError; // ignore: invalid_annotation_target
  @JsonKey(name: 'min_select')
  int? get minSelect => throw _privateConstructorUsedError; // ignore: invalid_annotation_target
  @JsonKey(name: 'max_select')
  int? get maxSelect => throw _privateConstructorUsedError;

  /// Serializes this QuizQuestion to a JSON map.
  Map<String, dynamic> toJson() => throw _privateConstructorUsedError;

  /// Create a copy of QuizQuestion
  /// with the given fields replaced by the non-null parameter values.
  @JsonKey(includeFromJson: false, includeToJson: false)
  $QuizQuestionCopyWith<QuizQuestion> get copyWith =>
      throw _privateConstructorUsedError;
}

/// @nodoc
abstract class $QuizQuestionCopyWith<$Res> {
  factory $QuizQuestionCopyWith(
    QuizQuestion value,
    $Res Function(QuizQuestion) then,
  ) = _$QuizQuestionCopyWithImpl<$Res, QuizQuestion>;
  @useResult
  $Res call({
    String id,
    QuestionType type,
    String prompt,
    @JsonKey(name: 'milo_message') String miloMessage,
    List<QuizOption> options,
    String? genre,
    @JsonKey(name: 'min_select') int? minSelect,
    @JsonKey(name: 'max_select') int? maxSelect,
  });
}

/// @nodoc
class _$QuizQuestionCopyWithImpl<$Res, $Val extends QuizQuestion>
    implements $QuizQuestionCopyWith<$Res> {
  _$QuizQuestionCopyWithImpl(this._value, this._then);

  // ignore: unused_field
  final $Val _value;
  // ignore: unused_field
  final $Res Function($Val) _then;

  /// Create a copy of QuizQuestion
  /// with the given fields replaced by the non-null parameter values.
  @pragma('vm:prefer-inline')
  @override
  $Res call({
    Object? id = null,
    Object? type = null,
    Object? prompt = null,
    Object? miloMessage = null,
    Object? options = null,
    Object? genre = freezed,
    Object? minSelect = freezed,
    Object? maxSelect = freezed,
  }) {
    return _then(
      _value.copyWith(
            id: null == id
                ? _value.id
                : id // ignore: cast_nullable_to_non_nullable
                      as String,
            type: null == type
                ? _value.type
                : type // ignore: cast_nullable_to_non_nullable
                      as QuestionType,
            prompt: null == prompt
                ? _value.prompt
                : prompt // ignore: cast_nullable_to_non_nullable
                      as String,
            miloMessage: null == miloMessage
                ? _value.miloMessage
                : miloMessage // ignore: cast_nullable_to_non_nullable
                      as String,
            options: null == options
                ? _value.options
                : options // ignore: cast_nullable_to_non_nullable
                      as List<QuizOption>,
            genre: freezed == genre
                ? _value.genre
                : genre // ignore: cast_nullable_to_non_nullable
                      as String?,
            minSelect: freezed == minSelect
                ? _value.minSelect
                : minSelect // ignore: cast_nullable_to_non_nullable
                      as int?,
            maxSelect: freezed == maxSelect
                ? _value.maxSelect
                : maxSelect // ignore: cast_nullable_to_non_nullable
                      as int?,
          )
          as $Val,
    );
  }
}

/// @nodoc
abstract class _$$QuizQuestionImplCopyWith<$Res>
    implements $QuizQuestionCopyWith<$Res> {
  factory _$$QuizQuestionImplCopyWith(
    _$QuizQuestionImpl value,
    $Res Function(_$QuizQuestionImpl) then,
  ) = __$$QuizQuestionImplCopyWithImpl<$Res>;
  @override
  @useResult
  $Res call({
    String id,
    QuestionType type,
    String prompt,
    @JsonKey(name: 'milo_message') String miloMessage,
    List<QuizOption> options,
    String? genre,
    @JsonKey(name: 'min_select') int? minSelect,
    @JsonKey(name: 'max_select') int? maxSelect,
  });
}

/// @nodoc
class __$$QuizQuestionImplCopyWithImpl<$Res>
    extends _$QuizQuestionCopyWithImpl<$Res, _$QuizQuestionImpl>
    implements _$$QuizQuestionImplCopyWith<$Res> {
  __$$QuizQuestionImplCopyWithImpl(
    _$QuizQuestionImpl _value,
    $Res Function(_$QuizQuestionImpl) _then,
  ) : super(_value, _then);

  /// Create a copy of QuizQuestion
  /// with the given fields replaced by the non-null parameter values.
  @pragma('vm:prefer-inline')
  @override
  $Res call({
    Object? id = null,
    Object? type = null,
    Object? prompt = null,
    Object? miloMessage = null,
    Object? options = null,
    Object? genre = freezed,
    Object? minSelect = freezed,
    Object? maxSelect = freezed,
  }) {
    return _then(
      _$QuizQuestionImpl(
        id: null == id
            ? _value.id
            : id // ignore: cast_nullable_to_non_nullable
                  as String,
        type: null == type
            ? _value.type
            : type // ignore: cast_nullable_to_non_nullable
                  as QuestionType,
        prompt: null == prompt
            ? _value.prompt
            : prompt // ignore: cast_nullable_to_non_nullable
                  as String,
        miloMessage: null == miloMessage
            ? _value.miloMessage
            : miloMessage // ignore: cast_nullable_to_non_nullable
                  as String,
        options: null == options
            ? _value._options
            : options // ignore: cast_nullable_to_non_nullable
                  as List<QuizOption>,
        genre: freezed == genre
            ? _value.genre
            : genre // ignore: cast_nullable_to_non_nullable
                  as String?,
        minSelect: freezed == minSelect
            ? _value.minSelect
            : minSelect // ignore: cast_nullable_to_non_nullable
                  as int?,
        maxSelect: freezed == maxSelect
            ? _value.maxSelect
            : maxSelect // ignore: cast_nullable_to_non_nullable
                  as int?,
      ),
    );
  }
}

/// @nodoc
@JsonSerializable()
class _$QuizQuestionImpl implements _QuizQuestion {
  const _$QuizQuestionImpl({
    required this.id,
    required this.type,
    required this.prompt,
    @JsonKey(name: 'milo_message') required this.miloMessage,
    final List<QuizOption> options = const [],
    this.genre,
    @JsonKey(name: 'min_select') this.minSelect,
    @JsonKey(name: 'max_select') this.maxSelect,
  }) : _options = options;

  factory _$QuizQuestionImpl.fromJson(Map<String, dynamic> json) =>
      _$$QuizQuestionImplFromJson(json);

  @override
  final String id;
  @override
  final QuestionType type;
  @override
  final String prompt;
  // ignore: invalid_annotation_target
  @override
  @JsonKey(name: 'milo_message')
  final String miloMessage;
  final List<QuizOption> _options;
  @override
  @JsonKey()
  List<QuizOption> get options {
    if (_options is EqualUnmodifiableListView) return _options;
    // ignore: implicit_dynamic_type
    return EqualUnmodifiableListView(_options);
  }

  @override
  final String? genre;
  // ignore: invalid_annotation_target
  @override
  @JsonKey(name: 'min_select')
  final int? minSelect;
  // ignore: invalid_annotation_target
  @override
  @JsonKey(name: 'max_select')
  final int? maxSelect;

  @override
  String toString() {
    return 'QuizQuestion(id: $id, type: $type, prompt: $prompt, miloMessage: $miloMessage, options: $options, genre: $genre, minSelect: $minSelect, maxSelect: $maxSelect)';
  }

  @override
  bool operator ==(Object other) {
    return identical(this, other) ||
        (other.runtimeType == runtimeType &&
            other is _$QuizQuestionImpl &&
            (identical(other.id, id) || other.id == id) &&
            (identical(other.type, type) || other.type == type) &&
            (identical(other.prompt, prompt) || other.prompt == prompt) &&
            (identical(other.miloMessage, miloMessage) ||
                other.miloMessage == miloMessage) &&
            const DeepCollectionEquality().equals(other._options, _options) &&
            (identical(other.genre, genre) || other.genre == genre) &&
            (identical(other.minSelect, minSelect) ||
                other.minSelect == minSelect) &&
            (identical(other.maxSelect, maxSelect) ||
                other.maxSelect == maxSelect));
  }

  @JsonKey(includeFromJson: false, includeToJson: false)
  @override
  int get hashCode => Object.hash(
    runtimeType,
    id,
    type,
    prompt,
    miloMessage,
    const DeepCollectionEquality().hash(_options),
    genre,
    minSelect,
    maxSelect,
  );

  /// Create a copy of QuizQuestion
  /// with the given fields replaced by the non-null parameter values.
  @JsonKey(includeFromJson: false, includeToJson: false)
  @override
  @pragma('vm:prefer-inline')
  _$$QuizQuestionImplCopyWith<_$QuizQuestionImpl> get copyWith =>
      __$$QuizQuestionImplCopyWithImpl<_$QuizQuestionImpl>(this, _$identity);

  @override
  Map<String, dynamic> toJson() {
    return _$$QuizQuestionImplToJson(this);
  }
}

abstract class _QuizQuestion implements QuizQuestion {
  const factory _QuizQuestion({
    required final String id,
    required final QuestionType type,
    required final String prompt,
    @JsonKey(name: 'milo_message') required final String miloMessage,
    final List<QuizOption> options,
    final String? genre,
    @JsonKey(name: 'min_select') final int? minSelect,
    @JsonKey(name: 'max_select') final int? maxSelect,
  }) = _$QuizQuestionImpl;

  factory _QuizQuestion.fromJson(Map<String, dynamic> json) =
      _$QuizQuestionImpl.fromJson;

  @override
  String get id;
  @override
  QuestionType get type;
  @override
  String get prompt; // ignore: invalid_annotation_target
  @override
  @JsonKey(name: 'milo_message')
  String get miloMessage;
  @override
  List<QuizOption> get options;
  @override
  String? get genre; // ignore: invalid_annotation_target
  @override
  @JsonKey(name: 'min_select')
  int? get minSelect; // ignore: invalid_annotation_target
  @override
  @JsonKey(name: 'max_select')
  int? get maxSelect;

  /// Create a copy of QuizQuestion
  /// with the given fields replaced by the non-null parameter values.
  @override
  @JsonKey(includeFromJson: false, includeToJson: false)
  _$$QuizQuestionImplCopyWith<_$QuizQuestionImpl> get copyWith =>
      throw _privateConstructorUsedError;
}

QuizOption _$QuizOptionFromJson(Map<String, dynamic> json) {
  return _QuizOption.fromJson(json);
}

/// @nodoc
mixin _$QuizOption {
  String get value => throw _privateConstructorUsedError;
  String get label => throw _privateConstructorUsedError;
  String? get icon => throw _privateConstructorUsedError;
  String? get description => throw _privateConstructorUsedError;

  /// Serializes this QuizOption to a JSON map.
  Map<String, dynamic> toJson() => throw _privateConstructorUsedError;

  /// Create a copy of QuizOption
  /// with the given fields replaced by the non-null parameter values.
  @JsonKey(includeFromJson: false, includeToJson: false)
  $QuizOptionCopyWith<QuizOption> get copyWith =>
      throw _privateConstructorUsedError;
}

/// @nodoc
abstract class $QuizOptionCopyWith<$Res> {
  factory $QuizOptionCopyWith(
    QuizOption value,
    $Res Function(QuizOption) then,
  ) = _$QuizOptionCopyWithImpl<$Res, QuizOption>;
  @useResult
  $Res call({String value, String label, String? icon, String? description});
}

/// @nodoc
class _$QuizOptionCopyWithImpl<$Res, $Val extends QuizOption>
    implements $QuizOptionCopyWith<$Res> {
  _$QuizOptionCopyWithImpl(this._value, this._then);

  // ignore: unused_field
  final $Val _value;
  // ignore: unused_field
  final $Res Function($Val) _then;

  /// Create a copy of QuizOption
  /// with the given fields replaced by the non-null parameter values.
  @pragma('vm:prefer-inline')
  @override
  $Res call({
    Object? value = null,
    Object? label = null,
    Object? icon = freezed,
    Object? description = freezed,
  }) {
    return _then(
      _value.copyWith(
            value: null == value
                ? _value.value
                : value // ignore: cast_nullable_to_non_nullable
                      as String,
            label: null == label
                ? _value.label
                : label // ignore: cast_nullable_to_non_nullable
                      as String,
            icon: freezed == icon
                ? _value.icon
                : icon // ignore: cast_nullable_to_non_nullable
                      as String?,
            description: freezed == description
                ? _value.description
                : description // ignore: cast_nullable_to_non_nullable
                      as String?,
          )
          as $Val,
    );
  }
}

/// @nodoc
abstract class _$$QuizOptionImplCopyWith<$Res>
    implements $QuizOptionCopyWith<$Res> {
  factory _$$QuizOptionImplCopyWith(
    _$QuizOptionImpl value,
    $Res Function(_$QuizOptionImpl) then,
  ) = __$$QuizOptionImplCopyWithImpl<$Res>;
  @override
  @useResult
  $Res call({String value, String label, String? icon, String? description});
}

/// @nodoc
class __$$QuizOptionImplCopyWithImpl<$Res>
    extends _$QuizOptionCopyWithImpl<$Res, _$QuizOptionImpl>
    implements _$$QuizOptionImplCopyWith<$Res> {
  __$$QuizOptionImplCopyWithImpl(
    _$QuizOptionImpl _value,
    $Res Function(_$QuizOptionImpl) _then,
  ) : super(_value, _then);

  /// Create a copy of QuizOption
  /// with the given fields replaced by the non-null parameter values.
  @pragma('vm:prefer-inline')
  @override
  $Res call({
    Object? value = null,
    Object? label = null,
    Object? icon = freezed,
    Object? description = freezed,
  }) {
    return _then(
      _$QuizOptionImpl(
        value: null == value
            ? _value.value
            : value // ignore: cast_nullable_to_non_nullable
                  as String,
        label: null == label
            ? _value.label
            : label // ignore: cast_nullable_to_non_nullable
                  as String,
        icon: freezed == icon
            ? _value.icon
            : icon // ignore: cast_nullable_to_non_nullable
                  as String?,
        description: freezed == description
            ? _value.description
            : description // ignore: cast_nullable_to_non_nullable
                  as String?,
      ),
    );
  }
}

/// @nodoc
@JsonSerializable()
class _$QuizOptionImpl implements _QuizOption {
  const _$QuizOptionImpl({
    required this.value,
    required this.label,
    this.icon,
    this.description,
  });

  factory _$QuizOptionImpl.fromJson(Map<String, dynamic> json) =>
      _$$QuizOptionImplFromJson(json);

  @override
  final String value;
  @override
  final String label;
  @override
  final String? icon;
  @override
  final String? description;

  @override
  String toString() {
    return 'QuizOption(value: $value, label: $label, icon: $icon, description: $description)';
  }

  @override
  bool operator ==(Object other) {
    return identical(this, other) ||
        (other.runtimeType == runtimeType &&
            other is _$QuizOptionImpl &&
            (identical(other.value, value) || other.value == value) &&
            (identical(other.label, label) || other.label == label) &&
            (identical(other.icon, icon) || other.icon == icon) &&
            (identical(other.description, description) ||
                other.description == description));
  }

  @JsonKey(includeFromJson: false, includeToJson: false)
  @override
  int get hashCode => Object.hash(runtimeType, value, label, icon, description);

  /// Create a copy of QuizOption
  /// with the given fields replaced by the non-null parameter values.
  @JsonKey(includeFromJson: false, includeToJson: false)
  @override
  @pragma('vm:prefer-inline')
  _$$QuizOptionImplCopyWith<_$QuizOptionImpl> get copyWith =>
      __$$QuizOptionImplCopyWithImpl<_$QuizOptionImpl>(this, _$identity);

  @override
  Map<String, dynamic> toJson() {
    return _$$QuizOptionImplToJson(this);
  }
}

abstract class _QuizOption implements QuizOption {
  const factory _QuizOption({
    required final String value,
    required final String label,
    final String? icon,
    final String? description,
  }) = _$QuizOptionImpl;

  factory _QuizOption.fromJson(Map<String, dynamic> json) =
      _$QuizOptionImpl.fromJson;

  @override
  String get value;
  @override
  String get label;
  @override
  String? get icon;
  @override
  String? get description;

  /// Create a copy of QuizOption
  /// with the given fields replaced by the non-null parameter values.
  @override
  @JsonKey(includeFromJson: false, includeToJson: false)
  _$$QuizOptionImplCopyWith<_$QuizOptionImpl> get copyWith =>
      throw _privateConstructorUsedError;
}

ContentOption _$ContentOptionFromJson(Map<String, dynamic> json) {
  return _ContentOption.fromJson(json);
}

/// @nodoc
mixin _$ContentOption {
  String get id => throw _privateConstructorUsedError;
  String get provider =>
      throw _privateConstructorUsedError; // ignore: invalid_annotation_target
  @JsonKey(name: 'content_type')
  String get contentType => throw _privateConstructorUsedError;
  String get title =>
      throw _privateConstructorUsedError; // ignore: invalid_annotation_target
  @JsonKey(name: 'poster_url')
  String get posterUrl => throw _privateConstructorUsedError;
  int get year => throw _privateConstructorUsedError;

  /// Serializes this ContentOption to a JSON map.
  Map<String, dynamic> toJson() => throw _privateConstructorUsedError;

  /// Create a copy of ContentOption
  /// with the given fields replaced by the non-null parameter values.
  @JsonKey(includeFromJson: false, includeToJson: false)
  $ContentOptionCopyWith<ContentOption> get copyWith =>
      throw _privateConstructorUsedError;
}

/// @nodoc
abstract class $ContentOptionCopyWith<$Res> {
  factory $ContentOptionCopyWith(
    ContentOption value,
    $Res Function(ContentOption) then,
  ) = _$ContentOptionCopyWithImpl<$Res, ContentOption>;
  @useResult
  $Res call({
    String id,
    String provider,
    @JsonKey(name: 'content_type') String contentType,
    String title,
    @JsonKey(name: 'poster_url') String posterUrl,
    int year,
  });
}

/// @nodoc
class _$ContentOptionCopyWithImpl<$Res, $Val extends ContentOption>
    implements $ContentOptionCopyWith<$Res> {
  _$ContentOptionCopyWithImpl(this._value, this._then);

  // ignore: unused_field
  final $Val _value;
  // ignore: unused_field
  final $Res Function($Val) _then;

  /// Create a copy of ContentOption
  /// with the given fields replaced by the non-null parameter values.
  @pragma('vm:prefer-inline')
  @override
  $Res call({
    Object? id = null,
    Object? provider = null,
    Object? contentType = null,
    Object? title = null,
    Object? posterUrl = null,
    Object? year = null,
  }) {
    return _then(
      _value.copyWith(
            id: null == id
                ? _value.id
                : id // ignore: cast_nullable_to_non_nullable
                      as String,
            provider: null == provider
                ? _value.provider
                : provider // ignore: cast_nullable_to_non_nullable
                      as String,
            contentType: null == contentType
                ? _value.contentType
                : contentType // ignore: cast_nullable_to_non_nullable
                      as String,
            title: null == title
                ? _value.title
                : title // ignore: cast_nullable_to_non_nullable
                      as String,
            posterUrl: null == posterUrl
                ? _value.posterUrl
                : posterUrl // ignore: cast_nullable_to_non_nullable
                      as String,
            year: null == year
                ? _value.year
                : year // ignore: cast_nullable_to_non_nullable
                      as int,
          )
          as $Val,
    );
  }
}

/// @nodoc
abstract class _$$ContentOptionImplCopyWith<$Res>
    implements $ContentOptionCopyWith<$Res> {
  factory _$$ContentOptionImplCopyWith(
    _$ContentOptionImpl value,
    $Res Function(_$ContentOptionImpl) then,
  ) = __$$ContentOptionImplCopyWithImpl<$Res>;
  @override
  @useResult
  $Res call({
    String id,
    String provider,
    @JsonKey(name: 'content_type') String contentType,
    String title,
    @JsonKey(name: 'poster_url') String posterUrl,
    int year,
  });
}

/// @nodoc
class __$$ContentOptionImplCopyWithImpl<$Res>
    extends _$ContentOptionCopyWithImpl<$Res, _$ContentOptionImpl>
    implements _$$ContentOptionImplCopyWith<$Res> {
  __$$ContentOptionImplCopyWithImpl(
    _$ContentOptionImpl _value,
    $Res Function(_$ContentOptionImpl) _then,
  ) : super(_value, _then);

  /// Create a copy of ContentOption
  /// with the given fields replaced by the non-null parameter values.
  @pragma('vm:prefer-inline')
  @override
  $Res call({
    Object? id = null,
    Object? provider = null,
    Object? contentType = null,
    Object? title = null,
    Object? posterUrl = null,
    Object? year = null,
  }) {
    return _then(
      _$ContentOptionImpl(
        id: null == id
            ? _value.id
            : id // ignore: cast_nullable_to_non_nullable
                  as String,
        provider: null == provider
            ? _value.provider
            : provider // ignore: cast_nullable_to_non_nullable
                  as String,
        contentType: null == contentType
            ? _value.contentType
            : contentType // ignore: cast_nullable_to_non_nullable
                  as String,
        title: null == title
            ? _value.title
            : title // ignore: cast_nullable_to_non_nullable
                  as String,
        posterUrl: null == posterUrl
            ? _value.posterUrl
            : posterUrl // ignore: cast_nullable_to_non_nullable
                  as String,
        year: null == year
            ? _value.year
            : year // ignore: cast_nullable_to_non_nullable
                  as int,
      ),
    );
  }
}

/// @nodoc
@JsonSerializable()
class _$ContentOptionImpl implements _ContentOption {
  const _$ContentOptionImpl({
    required this.id,
    required this.provider,
    @JsonKey(name: 'content_type') required this.contentType,
    required this.title,
    @JsonKey(name: 'poster_url') required this.posterUrl,
    required this.year,
  });

  factory _$ContentOptionImpl.fromJson(Map<String, dynamic> json) =>
      _$$ContentOptionImplFromJson(json);

  @override
  final String id;
  @override
  final String provider;
  // ignore: invalid_annotation_target
  @override
  @JsonKey(name: 'content_type')
  final String contentType;
  @override
  final String title;
  // ignore: invalid_annotation_target
  @override
  @JsonKey(name: 'poster_url')
  final String posterUrl;
  @override
  final int year;

  @override
  String toString() {
    return 'ContentOption(id: $id, provider: $provider, contentType: $contentType, title: $title, posterUrl: $posterUrl, year: $year)';
  }

  @override
  bool operator ==(Object other) {
    return identical(this, other) ||
        (other.runtimeType == runtimeType &&
            other is _$ContentOptionImpl &&
            (identical(other.id, id) || other.id == id) &&
            (identical(other.provider, provider) ||
                other.provider == provider) &&
            (identical(other.contentType, contentType) ||
                other.contentType == contentType) &&
            (identical(other.title, title) || other.title == title) &&
            (identical(other.posterUrl, posterUrl) ||
                other.posterUrl == posterUrl) &&
            (identical(other.year, year) || other.year == year));
  }

  @JsonKey(includeFromJson: false, includeToJson: false)
  @override
  int get hashCode => Object.hash(
    runtimeType,
    id,
    provider,
    contentType,
    title,
    posterUrl,
    year,
  );

  /// Create a copy of ContentOption
  /// with the given fields replaced by the non-null parameter values.
  @JsonKey(includeFromJson: false, includeToJson: false)
  @override
  @pragma('vm:prefer-inline')
  _$$ContentOptionImplCopyWith<_$ContentOptionImpl> get copyWith =>
      __$$ContentOptionImplCopyWithImpl<_$ContentOptionImpl>(this, _$identity);

  @override
  Map<String, dynamic> toJson() {
    return _$$ContentOptionImplToJson(this);
  }
}

abstract class _ContentOption implements ContentOption {
  const factory _ContentOption({
    required final String id,
    required final String provider,
    @JsonKey(name: 'content_type') required final String contentType,
    required final String title,
    @JsonKey(name: 'poster_url') required final String posterUrl,
    required final int year,
  }) = _$ContentOptionImpl;

  factory _ContentOption.fromJson(Map<String, dynamic> json) =
      _$ContentOptionImpl.fromJson;

  @override
  String get id;
  @override
  String get provider; // ignore: invalid_annotation_target
  @override
  @JsonKey(name: 'content_type')
  String get contentType;
  @override
  String get title; // ignore: invalid_annotation_target
  @override
  @JsonKey(name: 'poster_url')
  String get posterUrl;
  @override
  int get year;

  /// Create a copy of ContentOption
  /// with the given fields replaced by the non-null parameter values.
  @override
  @JsonKey(includeFromJson: false, includeToJson: false)
  _$$ContentOptionImplCopyWith<_$ContentOptionImpl> get copyWith =>
      throw _privateConstructorUsedError;
}

QuizAnswer _$QuizAnswerFromJson(Map<String, dynamic> json) {
  return _QuizAnswer.fromJson(json);
}

/// @nodoc
mixin _$QuizAnswer {
  // ignore: invalid_annotation_target
  @JsonKey(name: 'question_id')
  String get questionId => throw _privateConstructorUsedError;
  List<String> get values => throw _privateConstructorUsedError;

  /// Serializes this QuizAnswer to a JSON map.
  Map<String, dynamic> toJson() => throw _privateConstructorUsedError;

  /// Create a copy of QuizAnswer
  /// with the given fields replaced by the non-null parameter values.
  @JsonKey(includeFromJson: false, includeToJson: false)
  $QuizAnswerCopyWith<QuizAnswer> get copyWith =>
      throw _privateConstructorUsedError;
}

/// @nodoc
abstract class $QuizAnswerCopyWith<$Res> {
  factory $QuizAnswerCopyWith(
    QuizAnswer value,
    $Res Function(QuizAnswer) then,
  ) = _$QuizAnswerCopyWithImpl<$Res, QuizAnswer>;
  @useResult
  $Res call({
    @JsonKey(name: 'question_id') String questionId,
    List<String> values,
  });
}

/// @nodoc
class _$QuizAnswerCopyWithImpl<$Res, $Val extends QuizAnswer>
    implements $QuizAnswerCopyWith<$Res> {
  _$QuizAnswerCopyWithImpl(this._value, this._then);

  // ignore: unused_field
  final $Val _value;
  // ignore: unused_field
  final $Res Function($Val) _then;

  /// Create a copy of QuizAnswer
  /// with the given fields replaced by the non-null parameter values.
  @pragma('vm:prefer-inline')
  @override
  $Res call({Object? questionId = null, Object? values = null}) {
    return _then(
      _value.copyWith(
            questionId: null == questionId
                ? _value.questionId
                : questionId // ignore: cast_nullable_to_non_nullable
                      as String,
            values: null == values
                ? _value.values
                : values // ignore: cast_nullable_to_non_nullable
                      as List<String>,
          )
          as $Val,
    );
  }
}

/// @nodoc
abstract class _$$QuizAnswerImplCopyWith<$Res>
    implements $QuizAnswerCopyWith<$Res> {
  factory _$$QuizAnswerImplCopyWith(
    _$QuizAnswerImpl value,
    $Res Function(_$QuizAnswerImpl) then,
  ) = __$$QuizAnswerImplCopyWithImpl<$Res>;
  @override
  @useResult
  $Res call({
    @JsonKey(name: 'question_id') String questionId,
    List<String> values,
  });
}

/// @nodoc
class __$$QuizAnswerImplCopyWithImpl<$Res>
    extends _$QuizAnswerCopyWithImpl<$Res, _$QuizAnswerImpl>
    implements _$$QuizAnswerImplCopyWith<$Res> {
  __$$QuizAnswerImplCopyWithImpl(
    _$QuizAnswerImpl _value,
    $Res Function(_$QuizAnswerImpl) _then,
  ) : super(_value, _then);

  /// Create a copy of QuizAnswer
  /// with the given fields replaced by the non-null parameter values.
  @pragma('vm:prefer-inline')
  @override
  $Res call({Object? questionId = null, Object? values = null}) {
    return _then(
      _$QuizAnswerImpl(
        questionId: null == questionId
            ? _value.questionId
            : questionId // ignore: cast_nullable_to_non_nullable
                  as String,
        values: null == values
            ? _value._values
            : values // ignore: cast_nullable_to_non_nullable
                  as List<String>,
      ),
    );
  }
}

/// @nodoc
@JsonSerializable()
class _$QuizAnswerImpl implements _QuizAnswer {
  const _$QuizAnswerImpl({
    @JsonKey(name: 'question_id') required this.questionId,
    required final List<String> values,
  }) : _values = values;

  factory _$QuizAnswerImpl.fromJson(Map<String, dynamic> json) =>
      _$$QuizAnswerImplFromJson(json);

  // ignore: invalid_annotation_target
  @override
  @JsonKey(name: 'question_id')
  final String questionId;
  final List<String> _values;
  @override
  List<String> get values {
    if (_values is EqualUnmodifiableListView) return _values;
    // ignore: implicit_dynamic_type
    return EqualUnmodifiableListView(_values);
  }

  @override
  String toString() {
    return 'QuizAnswer(questionId: $questionId, values: $values)';
  }

  @override
  bool operator ==(Object other) {
    return identical(this, other) ||
        (other.runtimeType == runtimeType &&
            other is _$QuizAnswerImpl &&
            (identical(other.questionId, questionId) ||
                other.questionId == questionId) &&
            const DeepCollectionEquality().equals(other._values, _values));
  }

  @JsonKey(includeFromJson: false, includeToJson: false)
  @override
  int get hashCode => Object.hash(
    runtimeType,
    questionId,
    const DeepCollectionEquality().hash(_values),
  );

  /// Create a copy of QuizAnswer
  /// with the given fields replaced by the non-null parameter values.
  @JsonKey(includeFromJson: false, includeToJson: false)
  @override
  @pragma('vm:prefer-inline')
  _$$QuizAnswerImplCopyWith<_$QuizAnswerImpl> get copyWith =>
      __$$QuizAnswerImplCopyWithImpl<_$QuizAnswerImpl>(this, _$identity);

  @override
  Map<String, dynamic> toJson() {
    return _$$QuizAnswerImplToJson(this);
  }
}

abstract class _QuizAnswer implements QuizAnswer {
  const factory _QuizAnswer({
    @JsonKey(name: 'question_id') required final String questionId,
    required final List<String> values,
  }) = _$QuizAnswerImpl;

  factory _QuizAnswer.fromJson(Map<String, dynamic> json) =
      _$QuizAnswerImpl.fromJson;

  // ignore: invalid_annotation_target
  @override
  @JsonKey(name: 'question_id')
  String get questionId;
  @override
  List<String> get values;

  /// Create a copy of QuizAnswer
  /// with the given fields replaced by the non-null parameter values.
  @override
  @JsonKey(includeFromJson: false, includeToJson: false)
  _$$QuizAnswerImplCopyWith<_$QuizAnswerImpl> get copyWith =>
      throw _privateConstructorUsedError;
}

SubmitQuizRequest _$SubmitQuizRequestFromJson(Map<String, dynamic> json) {
  return _SubmitQuizRequest.fromJson(json);
}

/// @nodoc
mixin _$SubmitQuizRequest {
  String get nickname => throw _privateConstructorUsedError;
  List<QuizAnswer> get answers => throw _privateConstructorUsedError;

  /// Serializes this SubmitQuizRequest to a JSON map.
  Map<String, dynamic> toJson() => throw _privateConstructorUsedError;

  /// Create a copy of SubmitQuizRequest
  /// with the given fields replaced by the non-null parameter values.
  @JsonKey(includeFromJson: false, includeToJson: false)
  $SubmitQuizRequestCopyWith<SubmitQuizRequest> get copyWith =>
      throw _privateConstructorUsedError;
}

/// @nodoc
abstract class $SubmitQuizRequestCopyWith<$Res> {
  factory $SubmitQuizRequestCopyWith(
    SubmitQuizRequest value,
    $Res Function(SubmitQuizRequest) then,
  ) = _$SubmitQuizRequestCopyWithImpl<$Res, SubmitQuizRequest>;
  @useResult
  $Res call({String nickname, List<QuizAnswer> answers});
}

/// @nodoc
class _$SubmitQuizRequestCopyWithImpl<$Res, $Val extends SubmitQuizRequest>
    implements $SubmitQuizRequestCopyWith<$Res> {
  _$SubmitQuizRequestCopyWithImpl(this._value, this._then);

  // ignore: unused_field
  final $Val _value;
  // ignore: unused_field
  final $Res Function($Val) _then;

  /// Create a copy of SubmitQuizRequest
  /// with the given fields replaced by the non-null parameter values.
  @pragma('vm:prefer-inline')
  @override
  $Res call({Object? nickname = null, Object? answers = null}) {
    return _then(
      _value.copyWith(
            nickname: null == nickname
                ? _value.nickname
                : nickname // ignore: cast_nullable_to_non_nullable
                      as String,
            answers: null == answers
                ? _value.answers
                : answers // ignore: cast_nullable_to_non_nullable
                      as List<QuizAnswer>,
          )
          as $Val,
    );
  }
}

/// @nodoc
abstract class _$$SubmitQuizRequestImplCopyWith<$Res>
    implements $SubmitQuizRequestCopyWith<$Res> {
  factory _$$SubmitQuizRequestImplCopyWith(
    _$SubmitQuizRequestImpl value,
    $Res Function(_$SubmitQuizRequestImpl) then,
  ) = __$$SubmitQuizRequestImplCopyWithImpl<$Res>;
  @override
  @useResult
  $Res call({String nickname, List<QuizAnswer> answers});
}

/// @nodoc
class __$$SubmitQuizRequestImplCopyWithImpl<$Res>
    extends _$SubmitQuizRequestCopyWithImpl<$Res, _$SubmitQuizRequestImpl>
    implements _$$SubmitQuizRequestImplCopyWith<$Res> {
  __$$SubmitQuizRequestImplCopyWithImpl(
    _$SubmitQuizRequestImpl _value,
    $Res Function(_$SubmitQuizRequestImpl) _then,
  ) : super(_value, _then);

  /// Create a copy of SubmitQuizRequest
  /// with the given fields replaced by the non-null parameter values.
  @pragma('vm:prefer-inline')
  @override
  $Res call({Object? nickname = null, Object? answers = null}) {
    return _then(
      _$SubmitQuizRequestImpl(
        nickname: null == nickname
            ? _value.nickname
            : nickname // ignore: cast_nullable_to_non_nullable
                  as String,
        answers: null == answers
            ? _value._answers
            : answers // ignore: cast_nullable_to_non_nullable
                  as List<QuizAnswer>,
      ),
    );
  }
}

/// @nodoc
@JsonSerializable()
class _$SubmitQuizRequestImpl implements _SubmitQuizRequest {
  const _$SubmitQuizRequestImpl({
    required this.nickname,
    required final List<QuizAnswer> answers,
  }) : _answers = answers;

  factory _$SubmitQuizRequestImpl.fromJson(Map<String, dynamic> json) =>
      _$$SubmitQuizRequestImplFromJson(json);

  @override
  final String nickname;
  final List<QuizAnswer> _answers;
  @override
  List<QuizAnswer> get answers {
    if (_answers is EqualUnmodifiableListView) return _answers;
    // ignore: implicit_dynamic_type
    return EqualUnmodifiableListView(_answers);
  }

  @override
  String toString() {
    return 'SubmitQuizRequest(nickname: $nickname, answers: $answers)';
  }

  @override
  bool operator ==(Object other) {
    return identical(this, other) ||
        (other.runtimeType == runtimeType &&
            other is _$SubmitQuizRequestImpl &&
            (identical(other.nickname, nickname) ||
                other.nickname == nickname) &&
            const DeepCollectionEquality().equals(other._answers, _answers));
  }

  @JsonKey(includeFromJson: false, includeToJson: false)
  @override
  int get hashCode => Object.hash(
    runtimeType,
    nickname,
    const DeepCollectionEquality().hash(_answers),
  );

  /// Create a copy of SubmitQuizRequest
  /// with the given fields replaced by the non-null parameter values.
  @JsonKey(includeFromJson: false, includeToJson: false)
  @override
  @pragma('vm:prefer-inline')
  _$$SubmitQuizRequestImplCopyWith<_$SubmitQuizRequestImpl> get copyWith =>
      __$$SubmitQuizRequestImplCopyWithImpl<_$SubmitQuizRequestImpl>(
        this,
        _$identity,
      );

  @override
  Map<String, dynamic> toJson() {
    return _$$SubmitQuizRequestImplToJson(this);
  }
}

abstract class _SubmitQuizRequest implements SubmitQuizRequest {
  const factory _SubmitQuizRequest({
    required final String nickname,
    required final List<QuizAnswer> answers,
  }) = _$SubmitQuizRequestImpl;

  factory _SubmitQuizRequest.fromJson(Map<String, dynamic> json) =
      _$SubmitQuizRequestImpl.fromJson;

  @override
  String get nickname;
  @override
  List<QuizAnswer> get answers;

  /// Create a copy of SubmitQuizRequest
  /// with the given fields replaced by the non-null parameter values.
  @override
  @JsonKey(includeFromJson: false, includeToJson: false)
  _$$SubmitQuizRequestImplCopyWith<_$SubmitQuizRequestImpl> get copyWith =>
      throw _privateConstructorUsedError;
}

OnboardingStatus _$OnboardingStatusFromJson(Map<String, dynamic> json) {
  return _OnboardingStatus.fromJson(json);
}

/// @nodoc
mixin _$OnboardingStatus {
  bool get completed =>
      throw _privateConstructorUsedError; // ignore: invalid_annotation_target
  @JsonKey(name: 'completed_at')
  DateTime? get completedAt => throw _privateConstructorUsedError;
  String? get nickname =>
      throw _privateConstructorUsedError; // ignore: invalid_annotation_target
  @JsonKey(name: 'content_intent')
  String? get contentIntent => throw _privateConstructorUsedError;

  /// Serializes this OnboardingStatus to a JSON map.
  Map<String, dynamic> toJson() => throw _privateConstructorUsedError;

  /// Create a copy of OnboardingStatus
  /// with the given fields replaced by the non-null parameter values.
  @JsonKey(includeFromJson: false, includeToJson: false)
  $OnboardingStatusCopyWith<OnboardingStatus> get copyWith =>
      throw _privateConstructorUsedError;
}

/// @nodoc
abstract class $OnboardingStatusCopyWith<$Res> {
  factory $OnboardingStatusCopyWith(
    OnboardingStatus value,
    $Res Function(OnboardingStatus) then,
  ) = _$OnboardingStatusCopyWithImpl<$Res, OnboardingStatus>;
  @useResult
  $Res call({
    bool completed,
    @JsonKey(name: 'completed_at') DateTime? completedAt,
    String? nickname,
    @JsonKey(name: 'content_intent') String? contentIntent,
  });
}

/// @nodoc
class _$OnboardingStatusCopyWithImpl<$Res, $Val extends OnboardingStatus>
    implements $OnboardingStatusCopyWith<$Res> {
  _$OnboardingStatusCopyWithImpl(this._value, this._then);

  // ignore: unused_field
  final $Val _value;
  // ignore: unused_field
  final $Res Function($Val) _then;

  /// Create a copy of OnboardingStatus
  /// with the given fields replaced by the non-null parameter values.
  @pragma('vm:prefer-inline')
  @override
  $Res call({
    Object? completed = null,
    Object? completedAt = freezed,
    Object? nickname = freezed,
    Object? contentIntent = freezed,
  }) {
    return _then(
      _value.copyWith(
            completed: null == completed
                ? _value.completed
                : completed // ignore: cast_nullable_to_non_nullable
                      as bool,
            completedAt: freezed == completedAt
                ? _value.completedAt
                : completedAt // ignore: cast_nullable_to_non_nullable
                      as DateTime?,
            nickname: freezed == nickname
                ? _value.nickname
                : nickname // ignore: cast_nullable_to_non_nullable
                      as String?,
            contentIntent: freezed == contentIntent
                ? _value.contentIntent
                : contentIntent // ignore: cast_nullable_to_non_nullable
                      as String?,
          )
          as $Val,
    );
  }
}

/// @nodoc
abstract class _$$OnboardingStatusImplCopyWith<$Res>
    implements $OnboardingStatusCopyWith<$Res> {
  factory _$$OnboardingStatusImplCopyWith(
    _$OnboardingStatusImpl value,
    $Res Function(_$OnboardingStatusImpl) then,
  ) = __$$OnboardingStatusImplCopyWithImpl<$Res>;
  @override
  @useResult
  $Res call({
    bool completed,
    @JsonKey(name: 'completed_at') DateTime? completedAt,
    String? nickname,
    @JsonKey(name: 'content_intent') String? contentIntent,
  });
}

/// @nodoc
class __$$OnboardingStatusImplCopyWithImpl<$Res>
    extends _$OnboardingStatusCopyWithImpl<$Res, _$OnboardingStatusImpl>
    implements _$$OnboardingStatusImplCopyWith<$Res> {
  __$$OnboardingStatusImplCopyWithImpl(
    _$OnboardingStatusImpl _value,
    $Res Function(_$OnboardingStatusImpl) _then,
  ) : super(_value, _then);

  /// Create a copy of OnboardingStatus
  /// with the given fields replaced by the non-null parameter values.
  @pragma('vm:prefer-inline')
  @override
  $Res call({
    Object? completed = null,
    Object? completedAt = freezed,
    Object? nickname = freezed,
    Object? contentIntent = freezed,
  }) {
    return _then(
      _$OnboardingStatusImpl(
        completed: null == completed
            ? _value.completed
            : completed // ignore: cast_nullable_to_non_nullable
                  as bool,
        completedAt: freezed == completedAt
            ? _value.completedAt
            : completedAt // ignore: cast_nullable_to_non_nullable
                  as DateTime?,
        nickname: freezed == nickname
            ? _value.nickname
            : nickname // ignore: cast_nullable_to_non_nullable
                  as String?,
        contentIntent: freezed == contentIntent
            ? _value.contentIntent
            : contentIntent // ignore: cast_nullable_to_non_nullable
                  as String?,
      ),
    );
  }
}

/// @nodoc
@JsonSerializable()
class _$OnboardingStatusImpl implements _OnboardingStatus {
  const _$OnboardingStatusImpl({
    required this.completed,
    @JsonKey(name: 'completed_at') this.completedAt,
    this.nickname,
    @JsonKey(name: 'content_intent') this.contentIntent,
  });

  factory _$OnboardingStatusImpl.fromJson(Map<String, dynamic> json) =>
      _$$OnboardingStatusImplFromJson(json);

  @override
  final bool completed;
  // ignore: invalid_annotation_target
  @override
  @JsonKey(name: 'completed_at')
  final DateTime? completedAt;
  @override
  final String? nickname;
  // ignore: invalid_annotation_target
  @override
  @JsonKey(name: 'content_intent')
  final String? contentIntent;

  @override
  String toString() {
    return 'OnboardingStatus(completed: $completed, completedAt: $completedAt, nickname: $nickname, contentIntent: $contentIntent)';
  }

  @override
  bool operator ==(Object other) {
    return identical(this, other) ||
        (other.runtimeType == runtimeType &&
            other is _$OnboardingStatusImpl &&
            (identical(other.completed, completed) ||
                other.completed == completed) &&
            (identical(other.completedAt, completedAt) ||
                other.completedAt == completedAt) &&
            (identical(other.nickname, nickname) ||
                other.nickname == nickname) &&
            (identical(other.contentIntent, contentIntent) ||
                other.contentIntent == contentIntent));
  }

  @JsonKey(includeFromJson: false, includeToJson: false)
  @override
  int get hashCode =>
      Object.hash(runtimeType, completed, completedAt, nickname, contentIntent);

  /// Create a copy of OnboardingStatus
  /// with the given fields replaced by the non-null parameter values.
  @JsonKey(includeFromJson: false, includeToJson: false)
  @override
  @pragma('vm:prefer-inline')
  _$$OnboardingStatusImplCopyWith<_$OnboardingStatusImpl> get copyWith =>
      __$$OnboardingStatusImplCopyWithImpl<_$OnboardingStatusImpl>(
        this,
        _$identity,
      );

  @override
  Map<String, dynamic> toJson() {
    return _$$OnboardingStatusImplToJson(this);
  }
}

abstract class _OnboardingStatus implements OnboardingStatus {
  const factory _OnboardingStatus({
    required final bool completed,
    @JsonKey(name: 'completed_at') final DateTime? completedAt,
    final String? nickname,
    @JsonKey(name: 'content_intent') final String? contentIntent,
  }) = _$OnboardingStatusImpl;

  factory _OnboardingStatus.fromJson(Map<String, dynamic> json) =
      _$OnboardingStatusImpl.fromJson;

  @override
  bool get completed; // ignore: invalid_annotation_target
  @override
  @JsonKey(name: 'completed_at')
  DateTime? get completedAt;
  @override
  String? get nickname; // ignore: invalid_annotation_target
  @override
  @JsonKey(name: 'content_intent')
  String? get contentIntent;

  /// Create a copy of OnboardingStatus
  /// with the given fields replaced by the non-null parameter values.
  @override
  @JsonKey(includeFromJson: false, includeToJson: false)
  _$$OnboardingStatusImplCopyWith<_$OnboardingStatusImpl> get copyWith =>
      throw _privateConstructorUsedError;
}
