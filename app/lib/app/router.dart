import 'package:flutter/foundation.dart';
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
import '../features/discover/presentation/discover_screen.dart';
import '../features/library/presentation/library_screen.dart';
import 'providers.dart';
import 'shell/main_shell.dart';

final _rootNavigatorKey = GlobalKey<NavigatorState>(debugLabel: 'root');
final _discoverNavigatorKey = GlobalKey<NavigatorState>(debugLabel: 'discover');
final _chatNavigatorKey = GlobalKey<NavigatorState>(debugLabel: 'chat');
final _libraryNavigatorKey = GlobalKey<NavigatorState>(debugLabel: 'library');
final _profileNavigatorKey = GlobalKey<NavigatorState>(debugLabel: 'profile');

final routerProvider = Provider<GoRouter>((ref) {
  ref.watch(authProvider);

  return GoRouter(
    navigatorKey: _rootNavigatorKey,
    initialLocation: '/splash',
    debugLogDiagnostics: kDebugMode,
    redirect: (context, state) async {
      final location = state.matchedLocation;
      final isOnSplash = location == '/splash';
      final isOnStartScreen = location == '/';
      final isOnAniListConnect = location == '/anilist-connect';
      final isOnAniListProfileConnect =
          isOnAniListConnect && state.uri.queryParameters['from'] == 'profile';
      final isOnTraktConnect = location == '/trakt-connect';
      final isOnIntent = location == '/intent';
      final isOnQuiz = location == '/quiz';
      final isOnHome = location.startsWith('/home');
      final isOnOnboardingOnly =
          isOnSplash ||
          isOnStartScreen ||
          isOnIntent ||
          isOnQuiz ||
          (isOnAniListConnect && !isOnAniListProfileConnect);
      final isProtected =
          isOnIntent ||
          isOnQuiz ||
          isOnAniListConnect ||
          isOnTraktConnect ||
          isOnHome;

      final authFuture = ref.read(authProvider.future);
      final onboardingStatusFuture = ref.read(onboardingStatusProvider.future);
      final providerConnectionsFuture = ref.read(
        providerConnectionsProvider.future,
      );

      final isAuthenticated = await authFuture.then(
        (authState) => authState is Authenticated,
      );

      if (!isAuthenticated) {
        return isProtected ? '/' : null;
      }

      final onboardingStatus = await onboardingStatusFuture;
      final providerConnections = await providerConnectionsFuture;
      final isAniListConnected = providerConnections.isConnected('anilist');
      final contentIntent = onboardingStatus.contentIntent;

      // Gate rules: western_only skips AniList and goes straight to quiz;
      // anime_only/mixed must connect AniList before quiz or home access.
      String? nextOnboardingRoute() {
        if (contentIntent == null) return '/intent';
        if (contentIntent == 'western_only') return '/quiz';
        return isAniListConnected ? '/quiz' : '/anilist-connect';
      }

      if (onboardingStatus.completed) {
        return isOnOnboardingOnly ? '/home/discover' : null;
      }

      if (isOnStartScreen || isOnSplash || isOnTraktConnect) {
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
        if (isOnAniListProfileConnect) return null;
        return isAniListConnected ? '/quiz' : null;
      }

      if (contentIntent == 'anime_only' || contentIntent == 'mixed') {
        if (!isAniListConnected) {
          return isOnHome || isOnQuiz || isOnIntent || isOnAniListConnect
              ? '/anilist-connect'
              : null;
        }

        if (isOnHome || isOnAniListConnect || isOnIntent) return '/quiz';
      }

      return null;
    },
    routes: [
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
          // Branch 0: Discover stays as a dedicated tab route.
          StatefulShellBranch(
            navigatorKey: _discoverNavigatorKey,
            routes: [
              GoRoute(
                path: '/home/discover',
                name: 'discover',
                pageBuilder: (context, state) =>
                    const NoTransitionPage(child: DiscoverScreen()),
              ),
            ],
          ),
          // Branch 1: Chat stays available as a main tab.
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
          // Branch 2: Library mirrors synced watch history.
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
          // Branch 3: Profile contains account/provider settings.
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
