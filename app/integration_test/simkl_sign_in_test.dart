import 'dart:async';
import 'dart:convert';
import 'dart:io';

import 'package:dio/dio.dart';
import 'package:dio/io.dart';
import 'package:flutter/foundation.dart' show debugPrintSynchronously;
import 'package:flutter/services.dart';
import 'package:flutter_secure_storage/flutter_secure_storage.dart';
import 'package:material_ui/material_ui.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:integration_test/integration_test.dart';
import 'package:milo/app/app.dart';
import 'package:milo/app/router.dart';
import 'package:milo/core/api/api_client.dart';
import 'package:milo/core/auth/token_storage.dart';
import 'package:milo/features/catalog/presentation/cinematic_artwork.dart';
import 'package:milo/features/catalog/presentation/title_details_screen.dart';
import 'package:milo/features/commands/data/voice_input.dart';
import 'package:milo/features/conversation/data/conversation_proposal.dart';
import 'package:milo/features/conversation/presentation/conversation_action_card.dart';
import 'package:milo/features/discovery/presentation/discovery_card.dart';
import 'package:milo/features/discovery/presentation/recommendation_feedback_controls.dart';
import 'package:milo/features/instance/controller/instance_controller.dart';
import 'package:milo/features/instance/data/instance_api.dart';

import '../test/support/fixture_voice_input.dart';

void main() {
  IntegrationTestWidgetsFlutterBinding.ensureInitialized();

  testWidgets('admin and invited member maintain separate Milo sessions', (
    tester,
  ) async {
    tester.testTextInput.register();
    addTearDown(tester.testTextInput.unregister);
    const instanceUrl = String.fromEnvironment('MILO_TEST_INSTANCE_URL');
    const oauthOrigin = String.fromEnvironment('MILO_TEST_OAUTH_ORIGIN');
    const caBase64 = String.fromEnvironment('MILO_TEST_CA_BASE64');
    const setupCredential = String.fromEnvironment(
      'MILO_TEST_SETUP_CREDENTIAL',
    );
    const voiceJourney = bool.fromEnvironment('MILO_TEST_VOICE');
    const catalogJourney = bool.fromEnvironment('MILO_TEST_CATALOG');
    const discoveryJourney = bool.fromEnvironment('MILO_TEST_DISCOVERY');
    const recommendationsJourney = bool.fromEnvironment(
      'MILO_TEST_RECOMMENDATIONS',
    );
    const tonightJourney = bool.fromEnvironment('MILO_TEST_TONIGHT');
    const conversationOnly = bool.fromEnvironment('MILO_TEST_CHAT_ONLY');
    const chatTonightAI = bool.fromEnvironment('MILO_TEST_CHAT_TONIGHT');
    const conversationJourney = bool.fromEnvironment('MILO_TEST_CONVERSATION');
    const conversationActions = bool.fromEnvironment(
      'MILO_TEST_CONVERSATION_ACTIONS',
    );
    const modelDisabled = bool.fromEnvironment(
      'MILO_TEST_CONVERSATION_DISABLED',
    );
    const speechDisabled = bool.fromEnvironment(
      'MILO_TEST_CONVERSATION_SPEECH_DISABLED',
    );
    final voice = FixtureVoiceInput();
    final instance = parseInstanceUrl(instanceUrl);
    final oauth = parseInstanceUrl(oauthOrigin);
    if (instance == null ||
        oauth == null ||
        caBase64.isEmpty ||
        setupCredential.isEmpty) {
      throw StateError('Provide all four MILO_TEST fixture Dart defines.');
    }

    final securityContext = SecurityContext(withTrustedRoots: false)
      ..setTrustedCertificatesBytes(base64Decode(caBase64));
    final http = HttpClient(context: securityContext);
    addTearDown(() => http.close(force: true));
    final expectedCallback = instance.resolve('/api/v1/auth/simkl/callback');
    const adminId = '123456';
    const memberId = '654321';
    Completer<void>? heldTasteMemoryRead;
    var failNextTonightRequest = false;
    var markNextTonightResponseStale = false;
    var markNextRecommendationMissingImpression = false;
    var markNextConversationMissingImpression = false;
    String? legacyConversationTurnId;
    var legacyConversationImpressionRemoved = false;
    var failNextFeedbackRequest = false;
    Completer<void>? heldFeedbackRequest;
    final tonightRequests = <Map<String, Object?>>[];
    final tonightResponses = <Map<String, Object?>>[];
    final feedbackRequests = <Map<String, Object?>>[];
    final feedbackResponses = <Map<String, Object?>>[];
    const adminTitle = 'Admin fixture movie';
    const memberTitle = 'Member fixture anime';
    TokenStorage fixtureStorage(String prefix) => TokenStorage(
      storage: FlutterSecureStorage(
        aOptions: AndroidOptions(
          encryptedSharedPreferences: true,
          preferencesKeyPrefix: prefix,
        ),
      ),
    );
    final adminStorage = fixtureStorage('milo_slice04_admin');
    final memberStorage = fixtureStorage('milo_slice04_member');
    await adminStorage.clear();
    await memberStorage.clear();
    addTearDown(adminStorage.clear);
    addTearDown(memberStorage.clear);
    final browser = Dio(BaseOptions(followRedirects: false))
      ..httpClientAdapter = IOHttpClientAdapter(createHttpClient: () => http);
    Future<String> currentMemberToken() async {
      final token = (await memberStorage.read())?.token;
      if (token == null || token.isEmpty) {
        throw StateError('Fixture member has no active SIMKL token');
      }
      return token;
    }

    Future<Map<String, Object?>> fixtureStats(String accountId) async {
      final response = await browser.getUri<Map<String, Object?>>(
        oauth
            .resolve('/__control/stats')
            .replace(queryParameters: {'account_id': accountId}),
      );
      return response.data!;
    }

    Future<Object?> syncRequests(String accountId) async =>
        (await fixtureStats(accountId))['requests'];

    for (final accountId in [adminId, memberId]) {
      final stats = await fixtureStats(accountId);
      expect(
        stats,
        allOf(
          containsPair('requests', isEmpty),
          containsPair('history', isEmpty),
          containsPair('status_writes', isEmpty),
        ),
        reason:
            'Start a fresh SIMKL simulator for every Android fixture run. '
            'Account $accountId already has fixture activity.',
      );
    }
    final instanceState = await browser.getUri<Map<String, Object?>>(
      instance.resolve('/api/v1/instance'),
    );
    expect(
      instanceState.data,
      containsPair('setup_required', true),
      reason: 'Use a fresh PostgreSQL database for every Android fixture run.',
    );

    const adminEpisode = 'The Admin Returns';
    const memberEpisode = 'The Member Returns';
    const animeEpisode = 'The Long Journey';
    const sharedSeries = 'Same Series in Both Accounts';
    Map<String, Object?> libraryRow(String key, String title, String status) =>
        {
          key: {
            'title': title,
            'poster': '01/FixturePoster',
            'ids': {'simkl': 9105},
          },
          'status': status,
          '_updated_at': '2026-01-03T00:00:00Z',
        };

    for (final (account, kind, media, title, episode, season, number) in [
      (adminId, 'movies', 'movie', adminTitle, adminEpisode, 2, 4),
      (memberId, 'anime', 'show', memberTitle, memberEpisode, 1, 9),
    ]) {
      await browser.postUri<Object?>(
        oauth.resolve('/__control'),
        data: {
          'account_id': int.parse(account),
          'media': {
            kind: [
              {
                ...libraryRow(
                  media,
                  title,
                  kind == 'movies' ? 'completed' : 'watching',
                ),
                if (kind == 'anime') ...{
                  'last_watched_at': '2026-01-02T00:00:00Z',
                  'next_to_watch': 'E403',
                  'next_to_watch_info': {
                    'title': animeEpisode,
                    'episode': 403,
                    'date': '2026-01-04',
                  },
                },
              },
              if (recommendationsJourney && kind == 'anime')
                {
                  'show': {
                    'title': 'Member fixture completed anime',
                    'ids': {'simkl': 9106},
                  },
                  'status': 'completed',
                  '_updated_at': '2026-01-03T00:00:00Z',
                },
            ],
            'shows': [
              {
                ...libraryRow('show', sharedSeries, 'watching'),
                'last_watched_at': '2026-01-03T00:00:00Z',
                'next_to_watch': 'S0${season}E0$number',
                'next_to_watch_info': {
                  'title': episode,
                  'season': season,
                  'episode': number,
                  'date': '2026-01-04',
                },
              },
            ],
          },
        },
        options: Options(contentType: Headers.jsonContentType),
      );
    }

    Future<void> verifyNextUp({
      required String source,
      required String episode,
      required String coordinates,
      required String otherEpisode,
      String series = sharedSeries,
      bool stale = false,
    }) async {
      if (source == 'Next Up') {
        await _tap(tester, source);
      } else {
        await _openNextUpForLibraryTitle(
          tester,
          source,
          series == memberTitle ? 'Anime' : 'TV Shows',
        );
      }
      await _visible(tester, episode);
      expect(find.text(series), findsOneWidget);
      expect(find.text(coordinates), findsOneWidget);
      expect(find.text(otherEpisode), findsNothing);
      expect(
        find.text('Showing Next Up from the last successful sync.'),
        stale ? findsOneWidget : findsNothing,
      );
      if (!stale && coordinates == 'Season 2, Episode 4') {
        await _capture(tester, '08-selected-next-up');
      } else if (!stale && source == 'Next Up') {
        await _capture(tester, '09-global-next-up');
      }
      await tester.pageBack();
      await _visibleLibrary(tester);
    }

    Future<void> openCommands() async {
      final button = find.byTooltip('Commands');
      await tester.ensureVisible(button);
      await tester.tap(button);
      await _visible(tester, 'Commands');
    }

    Future<void> sendCommand(String text) async {
      await tester.enterText(find.widgetWithText(TextField, 'Command'), text);
      await _tapFinder(tester, find.byTooltip('Send command'));
    }

    var completedCallbacks = 0;
    Future<void> openAccount(
      String accountId,
      TokenStorage storage,
    ) => tester.pumpWidget(
      ProviderScope(
        key: ValueKey(accountId),
        overrides: [
          if (voiceJourney || conversationJourney)
            voiceInputProvider.overrideWithValue(voice),
          tokenStorageProvider.overrideWithValue(storage),
          instanceApiProvider.overrideWithValue((selected) {
            expectSync(selected, instance);
            final dio = ApiClient(baseUrl: selected.origin).dio;
            dio.httpClientAdapter = IOHttpClientAdapter(
              createHttpClient: () => http,
            );
            dio.interceptors.add(
              InterceptorsWrapper(
                onRequest: (options, handler) async {
                  if (tonightJourney &&
                      options.uri.path.endsWith(
                        '/api/v1/recommendations/tonight',
                      ) &&
                      options.data is Map) {
                    final body = Map<String, dynamic>.from(options.data as Map);
                    final constraints = body['constraints'] is Map
                        ? Map<String, dynamic>.from(body['constraints'] as Map)
                        : <String, dynamic>{};
                    tonightRequests.add({
                      'request_id': body['request_id'],
                      'media_types': body['media_types'],
                      'available_minutes': constraints['available_minutes'],
                      'episode_count': constraints['episode_count'],
                      'together': constraints['together'],
                      'viewer_count': constraints['viewer_count'],
                      'content_limits': constraints['content_limits'],
                      // Never retain a group prompt in fixture evidence.
                      'has_group_prompt':
                          constraints['group_prompt'] is String &&
                          (constraints['group_prompt'] as String)
                              .trim()
                              .isNotEmpty,
                      'refinement_kind': body['refinement_kind'],
                      'refine_from': body['refine_from'],
                    });
                  }
                  if (options.uri.path.endsWith(
                        '/api/v1/recommendations/tonight',
                      ) &&
                      failNextTonightRequest) {
                    failNextTonightRequest = false;
                    handler.resolve(
                      Response<dynamic>(
                        requestOptions: options,
                        statusCode: 503,
                        data: {'error': 'recommendations_unavailable'},
                      ),
                    );
                    return;
                  }
                  if (options.uri.path.endsWith(
                    '/api/v1/recommendations/feedback',
                  )) {
                    final body = options.data is Map
                        ? Map<String, Object?>.from(options.data as Map)
                        : <String, Object?>{};
                    feedbackRequests.add(body);
                    final gate = heldFeedbackRequest;
                    if (gate != null) {
                      await gate.future;
                      heldFeedbackRequest = null;
                    }
                    if (failNextFeedbackRequest) {
                      failNextFeedbackRequest = false;
                      options.extra['feedback_fixture_503_recorded'] = true;
                      feedbackResponses.add({
                        'request': body,
                        'status': 503,
                        'body': {'error': 'feedback_unavailable'},
                      });
                      handler.resolve(
                        Response<dynamic>(
                          requestOptions: options,
                          statusCode: 503,
                          data: {'error': 'feedback_unavailable'},
                        ),
                      );
                      return;
                    }
                  }
                  final gate = heldTasteMemoryRead;
                  if (gate != null &&
                      options.method == 'GET' &&
                      options.uri.path.endsWith('/api/v1/taste-memory')) {
                    heldTasteMemoryRead = null;
                    await gate.future;
                    handler.resolve(
                      Response<dynamic>(
                        requestOptions: options,
                        statusCode: 503,
                        data: {'error': 'fixture_unavailable'},
                      ),
                    );
                    return;
                  }
                  handler.next(options);
                },
                onResponse: (response, handler) {
                  if (response.requestOptions.uri.path.endsWith(
                        '/api/v1/recommendations/feedback',
                      ) &&
                      response
                              .requestOptions
                              .extra['feedback_fixture_503_recorded'] !=
                          true) {
                    feedbackResponses.add({
                      'request': Map<String, Object?>.from(
                        response.requestOptions.data as Map,
                      ),
                      'status': response.statusCode,
                      'body': response.data is Map
                          ? Map<String, Object?>.from(response.data as Map)
                          : response.data,
                    });
                  }
                  if (markNextRecommendationMissingImpression &&
                      response.requestOptions.uri.path.endsWith(
                        '/api/v1/recommendations',
                      ) &&
                      response.data is Map) {
                    markNextRecommendationMissingImpression = false;
                    final payload = Map<String, dynamic>.from(
                      response.data as Map,
                    );
                    final items = payload['items'];
                    if (items is List) {
                      payload['items'] = items
                          .map((item) {
                            if (item is! Map) return item;
                            return Map<String, Object?>.from(item)
                              ..remove('candidate_impression_id');
                          })
                          .toList(growable: false);
                    }
                    response.data = payload;
                  }
                  final requestPath = response.requestOptions.uri.path;
                  if (markNextConversationMissingImpression &&
                      response.requestOptions.method == 'POST' &&
                      RegExp(r'/api/v1/conversation/threads/[^/]+/turns$')
                          .hasMatch(requestPath) &&
                      response.requestOptions.data is Map &&
                      (response.requestOptions.data as Map)['text'] ==
                          'Give me a short sci-fi show' &&
                      response.data is Map) {
                    final payload = response.data as Map;
                    final turnId = payload['turn_id'];
                    if (turnId is String && turnId.isNotEmpty) {
                      markNextConversationMissingImpression = false;
                      legacyConversationTurnId = turnId;
                    }
                  }
                  if (legacyConversationTurnId != null &&
                      response.requestOptions.method == 'GET' &&
                      RegExp(r'/api/v1/conversation/threads/[^/]+$')
                          .hasMatch(requestPath) &&
                      response.data is Map) {
                    final payload = Map<String, dynamic>.from(
                      response.data as Map,
                    );
                    final turns = payload['turns'];
                    if (turns is List) {
                      payload['turns'] = turns
                          .map((turn) {
                            if (turn is! Map ||
                                turn['turn_id'] != legacyConversationTurnId) {
                              return turn;
                            }
                            final row = Map<String, Object?>.from(turn);
                            final recommendations = row['recommendations'];
                            if (recommendations is List) {
                              row['recommendations'] = recommendations
                                  .map((item) {
                                    if (item is! Map) return item;
                                    final card = Map<String, Object?>.from(
                                      item,
                                    );
                                    if (card['candidate_impression_id']
                                            is String &&
                                        (card['candidate_impression_id']
                                                as String)
                                            .isNotEmpty) {
                                      legacyConversationImpressionRemoved =
                                          true;
                                      card.remove('candidate_impression_id');
                                    }
                                    return card;
                                  })
                                  .toList(growable: false);
                            }
                            return row;
                          })
                          .toList(growable: false);
                    }
                    response.data = payload;
                  }
                  if (response.requestOptions.uri.path.endsWith(
                    '/api/v1/recommendations/tonight',
                  )) {
                    final payload = response.data;
                    final safeStatus = payload is Map
                        ? payload['status']
                        : null;
                    final safeError = payload is Map ? payload['error'] : null;
                    debugPrintSynchronously(
                      'MILO_TONIGHT_HTTP ${response.statusCode}|${safeStatus is String ? safeStatus : '-'}|${safeError is String ? safeError : '-'}',
                    );
                    if (markNextTonightResponseStale) {
                      markNextTonightResponseStale = false;
                      final data =
                          Map<String, Object?>.from(response.data as Map)
                            ..['stale'] = true
                            ..['library_stale'] = true;
                      response.data = data;
                    }
                    if (tonightJourney && response.data is Map) {
                      final payload = Map<String, dynamic>.from(
                        response.data as Map,
                      );
                      final items = payload['items'] is List
                          ? (payload['items'] as List)
                                .whereType<Map>()
                                .map((item) {
                                  final card = Map<String, dynamic>.from(item);
                                  return <String, Object?>{
                                    'id': card['id'],
                                    'type': card['type'],
                                    'reason': card['reason'],
                                    'reason_key': card['reason_key'],
                                    'evidence_ids': card['evidence_ids'],
                                    'candidate_impression_id':
                                        card['candidate_impression_id'],
                                    'constraint_match':
                                        card['constraint_match'],
                                  };
                                })
                                .toList(growable: false)
                          : const <Map<String, Object?>>[];
                      if (payload['impression_id'] is String) {
                        tonightResponses.add({
                          'status': payload['status'],
                          'impression_id': payload['impression_id'],
                          'no_fit_axes': payload['no_fit_axes'],
                          'items': items,
                        });
                      }
                    }
                  }
                  handler.next(response);
                },
              ),
            );
            return InstanceApi(dio);
          }),
          signInBrowserProvider.overrideWithValue((uri) async {
            expectSync(
              uri.origin == oauth.origin,
              isTrue,
              reason: 'Unexpected fixture authorization origin.',
            );
            final authorization = await browser.getUri<String>(
              uri.replace(
                queryParameters: {
                  ...uri.queryParameters,
                  'fixture_account_id': accountId,
                },
              ),
              options: Options(
                responseType: ResponseType.plain,
                validateStatus: (status) => status == 302 || status == 303,
              ),
            );
            final redirect = Uri.parse(
              authorization.headers.value('location')!,
            );
            expectSync(
              redirect.origin == expectedCallback.origin &&
                  redirect.path == expectedCallback.path &&
                  !redirect.authority.contains('@') &&
                  !redirect.hasFragment,
              isTrue,
              reason: 'Unexpected HTTPS instance callback.',
            );
            await browser.getUri<String>(
              redirect,
              options: Options(responseType: ResponseType.plain),
            );
            completedCallbacks++;
            return true;
          }),
        ],
        child: const MiloApp(),
      ),
    );

    await openAccount(adminId, adminStorage);
    if (_visuals && Platform.isAndroid) {
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 950));
      await tester.runAsync(
        () => Future<void>.delayed(const Duration(milliseconds: 300)),
      );
      debugPrintSynchronously('MILO_VISUAL_DEVICE 00-splash');
      await tester.runAsync(
        () => Future<void>.delayed(const Duration(seconds: 1)),
      );
    }
    await _capture(tester, '00a-connect-landing');
    await _tap(tester, 'Connect to Milo');
    await _visible(tester, 'Instance URL');
    await _capture(tester, '01-connect');
    await _captureKeyboard(tester, '01a-connect-keyboard');
    await tester.enterText(find.byType(TextField), 'http://invalid.example');
    await _tap(tester, 'Connect');
    await _visible(tester, 'Enter an HTTPS server address without a path.');
    await _capture(tester, '01b-invalid-server');
    await tester.enterText(find.byType(TextField), instanceUrl);
    await _visible(tester, 'Connect');
    await tester.tap(find.text('Connect'));
    await _tap(tester, 'Continue with SIMKL');
    await _visible(tester, 'Setup credential');
    await _capture(tester, '02-first-time-setup');
    await tester.enterText(find.byType(TextField), setupCredential);
    expect(
      tester.widget<TextField>(find.byType(TextField)).controller?.text ==
          setupCredential,
      isTrue,
      reason: 'The setup credential did not reach its input.',
    );
    await tester.pump();
    await _tap(tester, 'Open SIMKL');
    await _visible(tester, 'Trending');
    await _capture(tester, '03a-discovery-home');
    await _openProfile(tester, 'Instance Admin');
    await _capture(tester, '03-admin-session');
    await _tap(tester, 'Taste memory');
    await _visible(tester, 'Taste memory is off');
    expect(
      tester.widget<SwitchListTile>(find.byType(SwitchListTile).first).value,
      isFalse,
    );
    await _capture(tester, '03b-admin-taste-memory-off');
    await _tapFinder(tester, find.byTooltip('Back to profile'));
    await _openProfile(tester, 'Instance Admin');
    expect(completedCallbacks, 1);
    final first = await adminStorage.read();
    expect(first?.instance, instance);
    expect(first?.token?.isNotEmpty, isTrue);

    await tester.tap(find.text('Sign out'));
    await _visible(tester, 'Signed out of Milo.');
    expect(find.text('Setup credential'), findsNothing);
    await _capture(tester, '04-signed-out');
    await _tap(tester, 'Change instance');
    await _visible(tester, 'Your Milo server');
    expect(find.text(instanceUrl), findsOneWidget);
    await _capture(tester, '04a-change-instance');
    await _tap(tester, 'Cancel');
    await tester.pumpAndSettle();
    expect((await adminStorage.read())?.token, isNull);

    await tester.tap(find.text('Continue with SIMKL'));
    await _visible(tester, 'Trending');
    if (recommendationsJourney) {
      markNextRecommendationMissingImpression = true;
      await _tap(tester, 'Recommendations');
      await _visible(
        tester,
        'SIMKL picks until you have enough viewing history.',
      );
      final unavailableControl = find
          .byType(RecommendationFeedbackControls)
          .first;
      expect(find.byType(RecommendationFeedbackControls), findsWidgets);
      expect(
        find.descendant(
          of: unavailableControl,
          matching: find.text('Feedback unavailable'),
        ),
        findsOneWidget,
      );
      await _captureFeedbackEvidence(
        tester,
        'feedback-discover-missing-impression',
        state: 'old-response-missing-impression-unavailable',
        fixture: 'synthetic-old-discover-response-with-impression-id-removed',
      );
      expect(find.text('A trending pick to get you started.'), findsNothing);
      await _tapFinder(tester, find.byType(DiscoveryCard).first);
      await _visible(tester, 'A trending pick to get you started.');
      await _tapFinder(tester, find.byType(CloseButton));
      expect(find.textContaining('Library synced'), findsNothing);
      await _tap(tester, 'Trending');
      await _visible(tester, 'SIMKL Trending');
    }
    await _openProfile(tester, 'Instance Admin');
    expect(completedCallbacks, 2);
    final second = await adminStorage.read();
    expect(second?.instance, instance);
    expect(
      second?.token?.isNotEmpty == true && second?.token != first?.token,
      isTrue,
    );

    final adminBefore = await syncRequests(adminId);
    await _tap(tester, 'Library');
    await _visibleLibrary(tester);
    await _visible(tester, adminTitle);
    final firstLibrarySync = await syncRequests(adminId);
    expect(firstLibrarySync, isNot(equals(adminBefore)));
    await _capture(tester, '05-library-first-load');
    await _tap(tester, 'Next Up');
    await _visible(tester, adminEpisode);
    await _capture(tester, '05a-library-next-up-action');
    await tester.pageBack();
    await _visibleLibrary(tester);
    expect(await syncRequests(adminId), firstLibrarySync);
    await _refreshLibrary(tester);
    await _visible(tester, adminTitle);
    final enabledRefreshButton = find.byWidgetPredicate(
      (widget) =>
          widget is IconButton &&
          widget.tooltip == 'Refresh library' &&
          widget.onPressed != null,
    );
    await _waitUntil(tester, () => enabledRefreshButton.evaluate().isNotEmpty);
    expect(enabledRefreshButton, findsOneWidget);
    expect(find.text('Completed').evaluate(), isNotEmpty);
    final adminSync = await syncRequests(adminId);
    expect(adminSync, isNot(equals(adminBefore)));
    await _capture(tester, '06-library-synced');
    expect(find.text(memberTitle), findsNothing);
    await _selectLibraryCategory(tester, 'TV Shows');
    await _visible(tester, sharedSeries);
    await _capture(tester, '06a-library-tv-shows');
    await _selectLibraryCategory(tester, 'Anime');
    await _visible(tester, 'No Anime in your SIMKL library yet.');
    await _capture(tester, '06b-library-anime-empty');
    await _selectLibraryCategory(tester, 'Movies');
    await _selectLibraryStatus(tester, 'Completed');
    await _capture(tester, '06c-library-status-filter');
    await _toggleLibraryWatchlist(tester);
    await _visible(tester, 'Nothing in your movies watchlist yet.');
    await _capture(tester, '06d-library-watchlist-filter');
    await _selectLibraryStatus(tester, 'All');
    await _toggleLibraryWatchlist(tester);
    expect(await syncRequests(adminId), adminSync);
    await openCommands();
    await _capture(tester, '07-commands');
    await sendCommand("What's next?");
    await _visible(tester, adminEpisode);
    expect(find.text('Season 2, Episode 4'), findsOneWidget);
    expect(find.text(memberEpisode), findsNothing);
    await tester.pageBack();
    await _visibleLibrary(tester);
    await verifyNextUp(
      source: sharedSeries,
      episode: adminEpisode,
      coordinates: 'Season 2, Episode 4',
      otherEpisode: memberEpisode,
    );
    expect(await syncRequests(adminId), adminSync);
    await tester.pageBack();
    await _openProfile(tester, 'Instance Admin');

    await _tap(tester, 'Settings');
    await _visible(tester, 'Generate invite');
    await _capture(tester, '10-admin-settings');
    await _tap(tester, 'Generate invite');
    await _visible(tester, 'Invite code');
    await _capture(tester, '11-issued-fixture-invite');
    await _tap(tester, 'Done');
    await _tapFinder(tester, find.byTooltip('Revoke invite'));
    await _visible(tester, 'Revoke invite?');
    await _capture(tester, '11b-revoke-invite-confirmation');
    await _tap(tester, 'Cancel');
    await tester.pumpAndSettle();
    await _tapFinder(tester, find.byTooltip('Revoke invite'));
    await _tapFinder(
      tester,
      find.descendant(
        of: find.byType(AlertDialog),
        matching: find.widgetWithText(FilledButton, 'Revoke invite'),
      ),
    );
    await _visible(tester, 'Revoked');
    expect(find.byTooltip('Revoke invite'), findsNothing);

    await _tap(tester, 'Generate invite');
    await _visible(tester, 'Invite code');
    final inviteCode = tester
        .widget<SelectableText>(find.byType(SelectableText))
        .data!;
    await _tap(tester, 'Copy invite code');
    await _visible(tester, 'Invite code copied');
    final codeDisplay = find.byType(SelectableText);
    await _waitUntil(tester, () => codeDisplay.evaluate().isEmpty);
    expect(codeDisplay, findsNothing);
    if (_visuals) {
      // Let the system clipboard preview leave the frame before enrolling.
      await tester.runAsync(
        () => Future<void>.delayed(const Duration(seconds: 7)),
      );
    }

    await openAccount(memberId, memberStorage);
    await _tap(tester, 'Connect to Milo');
    await _visible(tester, 'Instance URL');
    await tester.enterText(find.byType(TextField), instanceUrl);
    await _tap(tester, 'Connect');
    await _tap(tester, 'Use invite code');
    await _visible(tester, 'Join with an invite');
    await _capture(tester, '12-invite-enrollment');
    final inviteField = find.byWidgetPredicate(
      (widget) =>
          widget is TextField && widget.decoration?.labelText == 'Invite code',
    );
    await tester.enterText(inviteField, inviteCode);
    await tester.pump();
    await _tap(tester, 'Open SIMKL');
    await _openProfile(tester, 'Instance Member');
    await _capture(tester, '13-member-session');
    final tasteMemoryLoadGate = Completer<void>();
    if (!conversationOnly) {
      heldTasteMemoryRead = tasteMemoryLoadGate;
      await _exerciseTasteMemory(
        tester,
        visual: _visuals,
        loadGate: tasteMemoryLoadGate,
      );
      await _tapFinder(tester, find.byTooltip('Back to profile'));
      await _openProfile(tester, 'Instance Member');
    }
    expect(completedCallbacks, 3);
    expect(find.text('Settings'), findsNothing);
    final memberFirst = await memberStorage.read();
    expect(
      memberFirst?.instance == instance &&
          memberFirst?.token?.isNotEmpty == true &&
          memberFirst?.token != second?.token,
      isTrue,
    );
    if (conversationOnly) {
      if (tonightJourney) {
        await _tap(tester, 'Library');
        await _visibleLibrary(tester);
        await _verifyTonightJourney(
          tester,
          failNextRequest: () => failNextTonightRequest = true,
          markNextResponseStale: () => markNextTonightResponseStale = true,
          requests: tonightRequests,
          responses: tonightResponses,
          feedbackResponses: feedbackResponses,
        );
        return;
      }
      await _verifyConversation(
        tester,
        voice,
        modelDisabled: false,
        speechDisabled: true,
        actions: true,
        conversationOnly: true,
        chatTonightAI: chatTonightAI,
        fixtureStats: fixtureStats,
        reopen: () => openAccount(memberId, memberStorage),
        beforeFirstChatTurn: () => markNextConversationMissingImpression = true,
        legacyConversationImpressionWasRemoved: () =>
            legacyConversationImpressionRemoved,
        feedbackResponses: feedbackResponses,
        feedbackRequests: feedbackRequests,
        holdFeedbackRequest: () {
          heldFeedbackRequest = Completer<void>();
        },
        releaseFeedbackRequest: () {
          heldFeedbackRequest?.complete();
        },
        failNextFeedbackRequest: () => failNextFeedbackRequest = true,
        replayFeedbackRequest: (body, response) async => replayFeedback(
          browser: browser,
          instance: instance,
          token: await currentMemberToken(),
          body: body,
          expected: response,
        ),
      );
      return;
    }
    final forbidden = await browser.getUri<Object?>(
      instance.resolve('/api/v1/admin/members'),
      options: Options(
        headers: {'Authorization': 'Bearer ${memberFirst!.token}'},
        validateStatus: (status) => status != null,
      ),
    );
    expect(forbidden.statusCode, 403);

    final memberBefore = await syncRequests(memberId);
    await _tap(tester, 'Library');
    await _visibleLibrary(tester);
    await _selectLibraryCategory(tester, 'Anime');
    await _visible(tester, memberTitle);
    expect(find.text(adminTitle), findsNothing);
    final memberFirstSync = await syncRequests(memberId);
    expect(memberFirstSync, isNot(equals(memberBefore)));
    expect(find.text('Watching').evaluate(), isNotEmpty);
    expect(find.text(adminTitle), findsNothing);
    final memberSync = memberFirstSync;
    await _selectLibraryCategory(tester, 'TV Shows');
    await _visible(tester, sharedSeries);
    await _capture(tester, '14a-library-tv-shows');
    await _selectLibraryCategory(tester, 'Anime');
    await _visible(tester, memberTitle);
    await _capture(tester, '14b-library-anime');
    await _selectLibraryStatus(tester, 'Watching');
    await _capture(tester, '14c-library-watching-filter');
    await _selectLibraryStatus(tester, 'All');
    await _selectLibraryCategory(tester, 'Movies');
    expect(await syncRequests(memberId), memberSync);
    await verifyNextUp(
      source: 'Next Up',
      episode: memberEpisode,
      coordinates: 'Season 1, Episode 9',
      otherEpisode: adminEpisode,
    );
    await verifyNextUp(
      source: sharedSeries,
      episode: memberEpisode,
      coordinates: 'Season 1, Episode 9',
      otherEpisode: adminEpisode,
    );
    await verifyNextUp(
      source: memberTitle,
      series: memberTitle,
      episode: animeEpisode,
      coordinates: 'Episode 403 (absolute numbering)',
      otherEpisode: memberEpisode,
    );
    expect(await syncRequests(memberId), memberSync);
    await tester.pageBack();
    await _openProfile(tester, 'Instance Member');

    await _tap(tester, 'Sign out');
    await _visible(tester, 'Signed out of Milo.');
    expect((await memberStorage.read())?.token, isNull);
    await _tap(tester, 'Continue with SIMKL');
    await _openProfile(tester, 'Instance Member');
    expect(completedCallbacks, 4);
    final memberSecond = await memberStorage.read();
    expect(
      memberSecond?.token?.isNotEmpty == true &&
          memberSecond?.token != memberFirst.token &&
          (await adminStorage.read())?.token == second?.token,
      isTrue,
    );
    await _tap(tester, 'Library');
    await _selectLibraryCategory(tester, 'Anime');
    await _visible(tester, memberTitle);
    expect(find.text(adminTitle), findsNothing);
    expect(await syncRequests(memberId), memberSync);
    await browser.postUri<Object?>(
      oauth.resolve('/__control'),
      data: {
        'account_id': int.parse(memberId),
        'history_lost_response_next': 1,
        'fail_key': 'all-items/anime',
        'fail_count': 1,
      },
      options: Options(contentType: Headers.jsonContentType),
    );
    await _openNextUpForLibraryTitle(tester, memberTitle, 'Anime');
    await _tap(tester, 'Mark watched');
    await _visible(tester, animeEpisode);
    expect(find.text('Episode 403 (absolute numbering)'), findsOneWidget);
    await _tap(tester, 'Cancel');
    expect(await syncRequests(memberId), memberSync);
    await openCommands();
    await sendCommand('yes');
    await _visible(tester, 'There is no episode to confirm.');
    await sendCommand('Mark $memberTitle E402 watched');
    await _visible(
      tester,
      'Milo could not match that command to an episode or Next Up.',
    );
    expect(find.text('Confirm watched'), findsNothing);
    await sendCommand('Mark $memberTitle E403 watched');
    await _tap(tester, 'Cancel');
    expect(find.text('Confirm watched'), findsNothing);
    if (voiceJourney) {
      expect(
        find.byTooltip(
          'Audio goes through your Milo instance to the transcription service '
          'configured by your admin for transcription.',
        ),
        findsOneWidget,
      );
      await _visible(
        tester,
        'Audio via Milo → the transcription service configured by your admin',
      );
      await _capture(tester, '14a-voice-ready');
      await _tap(tester, 'Press to talk');
      await _capture(tester, '14b-voice-recording');
      await _tap(tester, 'Stop recording');
      await _visible(tester, 'Heard: Mark this episode watched');
    } else {
      await sendCommand('Mark this episode watched');
    }
    await _visible(tester, 'Confirm watched');
    await _capture(tester, '15-command-confirmation');
    expect(find.text(memberTitle), findsOneWidget);
    expect(find.text('Episode 403 (absolute numbering)'), findsOneWidget);
    expect(await syncRequests(memberId), memberSync);
    if (voiceJourney) {
      final playback =
          'speak:Mark watched: $memberTitle. $animeEpisode. Episode 403 (absolute numbering). Select Confirm watched to approve this action.';
      expect(voice.calls.where((call) => call.startsWith('speak:')), [
        playback,
      ]);
      // Synthetic capture and playback finish instantly. Allow the server's
      // two-second per-account transcription interval to elapse.
      await tester.runAsync(
        () => Future<void>.delayed(const Duration(milliseconds: 2200)),
      );
      await _tap(tester, 'Press to talk');
      await _tap(tester, 'Stop recording');
      await _visible(tester, 'Heard: yes');
      expect(find.text('Confirm watched'), findsOneWidget);
      expect((await fixtureStats(memberId))['history'], isEmpty);
      await _tap(tester, 'Confirm watched');
      await _visible(tester, 'Update sent');
      expect(voice.calls.sublist(voice.calls.indexOf(playback) + 1).take(3), [
        'stopSpeaking',
        'start',
        'finish',
      ]);
    } else {
      await sendCommand('yes');
    }
    await _visible(
      tester,
      'Could not verify whether this episode was marked watched.',
    );
    expect(find.text('Retry mark watched'), findsNothing);
    await _tap(tester, 'Check result');
    await _visible(tester, 'Mark watched is temporarily unavailable.');
    final checkResult = find.widgetWithText(FilledButton, 'Check result');
    await _waitUntil(
      tester,
      () =>
          checkResult.evaluate().isNotEmpty &&
          tester.widget<FilledButton>(checkResult).onPressed != null,
      timeout: const Duration(seconds: 90),
    );
    expect(tester.widget<FilledButton>(checkResult).onPressed, isNotNull);
    expect(find.text('Retry mark watched'), findsNothing);
    expect(await syncRequests(memberId), containsPair('history', 1));
    await _tap(tester, 'Check result');
    await _visible(tester, 'Episode marked watched');
    await _capture(tester, '16-command-watched-result');
    expect(find.text(animeEpisode), findsOneWidget);
    expect(find.text('Episode 403 (absolute numbering)'), findsOneWidget);
    final memberWatched = await fixtureStats(memberId);
    expect(memberWatched['requests'], containsPair('history', 1));
    final history = memberWatched['history'] as List<Object?>;
    expect(history, hasLength(1));
    expect(history.single, containsPair('media_type', 'anime'));
    expect(history.single, containsPair('simkl_id', 9105));
    expect(history.single, containsPair('episode', 403));
    final adminWatched = await fixtureStats(adminId);
    expect(adminWatched['history'], isEmpty);
    expect(adminWatched['requests'], adminSync);
    await _tap(tester, 'Done');
    await tester.pageBack();
    await _visible(tester, 'No eligible next episode for this series.');
    await tester.pageBack();
    await _visibleLibrary(tester);

    await _openNextUpForLibraryTitle(tester, sharedSeries, 'TV Shows');
    await _tap(tester, 'Mark watched');
    await _visible(tester, 'Confirm watched');
    await _capture(tester, '17-next-up-watched-confirmation');
    expect(find.text(memberEpisode), findsOneWidget);
    expect(find.text('Season 1, Episode 9'), findsOneWidget);
    await _tap(tester, 'Confirm watched');
    await _visible(tester, 'Update sent');
    await _capture(tester, '17-next-up-update-sent');
    await _tap(tester, 'Check result');
    await _visible(tester, 'Episode marked watched');
    await _capture(tester, '17-next-up-verified');
    final memberTouch = await fixtureStats(memberId);
    expect(memberTouch['requests'], containsPair('history', 2));
    final memberHistory = memberTouch['history'] as List<Object?>;
    expect(memberHistory, hasLength(2));
    expect(memberHistory, containsAll(history));
    expect(
      memberHistory,
      contains(
        allOf(
          containsPair('media_type', 'shows'),
          containsPair('simkl_id', 9105),
          containsPair('season', 1),
          containsPair('episode', 9),
        ),
      ),
    );
    final adminTouch = await fixtureStats(adminId);
    expect(adminTouch['history'], isEmpty);
    expect(adminTouch['requests'], isNot(contains('history')));
    await _tap(tester, 'Done');
    await tester.pageBack();
    await _visibleLibrary(tester);
    if (recommendationsJourney) {
      await _openRecommendations(tester);
      await _visible(tester, 'SIMKL Trending recommendations');
      expect(
        find.textContaining('until you have enough viewing history'),
        findsNothing,
      );
      expect(
        find.text('Based on 2 completed or currently watching anime titles.'),
        findsNothing,
      );
      expect(find.text('Based on SIMKL Trending'), findsNothing);
      await _tapFinder(tester, find.byTooltip('Recommendation sources'));
      await _visible(tester, 'Based on SIMKL Trending');
      expect(find.textContaining('Library synced'), findsOneWidget);
      await _capture(tester, '20b-recommendation-source');
      await _tap(tester, 'Done');
      await tester.pumpAndSettle();
      expect(
        find.text('Based on 2 completed or currently watching anime titles.'),
        findsNothing,
      );
      await _capture(tester, '20-recommendations');
      await _exerciseDiscoverFeedback(
        tester,
        failNext: () => failNextFeedbackRequest = true,
        holdRequest: () {
          heldFeedbackRequest = Completer<void>();
        },
        releaseRequest: () {
          heldFeedbackRequest?.complete();
        },
        requests: feedbackRequests,
        responses: feedbackResponses,
        replay: (body, response) async => replayFeedback(
          browser: browser,
          instance: instance,
          token: await currentMemberToken(),
          body: body,
          expected: response,
        ),
      );
      final detailsBeforeRecommendation =
          (await fixtureStats(memberId))['requests'] as Map<String, Object?>;
      final recommendationDetailReads =
          (detailsBeforeRecommendation['anime/9111'] as int?) ?? 0;
      await _tapFinder(tester, _collisionCard('anime'));
      await _visible(
        tester,
        'Based on 2 completed or currently watching anime titles.',
      );
      await _capture(tester, '20a-recommendation-reason');
      expect(
        (await fixtureStats(memberId))['requests'],
        detailsBeforeRecommendation,
        reason: 'Selecting a recommendation must not fetch title details.',
      );
      await tester.drag(
        find.bySemanticsLabel('Open title details'),
        const Offset(0, -115),
      );
      await tester.pumpAndSettle();
      await _visible(tester, 'Title details');
      final detailsAfterExpansion =
          (await fixtureStats(memberId))['requests'] as Map<String, Object?>;
      expect(
        detailsAfterExpansion['anime/9111'],
        recommendationDetailReads + 1,
      );
      await _visible(tester, 'Plan to watch');
      final expandedTitleDetails = find.byType(TitleDetailsScreen);
      expect(
        find.descendant(
          of: expandedTitleDetails,
          matching: find.text('Anime · 2022'),
        ),
        findsOneWidget,
      );
      expect(
        find.descendant(
          of: expandedTitleDetails,
          matching: find.text('Movie · 2024'),
        ),
        findsNothing,
      );
      await tester.pumpAndSettle();
      await _tapFinder(tester, find.byTooltip('Back').last);
      await _visible(tester, 'Trending');
      expect(
        find.text('Based on 2 completed or currently watching anime titles.'),
        findsNothing,
      );
      await _tap(tester, 'Trending');
      await _visible(tester, 'SIMKL Trending');
      await _tapFinder(tester, find.byTooltip('Library'));
      await _visibleLibrary(tester);
    }
    if (tonightJourney) {
      await _verifyTonightJourney(
        tester,
        failNextRequest: () => failNextTonightRequest = true,
        markNextResponseStale: () => markNextTonightResponseStale = true,
        requests: tonightRequests,
        responses: tonightResponses,
        feedbackResponses: feedbackResponses,
      );
    }
    if (catalogJourney || discoveryJourney || recommendationsJourney) {
      await _verifyCatalogJourney(
        tester,
        discovery: discoveryJourney,
        fixtureStats: fixtureStats,
      );
      final memberCatalog = await fixtureStats(memberId);
      expect(memberCatalog['requests'], containsPair('add-to-list', 1));
      expect(memberCatalog['status_writes'], [
        {'media_type': 'movies', 'simkl_id': 9111, 'to': 'plantowatch'},
      ]);
      final adminCatalog = await fixtureStats(adminId);
      expect(adminCatalog['status_writes'], isEmpty);
      expect(adminCatalog['requests'], isNot(contains('add-to-list')));
      const discoveryRead = 'discover/trending/today_100';
      int feedRequests(Map<String, Object?> stats) =>
          (stats['requests'] as Map<String, Object?>)[discoveryRead] as int? ??
          0;
      expect(
        feedRequests(adminCatalog) + feedRequests(memberCatalog),
        discoveryJourney || recommendationsJourney ? 1 : 0,
      );
    }
    if (conversationJourney) {
      if (conversationActions) {
        final actionUpdatedAt = DateTime.timestamp()
            .add(const Duration(seconds: 1))
            .toIso8601String();
        await browser.postUri<Object?>(
          oauth.resolve('/__control'),
          data: {
            'account_id': int.parse(memberId),
            'activities': {
              'all': actionUpdatedAt,
              'tv_shows': {'all': actionUpdatedAt, 'watching': actionUpdatedAt},
            },
            'media': {
              if (catalogJourney || discoveryJourney || recommendationsJourney)
                'movies': [
                  {
                    'movie': {
                      'title': _collisionTitle,
                      'ids': {'simkl': 9111},
                    },
                    'status': 'plantowatch',
                  },
                ],
              'shows': [
                {
                  'show': {
                    'title': _actionSeries,
                    'ids': {'simkl': 9160},
                  },
                  'status': 'watching',
                  '_updated_at': actionUpdatedAt,
                  'last_watched_at': '2026-01-04T00:00:00Z',
                  'next_to_watch': 'S02E04',
                  'next_to_watch_info': {
                    'title': _actionEpisode,
                    'season': 2,
                    'episode': 4,
                    'date': '2026-01-05',
                  },
                },
              ],
            },
          },
        );
        await _refreshLibrary(tester);
        await _selectLibraryCategory(tester, 'TV Shows');
        await _visible(tester, _actionSeries);
        await _tapFinder(
          tester,
          find.byTooltip('Open Next Up for $_actionSeries'),
        );
        await _visible(tester, _actionEpisode);
        expect(find.text('Season 2, Episode 4'), findsOneWidget);
        await tester.pageBack();
        await _visibleLibrary(tester);
      }
      final before = await fixtureStats(memberId);
      expect(before['model_requests'], 0);
      await _verifyConversation(
        tester,
        voice,
        modelDisabled: modelDisabled,
        speechDisabled: speechDisabled,
        actions: conversationActions,
        fixtureStats: fixtureStats,
        reopen: () => openAccount(memberId, memberStorage),
        beforeFirstChatTurn: () => markNextConversationMissingImpression = true,
        legacyConversationImpressionWasRemoved: () =>
            legacyConversationImpressionRemoved,
        feedbackRequests: feedbackRequests,
        feedbackResponses: feedbackResponses,
        holdFeedbackRequest: () {
          heldFeedbackRequest = Completer<void>();
        },
        releaseFeedbackRequest: () {
          heldFeedbackRequest?.complete();
        },
        failNextFeedbackRequest: () => failNextFeedbackRequest = true,
        replayFeedbackRequest: (body, response) async => replayFeedback(
          browser: browser,
          instance: instance,
          token: await currentMemberToken(),
          body: body,
          expected: response,
        ),
      );
      final after = await fixtureStats(memberId);
      expect(
        after['model_requests'],
        modelDisabled
            ? 0
            : conversationActions
            ? 4 + (chatTonightAI ? 1 : 0)
            : 2 + (chatTonightAI ? 1 : 0),
      );
      if (conversationActions) {
        expect(after['history'], [
          ...(before['history'] as List),
          allOf(
            containsPair('media_type', 'shows'),
            containsPair('simkl_id', 9160),
            containsPair('season', 2),
            containsPair('episode', 4),
          ),
        ]);
        expect(after['status_writes'], [
          ...(before['status_writes'] as List),
          {'media_type': 'shows', 'simkl_id': 9111, 'to': 'plantowatch'},
        ]);
        expect((after['requests'] as Map)['history'], 3);
      } else {
        expect(after['history'], before['history']);
        expect(after['status_writes'], before['status_writes']);
      }
    }
    await tester.pageBack();
    await _openProfile(tester, 'Instance Member');

    await openAccount(adminId, adminStorage);
    await _openProfile(tester, 'Instance Admin');
    await _tap(tester, 'Library');
    await _visible(tester, adminTitle);
    expect(find.text(memberTitle), findsNothing);
    if (conversationJourney) {
      await tester.tap(find.byTooltip('Conversations'));
      await _visible(tester, 'No saved conversations yet.');
      await _tapFinder(tester, find.byTooltip('Library'));
      await _visibleLibrary(tester);
    }
    expect(await syncRequests(adminId), adminSync);
    await browser.postUri<Object?>(
      oauth.resolve('/__control'),
      data: {'account_id': int.parse(adminId), 'rate_limit_next': 1},
      options: Options(contentType: Headers.jsonContentType),
    );
    await _refreshLibrary(tester);
    final limited = find.textContaining('SIMKL limited');
    await _waitUntil(tester, () => limited.evaluate().isNotEmpty);
    expect(limited, findsOneWidget);
    expect(find.textContaining('saved library'), findsOneWidget);
    expect(find.text(adminTitle), findsOneWidget);
    expect(find.text(memberTitle), findsNothing);
    final limitedSync = await syncRequests(adminId);
    await verifyNextUp(
      source: 'Next Up',
      episode: adminEpisode,
      coordinates: 'Season 2, Episode 4',
      otherEpisode: memberEpisode,
      stale: true,
    );
    expect(await syncRequests(adminId), limitedSync);
    await tester.pageBack();
    await _openProfile(tester, 'Instance Admin');
    await _tap(tester, 'Settings');
    await _visible(tester, 'Used');
    await _tapFinder(tester, find.byTooltip('Revoke member'));
    await _visible(tester, 'Revoke member access?');
    await _capture(tester, '35-revoke-member-dialog');
    await _tap(tester, 'Cancel');
    await tester.pumpAndSettle();
    await _tapFinder(tester, find.byTooltip('Revoke member'));
    await _tap(tester, 'Revoke access');
    final revoked = find.text('Revoked');
    final revokeMember = find.byTooltip('Revoke member');
    await _waitUntil(
      tester,
      () => revoked.evaluate().length == 2 && revokeMember.evaluate().isEmpty,
    );
    expect(revoked, findsNWidgets(2));
    expect(revokeMember, findsNothing);

    await openAccount(memberId, memberStorage);
    await _visible(tester, 'Your session ended. Sign in with SIMKL again.');
    await _capture(tester, '36-revoked-member');
    expect((await memberStorage.read())?.token, isNull);
    final router = ProviderScope.containerOf(
      tester.element(find.byType(MiloApp)),
    ).read(routerProvider);
    router.go('/settings');
    await _visible(tester, 'Continue with SIMKL');
    expect(find.text('Settings'), findsNothing);
  });
}

const _collisionTitle = 'Fixture Catalog Collision';
const _collisionMovie = 'Movie · 2024 · SIMKL ID 9111';
const _collisionShow = 'TV show · 2023 · SIMKL ID 9111';
const _collisionAnime = 'Anime · 2022 · SIMKL ID 9111';
const _actionSeries = 'Slice Sixteen Fixture Show';
const _actionEpisode = 'The Proposal Episode';

Future<void> _enableTasteMemoryFromLibrary(WidgetTester tester) async {
  await _tapFinder(tester, find.byTooltip('Profile'));
  await _visible(tester, 'Instance Member');
  await _tap(tester, 'Taste memory');
  await _visible(tester, 'Taste memory is off');
  await _tapFinder(tester, find.byType(SwitchListTile).first);
  await _visible(tester, 'No saved preferences');
  await _tapFinder(tester, find.byTooltip('Back to profile'));
  await _visible(tester, 'Instance Member');
  await _tap(tester, 'Library');
  await _visibleLibrary(tester);
}

Future<void> _verifyDiscussionContext(WidgetTester tester) async {
  Finder field(String label) => find.byWidgetPredicate(
    (widget) => widget is TextField && widget.decoration?.labelText == label,
  );

  await _tapFinder(tester, find.byTooltip('Conversation options'));
  await _visible(tester, 'Discuss a title in the next message');
  await tester.pumpAndSettle();
  await tester.enterText(field('Exact title'), 'Fixture Catalog Collision');
  await tester.enterText(field('Release year (optional)'), '2024');
  await tester.pumpAndSettle();
  final spoiler = find.widgetWithText(
    SwitchListTile,
    'Allow spoilers for Fixture Catalog Collision',
  );
  expect(tester.widget<SwitchListTile>(spoiler).value, isFalse);
  await tester.ensureVisible(spoiler);
  expect(spoiler.hitTestable(), findsOneWidget);
  await _capture(tester, '28k-discussion-spoilers-off');

  if (_visuals && Platform.isAndroid) {
    await _captureAtLogicalViewport(
      tester,
      const Size(320, 640),
      '28k1-discussion-spoilers-off-narrow',
      beforeCapture: () async {
        await tester.ensureVisible(field('Exact title'));
        await tester.pumpAndSettle();
        expect(field('Exact title').hitTestable(), findsOneWidget);
        await _capture(tester, '28k1-discussion-spoilers-off-narrow');
      },
    );
    await _captureAtLogicalViewport(
      tester,
      const Size(800, 850),
      '28k2-discussion-spoilers-off-wide',
      beforeCapture: () async {
        await tester.ensureVisible(spoiler);
        await tester.pumpAndSettle();
        expect(spoiler.hitTestable(), findsOneWidget);
        await _capture(tester, '28k2-discussion-spoilers-off-wide');
      },
    );
    tester.platformDispatcher.textScaleFactorTestValue = 2;
    try {
      tester.testTextInput.hide();
      await tester.pumpAndSettle();
      final mediaType = find.byType(DropdownButtonFormField<String>);
      await tester.ensureVisible(mediaType);
      await tester.pumpAndSettle();
      expect(mediaType.hitTestable(), findsOneWidget);
      await tester.ensureVisible(field('Exact title'));
      await tester.pumpAndSettle();
      expect(field('Exact title').hitTestable(), findsOneWidget);
      await _capture(tester, '28k3-discussion-large-text-fields');
      await tester.ensureVisible(field('Release year (optional)'));
      await tester.pumpAndSettle();
      expect(field('Release year (optional)').hitTestable(), findsOneWidget);
      await tester.ensureVisible(spoiler);
      await tester.pumpAndSettle();
      expect(spoiler.hitTestable(), findsOneWidget);
      expect(find.text('Done').hitTestable(), findsOneWidget);
      await _capture(tester, '28k4-discussion-large-text-spoiler-off');
      final optionsScroll = find
          .descendant(
            of: find.byType(AlertDialog),
            matching: find.byType(Scrollable),
          )
          .first;
      await tester.drag(optionsScroll, const Offset(0, 700));
      await tester.pumpAndSettle();
      await tester.ensureVisible(field('Exact title'));
      await tester.pumpAndSettle();
      expect(field('Exact title').hitTestable(), findsOneWidget);
      await tester.ensureVisible(mediaType);
      await tester.pumpAndSettle();
      expect(mediaType.hitTestable(), findsOneWidget);
    } finally {
      tester.platformDispatcher.clearTextScaleFactorTestValue();
      await tester.pumpAndSettle();
    }
  }

  await tester.tap(find.text('Done'));
  await tester.pumpAndSettle();
  await tester.enterText(find.byType(TextField).last, 'What have I reached?');
  await _tapFinder(tester, find.byTooltip('Send message'));
  await _visible(
    tester,
    'I found a matching title. What have you reached so far? I’ll keep the conversation within that point.',
  );
  await _capture(tester, '28l-discussion-unknown-progress');
  if (_visuals && Platform.isAndroid) {
    await _captureAtLogicalViewport(
      tester,
      const Size(320, 640),
      '28l1-discussion-unknown-progress-narrow',
    );
    await _captureAtLogicalViewport(
      tester,
      const Size(800, 850),
      '28l2-discussion-unknown-progress-wide',
    );
    tester.platformDispatcher.textScaleFactorTestValue = 2;
    try {
      await tester.pumpAndSettle();
      await _capture(tester, '28l3-discussion-unknown-progress-large-text');
    } finally {
      tester.platformDispatcher.clearTextScaleFactorTestValue();
      await tester.pumpAndSettle();
    }
  }
}

Future<void> _verifyNextPick(
  WidgetTester tester, {
  required List<Map<String, Object?>> feedbackRequests,
  required List<Map<String, Object?>> feedbackResponses,
}) async {
  Finder optionSwitch(String label) =>
      find.widgetWithText(SwitchListTile, label);

  Finder dropdown(String label) => find.byWidgetPredicate(
    (widget) =>
        widget is DropdownButtonFormField<String> &&
        widget.decoration.labelText == label,
  );

  Future<void> choose(String label, String option) async {
    final control = dropdown(label);
    await tester.ensureVisible(control);
    await tester.pumpAndSettle();
    expect(control.hitTestable(), findsOneWidget);
    await tester.tap(control);
    await tester.pumpAndSettle();
    final menuItem = find.text(option).last;
    await tester.ensureVisible(menuItem);
    await tester.tap(menuItem);
    await tester.pumpAndSettle();
  }

  Future<void> setFilters({required String genre}) async {
    final options = find.byTooltip('Conversation options');
    if (options.evaluate().isNotEmpty) {
      await _tapFinder(tester, options);
    } else {
      final refine = find.text('Refine filters').last;
      expect(refine, findsOneWidget);
      await _tapFinder(tester, refine);
    }
    await _visible(tester, 'Find one thing to watch');
    final library = optionSwitch('Use my SIMKL library');
    await tester.ensureVisible(library);
    if (!tester.widget<SwitchListTile>(library).value) {
      await tester.tap(library);
      await tester.pumpAndSettle();
    }
    final nextPick = optionSwitch('Find one thing to watch');
    await tester.ensureVisible(nextPick);
    if (!tester.widget<SwitchListTile>(nextPick).value) {
      await tester.tap(nextPick);
      await tester.pumpAndSettle();
    }
    await choose('Genre (optional)', genre);
    await choose('Media type (optional)', 'Movie');
    await _tap(tester, 'Done');
  }

  Finder composer = find.byWidgetPredicate(
    (widget) =>
        widget is TextField && widget.decoration?.hintText == 'Message Milo',
  );
  Future<void> send(String text, String expectedReply) async {
    await tester.enterText(composer, text);
    await _tapFinder(tester, find.byTooltip('Send message'));
    await _visible(tester, expectedReply);
  }

  await setFilters(genre: 'Mystery');
  await send(
    'Pick one Mystery movie for me.',
    'Here’s one option to consider.',
  );
  await _visible(tester, 'Matches the Mystery genre you asked for.');
  final pickTitle = find.text('Fixture Catalog Collision');
  expect(pickTitle, findsOneWidget);
  expect(
    find.ancestor(of: pickTitle, matching: find.byType(DiscoveryCard)),
    findsOneWidget,
  );
  await _capture(tester, '29-next-pick-one-card');
  await _tapFinder(tester, find.byTooltip('Conversation options'));
  final nextPickSwitch = optionSwitch('Find one thing to watch');
  expect(tester.widget<SwitchListTile>(nextPickSwitch).value, isFalse);
  expect(dropdown('Genre (optional)'), findsNothing);
  await _tap(tester, 'Done');
  if (_visuals && Platform.isAndroid) {
    await _captureAtLogicalViewport(
      tester,
      const Size(320, 640),
      '29a-next-pick-one-card-narrow',
    );
    await _captureAtLogicalViewport(
      tester,
      const Size(800, 850),
      '29b-next-pick-one-card-wide',
    );
    tester.platformDispatcher.textScaleFactorTestValue = 2;
    try {
      // Re-layout the existing conversation before asking the list to scroll:
      // large text changes the height of every earlier turn as well.
      await tester.pumpAndSettle();
      final result = find.text('Matches the Mystery genre you asked for.');
      await Scrollable.ensureVisible(
        tester.element(result),
        alignment: 0.5,
        duration: Duration.zero,
      );
      await tester.pumpAndSettle();
      final resultRect = tester.getRect(result);
      final viewport =
          Offset.zero &
          (tester.view.physicalSize / tester.view.devicePixelRatio);
      expect(viewport.contains(resultRect.center), isTrue);
      await _capture(tester, '29c1-next-pick-large-text-reason');
      final notForMe = find.byKey(const ValueKey('feedback-not-for-me')).last;
      await tester.ensureVisible(notForMe);
      await tester.pumpAndSettle();
      expect(notForMe.hitTestable(), findsOneWidget);
      await _capture(tester, '29c2-next-pick-large-text-feedback');
    } finally {
      tester.platformDispatcher.clearTextScaleFactorTestValue();
      await tester.pumpAndSettle();
    }
  }

  final pickControl = find.byKey(const ValueKey('feedback-not-for-me')).last;
  await tester.ensureVisible(pickControl);
  await tester.pumpAndSettle();
  expect(pickControl.hitTestable(), findsOneWidget);
  final requestStart = feedbackRequests.length;
  final responseStart = feedbackResponses.length;
  await tester.tap(pickControl);
  await _visible(tester, 'Optional reason');
  await _tap(tester, 'Not my genre');
  await _tap(tester, 'Send feedback');
  await _waitUntil(tester, () => feedbackRequests.length == requestStart + 1);
  await _waitUntil(tester, () => feedbackResponses.length == responseStart + 1);
  await _visible(tester, 'Feedback saved.');
  await _capture(tester, '29d-next-pick-not-for-me-saved');

  await setFilters(genre: 'Comedy');
  await send(
    'Pick one Comedy movie for me.',
    'I couldn’t find a match in the available titles. Would you like to try another genre or media type?',
  );
  final noFitRefine = find.text('Refine filters').last;
  await tester.ensureVisible(noFitRefine);
  await tester.pumpAndSettle();
  expect(noFitRefine.hitTestable(), findsOneWidget);
  await _capture(tester, '29e-next-pick-no-fit');
  if (_visuals && Platform.isAndroid) {
    await _captureAtLogicalViewport(
      tester,
      const Size(320, 640),
      '29f-next-pick-no-fit-narrow',
    );
    await _captureAtLogicalViewport(
      tester,
      const Size(800, 850),
      '29g-next-pick-no-fit-wide',
    );
  }

  await setFilters(genre: 'Any genre');
  await send(
    'What next?',
    'Tell me a genre or media type, or turn on Taste Memory if you want me to use saved preferences.',
  );
  final uncertainTonight = find.text('Browse Tonight options').last;
  await tester.ensureVisible(uncertainTonight);
  await tester.pumpAndSettle();
  expect(uncertainTonight.hitTestable(), findsOneWidget);
  await _capture(tester, '29h-next-pick-uncertain');
  if (_visuals && Platform.isAndroid) {
    await _captureAtLogicalViewport(
      tester,
      const Size(320, 640),
      '29i-next-pick-uncertain-narrow',
    );
    await _captureAtLogicalViewport(
      tester,
      const Size(800, 850),
      '29j-next-pick-uncertain-wide',
    );
    tester.platformDispatcher.textScaleFactorTestValue = 2;
    try {
      await tester.pumpAndSettle();
      final refine = find.text('Refine filters').last;
      await tester.ensureVisible(refine);
      await tester.pumpAndSettle();
      expect(refine.hitTestable(), findsOneWidget);
      final tonight = find.text('Browse Tonight options').last;
      await tester.ensureVisible(tonight);
      await tester.pumpAndSettle();
      expect(tonight.hitTestable(), findsOneWidget);
      await _capture(tester, '29k-next-pick-uncertain-large-text-actions');
    } finally {
      tester.platformDispatcher.clearTextScaleFactorTestValue();
      await tester.pumpAndSettle();
    }
  }
  final browseTonight = find.text('Browse Tonight options').last;
  await tester.ensureVisible(browseTonight);
  await tester.tap(browseTonight);
  await tester.pumpAndSettle();
  await _visible(tester, "Tonight's pick");
}

Future<void> _verifyTasteStatements(WidgetTester tester) async {
  Future<void> capturePendingProposal(String name) async {
    final heading = find.text('Save this preference?');
    final save = find.text('Save preference');
    await tester.ensureVisible(heading);
    await tester.pumpAndSettle();
    expect(heading.hitTestable(), findsOneWidget);
    expect(save.hitTestable(), findsOneWidget);
    await _capture(tester, name);
  }

  Future<void> savedStatus() async {
    final statuses = find.text('Saved to Taste memory.');
    await _waitUntil(tester, () => statuses.evaluate().isNotEmpty);
    final latest = statuses.last;
    await tester.ensureVisible(latest);
    expect(latest, findsOneWidget);
  }

  Future<void> send(String message, String cardHeading) async {
    await tester.enterText(find.byType(TextField), message);
    await _tapFinder(tester, find.byTooltip('Send message'));
    await _visible(tester, cardHeading);
  }

  await send('I love slow mysteries', 'Save this preference?');
  await capturePendingProposal('28d-taste-explicit-pending');
  if (_visuals && Platform.isAndroid) {
    await _captureAtLogicalViewport(
      tester,
      const Size(320, 640),
      '28d1-taste-explicit-narrow',
      beforeCapture: () => capturePendingProposal('28d1-taste-explicit-narrow'),
    );
    await _captureAtLogicalViewport(
      tester,
      const Size(800, 850),
      '28d2-taste-explicit-wide',
      beforeCapture: () => capturePendingProposal('28d2-taste-explicit-wide'),
    );
    tester.platformDispatcher.textScaleFactorTestValue = 2.0;
    try {
      await tester.pumpAndSettle();
      await capturePendingProposal('28d3-taste-explicit-large-text');
    } finally {
      tester.platformDispatcher.clearTextScaleFactorTestValue();
      await tester.pumpAndSettle();
    }
  }
  await _tap(tester, 'Save preference');
  await savedStatus();
  await _capture(tester, '28e-taste-explicit-saved');

  await send('Maybe I like mysteries', 'Save this preference?');
  await _capture(tester, '28f-taste-inferred-pending');
  await _tap(tester, 'Save preference');
  await savedStatus();
  await _capture(tester, '28g-taste-inferred-confirmed');

  await send(
    'I like mysteries, but I prefer fair-play mysteries',
    'Update your saved preference?',
  );
  await _visible(tester, 'Before: mysteries');
  await _visible(tester, 'After: fair-play mysteries');
  await _capture(tester, '28h-taste-correction-pending');
  await _tap(tester, 'Save preference');
  await savedStatus();
  await _capture(tester, '28i-taste-correction-saved');
  await _verifyTasteMemoryCorrection(tester);
}

Future<void> _verifyTasteMemoryCorrection(WidgetTester tester) async {
  await tester.pageBack();
  await _visible(tester, 'Saved conversations');
  await _tapFinder(tester, find.byTooltip('Library'));
  await _visibleLibrary(tester);
  await _tapFinder(tester, find.byTooltip('Profile'));
  await _visible(tester, 'Instance Member');
  await _tap(tester, 'Taste memory');
  await _visible(tester, 'Like slow mysteries');
  await _visible(tester, 'Like fair-play mysteries');
  expect(find.text('Like mysteries'), findsNothing);
  await _visible(tester, 'You corrected this preference');
  await _capture(tester, '28j-taste-memory-correction-source');
  await _tapFinder(tester, find.byTooltip('Back to profile'));
  await _visible(tester, 'Instance Member');
  await _tap(tester, 'Library');
  await _visibleLibrary(tester);
  await _tapFinder(tester, find.byTooltip('Conversations'));
  await _visible(tester, '6 turns');
  await _tap(tester, '6 turns');
  await _visible(tester, 'Conversation');
}

Future<void> _verifyConversation(
  WidgetTester tester,
  FixtureVoiceInput voice, {
  required bool modelDisabled,
  required bool speechDisabled,
  required bool actions,
  required Future<Map<String, Object?>> Function(String) fixtureStats,
  bool conversationOnly = false,
  bool chatTonightAI = false,
  required Future<void> Function() reopen,
  required VoidCallback beforeFirstChatTurn,
  required bool Function() legacyConversationImpressionWasRemoved,
  required List<Map<String, Object?>> feedbackRequests,
  required List<Map<String, Object?>> feedbackResponses,
  required VoidCallback holdFeedbackRequest,
  required VoidCallback releaseFeedbackRequest,
  required VoidCallback failNextFeedbackRequest,
  required Future<void> Function(
    Map<String, Object?> request,
    Map<String, Object?> response,
  )
  replayFeedbackRequest,
}) async {
  final composer = find.byWidgetPredicate(
    (widget) =>
        widget is TextField && widget.decoration?.hintText == 'Message Milo',
  );
  const typed = 'Give me a short sci-fi show';
  const firstReply = 'Here’s a title to consider. What do you think?';
  const spoken = 'Something lighter';
  const secondReply = 'Here’s a title to consider. What do you think?';
  Future<void> tapTooltip(String tooltip) async {
    final button = find.byTooltip(tooltip);
    await _waitUntil(tester, () => button.evaluate().isNotEmpty);
    await tester.ensureVisible(button);
    await tester.tap(button);
    await tester.pump();
  }

  Future<void> closeConversationOptions() async {
    await _tap(tester, 'Done');
    await tester.pumpAndSettle();
    await _waitUntil(tester, () => find.byType(AlertDialog).evaluate().isEmpty);
  }

  await tapTooltip('Conversations');
  await _visible(tester, 'No saved conversations yet.');
  await _capture(tester, '25-conversation-history');
  if (modelDisabled) {
    final button = find.ancestor(
      of: find.text('New conversation'),
      matching: find.byWidgetPredicate((widget) => widget is FilledButton),
    );
    expect(tester.widget<FilledButton>(button).onPressed, isNull);
    await tester.pageBack();
    await _visibleLibrary(tester);
    return;
  }
  await _tap(tester, 'New conversation');
  await _visible(tester, 'Conversation');
  await _waitUntil(tester, () => composer.evaluate().isNotEmpty);
  if (actions) {
    await tester.enterText(composer, 'I love slow mysteries');
    await tapTooltip('Send message');
    await _visible(tester, 'I love slow mysteries');
    await _visible(
      tester,
      'Taste Memory is off. Turn it on in settings if you want me to remember preferences you confirm.',
    );
    final sendButton = find.byWidgetPredicate(
      (widget) => widget is IconButton && widget.tooltip == 'Send message',
    );
    await _waitUntil(
      tester,
      () => tester.widget<IconButton>(sendButton).onPressed != null,
    );
    expect(find.text('Save this preference?'), findsNothing);
    await _capture(tester, '25a-taste-memory-disabled-no-proposal');
    await tester.pageBack();
    await _visible(tester, 'Saved conversations');
    await tapTooltip('Library');
    await _visibleLibrary(tester);
    await _enableTasteMemoryFromLibrary(tester);
    await tapTooltip('Conversations');
    await _visible(tester, 'Saved conversations');
    final oneTurn = find.text('1 turn');
    await _waitUntil(tester, () => oneTurn.evaluate().isNotEmpty);
    await _tapFinder(tester, oneTurn);
    await _visible(tester, 'Conversation');
    await _waitUntil(tester, () => composer.evaluate().isNotEmpty);
  }
  await tester.enterText(composer, typed);
  beforeFirstChatTurn();
  await tapTooltip('Send message');
  await _visible(tester, firstReply);
  await _waitUntil(tester, legacyConversationImpressionWasRemoved);
  expect(legacyConversationImpressionWasRemoved(), isTrue);
  final chatMissingControl = _missingChatFeedbackControl('9111');
  await _waitUntil(
    tester,
    () => find
        .descendant(
          of: chatMissingControl,
          matching: find.text('Feedback unavailable'),
        )
        .evaluate()
        .isNotEmpty,
  );
  expect(chatMissingControl, findsOneWidget);
  await _centerFeedbackCard(tester, chatMissingControl);
  expect(
    find.descendant(
      of: chatMissingControl,
      matching: find.text('Feedback unavailable'),
    ),
    findsOneWidget,
  );
  await _captureFeedbackEvidence(
    tester,
    'feedback-chat-missing-impression',
    state: 'old-chat-response-missing-impression-unavailable',
    fixture: 'synthetic-old-chat-response-with-impression-id-removed',
  );
  await _capture(tester, '26-conversation-reply');
  await _captureKeyboard(tester);
  await tapTooltip('Conversation options');
  await _visible(tester, 'Use earlier messages');
  await _capture(tester, '27-conversation-options');
  await _tap(tester, 'Use earlier messages');
  await closeConversationOptions();
  if (conversationOnly) {
    await tester.enterText(composer, spoken);
    await tapTooltip('Send message');
  } else {
    await tapTooltip('Voice input');
    if (speechDisabled) {
      await _visible(
        tester,
        'Voice is disabled on this instance. You can still type.',
      );
      expect(find.text('Press to talk'), findsNothing);
      await tapTooltip('Close voice input');
      await tester.enterText(composer, spoken);
      await tapTooltip('Send message');
    } else {
      voice.calls.clear();
      await _tap(tester, 'Press to talk');
      await _tap(tester, 'Stop recording');
      await _visible(tester, spoken);
      await _visible(
        tester,
        'Transcript added to the message. Review it before sending.',
      );
      expect(tester.widget<TextField>(composer).controller!.text, spoken);
      expect(voice.calls, isNot(contains('speak:$secondReply')));
      await tapTooltip('Send message');
      await _visible(tester, secondReply);
      await _waitUntil(
        tester,
        () => voice.calls.contains('speak:$secondReply'),
      );
    }
  }
  final latestReply = _replyInConversationTurn(spoken, secondReply);
  await _waitUntil(tester, () => latestReply.evaluate().isNotEmpty);
  expect(latestReply, findsOneWidget);
  await tester.ensureVisible(latestReply);
  await tester.pumpAndSettle();
  await _capture(tester, '28-conversation-refinement');
  final chatControl = _chatFeedbackControl('9111', requireImpressionId: true);
  await tester.ensureVisible(chatControl);
  await _centerFeedbackCard(tester, chatControl);
  final chatCardColumn = find
      .ancestor(of: chatControl, matching: find.byType(Column))
      .first;
  final card = find.descendant(
    of: chatCardColumn,
    matching: find.byWidgetPredicate(
      (widget) =>
          widget is DiscoveryCard &&
          widget.item.title.key.type.name == 'show' &&
          widget.item.title.key.id == '9111',
    ),
  );
  expect(card, findsOneWidget);
  expect(chatControl, findsOneWidget);
  final chatLoved = find.descendant(
    of: chatControl,
    matching: find.byKey(const ValueKey('feedback-loved')),
  );
  expect(chatLoved, findsOneWidget);
  await _centerFeedbackCard(tester, chatControl);
  await _captureFeedbackEvidence(
    tester,
    'feedback-chat-idle',
    state: 'idle-all-actions-visible',
    fixture: 'simkl-local-member-654321-chat-show-9111',
  );
  await _captureFeedbackProfile(
    tester,
    const Size(320, 640),
    'feedback-chat-tight-large-light',
    state: 'idle-all-actions-visible-tight-large-text',
    brightness: Brightness.light,
    textScale: 1.5,
    fixture: 'simkl-local-member-654321-chat-show-9111',
    prepare: () async {
      await _centerFeedbackCard(tester, chatControl);
      for (final actionKey in const [
        'feedback-loved',
        'feedback-not-for-me',
        'feedback-not-tonight',
      ]) {
        expect(
          find
              .descendant(
                of: chatControl,
                matching: find.byKey(ValueKey(actionKey)),
              )
              .hitTestable(),
          findsOneWidget,
          reason: '$actionKey should be tappable at narrow large text.',
        );
      }
      expect(
        find
            .descendant(
              of: chatCardColumn,
              matching: find.text(_collisionTitle),
            )
            .hitTestable(),
        findsOneWidget,
        reason:
            'The narrow large-text capture should identify its target card.',
      );
    },
  );
  final chatFeedbackCount = feedbackResponses.length;
  final chatRequestCount = feedbackRequests.length;
  holdFeedbackRequest();
  failNextFeedbackRequest();
  final chatNotTonight = find.descendant(
    of: chatControl,
    matching: find.byKey(const ValueKey('feedback-not-tonight')),
  );
  await _centerFeedbackCard(tester, chatControl);
  await tester.tap(chatNotTonight);
  await _waitUntil(
    tester,
    () => feedbackRequests.length == chatRequestCount + 1,
  );
  await _waitUntil(
    tester,
    () => find
        .descendant(of: chatControl, matching: find.text('Saving feedback…'))
        .evaluate()
        .isNotEmpty,
  );
  await _centerFeedbackCard(tester, chatControl);
  expect(
    tester
        .widget<Semantics>(
          find.descendant(
            of: chatControl,
            matching: find.byKey(const ValueKey('feedback-status')),
          ),
        )
        .properties
        .liveRegion,
    isTrue,
  );
  await _captureFeedbackEvidence(
    tester,
    'feedback-chat-pending',
    state: 'pending-controlled-request',
    fixture: 'simkl-local-member-654321-chat-show-9111',
  );
  releaseFeedbackRequest();
  await _waitUntil(
    tester,
    () => feedbackResponses.length == chatFeedbackCount + 1,
  );
  expect(feedbackResponses[chatFeedbackCount]['status'], 503);
  final chatFailedRequest = feedbackRequests[chatRequestCount];
  await _waitUntil(
    tester,
    () => find
        .descendant(
          of: chatControl,
          matching: find.text('Couldn’t save feedback. Try again.'),
        )
        .evaluate()
        .isNotEmpty,
  );
  await _centerFeedbackCard(tester, chatControl);
  await _captureFeedbackEvidence(
    tester,
    'feedback-chat-error',
    state: 'controlled-503-error-retry-available',
    fixture:
        'synthetic-chat-${chatFailedRequest['media_type']}-${chatFailedRequest['simkl_item_id']}-controlled-feedback-503',
  );
  final chatRetry = find.descendant(
    of: chatControl,
    matching: find.byKey(const ValueKey('feedback-retry')),
  );
  await _centerFeedbackCard(tester, chatControl);
  await tester.ensureVisible(chatRetry);
  await tester.tap(chatRetry);
  await _waitUntil(
    tester,
    () => feedbackRequests.length == chatRequestCount + 2,
  );
  await _waitUntil(
    tester,
    () => feedbackResponses.length == chatFeedbackCount + 2,
  );
  expect(feedbackRequests[chatRequestCount + 1], chatFailedRequest);
  expect(feedbackResponses[chatFeedbackCount + 1]['status'], 200);
  await replayFeedbackRequest(
    feedbackRequests[chatRequestCount + 1],
    feedbackResponses[chatFeedbackCount + 1]['body'] as Map<String, Object?>,
  );
  await _waitUntil(
    tester,
    () => find
        .descendant(
          of: chatControl,
          matching: find.text('Saved for this session only.'),
        )
        .evaluate()
        .isNotEmpty,
  );
  await _centerFeedbackCard(tester, chatControl);
  await _captureFeedbackEvidence(
    tester,
    'feedback-chat-success',
    state: 'retry-success-same-request-id',
    fixture: 'simkl-local-member-654321-chat-show-9111',
  );
  if (conversationOnly) {
    if (actions) await _verifyTasteStatements(tester);
    await _verifyDiscussionContext(tester);
    if (chatTonightAI) {
      final composer = find.byWidgetPredicate(
        (widget) =>
            widget is TextField &&
            widget.decoration?.hintText == 'Message Milo',
      );
      await tapTooltip('Conversation options');
      await _visible(tester, 'Find one thing to watch');
      final nextPick = find.widgetWithText(
        SwitchListTile,
        'Find one thing to watch',
      );
      if (!tester.widget<SwitchListTile>(nextPick).value) {
        await tester.ensureVisible(nextPick);
        await tester.tap(nextPick);
        await tester.pumpAndSettle();
      }
      final mode = find.byKey(const ValueKey('conversation-next-pick-mode'));
      await tester.ensureVisible(mode);
      await tester.tap(find.text('AI Tonight'));
      await tester.pumpAndSettle();
      final libraryEvidence = find.byKey(
        const ValueKey('conversation-next-pick-library'),
      );
      await tester.ensureVisible(libraryEvidence);
      expect(tester.widget<SwitchListTile>(libraryEvidence).value, isFalse);
      await _tap(tester, 'Done');
      final beforeAISelection = await fixtureStats('654321');
      final beforeModelRequests = beforeAISelection['model_requests'] as int;
      await tester.enterText(composer, 'What should I watch next?');
      await tapTooltip('Send message');
      final badge = find.byKey(const ValueKey('conversation-ai-pick-badge'));
      await _waitUntil(tester, () => badge.evaluate().isNotEmpty);
      expect(badge, findsOneWidget);
      final aiTurn = find
          .ancestor(
            of: badge,
            matching: find.byWidgetPredicate(
              (widget) => widget is Padding && widget.key is ValueKey<String>,
            ),
          )
          .first;
      final groundedCards = find.descendant(
        of: aiTurn,
        matching: find.byType(DiscoveryCard),
      );
      expect(groundedCards, findsOneWidget);
      final groundedCard = tester.widget<DiscoveryCard>(groundedCards);
      expect(groundedCard.item.title.title, contains('Fixture'));
      expect(groundedCard.item.title.key.id, matches(RegExp(r'^[1-9]\d*$')));
      expect(groundedCard.item.title.title, isNotEmpty);
      expect(groundedCard.reason, isNotEmpty);
      final afterAISelection = await fixtureStats('654321');
      final afterModelRequests = afterAISelection['model_requests'] as int;
      expect(afterModelRequests - beforeModelRequests, 1);
      await _capture(tester, 'chat-tonight-ai-grounded-card');
    }
    if (actions) {
      await _verifyNextPick(
        tester,
        feedbackRequests: feedbackRequests,
        feedbackResponses: feedbackResponses,
      );
    }
    return;
  }
  await _tapFinder(tester, card);
  await _visible(tester, 'Title details');
  await tester.pumpAndSettle();
  final conversationTitlePreview = _catalogPreview();
  expect(
    find.descendant(
      of: conversationTitlePreview,
      matching: find.text('TV show · 2023'),
    ),
    findsOneWidget,
  );
  expect(
    find.descendant(
      of: conversationTitlePreview,
      matching: find.text('Movie · 2024'),
    ),
    findsNothing,
  );
  await _capture(tester, '28b-conversation-title-preview');
  await _tapFinder(
    tester,
    find.byKey(const ValueKey('catalog-expand-details')),
  );
  final conversationTitleDetails = find.descendant(
    of: find.byType(TitleDetailsScreen),
    matching: find.text('TV show · 2023'),
  );
  await _waitUntil(
    tester,
    () => conversationTitleDetails.evaluate().isNotEmpty,
  );
  expect(conversationTitleDetails, findsOneWidget);
  await _capture(tester, '28c-conversation-title-details');
  await _tapFinder(tester, find.byTooltip('Back').last);
  await tester.pumpAndSettle();
  await _visible(tester, 'Conversation');
  if (actions) await _verifyTasteStatements(tester);
  if (actions) {
    await tapTooltip('Conversation options');
    await _tap(tester, 'Use my SIMKL library');
    await closeConversationOptions();
    await _waitUntil(tester, () => composer.evaluate().isNotEmpty);
    await tester.enterText(
      composer,
      'Add the show Fixture Catalog Collision to my Watchlist',
    );
    await tapTooltip('Send message');
    await _visible(tester, 'Set to Plan to watch');
    await _visible(tester, _collisionShow);
    await _visible(tester, 'Confirm');
    await _captureAction(tester, '29-conversation-watchlist-proposal');
    await _tap(tester, 'Confirm');
    await _tap(tester, 'Verify on SIMKL');
    await _visible(tester, 'Verified on SIMKL.');
    await _captureAction(tester, '30-conversation-watchlist-verified');
    await tapTooltip('Voice input');
    await tester.runAsync(
      () => Future<void>.delayed(const Duration(milliseconds: 2200)),
    );
    voice.calls.clear();
    await _tap(tester, 'Press to talk');
    await _tap(tester, 'Stop recording');
    await _visible(tester, _actionEpisode);
    await _visible(tester, 'Season 2, Episode 4');
    await _visible(tester, 'Confirm');
    await _waitUntil(
      tester,
      () => voice.calls.any(
        (call) =>
            call.startsWith('speak:Mark episode watched. $_actionSeries.') &&
            call.contains('$_actionEpisode. Season 2, Episode 4.'),
      ),
    );
    final spokenProposal = voice.calls.singleWhere(
      (call) => call.startsWith('speak:Mark episode watched. $_actionSeries.'),
    );
    expect(
      spokenProposal,
      startsWith('speak:Mark episode watched. $_actionSeries. TV show'),
    );
    expect(spokenProposal, contains('$_actionEpisode. Season 2, Episode 4.'));
    expect(spokenProposal, contains('tap Confirm'));
    await _captureAction(tester, '31-conversation-episode-proposal');
    if (_visuals) {
      tester.platformDispatcher.textScaleFactorTestValue = 1.55;
      try {
        await tester.pumpAndSettle();
        await _visible(tester, 'Confirm');
        await _captureAction(tester, '31b-conversation-episode-large-text');
      } finally {
        tester.platformDispatcher.clearTextScaleFactorTestValue();
        await tester.pumpAndSettle();
      }
    }
    await tester.runAsync(
      () => Future<void>.delayed(const Duration(milliseconds: 2200)),
    );
    await tapTooltip('Voice input');
    final beforeVoiceTranscript = await fixtureStats('654321');
    await _tap(tester, 'Press to talk');
    await _tap(tester, 'Stop recording');
    expect(
      voice.calls.sublist(voice.calls.indexOf(spokenProposal) + 1),
      containsAllInOrder(['stopSpeaking', 'start', 'finish']),
    );
    await _visible(
      tester,
      'Transcript added to the message. Review it before sending.',
    );
    expect(tester.widget<TextField>(composer).controller!.text, 'yes');
    expect(find.text('Confirm'), findsOneWidget);
    expect(await fixtureStats('654321'), beforeVoiceTranscript);
    await _tap(tester, 'Confirm');
    await _visible(tester, 'Update sent');
    await _visible(tester, 'Verify on SIMKL');
    await _captureAction(tester, '32-conversation-episode-unverified');
    await _tap(tester, 'Verify on SIMKL');
    final watched = _proposalProof(ProposalAction.episodeWatched);
    await _waitUntil(tester, () => watched.evaluate().isNotEmpty);
    expect(watched, findsOneWidget);
    await _captureAction(tester, '33-conversation-episode-verified');
  }
  final turnCount = actions ? '8 turns' : '2 turns';
  await tester.pageBack();
  await _visible(tester, turnCount);
  await _capture(tester, '33b-conversation-history-saved');
  await tester.pumpWidget(const SizedBox.shrink());
  await tester.pumpAndSettle();
  await reopen();
  await _tapFinder(tester, find.byTooltip('Library'));
  await tapTooltip('Conversations');
  await _tap(tester, turnCount);
  await _visible(tester, typed);
  final reopenedTimeline = find
      .descendant(of: find.byType(ListView), matching: find.byType(Scrollable))
      .first;
  final savedQuestion = find.text(spoken);
  await tester.scrollUntilVisible(
    savedQuestion,
    280,
    scrollable: reopenedTimeline,
  );
  final savedReply = _replyInConversationTurn(spoken, secondReply);
  expect(savedReply, findsOneWidget);
  await tester.ensureVisible(savedReply);
  await tester.pumpAndSettle();
  if (actions) {
    final timeline = find
        .descendant(
          of: find.byType(ListView),
          matching: find.byType(Scrollable),
        )
        .first;
    for (final action in ProposalAction.values) {
      final proof = _proposalProof(action);
      await tester.scrollUntilVisible(proof, 280, scrollable: timeline);
      expect(proof, findsOneWidget);
    }
  }
  await tester.pageBack();
  await _visible(tester, turnCount);
  final delete = find.byWidgetPredicate(
    (widget) =>
        widget is IconButton &&
        (widget.tooltip?.startsWith('Delete conversation from') ?? false),
  );
  await tester.tap(delete);
  await _visible(tester, 'Delete conversation?');
  await _capture(tester, '34-delete-conversation-dialog');
  await _tap(tester, 'Delete');
  await _visible(tester, 'No saved conversations yet.');
  await _tapFinder(tester, find.byTooltip('Library'));
  await _visibleLibrary(tester);
}

Future<void> _exerciseDiscoverFeedback(
  WidgetTester tester, {
  required VoidCallback failNext,
  required VoidCallback holdRequest,
  required VoidCallback releaseRequest,
  required List<Map<String, Object?>> requests,
  required List<Map<String, Object?>> responses,
  required Future<void> Function(
    Map<String, Object?> request,
    Map<String, Object?> response,
  )
  replay,
}) async {
  final controlRoots = find.byType(RecommendationFeedbackControls);
  expect(controlRoots, findsWidgets);
  final firstWidget = tester.widget<RecommendationFeedbackControls>(
    controlRoots.first,
  );
  final firstFixture =
      'simkl-local-member-654321-discover-${firstWidget.mediaType.name}-${firstWidget.simklItemId}';
  final firstControlKey = firstWidget.key!;
  final secondControlKey = tester
      .widget<RecommendationFeedbackControls>(controlRoots.at(1))
      .key!;
  final firstControl = find.byKey(firstControlKey);
  final secondControl = find.byKey(secondControlKey);
  Finder inControl(Finder control, String key) =>
      find.descendant(of: control, matching: find.byKey(ValueKey(key)));
  Finder textInControl(Finder control, String text) =>
      find.descendant(of: control, matching: find.text(text));
  final loved = inControl(firstControl, 'feedback-loved');
  expect(find.byKey(const ValueKey('feedback-loved')), findsWidgets);
  await _centerFeedbackCard(tester, firstControl);
  await _captureFeedbackEvidence(
    tester,
    'feedback-discover-idle',
    state: 'idle-all-actions-visible',
    fixture: firstFixture,
  );
  await _captureFeedbackProfile(
    tester,
    const Size(320, 640),
    'feedback-discover-tight-1x-light',
    state: 'idle-all-actions-visible-tight-1x',
    brightness: Brightness.light,
    textScale: 1,
    fixture: firstFixture,
  );
  await _captureFeedbackProfile(
    tester,
    const Size(800, 850),
    'feedback-discover-wide-large-dark',
    state: 'idle-all-actions-visible-wide-large',
    brightness: Brightness.dark,
    textScale: 2,
    fixture: firstFixture,
  );

  final requestCount = requests.length;
  final responseCount = responses.length;
  holdRequest();
  await _centerFeedbackCard(tester, firstControl);
  await tester.tap(loved);
  await _waitUntil(tester, () => requests.length == requestCount + 1);
  final discoverFixture =
      'simkl-local-member-654321-discover-${requests[requestCount]['media_type']}-${requests[requestCount]['simkl_item_id']}';
  expect(requests[requestCount]['simkl_item_id'], isNotNull);
  await _waitUntil(
    tester,
    () => textInControl(firstControl, 'Saving feedback…').evaluate().isNotEmpty,
  );
  await _centerFeedbackCard(tester, firstControl);
  await _captureFeedbackEvidence(
    tester,
    'feedback-discover-pending',
    state: 'pending-controlled-request',
    fixture: discoverFixture,
  );
  releaseRequest();
  await _waitUntil(tester, () => responses.length == responseCount + 1);
  await _waitUntil(
    tester,
    () => textInControl(firstControl, 'Feedback saved.').evaluate().isNotEmpty,
  );
  await _centerFeedbackCard(tester, firstControl);
  await _captureFeedbackEvidence(
    tester,
    'feedback-discover-success',
    state: 'success',
    fixture: discoverFixture,
  );
  final request = requests[requestCount];
  final response = responses[responseCount];
  expect(response['status'], 200);
  expect(response['request'], request);
  expect(request['action'], 'loved');
  await replay(request, response['body'] as Map<String, Object?>);

  // The fixture returns one controlled 503; retry must replay the same ID and
  // body, while the successful retry creates only one accepted feedback row.
  final retryCount = requests.length;
  final retryResponseCount = responses.length;
  final secondCardNotForMe = inControl(secondControl, 'feedback-not-for-me');
  await _centerFeedbackCard(tester, secondControl);
  await tester.tap(secondCardNotForMe);
  await tester.pumpAndSettle();
  final secondCardReason = inControl(secondControl, 'feedback-reason-too_slow');
  expect(secondCardReason, findsOneWidget);
  await _centerFeedbackCard(tester, secondControl);
  await tester.tap(secondCardReason);
  failNext();
  final secondCardSubmit = inControl(secondControl, 'feedback-submit');
  expect(secondCardSubmit, findsOneWidget);
  await _centerFeedbackCard(tester, secondControl);
  await tester.tap(secondCardSubmit);
  await _waitUntil(tester, () => requests.length == retryCount + 1);
  await _waitUntil(tester, () => responses.length == retryResponseCount + 1);
  await _waitUntil(
    tester,
    () => textInControl(
      secondControl,
      'Couldn’t save feedback. Try again.',
    ).evaluate().isNotEmpty,
  );
  await _centerFeedbackCard(tester, secondControl);
  final failedBody = requests[retryCount];
  await _captureFeedbackEvidence(
    tester,
    'feedback-discover-error',
    state: 'controlled-503-error-retry-available',
    fixture:
        'synthetic-discover-${failedBody['media_type']}-${failedBody['simkl_item_id']}-controlled-feedback-503',
  );
  expect(responses[retryResponseCount]['status'], 503);
  expect(failedBody['action'], 'not_for_me');
  expect(failedBody['reason'], 'too_slow');
  final secondCardRetry = inControl(secondControl, 'feedback-retry');
  expect(secondCardRetry, findsOneWidget);
  await _centerFeedbackCard(tester, secondControl);
  await tester.tap(secondCardRetry);
  await _waitUntil(tester, () => requests.length == retryCount + 2);
  await _waitUntil(tester, () => responses.length == retryResponseCount + 2);
  expect(requests[retryCount + 1], failedBody);
  expect(responses[retryResponseCount + 1]['status'], 200);
  await _waitUntil(
    tester,
    () => textInControl(secondControl, 'Feedback saved.').evaluate().isNotEmpty,
  );
  await _centerFeedbackCard(tester, secondControl);
  await _captureFeedbackEvidence(
    tester,
    'feedback-discover-retry-success',
    state: 'retry-success-same-request-id',
    fixture:
        'synthetic-discover-${failedBody['media_type']}-${failedBody['simkl_item_id']}-controlled-feedback-503',
  );
  await replay(
    requests[retryCount + 1],
    responses[retryResponseCount + 1]['body'] as Map<String, Object?>,
  );
}

Future<void> _verifyTonightJourney(
  WidgetTester tester, {
  required VoidCallback failNextRequest,
  required VoidCallback markNextResponseStale,
  required List<Map<String, Object?>> requests,
  required List<Map<String, Object?>> responses,
  required List<Map<String, Object?>> feedbackResponses,
}) async {
  tester.platformDispatcher.platformBrightnessTestValue = Brightness.light;
  await tester.pumpAndSettle();
  await tester.tap(find.byTooltip('Discovery'));
  await _visible(tester, 'SIMKL Trending');
  await _captureTonightEvidence(
    tester,
    'tonight-00-baseline-discover',
    state: 'baseline-discover',
  );
  await tester.tap(find.byKey(const ValueKey('tonight-open')));
  await _visible(tester, "Tonight's pick");
  await _captureTonightEvidence(
    tester,
    'tonight-01-controls',
    state: 'controls',
  );

  await tester.tap(find.widgetWithText(ChoiceChip, 'Movie'));
  await tester.tap(find.widgetWithText(ChoiceChip, '60 min'));
  await tester.tap(find.byKey(const ValueKey('tonight-submit')));
  await _visible(tester, 'No verified titles fit those limits.');
  await _captureTonightEvidence(tester, 'tonight-02-no-fit', state: 'no-fit');
  await _tap(tester, 'Remove time limit');
  await tester.tap(find.widgetWithText(ChoiceChip, '2 hours'));
  final initialRequestCount = requests.length;
  final initialResponseCount = responses.length;
  await tester.tap(find.byKey(const ValueKey('tonight-submit')));
  await _waitUntil(tester, () => requests.length == initialRequestCount + 1);
  await _waitUntil(tester, () => responses.length == initialResponseCount + 1);
  await _visible(tester, 'Your pick');
  expect(requests, hasLength(initialRequestCount + 1));
  expect(responses, hasLength(initialResponseCount + 1));
  final initialRequest = requests[initialRequestCount];
  final initialResponse = responses[initialResponseCount];
  expect(initialRequest['media_types'], ['movie']);
  expect(initialRequest['available_minutes'], 120);
  expect(initialRequest['refinement_kind'], isNull);
  expect(initialResponse['status'], 'ready');
  final initialCard = (initialResponse['items'] as List).first as Map;
  expect(initialCard['id'], '9111');
  expect(initialCard['type'], 'movie');
  expect(
    find.byKey(const ValueKey('tonight-show-alternatives')),
    findsOneWidget,
  );
  expect(find.byKey(const ValueKey('tonight-try-another')), findsOneWidget);
  await _captureTonightEvidence(
    tester,
    'tonight-03-ready',
    state: 'ready-collapsed-alternatives',
  );

  final tonightFeedback = find.byKey(const ValueKey('feedback-loved'));
  expect(tonightFeedback, findsOneWidget);
  await tester.ensureVisible(tonightFeedback);
  await _captureFeedbackEvidence(
    tester,
    'feedback-tonight-idle',
    state: 'idle-all-actions-visible',
    fixture: 'simkl-local-member-654321-tonight-movie-9111',
  );
  final tonightFeedbackCount = feedbackResponses.length;
  await tester.tap(find.byKey(const ValueKey('feedback-not-tonight')));
  await _waitUntil(
    tester,
    () => feedbackResponses.length == tonightFeedbackCount + 1,
  );
  expect(feedbackResponses[tonightFeedbackCount]['status'], 200);
  expect(
    feedbackResponses[tonightFeedbackCount]['request'],
    containsPair('action', 'not_tonight'),
  );
  await _visible(tester, 'Saved for this session only.');
  await _captureFeedbackEvidence(
    tester,
    'feedback-tonight-success',
    state: 'success-not-tonight',
    fixture: 'simkl-local-member-654321-tonight-movie-9111',
  );

  final refinementToggle = find.byKey(const ValueKey('tonight-refine-open'));
  await _ensureTonightVisible(tester, refinementToggle);
  if (find
      .descendant(of: refinementToggle, matching: find.text('Refine this pick'))
      .evaluate()
      .isNotEmpty) {
    await _tapTonight(tester, refinementToggle);
  } else {
    expect(find.text('Close refinement'), findsOneWidget);
  }
  expect(
    find.byKey(const ValueKey('tonight-refinement-editor')),
    findsOneWidget,
  );
  final refinementChip = find.byKey(
    const ValueKey('tonight-refinement-shorter'),
  );
  await _ensureTonightVisible(tester, refinementChip);
  await _captureTonightEvidence(
    tester,
    'tonight-03a-refinement-draft',
    state: 'shorter-refinement-draft-scrolled',
  );
  await _tapTonight(tester, refinementChip);
  final refinementSubmit = find.byKey(const ValueKey('tonight-refine-submit'));
  await _ensureTonightVisible(tester, refinementSubmit);
  tester.platformDispatcher.textScaleFactorTestValue = 2.0;
  try {
    await tester.pumpAndSettle();
    await _ensureTonightVisible(tester, refinementChip);
    await _captureTonightEvidence(
      tester,
      'tonight-03aa-refinement-draft-large-text',
      state: 'shorter-refinement-draft-scrolled',
      textScale: 2.0,
    );
  } finally {
    tester.platformDispatcher.clearTextScaleFactorTestValue();
    await tester.pumpAndSettle();
  }
  final refinedRequestCount = requests.length;
  final refinedResponseCount = responses.length;
  await _tapTonight(tester, refinementSubmit);
  await _waitUntil(tester, () => requests.length == refinedRequestCount + 1);
  await _waitUntil(tester, () => responses.length == refinedResponseCount + 1);
  await _visible(tester, 'Your pick');
  await _visible(tester, 'Fixture Quick Mystery');
  expect(requests, hasLength(refinedRequestCount + 1));
  expect(responses, hasLength(refinedResponseCount + 1));
  final refinedRequest = requests[refinedRequestCount];
  final refinedResponse = responses[refinedResponseCount];
  expect(refinedRequest['media_types'], isNull);
  expect(refinedRequest['available_minutes'], isNull);
  expect(refinedRequest['refinement_kind'], 'shorter');
  final refineFrom = refinedRequest['refine_from'] as Map;
  expect(refineFrom['impression_id'], initialResponse['impression_id']);
  expect(
    refineFrom['candidate_impression_id'],
    initialCard['candidate_impression_id'],
  );
  expect(refinedResponse['status'], 'ready');
  expect(
    refinedResponse['impression_id'],
    isNot(initialResponse['impression_id']),
  );
  final refinedItems = refinedResponse['items'] as List;
  expect(refinedItems, hasLength(1));
  final refinedCard = refinedItems.single as Map;
  expect(refinedCard['id'], '9113');
  expect(refinedCard['type'], 'movie');
  expect(refinedCard['reason'], contains('Shorter than'));
  expect(
    refinedCard['constraint_match'],
    containsPair('available_minutes', 'matched'),
  );
  await _captureTonightEvidence(
    tester,
    'tonight-03b-refinement-result',
    state: 'shorter-refinement-result-scrolled',
  );
  tester.platformDispatcher.textScaleFactorTestValue = 2.0;
  try {
    await tester.pumpAndSettle();
    await _ensureTonightVisible(tester, find.text('Fixture Quick Mystery'));
    await _captureTonightEvidence(
      tester,
      'tonight-03bb-refinement-result-large-text',
      state: 'shorter-refinement-result-scrolled',
      textScale: 2.0,
    );
  } finally {
    tester.platformDispatcher.clearTextScaleFactorTestValue();
    await tester.pumpAndSettle();
  }

  final freshSubmit = find.byKey(const ValueKey('tonight-submit'));
  await _scrollTonightToTop(tester);
  await _ensureTonightVisible(tester, freshSubmit);
  final freshRequestCount = requests.length;
  final freshResponseCount = responses.length;
  await _tapTonight(tester, freshSubmit);
  await _waitUntil(tester, () => requests.length == freshRequestCount + 1);
  await _waitUntil(tester, () => responses.length == freshResponseCount + 1);
  await _visible(tester, 'Your pick');
  expect(requests, hasLength(freshRequestCount + 1));
  expect(responses, hasLength(freshResponseCount + 1));
  expect(requests[freshRequestCount]['media_types'], ['movie']);
  expect(requests[freshRequestCount]['available_minutes'], 120);
  expect(responses[freshResponseCount]['status'], 'ready');
  final originalIdentity = _tonightSelectedIdentity(tester);
  expect(originalIdentity, contains('Fixture Catalog Collision'));

  tester.platformDispatcher.platformBrightnessTestValue = Brightness.dark;
  try {
    await tester.pumpAndSettle();
    await _captureTonightEvidence(
      tester,
      'tonight-04-ready-dark',
      state: 'ready-collapsed-alternatives',
    );
  } finally {
    tester.platformDispatcher.platformBrightnessTestValue = Brightness.light;
    await tester.pumpAndSettle();
  }

  await _captureAtLogicalViewport(
    tester,
    const Size(320, 640),
    'tonight-05-ready-narrow',
    beforeCapture: () => _captureTonightEvidence(
      tester,
      'tonight-05-ready-narrow',
      state: 'ready-collapsed-alternatives',
      viewport: '320x640-logical',
    ),
  );
  await _captureAtLogicalViewport(
    tester,
    const Size(320, 640),
    'tonight-05b-ready-narrow-large-text-controls',
    beforeCapture: () async {
      tester.platformDispatcher.textScaleFactorTestValue = 2.0;
      try {
        await tester.pumpAndSettle();
        await _scrollTonightToTop(tester);
        await _captureTonightEvidence(
          tester,
          'tonight-05b-ready-narrow-large-text-controls-top',
          state: 'ready-controls-top',
          viewport: '320x640-logical',
          textScale: 2.0,
        );
        final submit = find.byKey(const ValueKey('tonight-submit'));
        await _ensureTonightVisible(tester, submit);
        final submitRect = tester.getRect(submit);
        final height =
            tester.view.physicalSize.height / tester.view.devicePixelRatio;
        expect(submitRect.bottom, lessThanOrEqualTo(height));
        await _captureTonightEvidence(
          tester,
          'tonight-05c-ready-narrow-large-text-controls-action',
          state: 'ready-controls-action-visible',
          viewport: '320x640-logical',
          textScale: 2.0,
        );
        final titleCard = find.byKey(const ValueKey('tonight-title-card'));
        await _ensureTonightVisible(tester, titleCard);
        await _captureTonightEvidence(
          tester,
          'tonight-05d-ready-narrow-large-text-result',
          state: 'ready-result-visible',
          viewport: '320x640-logical',
          textScale: 2.0,
        );
      } finally {
        tester.platformDispatcher.clearTextScaleFactorTestValue();
        await tester.pumpAndSettle();
      }
    },
  );
  await _captureAtLogicalViewport(
    tester,
    const Size(320, 640),
    'tonight-05a-ready-narrow-result',
    beforeCapture: () async {
      final titleCard = find.byKey(const ValueKey('tonight-title-card'));
      await _ensureTonightVisible(tester, titleCard);
      await _captureTonightEvidence(
        tester,
        'tonight-05a-ready-narrow-result',
        state: 'ready-result-visible',
        viewport: '320x640-logical',
      );
    },
  );
  await _captureAtLogicalViewport(
    tester,
    const Size(800, 850),
    'tonight-06-ready-wide',
    beforeCapture: () => _captureTonightEvidence(
      tester,
      'tonight-06-ready-wide',
      state: 'ready-collapsed-alternatives',
      viewport: '800x850-logical',
    ),
  );
  tester.platformDispatcher.textScaleFactorTestValue = 2.0;
  try {
    await tester.pumpAndSettle();
    await _scrollTonightToTop(tester);
    await _captureTonightEvidence(
      tester,
      'tonight-07-ready-large-text-controls',
      state: 'ready-controls-visible',
      textScale: 2.0,
    );
    final submit = find.byKey(const ValueKey('tonight-submit'));
    await _ensureTonightVisible(tester, submit);
    final submitRect = tester.getRect(submit);
    final viewportHeight =
        tester.view.physicalSize.height / tester.view.devicePixelRatio;
    expect(submitRect.bottom, lessThanOrEqualTo(viewportHeight));
    await _captureTonightEvidence(
      tester,
      'tonight-07a-ready-large-text-controls',
      state: 'ready-controls-visible',
      textScale: 2.0,
    );
    final titleCard = find.byKey(const ValueKey('tonight-title-card'));
    await _ensureTonightVisible(tester, titleCard);
    await _captureTonightEvidence(
      tester,
      'tonight-07b-ready-large-text-result',
      state: 'ready-result-visible',
      textScale: 2.0,
    );
  } finally {
    tester.platformDispatcher.clearTextScaleFactorTestValue();
    await tester.pumpAndSettle();
  }

  final showAlternatives = find.byKey(
    const ValueKey('tonight-show-alternatives'),
  );
  await _ensureTonightVisible(tester, showAlternatives);
  await _tapTonight(tester, showAlternatives);
  await _visible(tester, 'Hide alternatives');
  await _captureTonightEvidence(
    tester,
    'tonight-08-alternatives-expanded',
    state: 'alternatives-expanded',
  );

  final titleDetailsAction = find.byKey(
    const ValueKey('tonight-title-details'),
  );
  await _ensureTonightVisible(tester, titleDetailsAction);
  await _tapTonight(tester, titleDetailsAction);
  await _visible(tester, 'Title details');
  await _captureTonightEvidence(
    tester,
    'tonight-09-title-details',
    state: 'typed-title-details',
  );
  await tester.pageBack();
  await _visible(tester, 'Your pick');
  final tryAnother = find.byKey(const ValueKey('tonight-try-another'));
  await _tapTonight(tester, tryAnother);
  await tester.pumpAndSettle();
  final alternateIdentity = _tonightSelectedIdentity(tester);
  expect(alternateIdentity, isNot(equals(originalIdentity)));
  await _captureTonightEvidence(
    tester,
    'tonight-10-try-another',
    state: 'alternative-promoted',
  );

  markNextResponseStale();
  final submit = find.byKey(const ValueKey('tonight-submit'));
  await _ensureTonightVisible(tester, submit);
  final staleRequestCount = requests.length;
  await _tapTonight(tester, submit);
  await _waitUntil(tester, () => requests.length == staleRequestCount + 1);
  await _visible(tester, 'Showing the last available recommendation data.');
  await _visible(tester, 'Your library snapshot may be out of date.');
  await _captureTonightEvidence(
    tester,
    'tonight-11-stale',
    state: 'ready-with-both-stale-labels-test-overlay',
    fixture: 'simkl-local-response-with-recommendation-and-library-stale-flags-injected',
  );

  failNextRequest();
  await _scrollTonightToTop(tester);
  await _ensureTonightVisible(tester, submit);
  final failedRequestCount = requests.length;
  await _tapTonight(tester, submit);
  await _waitUntil(tester, () => requests.length == failedRequestCount + 1);
  await _visible(
    tester,
    'Could not get a pick right now. Check your connection and try again.',
  );
  await _captureTonightEvidence(
    tester,
    'tonight-12-error',
    state: 'service-unavailable-test-overlay',
    fixture: 'simkl-local-service-unavailable-response-injected',
  );
  final retry = find.byKey(const ValueKey('tonight-retry'));
  await _ensureTonightVisible(tester, retry);
  final retryRequestCount = requests.length;
  final retryResponseCount = responses.length;
  await _tapTonight(tester, retry);
  await _waitUntil(tester, () => requests.length == retryRequestCount + 1);
  await _waitUntil(tester, () => responses.length == retryResponseCount + 1);
  await tester.pumpAndSettle();
  await _visible(tester, 'Your pick');
  await _captureTonightEvidence(
    tester,
    'tonight-13-retry-ready',
    state: 'retry-after-test-overlay',
    fixture: 'simkl-local-retry-uses-real-api',
  );

  final unknownRuntimeRequestCount = requests.length;
  final unknownRuntimeResponseCount = responses.length;
  await _scrollTonightToTop(tester);
  await _tapTonight(tester, find.widgetWithText(ChoiceChip, 'Series'));
  // The time limit is independent of the episode selector; clear the 2-hour
  // limit inherited from the movie flow before exercising unknown show runtime.
  await _tapTonight(tester, find.widgetWithText(ChoiceChip, 'No limit').first);
  await _scrollTonightToTop(tester);
  await _tapTonight(tester, submit);
  await _waitUntil(
    tester,
    () => requests.length == unknownRuntimeRequestCount + 1,
  );
  await _waitUntil(
    tester,
    () => responses.length == unknownRuntimeResponseCount + 1,
  );
  expect(requests[unknownRuntimeRequestCount]['media_types'], ['show']);
  expect(requests[unknownRuntimeRequestCount]['available_minutes'], isNull);
  expect(requests[unknownRuntimeRequestCount]['episode_count'], isNull);
  await _visible(tester, 'Your pick');
  expect(requests, hasLength(unknownRuntimeRequestCount + 1));
  expect(responses, hasLength(unknownRuntimeResponseCount + 1));
  final seriesResponse = responses[unknownRuntimeResponseCount];
  expect(seriesResponse['status'], 'ready');
  final seriesItems = seriesResponse['items'] as List;
  expect(seriesItems, isNotEmpty);
  final seriesCard = seriesItems.first as Map;
  expect(seriesCard['type'], 'show');
  final seriesRefinementToggle = find.byKey(
    const ValueKey('tonight-refine-open'),
  );
  await _ensureTonightVisible(tester, seriesRefinementToggle);
  if (find
      .descendant(
        of: seriesRefinementToggle,
        matching: find.text('Refine this pick'),
      )
      .evaluate()
      .isNotEmpty) {
    await _tapTonight(tester, seriesRefinementToggle);
  } else {
    expect(find.text('Close refinement'), findsOneWidget);
  }
  expect(
    find.byKey(const ValueKey('tonight-refinement-editor')),
    findsOneWidget,
  );
  await _ensureTonightVisible(
    tester,
    find.byKey(const ValueKey('tonight-refinement-shorter')),
  );
  await _tapTonight(
    tester,
    find.byKey(const ValueKey('tonight-refinement-shorter')),
  );
  final unknownRefinementRequestCount = requests.length;
  await _ensureTonightVisible(
    tester,
    find.byKey(const ValueKey('tonight-refine-submit')),
  );
  await _tapTonight(
    tester,
    find.byKey(const ValueKey('tonight-refine-submit')),
  );
  await _visible(tester, 'I can’t verify a shorter runtime for this title.');
  expect(requests, hasLength(unknownRefinementRequestCount + 1));
  expect(requests[unknownRefinementRequestCount]['refinement_kind'], 'shorter');
  await _captureTonightEvidence(
    tester,
    'tonight-14-unknown-runtime-refinement',
    state: 'runtime-unknown-refinement-error',
  );

  // Together mode is a per-request control. Keep the prompt itself out of the
  // fixture request ledger; the ledger records only its presence.
  await _scrollTonightToTop(tester);
  final togetherToggle = find.byKey(const ValueKey('tonight-together-toggle'));
  await _tapTonight(tester, togetherToggle);
  await _tapTonight(tester, find.widgetWithText(ChoiceChip, 'Movie'));
  await _tapTonight(tester, find.widgetWithText(ChoiceChip, '2 hours'));

  final viewerDropdown = find.byKey(const ValueKey('tonight-viewer-count'));
  await _tapTonight(tester, viewerDropdown);
  await tester.pumpAndSettle();
  await _tap(tester, '4');
  final groupPrompt = find.byKey(const ValueKey('tonight-group-prompt'));
  await _ensureTonightVisible(tester, groupPrompt);
  await tester.enterText(groupPrompt, 'Mystery');
  FocusManager.instance.primaryFocus?.unfocus();
  await SystemChannels.textInput.invokeMethod<void>('TextInput.hide');
  await tester.pumpAndSettle();
  await _captureTonightEvidence(
    tester,
    'tonight-15-together-controls',
    state: 'group-controls-configured',
  );
  Future<void> captureTogetherControls(
    Size viewport,
    String name,
    double textScale,
  ) => _captureAtLogicalViewport(
    tester,
    viewport,
    name,
    beforeCapture: () async {
      if (textScale != 1.0) {
        tester.platformDispatcher.textScaleFactorTestValue = textScale;
      }
      try {
        await tester.pumpAndSettle();
        await _ensureTonightVisible(tester, viewerDropdown);
        await _captureTonightEvidence(
          tester,
          name,
          state: 'group-viewer-control-visible',
          viewport:
              '${viewport.width.round()}x${viewport.height.round()}-logical',
          textScale: textScale,
        );
      } finally {
        if (textScale != 1.0) {
          tester.platformDispatcher.clearTextScaleFactorTestValue();
          await tester.pumpAndSettle();
        }
      }
    },
  );
  await captureTogetherControls(
    const Size(320, 640),
    'tonight-15a-together-controls-narrow',
    1.0,
  );
  await captureTogetherControls(
    const Size(320, 640),
    'tonight-15b-together-controls-narrow-large-text',
    2.0,
  );
  await captureTogetherControls(
    const Size(800, 850),
    'tonight-15c-together-controls-wide',
    1.0,
  );
  await captureTogetherControls(
    const Size(800, 850),
    'tonight-15d-together-controls-wide-large-text',
    2.0,
  );

  final togetherRequestCount = requests.length;
  final togetherResponseCount = responses.length;
  await _tapTonight(tester, find.byKey(const ValueKey('tonight-submit')));
  await _waitUntil(tester, () => requests.length == togetherRequestCount + 1);
  await _waitUntil(tester, () => responses.length == togetherResponseCount + 1);
  await _visible(tester, 'Your pick');
  final togetherRequest = requests[togetherRequestCount];
  expect(togetherRequest['together'], isTrue);
  expect(togetherRequest['viewer_count'], 4);
  expect(togetherRequest['available_minutes'], 120);
  expect(togetherRequest['content_limits'], isNull);
  expect(togetherRequest['has_group_prompt'], isTrue);
  final togetherResponse = responses[togetherResponseCount];
  expect(togetherResponse['status'], 'ready');
  final togetherItems = togetherResponse['items'] as List;
  expect(togetherItems, isNotEmpty);
  final togetherCard = togetherItems.first as Map;
  expect(togetherCard['reason_key'], 'group_genre_fit');
  expect(togetherCard['reason'], contains('Mystery'));
  expect(
    togetherCard['evidence_ids'],
    contains(
      'simkl:${togetherCard['type']}:${togetherCard['id']}:genre:mystery',
    ),
  );
  await _captureTonightEvidence(
    tester,
    'tonight-16-together-ready',
    state: 'group-ready-with-verified-genre-fit',
  );

  await _scrollTonightToTop(tester);
  await _tapTonight(
    tester,
    find.byKey(const ValueKey('tonight-content-limit-frightening')),
  );
  final groupNoFitRequestCount = requests.length;
  final groupNoFitResponseCount = responses.length;
  await _tapTonight(tester, find.byKey(const ValueKey('tonight-submit')));
  await _waitUntil(tester, () => requests.length == groupNoFitRequestCount + 1);
  await _waitUntil(
    tester,
    () => responses.length == groupNoFitResponseCount + 1,
  );
  await _visible(tester, 'No verified titles fit those limits.');
  final groupNoFitRequest = requests[groupNoFitRequestCount];
  expect(groupNoFitRequest['together'], isTrue);
  expect(groupNoFitRequest['viewer_count'], 4);
  expect(groupNoFitRequest['available_minutes'], 120);
  expect(groupNoFitRequest['content_limits'], ['frightening']);
  expect(groupNoFitRequest['has_group_prompt'], isTrue);
  expect(responses[groupNoFitResponseCount]['status'], 'no_fit');
  expect(
    (responses[groupNoFitResponseCount]['no_fit_axes'] as List),
    contains('content_limits'),
  );
  await _captureTonightEvidence(
    tester,
    'tonight-17-together-content-limit-no-fit',
    state: 'group-no-fit-content-limits-unverified',
  );

  await _tapTonight(
    tester,
    find.byKey(const ValueKey('tonight-clear-content-limits')),
  );
  final relaxedRequestCount = requests.length;
  final relaxedResponseCount = responses.length;
  await _scrollTonightToTop(tester);
  await _tapTonight(tester, find.byKey(const ValueKey('tonight-submit')));
  await _waitUntil(tester, () => requests.length == relaxedRequestCount + 1);
  await _waitUntil(tester, () => responses.length == relaxedResponseCount + 1);
  await _visible(tester, 'Your pick');
  expect(requests[relaxedRequestCount]['together'], isTrue);
  expect(requests[relaxedRequestCount]['viewer_count'], 4);
  expect(requests[relaxedRequestCount]['content_limits'], isNull);
  expect(requests[relaxedRequestCount]['has_group_prompt'], isTrue);
  expect(responses[relaxedResponseCount]['status'], 'ready');
  await _captureTonightEvidence(
    tester,
    'tonight-18-together-relaxed-ready',
    state: 'group-ready-after-clearing-content-limits',
  );

  await _scrollTonightToTop(tester);
  await _tapTonight(tester, togetherToggle);
  expect(find.byKey(const ValueKey('tonight-title-card')), findsNothing);
  expect(find.byKey(const ValueKey('tonight-viewer-count')), findsNothing);
  expect(find.byKey(const ValueKey('tonight-group-prompt')), findsNothing);
  await _captureTonightEvidence(
    tester,
    'tonight-19-group-controls-cleared',
    state: 'solo-controls-cleared-group-result-reset',
  );
  final soloRequestCount = requests.length;
  final soloResponseCount = responses.length;
  await _tapTonight(tester, find.byKey(const ValueKey('tonight-submit')));
  await _waitUntil(tester, () => requests.length == soloRequestCount + 1);
  await _waitUntil(tester, () => responses.length == soloResponseCount + 1);
  await _visible(tester, 'Your pick');
  final soloRequest = requests[soloRequestCount];
  expect(soloRequest['together'], isNull);
  expect(soloRequest['viewer_count'], isNull);
  expect(soloRequest['content_limits'], isNull);
  expect(soloRequest['has_group_prompt'], isFalse);
  expect(soloRequest['media_types'], ['movie']);
  expect(soloRequest['available_minutes'], 120);
  expect(responses[soloResponseCount]['status'], 'ready');
  expect(
    responses[soloResponseCount]['impression_id'],
    isNot(togetherResponse['impression_id']),
  );
  await _captureTonightEvidence(
    tester,
    'tonight-20-fresh-solo-ready',
    state: 'fresh-solo-request-without-group-fields',
  );

  tester.platformDispatcher.clearPlatformBrightnessTestValue();
  await tester.tap(find.byTooltip('Back to Discover'));
  await _visible(tester, 'SIMKL Trending');
  await tester.tap(find.byTooltip('Library'));
  await _visibleLibrary(tester);
}

String _tonightSelectedIdentity(WidgetTester tester) {
  final card = find.byKey(const ValueKey('tonight-title-card'));
  final listTile = find.descendant(of: card, matching: find.byType(ListTile));
  final selected = tester.widget<ListTile>(listTile.first);
  final title = selected.title! as Text;
  final subtitle = selected.subtitle! as Text;
  return '${title.data}|${subtitle.data}';
}

Future<void> _ensureTonightVisible(WidgetTester tester, Finder finder) async {
  if (finder.evaluate().isEmpty) {
    final scrollable = _tonightVerticalScrollable(tester);
    await tester.scrollUntilVisible(finder, 240, scrollable: scrollable);
  }
  await Scrollable.ensureVisible(
    tester.element(finder),
    alignment: 0.5,
    duration: Duration.zero,
  );
  await tester.pumpAndSettle();
  expect(finder, findsOneWidget);
  expect(finder.hitTestable(), findsOneWidget);
}

Future<void> _tapTonight(WidgetTester tester, Finder finder) async {
  await _ensureTonightVisible(tester, finder);
  await tester.tap(finder.hitTestable());
  await tester.pump();
}

Future<void> _scrollTonightToTop(WidgetTester tester) async {
  final scrollable = tester.state<ScrollableState>(
    _tonightVerticalScrollable(tester),
  );
  scrollable.position.jumpTo(scrollable.position.minScrollExtent);
  await tester.pumpAndSettle();
}

Finder _tonightVerticalScrollable(WidgetTester tester) {
  final candidates = find.descendant(
    of: find.byKey(const ValueKey('tonight-screen')),
    matching: find.byType(Scrollable),
  );
  final vertical = candidates.evaluate().where((element) {
    final candidate = find.byElementPredicate(
      (other) => identical(other, element),
    );
    return tester.widget<Scrollable>(candidate).axisDirection ==
        AxisDirection.down;
  }).toList();
  expect(vertical, hasLength(1));
  return find.byElementPredicate((other) => identical(other, vertical.single));
}

Future<void> _captureTonightEvidence(
  WidgetTester tester,
  String name, {
  required String state,
  String? viewport,
  double? textScale,
  String fixture = 'simkl-local-member-654321-title-9111',
}) async {
  if (!_visuals || !Platform.isAndroid) return;
  final logicalSize = tester.view.physicalSize / tester.view.devicePixelRatio;
  final recordedViewport =
      viewport ??
      '${logicalSize.width.round()}x${logicalSize.height.round()}-logical';
  final recordedScale = textScale ?? tester.platformDispatcher.textScaleFactor;
  debugPrintSynchronously(
    'MILO_TONIGHT_EVIDENCE $name|$state|${tester.platformDispatcher.platformBrightness.name}|dark|$recordedViewport|$recordedScale|$fixture',
  );
  await _capture(tester, name);
}

Future<void> _captureFeedbackEvidence(
  WidgetTester tester,
  String name, {
  required String state,
  String fixture = 'simkl-local-member-654321-title-9111',
}) async {
  if (!_visuals || !Platform.isAndroid) return;
  final logicalSize = tester.view.physicalSize / tester.view.devicePixelRatio;
  debugPrintSynchronously(
    'MILO_FEEDBACK_EVIDENCE $name|$state|${tester.platformDispatcher.platformBrightness.name}|dark|${logicalSize.width.round()}x${logicalSize.height.round()}-logical|${tester.platformDispatcher.textScaleFactor}|$fixture',
  );
  await _captureCurrentFrame(tester, name);
}

Future<void> _captureFeedbackProfile(
  WidgetTester tester,
  Size logicalSize,
  String name, {
  required String state,
  required Brightness brightness,
  required double textScale,
  String fixture = 'simkl-local-member-654321-title-9111',
  Future<void> Function()? prepare,
}) async {
  final originalBrightness = tester.platformDispatcher.platformBrightness;
  tester.platformDispatcher.platformBrightnessTestValue = brightness;
  tester.platformDispatcher.textScaleFactorTestValue = textScale;
  try {
    await _captureAtLogicalViewport(
      tester,
      logicalSize,
      name,
      beforeCapture: () async {
        if (prepare case final prepare?) await prepare();
        await _captureFeedbackEvidence(
          tester,
          name,
          state: state,
          fixture: fixture,
        );
      },
    );
  } finally {
    tester.platformDispatcher.clearTextScaleFactorTestValue();
    tester.platformDispatcher.platformBrightnessTestValue = originalBrightness;
    await tester.pumpAndSettle();
  }
}

Future<void> replayFeedback({
  required Dio browser,
  required Uri instance,
  required String token,
  required Map<String, Object?> body,
  required Map<String, Object?> expected,
}) async {
  final response = await browser.postUri<Map<String, Object?>>(
    instance.resolve('/api/v1/recommendations/feedback'),
    data: body,
    options: Options(headers: {'Authorization': 'Bearer $token'}),
  );
  expect(response.statusCode, 200);
  expect(response.data, expected);
}

Future<void> _openRecommendations(WidgetTester tester) async {
  await tester.tap(find.byTooltip('Discovery'));
  await _tap(tester, 'Recommendations');
  final sources = find.byTooltip('Recommendation sources');
  await _waitUntil(tester, () => sources.evaluate().isNotEmpty);
  await tester.pumpAndSettle();
  expect(sources, findsOneWidget);
  expect(find.byType(BackButton), findsOneWidget);
}

Finder _catalogPreview() => find
    .ancestor(
      of: find.byKey(const ValueKey('catalog-expand-details')),
      matching: find.byType(SingleChildScrollView),
    )
    .first;

Future<void> _verifyCatalogJourney(
  WidgetTester tester, {
  required bool discovery,
  required Future<Map<String, Object?>> Function(String) fixtureStats,
}) async {
  await tester.tap(find.byTooltip('Search SIMKL'));
  await _visible(tester, 'Search SIMKL');
  final query = find.byType(TextField);
  await tester.enterText(query, 'Milo fixture no match');
  await _visible(tester, 'No titles found.');
  await tester.enterText(query, _collisionTitle);
  await _visible(tester, _collisionMovie);
  expect(find.text(_collisionShow), findsOneWidget);
  expect(find.text(_collisionAnime), findsOneWidget);
  await tester.pumpAndSettle();
  expect(find.byType(BackButton), findsOneWidget);
  await _capture(tester, '21-search-results');
  if (discovery) {
    await tester.pageBack();
    await _visibleLibrary(tester);
    await tester.tap(find.byTooltip('Discovery'));
    await _tap(tester, 'SIMKL Trending');
    await _visible(tester, 'Feed source');
    expect(find.textContaining('Source updated '), findsOneWidget);
    await _capture(tester, '22a-feed-source');
    await _tap(tester, 'Done');
    await _visible(tester, 'Movies');
    await tester.drag(
      find.byKey(const ValueKey('trending-feed')),
      const Offset(0, 600),
    );
    await tester.pumpAndSettle();
    await _capture(tester, '22-discovery');
  }
  if (discovery) {
    await _tapFinder(tester, _collisionCard('movie'));
  } else {
    await _tap(tester, _collisionMovie);
  }
  await _visible(tester, 'Title details');
  if (discovery) await _visible(tester, '8.1 / 10');
  await tester.pumpAndSettle();
  await _capture(tester, '23-title-preview');
  expect(
    find.descendant(
      of: _catalogPreview(),
      matching: find.text(_collisionTitle),
    ),
    findsOneWidget,
  );
  final beforeDetails =
      (await fixtureStats('654321'))['requests'] as Map<String, Object?>;
  expect(beforeDetails['movies/9111'], discovery ? 1 : null);
  if (discovery) {
    await tester.drag(_catalogPreview(), const Offset(0, -100));
  } else {
    await _tapFinder(
      tester,
      find.byKey(const ValueKey('catalog-expand-details')),
    );
  }
  await tester.pumpAndSettle();
  expect(find.byType(TitleDetailsScreen), findsOneWidget);
  final afterDetails =
      (await fixtureStats('654321'))['requests'] as Map<String, Object?>;
  expect(afterDetails['movies/9111'], 1);
  final titleDetails = find.byType(TitleDetailsScreen);
  expect(
    find.descendant(of: titleDetails, matching: find.text('Movie · 2024')),
    findsOneWidget,
  );
  expect(
    find.descendant(of: titleDetails, matching: find.text('TV show · 2023')),
    findsNothing,
  );
  await _capture(tester, '23-title-details');
  if (discovery) {
    await tester.drag(
      find.descendant(
        of: titleDetails,
        matching: find.byType(CinematicArtwork),
      ),
      const Offset(0, 100),
    );
    await _visible(tester, '8.1 / 10');
    await tester.pumpAndSettle();
    expect(titleDetails, findsNothing);
    await _capture(tester, '23a-title-preview-collapsed');
    await _tapFinder(
      tester,
      find.byKey(const ValueKey('catalog-expand-details')),
    );
    await tester.pumpAndSettle();
    final reopened =
        (await fixtureStats('654321'))['requests'] as Map<String, Object?>;
    expect(reopened['movies/9111'], 1);
  }
  await _tap(tester, 'Plan to watch');
  await _visible(tester, 'Confirm SIMKL status change');
  await _capture(tester, '24-title-status-confirmation');
  final confirmation = find.byType(AlertDialog);
  expect(
    find.descendant(of: confirmation, matching: find.text(_collisionTitle)),
    findsOneWidget,
  );
  expect(
    find.descendant(of: confirmation, matching: find.text(_collisionMovie)),
    findsOneWidget,
  );
  expect(
    find.descendant(of: confirmation, matching: find.text('Plan to watch')),
    findsOneWidget,
  );
  await _tap(tester, 'Confirm');
  await _visible(
    tester,
    'SIMKL accepted the change. Check to verify the status.',
  );
  expect(find.text('SIMKL · Plan to watch'), findsNothing);
  await _tap(tester, 'Check SIMKL status');
  await _visible(tester, 'SIMKL verified this status.');
  await _visible(tester, 'SIMKL · Plan to watch');
  expect(find.text('SIMKL · Plan to watch'), findsOneWidget);
  await _capture(tester, '24a-title-status-verified');
  await _tapFinder(tester, find.byTooltip('Back').last);
  await tester.pumpAndSettle();
  await _visible(tester, discovery ? 'Trending' : 'Search SIMKL');
  if (discovery) {
    await _tapFinder(tester, find.byTooltip('Library'));
  } else {
    await tester.pageBack();
  }
  await tester.pumpAndSettle();
  await _visibleLibrary(tester);
  await _selectLibraryCategory(tester, 'Movies');
  await _selectLibraryStatus(tester, 'All');
  await _toggleLibraryWatchlist(tester);
  await _visible(tester, _collisionTitle);
  expect(find.text('Plan to watch').evaluate(), isNotEmpty);
  await _capture(tester, '24b-watchlist');
  await _toggleLibraryWatchlist(tester);
}

Future<void> _openProfile(WidgetTester tester, String role) async {
  final roleLabel = find.text(role);
  final profile = find.byTooltip('Profile');
  await _waitUntil(
    tester,
    () =>
        roleLabel.hitTestable().evaluate().isNotEmpty ||
        profile.hitTestable().evaluate().isNotEmpty,
  );
  await tester.pumpAndSettle();
  if (roleLabel.evaluate().isEmpty) {
    await _tapFinder(tester, profile);
    await tester.pumpAndSettle();
  }
  await _visible(tester, role);
}

Future<void> _exerciseTasteMemory(
  WidgetTester tester, {
  required bool visual,
  required Completer<void> loadGate,
}) async {
  await _visible(tester, 'Taste memory');
  await _tapFinder(tester, find.text('Taste memory'));
  await _waitUntil(
    tester,
    () => find.byType(CircularProgressIndicator).evaluate().isNotEmpty,
  );
  if (visual) await _captureCurrentFrame(tester, '13a0-taste-memory-loading');
  loadGate.complete();
  await _visible(tester, 'Could not load taste memory');
  if (visual) await _capture(tester, '13a2-taste-memory-load-error');
  await _tap(tester, 'Try again');
  await _visible(tester, 'Taste memory is off');
  expect(
    tester.widget<SwitchListTile>(find.byType(SwitchListTile).first).value,
    isFalse,
  );
  if (visual) await _capture(tester, '13a-taste-memory-off');
  if (visual) {
    await _captureAtLogicalViewport(
      tester,
      const Size(320, 640),
      '13a1-taste-memory-off-narrow',
    );
  }

  await _tapFinder(tester, find.byType(SwitchListTile).first);
  await _visible(tester, 'No saved preferences');
  if (visual) await _capture(tester, '13b-taste-memory-empty');
  if (visual) {
    await _captureAtLogicalViewport(
      tester,
      const Size(800, 850),
      '13b1-taste-memory-empty-wide',
    );
  }

  await _scrollToTasteMemoryAction(tester, 'Add preference');
  await _tap(tester, 'Add preference');
  await _visible(tester, 'Add a preference');
  if (visual) await _capture(tester, '13c-taste-preference-add');
  await tester.enterText(
    find.byWidgetPredicate(
      (widget) =>
          widget is TextField && widget.decoration?.labelText == 'Value',
    ),
    'Science Fiction',
  );
  await _tap(tester, 'Save preference');
  await _visible(tester, 'Like science fiction');

  await _tap(tester, 'Edit science fiction');
  await _visible(tester, 'Edit preference');
  if (visual) await _capture(tester, '13c1-taste-preference-edit');
  await tester.enterText(
    find.byWidgetPredicate(
      (widget) =>
          widget is TextField && widget.decoration?.labelText == 'Value',
    ),
    'Fair Play Mysteries',
  );
  await _tap(tester, 'Save preference');
  await _visible(tester, 'Like fair play mysteries');
  if (visual) await _capture(tester, '13d-taste-memory-list');
  if (visual) {
    tester.platformDispatcher.textScaleFactorTestValue = 2.0;
    try {
      await tester.pumpAndSettle();
      await _capture(tester, '13d1a-taste-memory-large-text-top');
      await _scrollToTasteMemoryAction(tester, 'Like fair play mysteries');
      await _capture(tester, '13d1b-taste-memory-large-text-list');
    } finally {
      tester.platformDispatcher.clearTextScaleFactorTestValue();
      await tester.pumpAndSettle();
    }
  }

  await _scrollToTasteMemoryAction(tester, 'Add preference');
  await _tap(tester, 'Add preference');
  await tester.enterText(
    find.byWidgetPredicate(
      (widget) =>
          widget is TextField && widget.decoration?.labelText == 'Value',
    ),
    'Horror',
  );
  await tester.tap(find.byType(DropdownButtonFormField<String>).at(2));
  await tester.pumpAndSettle();
  await _tap(tester, 'Avoid');
  await _visible(tester, 'Never recommend this genre');
  await tester.ensureVisible(find.byType(CheckboxListTile));
  if (visual) await _capture(tester, '13d2-soft-avoid-editor');
  await _captureAtLogicalViewport(
    tester,
    const Size(320, 640),
    '13d2a-soft-avoid-editor-narrow',
    beforeCapture: () async {
      await tester.ensureVisible(find.byType(CheckboxListTile));
      await _capture(tester, '13d2a-soft-avoid-editor-narrow');
    },
  );
  expect(
    tester.widget<CheckboxListTile>(find.byType(CheckboxListTile)).value,
    isFalse,
  );
  await _tap(tester, 'Save preference');
  await _visible(tester, 'Avoid horror');

  await _tap(tester, 'Edit horror');
  await _visible(tester, 'Never recommend this genre');
  await tester.tap(find.byType(CheckboxListTile));
  await tester.pumpAndSettle();
  if (visual) await _capture(tester, '13d3-hard-avoid-editor');
  await tester.ensureVisible(find.byType(CheckboxListTile));
  expect(
    tester.widget<CheckboxListTile>(find.byType(CheckboxListTile)).value,
    isTrue,
  );
  await _tap(tester, 'Save preference');
  await _visible(tester, 'Never recommend horror');
  if (visual) await _capture(tester, '13d4-hard-avoid-list');
  await _captureAtLogicalViewport(
    tester,
    const Size(800, 850),
    '13d4a-hard-avoid-list-wide',
  );

  await _scrollToTasteMemoryAction(tester, 'Delete fair play mysteries');
  await _tap(tester, 'Delete fair play mysteries');
  await _visible(tester, 'Delete saved preference?');
  if (visual) await _capture(tester, '13e-taste-preference-delete-confirm');
  await _tap(tester, 'Delete preference');
  await tester.pumpAndSettle();
  expect(find.text('Like fair play mysteries'), findsNothing);
  await _visible(tester, 'Never recommend horror');

  await _tapFinder(tester, find.byType(SwitchListTile).first);
  await _visible(tester, 'Taste memory is off');
  if (visual) await _capture(tester, '13f-taste-memory-disabled');
  await _tapFinder(tester, find.byType(SwitchListTile).first);
  await _visible(tester, 'Never recommend horror');
  if (visual) await _capture(tester, '13g-taste-memory-retained');

  await _tap(tester, 'Delete all');
  await _visible(tester, 'Delete all saved preferences?');
  if (visual) await _capture(tester, '13h-taste-memory-delete-all-confirm');
  await _tapFinder(
    tester,
    find.descendant(
      of: find.byType(AlertDialog),
      matching: find.text('Delete all'),
    ),
  );
  await _visible(tester, 'No saved preferences');
  await _tapFinder(tester, find.byType(SwitchListTile).first);
  await _visible(tester, 'Taste memory is off');
}

Future<void> _tap(WidgetTester tester, String text) async {
  await _visible(tester, text);
  await _tapFinder(tester, find.text(text));
}

Future<void> _refreshLibrary(WidgetTester tester) async {
  await _tapFinder(tester, find.byTooltip('Refresh library'));
}

Future<void> _selectLibraryCategory(
  WidgetTester tester,
  String category,
) async {
  final categoryLabel = find.text(category).first;
  await tester.ensureVisible(categoryLabel);
  await tester.tap(categoryLabel);
  await tester.pump();
}

Future<void> _visibleLibrary(WidgetTester tester) async {
  final content = find.byKey(const ValueKey('library-content'));
  await _waitUntil(tester, () => content.evaluate().isNotEmpty);
  expect(content, findsOneWidget);
  expect(find.text('Your Library'), findsNothing);
}

Future<void> _selectLibraryStatus(WidgetTester tester, String status) async {
  final statusLabel = find.text(status).first;
  await tester.ensureVisible(statusLabel);
  await tester.tap(statusLabel);
  await tester.pump();
}

Future<void> _toggleLibraryWatchlist(WidgetTester tester) async {
  final control = find.byTooltip('Show watchlist');
  final selected = find.byTooltip('Show all titles');
  await _tapFinder(tester, control.evaluate().isNotEmpty ? control : selected);
}

Future<void> _openNextUpForLibraryTitle(
  WidgetTester tester,
  String title,
  String category,
) async {
  await _selectLibraryCategory(tester, category);
  await _visible(tester, title);
  await _tapFinder(tester, find.byTooltip('Open Next Up for $title'));
}

Finder _collisionCard(String type) => find.byWidgetPredicate(
  (widget) =>
      widget is DiscoveryCard &&
      widget.item.title.key.type.name == type &&
      widget.item.title.key.id == '9111',
);

Finder _chatFeedbackControl(
  String simklItemId, {
  bool requireImpressionId = false,
}) => find.byWidgetPredicate(
  (widget) =>
      widget is RecommendationFeedbackControls &&
      widget.simklItemId == simklItemId &&
      widget.mediaType.name == 'show' &&
      (!requireImpressionId || widget.candidateImpressionId != null),
);

Finder _missingChatFeedbackControl(String simklItemId) =>
    find.byWidgetPredicate(
      (widget) =>
          widget is RecommendationFeedbackControls &&
          widget.simklItemId == simklItemId &&
          widget.mediaType.name == 'show' &&
          widget.candidateImpressionId == null,
    );

Future<void> _centerFeedbackCard(WidgetTester tester, Finder control) async {
  final card = find.ancestor(of: control, matching: find.byType(Column)).first;
  await Scrollable.ensureVisible(
    tester.element(card),
    alignment: 0.5,
    duration: Duration.zero,
  );
  await tester.pumpAndSettle();
}

Future<void> _tapFinder(WidgetTester tester, Finder finder) async {
  await _waitUntil(tester, () => finder.evaluate().isNotEmpty);
  expect(finder, findsOneWidget);
  await tester.ensureVisible(finder);
  final target = finder.hitTestable();
  await _waitUntil(tester, () => target.evaluate().isNotEmpty);
  await tester.tap(target);
  await tester.pump();
}

Future<void> _visible(WidgetTester tester, String text) async {
  final finder = find.text(text);
  await _waitUntil(tester, () => finder.evaluate().isNotEmpty);
  expect(
    finder,
    findsOneWidget,
    reason: tester
        .widgetList<Text>(find.byType(Text))
        .map((widget) => widget.data)
        .whereType<String>()
        .join(' | '),
  );
  await tester.ensureVisible(finder);
}

Finder _replyInConversationTurn(String question, String reply) {
  final turn = find.ancestor(
    of: find.text(question),
    matching: find.byWidgetPredicate(
      (widget) => widget is Padding && widget.key is ValueKey<String>,
    ),
  );
  return find.descendant(of: turn, matching: find.text(reply));
}

Future<void> _waitUntil(
  WidgetTester tester,
  bool Function() ready, {
  Duration timeout = const Duration(seconds: 30),
}) async {
  final deadline = Stopwatch()..start();
  while (!ready() && deadline.elapsed < timeout) {
    await tester.pump(const Duration(milliseconds: 100));
  }
}

const _visuals = bool.fromEnvironment('MILO_TEST_VISUALS');

Future<void> _captureKeyboard(
  WidgetTester tester, [
  String name = '26b-conversation-keyboard',
]) async {
  if (!_visuals || !Platform.isAndroid) return;
  tester.testTextInput.unregister();
  try {
    await tester.tap(find.byType(TextField));
    await _waitUntil(
      tester,
      () => tester.view.viewInsets.bottom > 0,
      timeout: const Duration(seconds: 8),
    );
    if (tester.view.viewInsets.bottom <= 0) {
      debugPrint('MILO_VISUAL_NOTE Keyboard unavailable on this emulator');
      return;
    }
    await _capture(tester, name);
  } finally {
    FocusManager.instance.primaryFocus?.unfocus();
    await SystemChannels.textInput.invokeMethod<void>('TextInput.hide');
    await _waitUntil(
      tester,
      () => tester.view.viewInsets.bottom == 0,
      timeout: const Duration(seconds: 8),
    );
    tester.testTextInput.register();
  }
}

Future<void> _captureAction(WidgetTester tester, String name) async {
  if (!_visuals) return;
  final actionCard = find.byType(ConversationActionCard).last;
  await tester.ensureVisible(actionCard);
  await _capture(tester, name);
}

Finder _proposalProof(ProposalAction action) => find.descendant(
  of: find.byWidgetPredicate(
    (widget) =>
        widget is ConversationActionCard && widget.proposal.action == action,
  ),
  matching: find.text('Verified on SIMKL.'),
);

Future<void> _capture(WidgetTester tester, String name) async {
  if (!_visuals || !Platform.isAndroid) return;
  await tester.pumpAndSettle();
  await tester.runAsync(
    () => Future<void>.delayed(const Duration(milliseconds: 300)),
  );
  // The host captures the full Android frame, including dialogs and the IME.
  debugPrintSynchronously('MILO_VISUAL_DEVICE $name');
  await tester.runAsync(() => Future<void>.delayed(const Duration(seconds: 1)));
}

Future<void> _captureCurrentFrame(WidgetTester tester, String name) async {
  if (!_visuals || !Platform.isAndroid) return;
  // Keep the API request held while the route transition completes and the
  // progress indicator paints. Bounded pumps avoid waiting for its animation.
  await tester.pump(const Duration(milliseconds: 700));
  await tester.pump(const Duration(milliseconds: 200));
  await tester.runAsync(
    () => Future<void>.delayed(const Duration(milliseconds: 300)),
  );
  debugPrintSynchronously('MILO_VISUAL_DEVICE $name');
  await tester.runAsync(() => Future<void>.delayed(const Duration(seconds: 1)));
}

Future<void> _captureAtLogicalViewport(
  WidgetTester tester,
  Size logicalSize,
  String name, {
  Future<void> Function()? beforeCapture,
}) async {
  final originalLogicalSize =
      tester.view.physicalSize / tester.view.devicePixelRatio;
  final viewport = logicalSize.width < 400 ? 'narrow' : 'wide';
  debugPrintSynchronously('MILO_VIEWPORT $viewport');
  await _waitUntil(
    tester,
    () => _viewportMatches(tester, logicalSize),
    timeout: const Duration(seconds: 12),
  );
  expect(
    _viewportMatches(tester, logicalSize),
    isTrue,
    reason: 'The Android fixture did not reach the requested logical viewport.',
  );
  if (beforeCapture case final prepare?) await prepare();
  await tester.pumpAndSettle();
  if (beforeCapture == null) {
    await _capture(tester, name);
  }

  debugPrintSynchronously('MILO_VIEWPORT restore');
  await _waitUntil(
    tester,
    () => _viewportMatches(tester, originalLogicalSize),
    timeout: const Duration(seconds: 12),
  );
  expect(
    _viewportMatches(tester, originalLogicalSize),
    isTrue,
    reason: 'The Android fixture did not restore its native logical viewport.',
  );
  await tester.pumpAndSettle();
}

bool _viewportMatches(WidgetTester tester, Size expected) {
  final logicalSize = tester.view.physicalSize / tester.view.devicePixelRatio;
  return (logicalSize.width - expected.width).abs() < 2 &&
      (logicalSize.height - expected.height).abs() < 2;
}

Future<void> _scrollToTasteMemoryAction(
  WidgetTester tester,
  String label,
) async {
  final action = find.text(label);
  await tester.scrollUntilVisible(
    action,
    240,
    scrollable: find.byType(Scrollable).first,
  );
}
