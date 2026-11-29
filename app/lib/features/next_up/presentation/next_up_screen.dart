import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../../instance/controller/instance_controller.dart';
import '../data/episode_watched.dart';
import '../data/next_up_repository.dart';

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

typedef _VisibleEpisode = ({NextUpSeries series, NextUpEpisode episode});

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
  _VisibleEpisode? _confirmedEpisode;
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
      appBar: AppBar(title: const Text('Next Up')),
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
                    Text('Library last synced ${_syncDate(context, lastSync)}'),
                  if (retryAt != null && retryAt.isAfter(DateTime.now()))
                    Text(
                      'Try refreshing after ${_syncDate(context, retryAt)}.',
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
                  _EpisodeCard(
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

  Widget _actions(_VisibleEpisode visible, {required bool canStart}) {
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
      return Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          const Text('Mark this episode watched on SIMKL?'),
          Wrap(
            spacing: 8,
            children: [
              FilledButton(
                onPressed: () => perform(WatchAction.submit),
                child: const Text('Confirm watched'),
              ),
              TextButton(
                onPressed: _dismissEpisode,
                child: const Text('Cancel'),
              ),
            ],
          ),
        ],
      );
    }
    if (attempts.containsKey(target) && result == null) {
      return const LinearProgressIndicator(
        semanticsLabel: 'Checking watched status',
      );
    }
    if (result != null) {
      return _WatchResult(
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

  void _confirm(_VisibleEpisode episode) => setState(() {
    _confirmedEpisode = episode;
    _confirming = true;
  });

  void _dismissEpisode() => setState(() {
    _confirmedEpisode = null;
    _confirming = false;
  });

  static String _syncDate(BuildContext context, DateTime date) {
    final local = date.toLocal();
    final strings = MaterialLocalizations.of(context);
    return '${strings.formatMediumDate(local)} ${strings.formatTimeOfDay(TimeOfDay.fromDateTime(local))}';
  }
}

class _EpisodeCard extends StatelessWidget {
  const _EpisodeCard({
    required this.series,
    required this.episode,
    required this.actions,
  });

  final NextUpSeries series;
  final NextUpEpisode episode;
  final Widget actions;

  @override
  Widget build(BuildContext context) {
    final target = episode.target;
    final coordinates = switch (target.numbering) {
      EpisodeNumbering.season =>
        'Season ${target.season}, Episode ${target.number}',
      EpisodeNumbering.absolute =>
        'Episode ${target.number} (absolute numbering)',
    };
    final airDate = episode.airDate;
    final date = airDate == null
        ? null
        : 'Aired ${MaterialLocalizations.of(context).formatMediumDate(airDate)}';
    final theme = Theme.of(context);
    return Card(
      child: Padding(
        padding: const EdgeInsets.all(16),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Semantics(
              container: true,
              excludeSemantics: true,
              label: [
                series.title,
                ?episode.title,
                coordinates,
                ?date,
              ].join('. '),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(series.title, style: theme.textTheme.titleMedium),
                  if (episode.title case final title?)
                    Text(title, style: theme.textTheme.headlineSmall),
                  Text(
                    coordinates,
                    style: episode.title == null
                        ? theme.textTheme.headlineSmall
                        : null,
                  ),
                  if (date != null) Text(date),
                ],
              ),
            ),
            const SizedBox(height: 12),
            actions,
          ],
        ),
      ),
    );
  }
}

class _WatchResult extends StatefulWidget {
  const _WatchResult({
    required this.outcome,
    required this.onVerify,
    required this.onRetry,
    required this.onDone,
    required this.onConfirm,
  });

  final WatchOutcome outcome;
  final VoidCallback onVerify;
  final VoidCallback onRetry;
  final VoidCallback? onDone;
  final VoidCallback? onConfirm;

  @override
  State<_WatchResult> createState() => _WatchResultState();
}

class _WatchResultState extends State<_WatchResult> {
  Timer? _timer;

  @override
  void initState() {
    super.initState();
    _scheduleRetry();
  }

  @override
  void didUpdateWidget(covariant _WatchResult oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (oldWidget.outcome.retryAt != widget.outcome.retryAt) _scheduleRetry();
  }

  void _scheduleRetry() {
    _timer?.cancel();
    final remaining = widget.outcome.retryAt?.difference(DateTime.now());
    if (remaining != null && remaining > Duration.zero) {
      _timer = Timer(remaining, () => setState(() {}));
    }
  }

  @override
  void dispose() {
    _timer?.cancel();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final outcome = widget.outcome;
    final retryAt = outcome.retryAt;
    final blocked = retryAt != null && retryAt.isAfter(DateTime.now());
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Semantics(
          liveRegion: true,
          child: Text(switch (outcome.state) {
            WatchState.accepted => 'SIMKL accepted the watched update.',
            WatchState.alreadyWatched => 'This episode is watched on SIMKL.',
            WatchState.rejected => 'This episode could not be marked watched.',
            WatchState.temporarilyUnavailable =>
              'Mark watched is temporarily unavailable.',
            WatchState.uncertain =>
              'Could not verify whether this episode was marked watched.',
            WatchState.operationNotFound => 'Milo found no saved attempt for this episode. You can confirm again.',
          }),
        ),
        if (blocked)
          Text(
            'Try again after ${_NextUpPageState._syncDate(context, retryAt)}.',
          ),
        Wrap(
          spacing: 8,
          children: [
            if (outcome.canVerify)
              FilledButton.tonal(
                onPressed: blocked ? null : widget.onVerify,
                child: const Text('Check result'),
              ),
            if (outcome.canRetry)
              FilledButton.tonal(
                onPressed: blocked ? null : widget.onRetry,
                child: const Text('Retry mark watched'),
              ),
            if (outcome.state == WatchState.operationNotFound &&
                widget.onConfirm != null)
              FilledButton.tonal(
                onPressed: widget.onConfirm,
                child: const Text('Mark watched'),
              ),
            if (widget.onDone != null)
              TextButton(onPressed: widget.onDone, child: const Text('Done')),
          ],
        ),
      ],
    );
  }
}
