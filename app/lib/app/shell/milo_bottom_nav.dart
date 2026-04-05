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
      padding: EdgeInsets.only(bottom: bottomPadding),
      child: ClipRect(
        child: BackdropFilter(
          filter: ImageFilter.blur(sigmaX: blurSigma, sigmaY: blurSigma),
          child: Container(
            height: barHeight,
            decoration: BoxDecoration(
              color: MiloColors.surfaceContainerLow.withValues(alpha: 0.70),
              border: Border(
                top: BorderSide(
                  color: MiloColors.outlineVariant.withValues(alpha: 0.12),
                  width: 1,
                ),
              ),
            ),
            child: Row(
              children: [
                for (int i = 0; i < kNavTabs.length; i++)
                  Expanded(
                    child: _NavItem(
                      tab: kNavTabs[i],
                      isSelected: i == currentIndex,
                      onTap: () => onTap(i),
                    ),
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
    return Semantics(
      label: '${tab.label} tab${isSelected ? ", selected" : ""}',
      button: true,
      selected: isSelected,
      child: GestureDetector(
        onTap: onTap,
        behavior: HitTestBehavior.opaque,
        child: Center(
          child: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              _AnimatedIcon(
                regularIcon: tab.regularIcon,
                duotoneIcon: tab.duotoneIcon,
                isSelected: isSelected,
              ),
              const SizedBox(height: 4),
              _Label(text: tab.label, isSelected: isSelected),
            ],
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

class _Label extends StatelessWidget {
  const _Label({required this.text, required this.isSelected});

  final String text;
  final bool isSelected;

  @override
  Widget build(BuildContext context) {
    final color = isSelected
        ? MiloColors.primary
        : MiloColors.onSurfaceVariant.withValues(alpha: 0.5);

    return AnimatedDefaultTextStyle(
      duration: const Duration(milliseconds: 250),
      style: TextStyle(
        fontFamily: 'Inter',
        fontSize: 12,
        fontWeight: FontWeight.w500,
        letterSpacing: 0.24,
        color: color,
      ),
      child: Text(text),
    );
  }
}
