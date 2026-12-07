import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter/foundation.dart' show setEquals;
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../../catalog/data/catalog_repository.dart';
import '../../instance/controller/instance_controller.dart';
import '../../instance/data/instance_api.dart';
import '../../taste_memory/data/taste_memory_repository.dart';
import '../data/discovery_repository.dart';
import 'recommendation_feedback_controls.dart';

class TonightScreen extends ConsumerStatefulWidget {
  const TonightScreen({super.key});

  @override
  ConsumerState<TonightScreen> createState() => _TonightScreenState();
}

class _TonightScreenState extends ConsumerState<TonightScreen> {
  final _resultAnchor = GlobalKey();
  final _controlsAnchor = GlobalKey();
  final _refinementText = TextEditingController();
  final _groupPrompt = TextEditingController();
  String? _groupPromptError;
  CatalogMedia? _media;
  int? _minutes;
  int? _episodes;
  bool _together = false;
  int _viewerCount = 2;
  final Set<String> _contentLimits = {};
  bool _useTaste = false;
  bool _useLibraryEvidence = false;
  TonightMode _mode = TonightMode.deterministic;
  bool _showAlternatives = false;
  int _selectedItem = 0;
  TonightRequest? _request;
  TonightResponse? _lastResponse;
  TonightResponse? _retainedResponse;
  int _retainedItem = 0;
  ({
    CatalogMedia? media,
    int? minutes,
    int? episodes,
    bool together,
    int viewerCount,
    Set<String> contentLimits,
  })?
  _appliedControls;
  TonightRefinementKind? _refinementKind;
  bool _refinementExpanded = false;

  void _adjust(VoidCallback update) {
    setState(() {
      update();
    });
  }

  void _setTogether(bool value) {
    setState(() {
      _together = value;
      if (!value) {
        _viewerCount = 2;
        _contentLimits.clear();
        _groupPrompt.clear();
        _groupPromptError = null;
      }
      _request = null;
      _lastResponse = null;
      _retainedResponse = null;
      _appliedControls = null;
      _refinementText.clear();
      _refinementKind = null;
      _refinementExpanded = false;
    });
  }

  void _submit() {
    if (!_validateGroupPrompt()) return;
    final media = _media;
    setState(() {
      _request = TonightRequest.create(
        mode: _mode,
        mediaTypes: media == null ? null : {media},
        availableMinutes: _minutes,
        episodeCount: media == CatalogMedia.movie ? null : _episodes,
        useTasteProfile: _mode == TonightMode.ai && _together
            ? false
            : _useTaste,
        useLibraryEvidence:
            _mode == TonightMode.ai && !_together && _useLibraryEvidence,
        together: _together,
        viewerCount: _together ? _viewerCount : null,
        contentLimits: _together ? _contentLimits : const {},
        groupPrompt: _together && _groupPrompt.text.trim().isNotEmpty
            ? _groupPrompt.text
            : null,
      );
      _selectedItem = 0;
      _showAlternatives = false;
      _retainedResponse = null;
      _lastResponse = null;
      _appliedControls = (
        media: _media,
        minutes: _minutes,
        episodes: _episodes,
        together: _together,
        viewerCount: _viewerCount,
        contentLimits: Set.unmodifiable(_contentLimits),
      );
    });
  }

  @override
  void dispose() {
    _refinementText.dispose();
    _groupPrompt.dispose();
    super.dispose();
  }

  void _submitRefinement() {
    if (!_validateGroupPrompt()) return;
    final response = _lastResponse ?? _retainedResponse;
    if (response == null || response.items.isEmpty) return;
    final sourceIndex = _lastResponse == null ? _retainedItem : _selectedItem;
    final sourceItem =
        response.items[sourceIndex.clamp(0, response.items.length - 1)];
    final baseline = _appliedControls;
    final clear = <String>{};
    CatalogMedia? media;
    int? minutes;
    int? episodes;
    int? viewerCount;
    Set<String> contentLimits = const {};
    if (baseline != null && _media != baseline.media) {
      if (_media == null) {
        clear.add('media_types');
      } else {
        media = _media;
      }
    }
    if (baseline != null && _minutes != baseline.minutes) {
      if (_minutes == null) {
        clear.add('available_minutes');
      } else {
        minutes = _minutes;
      }
    }
    final effectiveEpisodes = _media == CatalogMedia.movie ? null : _episodes;
    if (baseline != null && effectiveEpisodes != baseline.episodes) {
      if (effectiveEpisodes == null) {
        clear.add('episode_count');
      } else {
        episodes = effectiveEpisodes;
      }
    }
    if (baseline != null && baseline.together && _together) {
      if (_viewerCount != baseline.viewerCount) viewerCount = _viewerCount;
      if (_contentLimits.isNotEmpty &&
          !setEquals(_contentLimits, baseline.contentLimits)) {
        contentLimits = Set.of(_contentLimits);
      } else if (_contentLimits.isEmpty && baseline.contentLimits.isNotEmpty) {
        clear.add('content_limits');
      }
    }
    final mood = _refinementText.text.trim();
    setState(() {
      _retainedResponse = response;
      _retainedItem = sourceIndex;
      _request = TonightRequest.create(
        mode: _mode,
        mediaTypes: media == null ? null : {media},
        availableMinutes: minutes,
        episodeCount: episodes,
        useTasteProfile: _mode == TonightMode.ai && _together
            ? false
            : _useTaste,
        useLibraryEvidence:
            _mode == TonightMode.ai && !_together && _useLibraryEvidence,
        together: baseline?.together == true && _together,
        viewerCount: baseline?.together == true && _together
            ? viewerCount ?? baseline!.viewerCount
            : null,
        contentLimits: contentLimits,
        groupPrompt: baseline?.together == true && _together
            ? (_groupPrompt.text.trim().isEmpty ? null : _groupPrompt.text)
            : null,
        mood: mood.isEmpty ? null : mood,
        refinementKind: _refinementKind,
        refineFrom: TonightRefineFrom(
          impressionId: response.impressionId,
          candidateImpressionId: sourceItem.candidateImpressionId,
        ),
        clearConstraints: clear,
      );
      _lastResponse = null;
      _selectedItem = 0;
      _showAlternatives = false;
    });
  }

  void _submitAnother() {
    _refinementText.clear();
    _refinementKind = null;
    _submitRefinement();
  }

  bool _validateGroupPrompt() {
    final prompt = _groupPrompt.text.trim();
    if (!_together || prompt.isEmpty) {
      if (_groupPromptError != null) {
        setState(() => _groupPromptError = null);
      }
      return true;
    }
    final error = prompt.runes.length > 120
        ? 'Keep the genre prompt to 120 characters or fewer.'
        : TonightRequest.isAllowedGroupGenre(prompt)
        ? null
        : 'Enter one supported genre, such as Mystery or Comedy.';
    setState(() => _groupPromptError = error);
    return error == null;
  }

  void _selectRefinement(TonightRefinementKind kind, String phrase) {
    setState(() {
      _refinementKind = kind;
      _refinementText.text = phrase;
      _refinementText.selection = TextSelection.collapsed(
        offset: _refinementText.text.length,
      );
    });
  }

  void _scrollToControls() {
    final anchor = _controlsAnchor.currentContext;
    if (anchor == null) return;
    Scrollable.ensureVisible(
      anchor,
      alignment: 0,
      duration: const Duration(milliseconds: 250),
      curve: Curves.easeOut,
    );
  }

  @override
  Widget build(BuildContext context) {
    final session = ref.watch(
      instanceControllerProvider.select((state) => state.verifiedSession),
    );
    final request = _request;
    final key = session == null || request == null
        ? null
        : (session: session, request: request);
    final result = key == null ? null : ref.watch(tonightProvider(key));
    if (key != null) {
      ref.listen(tonightProvider(key), (_, next) {
        if (!next.hasValue && !next.hasError) return;
        WidgetsBinding.instance.addPostFrameCallback((_) {
          if (next.hasValue && mounted) {
            if (_request?.requestId != request?.requestId) return;
            setState(() {
              _lastResponse = next.value;
              if (request?.refineFrom != null) {
                _retainedResponse = null;
                _appliedControls = (
                  media: _media,
                  minutes: _minutes,
                  episodes: _media == CatalogMedia.movie ? null : _episodes,
                  together: _together,
                  viewerCount: _viewerCount,
                  contentLimits: Set.unmodifiable(_contentLimits),
                );
              }
            });
          }
          final anchor = _resultAnchor.currentContext;
          if (mounted && anchor != null) {
            Scrollable.ensureVisible(
              anchor,
              duration: const Duration(milliseconds: 250),
              curve: Curves.easeOut,
            );
          }
        });
      });
    }
    final taste = session == null
        ? null
        : ref.watch(tasteMemoryProvider(session));
    final aiCapability = session == null
        ? null
        : ref.watch(tonightAICapabilityProvider(session));
    final theme = Theme.of(context);

    return Scaffold(
      appBar: AppBar(
        title: const Text("Tonight's pick"),
        leading: IconButton(
          tooltip: 'Back to Discover',
          onPressed: () =>
              context.canPop() ? context.pop() : context.go('/discover'),
          icon: const Icon(Icons.arrow_back_rounded),
        ),
      ),
      body: SafeArea(
        top: false,
        child: Align(
          alignment: Alignment.topCenter,
          child: ConstrainedBox(
            constraints: const BoxConstraints(maxWidth: 720),
            child: ListView(
              key: const ValueKey('tonight-screen'),
              padding: const EdgeInsets.fromLTRB(16, 8, 16, 28),
              children: [
                Text(
                  'A few choices, then one grounded pick.',
                  key: _controlsAnchor,
                  style: theme.textTheme.bodyLarge,
                ),
                const SizedBox(height: 20),
                _ChoiceSection<CatalogMedia?>(
                  title: 'What sounds good?',
                  labels: const {
                    null: 'Surprise me',
                    CatalogMedia.movie: 'Movie',
                    CatalogMedia.show: 'Series',
                    CatalogMedia.anime: 'Anime',
                  },
                  selected: _media,
                  onSelected: (value) => _adjust(() {
                    _media = value;
                    if (value == CatalogMedia.movie) _episodes = null;
                  }),
                ),
                const SizedBox(height: 16),
                _ChoiceSection<int?>(
                  title: 'Time available',
                  labels: const {
                    null: 'No limit',
                    60: '60 min',
                    90: '90 min',
                    120: '2 hours',
                  },
                  selected: _minutes,
                  onSelected: (value) => _adjust(() => _minutes = value),
                ),
                SwitchListTile.adaptive(
                  key: const ValueKey('tonight-together-toggle'),
                  contentPadding: EdgeInsets.zero,
                  title: const Text('Watching together'),
                  subtitle: const Text(
                    'Group constraints apply to this pick only.',
                  ),
                  value: _together,
                  onChanged: _setTogether,
                ),
                if (_together) ...[
                  const SizedBox(height: 8),
                  DropdownButtonFormField<int>(
                    key: const ValueKey('tonight-viewer-count'),
                    initialValue: _viewerCount,
                    decoration: const InputDecoration(
                      labelText: 'Number of viewers',
                    ),
                    items: [
                      for (var count = 2; count <= 12; count++)
                        DropdownMenuItem(value: count, child: Text('$count')),
                    ],
                    onChanged: (value) {
                      if (value != null) _adjust(() => _viewerCount = value);
                    },
                  ),
                  const SizedBox(height: 16),
                  _ContentLimitChoices(
                    selected: _contentLimits,
                    onToggle: (value) => _adjust(() {
                      if (!_contentLimits.add(value)) {
                        _contentLimits.remove(value);
                      }
                    }),
                  ),
                  const SizedBox(height: 8),
                  TextField(
                    key: const ValueKey('tonight-group-prompt'),
                    controller: _groupPrompt,
                    maxLength: 120,
                    textCapitalization: TextCapitalization.sentences,
                    onChanged: (_) {
                      if (_groupPromptError != null) {
                        setState(() => _groupPromptError = null);
                      }
                    },
                    decoration: const InputDecoration(
                      labelText: 'A genre everyone might enjoy',
                      hintText: 'For example, Mystery',
                      helperText:
                          'Use one genre such as Comedy, Drama, or Mystery.',
                    ).copyWith(errorText: _groupPromptError),
                  ),
                ],
                if (_media != CatalogMedia.movie) ...[
                  const SizedBox(height: 16),
                  _ChoiceSection<int?>(
                    title: 'Episodes',
                    labels: const {
                      null: 'No limit',
                      1: 'One episode',
                      2: 'Two episodes',
                      3: 'Three episodes',
                    },
                    selected: _episodes,
                    onSelected: (value) => _adjust(() => _episodes = value),
                  ),
                  if (_episodes != null || _minutes != null)
                    Padding(
                      padding: const EdgeInsets.only(top: 8),
                      child: Text(
                        'Episode runtime is not verified yet. A time or episode limit may return no fit; remove that limit to broaden the search.',
                        style: theme.textTheme.bodySmall?.copyWith(
                          color: theme.colorScheme.onSurfaceVariant,
                        ),
                      ),
                    ),
                ],
                const SizedBox(height: 12),
                if (!(_mode == TonightMode.ai && _together))
                  _TasteChoice(
                    memory: taste,
                    useTaste: _useTaste,
                    onChanged: (value) => _adjust(() => _useTaste = value),
                  ),
                const SizedBox(height: 12),
                _TonightModeChoice(
                  mode: _mode,
                  capability: aiCapability,
                  onChanged: (mode) => _adjust(() {
                    _mode = mode;
                    _request = null;
                    _lastResponse = null;
                    _retainedResponse = null;
                  }),
                ),
                if (_mode == TonightMode.ai && !_together) ...[
                  const SizedBox(height: 12),
                  _LibraryEvidenceChoice(
                    enabled: _useLibraryEvidence,
                    onChanged: (value) =>
                        _adjust(() => _useLibraryEvidence = value),
                  ),
                ],
                if (_mode == TonightMode.ai && _together)
                  Padding(
                    padding: const EdgeInsets.only(top: 8),
                    child: Text(
                      'Together picks use only the group constraints for this request. Personal taste and library evidence stay private.',
                      style: theme.textTheme.bodySmall,
                    ),
                  ),
                const SizedBox(height: 12),
                FilledButton.icon(
                  key: const ValueKey('tonight-submit'),
                  onPressed: session == null ? null : _submit,
                  icon: const Icon(Icons.auto_awesome_rounded),
                  label: Text(request == null ? 'Find a pick' : 'Pick again'),
                ),
                if (result != null) ...[
                  const SizedBox(height: 24),
                  KeyedSubtree(
                    key: _resultAnchor,
                    child: result.when(
                      skipLoadingOnRefresh: false,
                      loading: () => const _LoadingPick(),
                      error: (error, _) => _RequestError(
                        error: error,
                        retryable:
                            request?.mode != TonightMode.ai ||
                            error == TonightFailure.transport ||
                            error == TonightFailure.serviceUnavailable ||
                            error == TonightFailure.inProgress,
                        onRetry: () => ref.invalidate(tonightProvider(key!)),
                        onStartFresh: _submit,
                        onUseWithoutTaste: _useTaste
                            ? () => _adjust(() => _useTaste = false)
                            : null,
                      ),
                      data: (response) => _PickResult(
                        response: response,
                        together: _together,
                        session: session!,
                        selectedItem: _selectedItem,
                        showAlternatives: _showAlternatives,
                        onTryAnother: response.status == TonightStatus.aiSuccess
                            ? _submitAnother
                            : response.items.length > 1
                            ? () => setState(() {
                                _selectedItem =
                                    (_selectedItem + 1) % response.items.length;
                              })
                            : null,
                        onToggleAlternatives: response.items.length > 1
                            ? () => setState(
                                () => _showAlternatives = !_showAlternatives,
                              )
                            : null,
                        onSelect: (index) => setState(() {
                          _selectedItem = index;
                          _showAlternatives = false;
                        }),
                        onAdjust: _scrollToControls,
                        onRemoveTimeLimit: _minutes == null
                            ? null
                            : () => _adjust(() => _minutes = null),
                        onRemoveEpisodeLimit: _episodes == null
                            ? null
                            : () => _adjust(() => _episodes = null),
                        onRemoveContentLimits: _contentLimits.isEmpty
                            ? null
                            : () => _adjust(_contentLimits.clear),
                        refinementExpanded: _refinementExpanded,
                        refinementText: _refinementText,
                        onOpenRefinement: () => setState(
                          () => _refinementExpanded = !_refinementExpanded,
                        ),
                        onSelectRefinement: _selectRefinement,
                        onRefinementTextChanged: (value) => setState(() {
                          _refinementKind = _kindForPhrase(value);
                        }),
                        onSubmitRefinement: _submitRefinement,
                      ),
                    ),
                  ),
                  if (result.hasError && _retainedResponse != null) ...[
                    const SizedBox(height: 12),
                    _RetainedPick(
                      response: _retainedResponse!,
                      selectedItem: _retainedItem,
                    ),
                    if (_retainedResponse!.status == TonightStatus.ready) ...[
                      const SizedBox(height: 8),
                      _RefinementEditor(
                        textController: _refinementText,
                        onSelect: _selectRefinement,
                        onTextChanged: (value) => setState(() {
                          _refinementKind = _kindForPhrase(value);
                        }),
                        onSubmit: _submitRefinement,
                      ),
                    ],
                  ],
                ],
              ],
            ),
          ),
        ),
      ),
    );
  }
}

class _ChoiceSection<T> extends StatelessWidget {
  const _ChoiceSection({
    required this.title,
    required this.labels,
    required this.selected,
    required this.onSelected,
  });

  final String title;
  final Map<T, String> labels;
  final T selected;
  final ValueChanged<T> onSelected;

  @override
  Widget build(BuildContext context) => Column(
    crossAxisAlignment: CrossAxisAlignment.start,
    children: [
      Semantics(header: true, child: Text(title)),
      const SizedBox(height: 6),
      Wrap(
        spacing: 8,
        runSpacing: 2,
        children: [
          for (final entry in labels.entries)
            ChoiceChip(
              label: Text(entry.value),
              selected: selected == entry.key,
              onSelected: (_) => onSelected(entry.key),
            ),
        ],
      ),
    ],
  );
}

class _TonightModeChoice extends StatelessWidget {
  const _TonightModeChoice({
    required this.mode,
    required this.capability,
    required this.onChanged,
  });

  final TonightMode mode;
  final AsyncValue<AIWorkflowCapability>? capability;
  final ValueChanged<TonightMode> onChanged;

  @override
  Widget build(BuildContext context) {
    final aiState = capability;
    final aiEnabled = aiState?.valueOrNull == AIWorkflowCapability.available;
    final value = aiState?.valueOrNull;
    final message = aiState == null || aiState.hasError
        ? 'Could not check AI pick availability. Regular picks remain available.'
        : aiState.isLoading && value == null
        ? 'Checking whether AI picks are available…'
        : value == AIWorkflowCapability.disabled
        ? 'AI picks are disabled on this instance.'
        : value == AIWorkflowCapability.misconfigured
        ? 'AI picks are not configured on this instance.'
        : null;
    return Card(
      margin: EdgeInsets.zero,
      child: Padding(
        padding: const EdgeInsets.all(16),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Text('Pick style', style: Theme.of(context).textTheme.titleSmall),
            const SizedBox(height: 8),
            Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                ChoiceChip(
                  key: const ValueKey('tonight-mode-deterministic'),
                  label: const Text('Regular pick'),
                  selected: mode == TonightMode.deterministic,
                  onSelected: (_) => onChanged(TonightMode.deterministic),
                ),
                if (aiEnabled) ...[
                  const SizedBox(height: 8),
                  ChoiceChip(
                    key: const ValueKey('tonight-mode-ai'),
                    label: const Text('AI pick'),
                    selected: mode == TonightMode.ai,
                    onSelected: (_) => onChanged(TonightMode.ai),
                  ),
                ],
              ],
            ),
            if (message != null)
              Semantics(liveRegion: true, child: Text(message)),
            if (mode == TonightMode.ai && aiEnabled)
              const Text(
                'Milo will choose one verified title. Personal signals are optional and stay separate from group constraints.',
              ),
          ],
        ),
      ),
    );
  }
}

class _LibraryEvidenceChoice extends StatelessWidget {
  const _LibraryEvidenceChoice({
    required this.enabled,
    required this.onChanged,
  });

  final bool enabled;
  final ValueChanged<bool> onChanged;

  @override
  Widget build(BuildContext context) => Card(
    margin: EdgeInsets.zero,
    child: SwitchListTile.adaptive(
      key: const ValueKey('tonight-use-library-evidence'),
      contentPadding: const EdgeInsets.symmetric(horizontal: 16),
      title: const Text('Use my SIMKL library evidence'),
      subtitle: const Text(
        'Optional for this pick. Your library is not used unless you turn this on.',
      ),
      value: enabled,
      onChanged: onChanged,
    ),
  );
}

class _ContentLimitChoices extends StatelessWidget {
  const _ContentLimitChoices({required this.selected, required this.onToggle});

  final Set<String> selected;
  final ValueChanged<String> onToggle;

  static const _labels = {
    'violence': 'Violence',
    'sexual_content': 'Sexual content',
    'nudity': 'Nudity',
    'language': 'Language',
    'substance_use': 'Substance use',
    'frightening': 'Frightening',
  };

  @override
  Widget build(BuildContext context) => Column(
    crossAxisAlignment: CrossAxisAlignment.start,
    children: [
      Semantics(header: true, child: Text('Content to avoid (optional)')),
      const SizedBox(height: 6),
      Wrap(
        spacing: 8,
        runSpacing: 2,
        children: [
          for (final entry in _labels.entries)
            ChoiceChip(
              key: ValueKey('tonight-content-limit-${entry.key}'),
              label: Text(entry.value),
              selected: selected.contains(entry.key),
              onSelected: (_) => onToggle(entry.key),
            ),
        ],
      ),
      const SizedBox(height: 4),
      Text(
        'Content details are not verified yet. Choosing a limit may return no fit.',
        style: Theme.of(context).textTheme.bodySmall,
      ),
    ],
  );
}

class _TasteChoice extends StatelessWidget {
  const _TasteChoice({
    required this.memory,
    required this.useTaste,
    required this.onChanged,
  });

  final AsyncValue<TasteMemory>? memory;
  final bool useTaste;
  final ValueChanged<bool> onChanged;

  @override
  Widget build(BuildContext context) {
    final value = memory?.valueOrNull;
    if (value?.enabled == true) {
      return Card(
        margin: EdgeInsets.zero,
        child: Padding(
          padding: const EdgeInsets.all(16),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              MergeSemantics(
                child: Row(
                  children: [
                    const Expanded(
                      child: Text('Use my saved taste preferences'),
                    ),
                    Switch.adaptive(
                      key: const ValueKey('tonight-use-taste'),
                      value: useTaste,
                      onChanged: onChanged,
                    ),
                  ],
                ),
              ),
              const Text(
                'Optional for this pick. Saved preferences are used only while Taste memory is enabled.',
              ),
            ],
          ),
        ),
      );
    }
    return Card(
      margin: EdgeInsets.zero,
      child: Padding(
        padding: const EdgeInsets.all(16),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                const Padding(
                  padding: EdgeInsets.only(top: 2),
                  child: Icon(Icons.lock_outline_rounded),
                ),
                const SizedBox(width: 16),
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(
                        value == null
                            ? 'Taste preferences are not available'
                            : 'Taste preferences are off',
                      ),
                      const SizedBox(height: 4),
                      Text(
                        value == null
                            ? 'Personal preferences will not be used unless consent can be confirmed.'
                            : 'This pick will use your choices only.',
                      ),
                    ],
                  ),
                ),
              ],
            ),
            Align(
              alignment: Alignment.centerLeft,
              child: TextButton(
                onPressed: () => context.push('/taste-memory'),
                child: const Text('Manage'),
              ),
            ),
          ],
        ),
      ),
    );
  }
}

class _LoadingPick extends StatelessWidget {
  const _LoadingPick();

  @override
  Widget build(BuildContext context) => Card(
    child: Padding(
      padding: EdgeInsets.all(20),
      child: Semantics(
        liveRegion: true,
        label: 'Finding a grounded pick',
        child: Row(
          children: [
            CircularProgressIndicator(),
            SizedBox(width: 16),
            Expanded(child: Text('Finding a grounded pick…')),
          ],
        ),
      ),
    ),
  );
}

class _RequestError extends StatelessWidget {
  const _RequestError({
    required this.error,
    required this.retryable,
    required this.onRetry,
    this.onStartFresh,
    this.onUseWithoutTaste,
  });

  final Object error;
  final bool retryable;
  final VoidCallback onRetry;
  final VoidCallback? onStartFresh;
  final VoidCallback? onUseWithoutTaste;

  @override
  Widget build(BuildContext context) {
    final message = switch (error) {
      TonightFailure.disabled => 'AI picks are disabled on this instance. Choose a regular pick or ask the instance administrator to enable AI picks.',
      TonightFailure.misconfigured => 'AI picks are not configured on this instance. Choose a regular pick or try again later.',
      TonightFailure.providerUnavailable => 'The AI provider is temporarily unavailable. Start a new pick to try again.',
      TonightFailure.timeout =>
        'The AI pick timed out. Start a new pick to try again.',
      TonightFailure.noFit => 'No verified title matched those filters. Adjust your choices or try a new pick.',
      TonightFailure.insufficientEvidence => 'There is not enough verified evidence for a grounded AI pick. Try a regular pick or broaden your choices.',
      TonightFailure.invalidModelOutput => 'The AI response could not be verified as a title. Start a new pick or use a regular pick.',
      TonightFailure.staleEvidence => 'The title evidence changed before the pick could be completed. Start a fresh pick.',
      TonightFailure.indeterminate => 'The result could not be confirmed. Start a fresh pick before trying again.',
      TonightFailure.inProgress =>
        'This pick is still being processed. Retry to check the same request.',
      TonightFailure.requestConflict => 'This pick request conflicts with an earlier attempt. Start a fresh pick.',
      TonightFailure.tasteMemoryDisabled ||
      InstanceFailure.tasteMemoryDisabled => 'Taste memory was turned off. Turn it off for this request and try again.',
      TonightFailure.refinementRuntimeUnknown =>
        'I can’t verify a shorter runtime for this title.',
      TonightFailure.refinementSourceUnavailable =>
        'I can’t verify this title’s genres right now.',
      TonightFailure.invalidRequest =>
        'Check the genre and content limits above, then try again.',
      TonightFailure.refinementConstraintsInvalid =>
        'Those limits conflict. Adjust or remove a limit and try again.',
      TonightFailure.refinementNotFound => 'This pick can’t be refined now. Start a fresh pick with your current limits.',
      TonightFailure.unsupportedFeature => 'That refinement isn’t supported yet. Try one of the available options.',
      _ =>
        'Could not get a pick right now. Check your connection and try again.',
    };
    return Card(
      child: Padding(
        padding: const EdgeInsets.all(16),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Semantics(liveRegion: true, child: Text(message)),
            const SizedBox(height: 8),
            Wrap(
              spacing: 8,
              children: [
                if (retryable)
                  OutlinedButton(
                    key: const ValueKey('tonight-retry'),
                    onPressed: onRetry,
                    child: const Text('Check this pick'),
                  ),
                if (!retryable)
                  OutlinedButton(
                    key: const ValueKey('tonight-start-fresh'),
                    onPressed: onStartFresh,
                    child: const Text('Start a new pick'),
                  ),
                if (onUseWithoutTaste != null)
                  TextButton(
                    onPressed: onUseWithoutTaste,
                    child: const Text('Use choices only'),
                  ),
              ],
            ),
          ],
        ),
      ),
    );
  }
}

class _PickResult extends StatelessWidget {
  const _PickResult({
    required this.response,
    required this.together,
    required this.session,
    required this.selectedItem,
    required this.showAlternatives,
    required this.onTryAnother,
    required this.onToggleAlternatives,
    required this.onSelect,
    required this.onAdjust,
    required this.onRemoveTimeLimit,
    required this.onRemoveEpisodeLimit,
    required this.onRemoveContentLimits,
    required this.refinementExpanded,
    required this.refinementText,
    required this.onOpenRefinement,
    required this.onSelectRefinement,
    required this.onRefinementTextChanged,
    required this.onSubmitRefinement,
  });

  final TonightResponse response;
  final bool together;
  final Object session;
  final int selectedItem;
  final bool showAlternatives;
  final VoidCallback? onTryAnother;
  final VoidCallback? onToggleAlternatives;
  final ValueChanged<int> onSelect;
  final VoidCallback onAdjust;
  final VoidCallback? onRemoveTimeLimit;
  final VoidCallback? onRemoveEpisodeLimit;
  final VoidCallback? onRemoveContentLimits;
  final bool refinementExpanded;
  final TextEditingController refinementText;
  final VoidCallback onOpenRefinement;
  final void Function(TonightRefinementKind, String) onSelectRefinement;
  final ValueChanged<String> onRefinementTextChanged;
  final VoidCallback onSubmitRefinement;

  @override
  Widget build(BuildContext context) {
    final freshness = <Widget>[
      if (response.stale)
        _FreshnessNotice(
          title: 'Showing the last available recommendation data.',
          updatedAt: response.updatedAt,
          label: 'Recommendation data',
        ),
      if (response.libraryStale)
        _FreshnessNotice(
          title: 'Your library snapshot may be out of date.',
          updatedAt: response.libraryUpdatedAt,
          label: 'Library snapshot',
        ),
    ];
    if (response.status == TonightStatus.aiSuccess &&
        response.source == 'ai' &&
        response.items.length == 1) {
      return _AIPick(
        response: response,
        item: response.items.single,
        together: together,
        onShowAnother: onTryAnother,
        refinementExpanded: refinementExpanded,
        refinementText: refinementText,
        onOpenRefinement: onOpenRefinement,
        onRefinementTextChanged: onRefinementTextChanged,
        onSubmitRefinement: onSubmitRefinement,
        onAdjust: onAdjust,
      );
    }
    if (response.status == TonightStatus.aiSuccess ||
        response.status == TonightStatus.noFit ||
        response.items.isEmpty) {
      return Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          ...freshness,
          if (response.mode == TonightMode.ai)
            _AIUnavailablePick(
              noFit: response.status == TonightStatus.noFit,
              onAdjust: onAdjust,
              onShowAnother: onTryAnother,
            )
          else
            _NoFit(
              axes: response.noFitAxes,
              onRemoveTimeLimit: onRemoveTimeLimit,
              onRemoveEpisodeLimit: onRemoveEpisodeLimit,
              onRemoveContentLimits: onRemoveContentLimits,
            ),
        ],
      );
    }
    final selected = selectedItem.clamp(0, response.items.length - 1);
    final item = response.items[selected];
    final theme = Theme.of(context);
    final unknown = item.constraintMatch.entries
        .where((entry) => entry.value == 'unknown')
        .map((entry) => entry.key)
        .toList(growable: false);
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        ...freshness,
        Semantics(
          header: true,
          child: Text('Your pick', style: theme.textTheme.titleLarge),
        ),
        const SizedBox(height: 8),
        Card(
          key: const ValueKey('tonight-title-card'),
          clipBehavior: Clip.antiAlias,
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              ListTile(
                title: Text(item.title, style: theme.textTheme.titleLarge),
                subtitle: Text(
                  '${_mediaLabel(item.type)}${item.year == null ? '' : ' · ${item.year}'}',
                ),
                trailing: const Icon(Icons.arrow_outward_rounded),
                onTap: () =>
                    context.push('/library/title/${item.type.name}/${item.id}'),
                key: const ValueKey('tonight-title-details'),
              ),
              Padding(
                padding: const EdgeInsets.fromLTRB(16, 0, 16, 16),
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Semantics(
                      header: true,
                      child: Text(
                        'Why this?',
                        style: theme.textTheme.titleSmall,
                      ),
                    ),
                    const SizedBox(height: 4),
                    Text(item.reason),
                    if (response.tasteProfileUsed)
                      Padding(
                        padding: const EdgeInsets.only(top: 8),
                        child: Text(
                          'Your saved taste preferences contributed to this pick.',
                          style: theme.textTheme.bodySmall,
                        ),
                      ),
                    if (unknown.isNotEmpty) ...[
                      const SizedBox(height: 8),
                      Text(
                        'Not verified: ${unknown.join(', ')}. This is not a confirmed fit for those details.',
                        style: theme.textTheme.bodySmall?.copyWith(
                          color: theme.colorScheme.onSurfaceVariant,
                        ),
                      ),
                    ],
                    if (response.libraryUpdatedAt != null)
                      Padding(
                        padding: const EdgeInsets.only(top: 8),
                        child: Text(
                          'Library snapshot updated ${_date(response.libraryUpdatedAt!)}.',
                          style: theme.textTheme.bodySmall,
                        ),
                      ),
                  ],
                ),
              ),
            ],
          ),
        ),
        RecommendationFeedbackControls(
          key: ValueKey((
            'tonight-feedback',
            session,
            item.candidateImpressionId,
            item.type,
            item.id,
          )),
          session: session,
          candidateImpressionId: item.candidateImpressionId,
          mediaType: item.type,
          simklItemId: item.id,
        ),
        const SizedBox(height: 8),
        Wrap(
          spacing: 8,
          runSpacing: 4,
          children: [
            if (onTryAnother != null)
              FilledButton.tonalIcon(
                key: const ValueKey('tonight-try-another'),
                onPressed: onTryAnother,
                icon: const Icon(Icons.swap_horiz_rounded),
                label: const Text('Try another'),
              ),
            TextButton(
              key: const ValueKey('tonight-adjust-choices'),
              onPressed: onAdjust,
              child: const Text('Adjust choices'),
            ),
            if (onToggleAlternatives != null)
              TextButton.icon(
                key: const ValueKey('tonight-show-alternatives'),
                onPressed: onToggleAlternatives,
                icon: Icon(
                  showAlternatives
                      ? Icons.expand_less_rounded
                      : Icons.expand_more_rounded,
                ),
                label: Text(
                  showAlternatives ? 'Hide alternatives' : 'Show alternatives',
                ),
              ),
          ],
        ),
        if (showAlternatives)
          for (var index = 0; index < response.items.length; index++)
            if (index != selected)
              Card(
                child: ListTile(
                  title: Text(response.items[index].title),
                  subtitle: Text(response.items[index].reason),
                  trailing: const Icon(Icons.chevron_right_rounded),
                  onTap: () => onSelect(index),
                ),
              ),
        if (response.status == TonightStatus.ready) ...[
          const SizedBox(height: 8),
          OutlinedButton.icon(
            key: const ValueKey('tonight-refine-open'),
            onPressed: onOpenRefinement,
            icon: Icon(
              refinementExpanded
                  ? Icons.expand_less_rounded
                  : Icons.tune_rounded,
            ),
            label: Text(
              refinementExpanded ? 'Close refinement' : 'Refine this pick',
            ),
          ),
          if (refinementExpanded)
            _RefinementEditor(
              textController: refinementText,
              onSelect: onSelectRefinement,
              onTextChanged: onRefinementTextChanged,
              onSubmit: onSubmitRefinement,
            ),
        ],
      ],
    );
  }
}

class _AIUnavailablePick extends StatelessWidget {
  const _AIUnavailablePick({
    required this.noFit,
    required this.onAdjust,
    required this.onShowAnother,
  });

  final bool noFit;
  final VoidCallback onAdjust;
  final VoidCallback? onShowAnother;

  @override
  Widget build(BuildContext context) => Card(
    child: Padding(
      padding: const EdgeInsets.all(16),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Semantics(
            liveRegion: true,
            child: Text(
              noFit
                  ? 'No verified title matched these choices. This AI pick did not fall back to a regular pick.'
                  : 'Milo could not verify one grounded AI pick. This was not replaced with a regular pick.',
            ),
          ),
          const SizedBox(height: 8),
          Wrap(
            spacing: 8,
            children: [
              if (onShowAnother != null)
                FilledButton.tonal(
                  key: const ValueKey('tonight-ai-show-another'),
                  onPressed: onShowAnother,
                  child: const Text('Show another'),
                ),
              TextButton(
                key: const ValueKey('tonight-ai-adjust'),
                onPressed: onAdjust,
                child: const Text('Adjust choices'),
              ),
            ],
          ),
        ],
      ),
    ),
  );
}

class _AIPick extends StatelessWidget {
  const _AIPick({
    required this.response,
    required this.item,
    required this.together,
    required this.onShowAnother,
    required this.refinementExpanded,
    required this.refinementText,
    required this.onOpenRefinement,
    required this.onRefinementTextChanged,
    required this.onSubmitRefinement,
    required this.onAdjust,
  });

  final TonightResponse response;
  final TonightItem item;
  final bool together;
  final VoidCallback? onShowAnother;
  final bool refinementExpanded;
  final TextEditingController refinementText;
  final VoidCallback onOpenRefinement;
  final ValueChanged<String> onRefinementTextChanged;
  final VoidCallback onSubmitRefinement;
  final VoidCallback onAdjust;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final source = together
        ? 'Verified catalog evidence'
        : switch (item.sourceClass) {
            'library' || 'saved_library' => 'Your saved library',
            'rated_titles' => 'Titles you rated',
            'loved_titles' => 'Titles you loved',
            'trending' => 'Trending titles',
            'discovery' => 'Verified discovery titles',
            final value? => value,
            null => 'Verified title evidence',
          };
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Semantics(
          header: true,
          child: Text('Tonight’s AI pick', style: theme.textTheme.titleLarge),
        ),
        const SizedBox(height: 8),
        Card(
          key: const ValueKey('tonight-ai-title-card'),
          clipBehavior: Clip.antiAlias,
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              ListTile(
                title: Text(item.title, style: theme.textTheme.titleLarge),
                subtitle: Text(
                  '${_mediaLabel(item.type)}${item.year == null ? '' : ' · ${item.year}'}',
                ),
                trailing: const Icon(Icons.arrow_outward_rounded),
                onTap: () =>
                    context.push('/library/title/${item.type.name}/${item.id}'),
                key: const ValueKey('tonight-ai-title-details'),
              ),
              Padding(
                padding: const EdgeInsets.fromLTRB(16, 0, 16, 16),
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Semantics(
                      header: true,
                      child: Text(
                        'Why this?',
                        style: theme.textTheme.titleSmall,
                      ),
                    ),
                    const SizedBox(height: 4),
                    Text(item.reason),
                    const SizedBox(height: 10),
                    Text('Evidence: $source', style: theme.textTheme.bodySmall),
                    if (!together && response.tasteProfileUsed)
                      Padding(
                        padding: const EdgeInsets.only(top: 4),
                        child: Text(
                          'Your saved taste preferences were used for this pick.',
                          style: theme.textTheme.bodySmall,
                        ),
                      ),
                    if (item.uncertainty case final uncertainty?
                        when uncertainty.isNotEmpty)
                      Padding(
                        padding: const EdgeInsets.only(top: 6),
                        child: Text(
                          uncertainty,
                          style: theme.textTheme.bodySmall?.copyWith(
                            color: theme.colorScheme.onSurfaceVariant,
                          ),
                        ),
                      ),
                    if (!together && response.libraryUpdatedAt != null)
                      Padding(
                        padding: const EdgeInsets.only(top: 6),
                        child: Text(
                          'Library snapshot updated ${_date(response.libraryUpdatedAt!)}.',
                          style: theme.textTheme.bodySmall,
                        ),
                      ),
                  ],
                ),
              ),
            ],
          ),
        ),
        Wrap(
          spacing: 8,
          runSpacing: 4,
          children: [
            if (onShowAnother != null)
              FilledButton.tonal(
                key: const ValueKey('tonight-ai-show-another'),
                onPressed: onShowAnother,
                child: const Text('Show another'),
              ),
            OutlinedButton.icon(
              key: const ValueKey('tonight-ai-refine-open'),
              onPressed: onOpenRefinement,
              icon: const Icon(Icons.tune_rounded),
              label: Text(refinementExpanded ? 'Close refinement' : 'Refine'),
            ),
            TextButton(
              key: const ValueKey('tonight-ai-adjust'),
              onPressed: onAdjust,
              child: const Text('Adjust choices'),
            ),
          ],
        ),
        if (refinementExpanded)
          _RefinementEditor(
            textController: refinementText,
            onSelect: (_, phrase) => onRefinementTextChanged(phrase),
            onTextChanged: onRefinementTextChanged,
            onSubmit: onSubmitRefinement,
          ),
      ],
    );
  }
}

class _RefinementEditor extends StatelessWidget {
  const _RefinementEditor({
    required this.textController,
    required this.onSelect,
    required this.onTextChanged,
    required this.onSubmit,
  });

  final TextEditingController textController;
  final void Function(TonightRefinementKind, String) onSelect;
  final ValueChanged<String> onTextChanged;
  final VoidCallback onSubmit;

  @override
  Widget build(BuildContext context) => Card(
    key: const ValueKey('tonight-refinement-editor'),
    margin: const EdgeInsets.only(top: 8),
    child: Padding(
      padding: const EdgeInsets.all(16),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          const Text('What would you change?'),
          const SizedBox(height: 8),
          Wrap(
            spacing: 8,
            runSpacing: 4,
            children: [
              _refinementChip(
                'Shorter',
                'tonight-refinement-shorter',
                TonightRefinementKind.shorter,
                'shorter',
              ),
              _refinementChip(
                'Less scary',
                'tonight-refinement-less-scary',
                TonightRefinementKind.lessScary,
                'less scary',
              ),
              _refinementChip(
                'More like this',
                'tonight-refinement-more-like-this',
                TonightRefinementKind.moreLikeThis,
                'more like this',
              ),
            ],
          ),
          const SizedBox(height: 16),
          TextField(
            key: const ValueKey('tonight-refinement-text'),
            controller: textController,
            maxLength: 120,
            textCapitalization: TextCapitalization.sentences,
            decoration: const InputDecoration(
              labelText: 'Refine this pick',
              counterText: '',
              border: OutlineInputBorder(),
            ),
            onChanged: onTextChanged,
          ),
          const SizedBox(height: 8),
          Text(
            'Only the listed refinement phrases are supported right now.',
            style: Theme.of(context).textTheme.bodySmall,
          ),
          const SizedBox(height: 8),
          SizedBox(
            width: double.infinity,
            child: FilledButton.icon(
              key: const ValueKey('tonight-refine-submit'),
              onPressed: onSubmit,
              icon: const Icon(Icons.auto_awesome_rounded),
              label: const Text('Refine pick'),
            ),
          ),
        ],
      ),
    ),
  );

  Widget _refinementChip(
    String label,
    String key,
    TonightRefinementKind kind,
    String phrase,
  ) => ActionChip(
    key: ValueKey(key),
    label: Text(label),
    onPressed: () => onSelect(kind, phrase),
  );
}

class _RetainedPick extends StatelessWidget {
  const _RetainedPick({required this.response, required this.selectedItem});

  final TonightResponse response;
  final int selectedItem;

  @override
  Widget build(BuildContext context) {
    if (response.items.isEmpty) return const SizedBox.shrink();
    final item =
        response.items[selectedItem.clamp(0, response.items.length - 1)];
    return Card(
      child: ListTile(
        leading: const Icon(Icons.bookmark_outline_rounded),
        title: Text(item.title),
        subtitle: const Text('Your previous pick is still available.'),
      ),
    );
  }
}

TonightRefinementKind? _kindForPhrase(String phrase) =>
    switch (phrase.trim().toLowerCase().replaceAll(RegExp(r'\s+'), ' ')) {
      'shorter' => TonightRefinementKind.shorter,
      'less scary' => TonightRefinementKind.lessScary,
      'more like this' => TonightRefinementKind.moreLikeThis,
      _ => null,
    };

class _FreshnessNotice extends StatelessWidget {
  const _FreshnessNotice({
    required this.title,
    required this.updatedAt,
    required this.label,
  });

  final String title;
  final DateTime? updatedAt;
  final String label;

  @override
  Widget build(BuildContext context) => Card(
    child: ListTile(
      leading: const Icon(Icons.sync_problem_rounded),
      title: Text(title),
      subtitle: updatedAt == null
          ? null
          : Text('$label updated ${_date(updatedAt!)}.'),
    ),
  );
}

class _NoFit extends StatelessWidget {
  const _NoFit({
    required this.axes,
    this.onRemoveTimeLimit,
    this.onRemoveEpisodeLimit,
    this.onRemoveContentLimits,
  });

  final List<String> axes;
  final VoidCallback? onRemoveTimeLimit;
  final VoidCallback? onRemoveEpisodeLimit;
  final VoidCallback? onRemoveContentLimits;

  @override
  Widget build(BuildContext context) => Card(
    child: Padding(
      padding: const EdgeInsets.all(16),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Semantics(
            liveRegion: true,
            child: Text(
              'No verified titles fit those limits.',
              style: Theme.of(context).textTheme.titleMedium,
            ),
          ),
          const SizedBox(height: 6),
          Text(
            axes.isEmpty
                ? 'Relax a limit to widen the search.'
                : 'No candidates met: ${axes.join(', ')}. Relax a limit to widen the search.',
          ),
          if (onRemoveTimeLimit != null)
            TextButton(
              onPressed: onRemoveTimeLimit,
              child: const Text('Remove time limit'),
            ),
          if (onRemoveEpisodeLimit != null)
            TextButton(
              onPressed: onRemoveEpisodeLimit,
              child: const Text('Remove episode limit'),
            ),
          if (onRemoveContentLimits != null)
            TextButton(
              key: const ValueKey('tonight-clear-content-limits'),
              onPressed: onRemoveContentLimits,
              child: const Text('Clear content limits'),
            ),
        ],
      ),
    ),
  );
}

String _mediaLabel(CatalogMedia type) => switch (type) {
  CatalogMedia.movie => 'Movie',
  CatalogMedia.show => 'Series',
  CatalogMedia.anime => 'Anime',
};

String _date(DateTime value) => '${value.toLocal()}';
