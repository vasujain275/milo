import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../../instance/controller/instance_controller.dart';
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
    final provider = session == null || phase != InstancePhase.signedIn
        ? null
        : nextUpProvider((session: session, selection: selection));
    final result = provider == null ? null : ref.watch(provider);
    final snapshot = result?.valueOrNull;
    final loading = result?.isLoading ?? true;
    final failed = result?.hasError == true;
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
                      onPressed: loading || provider == null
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
                  if (snapshot.episode case final episode?)
                    _EpisodeCard(series: snapshot.series!, episode: episode)
                  else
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
                  if (stale || lastSync == null)
                    Align(
                      alignment: AlignmentDirectional.centerStart,
                      child: TextButton(
                        onPressed: () => context.go('/library'),
                        child: const Text('Back to Library'),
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

  static String _syncDate(BuildContext context, DateTime date) {
    final local = date.toLocal();
    final strings = MaterialLocalizations.of(context);
    return '${strings.formatMediumDate(local)} ${strings.formatTimeOfDay(TimeOfDay.fromDateTime(local))}';
  }
}

class _EpisodeCard extends StatelessWidget {
  const _EpisodeCard({required this.series, required this.episode});

  final NextUpSeries series;
  final NextUpEpisode episode;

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
      child: Semantics(
        container: true,
        excludeSemantics: true,
        label: [series.title, ?episode.title, coordinates, ?date].join('. '),
        child: Padding(
          padding: const EdgeInsets.all(16),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(series.title, style: theme.textTheme.titleMedium),
              if (episode.title case final title?)
                Text(title, style: theme.textTheme.headlineSmall),
              if (episode.title == null)
                Text(coordinates, style: theme.textTheme.headlineSmall)
              else
                Text(coordinates),
              if (date != null) Text(date),
            ],
          ),
        ),
      ),
    );
  }
}
