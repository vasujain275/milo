import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';

import '../features/instance/presentation/instance_entry_screen.dart';

final routerProvider = Provider<GoRouter>((ref) {
  final router = GoRouter(
    routes: [
      GoRoute(
        path: '/',
        builder: (context, state) => const InstanceEntryScreen(),
      ),
    ],
  );
  ref.onDispose(router.dispose);
  return router;
});
