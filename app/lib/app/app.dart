import 'package:material_ui/material_ui.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import 'router.dart';
import 'shell/milo_splash.dart';
import 'theme/app_theme.dart';

/// Root application widget
class MiloApp extends ConsumerWidget {
  const MiloApp({super.key});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final router = ref.watch(routerProvider);

    return MaterialApp.router(
      title: 'Milo',
      debugShowCheckedModeBanner: false,
      theme: MiloTheme.dark,
      routerConfig: router,
      builder: (context, child) => MiloSplash(child: child!),
    );
  }
}
