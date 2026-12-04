import 'dart:ui';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../../instance/controller/instance_controller.dart';
import '../data/catalog_repository.dart';
import '../data/watchlist_operations.dart';
import 'cinematic_artwork.dart';
import 'title_details_screen.dart';

Future<void> openCatalogPreview(
  BuildContext context, {
  required CatalogTitle summary,
  String? reason,
  bool loadMetadata = false,
}) => showGeneralDialog<void>(
  context: context,
  barrierDismissible: true,
  barrierLabel: MaterialLocalizations.of(context).modalBarrierDismissLabel,
  barrierColor: Colors.black.withValues(alpha: .62),
  transitionDuration: MediaQuery.disableAnimationsOf(context)
      ? Duration.zero
      : const Duration(milliseconds: 220),
  pageBuilder: (_, _, _) => BackdropFilter(
    filter: ImageFilter.blur(sigmaX: 6, sigmaY: 6),
    child: _CatalogPreview(
      summary: summary,
      reason: reason,
      loadMetadata: loadMetadata,
    ),
  ),
  transitionBuilder: (_, animation, _, child) {
    final entrance = animation.drive(CurveTween(curve: Curves.easeOutCubic));
    return FadeTransition(
      opacity: entrance,
      child: ScaleTransition(
        scale: entrance.drive(Tween<double>(begin: .98, end: 1)),
        child: child,
      ),
    );
  },
);

class _CatalogPreview extends ConsumerStatefulWidget {
  const _CatalogPreview({
    required this.summary,
    required this.reason,
    required this.loadMetadata,
  });

  final CatalogTitle summary;
  final String? reason;
  final bool loadMetadata;

  @override
  ConsumerState<_CatalogPreview> createState() => _CatalogPreviewState();
}

class _CatalogPreviewState extends ConsumerState<_CatalogPreview>
    with SingleTickerProviderStateMixin {
  late final Object? _session;
  late final _motion = AnimationController(
    vsync: this,
    duration: const Duration(milliseconds: 300),
  );
  final _detailsScroll = ScrollController();
  bool _expanded = false;
  bool _openedDetails = false;
  double _compactDrag = 0;
  int? _collapsePointer;
  Offset? _collapseStart;
  double _collapseDrag = 0;

  @override
  void initState() {
    super.initState();
    _session = ref.read(instanceControllerProvider).verifiedSession;
  }

  @override
  void dispose() {
    _motion.dispose();
    _detailsScroll.dispose();
    super.dispose();
  }

  void _animateTo(double target) {
    if (MediaQuery.disableAnimationsOf(context)) {
      _motion.value = target;
    } else {
      _motion.animateTo(target, curve: Curves.easeOutCubic);
    }
  }

  void _setExpanded(bool expanded) {
    setState(() {
      _expanded = expanded;
      _openedDetails = _openedDetails || expanded;
      _compactDrag = 0;
    });
    _animateTo(expanded ? 1 : 0);
  }

  @override
  Widget build(BuildContext context) {
    final session = ref.watch(
      instanceControllerProvider.select((state) => state.verifiedSession),
    );
    if (_session != session) return const SizedBox.shrink();

    final summary = widget.summary;
    final details = session != null && widget.loadMetadata
        ? ref
              .watch(
                catalogDetailsProvider((session: session, title: summary.key)),
              )
              .valueOrNull
        : null;
    final compact = _buildCompact(context, details);
    final expanded = _openedDetails
        ? Listener(
            // A pull beginning at the top shrinks the card. The list
            // keeps its normal scroll gesture when it is farther down.
            onPointerDown: (event) {
              if (_collapsePointer != null ||
                  (_detailsScroll.hasClients &&
                      _detailsScroll.offset >
                          _detailsScroll.position.minScrollExtent)) {
                return;
              }
              _collapsePointer = event.pointer;
              _collapseStart = event.position;
            },
            onPointerMove: (event) {
              if (event.pointer != _collapsePointer) return;
              final movement = event.position - _collapseStart!;
              _collapseDrag =
                  movement.dy > movement.dx.abs() && movement.dy > 12
                  ? movement.dy - 12
                  : 0;
              if (!MediaQuery.disableAnimationsOf(context)) {
                _motion.value = (1 - _collapseDrag / 480).clamp(.55, 1);
              }
            },
            onPointerUp: (event) => _finishCollapse(event.pointer),
            onPointerCancel: (event) =>
                _finishCollapse(event.pointer, canceled: true),
            child: TitleDetailsScreen(
              titleKey: summary.key,
              summary: summary,
              scrollController: _detailsScroll,
              onCollapse: () => _setExpanded(false),
            ),
          )
        : null;

    return AnimatedBuilder(
      animation: _motion,
      builder: (context, _) {
        final progress = _motion.value;
        return Stack(
          fit: StackFit.expand,
          children: [
            if (progress < 1)
              IgnorePointer(
                ignoring: _expanded,
                child: ExcludeSemantics(
                  excluding: _expanded,
                  child: Opacity(
                    opacity: 1 - progress,
                    child: Transform.translate(
                      offset: Offset(0, -56 * progress),
                      child: compact,
                    ),
                  ),
                ),
              ),
            if (expanded != null)
              Visibility(
                maintainState: true,
                visible: progress > 0,
                child: IgnorePointer(
                  ignoring: !_expanded,
                  child: ExcludeSemantics(
                    excluding: !_expanded,
                    child: Opacity(
                      opacity: (progress * 1.4).clamp(0, 1),
                      child: Transform.translate(
                        offset: Offset(
                          0,
                          MediaQuery.sizeOf(context).height *
                              .33 *
                              (1 - progress),
                        ),
                        child: expanded,
                      ),
                    ),
                  ),
                ),
              ),
          ],
        );
      },
    );
  }

  void _finishCollapse(int pointer, {bool canceled = false}) {
    if (pointer != _collapsePointer) return;
    final collapse = !canceled && _collapseDrag >= 48;
    _collapsePointer = null;
    _collapseStart = null;
    _collapseDrag = 0;
    if (collapse) {
      _setExpanded(false);
    } else {
      _animateTo(1);
    }
  }

  Widget _buildCompact(BuildContext context, CatalogDetails? details) {
    final theme = Theme.of(context);
    final summary = widget.summary;
    final title = details?.title ?? summary;
    final reason = widget.reason?.trim();
    final rating = details?.rating;
    final metadata = theme.textTheme.bodyMedium?.copyWith(
      color: theme.colorScheme.onSurfaceVariant,
    );

    return SafeArea(
      child: Center(
        child: Padding(
          padding: const EdgeInsets.all(22),
          child: ConstrainedBox(
            constraints: const BoxConstraints(maxWidth: 360),
            child: Transform.translate(
              offset: Offset(
                0,
                MediaQuery.disableAnimationsOf(context) ? 0 : _compactDrag * .3,
              ),
              child: GestureDetector(
                behavior: HitTestBehavior.opaque,
                onVerticalDragStart: (_) => _compactDrag = 0,
                onVerticalDragUpdate: (details) => setState(() {
                  _compactDrag += details.primaryDelta ?? 0;
                }),
                onVerticalDragCancel: () => setState(() => _compactDrag = 0),
                onVerticalDragEnd: (details) {
                  final velocity = details.primaryVelocity ?? 0;
                  if (_compactDrag < -40 || velocity < -350) {
                    _setExpanded(true);
                  } else if (_compactDrag > 85 || velocity > 550) {
                    Navigator.of(context).pop();
                  } else {
                    setState(() => _compactDrag = 0);
                  }
                },
                child: Material(
                  color: theme.colorScheme.surfaceContainerLow,
                  clipBehavior: Clip.antiAlias,
                  shape: RoundedRectangleBorder(
                    borderRadius: BorderRadius.circular(30),
                    side: BorderSide(color: theme.colorScheme.outlineVariant),
                  ),
                  child: SingleChildScrollView(
                    padding: const EdgeInsets.fromLTRB(14, 14, 14, 10),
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
                                onTap: () => _setExpanded(true),
                                child: CinematicArtwork(
                                  height: 174,
                                  posterUrl: title.poster ?? summary.poster,
                                  icon: catalogMediaIcon(summary.key.type),
                                  compact: true,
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
                          title.title,
                          textAlign: TextAlign.center,
                          style: theme.textTheme.headlineSmall?.copyWith(
                            fontWeight: FontWeight.w700,
                          ),
                        ),
                        const SizedBox(height: 6),
                        Wrap(
                          alignment: WrapAlignment.center,
                          crossAxisAlignment: WrapCrossAlignment.center,
                          spacing: 12,
                          runSpacing: 4,
                          children: [
                            Text(
                              catalogTitleIdentity((
                                key: title.key,
                                title: title.title,
                                year: title.year ?? summary.year,
                                status: title.status,
                                poster: title.poster,
                              ), includeId: false),
                              textAlign: TextAlign.center,
                              style: metadata,
                            ),
                            if (rating != null)
                              Row(
                                mainAxisSize: MainAxisSize.min,
                                children: [
                                  Icon(
                                    Icons.star_rounded,
                                    size: 16,
                                    color: theme.colorScheme.primary,
                                  ),
                                  const SizedBox(width: 4),
                                  Text(
                                    '${rating.toStringAsFixed(1)} / 10',
                                    style: metadata,
                                    semanticsLabel:
                                        'SIMKL rating ${rating.toStringAsFixed(1)} out of 10',
                                  ),
                                ],
                              ),
                          ],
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
                          onPressed: () => _setExpanded(true),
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
      ),
    );
  }
}
