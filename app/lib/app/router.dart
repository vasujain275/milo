import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import '../features/onboarding/presentation/start_screen.dart';

/// Router provider
final routerProvider = Provider<GoRouter>((ref) {
  return GoRouter(
    initialLocation: '/',
    routes: [
      GoRoute(
        path: '/',
        name: 'start',
        builder: (context, state) => const StartScreen(),
      ),
      // TODO: Add more routes as features are implemented
      // GoRoute(
      //   path: '/chat',
      //   name: 'chat',
      //   builder: (context, state) => const ChatScreen(),
      // ),
    ],
  );
});

/// Route names for type-safe navigation
abstract final class Routes {
  static const start = 'start';
  static const chat = 'chat';
  static const discover = 'discover';
  static const profile = 'profile';
}
