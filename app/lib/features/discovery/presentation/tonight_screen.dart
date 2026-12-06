import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../../catalog/data/catalog_repository.dart';
import '../../instance/controller/instance_controller.dart';
import '../../instance/data/instance_api.dart';
import '../../taste_memory/data/taste_memory_repository.dart';
import '../data/discovery_repository.dart';

class TonightScreen extends ConsumerStatefulWidget {
  const TonightScreen({super.key});

  @override
  ConsumerState<TonightScreen> createState() => _TonightScreenState();
}

class _TonightScreenState extends ConsumerState<TonightScreen> {
  final _resultAnchor = GlobalKey();
  final _controlsAnchor = GlobalKey();
  CatalogMedia? _media;
  int? _minutes;
  int? _episodes;
  bool _useTaste = false;
  bool _showAlternatives = false;
  int _selectedItem = 0;
  TonightRequest? _request;

  void _adjust(VoidCallback update) {
    setState(() {
      update();
      _request = null;
      _selectedItem = 0;
      _showAlternatives = false;
    });
  }

  void _submit() {
    final media = _media;
    setState(() {
      _request = TonightRequest.create(
        mediaTypes: media == null ? null : {media},
        availableMinutes: _minutes,
        episodeCount: media == CatalogMedia.movie ? null : _episodes,
        useTasteProfile: _useTaste,
      );
      _selectedItem = 0;
      _showAlternatives = false;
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
                  onSelected: (value) => _adjust(() => _media = value),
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
                _TasteChoice(
                  memory: taste,
                  useTaste: _useTaste,
                  onChanged: (value) => _adjust(() => _useTaste = value),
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
                        onRetry: () => ref.invalidate(tonightProvider(key!)),
                        onUseWithoutTaste: _useTaste
                            ? () => _adjust(() => _useTaste = false)
                            : null,
                      ),
                      data: (response) => _PickResult(
                        response: response,
                        selectedItem: _selectedItem,
                        showAlternatives: _showAlternatives,
                        onTryAnother: response.items.length > 1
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
                      ),
                    ),
                  ),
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
    required this.onRetry,
    this.onUseWithoutTaste,
  });

  final Object error;
  final VoidCallback onRetry;
  final VoidCallback? onUseWithoutTaste;

  @override
  Widget build(BuildContext context) {
    final message =
        error == TonightFailure.tasteMemoryDisabled ||
            error == InstanceFailure.tasteMemoryDisabled
        ? 'Taste memory was turned off. Turn it off for this request and try again.'
        : 'Could not get a pick right now. Check your connection and try again.';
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
                OutlinedButton(
                  key: const ValueKey('tonight-retry'),
                  onPressed: onRetry,
                  child: const Text('Try again'),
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
    required this.selectedItem,
    required this.showAlternatives,
    required this.onTryAnother,
    required this.onToggleAlternatives,
    required this.onSelect,
    required this.onAdjust,
    required this.onRemoveTimeLimit,
    required this.onRemoveEpisodeLimit,
  });

  final TonightResponse response;
  final int selectedItem;
  final bool showAlternatives;
  final VoidCallback? onTryAnother;
  final VoidCallback? onToggleAlternatives;
  final ValueChanged<int> onSelect;
  final VoidCallback onAdjust;
  final VoidCallback? onRemoveTimeLimit;
  final VoidCallback? onRemoveEpisodeLimit;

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
    if (response.status == TonightStatus.noFit || response.items.isEmpty) {
      return Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          ...freshness,
          _NoFit(
            axes: response.noFitAxes,
            onRemoveTimeLimit: onRemoveTimeLimit,
            onRemoveEpisodeLimit: onRemoveEpisodeLimit,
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
      ],
    );
  }
}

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
  });

  final List<String> axes;
  final VoidCallback? onRemoveTimeLimit;
  final VoidCallback? onRemoveEpisodeLimit;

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
