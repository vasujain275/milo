import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../../instance/controller/instance_controller.dart';
import '../data/catalog_repository.dart';
import '../data/watchlist_operations.dart';
import 'catalog_retry_button.dart';

class TitleDetailsScreen extends ConsumerWidget {
  const TitleDetailsScreen({
    super.key,
    required this.titleKey,
    this.inSheet = false,
  });

  final CatalogKey titleKey;
  final bool inSheet;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final session = ref.watch(
      instanceControllerProvider.select((state) => state.verifiedSession),
    );
    final body = session == null
        ? null
        : _Details(
            key: ValueKey((session, titleKey)),
            detailKey: (session: session, title: titleKey),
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
  const _Details({required super.key, required this.detailKey});

  final CatalogDetailKey detailKey;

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
            child: const Text('Confirm status change'),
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
                Text(
                  title.title,
                  style: Theme.of(context).textTheme.headlineMedium,
                ),
                const SizedBox(height: 4),
                Text(catalogTitleIdentity(title)),
                const SizedBox(height: 16),
                if (outcome?.state == WatchlistState.alreadySet)
                  Text(
                    'SIMKL status: ${watchlistStatusLabel(outcome!.status!)}',
                  )
                else if (operation == null &&
                    !result.isLoading &&
                    !result.hasError)
                  Text(
                    title.status == null
                        ? 'No status in your last synced SIMKL library.'
                        : 'Last synced SIMKL status: ${watchlistStatusLabel(title.status!)}',
                  ),
              ],
              if (operation != null) ...[
                Text(
                  'Requested status: ${watchlistStatusLabel(operation.requested.name)}',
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
              ] else if (result.isLoading)
                const LinearProgressIndicator(
                  semanticsLabel: 'Loading title details',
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
                  'Change SIMKL status',
                  style: Theme.of(context).textTheme.titleMedium,
                ),
                const Text('The Watchlist shows titles set to Plan to watch.'),
                const SizedBox(height: 8),
                Wrap(
                  spacing: 8,
                  runSpacing: 6,
                  children: [
                    for (final status in watchlistStatuses(title.key.type))
                      OutlinedButton(
                        onPressed:
                            status.name == title.status ||
                                !isKnownStatus(title.status)
                            ? null
                            : () => _confirm(title, status),
                        child: Text(watchlistStatusLabel(status.name)),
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
