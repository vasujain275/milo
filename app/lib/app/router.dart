import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import '../core/auth/auth_state.dart';
import '../features/onboarding/presentation/start_screen.dart';
import '../features/onboarding/presentation/splash_screen.dart';
import '../features/onboarding/presentation/intent_screen.dart';
import '../features/onboarding/presentation/taste_quiz_screen.dart';
import '../features/onboarding/presentation/anilist_connection_screen.dart';
import '../features/onboarding/providers/quiz_provider.dart';
import '../features/providers/presentation/trakt_connection_screen.dart';
import '../features/profile/presentation/profile_screen.dart';
import '../features/chat/presentation/chat_screen.dart';
import '../features/library/presentation/library_screen.dart';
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
  ref.watch(authProvider);

  return GoRouter(
    navigatorKey: _rootNavigatorKey,
    initialLocation: '/splash',
    debugLogDiagnostics: true,
    redirect: (context, state) async {
      final location = state.matchedLocation;
      final isOnSplash = location == '/splash';
      final isOnStartScreen = location == '/';
      final isOnAniListConnect = location == '/anilist-connect';
      final isOnIntent = location == '/intent';
      final isOnQuiz = location == '/quiz';
      final isOnHome = location.startsWith('/home');
      final isOnOnboardingOnly =
          isOnSplash ||
          isOnStartScreen ||
          isOnIntent ||
          isOnQuiz ||
          isOnAniListConnect;
      final isProtected =
          isOnIntent || isOnQuiz || isOnAniListConnect || isOnHome;

      final isAuthenticated = await ref
          .read(authProvider.future)
          .then((authState) => authState is Authenticated);

      if (!isAuthenticated) {
        return isProtected ? '/' : null;
      }

      final onboardingStatus = await ref.read(onboardingStatusProvider.future);
      final providerConnections = await ref.read(
        providerConnectionsProvider.future,
      );
      final isAniListConnected = providerConnections.isConnected('anilist');
      final contentIntent = onboardingStatus.contentIntent;

      String? nextOnboardingRoute() {
        if (contentIntent == null) return '/intent';
        if (contentIntent == 'western_only') return '/quiz';
        return isAniListConnected ? '/quiz' : '/anilist-connect';
      }

      if (onboardingStatus.completed) {
        return isOnOnboardingOnly ? '/home/chat' : null;
      }

      if (isOnStartScreen || isOnSplash) {
        return nextOnboardingRoute();
      }

      if (contentIntent == null) {
        return isOnHome || isOnQuiz || isOnAniListConnect ? '/intent' : null;
      }

      if (contentIntent == 'western_only') {
        if (isOnAniListConnect || isOnHome) return '/quiz';
        return isOnIntent ? '/quiz' : null;
      }

      if (isOnAniListConnect) {
        return isAniListConnected ? '/quiz' : null;
      }

      if (contentIntent == 'anime_only' || contentIntent == 'mixed') {
        if (!isAniListConnected) {
          return isOnHome || isOnQuiz || isOnIntent || isOnAniListConnect
              ? '/anilist-connect'
              : null;
        }

        if (isOnHome || isOnQuiz || isOnAniListConnect) return '/quiz';
        if (isOnIntent) return '/quiz';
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
        path: '/intent',
        name: 'intent',
        parentNavigatorKey: _rootNavigatorKey,
        pageBuilder: (context, state) => CustomTransitionPage(
          key: state.pageKey,
          child: const IntentScreen(),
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
                  child: const ChatScreen(),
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
                pageBuilder: (context, state) =>
                    const NoTransitionPage(child: LibraryScreen()),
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
  static const intent = 'intent';
  static const anilistConnect = 'anilist-connect';
  static const traktConnect = 'trakt-connect';
  static const quiz = 'quiz';
  static const chat = 'chat';
  static const discover = 'discover';
  static const library = 'library';
  static const profile = 'profile';
}
