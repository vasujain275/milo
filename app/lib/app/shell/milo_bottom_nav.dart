import 'dart:ui';
import 'package:flutter/material.dart';
import 'package:phosphor_flutter/phosphor_flutter.dart';
import '../theme/colors.dart';

/// Tab configuration
class NavTab {
  const NavTab({
    required this.label,
    required this.regularIcon,
    required this.duotoneIcon,
  });

  final String label;
  final PhosphorIconData regularIcon;
  final PhosphorIconData duotoneIcon;
}

const kNavTabs = [
  NavTab(
    label: 'Discover',
    regularIcon: PhosphorIconsRegular.compass,
    duotoneIcon: PhosphorIconsDuotone.compass,
  ),
  NavTab(
    label: 'Chat',
    regularIcon: PhosphorIconsRegular.chatCircle,
    duotoneIcon: PhosphorIconsDuotone.chatCircle,
  ),
  NavTab(
    label: 'Library',
    regularIcon: PhosphorIconsRegular.books,
    duotoneIcon: PhosphorIconsDuotone.books,
  ),
  NavTab(
    label: 'Profile',
    regularIcon: PhosphorIconsRegular.userCircle,
    duotoneIcon: PhosphorIconsDuotone.userCircle,
  ),
];

const kDefaultTabIndex = 1;

/// Glassmorphic bottom navigation bar for main app tabs.
class MiloBottomNav extends StatelessWidget {
  const MiloBottomNav({
    super.key,
    required this.currentIndex,
    required this.onTap,
  });

  final int currentIndex;
  final ValueChanged<int> onTap;

  static const double barHeight = 72.0;
  static const double blurSigma = 18.0;

  @override
  Widget build(BuildContext context) {
    final bottomPadding = MediaQuery.paddingOf(context).bottom;

    return Padding(
      padding: EdgeInsets.only(
        bottom: bottomPadding == 0 ? 24.0 : bottomPadding + 12.0,
        left: 24.0,
        right: 24.0,
      ),
      child: ClipRRect(
        borderRadius: BorderRadius.circular(36.0),
        child: BackdropFilter(
          filter: ImageFilter.blur(sigmaX: blurSigma, sigmaY: blurSigma),
          child: Container(
            height: barHeight,
            decoration: BoxDecoration(
              color: MiloColors.surfaceContainerLow.withValues(alpha: 0.70),
              border: Border.all(
                color: MiloColors.outlineVariant.withValues(alpha: 0.12),
                width: 1,
              ),
              borderRadius: BorderRadius.circular(36.0),
            ),
            child: Row(
              mainAxisAlignment: MainAxisAlignment.spaceEvenly,
              children: [
                for (int i = 0; i < kNavTabs.length; i++)
                  _NavItem(
                    tab: kNavTabs[i],
                    isSelected: i == currentIndex,
                    onTap: () => onTap(i),
                  ),
              ],
            ),
          ),
        ),
      ),
    );
  }
}

class _NavItem extends StatelessWidget {
  const _NavItem({
    required this.tab,
    required this.isSelected,
    required this.onTap,
  });

  final NavTab tab;
  final bool isSelected;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    return Tooltip(
      message: tab.label,
      preferBelow: false,
      child: Semantics(
        label: '${tab.label} tab${isSelected ? ", selected" : ""}',
        button: true,
        selected: isSelected,
        child: GestureDetector(
          onTap: onTap,
          behavior: HitTestBehavior.opaque,
          child: Padding(
            padding: const EdgeInsets.symmetric(
              horizontal: 16.0,
              vertical: 12.0,
            ),
            child: _AnimatedIcon(
              regularIcon: tab.regularIcon,
              duotoneIcon: tab.duotoneIcon,
              isSelected: isSelected,
            ),
          ),
        ),
      ),
    );
  }
}

class _AnimatedIcon extends StatelessWidget {
  const _AnimatedIcon({
    required this.regularIcon,
    required this.duotoneIcon,
    required this.isSelected,
  });

  final PhosphorIconData regularIcon;
  final PhosphorIconData duotoneIcon;
  final bool isSelected;

  @override
  Widget build(BuildContext context) {
    final icon = isSelected ? duotoneIcon : regularIcon;
    final color = isSelected
        ? MiloColors.primary
        : MiloColors.onSurfaceVariant.withValues(alpha: 0.6);

    return AnimatedSwitcher(
      duration: const Duration(milliseconds: 250),
      child: PhosphorIcon(
        icon,
        key: ValueKey(isSelected),
        size: 26,
        color: color,
      ),
    );
  }
}
