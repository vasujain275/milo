import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../../commands/data/command_repository.dart';
import '../../instance/controller/instance_controller.dart';
import '../data/episode_watched.dart';
import '../data/next_up_repository.dart';
import 'episode_watch_widgets.dart';

class NextUpScreen extends ConsumerWidget {
  const NextUpScreen({super.key, this.selection});

  final NextUpSelection? selection;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final (session, phase) = ref.watch(
      instanceControllerProvider.select(
        (state) => (state.verifiedSession, state.phase),
      ),
    );
    if (session == null || phase != InstancePhase.signedIn) {
      return Scaffold(appBar: AppBar(title: const Text('Next Up')));
    }
    return _NextUpPage(
      key: ValueKey((session, selection)),
      session: session,
      selection: selection,
    );
  }
}

class _NextUpPage extends ConsumerStatefulWidget {
  const _NextUpPage({
    super.key,
    required this.session,
    required this.selection,
  });

  final Object session;
  final NextUpSelection? selection;

  @override
  ConsumerState<_NextUpPage> createState() => _NextUpPageState();
}

class _NextUpPageState extends ConsumerState<_NextUpPage> {
  DisplayedEpisode? _confirmedEpisode;
  bool _confirming = false;

  @override
  Widget build(BuildContext context) {
    final selection = widget.selection;
    final provider = nextUpProvider((
      session: widget.session,
      selection: selection,
    ));
    final result = ref.watch(provider);
    final snapshot = result.valueOrNull;
    final loading = result.isLoading;
    final failed = result.hasError;
    final snapshotEpisode = snapshot?.episode;
    final visibleEpisode =
        _confirmedEpisode ??
        (snapshotEpisode == null
            ? null
            : (series: snapshot!.series!, episode: snapshotEpisode));
    final lastSync = snapshot?.lastSuccessAt;
    final lastAttempt = snapshot?.lastAttemptAt;
    final retryAt = snapshot?.retryAt;
    final stale =
        failed ||
        (lastAttempt != null &&
            (lastSync == null || lastAttempt.isAfter(lastSync))) ||
        (retryAt != null && retryAt.isAfter(DateTime.now()));

    return Scaffold(
      appBar: AppBar(
        title: const Text('Next Up'),
        actions: [
          IconButton(
            tooltip: 'Commands',
            icon: const Icon(Icons.keyboard_outlined),
            onPressed: () {
              final CommandContext source = (
                session: widget.session,
                selection: selection,
                episode:
                    !loading &&
                        !failed &&
                        visibleEpisode?.episode.target == snapshotEpisode?.target
                    ? visibleEpisode
                    : null,
              );
              context.push('/library/commands', extra: source);
            },
          ),
        ],
      ),
      body: SafeArea(
        child: Align(
          alignment: Alignment.topCenter,
          child: ConstrainedBox(
            constraints: const BoxConstraints(maxWidth: 720),
            child: ListView(
              padding: const EdgeInsets.fromLTRB(16, 12, 16, 24),
              children: [
                if (loading)
                  const LinearProgressIndicator(
                    semanticsLabel: 'Loading Next Up',
                  ),
                if (failed) ...[
                  Semantics(
                    liveRegion: true,
                    child: const Text('Could not load Next Up.'),
                  ),
                  Align(
                    alignment: AlignmentDirectional.centerStart,
                    child: FilledButton.tonal(
                      onPressed: loading
                          ? null
                          : () => ref.invalidate(provider),
                      child: const Text('Try again'),
                    ),
                  ),
                ],
                if (snapshot != null) ...[
                  if (stale && lastSync != null)
                    Semantics(
                      liveRegion: true,
                      child: const Text(
                        'Showing Next Up from the last successful sync.',
                      ),
                    ),
                  if (lastSync != null)
                    Text('Library last synced ${watchDate(context, lastSync)}'),
                  if (retryAt != null && retryAt.isAfter(DateTime.now()))
                    Text(
                      'Try refreshing after ${watchDate(context, retryAt)}.',
                    ),
                  const SizedBox(height: 12),
                  if (visibleEpisode == null)
                    Text(switch (snapshot.state) {
                      NextUpState.seriesMissing =>
                        'This series is missing from your synced library.',
                      NextUpState.unsupported when selection == null =>
                        'SIMKL could not verify an eligible next episode.',
                      NextUpState.unsupported => 'SIMKL could not verify the next episode for this series.',
                      NextUpState.noEligibleEpisode when lastSync == null =>
                        'Refresh your library to check for the next episode.',
                      NextUpState.noEligibleEpisode when selection != null =>
                        'No eligible next episode for this series.',
                      _ => 'No eligible next episode in your library.',
                    }),
                ],
                if (visibleEpisode != null)
                  EpisodeCard(
                    series: visibleEpisode.series,
                    episode: visibleEpisode.episode,
                    actions: _actions(
                      visibleEpisode,
                      canStart: !loading && !failed,
                    ),
                  ),
                if (snapshot != null && (stale || lastSync == null))
                  Align(
                    alignment: AlignmentDirectional.centerStart,
                    child: TextButton(
                      onPressed: () => context.go('/library'),
                      child: const Text('Back to Library'),
                    ),
                  ),
              ],
            ),
          ),
        ),
      ),
    );
  }

  Widget _actions(DisplayedEpisode visible, {required bool canStart}) {
    final target = visible.episode.target;
    final attempts = ref.watch(episodeWatchedProvider);
    final result = attempts[target];
    void perform(WatchAction action) {
      setState(() {
        _confirmedEpisode = visible;
        _confirming = false;
      });
      unawaited(
        ref
            .read(episodeWatchedProvider.notifier)
            .perform(widget.session, target, action),
      );
    }

    if (_confirming) {
      return WatchConfirmation(
        onConfirm: () => perform(WatchAction.submit),
        onCancel: _dismissEpisode,
      );
    }
    if (attempts.containsKey(target) && result == null) {
      return const LinearProgressIndicator(
        semanticsLabel: 'Checking watched status',
      );
    }
    if (result != null) {
      return WatchResult(
        outcome: result,
        onVerify: () => perform(WatchAction.verify),
        onRetry: () => perform(WatchAction.retry),
        onDone: _confirmedEpisode == null ? null : _dismissEpisode,
        onConfirm: canStart ? () => _confirm(visible) : null,
      );
    }
    return FilledButton.tonal(
      onPressed: canStart ? () => _confirm(visible) : null,
      child: const Text('Mark watched'),
    );
  }

  void _confirm(DisplayedEpisode episode) => setState(() {
    _confirmedEpisode = episode;
    _confirming = true;
  });

  void _dismissEpisode() => setState(() {
    _confirmedEpisode = null;
    _confirming = false;
  });
}
