import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';

import '../features/commands/data/command_repository.dart';
import '../features/commands/presentation/commands_screen.dart';
import '../features/instance/controller/instance_controller.dart';
import '../features/instance/presentation/instance_entry_screen.dart';
import '../features/library/presentation/library_screen.dart';
import '../features/next_up/data/next_up_repository.dart';
import '../features/next_up/presentation/next_up_screen.dart';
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
            routes: [
              GoRoute(
                path: 'commands',
                builder: (context, state) => CommandsScreen(
                  source: state.extra is CommandContext
                      ? state.extra as CommandContext
                      : null,
                ),
              ),
              GoRoute(
                path: 'next-up',
                name: 'next-up',
                redirect: (context, state) {
                  final query = state.uri.queryParametersAll;
                  if (query.isEmpty) return null;
                  if (query['type']?.length != 1 || query['id']?.length != 1) {
                    return '/library';
                  }
                  return parseNextUpSelection(
                            query['type']!.single,
                            query['id']!.single,
                          ) ==
                          null
                      ? '/library'
                      : null;
                },
                builder: (context, state) {
                  final query = state.uri.queryParameters;
                  final selection = parseNextUpSelection(
                    query['type'],
                    query['id'],
                  );
                  return NextUpScreen(selection: selection);
                },
              ),
            ],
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
