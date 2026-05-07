import 'package:flutter/material.dart';
import 'package:go_router/go_router.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'connection_indicator.dart';
import '../theme/colors.dart';
import 'milo_top_bar.dart';
import 'milo_bottom_nav.dart';

/// Main app shell containing top bar, content area, and bottom navigation.
///
/// This widget wraps all main tab screens and provides consistent
/// navigation chrome. Uses [StatefulNavigationShell] to preserve
/// tab state across navigation.
class MainShell extends ConsumerStatefulWidget {
  const MainShell({super.key, required this.navigationShell});

  /// The navigation shell provided by go_router's StatefulShellRoute
  final StatefulNavigationShell navigationShell;

  @override
  ConsumerState<MainShell> createState() => _MainShellState();
}

class _MainShellState extends ConsumerState<MainShell> {
  bool _hasShownOfflineBanner = false;

  @override
  Widget build(BuildContext context) {
    ref.listen(connectionStatusProvider, (previous, current) {
      final isOffline =
          current == ConnectionStatus.disconnected ||
          current == ConnectionStatus.error;
      if (isOffline && !_hasShownOfflineBanner) {
        _hasShownOfflineBanner = true;
        ScaffoldMessenger.of(context).showSnackBar(
          const SnackBar(
            content: Text('You are offline. Showing cached content.'),
            backgroundColor: MiloColors.error,
            duration: Duration(seconds: 4),
          ),
        );
      }
    });

    return Scaffold(
      backgroundColor: MiloColors.surface,
      extendBodyBehindAppBar: false,
      resizeToAvoidBottomInset: false,
      body: Column(
        children: [
          const MiloTopBar(),
          Expanded(
            child: MediaQuery.removePadding(
              context: context,
              removeTop: true,
              child: widget.navigationShell,
            ),
          ),
        ],
      ),
      bottomNavigationBar: MiloBottomNav(
        currentIndex: widget.navigationShell.currentIndex,
        onTap: (index) => _handleTabTap(index),
      ),
    );
  }

  /// Handle tab tap with scroll-to-top on re-tap
  void _handleTabTap(int index) {
    widget.navigationShell.goBranch(
      index,
      initialLocation: index == widget.navigationShell.currentIndex,
    );
  }
}
