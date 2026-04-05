import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import '../core/auth/auth_state.dart';
import '../features/onboarding/presentation/start_screen.dart';
import '../features/onboarding/presentation/splash_screen.dart';
import '../features/onboarding/presentation/taste_quiz_screen.dart';
import '../features/onboarding/presentation/anilist_connection_screen.dart';
import '../features/providers/presentation/trakt_connection_screen.dart';
import '../features/profile/presentation/profile_screen.dart';
import '../features/dashboard/presentation/dashboard_screen.dart';
import 'providers.dart';
import 'shell/main_shell.dart';

/// Navigator keys for each branch
final _rootNavigatorKey = GlobalKey<NavigatorState>(debugLabel: 'root');
final _discoverNavigatorKey = GlobalKey<NavigatorState>(debugLabel: 'discover');
final _chatNavigatorKey = GlobalKey<NavigatorState>(debugLabel: 'chat');
final _libraryNavigatorKey = GlobalKey<NavigatorState>(debugLabel: 'library');
final _profileNavigatorKey = GlobalKey<NavigatorState>(debugLabel: 'profile');

/// Router provider
final routerProvider = Provider<GoRouter>((ref) {
  final authState = ref.watch(authProvider);

  return GoRouter(
    navigatorKey: _rootNavigatorKey,
    initialLocation: '/splash',
    debugLogDiagnostics: true,
    redirect: (context, state) {
      final isAuthenticated =
          authState.whenOrNull(data: (auth) => auth is Authenticated) ?? false;

      final location = state.matchedLocation;
      final isOnSplash = location == '/splash';
      final isOnStartScreen = location == '/';
      final isOnAniListConnect = location == '/anilist-connect';
      final isOnQuiz = location == '/quiz';
      final isOnHome = location.startsWith('/home');

      // Splash screen is always accessible (handles its own routing)
      if (isOnSplash) {
        return null;
      }

      // AniList connection screen is accessible after authentication
      if (isOnAniListConnect) {
        return null;
      }

      // Quiz screen is accessible after authentication (handles its own flow)
      if (isOnQuiz) {
        return null;
      }

      // If not authenticated and trying to access protected routes, go to start
      if (!isAuthenticated && isOnHome) {
        return '/';
      }

      // If authenticated and on start screen, redirect to home
      // (Splash screen handles the full onboarding flow)
      if (isAuthenticated && isOnStartScreen) {
        return '/home/chat';
      }

      return null;
    },
    routes: [
      // Onboarding routes (outside shell)
      GoRoute(
        path: '/splash',
        name: 'splash',
        parentNavigatorKey: _rootNavigatorKey,
        pageBuilder: (context, state) => CustomTransitionPage(
          key: state.pageKey,
          child: const SplashScreen(),
          transitionsBuilder: (context, animation, secondaryAnimation, child) {
            return FadeTransition(opacity: animation, child: child);
          },
          transitionDuration: const Duration(milliseconds: 800),
        ),
      ),
      GoRoute(
        path: '/',
        name: 'start',
        parentNavigatorKey: _rootNavigatorKey,
        pageBuilder: (context, state) => CustomTransitionPage(
          key: state.pageKey,
          child: const StartScreen(),
          transitionsBuilder: (context, animation, secondaryAnimation, child) {
            return FadeTransition(
              opacity: CurveTween(curve: Curves.easeOut).animate(animation),
              child: child,
            );
          },
          transitionDuration: const Duration(milliseconds: 800),
        ),
      ),
      GoRoute(
        path: '/quiz',
        name: 'quiz',
        parentNavigatorKey: _rootNavigatorKey,
        pageBuilder: (context, state) => CustomTransitionPage(
          key: state.pageKey,
          child: const TasteQuizScreen(),
          transitionsBuilder: (context, animation, secondaryAnimation, child) {
            return SlideTransition(
              position:
                  Tween<Offset>(
                    begin: const Offset(0.0, 0.05),
                    end: Offset.zero,
                  ).animate(
                    CurvedAnimation(
                      parent: animation,
                      curve: Curves.easeOutCubic,
                    ),
                  ),
              child: FadeTransition(
                opacity: CurveTween(curve: Curves.easeOut).animate(animation),
                child: child,
              ),
            );
          },
          transitionDuration: const Duration(milliseconds: 800),
        ),
      ),
      GoRoute(
        path: '/anilist-connect',
        name: 'anilist-connect',
        parentNavigatorKey: _rootNavigatorKey,
        pageBuilder: (context, state) {
          // Check if accessed from profile via query param
          final fromProfile = state.uri.queryParameters['from'] == 'profile';
          return CustomTransitionPage(
            key: state.pageKey,
            child: AniListConnectionScreen(fromProfile: fromProfile),
            transitionsBuilder:
                (context, animation, secondaryAnimation, child) {
                  return SlideTransition(
                    position:
                        Tween<Offset>(
                          begin: const Offset(0.0, 0.05),
                          end: Offset.zero,
                        ).animate(
                          CurvedAnimation(
                            parent: animation,
                            curve: Curves.easeOutCubic,
                          ),
                        ),
                    child: FadeTransition(
                      opacity: CurveTween(
                        curve: Curves.easeOut,
                      ).animate(animation),
                      child: child,
                    ),
                  );
                },
            transitionDuration: const Duration(milliseconds: 800),
          );
        },
      ),
      // Trakt connection (accessed from Profile)
      GoRoute(
        path: '/trakt-connect',
        name: 'trakt-connect',
        parentNavigatorKey: _rootNavigatorKey,
        pageBuilder: (context, state) => CustomTransitionPage(
          key: state.pageKey,
          child: const TraktConnectionScreen(),
          transitionsBuilder: (context, animation, secondaryAnimation, child) {
            return SlideTransition(
              position:
                  Tween<Offset>(
                    begin: const Offset(0.0, 0.05),
                    end: Offset.zero,
                  ).animate(
                    CurvedAnimation(
                      parent: animation,
                      curve: Curves.easeOutCubic,
                    ),
                  ),
              child: FadeTransition(
                opacity: CurveTween(curve: Curves.easeOut).animate(animation),
                child: child,
              ),
            );
          },
          transitionDuration: const Duration(milliseconds: 800),
        ),
      ),
      // Main app with shell
      StatefulShellRoute.indexedStack(
        builder: (context, state, navigationShell) {
          return MainShell(navigationShell: navigationShell);
        },
        branches: [
          // Branch 0: Discover
          StatefulShellBranch(
            navigatorKey: _discoverNavigatorKey,
            routes: [
              GoRoute(
                path: '/home/discover',
                name: 'discover',
                pageBuilder: (context, state) => CustomTransitionPage(
                  key: state.pageKey,
                  child: const _PlaceholderScreen(title: 'Discover'),
                  transitionsBuilder:
                      (context, animation, secondaryAnimation, child) {
                        return FadeTransition(opacity: animation, child: child);
                      },
                ),
              ),
            ],
          ),
          // Branch 1: Chat (default)
          StatefulShellBranch(
            navigatorKey: _chatNavigatorKey,
            routes: [
              GoRoute(
                path: '/home/chat',
                name: 'chat',
                pageBuilder: (context, state) => CustomTransitionPage(
                  key: state.pageKey,
                  child: const DashboardScreen(),
                  transitionsBuilder:
                      (context, animation, secondaryAnimation, child) {
                        return FadeTransition(
                          opacity: CurveTween(
                            curve: Curves.easeOut,
                          ).animate(animation),
                          child: child,
                        );
                      },
                  transitionDuration: const Duration(milliseconds: 800),
                ),
              ),
            ],
          ),
          // Branch 2: Library
          StatefulShellBranch(
            navigatorKey: _libraryNavigatorKey,
            routes: [
              GoRoute(
                path: '/home/library',
                name: 'library',
                pageBuilder: (context, state) => const NoTransitionPage(
                  child: _PlaceholderScreen(title: 'Library'),
                ),
              ),
            ],
          ),
          // Branch 3: Profile
          StatefulShellBranch(
            navigatorKey: _profileNavigatorKey,
            routes: [
              GoRoute(
                path: '/home/profile',
                name: 'profile',
                pageBuilder: (context, state) =>
                    const NoTransitionPage(child: ProfileScreen()),
              ),
            ],
          ),
        ],
      ),
    ],
  );
});

/// Placeholder screen for tabs not yet implemented
class _PlaceholderScreen extends StatelessWidget {
  const _PlaceholderScreen({required this.title});
  final String title;

  @override
  Widget build(BuildContext context) {
    return Center(
      child: Text(
        '$title coming soon',
        style: const TextStyle(color: Colors.white70, fontSize: 18),
      ),
    );
  }
}

/// Route names for type-safe navigation
abstract final class Routes {
  static const splash = 'splash';
  static const start = 'start';
  static const anilistConnect = 'anilist-connect';
  static const traktConnect = 'trakt-connect';
  static const quiz = 'quiz';
  static const chat = 'chat';
  static const discover = 'discover';
  static const library = 'library';
  static const profile = 'profile';
}
