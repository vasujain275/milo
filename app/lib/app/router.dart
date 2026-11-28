import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';

import '../features/instance/controller/instance_controller.dart';
import '../features/instance/presentation/instance_entry_screen.dart';
import '../features/library/presentation/library_screen.dart';
import '../features/settings/presentation/admin_settings_screen.dart';

final routerProvider = Provider<GoRouter>((ref) {
  final router = GoRouter(
    routes: [
      GoRoute(
        path: '/',
        builder: (context, state) => const InstanceEntryScreen(),
        routes: [
          GoRoute(
            path: 'library',
            redirect: (context, state) =>
                ref.read(instanceControllerProvider).verifiedSession == null
                ? '/'
                : null,
            builder: (context, state) => const LibraryScreen(),
          ),
          GoRoute(
            path: 'settings',
            redirect: (context, state) =>
                ref.read(instanceControllerProvider).role == 'admin'
                ? null
                : '/',
            builder: (context, state) => const AdminSettingsScreen(),
          ),
        ],
      ),
    ],
  );
  ref.listen(
    instanceControllerProvider.select(
      (state) => (state.role, state.verifiedSession),
    ),
    (_, _) => router.refresh(),
  );
  ref.onDispose(router.dispose);
  return router;
});
