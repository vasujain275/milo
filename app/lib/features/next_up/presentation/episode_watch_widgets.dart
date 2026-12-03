import 'dart:async';

import 'package:material_ui/material_ui.dart';

import '../../../app/theme/colors.dart';
import '../../catalog/presentation/cinematic_artwork.dart';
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
    final aired = airDate == null
        ? null
        : 'Aired ${MaterialLocalizations.of(context).formatMediumDate(airDate)}';
    final theme = Theme.of(context);
    final reduceMotion = MediaQuery.disableAnimationsOf(context);
    const motion = Duration(milliseconds: 240);
    final currentAction = Center(
      key: ValueKey(actions.runtimeType),
      child: actions,
    );
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        ExcludeSemantics(
          child: CinematicArtwork(
            height: 210,
            compact: true,
            posterUrl: series.poster,
            icon: Icons.play_circle_outline_rounded,
          ),
        ),
        const SizedBox(height: 18),
        Semantics(
          container: true,
          excludeSemantics: true,
          label: [series.title, ?episode.title, coordinates, ?aired].join('. '),
          child: Column(
            children: [
              Text(
                series.title,
                textAlign: TextAlign.center,
                style: theme.textTheme.labelLarge?.copyWith(
                  color: theme.colorScheme.onSurfaceVariant,
                ),
              ),
              if (episode.title case final title?) ...[
                const SizedBox(height: 4),
                Text(
                  title,
                  textAlign: TextAlign.center,
                  style: theme.textTheme.headlineSmall?.copyWith(
                    fontWeight: FontWeight.w700,
                    height: 1.1,
                  ),
                ),
              ],
              const SizedBox(height: 7),
              Text(
                coordinates,
                textAlign: TextAlign.center,
                style: theme.textTheme.labelLarge?.copyWith(
                  color: theme.colorScheme.primary,
                ),
              ),
              if (aired != null) ...[
                const SizedBox(height: 4),
                Text(
                  aired,
                  textAlign: TextAlign.center,
                  style: theme.textTheme.bodySmall?.copyWith(
                    color: theme.colorScheme.onSurfaceVariant,
                  ),
                ),
              ],
            ],
          ),
        ),
        const SizedBox(height: 18),
        if (reduceMotion)
          currentAction
        else
          AnimatedSize(
            duration: motion,
            curve: Curves.easeOutCubic,
            alignment: Alignment.topCenter,
            child: AnimatedSwitcher(
              duration: motion,
              switchInCurve: Curves.easeOutCubic,
              layoutBuilder: (current, _) => current ?? const SizedBox.shrink(),
              transitionBuilder: (child, animation) => FadeTransition(
                opacity: animation,
                alwaysIncludeSemantics: true,
                child: child,
              ),
              child: currentAction,
            ),
          ),
      ],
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
    final verified = outcome.state == WatchState.alreadyWatched;
    final pending = outcome.state == WatchState.accepted;
    final label = switch (outcome.state) {
      WatchState.accepted => 'Update sent',
      WatchState.alreadyWatched => 'Episode marked watched',
      WatchState.rejected => 'Could not mark watched',
      WatchState.temporarilyUnavailable =>
        'Mark watched is temporarily unavailable.',
      WatchState.uncertain =>
        'Could not verify whether this episode was marked watched.',
      WatchState.operationNotFound => 'Confirm this episode again',
    };
    return Column(
      crossAxisAlignment: CrossAxisAlignment.center,
      children: [
        Semantics(
          liveRegion: true,
          child: DecoratedBox(
            decoration: BoxDecoration(
              color: verified
                  ? MiloColors.success.withValues(alpha: .09)
                  : MiloColors.surfaceContainerHigh,
              border: Border.all(
                color: verified
                    ? MiloColors.success.withValues(alpha: .28)
                    : MiloColors.outlineVariant,
              ),
              borderRadius: BorderRadius.circular(18),
            ),
            child: Padding(
              padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 10),
              child: Row(
                mainAxisSize: MainAxisSize.min,
                children: [
                  Icon(
                    verified
                        ? Icons.check_circle_rounded
                        : pending
                        ? Icons.schedule_rounded
                        : Icons.info_outline_rounded,
                    color: verified ? MiloColors.success : MiloColors.primary,
                    size: 20,
                  ),
                  const SizedBox(width: 8),
                  Flexible(child: Text(label, textAlign: TextAlign.center)),
                ],
              ),
            ),
          ),
        ),
        const SizedBox(height: 4),
        if (blocked)
          Text(
            'Try again after ${watchDate(context, retryAt)}.',
            textAlign: TextAlign.center,
          ),
        Wrap(
          alignment: WrapAlignment.center,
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
  Widget build(BuildContext context) => Container(
    constraints: const BoxConstraints(maxWidth: 340),
    padding: const EdgeInsets.fromLTRB(16, 12, 16, 8),
    decoration: BoxDecoration(
      color: MiloColors.surfaceContainerHigh,
      border: Border.all(color: MiloColors.outlineVariant),
      borderRadius: BorderRadius.circular(20),
    ),
    child: Column(
      crossAxisAlignment: CrossAxisAlignment.center,
      children: [
        Semantics(
          liveRegion: true,
          child: const Text(
            'Mark this episode watched?',
            textAlign: TextAlign.center,
          ),
        ),
        const SizedBox(height: 4),
        Wrap(
          alignment: WrapAlignment.center,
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
    ),
  );
}

String watchDate(BuildContext context, DateTime date) {
  final local = date.toLocal();
  final strings = MaterialLocalizations.of(context);
  return '${strings.formatMediumDate(local)} ${strings.formatTimeOfDay(TimeOfDay.fromDateTime(local))}';
}
