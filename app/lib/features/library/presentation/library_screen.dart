import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../../../app/shell/milo_bottom_nav.dart';
import '../../../app/shell/milo_top_bar.dart';
import '../../../app/theme/colors.dart';
import '../../instance/controller/instance_controller.dart';
import '../../next_up/data/next_up_repository.dart';
import '../controller/library_controller.dart';
import '../data/library_repository.dart';

class LibraryScreen extends ConsumerStatefulWidget {
  const LibraryScreen({super.key});

  @override
  ConsumerState<LibraryScreen> createState() => _LibraryScreenState();
}

class _LibraryScreenState extends ConsumerState<LibraryScreen> {
  bool _watchlistOnly = false;

  @override
  Widget build(BuildContext context) {
    final (session, phase) = ref.watch(
      instanceControllerProvider.select(
        (state) => (state.verifiedSession, state.phase),
      ),
    );
    ref.listen(
      instanceControllerProvider.select((state) => state.verifiedSession),
      (_, _) => setState(() => _watchlistOnly = false),
    );
    final provider = session == null ? null : libraryProvider(session);
    final state = provider == null ? null : ref.watch(provider);
    final controller = provider == null ? null : ref.read(provider.notifier);
    return Scaffold(
      extendBody: true,
      bottomNavigationBar: phase == InstancePhase.signedIn && session != null
          ? const MiloBottomNav(currentIndex: 2)
          : null,
      appBar: MiloTopBar(
        connected: phase == InstancePhase.signedIn,
        actions: [
          if (phase == InstancePhase.signedIn && session != null)
            IconButton(
              tooltip: 'Search SIMKL',
              icon: const Icon(Icons.search),
              onPressed: () => context.push('/library/search'),
            ),
          if (phase == InstancePhase.signedIn && session != null)
            IconButton(
              tooltip: 'Commands',
              icon: const Icon(Icons.keyboard_outlined),
              onPressed: () => context.push('/library/commands'),
            ),
        ],
      ),
      body: SafeArea(
        child:
            state == null ||
                phase != InstancePhase.signedIn ||
                controller == null
            ? const Center(
                child: CircularProgressIndicator(
                  semanticsLabel: 'Loading library',
                ),
              )
            : _library(context, state, controller),
      ),
    );
  }

  Widget _library(
    BuildContext context,
    LibraryState state,
    LibraryController controller,
  ) {
    final snapshot = state.snapshot;
    final allItems = snapshot?.items ?? const <LibraryItem>[];
    final items = _watchlistOnly
        ? allItems.where((item) => item.status == 'plantowatch').toList()
        : allItems;
    final lastSuccess = snapshot?.lastSuccessAt;
    final lastAttempt = snapshot?.lastAttemptAt;
    final stale =
        lastAttempt != null &&
        (lastSuccess == null || lastAttempt.isAfter(lastSuccess));
    return Align(
      alignment: Alignment.topCenter,
      child: ConstrainedBox(
        constraints: const BoxConstraints(maxWidth: 720),
        child: ListView.builder(
          padding: const EdgeInsets.fromLTRB(20, 16, 20, 24),
          itemCount: items.length + 1,
          itemBuilder: (context, index) {
            if (index > 0) {
              return _itemCard(context, items[index - 1]);
            }
            return Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Center(
                  child: Text(
                    'Library',
                    style: Theme.of(context).textTheme.headlineMedium,
                  ),
                ),
                const SizedBox(height: 16),
                if (state.loading)
                  LinearProgressIndicator(
                    semanticsLabel: snapshot == null
                        ? 'Loading library'
                        : 'Refreshing library',
                  ),
                if (snapshot != null)
                  Text(
                    lastSuccess == null
                        ? 'No successful sync yet'
                        : 'Last synced ${_date(context, lastSuccess)}',
                  ),
                if (lastAttempt != null)
                  Text('Last attempted ${_date(context, lastAttempt)}'),
                if (state.rateLimited)
                  Semantics(
                    liveRegion: true,
                    child: Text(
                      state.retryBlocked && snapshot?.retryAt != null
                          ? 'SIMKL limited refreshes. Try again after ${_date(context, snapshot!.retryAt!)}.'
                          : 'SIMKL limited the last refresh. You can try again.',
                    ),
                  ),
                if (state.failure != null)
                  Semantics(
                    liveRegion: true,
                    child: Text(
                      snapshot == null
                          ? 'Could not load the library. Try again.'
                          : 'Could not refresh the library. Try again.',
                    ),
                  ),
                if (lastSuccess != null &&
                    (stale || state.failure != null || state.rateLimited))
                  const Text('Showing the last synced library.'),
                if (snapshot != null && items.isEmpty)
                  Text(
                    lastSuccess == null
                        ? 'Refresh to import your SIMKL library.'
                        : _watchlistOnly
                        ? 'Your SIMKL Watchlist is empty.'
                        : 'Your SIMKL library is empty.',
                  ),
                const SizedBox(height: 8),
                Wrap(
                  spacing: 8,
                  runSpacing: 4,
                  children: [
                    FilledButton.icon(
                      onPressed: () => context.goNamed('next-up'),
                      icon: const Icon(Icons.play_arrow_rounded),
                      label: const Text('Next Up'),
                    ),
                    if (snapshot != null)
                      OutlinedButton.icon(
                        icon: const Icon(Icons.refresh_rounded),
                        onPressed: state.loading || state.retryBlocked
                            ? null
                            : () => controller.load(refresh: true),
                        label: const Text('Refresh library'),
                      )
                    else if (state.failure != null)
                      FilledButton.tonal(
                        onPressed: controller.load,
                        child: const Text('Try again'),
                      ),
                  ],
                ),
                const SizedBox(height: 12),
                Container(
                  decoration: BoxDecoration(
                    color: MiloColors.surfaceContainerLow,
                    borderRadius: BorderRadius.circular(18),
                    border: Border.all(
                      color: MiloColors.outlineVariant.withValues(alpha: 0.18),
                    ),
                  ),
                  padding: const EdgeInsets.all(4),
                  child: Row(
                    children: [
                      _filter('All titles', !_watchlistOnly, () {
                        setState(() => _watchlistOnly = false);
                      }),
                      const SizedBox(width: 4),
                      _filter('Watchlist', _watchlistOnly, () {
                        setState(() => _watchlistOnly = !_watchlistOnly);
                      }),
                    ],
                  ),
                ),
                const SizedBox(height: 12),
              ],
            );
          },
        ),
      ),
    );
  }

  Widget _filter(String label, bool selected, VoidCallback onTap) {
    return Expanded(
      child: Semantics(
        selected: selected,
        child: InkWell(
          onTap: onTap,
          borderRadius: BorderRadius.circular(14),
          child: AnimatedContainer(
            duration: MediaQuery.disableAnimationsOf(context)
                ? Duration.zero
                : const Duration(milliseconds: 160),
            padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 12),
            decoration: BoxDecoration(
              borderRadius: BorderRadius.circular(14),
              color: selected ? MiloColors.onSurface : null,
            ),
            child: Text(
              label,
              textAlign: TextAlign.center,
              style: TextStyle(
                fontFamily: 'Manrope',
                fontWeight: FontWeight.w700,
                color: selected
                    ? MiloColors.onPrimary
                    : MiloColors.onSurfaceVariant,
              ),
            ),
          ),
        ),
      ),
    );
  }

  Widget _itemCard(BuildContext context, LibraryItem item) {
    final selection = parseNextUpSelection(item.type, item.id);
    final body = Padding(
      padding: const EdgeInsets.all(16),
      child: Row(
        children: [
          Icon(switch (item.type) {
            'movie' => Icons.movie_outlined,
            'anime' => Icons.animation_outlined,
            _ => Icons.tv_outlined,
          }),
          const SizedBox(width: 14),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  item.title,
                  style: Theme.of(context).textTheme.titleMedium,
                ),
                const SizedBox(height: 4),
                Text('${_type(item.type)} · ${_status(item.status)}'),
              ],
            ),
          ),
          if (selection != null) const Icon(Icons.chevron_right),
        ],
      ),
    );
    return Card(
      color: MiloColors.surfaceContainerLow,
      margin: const EdgeInsets.only(bottom: 8),
      clipBehavior: Clip.antiAlias,
      child: selection == null
          ? body
          : Semantics(
              button: true,
              hint: 'Open Next Up for this series',
              child: InkWell(
                onTap: () => context.goNamed(
                  'next-up',
                  queryParameters: nextUpSelectionParameters(selection),
                ),
                child: body,
              ),
            ),
    );
  }

  static String _date(BuildContext context, DateTime date) {
    final local = date.toLocal();
    final strings = MaterialLocalizations.of(context);
    return '${strings.formatMediumDate(local)} ${strings.formatTimeOfDay(TimeOfDay.fromDateTime(local))}';
  }

  static String _type(String type) => switch (type) {
    'movie' => 'Movie',
    'show' => 'TV show',
    'anime' => 'Anime',
    _ => type,
  };

  static String _status(String status) => switch (status) {
    'watching' => 'Watching',
    'completed' => 'Completed',
    'plantowatch' => 'Plan to watch',
    'hold' => 'On hold',
    'dropped' => 'Dropped',
    '' => 'Unknown status',
    _ => status,
  };
}
