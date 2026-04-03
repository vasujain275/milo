import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import '../core/auth/auth_state.dart';
import '../features/onboarding/presentation/start_screen.dart';
import '../features/providers/presentation/integrations_screen.dart';
import '../features/dashboard/presentation/dashboard_screen.dart';
import 'providers.dart';

/// Router provider
final routerProvider = Provider<GoRouter>((ref) {
  final authState = ref.watch(authProvider);
  final connectionsState = ref.watch(providerConnectionsProvider);

  return GoRouter(
    initialLocation: '/',
    redirect: (context, state) {
      final isAuthenticated =
          authState.whenOrNull(data: (auth) => auth is Authenticated) ?? false;

      final isOnStartScreen = state.matchedLocation == '/';
      final isOnIntegrations = state.matchedLocation == '/integrations';
      final isOnDashboard = state.matchedLocation == '/dashboard';

      // Check if both providers are connected
      final connections = connectionsState.valueOrNull;
      final hasBothConnections =
          connections != null &&
          connections.isConnected('trakt') &&
          connections.isConnected('anilist');

      // If not authenticated and trying to access protected routes, go to start
      if (!isAuthenticated && (isOnIntegrations || isOnDashboard)) {
        return '/';
      }

      // If authenticated and on start screen, redirect based on provider connections
      if (isAuthenticated && isOnStartScreen) {
        return hasBothConnections ? '/dashboard' : '/integrations';
      }

      // If authenticated but missing providers and on dashboard, redirect to integrations
      if (isAuthenticated && isOnDashboard && !hasBothConnections) {
        return '/integrations';
      }

      return null; // No redirect
    },
    routes: [
      GoRoute(
        path: '/',
        name: 'start',
        builder: (context, state) => const StartScreen(),
      ),
      GoRoute(
        path: '/integrations',
        name: 'integrations',
        builder: (context, state) => const IntegrationsScreen(),
      ),
      GoRoute(
        path: '/dashboard',
        name: 'dashboard',
        builder: (context, state) => const DashboardScreen(),
      ),
    ],
  );
});

/// Route names for type-safe navigation
abstract final class Routes {
  static const start = 'start';
  static const integrations = 'integrations';
  static const dashboard = 'dashboard';
  static const chat = 'chat';
  static const discover = 'discover';
  static const profile = 'profile';
}
