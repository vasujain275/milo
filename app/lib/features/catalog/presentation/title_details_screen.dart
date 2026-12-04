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
    this.summary,
    this.scrollController,
    this.onCollapse,
  });

  final CatalogKey titleKey;
  final CatalogTitle? summary;
  final ScrollController? scrollController;
  final VoidCallback? onCollapse;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final session = ref.watch(
      instanceControllerProvider.select((state) => state.verifiedSession),
    );
    return Scaffold(
      appBar: AppBar(
        title: const Text('Title details'),
        actions: [
          if (onCollapse != null)
            IconButton(
              tooltip: 'Collapse title details',
              onPressed: onCollapse,
              icon: const Icon(Icons.keyboard_arrow_down_rounded),
            ),
        ],
      ),
      body: session == null
          ? null
          : _Details(
              key: ValueKey((session, titleKey)),
              detailKey: (session: session, title: titleKey),
              summary: summary,
              scrollController: scrollController,
            ),
    );
  }
}

class _Details extends ConsumerStatefulWidget {
  const _Details({
    required super.key,
    required this.detailKey,
    this.summary,
    this.scrollController,
  });

  final CatalogDetailKey detailKey;
  final CatalogTitle? summary;
  final ScrollController? scrollController;

  @override
  ConsumerState<_Details> createState() => _DetailsState();
}

class _DetailsState extends ConsumerState<_Details> {
  bool _confirming = false;
  WatchlistOperation? _verifiedOperation;

  Future<void> _confirm(CatalogTitle title, WatchlistStatus status) async {
    if (_confirming) return;
    _confirming = true;
    final confirmed = await showDialog<bool>(
      context: context,
      animationStyle: MediaQuery.disableAnimationsOf(context)
          ? AnimationStyle.noAnimation
          : null,
      builder: (context) {
        final theme = Theme.of(context);
        return AlertDialog(
          icon: const Icon(Icons.bookmark_add_outlined),
          title: const Text('Confirm SIMKL status change'),
          content: SingleChildScrollView(
            child: Column(
              mainAxisSize: MainAxisSize.min,
              children: [
                Text(
                  title.title,
                  textAlign: TextAlign.center,
                  style: theme.textTheme.titleLarge,
                ),
                const SizedBox(height: 4),
                Text(
                  catalogTitleIdentity(title),
                  textAlign: TextAlign.center,
                  style: theme.textTheme.bodySmall,
                ),
                const SizedBox(height: 15),
                _StatusPill(
                  label: watchlistStatusLabel(status.name),
                  icon: Icons.arrow_forward_rounded,
                ),
              ],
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
        );
      },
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
    final provider = catalogDetailsProvider(detailKey);
    final operationProvider = watchlistOperationsProvider.select(
      (state) => state[detailKey.title],
    );
    ref.listen(operationProvider, (_, next) {
      if (next == null) return;
      _verifiedOperation = next.outcome?.state == WatchlistState.alreadySet
          ? next
          : null;
    });
    final localOperation = ref.watch(operationProvider);
    final result = ref.watch(provider);
    final details = result.valueOrNull;
    final operation =
        localOperation ?? (result.isLoading ? null : details?.pending);
    final title = details?.title ?? operation?.title ?? widget.summary;
    final current = title?.status;
    final canChange =
        title != null &&
        operation == null &&
        !result.isLoading &&
        !result.hasError;
    final controller = ref.read(watchlistOperationsProvider.notifier);
    final theme = Theme.of(context);
    final feedback = operation ?? _verifiedOperation;

    return SafeArea(
      child: Align(
        alignment: Alignment.topCenter,
        child: ConstrainedBox(
          constraints: const BoxConstraints(maxWidth: 640),
          child: ListView(
            controller: widget.scrollController,
            physics: widget.scrollController == null
                ? null
                : const ClampingScrollPhysics(),
            padding: const EdgeInsets.fromLTRB(22, 8, 22, 24),
            children: [
              CinematicArtwork(
                height: 220,
                posterUrl: title?.poster ?? widget.summary?.poster,
                icon: catalogMediaIcon(detailKey.title.type),
              ),
              if (title != null) ...[
                const SizedBox(height: 18),
                Text(
                  title.title,
                  textAlign: TextAlign.center,
                  style: theme.textTheme.headlineMedium?.copyWith(
                    fontWeight: FontWeight.w700,
                    height: 1.12,
                  ),
                ),
                const SizedBox(height: 6),
                Text(
                  catalogTitleIdentity(title, includeId: false),
                  textAlign: TextAlign.center,
                  style: theme.textTheme.bodyMedium?.copyWith(
                    color: theme.colorScheme.onSurfaceVariant,
                  ),
                ),
              ],
              if (details != null) _TitleMetadata(details: details),
              const SizedBox(height: 20),
              if (feedback != null)
                _OperationFeedback(
                  operation: feedback,
                  onVerify: () => controller.recover(
                    detailKey.session,
                    detailKey.title,
                    WatchlistAction.verify,
                  ),
                  onRetry: () => controller.recover(
                    detailKey.session,
                    detailKey.title,
                    WatchlistAction.retry,
                  ),
                  onRefresh: () =>
                      controller.dismiss(detailKey.session, detailKey.title),
                ),
              if (operation == null && result.isLoading)
                const Center(
                  child: CircularProgressIndicator(
                    semanticsLabel: 'Loading title details',
                  ),
                )
              else if (operation == null && result.error != null) ...[
                if (result.error case final Object failure) ...[
                  Semantics(
                    liveRegion: true,
                    child: Text(catalogFailureMessage(failure)),
                  ),
                  Align(
                    alignment: Alignment.centerLeft,
                    child: CatalogRetryButton(
                      label: 'Try again',
                      retryAt: failure is CatalogFailure
                          ? failure.retryAt
                          : null,
                      onPressed: () => ref.invalidate(provider),
                    ),
                  ),
                ],
              ],
              if (canChange) ...[
                const SizedBox(height: 6),
                Text(
                  'Your list',
                  style: theme.textTheme.titleMedium?.copyWith(
                    fontWeight: FontWeight.w700,
                  ),
                ),
                if (current != null)
                  Text('SIMKL · ${watchlistStatusLabel(current)}')
                else
                  const Text('Not in your synced library'),
                const SizedBox(height: 10),
                Wrap(
                  spacing: 8,
                  runSpacing: 8,
                  children: [
                    for (final status in watchlistStatuses(title.key.type))
                      ActionChip(
                        onPressed:
                            status.name == current || !isKnownStatus(current)
                            ? null
                            : () => _confirm((
                                key: title.key,
                                title: title.title,
                                year: title.year,
                                status: current,
                                poster: title.poster,
                              ), status),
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

class _TitleMetadata extends StatelessWidget {
  const _TitleMetadata({required this.details});

  final CatalogDetails details;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final runtime = details.runtime;
    final rating = details.rating;
    final episodes = details.episodes;
    final overview = details.overview;
    final facts = [
      if (rating != null) '${rating.toStringAsFixed(1)} / 10',
      if (runtime != null) '$runtime min',
      if (episodes != null && details.title.key.type != CatalogMedia.movie)
        '$episodes ${episodes == 1 ? 'episode' : 'episodes'}',
      ...details.genres,
    ];
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        if (facts.isNotEmpty) ...[
          const SizedBox(height: 12),
          Text(
            facts.join(' · '),
            textAlign: TextAlign.center,
            style: theme.textTheme.bodyMedium?.copyWith(
              color: theme.colorScheme.onSurfaceVariant,
            ),
          ),
        ],
        if (overview != null) ...[
          const SizedBox(height: 22),
          Text('Overview', style: theme.textTheme.titleMedium),
          const SizedBox(height: 7),
          Text(
            overview,
            style: theme.textTheme.bodyMedium?.copyWith(height: 1.5),
          ),
        ],
      ],
    );
  }
}

class _OperationFeedback extends StatelessWidget {
  const _OperationFeedback({
    required this.operation,
    required this.onVerify,
    required this.onRetry,
    required this.onRefresh,
  });

  final WatchlistOperation operation;
  final VoidCallback onVerify;
  final VoidCallback onRetry;
  final VoidCallback onRefresh;

  @override
  Widget build(BuildContext context) {
    final outcome = operation.outcome;
    final verified = outcome?.state == WatchlistState.alreadySet;
    return AnimatedSwitcher(
      duration: MediaQuery.disableAnimationsOf(context)
          ? Duration.zero
          : const Duration(milliseconds: 230),
      // A retry can return to an outgoing state's key before its fade ends.
      transitionBuilder: (child, animation) =>
          FadeTransition(opacity: animation, child: child),
      child: Semantics(
        key: ValueKey(outcome?.state),
        liveRegion: true,
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            if (verified)
              const _StatusPill(
                label: 'SIMKL verified this status.',
                icon: Icons.check_circle_outline_rounded,
              )
            else ...[
              Text(
                'Requested status: ${watchlistStatusLabel(operation.requested.name)}',
                style: Theme.of(context).textTheme.titleSmall,
              ),
              const SizedBox(height: 7),
              if (outcome == null)
                const LinearProgressIndicator(
                  semanticsLabel: 'Checking SIMKL status',
                )
              else ...[
                Text(_outcomeMessage(outcome)),
                const SizedBox(height: 6),
                Wrap(
                  spacing: 8,
                  runSpacing: 6,
                  children: [
                    if (outcome.canVerify)
                      CatalogRetryButton(
                        label: 'Check SIMKL status',
                        retryAt: outcome.retryAt,
                        onPressed: onVerify,
                      ),
                    if (outcome.canRetry)
                      CatalogRetryButton(
                        label: 'Retry status change',
                        retryAt: outcome.retryAt,
                        onPressed: onRetry,
                      ),
                    if (!outcome.canVerify && !outcome.canRetry)
                      TextButton(
                        onPressed: onRefresh,
                        child: const Text('Refresh title'),
                      ),
                  ],
                ),
              ],
            ],
          ],
        ),
      ),
    );
  }
}

class _StatusPill extends StatelessWidget {
  const _StatusPill({required this.label, required this.icon});

  final String label;
  final IconData icon;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 13, vertical: 8),
      decoration: BoxDecoration(
        color: theme.colorScheme.surfaceContainerHigh,
        borderRadius: BorderRadius.circular(24),
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          Icon(icon, size: 19, color: theme.colorScheme.primary),
          const SizedBox(width: 8),
          Flexible(child: Text(label, style: theme.textTheme.labelLarge)),
        ],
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
