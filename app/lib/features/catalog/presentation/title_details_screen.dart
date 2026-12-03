import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../../instance/controller/instance_controller.dart';
import '../data/catalog_repository.dart';
import '../data/watchlist_operations.dart';
import 'catalog_retry_button.dart';
import 'cinematic_artwork.dart';

class TitleDetailsScreen extends ConsumerWidget {
  const TitleDetailsScreen({
    super.key,
    required this.titleKey,
    this.inSheet = false,
    this.posterUrl,
  });

  final CatalogKey titleKey;
  final bool inSheet;
  final String? posterUrl;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final session = ref.watch(
      instanceControllerProvider.select((state) => state.verifiedSession),
    );
    final body = session == null
        ? null
        : _Details(
            key: ValueKey((session, titleKey, posterUrl)),
            detailKey: (session: session, title: titleKey),
            posterUrl: posterUrl,
          );
    if (inSheet) {
      return Column(
        children: [
          const Padding(
            padding: EdgeInsets.only(left: 48),
            child: Row(
              children: [
                Expanded(
                  child: Text('Title details', textAlign: TextAlign.center),
                ),
                CloseButton(),
              ],
            ),
          ),
          Expanded(child: body ?? const SizedBox.shrink()),
        ],
      );
    }
    return Scaffold(
      appBar: AppBar(title: const Text('Title details')),
      body: body,
    );
  }
}

class _Details extends ConsumerStatefulWidget {
  const _Details({required super.key, required this.detailKey, this.posterUrl});

  final CatalogDetailKey detailKey;
  final String? posterUrl;

  @override
  ConsumerState<_Details> createState() => _DetailsState();
}

class _DetailsState extends ConsumerState<_Details> {
  bool _confirming = false;

  Future<void> _confirm(CatalogTitle title, WatchlistStatus status) async {
    if (_confirming) return;
    _confirming = true;
    final confirmed = await showDialog<bool>(
      context: context,
      builder: (context) => AlertDialog(
        title: const Text('Confirm SIMKL status change'),
        content: SingleChildScrollView(
          child: Text(
            '${title.title}\n${catalogTitleIdentity(title)}\n\n'
            'New status: ${watchlistStatusLabel(status.name)}',
          ),
        ),
        actions: [
          TextButton(
            onPressed: () => Navigator.of(context).pop(false),
            child: const Text('Cancel'),
          ),
          FilledButton(
            onPressed: () => Navigator.of(context).pop(true),
            child: const Text('Confirm'),
          ),
        ],
      ),
    );
    _confirming = false;
    if (!mounted || confirmed != true) return;
    await ref
        .read(watchlistOperationsProvider.notifier)
        .submit(widget.detailKey.session, title, status);
  }

  @override
  Widget build(BuildContext context) {
    final detailKey = widget.detailKey;
    final details = catalogDetailsProvider(detailKey);
    final localOperation = ref.watch(
      watchlistOperationsProvider.select((state) => state[detailKey.title]),
    );
    final result = ref.watch(details);
    final controller = ref.read(watchlistOperationsProvider.notifier);
    final operation =
        localOperation ??
        (result.isLoading ? null : result.valueOrNull?.pending);
    final title = operation?.title ?? result.valueOrNull?.title;
    final outcome = operation?.outcome;
    return SafeArea(
      child: Align(
        alignment: Alignment.topCenter,
        child: ConstrainedBox(
          constraints: const BoxConstraints(maxWidth: 720),
          child: ListView(
            padding: const EdgeInsets.fromLTRB(20, 12, 20, 24),
            children: [
              if (title != null) ...[
                CinematicArtwork(
                  height: MediaQuery.sizeOf(context).width < 420 ? 218 : 260,
                  posterUrl: widget.posterUrl ?? title.poster,
                  icon: switch (title.key.type) {
                    CatalogMedia.movie => Icons.movie_creation_outlined,
                    CatalogMedia.show => Icons.live_tv_outlined,
                    CatalogMedia.anime => Icons.animation_outlined,
                  },
                ),
                const SizedBox(height: 22),
                Text(
                  title.title,
                  textAlign: TextAlign.center,
                  style: Theme.of(context).textTheme.headlineSmall
                      ?.copyWith(fontWeight: FontWeight.w700, height: 1.12),
                ),
                const SizedBox(height: 7),
                Text(
                  catalogTitleIdentity(title),
                  textAlign: TextAlign.center,
                  style: Theme.of(context).textTheme.bodySmall?.copyWith(
                    color: Theme.of(context).colorScheme.onSurfaceVariant,
                  ),
                ),
                const SizedBox(height: 18),
                if (outcome?.state == WatchlistState.alreadySet)
                  _StatusPill(
                    label:
                        'On your list · ${watchlistStatusLabel(outcome!.status!)}',
                  )
                else if (operation == null &&
                    !result.isLoading &&
                    !result.hasError)
                  _StatusPill(
                    label: title.status == null
                        ? 'Not in your synced library'
                        : 'SIMKL · ${watchlistStatusLabel(title.status!)}',
                  ),
              ],
              if (operation != null) ...[
                Text(
                  'Requested status: ${watchlistStatusLabel(operation.requested.name)}',
                  textAlign: TextAlign.center,
                ),
                if (outcome == null)
                  const LinearProgressIndicator(
                    semanticsLabel: 'Checking SIMKL status',
                  )
                else ...[
                  Semantics(
                    liveRegion: true,
                    child: Text(_outcomeMessage(outcome)),
                  ),
                  Wrap(
                    spacing: 8,
                    runSpacing: 6,
                    children: [
                      if (outcome.canVerify)
                        CatalogRetryButton(
                          label: 'Check SIMKL status',
                          retryAt: outcome.retryAt,
                          onPressed: () => controller.recover(
                            detailKey.session,
                            detailKey.title,
                            WatchlistAction.verify,
                          ),
                        ),
                      if (outcome.canRetry)
                        CatalogRetryButton(
                          label: 'Retry status change',
                          retryAt: outcome.retryAt,
                          onPressed: () => controller.recover(
                            detailKey.session,
                            detailKey.title,
                            WatchlistAction.retry,
                          ),
                        ),
                      if (!outcome.canVerify && !outcome.canRetry)
                        OutlinedButton(
                          onPressed: () => controller.dismiss(
                            detailKey.session,
                            detailKey.title,
                          ),
                          child: const Text('Done'),
                        ),
                    ],
                  ),
                ],
              ] else if (result.isLoading && title == null)
                Padding(
                  padding: const EdgeInsets.symmetric(vertical: 40),
                  child: Column(
                    children: [
                      CinematicArtwork(
                        height: 200,
                        icon: switch (detailKey.title.type) {
                          CatalogMedia.movie => Icons.movie_creation_outlined,
                          CatalogMedia.show => Icons.live_tv_outlined,
                          CatalogMedia.anime => Icons.animation_outlined,
                        },
                      ),
                      const SizedBox(height: 18),
                      const CircularProgressIndicator(
                        semanticsLabel: 'Loading title details',
                      ),
                      const SizedBox(height: 12),
                      const Text('Finding title details…'),
                    ],
                  ),
                )
              else if (result.error case final Object failure) ...[
                Semantics(
                  liveRegion: true,
                  child: Text(catalogFailureMessage(failure)),
                ),
                Align(
                  alignment: Alignment.centerLeft,
                  child: CatalogRetryButton(
                    label: 'Try again',
                    retryAt: failure is CatalogFailure ? failure.retryAt : null,
                    onPressed: () => ref.invalidate(details),
                  ),
                ),
              ] else if (title != null) ...[
                const SizedBox(height: 12),
                Text(
                  'Your list',
                  textAlign: TextAlign.center,
                  style: Theme.of(context).textTheme.titleMedium
                      ?.copyWith(fontWeight: FontWeight.w700),
                ),
                const SizedBox(height: 5),
                Text(
                  'Choose how this title appears in your SIMKL library.',
                  textAlign: TextAlign.center,
                  style: Theme.of(context).textTheme.bodySmall,
                ),
                const SizedBox(height: 12),
                Wrap(
                  alignment: WrapAlignment.center,
                  spacing: 8,
                  runSpacing: 8,
                  children: [
                    for (final status in watchlistStatuses(title.key.type))
                      ActionChip(
                        onPressed:
                            status.name == title.status ||
                                !isKnownStatus(title.status)
                            ? null
                            : () => _confirm(title, status),
                        label: Text(watchlistStatusLabel(status.name)),
                      ),
                  ],
                ),
              ],
            ],
          ),
        ),
      ),
    );
  }
}

class _StatusPill extends StatelessWidget {
  const _StatusPill({required this.label});

  final String label;

  @override
  Widget build(BuildContext context) => Center(
    child: Container(
      padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 8),
      decoration: BoxDecoration(
        color: Theme.of(context).colorScheme.surfaceContainerHigh,
        borderRadius: BorderRadius.circular(30),
      ),
      child: Text(label, textAlign: TextAlign.center),
    ),
  );
}

bool isKnownStatus(String? status) =>
    status == null ||
    WatchlistStatus.values.any((value) => value.name == status);

String _outcomeMessage(WatchlistOutcome outcome) => switch (outcome.state) {
  WatchlistState.accepted =>
    'SIMKL accepted the change. Check to verify the status.',
  WatchlistState.alreadySet => 'SIMKL verified this status.',
  WatchlistState.rejected => 'The status change was rejected. Check the current title details before trying again.',
  WatchlistState.unavailable =>
    'SIMKL is temporarily unavailable. Check the status when you can.',
  WatchlistState.operationNotFound =>
    'Milo found no saved change. Check the current status before trying again.',
  WatchlistState.retryable || WatchlistState.uncertain when outcome.canRetry => 'SIMKL verified that the requested status is absent. You can retry the change.',
  WatchlistState.retryable => 'The change cannot be retried yet.',
  WatchlistState.uncertain =>
    'Milo could not verify the change. Check the status before trying again.',
};
