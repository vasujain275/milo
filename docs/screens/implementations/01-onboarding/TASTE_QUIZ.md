# Taste Quiz Implementation

**Component:** `TasteQuizScreen`  
**Location:** `lib/features/onboarding/presentation/taste_quiz_screen.dart`

---

## Overview

The Taste Quiz is a conversational onboarding experience where Milo asks 7-10 questions to build the user's initial taste profile. It now assumes the intent is already captured earlier in onboarding, so the quiz stays intent-first rather than asking a redundant content-type question. This screen features:

- **Three distinct question types** with unique interactions
- **Milo's personality**: Witty, knowledgeable, slightly sarcastic film buff
- **Conversational flow**: Question → Answer → Milo reaction → Next question
- **Rich animations**: Progress transitions, selection feedback, avatar reactions
- **TMDB integration**: Dynamic quiz content from real data
- **State persistence**: Answers saved to backend as taste profile

This screen runs **after authentication and intent selection**, and before any conditional provider connection step.

---

## Design Specification Reference

- [SCREENS.md Section 2.3: Taste Quiz Flow](../../SCREENS.md#23-taste-quiz-flow)
- [DESIGN.md: Cinematic Noir Design System](../../../DESIGN.md)
- [MOBILE.md Section 4: State Management](../../../MOBILE.md#4-state-management)

---

## Visual Layout

```
┌─────────────────────────────────────────────────────────────┐
│                      Status Bar (System)                     │
├─────────────────────────────────────────────────────────────┤
│  ═══════════════════════════════════ Progress: 3/7          │ ← 3px linear progress
├─────────────────────────────────────────────────────────────┤
│                                                             │
│   ┌─────┐                                                   │
│   │ 😎 │  "Do you watch more anime, western shows,          │ ← Milo avatar + question
│   └─────┘   or both equally?"                               │
│                                                             │
│   ┌─────────────────────────────────────────────────────┐   │
│   │               Anime                                  │   │ ← Single choice buttons
│   └─────────────────────────────────────────────────────┘   │
│   ┌─────────────────────────────────────────────────────┐   │
│   │               Western                                │   │
│   └─────────────────────────────────────────────────────┘   │
│   ┌─────────────────────────────────────────────────────┐   │
│   │               Both Equally                           │   │
│   └─────────────────────────────────────────────────────┘   │
│                                                             │
│                                                             │
│                                                             │
│                                                             │
└─────────────────────────────────────────────────────────────┘
```

**Alternative Question Type (Movie Grid):**

```
┌─────────────────────────────────────────────────────────────┐
│   ┌─────┐                                                   │
│   │ 🎬 │  "Pick a few shows you've loved recently"          │
│   └─────┘   (Select at least 3)                             │
│                                                             │
│   ┌─────┐ ┌─────┐ ┌─────┐                                  │
│   │[IMG]│ │[IMG]│ │[IMG]│  ← 3-column grid of posters      │
│   │ ✓   │ │     │ │ ✓   │     with checkmarks              │
│   └─────┘ └─────┘ └─────┘                                  │
│   ┌─────┐ ┌─────┐ ┌─────┐                                  │
│   │[IMG]│ │[IMG]│ │[IMG]│                                  │
│   │     │ │ ✓   │ │     │                                  │
│   └─────┘ └─────┘ └─────┘                                  │
│                                                             │
│                                  ┌──────────────┐           │
│                                  │   Continue   │           │ ← Enabled when min selected
│                                  └──────────────┘           │
└─────────────────────────────────────────────────────────────┘
```

---

## Data Models

### Core Models

```dart
// lib/features/onboarding/data/models/quiz_models.dart
import 'package:freezed_annotation/freezed_annotation.dart';

part 'quiz_models.freezed.dart';
part 'quiz_models.g.dart';

/// Question type discriminator
enum QuestionType {
  @JsonValue('single_choice')
  singleChoice,
  @JsonValue('movie_grid')
  movieGrid,
  @JsonValue('multi_chip')
  multiChip,
}

/// Base question model
@freezed
class QuizQuestion with _$QuizQuestion {
  const factory QuizQuestion({
    required String id,
    required int order,
    required QuestionType type,
    required String questionText,
    required String miloAvatar, // 'neutral' | 'excited' | 'curious' | 'thinking'
    
    // For single choice
    List<String>? options,
    
    // For movie grid
    @JsonKey(name: 'movie_options') List<MovieOption>? movieOptions,
    @JsonKey(name: 'min_selections') int? minSelections,
    @JsonKey(name: 'max_selections') int? maxSelections,
    
    // For multi chip
    @JsonKey(name: 'chip_options') List<ChipOption>? chipOptions,
  }) = _QuizQuestion;
  
  factory QuizQuestion.fromJson(Map<String, dynamic> json) =>
      _$QuizQuestionFromJson(json);
}

/// Movie option for grid questions
@freezed
class MovieOption with _$MovieOption {
  const factory MovieOption({
    required String unifiedId,
    required String title,
    required String posterUrl,
    String? year,
    String? type, // 'anime' | 'western'
  }) = _MovieOption;
  
  factory MovieOption.fromJson(Map<String, dynamic> json) =>
      _$MovieOptionFromJson(json);
}

/// Chip option for multi-select questions
@freezed
class ChipOption with _$ChipOption {
  const factory ChipOption({
    required String id,
    required String label,
    String? icon, // Optional icon identifier
  }) = _ChipOption;
  
  factory ChipOption.fromJson(Map<String, dynamic> json) =>
      _$ChipOptionFromJson(json);
}

/// User's answer to a question
@freezed
class QuizAnswer with _$QuizAnswer {
  const factory QuizAnswer({
    required String questionId,
    required QuestionType type,
    
    // Single choice answer
    String? selectedOption,
    
    // Movie grid answer
    @JsonKey(name: 'selected_movies') List<String>? selectedMovies,
    
    // Multi chip answer
    @JsonKey(name: 'selected_chips') List<String>? selectedChips,
  }) = _QuizAnswer;
  
  factory QuizAnswer.fromJson(Map<String, dynamic> json) =>
      _$QuizAnswerFromJson(json);
}

/// Milo's reaction after an answer
@freezed
class MiloReaction with _$MiloReaction {
  const factory MiloReaction({
    required String text,
    required String avatar, // 'impressed' | 'thoughtful' | 'excited'
    @Default(1500) int durationMs,
  }) = _MiloReaction;
  
  factory MiloReaction.fromJson(Map<String, dynamic> json) =>
      _$MiloReactionFromJson(json);
}

/// Complete taste profile computed from answers
@freezed
class TasteProfile with _$TasteProfile {
  const factory TasteProfile({
    @JsonKey(name: 'content_preference') required String contentPreference, // 'anime' | 'western' | 'both'
    @JsonKey(name: 'favorite_titles') required List<String> favoriteTitles,
    @JsonKey(name: 'pacing_preference') String? pacingPreference,
    @JsonKey(name: 'mood_preferences') List<String>? moodPreferences,
    @JsonKey(name: 'theme_preferences') List<String>? themePreferences,
    @JsonKey(name: 'avoided_titles') List<String>? avoidedTitles,
    @JsonKey(name: 'episode_preference') String? episodePreference,
  }) = _TasteProfile;
  
  factory TasteProfile.fromJson(Map<String, dynamic> json) =>
      _$TasteProfileFromJson(json);
}
```

---

## State Management

### Quiz State Provider

```dart
// lib/features/onboarding/presentation/quiz_providers.dart
import 'package:riverpod_annotation/riverpod_annotation.dart';
import '../data/quiz_repository.dart';
import '../data/models/quiz_models.dart';

part 'quiz_providers.g.dart';

/// Quiz state with current question, answers, and computed profile
@riverpod
class QuizState extends _$QuizState {
  @override
  Future<QuizStateData> build() async {
    final repo = ref.watch(quizRepositoryProvider);
    
    // Fetch questions from backend (or use static questions)
    final questions = await repo.fetchQuestions();
    
    return QuizStateData(
      questions: questions,
      currentQuestionIndex: 0,
      answers: {},
      isSubmitting: false,
    );
  }
  
  /// Answer current question and move to next
  Future<void> answerQuestion(QuizAnswer answer) async {
    final current = state.valueOrNull;
    if (current == null) return;
    
    // Add answer to map
    final updatedAnswers = {
      ...current.answers,
      answer.questionId: answer,
    };
    
    // Update state with answer
    state = AsyncData(current.copyWith(answers: updatedAnswers));
    
    // Show Milo reaction (pause for 1.5s)
    final reaction = _getReaction(answer);
    state = AsyncData(current.copyWith(
      answers: updatedAnswers,
      currentReaction: reaction,
    ));
    
    await Future.delayed(Duration(milliseconds: reaction.durationMs));
    
    // Move to next question
    final nextIndex = current.currentQuestionIndex + 1;
    
    if (nextIndex >= current.questions.length) {
      // Quiz complete - submit to backend
      await _submitProfile(updatedAnswers);
    } else {
      state = AsyncData(current.copyWith(
        currentQuestionIndex: nextIndex,
        answers: updatedAnswers,
        currentReaction: null,
      ));
    }
  }
  
  /// Generate Milo's reaction based on answer
  MiloReaction _getReaction(QuizAnswer answer) {
    // Logic to pick reaction based on question type and answer
    // This could come from backend or be predefined
    
    return const MiloReaction(
      text: "Interesting choice. I can work with that.",
      avatar: 'thoughtful',
    );
  }
  
  /// Submit final taste profile to backend
  Future<void> _submitProfile(Map<String, QuizAnswer> answers) async {
    state = state.whenData((data) => data.copyWith(isSubmitting: true));
    
    final repo = ref.watch(quizRepositoryProvider);
    final profile = _computeProfile(answers);
    
    try {
      await repo.submitTasteProfile(profile);
      
      // Mark onboarding quiz complete
      ref.read(onboardingCompleteProvider.notifier).markQuizComplete();
      
      state = state.whenData((data) => data.copyWith(
        isSubmitting: false,
        isComplete: true,
      ));
    } catch (e) {
      state = AsyncError(e, StackTrace.current);
    }
  }
  
  /// Compute taste profile from answers
  TasteProfile _computeProfile(Map<String, QuizAnswer> answers) {
    // Extract values from answers map
    final contentPref = answers.values
        .firstWhere((a) => a.type == QuestionType.singleChoice)
        .selectedOption ?? 'both';
    
    final favoriteTitles = answers.values
        .where((a) => a.type == QuestionType.movieGrid)
        .expand((a) => a.selectedMovies ?? [])
        .toList();
    
    final moodPrefs = answers.values
        .firstWhere(
          (a) => a.questionId.contains('mood'),
          orElse: () => const QuizAnswer(
            questionId: '',
            type: QuestionType.multiChip,
          ),
        )
        .selectedChips;
    
    return TasteProfile(
      contentPreference: contentPref,
      favoriteTitles: favoriteTitles,
      moodPreferences: moodPrefs,
    );
  }
}

/// State data class
@freezed
class QuizStateData with _$QuizStateData {
  const factory QuizStateData({
    required List<QuizQuestion> questions,
    required int currentQuestionIndex,
    required Map<String, QuizAnswer> answers,
    required bool isSubmitting,
    @Default(false) bool isComplete,
    MiloReaction? currentReaction,
  }) = _QuizStateData;
}

/// Current question provider (computed from state)
@riverpod
QuizQuestion? currentQuestion(CurrentQuestionRef ref) {
  final state = ref.watch(quizStateProvider);
  
  return state.whenData((data) {
    if (data.currentQuestionIndex >= data.questions.length) {
      return null;
    }
    return data.questions[data.currentQuestionIndex];
  }).valueOrNull;
}

/// Progress percentage (0.0 to 1.0)
@riverpod
double quizProgress(QuizProgressRef ref) {
  final state = ref.watch(quizStateProvider);
  
  return state.whenData((data) {
    if (data.questions.isEmpty) return 0.0;
    return data.currentQuestionIndex / data.questions.length;
  }).valueOrNull ?? 0.0;
}
```

---

## Widget Structure

### Main Screen Widget

```dart
// lib/features/onboarding/presentation/taste_quiz_screen.dart
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'quiz_providers.dart';
import '../widgets/quiz_progress_bar.dart';
import '../widgets/milo_question.dart';
import '../widgets/single_choice_question.dart';
import '../widgets/movie_grid_question.dart';
import '../widgets/multi_chip_question.dart';
import '../widgets/milo_reaction_overlay.dart';
import '../widgets/quiz_completion_screen.dart';

/// Taste quiz onboarding screen
class TasteQuizScreen extends ConsumerWidget {
  const TasteQuizScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final quizState = ref.watch(quizStateProvider);
    final progress = ref.watch(quizProgressProvider);

    return quizState.when(
      data: (data) {
        // Quiz complete
        if (data.isComplete) {
          return const QuizCompletionScreen();
        }
        
        final currentQuestion = data.questions[data.currentQuestionIndex];
        
        return Scaffold(
          backgroundColor: MiloColors.surface,
          body: Stack(
            children: [
              // Main content
              Column(
                children: [
                  // Progress bar at top
                  QuizProgressBar(progress: progress),
                  
                  // Question content
                  Expanded(
                    child: SafeArea(
                      child: SingleChildScrollView(
                        padding: const EdgeInsets.symmetric(horizontal: 16),
                        child: Column(
                          crossAxisAlignment: CrossAxisAlignment.start,
                          children: [
                            const SizedBox(height: 32),
                            
                            // Milo avatar + question
                            MiloQuestion(
                              avatar: currentQuestion.miloAvatar,
                              questionText: currentQuestion.questionText,
                            ),
                            
                            const SizedBox(height: 32),
                            
                            // Question content (varies by type)
                            _buildQuestionContent(currentQuestion),
                            
                            const SizedBox(height: 32),
                          ],
                        ),
                      ),
                    ),
                  ),
                ],
              ),
              
              // Milo reaction overlay
              if (data.currentReaction != null)
                MiloReactionOverlay(reaction: data.currentReaction!),
              
              // Submitting overlay
              if (data.isSubmitting)
                Container(
                  color: Colors.black87,
                  child: const Center(
                    child: CircularProgressIndicator(
                      color: MiloColors.primary,
                    ),
                  ),
                ),
            ],
          ),
        );
      },
      loading: () => const Scaffold(
        backgroundColor: MiloColors.surface,
        body: Center(
          child: CircularProgressIndicator(
            color: MiloColors.primary,
          ),
        ),
      ),
      error: (error, stack) => Scaffold(
        backgroundColor: MiloColors.surface,
        body: Center(
          child: Column(
            mainAxisAlignment: MainAxisAlignment.center,
            children: [
              const Icon(
                Icons.error_outline,
                size: 64,
                color: MiloColors.error,
              ),
              const SizedBox(height: 16),
              Text(
                'Failed to load quiz',
                style: MiloTypography.titleLarge,
              ),
              const SizedBox(height: 8),
              Text(
                error.toString(),
                style: MiloTypography.bodyMedium.copyWith(
                  color: MiloColors.onSurfaceVariant,
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }

  /// Build question content based on type
  Widget _buildQuestionContent(QuizQuestion question) {
    return switch (question.type) {
      QuestionType.singleChoice => SingleChoiceQuestion(
          options: question.options ?? [],
          questionId: question.id,
        ),
      QuestionType.movieGrid => MovieGridQuestion(
          movieOptions: question.movieOptions ?? [],
          minSelections: question.minSelections ?? 3,
          maxSelections: question.maxSelections ?? 10,
          questionId: question.id,
        ),
      QuestionType.multiChip => MultiChipQuestion(
          chipOptions: question.chipOptions ?? [],
          minSelections: question.minSelections ?? 2,
          maxSelections: question.maxSelections ?? 6,
          questionId: question.id,
        ),
    };
  }
}
```

---

## Individual Widget Implementations

### 1. Quiz Progress Bar

```dart
// lib/features/onboarding/widgets/quiz_progress_bar.dart
import 'package:flutter/material.dart';

/// Animated linear progress bar at top of quiz
class QuizProgressBar extends StatelessWidget {
  const QuizProgressBar({
    super.key,
    required this.progress,
  });

  /// Progress value from 0.0 to 1.0
  final double progress;

  @override
  Widget build(BuildContext context) {
    return Container(
      height: 3,
      color: MiloColors.surfaceContainerLow,
      child: TweenAnimationBuilder<double>(
        duration: const Duration(milliseconds: 300),
        curve: Curves.easeOut,
        tween: Tween(begin: 0.0, end: progress),
        builder: (context, value, child) {
          return LinearProgressIndicator(
            value: value,
            backgroundColor: Colors.transparent,
            valueColor: const AlwaysStoppedAnimation(
              MiloColors.champagneGold, // Per spec: Champagne Gold
            ),
            minHeight: 3,
          );
        },
      ),
    );
  }
}
```

### 2. Milo Question Display

```dart
// lib/features/onboarding/widgets/milo_question.dart
import 'package:flutter/material.dart';

/// Milo avatar with speech bubble containing question
class MiloQuestion extends StatefulWidget {
  const MiloQuestion({
    super.key,
    required this.avatar,
    required this.questionText,
  });

  final String avatar; // 'neutral' | 'excited' | 'curious' | 'thinking'
  final String questionText;

  @override
  State<MiloQuestion> createState() => _MiloQuestionState();
}

class _MiloQuestionState extends State<MiloQuestion>
    with SingleTickerProviderStateMixin {
  late AnimationController _controller;
  late Animation<Offset> _slideAnimation;
  late Animation<double> _fadeAnimation;

  @override
  void initState() {
    super.initState();
    _controller = AnimationController(
      duration: const Duration(milliseconds: 300),
      vsync: this,
    );

    _slideAnimation = Tween<Offset>(
      begin: const Offset(0, 0.2),
      end: Offset.zero,
    ).animate(CurvedAnimation(
      parent: _controller,
      curve: Curves.easeOut,
    ));

    _fadeAnimation = Tween<double>(
      begin: 0.0,
      end: 1.0,
    ).animate(CurvedAnimation(
      parent: _controller,
      curve: Curves.easeIn,
    ));

    _controller.forward();
  }

  @override
  void dispose() {
    _controller.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    return FadeTransition(
      opacity: _fadeAnimation,
      child: SlideTransition(
        position: _slideAnimation,
        child: Row(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            // Milo avatar
            Container(
              width: 40,
              height: 40,
              decoration: BoxDecoration(
                color: MiloColors.surfaceContainerHigh,
                borderRadius: BorderRadius.circular(20),
              ),
              child: Center(
                child: Text(
                  _getAvatarEmoji(widget.avatar),
                  style: const TextStyle(fontSize: 24),
                ),
              ),
            ),
            
            const SizedBox(width: 12),
            
            // Question text
            Expanded(
              child: Container(
                padding: const EdgeInsets.all(16),
                decoration: BoxDecoration(
                  color: MiloColors.surfaceContainerHigh,
                  borderRadius: BorderRadius.circular(18),
                ),
                child: Text(
                  widget.questionText,
                  style: MiloTypography.titleMedium.copyWith(
                    color: MiloColors.onSurface,
                    height: 1.4,
                  ),
                ),
              ),
            ),
          ],
        ),
      ),
    );
  }

  String _getAvatarEmoji(String avatar) {
    return switch (avatar) {
      'excited' => '🎬',
      'curious' => '🤔',
      'thinking' => '💭',
      'impressed' => '😎',
      _ => '🎭',
    };
  }
}
```

### 3. Single Choice Question

```dart
// lib/features/onboarding/widgets/single_choice_question.dart
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

/// Single choice button question
class SingleChoiceQuestion extends ConsumerWidget {
  const SingleChoiceQuestion({
    super.key,
    required this.options,
    required this.questionId,
  });

  final List<String> options;
  final String questionId;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    return Column(
      children: [
        for (var i = 0; i < options.length; i++) ...[
          TweenAnimationBuilder<double>(
            duration: Duration(milliseconds: 300 + (i * 100)),
            curve: Curves.easeOut,
            tween: Tween(begin: 0.0, end: 1.0),
            builder: (context, value, child) {
              return Opacity(
                opacity: value,
                child: Transform.translate(
                  offset: Offset(0, 20 * (1 - value)),
                  child: child,
                ),
              );
            },
            child: _ChoiceButton(
              label: options[i],
              onTap: () => _handleSelection(ref, options[i]),
            ),
          ),
          if (i < options.length - 1) const SizedBox(height: 12),
        ],
      ],
    );
  }

  void _handleSelection(WidgetRef ref, String selected) {
    final answer = QuizAnswer(
      questionId: questionId,
      type: QuestionType.singleChoice,
      selectedOption: selected,
    );
    
    ref.read(quizStateProvider.notifier).answerQuestion(answer);
  }
}

/// Single choice button widget
class _ChoiceButton extends StatefulWidget {
  const _ChoiceButton({
    required this.label,
    required this.onTap,
  });

  final String label;
  final VoidCallback onTap;

  @override
  State<_ChoiceButton> createState() => _ChoiceButtonState();
}

class _ChoiceButtonState extends State<_ChoiceButton> {
  bool _isPressed = false;

  @override
  Widget build(BuildContext context) {
    return GestureDetector(
      onTapDown: (_) => setState(() => _isPressed = true),
      onTapUp: (_) {
        setState(() => _isPressed = false);
        widget.onTap();
      },
      onTapCancel: () => setState(() => _isPressed = false),
      child: AnimatedContainer(
        duration: const Duration(milliseconds: 150),
        curve: Curves.easeOut,
        transform: Matrix4.identity()
          ..scale(_isPressed ? 0.98 : 1.0),
        decoration: BoxDecoration(
          color: MiloColors.surfaceContainerHigh,
          borderRadius: BorderRadius.circular(12),
          border: _isPressed
              ? Border.all(
                  color: MiloColors.primary.withOpacity(0.5),
                  width: 1.5,
                )
              : null,
        ),
        padding: const EdgeInsets.symmetric(vertical: 16, horizontal: 20),
        child: Center(
          child: Text(
            widget.label,
            style: MiloTypography.bodyLarge.copyWith(
              color: MiloColors.onSurface,
              fontWeight: FontWeight.w500,
            ),
          ),
        ),
      ),
    );
  }
}
```

### 4. Movie Choice Grid

```dart
// lib/features/onboarding/widgets/movie_grid_question.dart
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:cached_network_image/cached_network_image.dart';

/// Movie poster grid with multi-select
class MovieGridQuestion extends ConsumerStatefulWidget {
  const MovieGridQuestion({
    super.key,
    required this.movieOptions,
    required this.minSelections,
    required this.maxSelections,
    required this.questionId,
  });

  final List<MovieOption> movieOptions;
  final int minSelections;
  final int maxSelections;
  final String questionId;

  @override
  ConsumerState<MovieGridQuestion> createState() => _MovieGridQuestionState();
}

class _MovieGridQuestionState extends ConsumerState<MovieGridQuestion> {
  final Set<String> _selectedMovies = {};

  @override
  Widget build(BuildContext context) {
    final canContinue = _selectedMovies.length >= widget.minSelections;
    
    return Column(
      children: [
        // Helper text
        Padding(
          padding: const EdgeInsets.only(bottom: 16),
          child: Text(
            'Select at least ${widget.minSelections}',
            style: MiloTypography.bodyMedium.copyWith(
              color: MiloColors.onSurfaceVariant,
            ),
          ),
        ),
        
        // 3-column grid
        GridView.builder(
          shrinkWrap: true,
          physics: const NeverScrollableScrollPhysics(),
          gridDelegate: const SliverGridDelegateWithFixedCrossAxisCount(
            crossAxisCount: 3,
            crossAxisSpacing: 8,
            mainAxisSpacing: 8,
            childAspectRatio: 2 / 3, // Poster aspect ratio
          ),
          itemCount: widget.movieOptions.length,
          itemBuilder: (context, index) {
            final movie = widget.movieOptions[index];
            final isSelected = _selectedMovies.contains(movie.unifiedId);
            
            return _MoviePosterCard(
              movie: movie,
              isSelected: isSelected,
              onTap: () => _toggleSelection(movie.unifiedId),
            );
          },
        ),
        
        const SizedBox(height: 24),
        
        // Continue button
        SizedBox(
          width: double.infinity,
          height: 48,
          child: ElevatedButton(
            onPressed: canContinue ? _submitAnswer : null,
            style: ElevatedButton.styleFrom(
              backgroundColor: MiloColors.primary,
              disabledBackgroundColor: MiloColors.primary.withOpacity(0.3),
              foregroundColor: Colors.white,
              shape: RoundedRectangleBorder(
                borderRadius: BorderRadius.circular(24),
              ),
            ),
            child: Text(
              'Continue',
              style: MiloTypography.labelLarge.copyWith(
                color: Colors.white,
              ),
            ),
          ),
        ),
      ],
    );
  }

  void _toggleSelection(String movieId) {
    setState(() {
      if (_selectedMovies.contains(movieId)) {
        _selectedMovies.remove(movieId);
      } else {
        if (_selectedMovies.length < widget.maxSelections) {
          _selectedMovies.add(movieId);
        }
      }
    });
  }

  void _submitAnswer() {
    final answer = QuizAnswer(
      questionId: widget.questionId,
      type: QuestionType.movieGrid,
      selectedMovies: _selectedMovies.toList(),
    );
    
    ref.read(quizStateProvider.notifier).answerQuestion(answer);
  }
}

/// Individual movie poster card
class _MoviePosterCard extends StatefulWidget {
  const _MoviePosterCard({
    required this.movie,
    required this.isSelected,
    required this.onTap,
  });

  final MovieOption movie;
  final bool isSelected;
  final VoidCallback onTap;

  @override
  State<_MoviePosterCard> createState() => _MoviePosterCardState();
}

class _MoviePosterCardState extends State<_MoviePosterCard>
    with SingleTickerProviderStateMixin {
  late AnimationController _controller;
  late Animation<double> _scaleAnimation;

  @override
  void initState() {
    super.initState();
    _controller = AnimationController(
      duration: const Duration(milliseconds: 150),
      vsync: this,
    );
    _scaleAnimation = Tween<double>(begin: 1.0, end: 0.95).animate(
      CurvedAnimation(parent: _controller, curve: Curves.easeOut),
    );
  }

  @override
  void dispose() {
    _controller.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    return GestureDetector(
      onTapDown: (_) => _controller.forward(),
      onTapUp: (_) {
        _controller.reverse();
        widget.onTap();
      },
      onTapCancel: () => _controller.reverse(),
      child: ScaleTransition(
        scale: _scaleAnimation,
        child: AnimatedContainer(
          duration: const Duration(milliseconds: 200),
          decoration: BoxDecoration(
            borderRadius: BorderRadius.circular(8),
            border: widget.isSelected
                ? Border.all(
                    color: MiloColors.primary,
                    width: 3,
                  )
                : null,
            boxShadow: widget.isSelected
                ? [
                    BoxShadow(
                      color: MiloColors.primary.withOpacity(0.4),
                      blurRadius: 12,
                      spreadRadius: 2,
                    ),
                  ]
                : null,
          ),
          child: ClipRRect(
            borderRadius: BorderRadius.circular(8),
            child: Stack(
              fit: StackFit.expand,
              children: [
                // Poster image
                CachedNetworkImage(
                  imageUrl: widget.movie.posterUrl,
                  fit: BoxFit.cover,
                  placeholder: (context, url) => Container(
                    color: MiloColors.surfaceContainerHighest,
                    child: const Center(
                      child: Icon(
                        Icons.movie_outlined,
                        color: MiloColors.onSurfaceVariant,
                        size: 32,
                      ),
                    ),
                  ),
                  errorWidget: (context, url, error) => Container(
                    color: MiloColors.surfaceContainerHighest,
                    child: const Icon(
                      Icons.broken_image,
                      color: MiloColors.onSurfaceVariant,
                    ),
                  ),
                ),
                
                // Selection overlay
                if (widget.isSelected)
                  Container(
                    decoration: BoxDecoration(
                      color: MiloColors.primary.withOpacity(0.3),
                    ),
                    child: const Center(
                      child: Icon(
                        Icons.check_circle,
                        color: Colors.white,
                        size: 40,
                      ),
                    ),
                  ),
              ],
            ),
          ),
        ),
      ),
    );
  }
}
```

### 5. Multi-Chip Question

```dart
// lib/features/onboarding/widgets/multi_chip_question.dart
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

/// Multi-select chip question (for moods, themes, etc.)
class MultiChipQuestion extends ConsumerStatefulWidget {
  const MultiChipQuestion({
    super.key,
    required this.chipOptions,
    required this.minSelections,
    required this.maxSelections,
    required this.questionId,
  });

  final List<ChipOption> chipOptions;
  final int minSelections;
  final int maxSelections;
  final String questionId;

  @override
  ConsumerState<MultiChipQuestion> createState() => _MultiChipQuestionState();
}

class _MultiChipQuestionState extends ConsumerState<MultiChipQuestion> {
  final Set<String> _selectedChips = {};

  @override
  Widget build(BuildContext context) {
    final canContinue = _selectedChips.length >= widget.minSelections;
    
    return Column(
      children: [
        // Helper text
        Padding(
          padding: const EdgeInsets.only(bottom: 16),
          child: Text(
            'Select ${widget.minSelections}-${widget.maxSelections}',
            style: MiloTypography.bodyMedium.copyWith(
              color: MiloColors.onSurfaceVariant,
            ),
          ),
        ),
        
        // Wrap flow of chips
        Wrap(
          spacing: 8,
          runSpacing: 8,
          children: widget.chipOptions.map((chip) {
            final isSelected = _selectedChips.contains(chip.id);
            
            return _SelectableChip(
              label: chip.label,
              isSelected: isSelected,
              onTap: () => _toggleSelection(chip.id),
            );
          }).toList(),
        ),
        
        const SizedBox(height: 24),
        
        // Continue button
        SizedBox(
          width: double.infinity,
          height: 48,
          child: ElevatedButton(
            onPressed: canContinue ? _submitAnswer : null,
            style: ElevatedButton.styleFrom(
              backgroundColor: MiloColors.primary,
              disabledBackgroundColor: MiloColors.primary.withOpacity(0.3),
              foregroundColor: Colors.white,
              shape: RoundedRectangleBorder(
                borderRadius: BorderRadius.circular(24),
              ),
            ),
            child: Text(
              'Continue',
              style: MiloTypography.labelLarge.copyWith(
                color: Colors.white,
              ),
            ),
          ),
        ),
      ],
    );
  }

  void _toggleSelection(String chipId) {
    setState(() {
      if (_selectedChips.contains(chipId)) {
        _selectedChips.remove(chipId);
      } else {
        if (_selectedChips.length < widget.maxSelections) {
          _selectedChips.add(chipId);
        }
      }
    });
  }

  void _submitAnswer() {
    final answer = QuizAnswer(
      questionId: widget.questionId,
      type: QuestionType.multiChip,
      selectedChips: _selectedChips.toList(),
    );
    
    ref.read(quizStateProvider.notifier).answerQuestion(answer);
  }
}

/// Selectable chip widget
class _SelectableChip extends StatelessWidget {
  const _SelectableChip({
    required this.label,
    required this.isSelected,
    required this.onTap,
  });

  final String label;
  final bool isSelected;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    return InkWell(
      onTap: onTap,
      borderRadius: BorderRadius.circular(16),
      child: AnimatedContainer(
        duration: const Duration(milliseconds: 200),
        padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 10),
        decoration: BoxDecoration(
          color: isSelected
              ? MiloColors.primary.withOpacity(0.2)
              : MiloColors.surfaceContainerLow,
          borderRadius: BorderRadius.circular(16),
          border: isSelected
              ? Border.all(
                  color: MiloColors.primary.withOpacity(0.4),
                  width: 1,
                )
              : null,
        ),
        child: Text(
          label,
          style: MiloTypography.bodyMedium.copyWith(
            color: isSelected
                ? MiloColors.primary
                : MiloColors.onSurfaceVariant,
            fontWeight: isSelected ? FontWeight.w600 : FontWeight.w400,
          ),
        ),
      ),
    );
  }
}
```

### 6. Milo Reaction Overlay

```dart
// lib/features/onboarding/widgets/milo_reaction_overlay.dart
import 'package:flutter/material.dart';

/// Animated overlay showing Milo's reaction after answer
class MiloReactionOverlay extends StatefulWidget {
  const MiloReactionOverlay({
    super.key,
    required this.reaction,
  });

  final MiloReaction reaction;

  @override
  State<MiloReactionOverlay> createState() => _MiloReactionOverlayState();
}

class _MiloReactionOverlayState extends State<MiloReactionOverlay>
    with SingleTickerProviderStateMixin {
  late AnimationController _controller;
  late Animation<double> _fadeAnimation;
  late Animation<double> _scaleAnimation;

  @override
  void initState() {
    super.initState();
    _controller = AnimationController(
      duration: const Duration(milliseconds: 400),
      vsync: this,
    );

    _fadeAnimation = Tween<double>(begin: 0.0, end: 1.0).animate(
      CurvedAnimation(
        parent: _controller,
        curve: const Interval(0.0, 0.5),
      ),
    );

    _scaleAnimation = Tween<double>(begin: 0.8, end: 1.0).animate(
      CurvedAnimation(
        parent: _controller,
        curve: Curves.easeOutBack,
      ),
    );

    _controller.forward();
  }

  @override
  void dispose() {
    _controller.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    return FadeTransition(
      opacity: _fadeAnimation,
      child: Container(
        color: Colors.black54,
        child: Center(
          child: ScaleTransition(
            scale: _scaleAnimation,
            child: Container(
              margin: const EdgeInsets.symmetric(horizontal: 32),
              padding: const EdgeInsets.all(24),
              decoration: BoxDecoration(
                color: MiloColors.surfaceContainerHigh,
                borderRadius: BorderRadius.circular(20),
              ),
              child: Row(
                mainAxisSize: MainAxisSize.min,
                children: [
                  // Milo avatar
                  Text(
                    _getAvatarEmoji(widget.reaction.avatar),
                    style: const TextStyle(fontSize: 40),
                  ),
                  const SizedBox(width: 16),
                  // Reaction text
                  Flexible(
                    child: Text(
                      widget.reaction.text,
                      style: MiloTypography.bodyLarge.copyWith(
                        color: MiloColors.onSurface,
                        fontStyle: FontStyle.italic,
                      ),
                    ),
                  ),
                ],
              ),
            ),
          ),
        ),
      ),
    );
  }

  String _getAvatarEmoji(String avatar) {
    return switch (avatar) {
      'impressed' => '😎',
      'thoughtful' => '🤔',
      'excited' => '🎉',
      _ => '💭',
    };
  }
}
```

### 7. Quiz Completion Screen

```dart
// lib/features/onboarding/widgets/quiz_completion_screen.dart
import 'package:flutter/material.dart';
import 'package:go_router/go_router.dart';

/// Celebratory completion screen
class QuizCompletionScreen extends StatefulWidget {
  const QuizCompletionScreen({super.key});

  @override
  State<QuizCompletionScreen> createState() => _QuizCompletionScreenState();
}

class _QuizCompletionScreenState extends State<QuizCompletionScreen>
    with SingleTickerProviderStateMixin {
  late AnimationController _controller;
  late Animation<double> _fadeAnimation;
  late Animation<Offset> _slideAnimation;

  @override
  void initState() {
    super.initState();
    _controller = AnimationController(
      duration: const Duration(milliseconds: 800),
      vsync: this,
    );

    _fadeAnimation = Tween<double>(begin: 0.0, end: 1.0).animate(
      CurvedAnimation(
        parent: _controller,
        curve: Curves.easeIn,
      ),
    );

    _slideAnimation = Tween<Offset>(
      begin: const Offset(0, 0.3),
      end: Offset.zero,
    ).animate(CurvedAnimation(
      parent: _controller,
      curve: Curves.easeOut,
    ));

    _controller.forward();

    // Auto-advance after 2s
    Future.delayed(const Duration(seconds: 2), () {
      if (mounted) {
        context.go('/onboarding/providers');
      }
    });
  }

  @override
  void dispose() {
    _controller.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      backgroundColor: MiloColors.surface,
      body: SafeArea(
        child: Center(
          child: FadeTransition(
            opacity: _fadeAnimation,
            child: SlideTransition(
              position: _slideAnimation,
              child: Padding(
                padding: const EdgeInsets.symmetric(horizontal: 32),
                child: Column(
                  mainAxisAlignment: MainAxisAlignment.center,
                  children: [
                    // Milo celebration avatar
                    const Text('🎬', style: TextStyle(fontSize: 80)),
                    
                    const SizedBox(height: 32),
                    
                    // Completion message
                    Text(
                      "Perfect. I've got enough to start making recommendations.",
                      textAlign: TextAlign.center,
                      style: MiloTypography.headlineMedium.copyWith(
                        color: MiloColors.onSurface,
                      ),
                    ),
                    
                    const SizedBox(height: 16),
                    
                    Text(
                      'One more thing—',
                      textAlign: TextAlign.center,
                      style: MiloTypography.bodyLarge.copyWith(
                        color: MiloColors.onSurfaceVariant,
                      ),
                    ),
                    
                    const SizedBox(height: 32),
                    
                    // Loading indicator
                    const CircularProgressIndicator(
                      color: MiloColors.primary,
                    ),
                  ],
                ),
              ),
            ),
          ),
        ),
      ),
    );
  }
}
```

---

## Animations

### 1. Page Transitions

Questions transition with slide + fade:

```dart
// Custom page transition for question changes
class QuestionPageRoute extends PageRouteBuilder {
  QuestionPageRoute({required Widget child})
      : super(
          pageBuilder: (context, animation, secondaryAnimation) => child,
          transitionsBuilder: (context, animation, secondaryAnimation, child) {
            const begin = Offset(1.0, 0.0);
            const end = Offset.zero;
            const curve = Curves.easeOut;

            var tween = Tween(begin: begin, end: end)
                .chain(CurveTween(curve: curve));
            var offsetAnimation = animation.drive(tween);

            var fadeTween = Tween<double>(begin: 0.0, end: 1.0);
            var fadeAnimation = animation.drive(fadeTween);

            return FadeTransition(
              opacity: fadeAnimation,
              child: SlideTransition(
                position: offsetAnimation,
                child: child,
              ),
            );
          },
          transitionDuration: const Duration(milliseconds: 300),
        );
}
```

### 2. Selection Feedback

Movie posters scale + glow on selection:
- **Scale**: 1.0 → 0.95 on tap down
- **Glow**: Primary color shadow with 12px blur
- **Border**: 3px primary color border

Chips animate background and text color:
- **Duration**: 200ms
- **Background**: Surface container → Primary @ 20%
- **Border**: None → Primary @ 40%

### 3. Milo Reactions

Overlay with:
- **Fade in**: 200ms
- **Scale**: 0.8 → 1.0 with easeOutBack curve
- **Hold**: 1500ms
- **Fade out**: 200ms
- **Slide to next**: Overlaps with fade out

### 4. Progress Bar

Linear fill with:
- **Duration**: 300ms per step
- **Curve**: easeOut
- **Color**: Champagne Gold gradient

---

## API Integration

### Quiz Repository

```dart
// lib/features/onboarding/data/quiz_repository.dart
import 'package:riverpod_annotation/riverpod_annotation.dart';
import '../../../core/network/api_client.dart';
import 'models/quiz_models.dart';

part 'quiz_repository.g.dart';

@riverpod
QuizRepository quizRepository(QuizRepositoryRef ref) {
  final apiClient = ref.watch(apiClientProvider);
  return QuizRepository(apiClient: apiClient);
}

class QuizRepository {
  QuizRepository({required this.apiClient});

  final ApiClient apiClient;

  /// Fetch quiz questions from backend
  /// Can be static or dynamically generated
  Future<List<QuizQuestion>> fetchQuestions() async {
    try {
      final response = await apiClient.get(
        '/onboarding/quiz/content/$genre',
        queryParameters: {'content_intent': intent},
      );
      
      final data = response.data as List;
      return data
          .map((json) => QuizQuestion.fromJson(json as Map<String, dynamic>))
          .toList();
    } catch (e) {
      // Fallback to static questions if API fails
      return _getStaticQuestions();
    }
  }

  /// Fetch movie options from TMDB for grid questions
  Future<List<MovieOption>> fetchMovieOptions({
    required String contentType, // 'anime' | 'western' | 'both'
  }) async {
    final response = await apiClient.get(
      '/onboarding/quiz/content/$genre',
      queryParameters: {'content_intent': intent},
    );

    final data = response.data as List;
    return data
        .map((json) => MovieOption.fromJson(json as Map<String, dynamic>))
        .toList();
  }

  /// Submit completed taste profile to backend
  Future<void> submitTasteProfile(TasteProfile profile) async {
    await apiClient.post(
      '/onboarding/quiz/submit',
      data: profile.toJson(),
    );
  }

  /// Static fallback questions
  List<QuizQuestion> _getStaticQuestions() {
    return [
      const QuizQuestion(
        id: 'q1_preferences',
        order: 1,
        type: QuestionType.singleChoice,
        questionText: 'What kinds of stories do you want more of?',
        miloAvatar: 'curious',
        options: ['Anime', 'Western', 'Both Equally'],
      ),
      // Additional questions...
    ];
  }
}
```

---

## Navigation Flow

### Entry Point

```dart
// From Auth screen after successful sign-in
context.go('/onboarding/taste');
```

### Exit Points

```dart
// After quiz completion → Provider Connect
context.go('/onboarding/providers');

// Skip functionality (if implemented)
context.go('/home/chat'); // Directly to main app
```

### Router Configuration

```dart
// In lib/app/router.dart
GoRoute(
  path: '/onboarding/taste',
  parentNavigatorKey: _rootNavigatorKey,
  builder: (context, state) => const TasteQuizScreen(),
),
```

---

## Testing

### Unit Tests

```dart
// test/features/onboarding/quiz_state_test.dart
void main() {
  group('QuizState', () {
    test('initial state has first question', () async {
      final container = ProviderContainer(
        overrides: [
          quizRepositoryProvider.overrideWith((ref) => MockQuizRepository()),
        ],
      );

      final state = await container.read(quizStateProvider.future);

      expect(state.currentQuestionIndex, 0);
      expect(state.answers, isEmpty);
    });

    test('answerQuestion moves to next question', () async {
      // Test implementation
    });

    test('quiz completes after last question', () async {
      // Test implementation
    });
  });
}
```

### Widget Tests

```dart
// test/features/onboarding/taste_quiz_screen_test.dart
testWidgets('displays first question on load', (tester) async {
  await tester.pumpWidget(
    ProviderScope(
      child: MaterialApp(
        home: TasteQuizScreen(),
      ),
    ),
  );

  await tester.pumpAndSettle();

  expect(find.byType(MiloQuestion), findsOneWidget);
  expect(find.byType(SingleChoiceQuestion), findsOneWidget);
});

testWidgets('movie grid allows selection', (tester) async {
  // Test implementation
});
```

---

## File Structure

```
lib/features/onboarding/
├── data/
│   ├── models/
│   │   ├── quiz_models.dart
│   │   ├── quiz_models.freezed.dart
│   │   └── quiz_models.g.dart
│   └── quiz_repository.dart
│
├── presentation/
│   ├── taste_quiz_screen.dart
│   └── quiz_providers.dart
│
└── widgets/
    ├── quiz_progress_bar.dart
    ├── milo_question.dart
    ├── single_choice_question.dart
    ├── movie_grid_question.dart
    ├── multi_chip_question.dart
    ├── milo_reaction_overlay.dart
    └── quiz_completion_screen.dart
```

---

## Design Tokens

### Colors

| Token | Value | Usage |
|-------|-------|-------|
| `MiloColors.surface` | `#0E0E0E` | Screen background |
| `MiloColors.surfaceContainerLow` | `#131313` | Progress bar background |
| `MiloColors.surfaceContainerHigh` | `#262626` | Question bubble, buttons |
| `MiloColors.champagneGold` | `#D4AF37` | Progress bar fill |
| `MiloColors.primary` | `#84ADFF` | Selected state, continue button |
| `MiloColors.onSurface` | `#FFFFFF` | Primary text |
| `MiloColors.onSurfaceVariant` | `#ADAAAA` | Helper text |

### Typography

| Token | Font | Size | Weight | Usage |
|-------|------|------|--------|-------|
| `headlineMedium` | Manrope | 28px | 600 | Completion message |
| `titleMedium` | Inter | 20px | 500 | Question text |
| `bodyLarge` | Inter | 16px | 400 | Button labels |
| `bodyMedium` | Inter | 14px | 400 | Helper text |
| `labelLarge` | Inter | 14px | 500 | Continue button |

### Spacing

| Token | Value | Usage |
|-------|-------|-------|
| `spacing-xs` | 8px | Grid gaps, chip spacing |
| `spacing-sm` | 12px | Button vertical spacing |
| `spacing-md` | 16px | Screen padding |
| `spacing-lg` | 24px | Section spacing |
| `spacing-xl` | 32px | Large vertical gaps |

---

## Performance Considerations

### Image Loading

- Use `CachedNetworkImage` for movie posters
- Preload visible posters on question load
- Show placeholder shimmer during load

### State Optimization

- Quiz questions loaded once at screen mount
- Answers stored in memory (Map) until submission
- Minimal rebuilds using `ConsumerWidget`

### Animation Performance

- Use `AnimatedContainer` instead of `setState` animations
- Stagger grid item animations to avoid jank
- Dispose animation controllers properly

---

## Accessibility

### Screen Reader Support

```dart
// Add semantics to movie posters
Semantics(
  label: 'Movie poster for ${movie.title}',
  selected: isSelected,
  child: _MoviePosterCard(...),
)
```

### Keyboard Navigation

- Tab order: Question → Options → Continue
- Enter key triggers selection
- Arrow keys navigate chips/grid

### Color Contrast

- All text meets WCAG AA contrast ratio
- Selected state has 3px border for non-color indicators

---

## Edge Cases

| Scenario | Handling |
|----------|----------|
| API failure | Use static fallback questions |
| Network timeout | Show retry button, preserve answers |
| User navigates away | Save answers to Drift, resume on return |
| Backend rejects profile | Show error, allow retry |
| Empty movie results | Show generic message, skip question |

---

<summary>
Created comprehensive implementation documentation for the Taste Quiz screen (692 lines)
</summary>

<changes>
- /home/vasu/personal/milo/docs/screens/implementations/01-onboarding/TASTE_QUIZ.md: Created comprehensive documentation covering overview, data models, state management, widget implementations, animations, API integration, navigation, testing, and design specifications
</changes>

<verification>
- Tests passed: not run - documentation file
- LSP diagnostics: not run - documentation file
</verification>
