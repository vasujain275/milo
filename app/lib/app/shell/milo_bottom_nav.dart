import 'dart:ui';

import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../theme/colors.dart';

/// Tab configuration
class NavTab {
  const NavTab({
    required this.label,
    required this.regularIcon,
    required this.duotoneIcon,
    required this.tintIcon,
  });

  final String label;
  final IconData regularIcon;
  final IconData duotoneIcon;
  final IconData tintIcon;
}

const kNavTabs = [
  NavTab(
    label: 'Discovery',
    regularIcon: IconData(0xe1c8, fontFamily: "Phosphor-Regular"),
    tintIcon: IconData(0xe1c8, fontFamily: "Phosphor-Duotone"),
    duotoneIcon: IconData(0xe1c9, fontFamily: "Phosphor-Duotone"),
  ),
  NavTab(
    label: 'Conversations',
    regularIcon: IconData(0xe168, fontFamily: "Phosphor-Regular"),
    tintIcon: IconData(0xe168, fontFamily: "Phosphor-Duotone"),
    duotoneIcon: IconData(0xe169, fontFamily: "Phosphor-Duotone"),
  ),
  NavTab(
    label: 'Library',
    regularIcon: IconData(0xe758, fontFamily: "Phosphor-Regular"),
    tintIcon: IconData(0xe758, fontFamily: "Phosphor-Duotone"),
    duotoneIcon: IconData(0xe759, fontFamily: "Phosphor-Duotone"),
  ),
  NavTab(
    label: 'Profile',
    regularIcon: IconData(0xe4c4, fontFamily: "Phosphor-Regular"),
    tintIcon: IconData(0xe4c4, fontFamily: "Phosphor-Duotone"),
    duotoneIcon: IconData(0xe4c5, fontFamily: "Phosphor-Duotone"),
  ),
];

/// Docked bottom navigation bar for main app tabs.
class MiloBottomNav extends StatelessWidget {
  const MiloBottomNav({super.key, required this.currentIndex});

  final int currentIndex;
  static const _locations = [
    '/library/discovery',
    '/library/conversation',
    '/library',
    '/profile',
  ];

  static const double barHeight = 60.0;
  static const double blurSigma = 18.0;

  @override
  Widget build(BuildContext context) {
    final bottomPadding = MediaQuery.paddingOf(context).bottom;

    return ClipRect(
      child: BackdropFilter(
        filter: ImageFilter.blur(sigmaX: blurSigma, sigmaY: blurSigma),
        child: Container(
          decoration: BoxDecoration(
            color: MiloColors.surfaceContainerLow.withValues(alpha: 0.90),
            border: Border(
              top: BorderSide(
                color: MiloColors.outlineVariant.withValues(alpha: 0.15),
                width: 1.0,
              ),
            ),
          ),
          child: SizedBox(
            height: barHeight + bottomPadding,
            child: Row(
              mainAxisAlignment: MainAxisAlignment.spaceEvenly,
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                for (int i = 0; i < kNavTabs.length; i++)
                  Expanded(
                    child: SizedBox(
                      height: barHeight,
                      child: Center(
                        child: _NavItem(
                          tab: kNavTabs[i],
                          isSelected: i == currentIndex,
                          onTap: () {
                            if (i != currentIndex) context.go(_locations[i]);
                          },
                        ),
                      ),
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
              horizontal: 12.0,
              vertical: 8.0,
            ),
            child: _AnimatedIcon(
              regularIcon: tab.regularIcon,
              duotoneIcon: tab.duotoneIcon,
              tintIcon: tab.tintIcon,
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
    required this.tintIcon,
    required this.isSelected,
  });

  final IconData regularIcon;
  final IconData duotoneIcon;
  final IconData tintIcon;
  final bool isSelected;

  @override
  Widget build(BuildContext context) {
    final icon = isSelected ? duotoneIcon : regularIcon;
    final color = isSelected
        ? MiloColors.primary
        : MiloColors.onSurfaceVariant.withValues(alpha: 0.6);

    return AnimatedSwitcher(
      duration: MediaQuery.disableAnimationsOf(context)
          ? Duration.zero
          : const Duration(milliseconds: 250),
      child: Stack(
        key: ValueKey(isSelected),
        alignment: Alignment.center,
        children: [
          if (isSelected)
            Icon(tintIcon, size: 24, color: color.withValues(alpha: 0.20)),
          Icon(icon, size: 24, color: color),
        ],
      ),
    );
  }
}
