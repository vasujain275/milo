import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';

import '../features/catalog/data/catalog_repository.dart';
import '../features/catalog/presentation/title_details_screen.dart';
import '../features/catalog/presentation/title_search_screen.dart';
import '../features/commands/data/command_repository.dart';
import '../features/commands/presentation/commands_screen.dart';
import '../features/conversation/data/conversation_repository.dart';
import '../features/conversation/presentation/conversation_history_screen.dart';
import '../features/conversation/presentation/conversation_thread_screen.dart';
import '../features/discovery/presentation/discovery_screen.dart';
import '../features/discovery/presentation/tonight_screen.dart';
import '../features/instance/controller/instance_controller.dart';
import '../features/instance/presentation/instance_entry_screen.dart';
import '../features/library/presentation/library_screen.dart';
import '../features/next_up/data/next_up_repository.dart';
import '../features/next_up/presentation/next_up_screen.dart';
import '../features/settings/presentation/admin_settings_screen.dart';
import '../features/taste_memory/presentation/taste_memory_screen.dart';

import 'shell/milo_page.dart';

final routerProvider = Provider<GoRouter>((ref) {
  final router = GoRouter(
    redirect: (context, state) {
      final session = ref.read(instanceControllerProvider).verifiedSession;
      if (state.uri.path == '/' && session != null) return '/discover';
      return null;
    },
    routes: [
      GoRoute(
        path: '/discover',
        redirect: (context, state) =>
            ref.read(instanceControllerProvider).verifiedSession == null
            ? '/'
            : null,
        pageBuilder: (context, state) =>
            miloPage(context, state, const DiscoveryScreen()),
        routes: [
          GoRoute(
            path: 'tonight',
            name: 'tonight-pick',
            pageBuilder: (context, state) =>
                miloPage(context, state, const TonightScreen()),
          ),
        ],
      ),
      GoRoute(
        path: '/profile',
        builder: (context, state) => const InstanceEntryScreen(),
      ),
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
                path: 'search',
                builder: (context, state) => const TitleSearchScreen(),
              ),
              GoRoute(
                path: 'discovery',
                pageBuilder: (context, state) =>
                    miloPage(context, state, const DiscoveryScreen()),
              ),
              GoRoute(
                path: 'conversation',
                builder: (context, state) {
                  final session = ref
                      .read(instanceControllerProvider)
                      .verifiedSession;
                  return session == null
                      ? const InstanceEntryScreen()
                      : ConversationHistoryScreen(
                          key: ValueKey(session),
                          session: session,
                        );
                },
                routes: [
                  GoRoute(
                    path: ':thread',
                    name: 'conversation-thread',
                    redirect: (_, state) =>
                        isConversationId(state.pathParameters['thread'])
                        ? null
                        : '/library/conversation',
                    builder: (context, state) {
                      final session = ref
                          .read(instanceControllerProvider)
                          .verifiedSession;
                      if (session == null) return const InstanceEntryScreen();
                      final thread = state.pathParameters['thread']!;
                      return ConversationThreadScreen(
                        key: ValueKey((session, thread)),
                        session: session,
                        thread: thread,
                      );
                    },
                  ),
                ],
              ),
              GoRoute(
                path: 'title/:type/:id',
                name: 'title-details',
                redirect: (_, state) =>
                    parseCatalogKey(
                          state.pathParameters['type'],
                          state.pathParameters['id'],
                        ) ==
                        null
                    ? '/library/search'
                    : null,
                pageBuilder: (context, state) => miloPage(
                  context,
                  state,
                  TitleDetailsScreen(
                    titleKey: parseCatalogKey(
                      state.pathParameters['type'],
                      state.pathParameters['id'],
                    )!,
                  ),
                ),
              ),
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
          GoRoute(
            path: 'taste-memory',
            redirect: (context, state) {
              final controller = ref.read(instanceControllerProvider);
              return controller.verifiedSession != null &&
                      (controller.role == 'admin' ||
                          controller.role == 'member')
                  ? null
                  : '/';
            },
            builder: (context, state) {
              final session = ref
                  .read(instanceControllerProvider)
                  .verifiedSession;
              return session == null
                  ? const InstanceEntryScreen()
                  : TasteMemoryScreen(key: ValueKey(session), session: session);
            },
          ),
        ],
      ),
    ],
  );
  ref.listen(
    instanceControllerProvider.select(
      (state) => (state.role, state.verifiedSession),
    ),
    (previous, next) {
      if (previous?.$2 == null &&
          next.$2 != null &&
          router.routeInformationProvider.value.uri.path == '/profile') {
        router.go('/discover');
      } else {
        router.refresh();
      }
    },
  );
  ref.onDispose(router.dispose);
  return router;
});
