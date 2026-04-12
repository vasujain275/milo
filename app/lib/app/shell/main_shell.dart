import 'package:flutter/material.dart';
import 'package:go_router/go_router.dart';
import '../theme/colors.dart';
import 'milo_top_bar.dart';
import 'milo_bottom_nav.dart';

/// Main app shell containing top bar, content area, and bottom navigation.
///
/// This widget wraps all main tab screens and provides consistent
/// navigation chrome. Uses [StatefulNavigationShell] to preserve
/// tab state across navigation.
class MainShell extends StatelessWidget {
  const MainShell({super.key, required this.navigationShell});

  /// The navigation shell provided by go_router's StatefulShellRoute
  final StatefulNavigationShell navigationShell;

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      backgroundColor: MiloColors.surface,
      extendBody: true,
      extendBodyBehindAppBar: false,
      resizeToAvoidBottomInset: false,
      body: Column(
        children: [
          const MiloTopBar(),
          Expanded(
            child: MediaQuery.removePadding(
              context: context,
              removeTop: true,
              child: navigationShell,
            ),
          ),
        ],
      ),
      bottomNavigationBar: MiloBottomNav(
        currentIndex: navigationShell.currentIndex,
        onTap: (index) => _handleTabTap(index),
      ),
    );
  }

  /// Handle tab tap with scroll-to-top on re-tap
  void _handleTabTap(int index) {
    navigationShell.goBranch(
      index,
      initialLocation: index == navigationShell.currentIndex,
    );
  }
}
