import 'package:material_ui/material_ui.dart';

import '../theme/colors.dart';

class MiloTopBar extends StatelessWidget implements PreferredSizeWidget {
  const MiloTopBar({super.key, this.connected = true, this.actions});

  final bool connected;
  final List<Widget>? actions;

  @override
  Size get preferredSize => const Size.fromHeight(40);

  @override
  Widget build(BuildContext context) {
    return AppBar(
      toolbarHeight: preferredSize.height,
      backgroundColor: MiloColors.surface,
      centerTitle: true,
      actions: actions,
      title: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          const Flexible(
            child: Text(
              'milo',
              overflow: TextOverflow.ellipsis,
              style: TextStyle(
                fontFamily: 'Manrope',
                fontSize: 22,
                fontWeight: FontWeight.w700,
                color: MiloColors.onSurface,
                letterSpacing: 2.2,
              ),
            ),
          ),
          const SizedBox(width: 6),
          Semantics(
            label: connected ? 'Connected' : 'Connecting',
            child: DecoratedBox(
              decoration: BoxDecoration(
                color: connected
                    ? const Color(0xFF4CAF50)
                    : const Color(0xFF7C8FA3),
                shape: BoxShape.circle,
              ),
              child: const SizedBox.square(dimension: 7),
            ),
          ),
        ],
      ),
    );
  }
}
