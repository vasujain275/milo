import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:cached_network_image/cached_network_image.dart';
import 'package:shimmer/shimmer.dart';
import 'package:milo/app/theme/colors.dart';
import 'package:milo/app/providers.dart';
import 'package:milo/app/shell/milo_top_bar.dart';
import 'package:milo/features/onboarding/data/models/quiz_models.dart';
import 'package:milo/features/onboarding/providers/quiz_provider.dart';

class TasteQuizScreen extends ConsumerStatefulWidget {
  const TasteQuizScreen({super.key});

  @override
  ConsumerState<TasteQuizScreen> createState() => _TasteQuizScreenState();
}

class _TasteQuizScreenState extends ConsumerState<TasteQuizScreen> {
  final _nicknameController = TextEditingController();
  bool _showNicknameInput = true;

  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addPostFrameCallback((_) {
      ref.read(quizNotifierProvider.notifier).loadQuestions();
    });
  }

  @override
  void dispose() {
    _nicknameController.dispose();
    super.dispose();
  }

  void _submitNickname() {
    final nickname = _nicknameController.text.trim();
    if (nickname.isNotEmpty) {
      ref.read(quizNotifierProvider.notifier).setNickname(nickname);
      setState(() {
        _showNicknameInput = false;
      });
    }
  }

  void _answerQuestion(List<String> values) {
    final state = ref.read(quizNotifierProvider);
    final currentQuestion = state.currentQuestion;
    if (currentQuestion != null) {
      ref
          .read(quizNotifierProvider.notifier)
          .answerQuestion(currentQuestion.id, values);
    }
  }

  void _nextQuestion() {
    ref.read(quizNotifierProvider.notifier).nextQuestion();
  }

  Future<void> _submitQuiz() async {
    final success = await ref.read(quizNotifierProvider.notifier).submitQuiz();
    if (!mounted) return;

    if (success) {
      ref.invalidate(onboardingStatusProvider);
      context.go('/home/discover');
      return;
    }

    final error = ref.read(quizNotifierProvider).error;
    if (error?.contains('AniList connection required') ?? false) {
      ref.invalidate(providerConnectionsProvider);
      context.go('/anilist-connect');
    }
  }

  @override
  Widget build(BuildContext context) {
    final quizState = ref.watch(quizNotifierProvider);
    return Scaffold(
      backgroundColor: MiloColors.surface,
      appBar: const MiloTopBar(),
      body: SafeArea(
        child: AnimatedSwitcher(
          duration: const Duration(milliseconds: 600),
          switchInCurve: Curves.easeOutCubic,
          switchOutCurve: Curves.easeInCubic,
          child: _showNicknameInput
              ? _buildNicknameInput()
              : _buildQuizContent(quizState),
        ),
      ),
    );
  }

  Widget _buildNicknameInput() {
    return Padding(
      key: const ValueKey('nickname_input'),
      padding: const EdgeInsets.all(24),
      child: Column(
        mainAxisAlignment: MainAxisAlignment.center,
        children: [
          Text(
            "Hey there! I'm Milo.",
            style: Theme.of(context).textTheme.titleLarge?.copyWith(
              color: MiloColors.onSurface,
              fontWeight: FontWeight.bold,
              letterSpacing: 0.5,
            ),
            textAlign: TextAlign.center,
          ),
          const SizedBox(height: 8),
          Text(
            "What should I call you?",
            style: Theme.of(context).textTheme.titleMedium?.copyWith(
              color: MiloColors.onSurfaceVariant,
            ),
            textAlign: TextAlign.center,
          ),
          const SizedBox(height: 32),
          // Cinematic minimalist input
          TextField(
            controller: _nicknameController,
            style: const TextStyle(
              color: MiloColors.onSurface,
              fontSize: 18,
              fontWeight: FontWeight.w500,
            ),
            decoration: InputDecoration(
              hintText: 'Enter your name...',
              hintStyle: TextStyle(
                color: MiloColors.onSurfaceVariant.withValues(alpha: 0.5),
              ),
              filled: false,
              enabledBorder: const UnderlineInputBorder(
                borderSide: BorderSide(
                  color: MiloColors.outlineVariant,
                  width: 0.5,
                ),
              ),
              focusedBorder: UnderlineInputBorder(
                borderSide: BorderSide(
                  color: MiloColors.primary.withValues(alpha: 0.8),
                  width: 1.5,
                ),
              ),
            ),
            textAlign: TextAlign.center,
            onSubmitted: (_) => _submitNickname(),
          ),
          const SizedBox(height: 32),
          // Continue button
          SizedBox(
            width: double.infinity,
            child: ElevatedButton(
              onPressed: _submitNickname,
              style: ElevatedButton.styleFrom(
                backgroundColor: MiloColors.primary,
                foregroundColor: MiloColors.onPrimary,
                padding: const EdgeInsets.symmetric(vertical: 16),
                shape: RoundedRectangleBorder(
                  borderRadius: BorderRadius.circular(12),
                ),
                elevation: 0,
              ),
              child: const Text(
                "Let's Go",
                style: TextStyle(
                  fontSize: 16,
                  fontWeight: FontWeight.w600,
                  letterSpacing: 0.5,
                ),
              ),
            ),
          ),
        ],
      ),
    );
  }

  Widget _buildQuizContent(QuizState state) {
    if (state.questions.isEmpty) {
      if (state.error != null) {
        return _buildQuizLoadError(state.error!);
      }

      return const Center(
        child: CircularProgressIndicator(color: MiloColors.primary),
      );
    }

    if (state.isComplete) {
      return _buildCompletionScreen(state);
    }

    final question = state.currentQuestion!;

    final currentAnswers = state.answers[question.id] ?? [];

    return Column(
      key: const ValueKey('quiz_content'),
      children: [
        // Cinematic progress bar
        _buildProgressBar(state.progress),

        Expanded(
          child: AnimatedSwitcher(
            duration: const Duration(milliseconds: 400),
            switchInCurve: Curves.easeOutCubic,
            switchOutCurve: Curves.easeInCubic,
            transitionBuilder: (child, animation) {
              return FadeTransition(
                opacity: animation,
                child: SlideTransition(
                  position: Tween<Offset>(
                    begin: const Offset(0.0, 0.05),
                    end: Offset.zero,
                  ).animate(animation),
                  child: child,
                ),
              );
            },
            child: SingleChildScrollView(
              key: ValueKey(question.id),
              padding: const EdgeInsets.symmetric(horizontal: 24, vertical: 16),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  // Question prompt
                  Text(
                    question.prompt,
                    style: Theme.of(context).textTheme.titleLarge?.copyWith(
                      color: MiloColors.onSurface,
                      fontWeight: FontWeight.w600,
                      letterSpacing: -0.2,
                      height: 1.3,
                    ),
                  ),
                  const SizedBox(height: 20),

                  // Question widget based on type
                  _buildQuestionWidget(question, currentAnswers),
                ],
              ),
            ),
          ),
        ),

        // Navigation buttons
        _buildNavigationButtons(state, currentAnswers),
      ],
    );
  }

  Widget _buildProgressBar(double progress) {
    return AnimatedContainer(
      duration: const Duration(milliseconds: 400),
      curve: Curves.easeOutCubic,
      height: 2,
      margin: const EdgeInsets.symmetric(horizontal: 24, vertical: 8),
      decoration: BoxDecoration(
        color: MiloColors.surfaceContainerHigh,
        borderRadius: BorderRadius.circular(1),
      ),
      child: FractionallySizedBox(
        alignment: Alignment.centerLeft,
        widthFactor: progress,
        child: Container(
          decoration: BoxDecoration(
            color: MiloColors.primary,
            borderRadius: BorderRadius.circular(1),
            boxShadow: [
              BoxShadow(
                color: MiloColors.primary.withValues(alpha: 0.5),
                blurRadius: 8,
                spreadRadius: 0,
              ),
            ],
          ),
        ),
      ),
    );
  }

  Widget _buildQuestionWidget(
    QuizQuestion question,
    List<String> currentAnswers,
  ) {
    switch (question.type) {
      case QuestionType.singleChoice:
        return _buildSingleChoice(question, currentAnswers);
      case QuestionType.multiChip:
        return _buildMultiChip(question, currentAnswers);
      case QuestionType.movieGrid:
        return _buildMovieGrid(question, currentAnswers);
    }
  }

  Widget _buildSingleChoice(QuizQuestion question, List<String> selected) {
    return Column(
      children: question.options.map((option) {
        final isSelected = selected.contains(option.value);
        return Padding(
          padding: const EdgeInsets.only(bottom: 12),
          child: InkWell(
            onTap: () => _answerQuestion([option.value]),
            borderRadius: BorderRadius.circular(12),
            child: AnimatedContainer(
              duration: const Duration(milliseconds: 300),
              curve: Curves.easeOutCubic,
              width: double.infinity,
              padding: const EdgeInsets.all(16),
              decoration: BoxDecoration(
                color: isSelected
                    ? MiloColors.surfaceContainerHighest
                    : MiloColors.surfaceContainerLow,
                borderRadius: BorderRadius.circular(12),
                border: Border.all(
                  color: isSelected
                      ? MiloColors.primary.withValues(alpha: 0.5)
                      : Colors.transparent,
                  width: 1,
                ),
                boxShadow: isSelected
                    ? [
                        BoxShadow(
                          color: MiloColors.primary.withValues(alpha: 0.1),
                          blurRadius: 16,
                          spreadRadius: 2,
                        ),
                      ]
                    : [],
              ),
              child: Row(
                children: [
                  Expanded(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Text(
                          option.label,
                          style: TextStyle(
                            color: isSelected
                                ? MiloColors.primary
                                : MiloColors.onSurface,
                            fontWeight: isSelected
                                ? FontWeight.w700
                                : FontWeight.w600,
                            fontSize: 15,
                            letterSpacing: 0.2,
                          ),
                        ),
                        if (option.description != null) ...[
                          const SizedBox(height: 4),
                          Text(
                            option.description!,
                            style: TextStyle(
                              color: MiloColors.onSurfaceVariant,
                              fontSize: 13,
                            ),
                          ),
                        ],
                      ],
                    ),
                  ),
                  if (isSelected)
                    const Icon(Icons.check_circle, color: MiloColors.primary),
                ],
              ),
            ),
          ),
        );
      }).toList(),
    );
  }

  Widget _buildMultiChip(QuizQuestion question, List<String> selected) {
    return Wrap(
      spacing: 10,
      runSpacing: 12,
      children: question.options.map((option) {
        final isSelected = selected.contains(option.value);
        return AnimatedContainer(
          duration: const Duration(milliseconds: 300),
          curve: Curves.easeOutCubic,
          decoration: BoxDecoration(
            borderRadius: BorderRadius.circular(100),
            boxShadow: isSelected
                ? [
                    BoxShadow(
                      color: MiloColors.primary.withValues(alpha: 0.15),
                      blurRadius: 12,
                      spreadRadius: 0,
                    ),
                  ]
                : [],
          ),
          child: FilterChip(
            label: Text(option.label),
            selected: isSelected,
            onSelected: (value) {
              final newSelection = List<String>.from(selected);
              if (value) {
                if (question.maxSelect == null ||
                    newSelection.length < question.maxSelect!) {
                  newSelection.add(option.value);
                }
              } else {
                newSelection.remove(option.value);
              }
              _answerQuestion(newSelection);
            },
            padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 8),
            backgroundColor: MiloColors.surfaceContainerLow,
            selectedColor: MiloColors.primary.withValues(alpha: 0.2),
            checkmarkColor: MiloColors.primary,
            showCheckmark: false,
            labelStyle: TextStyle(
              color: isSelected ? MiloColors.primary : MiloColors.onSurface,
              fontWeight: isSelected ? FontWeight.w600 : FontWeight.w500,
              fontSize: 14,
            ),
            side: BorderSide(
              color: isSelected
                  ? MiloColors.primary.withValues(alpha: 0.5)
                  : Colors.transparent,
              width: 1,
            ),
            shape: RoundedRectangleBorder(
              borderRadius: BorderRadius.circular(100),
            ),
          ),
        );
      }).toList(),
    );
  }

  Widget _buildMovieGrid(QuizQuestion question, List<String> selected) {
    final genre = question.genre ?? 'action';
    final contentIntent = ref.watch(
      onboardingStatusProvider.select(
        (value) => value.maybeWhen(
          data: (status) => status.contentIntent,
          orElse: () => null,
        ),
      ),
    );

    if (contentIntent == null) {
      return _buildShimmerGrid();
    }

    final request = (genre: genre, contentIntent: contentIntent);
    final moviesAsync = ref.watch(contentOptionsProvider(request));

    return moviesAsync.when(
      data: (movies) => _buildMovieGridContent(movies, selected),
      loading: () => _buildShimmerGrid(),
      error: (_, _) => _buildContentLoadError(
        onRetry: () => ref.invalidate(contentOptionsProvider(request)),
      ),
    );
  }

  Widget _buildMovieGridContent(
    List<ContentOption> movies,
    List<String> selected,
  ) {
    return Column(
      children: [
        GridView.builder(
          shrinkWrap: true,
          physics: const NeverScrollableScrollPhysics(),
          gridDelegate: const SliverGridDelegateWithFixedCrossAxisCount(
            crossAxisCount: 3,
            childAspectRatio: 0.65,
            crossAxisSpacing: 12,
            mainAxisSpacing: 12,
          ),
          itemCount: movies.length,
          itemBuilder: (context, index) {
            final movie = movies[index];
            final isSelected = selected.contains(movie.id);

            return GestureDetector(
              onTap: () => _toggleMovieSelection(movie.id, selected),
              child: AnimatedContainer(
                duration: const Duration(milliseconds: 300),
                curve: Curves.easeOutCubic,
                decoration: BoxDecoration(
                  borderRadius: BorderRadius.circular(12),
                  border: Border.all(
                    color: isSelected ? MiloColors.primary : Colors.transparent,
                    width: isSelected ? 2 : 0,
                  ),
                  boxShadow: isSelected
                      ? [
                          BoxShadow(
                            color: MiloColors.primary.withValues(alpha: 0.2),
                            blurRadius: 16,
                            spreadRadius: 2,
                          ),
                        ]
                      : null,
                ),
                child: ClipRRect(
                  borderRadius: BorderRadius.circular(isSelected ? 10 : 12),
                  child: Stack(
                    fit: StackFit.expand,
                    children: [
                      CachedNetworkImage(
                        imageUrl: movie.posterUrl,
                        fit: BoxFit.cover,
                        placeholder: (context, url) => Container(
                          color: MiloColors.surfaceContainerHigh,
                          child: const Center(
                            child: CircularProgressIndicator(
                              strokeWidth: 2,
                              color: MiloColors.primary,
                            ),
                          ),
                        ),
                        errorWidget: (context, url, error) => Container(
                          color: MiloColors.surfaceContainerHigh,
                          child: const Icon(
                            Icons.movie_outlined,
                            color: MiloColors.onSurfaceVariant,
                            size: 32,
                          ),
                        ),
                      ),
                      // Selection overlay
                      AnimatedOpacity(
                        duration: const Duration(milliseconds: 200),
                        opacity: isSelected ? 1.0 : 0.0,
                        child: Container(
                          color: Colors.black.withValues(alpha: 0.5),
                          child: const Center(
                            child: Icon(
                              Icons.check_circle,
                              color: Colors.white,
                              size: 40,
                            ),
                          ),
                        ),
                      ),
                      Positioned(
                        left: 8,
                        right: 8,
                        bottom: 8,
                        child: Column(
                          crossAxisAlignment: CrossAxisAlignment.start,
                          children: [
                            Text(
                              movie.title,
                              maxLines: 2,
                              overflow: TextOverflow.ellipsis,
                              style: const TextStyle(
                                color: Colors.white,
                                fontSize: 12,
                                fontWeight: FontWeight.w600,
                                shadows: [
                                  Shadow(color: Colors.black54, blurRadius: 6),
                                ],
                              ),
                            ),
                            const SizedBox(height: 2),
                            Text(
                              '${movie.year} • ${movie.provider} • ${movie.contentType}',
                              maxLines: 1,
                              overflow: TextOverflow.ellipsis,
                              style: const TextStyle(
                                color: Colors.white70,
                                fontSize: 10,
                                shadows: [
                                  Shadow(color: Colors.black54, blurRadius: 6),
                                ],
                              ),
                            ),
                          ],
                        ),
                      ),
                    ],
                  ),
                ),
              ),
            );
          },
        ),
        const SizedBox(height: 24),
      ],
    );
  }

  Widget _buildContentLoadError({required VoidCallback onRetry}) {
    return Container(
      width: double.infinity,
      padding: const EdgeInsets.all(18),
      decoration: BoxDecoration(
        color: MiloColors.surfaceContainerHigh,
        borderRadius: BorderRadius.circular(16),
        border: Border.all(color: MiloColors.outlineVariant),
      ),
      child: Column(
        children: [
          const Icon(
            Icons.image_not_supported_outlined,
            color: MiloColors.onSurfaceVariant,
            size: 32,
          ),
          const SizedBox(height: 10),
          Text(
            'Couldn\'t load these picks.',
            style: Theme.of(context).textTheme.titleSmall?.copyWith(
              color: MiloColors.onSurface,
              fontWeight: FontWeight.w700,
            ),
            textAlign: TextAlign.center,
          ),
          const SizedBox(height: 6),
          Text(
            'Check your connection and try again.',
            style: Theme.of(
              context,
            ).textTheme.bodySmall?.copyWith(color: MiloColors.onSurfaceVariant),
            textAlign: TextAlign.center,
          ),
          const SizedBox(height: 14),
          OutlinedButton.icon(
            onPressed: onRetry,
            icon: const Icon(Icons.refresh, size: 18),
            label: const Text('Retry'),
            style: OutlinedButton.styleFrom(
              foregroundColor: MiloColors.onSurface,
              side: const BorderSide(color: MiloColors.outlineVariant),
              shape: RoundedRectangleBorder(
                borderRadius: BorderRadius.circular(100),
              ),
            ),
          ),
        ],
      ),
    );
  }

  Widget _buildShimmerGrid() {
    return Shimmer.fromColors(
      baseColor: MiloColors.surfaceContainerHigh,
      highlightColor: MiloColors.surfaceContainerHighest,
      child: GridView.builder(
        shrinkWrap: true,
        physics: const NeverScrollableScrollPhysics(),
        gridDelegate: const SliverGridDelegateWithFixedCrossAxisCount(
          crossAxisCount: 3,
          childAspectRatio: 0.65,
          crossAxisSpacing: 12,
          mainAxisSpacing: 12,
        ),
        itemCount: 9, // Show 9 shimmer placeholders
        itemBuilder: (context, index) {
          return Container(
            decoration: BoxDecoration(
              color: MiloColors.surfaceContainerHigh,
              borderRadius: BorderRadius.circular(12),
            ),
          );
        },
      ),
    );
  }

  void _toggleMovieSelection(String movieId, List<String> currentSelection) {
    final newSelection = List<String>.from(currentSelection);
    if (newSelection.contains(movieId)) {
      newSelection.remove(movieId);
    } else {
      newSelection.add(movieId);
    }
    final question = ref.read(quizNotifierProvider).currentQuestion;
    if (question != null) {
      ref
          .read(quizNotifierProvider.notifier)
          .answerQuestion(question.id, newSelection);
    }
  }

  Widget _buildNavigationButtons(QuizState state, List<String> currentAnswers) {
    final question = state.currentQuestion;
    final canProceed =
        question != null &&
        (question.type == QuestionType.singleChoice
            ? currentAnswers.isNotEmpty
            : currentAnswers.length >= (question.minSelect ?? 1));

    return Container(
      padding: const EdgeInsets.fromLTRB(24, 12, 24, 24),
      decoration: BoxDecoration(
        gradient: LinearGradient(
          begin: Alignment.topCenter,
          end: Alignment.bottomCenter,
          colors: [
            MiloColors.surface.withValues(alpha: 0.0),
            MiloColors.surface,
          ],
          stops: const [0.0, 0.4],
        ),
      ),
      child: Row(
        children: [
          if (state.currentIndex > 0)
            TextButton(
              onPressed: () =>
                  ref.read(quizNotifierProvider.notifier).previousQuestion(),
              style: TextButton.styleFrom(
                foregroundColor: MiloColors.onSurfaceVariant,
                padding: const EdgeInsets.symmetric(
                  horizontal: 16,
                  vertical: 16,
                ),
              ),
              child: const Text('Back'),
            ),
          const Spacer(),
          AnimatedContainer(
            duration: const Duration(milliseconds: 300),
            decoration: BoxDecoration(
              boxShadow: canProceed
                  ? [
                      BoxShadow(
                        color: MiloColors.primary.withValues(alpha: 0.3),
                        blurRadius: 20,
                        spreadRadius: -5,
                      ),
                    ]
                  : [],
            ),
            child: ElevatedButton(
              onPressed: canProceed ? _nextQuestion : null,
              style: ElevatedButton.styleFrom(
                backgroundColor: MiloColors.primary,
                foregroundColor: MiloColors.onPrimary,
                disabledBackgroundColor: MiloColors.surfaceContainerHighest,
                disabledForegroundColor: MiloColors.onSurfaceVariant,
                padding: const EdgeInsets.symmetric(
                  horizontal: 32,
                  vertical: 16,
                ),
                shape: RoundedRectangleBorder(
                  borderRadius: BorderRadius.circular(12),
                ),
                elevation: 0,
              ),
              child: const Text(
                'Continue',
                style: TextStyle(
                  fontSize: 16,
                  fontWeight: FontWeight.w600,
                  letterSpacing: 0.5,
                ),
              ),
            ),
          ),
        ],
      ),
    );
  }

  Widget _buildQuizLoadError(String error) {
    return Padding(
      key: const ValueKey('quiz_load_error'),
      padding: const EdgeInsets.all(24),
      child: Center(
        child: Column(
          mainAxisAlignment: MainAxisAlignment.center,
          children: [
            const Icon(Icons.error_outline, size: 48, color: MiloColors.error),
            const SizedBox(height: 16),
            Text(
              'Couldn\'t load the quiz.',
              style: Theme.of(context).textTheme.titleMedium?.copyWith(
                color: MiloColors.onSurface,
                fontWeight: FontWeight.w700,
              ),
              textAlign: TextAlign.center,
            ),
            const SizedBox(height: 8),
            Text(
              'Please check your connection and try again.',
              style: Theme.of(context).textTheme.bodyMedium?.copyWith(
                color: MiloColors.onSurfaceVariant,
              ),
              textAlign: TextAlign.center,
            ),
            const SizedBox(height: 12),
            Text(
              error,
              style: const TextStyle(color: MiloColors.error),
              textAlign: TextAlign.center,
            ),
            const SizedBox(height: 24),
            ElevatedButton.icon(
              onPressed: () =>
                  ref.read(quizNotifierProvider.notifier).loadQuestions(),
              icon: const Icon(Icons.refresh),
              label: const Text('Retry'),
              style: ElevatedButton.styleFrom(
                backgroundColor: MiloColors.primary,
                foregroundColor: MiloColors.onPrimary,
                padding: const EdgeInsets.symmetric(
                  horizontal: 24,
                  vertical: 16,
                ),
                shape: RoundedRectangleBorder(
                  borderRadius: BorderRadius.circular(12),
                ),
                elevation: 0,
              ),
            ),
          ],
        ),
      ),
    );
  }

  Widget _buildCompletionScreen(QuizState state) {
    return Padding(
      padding: const EdgeInsets.all(24),
      child: Column(
        mainAxisAlignment: MainAxisAlignment.center,
        children: [
          // Cinematic success icon
          TweenAnimationBuilder<double>(
            tween: Tween(begin: 0.0, end: 1.0),
            duration: const Duration(milliseconds: 1000),
            curve: Curves.elasticOut,
            builder: (context, value, child) {
              return Transform.scale(
                scale: value,
                child: Container(
                  width: 100,
                  height: 100,
                  decoration: BoxDecoration(
                    shape: BoxShape.circle,
                    color: MiloColors.surfaceContainerLow,
                    border: Border.all(
                      color: MiloColors.primary.withValues(alpha: 0.3),
                      width: 2,
                    ),
                    boxShadow: [
                      BoxShadow(
                        color: MiloColors.primary.withValues(alpha: 0.2),
                        blurRadius: 40,
                        spreadRadius: 10,
                      ),
                    ],
                  ),
                  child: const Icon(
                    Icons.movie_filter_rounded,
                    size: 48,
                    color: MiloColors.primary,
                  ),
                ),
              );
            },
          ),
          const SizedBox(height: 32),
          Text(
            "You're all set, ${state.nickname}!",
            style: Theme.of(context).textTheme.headlineMedium?.copyWith(
              color: MiloColors.onSurface,
              fontWeight: FontWeight.bold,
              letterSpacing: 0.5,
            ),
            textAlign: TextAlign.center,
          ),
          const SizedBox(height: 12),
          Text(
            "I've learned your taste. Let's find something amazing to watch.",
            style: Theme.of(context).textTheme.titleMedium?.copyWith(
              color: MiloColors.onSurfaceVariant,
              height: 1.4,
            ),
            textAlign: TextAlign.center,
          ),
          const SizedBox(height: 40),
          SizedBox(
            width: double.infinity,
            child: ElevatedButton(
              onPressed: state.isSubmitting ? null : _submitQuiz,
              style: ElevatedButton.styleFrom(
                backgroundColor: MiloColors.primary,
                foregroundColor: MiloColors.onPrimary,
                padding: const EdgeInsets.symmetric(vertical: 16),
                shape: RoundedRectangleBorder(
                  borderRadius: BorderRadius.circular(12),
                ),
                elevation: 0,
              ),
              child: state.isSubmitting
                  ? const SizedBox(
                      width: 24,
                      height: 24,
                      child: CircularProgressIndicator(
                        color: MiloColors.onPrimary,
                        strokeWidth: 2.5,
                      ),
                    )
                  : const Text(
                      'Start Exploring',
                      style: TextStyle(
                        fontSize: 16,
                        fontWeight: FontWeight.w600,
                        letterSpacing: 0.5,
                      ),
                    ),
            ),
          ),
          if (state.error != null) ...[
            const SizedBox(height: 24),
            Text(
              state.error!,
              style: const TextStyle(color: MiloColors.error),
              textAlign: TextAlign.center,
            ),
          ],
        ],
      ),
    );
  }
}
