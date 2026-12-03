import 'package:dio/dio.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../../../app/theme/colors.dart';
import '../../instance/controller/instance_controller.dart';
import '../data/catalog_repository.dart';
import 'catalog_retry_button.dart';

class TitleSearchScreen extends ConsumerWidget {
  const TitleSearchScreen({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final session = ref.watch(
      instanceControllerProvider.select((state) => state.verifiedSession),
    );
    return Scaffold(
      appBar: AppBar(title: const Text('Search SIMKL')),
      body: session == null
          ? null
          : _TitleSearch(key: ObjectKey(session), session: session),
    );
  }
}

class _TitleSearch extends ConsumerStatefulWidget {
  const _TitleSearch({required super.key, required this.session});

  final Object session;

  @override
  ConsumerState<_TitleSearch> createState() => _TitleSearchState();
}

class _TitleSearchState extends ConsumerState<_TitleSearch> {
  String _query = '';
  int _page = 1;
  CancelToken _cancel = CancelToken();

  void _search(String query, int page) {
    _cancel.cancel();
    setState(() {
      _query = query;
      _page = page;
      _cancel = CancelToken();
    });
  }

  @override
  void dispose() {
    _cancel.cancel();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final query = _query.trim();
    final validation = catalogQueryValidation(query);
    final provider = catalogSearchProvider((
      session: widget.session,
      query: query,
      cancel: _cancel,
      page: _page,
    ));
    final results = validation == null ? ref.watch(provider) : null;

    return SafeArea(
      child: Align(
        alignment: Alignment.topCenter,
        child: ConstrainedBox(
          constraints: const BoxConstraints(maxWidth: 720),
          child: Column(
            children: [
              Padding(
                padding: const EdgeInsets.fromLTRB(16, 10, 16, 12),
                child: TextField(
                  textInputAction: TextInputAction.search,
                  onChanged: (value) {
                    final trimmed = value.trim();
                    if (trimmed != _query) _search(trimmed, 1);
                  },
                  decoration: InputDecoration(
                    labelText: 'Title',
                    hintText: 'Movies, shows, anime',
                    prefixIcon: Icon(Icons.search),
                    filled: true,
                    fillColor: MiloColors.surfaceContainerLow,
                    border: OutlineInputBorder(
                      borderRadius: BorderRadius.circular(18),
                      borderSide: BorderSide.none,
                    ),
                    enabledBorder: OutlineInputBorder(
                      borderRadius: BorderRadius.circular(18),
                      borderSide: const BorderSide(
                        color: MiloColors.outlineVariant,
                      ),
                    ),
                    focusedBorder: OutlineInputBorder(
                      borderRadius: BorderRadius.circular(18),
                      borderSide: const BorderSide(color: MiloColors.primary),
                    ),
                  ),
                ),
              ),
              Expanded(
                child: results == null
                    ? _SearchMessage(message: validation!)
                    : results.when(
                        skipLoadingOnRefresh: false,
                        loading: () => const Center(
                          child: CircularProgressIndicator(
                            semanticsLabel: 'Searching SIMKL',
                          ),
                        ),
                        error: (failure, _) => _SearchMessage(
                          message: catalogFailureMessage(failure),
                          retryAt: failure is CatalogFailure
                              ? failure.retryAt
                              : null,
                          onRetry: () => _search(query, _page),
                        ),
                        data: (page) => page.items.isEmpty && _page == 1
                            ? const _SearchMessage(message: 'No titles found.')
                            : ListView.builder(
                                padding: const EdgeInsets.fromLTRB(
                                  16,
                                  0,
                                  16,
                                  24,
                                ),
                                keyboardDismissBehavior:
                                    ScrollViewKeyboardDismissBehavior.onDrag,
                                itemCount: page.items.length + 1,
                                itemBuilder: (context, index) {
                                  if (index == page.items.length) {
                                    return Wrap(
                                      spacing: 8,
                                      children: [
                                        if (_page > 1)
                                          OutlinedButton(
                                            onPressed: () =>
                                                _search(query, _page - 1),
                                            child: const Text('Previous page'),
                                          ),
                                        if (page.hasMore &&
                                            _page < catalogMaximumPage)
                                          OutlinedButton(
                                            onPressed: () =>
                                                _search(query, _page + 1),
                                            child: const Text('Next page'),
                                          ),
                                      ],
                                    );
                                  }
                                  final item = page.items[index];
                                  final media = switch (item.key.type) {
                                    CatalogMedia.movie => (
                                      Icons.movie_outlined,
                                      'MOVIE',
                                    ),
                                    CatalogMedia.show => (
                                      Icons.tv_outlined,
                                      'TV SHOW',
                                    ),
                                    CatalogMedia.anime => (
                                      Icons.animation_outlined,
                                      'ANIME',
                                    ),
                                  };
                                  final placeholder = Icon(
                                    media.$1,
                                    color: MiloColors.primary,
                                    size: 21,
                                  );
                                  return Padding(
                                    padding: const EdgeInsets.only(bottom: 4),
                                    child: Material(
                                      color: MiloColors.surfaceContainerLow,
                                      borderRadius: BorderRadius.circular(16),
                                      child: InkWell(
                                        borderRadius: BorderRadius.circular(16),
                                        onTap: () {
                                          FocusScope.of(context).unfocus();
                                          context.pushNamed(
                                            'title-details',
                                            pathParameters: {
                                              'type': item.key.type.name,
                                              'id': item.key.id,
                                            },
                                          );
                                        },
                                        child: Padding(
                                          padding: const EdgeInsets.symmetric(
                                            horizontal: 14,
                                            vertical: 12,
                                          ),
                                          child: Row(
                                            children: [
                                              Container(
                                                width: 42,
                                                height: 55,
                                                decoration: BoxDecoration(
                                                  color: MiloColors
                                                      .surfaceContainerHighest,
                                                  borderRadius:
                                                      BorderRadius.circular(12),
                                                ),
                                                clipBehavior: Clip.antiAlias,
                                                child: item.poster == null
                                                    ? placeholder
                                                    : Image.network(
                                                        item.poster!,
                                                        fit: BoxFit.cover,
                                                        alignment:
                                                            Alignment.topCenter,
                                                        excludeFromSemantics:
                                                            true,
                                                        errorBuilder: (
                                                          _,
                                                          _,
                                                          _,
                                                        ) => placeholder,
                                                      ),
                                              ),
                                              const SizedBox(width: 12),
                                              Expanded(
                                                child: Column(
                                                  crossAxisAlignment:
                                                      CrossAxisAlignment.start,
                                                  children: [
                                                    Text(
                                                      media.$2,
                                                      style: Theme.of(context)
                                                          .textTheme
                                                          .labelSmall
                                                          ?.copyWith(
                                                            color: MiloColors
                                                                .primary,
                                                            letterSpacing: 1,
                                                            fontWeight:
                                                                FontWeight.w700,
                                                          ),
                                                    ),
                                                    const SizedBox(height: 2),
                                                    Text(
                                                      item.title,
                                                      maxLines: 1,
                                                      overflow:
                                                          TextOverflow.ellipsis,
                                                      style: Theme.of(context)
                                                          .textTheme
                                                          .titleSmall,
                                                    ),
                                                    Text(
                                                      catalogTitleIdentity(
                                                        item,
                                                      ),
                                                      maxLines: 1,
                                                      overflow:
                                                          TextOverflow.ellipsis,
                                                      style: Theme.of(context)
                                                          .textTheme
                                                          .bodySmall
                                                          ?.copyWith(
                                                            color: MiloColors
                                                                .onSurfaceVariant,
                                                          ),
                                                    ),
                                                  ],
                                                ),
                                              ),
                                              const SizedBox(width: 8),
                                              const Icon(
                                                Icons.arrow_forward_ios_rounded,
                                                size: 14,
                                                color:
                                                    MiloColors.onSurfaceVariant,
                                              ),
                                            ],
                                          ),
                                        ),
                                      ),
                                    ),
                                  );
                                },
                              ),
                      ),
              ),
            ],
          ),
        ),
      ),
    );
  }
}

class _SearchMessage extends StatelessWidget {
  const _SearchMessage({required this.message, this.onRetry, this.retryAt});

  final String message;
  final VoidCallback? onRetry;
  final DateTime? retryAt;

  @override
  Widget build(BuildContext context) => ListView(
    padding: const EdgeInsets.fromLTRB(24, 16, 24, 24),
    children: [
      Semantics(liveRegion: true, child: Text(message)),
      if (onRetry != null)
        Align(
          alignment: Alignment.centerLeft,
          child: CatalogRetryButton(
            label: 'Try again',
            onPressed: onRetry!,
            retryAt: retryAt,
          ),
        ),
    ],
  );
}
