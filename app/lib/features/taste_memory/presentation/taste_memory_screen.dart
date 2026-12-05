import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../../instance/controller/instance_controller.dart';
import '../../instance/data/instance_api.dart';
import '../data/taste_memory_repository.dart';

class TasteMemoryScreen extends ConsumerStatefulWidget {
  const TasteMemoryScreen({required this.session, super.key});

  final Object session;

  @override
  ConsumerState<TasteMemoryScreen> createState() => _TasteMemoryScreenState();
}

class _TasteMemoryScreenState extends ConsumerState<TasteMemoryScreen> {
  bool _busy = false;
  bool _refreshingAfterDisabled = false;
  String? _error;

  Future<void> _mutate(Future<void> Function() operation) async {
    if (_busy) return;
    setState(() {
      _busy = true;
      _error = null;
    });
    try {
      await operation();
      if (!mounted) return;
      ref.invalidate(tasteMemoryProvider(widget.session));
    } on InstanceFailure catch (failure) {
      if (failure == InstanceFailure.tasteMemoryDisabled && mounted) {
        _refreshingAfterDisabled = true;
        ref.invalidate(tasteMemoryProvider(widget.session));
      }
      if (mounted) setState(() => _error = instanceFailureMessage(failure));
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  Future<bool> _confirmDelete(
    String title,
    String detail,
    String action,
  ) async {
    return await showDialog<bool>(
          context: context,
          builder: (dialogContext) => AlertDialog(
            title: Text(title),
            content: Text(detail),
            actions: [
              TextButton(
                onPressed: () => Navigator.pop(dialogContext, false),
                child: const Text('Cancel'),
              ),
              FilledButton(
                style: FilledButton.styleFrom(
                  backgroundColor: Theme.of(context).colorScheme.error,
                  foregroundColor: Theme.of(context).colorScheme.onError,
                ),
                onPressed: () => Navigator.pop(dialogContext, true),
                child: Text(action),
              ),
            ],
          ),
        ) ??
        false;
  }

  Future<void> _edit([TastePreference? preference]) async {
    final draft = await showDialog<TastePreferenceDraft>(
      context: context,
      builder: (context) => _PreferenceDialog(preference: preference),
    );
    if (draft == null || !mounted) return;
    await _mutate(
      () => ref
          .read(tasteMemoryRepositoryProvider)
          .save(widget.session, draft, id: preference?.id),
    );
  }

  Future<void> _delete(TastePreference preference) async {
    final confirmed = await _confirmDelete(
      'Delete saved preference?',
      '“${preference.value}” will be removed from taste memory.',
      'Delete preference',
    );
    if (!confirmed || !mounted) return;
    await _mutate(
      () => ref
          .read(tasteMemoryRepositoryProvider)
          .delete(widget.session, preference.id),
    );
  }

  Future<void> _deleteAll() async {
    final confirmed = await _confirmDelete(
      'Delete all saved preferences?',
      'This permanently removes every saved taste preference for this account.',
      'Delete all',
    );
    if (!confirmed || !mounted) return;
    await _mutate(
      () =>
          ref.read(tasteMemoryRepositoryProvider).delete(widget.session, null),
    );
  }

  @override
  Widget build(BuildContext context) {
    ref.listen(tasteMemoryProvider(widget.session), (previous, next) {
      if (next is AsyncData<TasteMemory>) _refreshingAfterDisabled = false;
      if (next.hasError &&
          next.error == InstanceFailure.tasteMemoryDisabled &&
          !_refreshingAfterDisabled) {
        _refreshingAfterDisabled = true;
        WidgetsBinding.instance.addPostFrameCallback((_) {
          if (mounted) ref.invalidate(tasteMemoryProvider(widget.session));
        });
      }
    });
    final memory = ref.watch(tasteMemoryProvider(widget.session));
    final colors = Theme.of(context).colorScheme;
    final text = Theme.of(context).textTheme;
    return Scaffold(
      appBar: AppBar(
        title: const Text('Taste memory'),
        leading: IconButton(
          tooltip: 'Back to profile',
          onPressed: () =>
              context.canPop() ? context.pop() : context.go('/profile'),
          icon: const Icon(Icons.arrow_back_rounded),
        ),
      ),
      body: SafeArea(
        top: false,
        child: Align(
          alignment: Alignment.topCenter,
          child: ConstrainedBox(
            constraints: const BoxConstraints(maxWidth: 640),
            child: memory.when(
              skipLoadingOnRefresh: false,
              skipLoadingOnReload: false,
              loading: () => Center(
                child: Column(
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    ExcludeSemantics(
                      child: CircularProgressIndicator(),
                    ),
                    const SizedBox(height: 12),
                    const Text('Loading taste memory…'),
                  ],
                ),
              ),
              error: (error, _) => _StateMessage(
                icon: Icons.cloud_off_outlined,
                title: 'Could not load taste memory',
                detail:
                    _error ??
                    instanceFailureMessage(
                      error is InstanceFailure
                          ? error
                          : InstanceFailure.unexpectedResponse,
                    ),
                action: FilledButton.tonalIcon(
                  onPressed: () {
                    _refreshingAfterDisabled = false;
                    ref.invalidate(tasteMemoryProvider(widget.session));
                  },
                  icon: const Icon(Icons.refresh_rounded),
                  label: const Text('Try again'),
                ),
              ),
              data: (value) => ListView(
                padding: const EdgeInsets.fromLTRB(20, 12, 20, 28),
                children: [
                  Card(
                    child: SwitchListTile.adaptive(
                      value: value.enabled,
                      onChanged: _busy
                          ? null
                          : (enabled) => _mutate(
                              () => ref
                                  .read(tasteMemoryRepositoryProvider)
                                  .setEnabled(widget.session, enabled),
                            ),
                      title: const Text('Save explicit taste preferences'),
                      subtitle: const Text(
                        'When on, you can save and inspect explicit preferences here. Turning it off keeps them saved but blocks access.',
                      ),
                    ),
                  ),
                  const SizedBox(height: 18),
                  Text('Your data', style: text.titleMedium),
                  const SizedBox(height: 8),
                  _ScopeCard(
                    icon: Icons.sync_rounded,
                    title: 'SIMKL history',
                    detail: 'SIMKL sync provides watched titles and tracking status. Chat asks separately before using your library.',
                  ),
                  _ScopeCard(
                    icon: Icons.bookmark_outline_rounded,
                    title: 'Saved preferences',
                    detail: 'Preferences here are explicit account-level choices you can edit or delete.',
                  ),
                  _ScopeCard(
                    icon: Icons.hourglass_bottom_rounded,
                    title: 'This session',
                    detail: 'Requests such as “not tonight” apply only to the current conversation and are not saved here.',
                  ),
                  if (_error != null) ...[
                    const SizedBox(height: 12),
                    Text(
                      _error!,
                      style: text.bodyMedium?.copyWith(color: colors.error),
                    ),
                  ],
                  const SizedBox(height: 20),
                  if (!value.enabled) ...[
                    _StateMessage(
                      icon: Icons.pause_circle_outline_rounded,
                      title: 'Taste memory is off',
                      detail: 'Saved preferences are not loaded while taste memory is off. Turn it on to inspect or edit them.',
                    ),
                    const SizedBox(height: 12),
                    OutlinedButton.icon(
                      onPressed: _busy ? null : _deleteAll,
                      icon: const Icon(Icons.delete_sweep_outlined),
                      label: const Text('Delete all saved preferences'),
                    ),
                  ] else ...[
                    if (value.preferencesError != null) ...[
                      _StateMessage(
                        icon: Icons.cloud_off_outlined,
                        title: 'Could not load saved preferences',
                        detail: value.preferencesError!,
                        action: FilledButton.tonalIcon(
                          onPressed: _busy
                              ? null
                              : () {
                                  _refreshingAfterDisabled = false;
                                  ref.invalidate(
                                    tasteMemoryProvider(widget.session),
                                  );
                                },
                          icon: const Icon(Icons.refresh_rounded),
                          label: const Text('Try again'),
                        ),
                      ),
                      OutlinedButton.icon(
                        onPressed: _busy ? null : _deleteAll,
                        icon: const Icon(Icons.delete_sweep_outlined),
                        label: const Text('Delete all saved preferences'),
                      ),
                      const SizedBox(height: 12),
                    ],
                    Row(
                      children: [
                        Expanded(
                          child: Text(
                            value.preferences.isEmpty
                                ? 'Saved preferences'
                                : 'Your saved preferences',
                            style: text.titleMedium,
                          ),
                        ),
                        if (value.preferences.isNotEmpty &&
                            value.preferencesError == null)
                          TextButton.icon(
                            onPressed: _busy ? null : _deleteAll,
                            icon: const Icon(Icons.delete_sweep_outlined),
                            label: const Text('Delete all'),
                          ),
                      ],
                    ),
                    if (value.preferences.isEmpty &&
                        value.preferencesError == null)
                      _StateMessage(
                        icon: Icons.tune_rounded,
                        title: 'No saved preferences',
                        detail: 'Add a preference you have explicitly chosen, such as a genre you enjoy or want to avoid.',
                      )
                    else if (value.preferencesError == null)
                      for (final preference in value.preferences)
                        _PreferenceTile(
                          preference: preference,
                          busy: _busy,
                          onEdit: () => _edit(preference),
                          onDelete: () => _delete(preference),
                        ),
                    const SizedBox(height: 12),
                    FilledButton.icon(
                      onPressed: _busy ? null : () => _edit(),
                      icon: const Icon(Icons.add_rounded),
                      label: const Text('Add preference'),
                    ),
                  ],
                  if (_busy) ...[
                    const SizedBox(height: 16),
                    const LinearProgressIndicator(),
                  ],
                ],
              ),
            ),
          ),
        ),
      ),
    );
  }
}

class _PreferenceTile extends StatelessWidget {
  const _PreferenceTile({
    required this.preference,
    required this.busy,
    required this.onEdit,
    required this.onDelete,
  });

  final TastePreference preference;
  final bool busy;
  final VoidCallback onEdit;
  final VoidCallback onDelete;

  @override
  Widget build(BuildContext context) => Card(
    child: Padding(
      padding: const EdgeInsets.fromLTRB(16, 14, 8, 14),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(
            '${_label(preference.polarity, hard: preference.hard)} ${preference.value}',
            style: Theme.of(context).textTheme.titleMedium,
          ),
          const SizedBox(height: 4),
          Text('${preference.scope} · ${preference.key}'),
          const SizedBox(height: 4),
          Text(
            preference.source == 'user_correction'
                ? 'You corrected this preference'
                : 'You explicitly saved this preference',
            style: Theme.of(context).textTheme.bodySmall,
          ),
          const SizedBox(height: 8),
          Wrap(
            spacing: 8,
            children: [
              TextButton.icon(
                onPressed: busy ? null : onEdit,
                icon: const Icon(Icons.edit_outlined),
                label: Text('Edit ${preference.value}'),
              ),
              TextButton.icon(
                onPressed: busy ? null : onDelete,
                icon: const Icon(Icons.delete_outline_rounded),
                label: Text('Delete ${preference.value}'),
              ),
            ],
          ),
        ],
      ),
    ),
  );
}

class _ScopeCard extends StatelessWidget {
  const _ScopeCard({
    required this.icon,
    required this.title,
    required this.detail,
  });

  final IconData icon;
  final String title;
  final String detail;

  @override
  Widget build(BuildContext context) => Card(
    child: ListTile(
      leading: Icon(icon, semanticLabel: title),
      title: Text(title),
      subtitle: Text(detail),
      isThreeLine: true,
    ),
  );
}

class _StateMessage extends StatelessWidget {
  const _StateMessage({
    required this.icon,
    required this.title,
    required this.detail,
    this.action,
  });

  final IconData icon;
  final String title;
  final String detail;
  final Widget? action;

  @override
  Widget build(BuildContext context) => Padding(
    padding: const EdgeInsets.symmetric(vertical: 24, horizontal: 8),
    child: Column(
      children: [
        Icon(icon, size: 36, color: Theme.of(context).colorScheme.secondary),
        const SizedBox(height: 12),
        Text(
          title,
          textAlign: TextAlign.center,
          style: Theme.of(context).textTheme.titleMedium,
        ),
        const SizedBox(height: 8),
        Text(detail, textAlign: TextAlign.center),
        if (action != null) ...[const SizedBox(height: 12), action!],
      ],
    ),
  );
}

class _PreferenceDialog extends StatefulWidget {
  const _PreferenceDialog({this.preference});

  final TastePreference? preference;

  @override
  State<_PreferenceDialog> createState() => _PreferenceDialogState();
}

class _PreferenceDialogState extends State<_PreferenceDialog> {
  late final _value = TextEditingController(text: widget.preference?.value);
  late String _scope = widget.preference?.scope ?? 'all';
  late String _key = widget.preference?.key ?? 'genre';
  late String _polarity = widget.preference?.polarity ?? 'like';
  late bool _hard = widget.preference?.hard ?? false;

  bool get _canHardAvoid => _key == 'genre' && _polarity == 'avoid';

  @override
  void dispose() {
    _value.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) => AlertDialog(
    title: Text(
      widget.preference == null ? 'Add a preference' : 'Edit preference',
    ),
    content: SingleChildScrollView(
      child: Column(
        mainAxisSize: MainAxisSize.min,
        children: [
          DropdownButtonFormField<String>(
            initialValue: _scope,
            decoration: const InputDecoration(labelText: 'Scope'),
            items: const [
              DropdownMenuItem(value: 'all', child: Text('All types')),
              DropdownMenuItem(value: 'movie', child: Text('Movies')),
              DropdownMenuItem(value: 'show', child: Text('Shows')),
              DropdownMenuItem(value: 'anime', child: Text('Anime')),
            ],
            onChanged: (value) => setState(() {
              _scope = value ?? 'all';
              if (!_canHardAvoid) _hard = false;
            }),
          ),
          DropdownButtonFormField<String>(
            initialValue: _key,
            decoration: const InputDecoration(labelText: 'Preference'),
            items: const [
              DropdownMenuItem(value: 'genre', child: Text('Genre')),
              DropdownMenuItem(value: 'tone', child: Text('Tone')),
              DropdownMenuItem(value: 'pacing', child: Text('Pacing')),
              DropdownMenuItem(value: 'runtime', child: Text('Runtime')),
              DropdownMenuItem(value: 'language', child: Text('Language')),
              DropdownMenuItem(value: 'format', child: Text('Format')),
            ],
            onChanged: (value) => setState(() {
              _key = value ?? 'genre';
              if (!_canHardAvoid) _hard = false;
            }),
          ),
          TextField(
            controller: _value,
            maxLength: 80,
            decoration: const InputDecoration(labelText: 'Value'),
          ),
          DropdownButtonFormField<String>(
            initialValue: _polarity,
            decoration: const InputDecoration(labelText: 'Preference type'),
            items: const [
              DropdownMenuItem(value: 'like', child: Text('Like')),
              DropdownMenuItem(value: 'avoid', child: Text('Avoid')),
            ],
            onChanged: (value) => setState(() {
              _polarity = value ?? 'like';
              if (!_canHardAvoid) _hard = false;
            }),
          ),
          if (_canHardAvoid) ...[
            const SizedBox(height: 8),
            CheckboxListTile(
              contentPadding: EdgeInsets.zero,
              value: _hard,
              title: const Text('Never recommend this genre'),
              subtitle: const Text(
                'When personalized ranking is available, Milo filters titles with a known matching genre.',
              ),
              controlAffinity: ListTileControlAffinity.leading,
              onChanged: (value) => setState(() => _hard = value ?? false),
            ),
          ],
        ],
      ),
    ),
    actions: [
      TextButton(
        onPressed: () => Navigator.pop(context),
        child: const Text('Cancel'),
      ),
      FilledButton(
        onPressed: () {
          final value = _value.text.trim();
          if (value.isEmpty) return;
          Navigator.pop(context, (
            scope: _scope,
            key: _key,
            value: value,
            polarity: _polarity,
            hard: _canHardAvoid && _hard,
          ));
        },
        child: const Text('Save preference'),
      ),
    ],
  );
}

String _label(String polarity, {bool hard = false}) => hard
    ? 'Never recommend'
    : polarity == 'avoid'
    ? 'Avoid'
    : 'Like';
