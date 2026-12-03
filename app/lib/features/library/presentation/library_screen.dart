import 'dart:async';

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

enum _LibraryKind { movies, shows, anime }

class LibraryScreen extends ConsumerStatefulWidget {
  const LibraryScreen({super.key});

  @override
  ConsumerState<LibraryScreen> createState() => _LibraryScreenState();
}

class _LibraryScreenState extends ConsumerState<LibraryScreen>
    with WidgetsBindingObserver {
  bool _watchlistOnly = false;
  _LibraryKind _kind = _LibraryKind.movies;
  String? _status;
  GoRouter? _router;
  bool _autoRefreshCheckQueued = false;

  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addObserver(this);
  }

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    final router = GoRouter.of(context);
    if (!identical(router, _router)) {
      _router?.routerDelegate.removeListener(_handleRouteChange);
      _router = router;
      router.routerDelegate.addListener(_handleRouteChange);
    }
  }

  @override
  void didChangeAppLifecycleState(AppLifecycleState state) {
    if (state == AppLifecycleState.resumed) _queueAutoRefreshCheck();
  }

  @override
  void dispose() {
    WidgetsBinding.instance.removeObserver(this);
    _router?.routerDelegate.removeListener(_handleRouteChange);
    super.dispose();
  }

  void _handleRouteChange() {
    if (_router?.routeInformationProvider.value.uri.path == '/library') {
      _queueAutoRefreshCheck();
    }
  }

  void _queueAutoRefreshCheck() {
    if (_autoRefreshCheckQueued) return;
    _autoRefreshCheckQueued = true;
    WidgetsBinding.instance.addPostFrameCallback((_) {
      _autoRefreshCheckQueued = false;
      if (!mounted ||
          _router?.routeInformationProvider.value.uri.path != '/library') {
        return;
      }
      final session = ref.read(instanceControllerProvider).verifiedSession;
      if (session != null) {
        unawaited(
          ref.read(libraryProvider(session).notifier).checkAutomaticRefresh(),
        );
      }
    });
  }

  @override
  Widget build(BuildContext context) {
    final (session, phase) = ref.watch(
      instanceControllerProvider.select(
        (state) => (state.verifiedSession, state.phase),
      ),
    );
    ref.listen(
      instanceControllerProvider.select((state) => state.verifiedSession),
      (_, _) => setState(() {
        _watchlistOnly = false;
        _kind = _LibraryKind.movies;
        _status = null;
      }),
    );
    final provider = session == null ? null : libraryProvider(session);
    final state = provider == null ? null : ref.watch(provider);
    final controller = provider == null ? null : ref.read(provider.notifier);
    if (provider != null) {
      ref.listen(provider, (previous, next) {
        if (previous?.snapshot == null && next.snapshot != null) {
          _queueAutoRefreshCheck();
        }
      });
    }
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
              icon: const Icon(Icons.search_rounded),
              onPressed: () => context.push('/library/search'),
            ),
          if (phase == InstancePhase.signedIn && session != null)
            IconButton(
              tooltip: 'Commands',
              icon: const Icon(Icons.graphic_eq_rounded),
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
    final kindItems = allItems.where((item) => _matchesKind(item)).toList();
    final items = kindItems.where((item) {
      if (_watchlistOnly && item.status != 'plantowatch') return false;
      return _status == null || item.status == _status;
    }).toList();
    final movies = allItems.where((item) => item.type == 'movie').length;
    final shows = allItems.where((item) => item.type == 'show').length;
    final anime = allItems.where((item) => item.type == 'anime').length;
    final lastSuccess = snapshot?.lastSuccessAt;
    final lastAttempt = snapshot?.lastAttemptAt;
    final stale =
        lastAttempt != null &&
        (lastSuccess == null || lastAttempt.isAfter(lastSuccess));

    return Align(
      alignment: Alignment.topCenter,
      child: ConstrainedBox(
        constraints: const BoxConstraints(maxWidth: 760),
        child: ListView.builder(
          padding: const EdgeInsets.fromLTRB(18, 12, 18, 28),
          itemCount: items.length + 1,
          itemBuilder: (context, index) {
            if (index > 0) return _itemRow(context, items[index - 1]);
            return Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Row(
                  crossAxisAlignment: CrossAxisAlignment.end,
                  children: [
                    Expanded(
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Text(
                            'Your library',
                            style: Theme.of(context).textTheme.headlineSmall
                                ?.copyWith(
                                  fontWeight: FontWeight.w700,
                                  letterSpacing: -0.5,
                                ),
                          ),
                          const SizedBox(height: 3),
                          Text(
                            '${allItems.length} titles from SIMKL',
                            style: Theme.of(context).textTheme.bodySmall
                                ?.copyWith(color: MiloColors.onSurfaceVariant),
                          ),
                        ],
                      ),
                    ),
                    if (snapshot != null)
                      IconButton.filledTonal(
                        tooltip: state.retryBlocked
                            ? 'Refresh is temporarily unavailable'
                            : 'Refresh library',
                        onPressed: state.loading || state.retryBlocked
                            ? null
                            : () => controller.load(refresh: true),
                        icon: state.loading
                            ? const SizedBox.square(
                                dimension: 18,
                                child: CircularProgressIndicator(
                                  strokeWidth: 2,
                                ),
                              )
                            : const Icon(Icons.sync_rounded),
                      )
                    else if (state.failure != null)
                      TextButton(
                        onPressed: controller.load,
                        child: const Text('Retry'),
                      ),
                  ],
                ),
                if (state.loading) ...[
                  const SizedBox(height: 12),
                  ClipRRect(
                    borderRadius: BorderRadius.circular(8),
                    child: const LinearProgressIndicator(
                      minHeight: 2,
                      semanticsLabel: 'Refreshing library',
                    ),
                  ),
                ],
                if (state.rateLimited || state.failure != null || stale)
                  _syncMessage(context, state, snapshot, lastSuccess),
                const SizedBox(height: 16),
                _nextUpAction(context),
                const SizedBox(height: 20),
                Row(
                  children: [
                    Expanded(
                      child: _kindButton(_LibraryKind.movies, 'Movies', movies),
                    ),
                    const SizedBox(width: 8),
                    Expanded(
                      child: _kindButton(_LibraryKind.shows, 'TV Shows', shows),
                    ),
                    const SizedBox(width: 8),
                    Expanded(
                      child: _kindButton(_LibraryKind.anime, 'Anime', anime),
                    ),
                  ],
                ),
                const SizedBox(height: 12),
                Row(
                  children: [
                    Expanded(
                      child: SingleChildScrollView(
                        scrollDirection: Axis.horizontal,
                        child: Row(
                          children: [
                            _statusChip('All', null),
                            _statusChip('Watching', 'watching'),
                            _statusChip('Planned', 'plantowatch'),
                            _statusChip('Completed', 'completed'),
                            _statusChip('On hold', 'hold'),
                            _statusChip('Dropped', 'dropped'),
                          ],
                        ),
                      ),
                    ),
                    const SizedBox(width: 8),
                    Tooltip(
                      message: _watchlistOnly
                          ? 'Show all titles'
                          : 'Show watchlist',
                      child: IconButton(
                        visualDensity: VisualDensity.compact,
                        isSelected: _watchlistOnly,
                        selectedIcon: const Icon(Icons.bookmark_rounded),
                        icon: const Icon(Icons.bookmark_border_rounded),
                        color: _watchlistOnly
                            ? MiloColors.primary
                            : MiloColors.onSurfaceVariant,
                        onPressed: () => setState(() {
                          _watchlistOnly = !_watchlistOnly;
                          if (_watchlistOnly) _status = null;
                        }),
                      ),
                    ),
                  ],
                ),
                const SizedBox(height: 12),
                Row(
                  children: [
                    Expanded(
                      child: Text(
                        _kindLabel(_kind),
                        style: Theme.of(context).textTheme.titleMedium
                            ?.copyWith(fontWeight: FontWeight.w700),
                      ),
                    ),
                    Text(
                      '${items.length}',
                      style: Theme.of(context).textTheme.labelMedium
                          ?.copyWith(color: MiloColors.onSurfaceVariant),
                    ),
                  ],
                ),
                if (snapshot != null && items.isEmpty)
                  _emptyState(context, allItems.isEmpty, kindItems.isEmpty),
                if (snapshot == null && state.failure != null)
                  _emptyState(context, true, true),
                const SizedBox(height: 8),
              ],
            );
          },
        ),
      ),
    );
  }

  bool _matchesKind(LibraryItem item) => switch (_kind) {
    _LibraryKind.movies => item.type == 'movie',
    _LibraryKind.shows => item.type == 'show',
    _LibraryKind.anime => item.type == 'anime',
  };

  Widget _kindButton(_LibraryKind kind, String label, int count) {
    final selected = _kind == kind;
    return Semantics(
      button: true,
      selected: selected,
      child: Material(
        color: selected
            ? MiloColors.primary.withValues(alpha: 0.14)
            : MiloColors.surfaceContainerLow,
        borderRadius: BorderRadius.circular(14),
        child: InkWell(
          borderRadius: BorderRadius.circular(14),
          onTap: () => setState(() {
            _kind = kind;
            _status = null;
          }),
          child: AnimatedContainer(
            duration: MediaQuery.disableAnimationsOf(context)
                ? Duration.zero
                : const Duration(milliseconds: 180),
            padding: const EdgeInsets.symmetric(vertical: 10, horizontal: 6),
            decoration: BoxDecoration(
              borderRadius: BorderRadius.circular(14),
              border: Border.all(
                color: selected
                    ? MiloColors.primary.withValues(alpha: 0.55)
                    : MiloColors.outlineVariant.withValues(alpha: 0.16),
              ),
            ),
            child: Column(
              children: [
                Text(
                  label,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(
                    fontFamily: 'Manrope',
                    fontSize: 12,
                    fontWeight: FontWeight.w700,
                    color: selected
                        ? MiloColors.primary
                        : MiloColors.onSurfaceVariant,
                  ),
                ),
                const SizedBox(height: 2),
                Text(
                  '$count',
                  style: Theme.of(context).textTheme.labelSmall?.copyWith(
                    color: selected
                        ? MiloColors.primary
                        : MiloColors.onSurfaceVariant,
                  ),
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }

  Widget _statusChip(String label, String? value) {
    final selected = _status == value;
    return Padding(
      padding: const EdgeInsets.only(right: 7),
      child: FilterChip(
        label: Text(label),
        selected: selected,
        showCheckmark: false,
        visualDensity: VisualDensity.compact,
        padding: const EdgeInsets.symmetric(horizontal: 2),
        labelStyle: TextStyle(
          fontFamily: 'Manrope',
          fontSize: 11,
          fontWeight: selected ? FontWeight.w700 : FontWeight.w500,
        ),
        onSelected: (_) => setState(() {
          _status = value;
          if (value == 'plantowatch') _watchlistOnly = false;
        }),
      ),
    );
  }

  Widget _nextUpAction(BuildContext context) {
    return Material(
      color: MiloColors.surfaceContainerLow,
      borderRadius: BorderRadius.circular(18),
      child: InkWell(
        borderRadius: BorderRadius.circular(18),
        onTap: () => context.goNamed('next-up'),
        child: Container(
          padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 13),
          decoration: BoxDecoration(
            borderRadius: BorderRadius.circular(18),
            border: Border.all(
              color: MiloColors.primary.withValues(alpha: 0.22),
            ),
          ),
          child: Row(
            children: [
              Container(
                width: 38,
                height: 38,
                decoration: BoxDecoration(
                  color: MiloColors.primary.withValues(alpha: 0.12),
                  shape: BoxShape.circle,
                ),
                child: const Icon(
                  Icons.play_arrow_rounded,
                  color: MiloColors.primary,
                ),
              ),
              const SizedBox(width: 12),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      'Next Up',
                      style: Theme.of(context).textTheme.titleSmall
                          ?.copyWith(fontWeight: FontWeight.w700),
                    ),
                    const SizedBox(height: 2),
                    Text(
                      'Pick up your next episode',
                      style: Theme.of(context).textTheme.bodySmall
                          ?.copyWith(color: MiloColors.onSurfaceVariant),
                    ),
                  ],
                ),
              ),
              const Icon(
                Icons.arrow_forward_rounded,
                size: 18,
                color: MiloColors.primary,
              ),
            ],
          ),
        ),
      ),
    );
  }

  Widget _itemRow(BuildContext context, LibraryItem item) {
    final selection = parseNextUpSelection(item.type, item.id);
    final icon = switch (item.type) {
      'movie' => Icons.movie_outlined,
      'anime' => Icons.animation_outlined,
      _ => Icons.tv_rounded,
    };
    final status = _statusName(item.status);
    final body = Container(
      margin: const EdgeInsets.only(bottom: 8),
      padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 11),
      decoration: BoxDecoration(
        color: MiloColors.surfaceContainerLow,
        borderRadius: BorderRadius.circular(16),
        border: Border.all(
          color: MiloColors.outlineVariant.withValues(alpha: 0.12),
        ),
      ),
      child: Row(
        children: [
          Container(
            width: 44,
            height: 52,
            decoration: BoxDecoration(
              color: MiloColors.surfaceContainerHigh,
              borderRadius: BorderRadius.circular(11),
            ),
            clipBehavior: Clip.antiAlias,
            child: item.poster == null
                ? Icon(icon, size: 21, color: MiloColors.onSurfaceVariant)
                : Image.network(
                    item.poster!,
                    fit: BoxFit.cover,
                    alignment: Alignment.topCenter,
                    excludeFromSemantics: true,
                    errorBuilder: (_, _, _) => Icon(
                      icon,
                      size: 21,
                      color: MiloColors.onSurfaceVariant,
                    ),
                  ),
          ),
          const SizedBox(width: 12),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  item.title,
                  maxLines: 2,
                  overflow: TextOverflow.ellipsis,
                  style: Theme.of(context).textTheme.bodyMedium
                      ?.copyWith(fontWeight: FontWeight.w700, height: 1.2),
                ),
                const SizedBox(height: 6),
                Container(
                  padding: const EdgeInsets.symmetric(
                    horizontal: 7,
                    vertical: 3,
                  ),
                  decoration: BoxDecoration(
                    color: MiloColors.surfaceContainerHigh,
                    borderRadius: BorderRadius.circular(20),
                  ),
                  child: Text(
                    status,
                    style: Theme.of(context).textTheme.labelSmall?.copyWith(
                      color: MiloColors.onSurfaceVariant,
                      fontSize: 10,
                    ),
                  ),
                ),
              ],
            ),
          ),
          if (selection != null)
            IconButton(
              tooltip: 'Open Next Up for ${item.title}',
              visualDensity: VisualDensity.compact,
              icon: const Icon(Icons.play_circle_outline_rounded),
              color: MiloColors.primary,
              onPressed: () => context.goNamed(
                'next-up',
                queryParameters: nextUpSelectionParameters(selection),
              ),
            )
          else
            const Padding(
              padding: EdgeInsets.only(right: 8),
              child: Icon(
                Icons.chevron_right_rounded,
                color: MiloColors.onSurfaceVariant,
              ),
            ),
        ],
      ),
    );
    return Semantics(
      button: true,
      hint: 'Open ${item.title} details',
      child: InkWell(
        borderRadius: BorderRadius.circular(16),
        onTap: () => context.pushNamed(
          'title-details',
          pathParameters: {'type': item.type, 'id': item.id},
        ),
        child: body,
      ),
    );
  }

  Widget _syncMessage(
    BuildContext context,
    LibraryState state,
    LibrarySnapshot? snapshot,
    DateTime? lastSuccess,
  ) {
    final text = state.rateLimited
        ? state.retryBlocked && snapshot?.retryAt != null
              ? 'SIMKL is limiting refreshes. Try again after ${_date(context, snapshot!.retryAt!)}.'
              : 'SIMKL limited the last refresh. Your saved library is available.'
        : state.failure != null
        ? snapshot == null
              ? 'Could not load your library. Try again.'
              : 'Refresh failed. Showing your saved library.'
        : 'Showing your last sync${lastSuccess == null ? '' : ' from ${_date(context, lastSuccess)}'}.';
    return Padding(
      padding: const EdgeInsets.only(top: 10),
      child: Text(
        text,
        style: Theme.of(context).textTheme.bodySmall
            ?.copyWith(color: MiloColors.onSurfaceVariant),
        semanticsLabel: text,
      ),
    );
  }

  Widget _emptyState(
    BuildContext context,
    bool wholeLibraryEmpty,
    bool kindEmpty,
  ) {
    final message = wholeLibraryEmpty
        ? 'Your SIMKL library is empty. Add titles in SIMKL, then refresh here.'
        : kindEmpty
        ? _status != null || _watchlistOnly
              ? 'No ${_kindLabel(_kind).toLowerCase()} match these filters.'
              : 'No ${_kindLabel(_kind)} in your SIMKL library yet.'
        : _watchlistOnly
        ? 'Nothing in your ${_kindLabel(_kind).toLowerCase()} watchlist yet.'
        : 'No ${_kindLabel(_kind).toLowerCase()} match this status.';
    return Container(
      width: double.infinity,
      margin: const EdgeInsets.only(top: 14),
      padding: const EdgeInsets.all(18),
      decoration: BoxDecoration(
        color: MiloColors.surfaceContainerLow,
        borderRadius: BorderRadius.circular(16),
      ),
      child: Text(
        message,
        textAlign: TextAlign.center,
        style: Theme.of(context).textTheme.bodyMedium
            ?.copyWith(color: MiloColors.onSurfaceVariant),
      ),
    );
  }

  static String _kindLabel(_LibraryKind kind) => switch (kind) {
    _LibraryKind.movies => 'Movies',
    _LibraryKind.shows => 'TV Shows',
    _LibraryKind.anime => 'Anime',
  };

  static String _date(BuildContext context, DateTime date) {
    final local = date.toLocal();
    final strings = MaterialLocalizations.of(context);
    return '${strings.formatMediumDate(local)} ${strings.formatTimeOfDay(TimeOfDay.fromDateTime(local))}';
  }

  static String _statusName(String status) => switch (status) {
    'watching' => 'Watching',
    'completed' => 'Completed',
    'plantowatch' => 'Plan to watch',
    'hold' => 'On hold',
    'dropped' => 'Dropped',
    '' => 'Unknown status',
    _ => status,
  };
}
