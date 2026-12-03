import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../../instance/controller/instance_controller.dart';
import '../data/catalog_repository.dart';
import 'cinematic_artwork.dart';
import 'title_details_screen.dart';

Future<void> openCatalogPreview(
  BuildContext context, {
  required CatalogTitle summary,
  String? reason,
}) => showGeneralDialog<void>(
  context: context,
  barrierDismissible: true,
  barrierLabel: MaterialLocalizations.of(context).modalBarrierDismissLabel,
  barrierColor: Colors.black.withValues(alpha: .72),
  transitionDuration: MediaQuery.disableAnimationsOf(context)
      ? Duration.zero
      : const Duration(milliseconds: 220),
  pageBuilder: (_, _, _) => _CatalogPreview(summary: summary, reason: reason),
  transitionBuilder: (_, animation, _, child) =>
      FadeTransition(opacity: animation, child: child),
);

class _CatalogPreview extends ConsumerStatefulWidget {
  const _CatalogPreview({required this.summary, this.reason});

  final CatalogTitle summary;
  final String? reason;

  @override
  ConsumerState<_CatalogPreview> createState() => _CatalogPreviewState();
}

class _CatalogPreviewState extends ConsumerState<_CatalogPreview> {
  late final Object? _session;
  bool _expanded = false;
  double _dragDistance = 0;

  @override
  void initState() {
    super.initState();
    _session = ref.read(instanceControllerProvider).verifiedSession;
  }

  void _expand() => setState(() => _expanded = true);

  @override
  Widget build(BuildContext context) {
    final session = ref.watch(
      instanceControllerProvider.select((state) => state.verifiedSession),
    );
    if (_session != session) return const SizedBox.shrink();

    final theme = Theme.of(context);
    final summary = widget.summary;
    final reason = widget.reason?.trim();
    return AnimatedSwitcher(
      duration: MediaQuery.disableAnimationsOf(context)
          ? Duration.zero
          : const Duration(milliseconds: 300),
      switchInCurve: Curves.easeOutCubic,
      switchOutCurve: Curves.easeIn,
      transitionBuilder: (child, animation) => FadeTransition(
        opacity: animation,
        child: child is TitleDetailsScreen
            ? SlideTransition(
                position: Tween<Offset>(
                  begin: const Offset(0, .14),
                  end: Offset.zero,
                ).animate(animation),
                child: child,
              )
            : child,
      ),
      child: _expanded
          ? TitleDetailsScreen(titleKey: summary.key, summary: summary)
          : SafeArea(
              child: Center(
                child: Padding(
                  padding: const EdgeInsets.all(22),
                  child: ConstrainedBox(
                    constraints: const BoxConstraints(maxWidth: 360),
                    child: Material(
                      color: theme.colorScheme.surfaceContainerLow,
                      clipBehavior: Clip.antiAlias,
                      shape: RoundedRectangleBorder(
                        borderRadius: BorderRadius.circular(28),
                        side: BorderSide(
                          color: theme.colorScheme.outlineVariant,
                        ),
                      ),
                      child: SingleChildScrollView(
                        padding: const EdgeInsets.all(14),
                        child: Column(
                          mainAxisSize: MainAxisSize.min,
                          children: [
                            Stack(
                              children: [
                                Semantics(
                                  label: 'Open title details',
                                  button: true,
                                  child: GestureDetector(
                                    behavior: HitTestBehavior.opaque,
                                    onTap: _expand,
                                    onVerticalDragStart: (_) =>
                                        _dragDistance = 0,
                                    onVerticalDragUpdate: (details) =>
                                        _dragDistance +=
                                            details.primaryDelta ?? 0,
                                    onVerticalDragEnd: (details) {
                                      if (_dragDistance < -30 ||
                                          (details.primaryVelocity ?? 0) <
                                              -300) {
                                        _expand();
                                      }
                                    },
                                    child: CinematicArtwork(
                                      height: 214,
                                      posterUrl: summary.poster,
                                      icon: catalogMediaIcon(summary.key.type),
                                    ),
                                  ),
                                ),
                                const Positioned(
                                  right: 4,
                                  top: 4,
                                  child: CloseButton(),
                                ),
                              ],
                            ),
                            const SizedBox(height: 16),
                            Text(
                              summary.title,
                              textAlign: TextAlign.center,
                              style: theme.textTheme.headlineSmall?.copyWith(
                                fontWeight: FontWeight.w700,
                              ),
                            ),
                            const SizedBox(height: 4),
                            Text(
                              catalogTitleIdentity(summary, includeId: false),
                              textAlign: TextAlign.center,
                              style: theme.textTheme.bodyMedium?.copyWith(
                                color: theme.colorScheme.onSurfaceVariant,
                              ),
                            ),
                            if (reason != null && reason.isNotEmpty) ...[
                              const SizedBox(height: 12),
                              Text(
                                reason,
                                textAlign: TextAlign.center,
                                style: theme.textTheme.bodyMedium,
                              ),
                            ],
                            const SizedBox(height: 10),
                            TextButton.icon(
                              key: const ValueKey('catalog-expand-details'),
                              onPressed: _expand,
                              icon: const Icon(Icons.keyboard_arrow_up_rounded),
                              label: const Text('Title details'),
                            ),
                          ],
                        ),
                      ),
                    ),
                  ),
                ),
              ),
            ),
    );
  }
}
