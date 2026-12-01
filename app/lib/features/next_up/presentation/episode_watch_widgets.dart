import 'dart:async';

import 'package:material_ui/material_ui.dart';

import '../data/episode_watched.dart';
import '../data/next_up_repository.dart';

String episodeCoordinateLabel(NextUpTarget target) =>
    switch (target.numbering) {
      EpisodeNumbering.season =>
        'Season ${target.season}, Episode ${target.number}',
      EpisodeNumbering.absolute =>
        'Episode ${target.number} (absolute numbering)',
    };

class EpisodeCard extends StatelessWidget {
  const EpisodeCard({
    super.key,
    required this.series,
    required this.episode,
    required this.actions,
  });

  final NextUpSeries series;
  final NextUpEpisode episode;
  final Widget actions;

  @override
  Widget build(BuildContext context) {
    final coordinates = episodeCoordinateLabel(episode.target);
    final airDate = episode.airDate;
    final date = airDate == null
        ? null
        : 'Aired ${MaterialLocalizations.of(context).formatMediumDate(airDate)}';
    final theme = Theme.of(context);
    return Card(
      child: Padding(
        padding: const EdgeInsets.all(20),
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
                  const Icon(Icons.play_circle_outline_rounded),
                  const SizedBox(height: 12),
                  Text(series.title, style: theme.textTheme.titleMedium),
                  const SizedBox(height: 4),
                  if (episode.title case final title?)
                    Text(title, style: theme.textTheme.headlineSmall),
                  Text(
                    coordinates,
                    style: episode.title == null
                        ? theme.textTheme.headlineSmall
                        : theme.textTheme.titleSmall?.copyWith(
                            color: theme.colorScheme.primary,
                          ),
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

class WatchResult extends StatefulWidget {
  const WatchResult({
    super.key,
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
  State<WatchResult> createState() => _WatchResultState();
}

class _WatchResultState extends State<WatchResult> {
  Timer? _timer;

  @override
  void initState() {
    super.initState();
    _scheduleRetry();
  }

  @override
  void didUpdateWidget(covariant WatchResult oldWidget) {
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
        if (blocked) Text('Try again after ${watchDate(context, retryAt)}.'),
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

class WatchConfirmation extends StatelessWidget {
  const WatchConfirmation({
    super.key,
    required this.onConfirm,
    required this.onCancel,
  });

  final VoidCallback? onConfirm;
  final VoidCallback onCancel;

  @override
  Widget build(BuildContext context) => Column(
    crossAxisAlignment: CrossAxisAlignment.start,
    children: [
      const Text('Mark this episode watched on SIMKL?'),
      Wrap(
        spacing: 8,
        children: [
          FilledButton(
            onPressed: onConfirm,
            child: const Text('Confirm watched'),
          ),
          TextButton(onPressed: onCancel, child: const Text('Cancel')),
        ],
      ),
    ],
  );
}

String watchDate(BuildContext context, DateTime date) {
  final local = date.toLocal();
  final strings = MaterialLocalizations.of(context);
  return '${strings.formatMediumDate(local)} ${strings.formatTimeOfDay(TimeOfDay.fromDateTime(local))}';
}
