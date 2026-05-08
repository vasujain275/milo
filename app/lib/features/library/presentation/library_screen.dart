import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';

import '../../../app/theme/colors.dart';
import '../../chat/controller/chat_controller.dart';
import '../../chat/models/chat_models.dart';
import '../../titles/presentation/title_popup_dialog.dart';
import '../controller/library_controller.dart';
import '../data/library_models.dart';

enum _LibraryTab { history, watchlist }

class LibraryScreen extends ConsumerStatefulWidget {
  const LibraryScreen({super.key});

  @override
  ConsumerState<LibraryScreen> createState() => _LibraryScreenState();
}

class _LibraryScreenState extends ConsumerState<LibraryScreen> {
  _LibraryTab _selectedTab = _LibraryTab.history;

  @override
  Widget build(BuildContext context) {
    final state = ref.watch(libraryControllerProvider);
    final controller = ref.read(libraryControllerProvider.notifier);
    final historyItems = controller.filteredItems;
    final watchlistItems = state.watchlistItems;
    final visibleCount = _selectedTab == _LibraryTab.history
        ? historyItems.length
        : watchlistItems.length;

    return Scaffold(
      backgroundColor: MiloColors.surface,
      body: SafeArea(
        child: RefreshIndicator(
          color: MiloColors.primary,
          onRefresh: controller.loadLibrary,
          child: CustomScrollView(
            physics: const AlwaysScrollableScrollPhysics(),
            slivers: [
              const SliverToBoxAdapter(child: SizedBox(height: 24)),
              SliverToBoxAdapter(
                child: _Header(
                  state: state,
                  selectedTab: _selectedTab,
                  visibleCount: visibleCount,
                ),
              ),
              SliverToBoxAdapter(
                child: _LibraryTabs(
                  selectedTab: _selectedTab,
                  historyCount: state.historyItems.length,
                  watchlistCount: watchlistItems.length,
                  onSelected: (tab) => setState(() => _selectedTab = tab),
                ),
              ),
              if (_selectedTab == _LibraryTab.history)
                SliverToBoxAdapter(
                  child: _Filters(state: state, controller: controller),
                )
              else
                const SliverToBoxAdapter(child: SizedBox(height: 12)),
              if (state.isStale)
                const SliverToBoxAdapter(
                  child: Padding(
                    padding: EdgeInsets.fromLTRB(20, 4, 20, 4),
                    child: _OfflineHint(),
                  ),
                ),
              if (state.isLoading && visibleCount == 0)
                const SliverFillRemaining(
                  hasScrollBody: false,
                  child: Center(
                    child: CircularProgressIndicator(color: MiloColors.primary),
                  ),
                )
              else if (state.error != null && visibleCount == 0)
                SliverFillRemaining(
                  hasScrollBody: false,
                  child: _StateMessage(
                    title: 'Couldn\'t load library',
                    subtitle: state.error!,
                    actionLabel: 'Retry',
                    onAction: controller.loadLibrary,
                  ),
                )
              else if (_selectedTab == _LibraryTab.history)
                _HistorySliver(
                  items: historyItems,
                  hasAnyHistory: state.historyItems.isNotEmpty,
                  onTap: (item) => _showHistoryTitlePopup(context, item),
                )
              else
                _WatchlistSliver(
                  items: watchlistItems,
                  onTap: (item) => _showWatchlistTitlePopup(context, item),
                  onRemove: _removeWatchlistItem,
                ),
            ],
          ),
        ),
      ),
    );
  }

  Future<void> _removeWatchlistItem(LibraryWatchlistItem item) async {
    final controller = ref.read(libraryControllerProvider.notifier);
    final messenger = ScaffoldMessenger.of(context);
    final beforeHadItem = ref
        .read(libraryControllerProvider)
        .watchlistItems
        .any((entry) => entry.unifiedTitleId == item.unifiedTitleId);

    await controller.removeWatchlistItem(item.unifiedTitleId);
    if (!mounted) return;

    final state = ref.read(libraryControllerProvider);
    final stillHasItem = state.watchlistItems.any(
      (entry) => entry.unifiedTitleId == item.unifiedTitleId,
    );

    if (beforeHadItem && !stillHasItem) {
      messenger.showSnackBar(
        SnackBar(content: Text('Removed ${item.titleName} from Watchlist')),
      );
      return;
    }

    if (state.error != null) {
      messenger.showSnackBar(
        SnackBar(content: Text('Couldn\'t remove: ${state.error}')),
      );
    }
  }

  Future<void> _showHistoryTitlePopup(BuildContext context, LibraryItem item) {
    return TitlePopupDialog.show(
      context: context,
      titleId: item.id,
      fallbackTitle: item.titleName,
      fallbackTitleType: item.domain == LibraryContentDomain.anime
          ? 'ANIME'
          : 'MOVIE',
      fallbackPosterUrl: item.posterUrl,
      fallbackYear: null,
      supportedActions: const [],
      feedId: 'library',
      sectionId: 'library_items',
      onAskMilo: () {
        final prompt = 'Milo, what do you think about ${item.titleName}?';
        ref.read(chatComposerDraftProvider.notifier).state = AskMiloDraft(
          text: prompt,
          nonce: DateTime.now().microsecondsSinceEpoch,
          handoff: ChatHandoffContext(
            sourceSurface: 'library',
            titleId: item.id,
            titleName: item.titleName,
            mediaType: item.domain == LibraryContentDomain.anime
                ? 'ANIME'
                : 'MOVIE',
            prompt: prompt,
          ),
        );
        Navigator.of(context, rootNavigator: true).pop();
        context.go('/home/chat');
      },
    );
  }

  Future<void> _showWatchlistTitlePopup(
    BuildContext context,
    LibraryWatchlistItem item,
  ) {
    final mediaType = _watchlistFallbackType(item.titleType);
    return TitlePopupDialog.show(
      context: context,
      titleId: item.unifiedTitleId,
      fallbackTitle: item.titleName,
      fallbackTitleType: mediaType,
      fallbackPosterUrl: item.posterUrl,
      fallbackYear: null,
      supportedActions: const [],
      feedId: 'library',
      sectionId: 'watchlist_items',
      onAskMilo: () {
        final prompt = 'Milo, what do you think about ${item.titleName}?';
        ref.read(chatComposerDraftProvider.notifier).state = AskMiloDraft(
          text: prompt,
          nonce: DateTime.now().microsecondsSinceEpoch,
          handoff: ChatHandoffContext(
            sourceSurface: 'library_watchlist',
            titleId: item.unifiedTitleId,
            titleName: item.titleName,
            mediaType: mediaType,
            prompt: prompt,
          ),
        );
        Navigator.of(context, rootNavigator: true).pop();
        context.go('/home/chat');
      },
    );
  }

  String _watchlistFallbackType(String titleType) {
    return titleType.toLowerCase().contains('anime') ? 'ANIME' : 'MOVIE';
  }
}

class _Header extends StatelessWidget {
  const _Header({
    required this.state,
    required this.selectedTab,
    required this.visibleCount,
  });

  final LibraryState state;
  final _LibraryTab selectedTab;
  final int visibleCount;

  @override
  Widget build(BuildContext context) {
    final label = selectedTab == _LibraryTab.history ? 'history' : 'saved';
    return Padding(
      padding: const EdgeInsets.symmetric(horizontal: 20),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          const Text(
            'Library',
            style: TextStyle(
              fontFamily: 'Manrope',
              fontSize: 30,
              fontWeight: FontWeight.w700,
              color: MiloColors.onSurface,
            ),
          ),
          const SizedBox(height: 8),
          Text(
            '$visibleCount $label titles · ${state.historyItems.length} history · ${state.watchlistItems.length} watchlist',
            style: const TextStyle(
              fontFamily: 'Inter',
              color: MiloColors.onSurfaceVariant,
            ),
          ),
        ],
      ),
    );
  }
}

class _LibraryTabs extends StatelessWidget {
  const _LibraryTabs({
    required this.selectedTab,
    required this.historyCount,
    required this.watchlistCount,
    required this.onSelected,
  });

  final _LibraryTab selectedTab;
  final int historyCount;
  final int watchlistCount;
  final ValueChanged<_LibraryTab> onSelected;

  @override
  Widget build(BuildContext context) => Padding(
    padding: const EdgeInsets.fromLTRB(20, 22, 20, 4),
    child: Container(
      padding: const EdgeInsets.all(4),
      decoration: BoxDecoration(
        color: MiloColors.surfaceContainerLow,
        borderRadius: BorderRadius.circular(18),
        border: Border.all(
          color: MiloColors.outlineVariant.withValues(alpha: 0.18),
        ),
      ),
      child: Row(
        children: [
          Expanded(
            child: _TabButton(
              label: 'History',
              count: historyCount,
              selected: selectedTab == _LibraryTab.history,
              onTap: () => onSelected(_LibraryTab.history),
            ),
          ),
          Expanded(
            child: _TabButton(
              label: 'Watchlist',
              count: watchlistCount,
              selected: selectedTab == _LibraryTab.watchlist,
              onTap: () => onSelected(_LibraryTab.watchlist),
            ),
          ),
        ],
      ),
    ),
  );
}

class _TabButton extends StatelessWidget {
  const _TabButton({
    required this.label,
    required this.count,
    required this.selected,
    required this.onTap,
  });

  final String label;
  final int count;
  final bool selected;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) => InkWell(
    onTap: onTap,
    borderRadius: BorderRadius.circular(14),
    child: AnimatedContainer(
      duration: const Duration(milliseconds: 160),
      padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 12),
      decoration: BoxDecoration(
        color: selected ? MiloColors.primary.withValues(alpha: 0.16) : null,
        borderRadius: BorderRadius.circular(14),
        border: Border.all(
          color: selected
              ? MiloColors.primary.withValues(alpha: 0.35)
              : Colors.transparent,
        ),
      ),
      child: Row(
        mainAxisAlignment: MainAxisAlignment.center,
        children: [
          Text(
            label,
            style: TextStyle(
              fontFamily: 'Inter',
              fontWeight: FontWeight.w700,
              color: selected
                  ? MiloColors.onSurface
                  : MiloColors.onSurfaceVariant,
            ),
          ),
          const SizedBox(width: 8),
          _CountPill(count: count, selected: selected),
        ],
      ),
    ),
  );
}

class _CountPill extends StatelessWidget {
  const _CountPill({required this.count, required this.selected});

  final int count;
  final bool selected;

  @override
  Widget build(BuildContext context) => Container(
    padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 3),
    decoration: BoxDecoration(
      color: selected
          ? MiloColors.primary.withValues(alpha: 0.24)
          : MiloColors.surfaceContainer,
      borderRadius: BorderRadius.circular(999),
    ),
    child: Text(
      '$count',
      style: const TextStyle(
        fontFamily: 'Inter',
        fontSize: 11,
        fontWeight: FontWeight.w700,
        color: MiloColors.onSurfaceVariant,
      ),
    ),
  );
}

class _Filters extends StatelessWidget {
  const _Filters({required this.state, required this.controller});
  final LibraryState state;
  final LibraryController controller;
  @override
  Widget build(BuildContext context) => Padding(
    padding: const EdgeInsets.fromLTRB(20, 16, 20, 8),
    child: Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Wrap(
          spacing: 8,
          runSpacing: 8,
          children: LibraryContentDomain.values
              .map(
                (d) => _Chip(
                  label: _domainLabel(d),
                  selected: state.domainFilter == d,
                  onTap: () => controller.setDomainFilter(d),
                ),
              )
              .toList(),
        ),
        const SizedBox(height: 12),
        Wrap(
          spacing: 8,
          runSpacing: 8,
          children: LibraryStatusFilter.values
              .map(
                (s) => _Chip(
                  label: _statusLabel(s),
                  selected: state.statusFilter == s,
                  onTap: () => controller.setStatusFilter(s),
                ),
              )
              .toList(),
        ),
      ],
    ),
  );
  String _domainLabel(LibraryContentDomain d) => switch (d) {
    LibraryContentDomain.all => 'All',
    LibraryContentDomain.anime => 'Anime',
    LibraryContentDomain.western => 'Western',
  };
  String _statusLabel(LibraryStatusFilter s) => switch (s) {
    LibraryStatusFilter.all => 'Any status',
    LibraryStatusFilter.inProgress => 'Watching',
    LibraryStatusFilter.completed => 'Completed',
    LibraryStatusFilter.planned => 'Planned',
    LibraryStatusFilter.paused => 'Paused',
    LibraryStatusFilter.dropped => 'Dropped',
  };
}

class _Chip extends StatelessWidget {
  const _Chip({
    required this.label,
    required this.selected,
    required this.onTap,
  });
  final String label;
  final bool selected;
  final VoidCallback onTap;
  @override
  Widget build(BuildContext context) => ChoiceChip(
    label: Text(label),
    selected: selected,
    onSelected: (_) => onTap(),
    backgroundColor: MiloColors.surfaceContainerLow,
    selectedColor: MiloColors.primary.withValues(alpha: 0.18),
    labelStyle: TextStyle(
      color: selected ? MiloColors.onSurface : MiloColors.onSurfaceVariant,
    ),
    side: BorderSide(color: MiloColors.outlineVariant.withValues(alpha: 0.15)),
  );
}

class _OfflineHint extends StatelessWidget {
  const _OfflineHint();

  @override
  Widget build(BuildContext context) => Container(
    width: double.infinity,
    padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 10),
    decoration: BoxDecoration(
      color: MiloColors.surfaceContainerLow,
      borderRadius: BorderRadius.circular(14),
      border: Border.all(
        color: MiloColors.outlineVariant.withValues(alpha: 0.15),
      ),
    ),
    child: const Text(
      'Showing saved library. Some items may be out of date.',
      style: TextStyle(
        fontFamily: 'Inter',
        fontSize: 12,
        color: MiloColors.onSurfaceVariant,
      ),
    ),
  );
}

class _HistorySliver extends StatelessWidget {
  const _HistorySliver({
    required this.items,
    required this.hasAnyHistory,
    required this.onTap,
  });

  final List<LibraryItem> items;
  final bool hasAnyHistory;
  final ValueChanged<LibraryItem> onTap;

  @override
  Widget build(BuildContext context) {
    if (items.isEmpty) {
      return SliverFillRemaining(
        hasScrollBody: false,
        child: _StateMessage(
          title: hasAnyHistory ? 'No matches' : 'No titles yet',
          subtitle: hasAnyHistory
              ? 'Try clearing a filter to see more titles.'
              : 'Your watch history will appear here once synced.',
        ),
      );
    }

    return SliverPadding(
      padding: const EdgeInsets.fromLTRB(20, 12, 20, 24),
      sliver: SliverGrid(
        gridDelegate: const SliverGridDelegateWithMaxCrossAxisExtent(
          maxCrossAxisExtent: 220,
          mainAxisExtent: 330,
          mainAxisSpacing: 14,
          crossAxisSpacing: 14,
        ),
        delegate: SliverChildBuilderDelegate((context, index) {
          final item = items[index];
          return _LibraryCard(item: item, onTap: () => onTap(item));
        }, childCount: items.length),
      ),
    );
  }
}

class _WatchlistSliver extends StatelessWidget {
  const _WatchlistSliver({
    required this.items,
    required this.onTap,
    required this.onRemove,
  });

  final List<LibraryWatchlistItem> items;
  final ValueChanged<LibraryWatchlistItem> onTap;
  final ValueChanged<LibraryWatchlistItem> onRemove;

  @override
  Widget build(BuildContext context) {
    if (items.isEmpty) {
      return const SliverFillRemaining(
        hasScrollBody: false,
        child: _StateMessage(
          title: 'Watchlist is empty',
          subtitle: 'Save titles from Discover and they will appear here.',
        ),
      );
    }

    return SliverPadding(
      padding: const EdgeInsets.fromLTRB(20, 12, 20, 24),
      sliver: SliverList.separated(
        itemBuilder: (context, index) {
          final item = items[index];
          return _WatchlistCard(
            item: item,
            onTap: () => onTap(item),
            onRemove: () => onRemove(item),
          );
        },
        separatorBuilder: (context, index) => const SizedBox(height: 12),
        itemCount: items.length,
      ),
    );
  }
}

class _LibraryCard extends StatelessWidget {
  const _LibraryCard({required this.item, required this.onTap});
  final LibraryItem item;
  final VoidCallback onTap;
  @override
  Widget build(BuildContext context) => InkWell(
    onTap: onTap,
    borderRadius: BorderRadius.circular(20),
    child: Ink(
      decoration: BoxDecoration(
        color: MiloColors.surfaceContainerLow,
        borderRadius: BorderRadius.circular(20),
        border: Border.all(
          color: MiloColors.outlineVariant.withValues(alpha: 0.2),
        ),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Expanded(
            child: ClipRRect(
              borderRadius: const BorderRadius.vertical(
                top: Radius.circular(20),
              ),
              child: AspectRatio(
                aspectRatio: 2 / 3,
                child: item.posterUrl == null
                    ? Container(
                        color: MiloColors.surfaceContainer,
                        child: const Icon(
                          Icons.local_movies_outlined,
                          color: MiloColors.onSurfaceVariant,
                          size: 40,
                        ),
                      )
                    : Image.network(
                        item.posterUrl!,
                        fit: BoxFit.cover,
                        errorBuilder: (context, error, stackTrace) => Container(
                          color: MiloColors.surfaceContainer,
                          child: const Icon(
                            Icons.broken_image_outlined,
                            color: MiloColors.onSurfaceVariant,
                          ),
                        ),
                      ),
              ),
            ),
          ),
          Padding(
            padding: const EdgeInsets.all(12),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  item.titleName,
                  maxLines: 2,
                  overflow: TextOverflow.ellipsis,
                  style: const TextStyle(
                    fontFamily: 'Inter',
                    fontSize: 14,
                    fontWeight: FontWeight.w600,
                    color: MiloColors.onSurface,
                  ),
                ),
                const SizedBox(height: 8),
                Wrap(
                  spacing: 6,
                  runSpacing: 6,
                  children: [
                    _Tag(item.statusLabel),
                    _Tag(
                      item.domain == LibraryContentDomain.anime
                          ? 'Anime'
                          : 'Western',
                    ),
                  ],
                ),
                const SizedBox(height: 10),
                Text(
                  item.progressLabel,
                  style: const TextStyle(
                    fontFamily: 'Inter',
                    fontSize: 12,
                    color: MiloColors.onSurfaceVariant,
                  ),
                ),
                if (item.ratingOutOfFive != null) ...[
                  const SizedBox(height: 6),
                  Text(
                    '★ ${item.ratingOutOfFive!.toStringAsFixed(1)} / 5',
                    style: const TextStyle(
                      fontFamily: 'Inter',
                      fontSize: 12,
                      color: MiloColors.primary,
                    ),
                  ),
                ],
              ],
            ),
          ),
        ],
      ),
    ),
  );
}

class _WatchlistCard extends StatelessWidget {
  const _WatchlistCard({
    required this.item,
    required this.onTap,
    required this.onRemove,
  });

  final LibraryWatchlistItem item;
  final VoidCallback onTap;
  final VoidCallback onRemove;

  @override
  Widget build(BuildContext context) => InkWell(
    onTap: onTap,
    borderRadius: BorderRadius.circular(22),
    child: Ink(
      decoration: BoxDecoration(
        color: MiloColors.surfaceContainerLow,
        borderRadius: BorderRadius.circular(22),
        border: Border.all(
          color: MiloColors.outlineVariant.withValues(alpha: 0.18),
        ),
      ),
      child: Padding(
        padding: const EdgeInsets.all(10),
        child: Row(
          children: [
            ClipRRect(
              borderRadius: BorderRadius.circular(16),
              child: SizedBox(
                width: 74,
                height: 108,
                child: item.posterUrl == null
                    ? Container(
                        color: MiloColors.surfaceContainer,
                        child: const Icon(
                          Icons.bookmark_added_outlined,
                          color: MiloColors.onSurfaceVariant,
                        ),
                      )
                    : Image.network(
                        item.posterUrl!,
                        fit: BoxFit.cover,
                        errorBuilder: (context, error, stackTrace) => Container(
                          color: MiloColors.surfaceContainer,
                          child: const Icon(
                            Icons.broken_image_outlined,
                            color: MiloColors.onSurfaceVariant,
                          ),
                        ),
                      ),
              ),
            ),
            const SizedBox(width: 14),
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(
                    item.titleName,
                    maxLines: 2,
                    overflow: TextOverflow.ellipsis,
                    style: const TextStyle(
                      fontFamily: 'Manrope',
                      fontSize: 16,
                      fontWeight: FontWeight.w700,
                      color: MiloColors.onSurface,
                    ),
                  ),
                  const SizedBox(height: 10),
                  Wrap(
                    spacing: 6,
                    runSpacing: 6,
                    children: [
                      _Tag(_readableWatchlistType(item.titleType)),
                      _Tag('Saved'),
                    ],
                  ),
                  if (item.notes != null && item.notes!.trim().isNotEmpty) ...[
                    const SizedBox(height: 10),
                    Text(
                      item.notes!,
                      maxLines: 2,
                      overflow: TextOverflow.ellipsis,
                      style: const TextStyle(
                        fontFamily: 'Inter',
                        fontSize: 12,
                        color: MiloColors.onSurfaceVariant,
                      ),
                    ),
                  ],
                ],
              ),
            ),
            const SizedBox(width: 8),
            IconButton(
              tooltip: 'Remove from Watchlist',
              onPressed: onRemove,
              icon: const Icon(Icons.close_rounded),
              color: MiloColors.onSurfaceVariant,
            ),
          ],
        ),
      ),
    ),
  );

  static String _readableWatchlistType(String titleType) {
    final lower = titleType.toLowerCase();
    if (lower.contains('anime')) return 'Anime';
    if (lower.contains('tv')) return 'TV';
    if (lower.contains('movie')) return 'Movie';
    return titleType.isEmpty ? 'Title' : titleType;
  }
}

class _Tag extends StatelessWidget {
  const _Tag(this.label);
  final String label;
  @override
  Widget build(BuildContext context) => Container(
    padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 4),
    decoration: BoxDecoration(
      color: MiloColors.surfaceContainer,
      borderRadius: BorderRadius.circular(999),
    ),
    child: Text(
      label,
      style: const TextStyle(
        fontFamily: 'Inter',
        fontSize: 11,
        color: MiloColors.onSurfaceVariant,
      ),
    ),
  );
}

class _StateMessage extends StatelessWidget {
  const _StateMessage({
    required this.title,
    required this.subtitle,
    this.actionLabel,
    this.onAction,
  });
  final String title, subtitle;
  final String? actionLabel;
  final VoidCallback? onAction;
  @override
  Widget build(BuildContext context) => Center(
    child: Padding(
      padding: const EdgeInsets.all(24),
      child: Column(
        mainAxisAlignment: MainAxisAlignment.center,
        children: [
          Text(
            title,
            textAlign: TextAlign.center,
            style: const TextStyle(
              fontFamily: 'Manrope',
              fontSize: 22,
              fontWeight: FontWeight.w700,
              color: MiloColors.onSurface,
            ),
          ),
          const SizedBox(height: 8),
          Text(
            subtitle,
            textAlign: TextAlign.center,
            style: const TextStyle(
              fontFamily: 'Inter',
              color: MiloColors.onSurfaceVariant,
            ),
          ),
          if (actionLabel != null && onAction != null) ...[
            const SizedBox(height: 16),
            ElevatedButton(onPressed: onAction, child: Text(actionLabel!)),
          ],
        ],
      ),
    ),
  );
}
