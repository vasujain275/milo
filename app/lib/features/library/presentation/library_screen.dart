import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';

import '../../../app/theme/colors.dart';
import '../../chat/controller/chat_controller.dart';
import '../controller/library_controller.dart';
import '../data/library_models.dart';
import '../../titles/presentation/title_popup_dialog.dart';
import '../../chat/models/chat_models.dart';

class LibraryScreen extends ConsumerWidget {
  const LibraryScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final state = ref.watch(libraryControllerProvider);
    final controller = ref.read(libraryControllerProvider.notifier);
    final items = controller.filteredItems;
    final hasVisibleItems = items.isNotEmpty;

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
              SliverToBoxAdapter(child: _Header(state: state)),
              SliverToBoxAdapter(
                child: _Filters(state: state, controller: controller),
              ),
              if (state.isStale)
                const SliverToBoxAdapter(
                  child: Padding(
                    padding: EdgeInsets.fromLTRB(20, 4, 20, 4),
                    child: _OfflineHint(),
                  ),
                ),
              if (state.isLoading && !hasVisibleItems)
                const SliverFillRemaining(
                  hasScrollBody: false,
                  child: Center(
                    child: CircularProgressIndicator(color: MiloColors.primary),
                  ),
                )
              else if (state.error != null && !hasVisibleItems)
                SliverFillRemaining(
                  hasScrollBody: false,
                  child: _StateMessage(
                    title: 'Couldn\'t load library',
                    subtitle: state.error!,
                    actionLabel: 'Retry',
                    onAction: controller.loadLibrary,
                  ),
                )
              else if (!hasVisibleItems)
                SliverFillRemaining(
                  hasScrollBody: false,
                  child: _StateMessage(
                    title: state.items.isEmpty ? 'No titles yet' : 'No matches',
                    subtitle: state.items.isEmpty
                        ? 'Your history will appear here once synced.'
                        : 'Try clearing a filter to see more titles.',
                  ),
                )
              else
                SliverPadding(
                  padding: const EdgeInsets.fromLTRB(20, 12, 20, 24),
                  sliver: SliverGrid(
                    gridDelegate:
                        const SliverGridDelegateWithMaxCrossAxisExtent(
                          maxCrossAxisExtent: 220,
                          mainAxisExtent: 330,
                          mainAxisSpacing: 14,
                          crossAxisSpacing: 14,
                        ),
                    delegate: SliverChildBuilderDelegate((context, index) {
                      final item = items[index];
                      return _LibraryCard(
                        item: item,
                        onTap: () => _showTitlePopup(context, ref, item),
                      );
                    }, childCount: items.length),
                  ),
                ),
            ],
          ),
        ),
      ),
    );
  }

  Future<void> _showTitlePopup(
    BuildContext context,
    WidgetRef ref,
    LibraryItem item,
  ) {
    return TitlePopupDialog.show(
      context: context,
      titleId: item.id,
      fallbackTitle: item.titleName,
      fallbackTitleType: item.domain == LibraryContentDomain.anime
          ? 'ANIME'
          : 'MOVIE',
      fallbackPosterUrl: item.posterUrl,
      fallbackYear: null,
      // Library items reuse the same detail sheet, but action availability is
      // intentionally left empty until the backend exposes library-specific intents.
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
        // Close the sheet first so the chat route becomes the visible target.
        Navigator.of(context).pop();
        context.go('/home/chat');
      },
    );
  }
}

class _Header extends StatelessWidget {
  const _Header({required this.state});
  final LibraryState state;
  @override
  Widget build(BuildContext context) => Padding(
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
          '${state.items.length} titles',
          style: const TextStyle(
            fontFamily: 'Inter',
            color: MiloColors.onSurfaceVariant,
          ),
        ),
      ],
    ),
  );
}

class _Filters extends StatelessWidget {
  const _Filters({required this.state, required this.controller});
  final LibraryState state;
  final LibraryController controller;
  @override
  Widget build(BuildContext context) => Padding(
    padding: const EdgeInsets.fromLTRB(20, 20, 20, 8),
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
