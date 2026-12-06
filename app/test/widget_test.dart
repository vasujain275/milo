import 'dart:async';
import 'dart:convert';

import 'package:crypto/crypto.dart';
import 'package:dio/dio.dart';
import 'package:flutter/services.dart';
import 'package:flutter_secure_storage/flutter_secure_storage.dart';
import 'package:material_ui/material_ui.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:milo/app/app.dart';
import 'package:milo/app/router.dart';
import 'package:milo/app/theme/colors.dart';
import 'package:milo/core/auth/token_storage.dart';
import 'package:milo/features/discovery/presentation/discovery_card.dart';
import 'package:milo/features/commands/data/voice_input.dart';
import 'package:milo/features/instance/controller/instance_controller.dart';
import 'package:milo/features/instance/data/instance_api.dart';
import 'package:milo/features/next_up/data/next_up_repository.dart';

import 'support/fixture_voice_input.dart';

void main() {
  setUp(() => FlutterSecureStorage.setMockInitialValues({}));
  testWidgets(
    'Conversation retry checks the same turn and consent stays separate',
    (tester) async {
      const modelReply = 'Try the *lighter* **TV** pick.\nA literal *.';
      const displayedReply = 'Try the lighter TV pick.\nA literal *.';
      tester.view.physicalSize = const Size(360, 720);
      tester.view.devicePixelRatio = 1;
      tester.platformDispatcher.textScaleFactorTestValue = 1.6;
      addTearDown(tester.view.resetPhysicalSize);
      addTearDown(tester.view.resetDevicePixelRatio);
      addTearDown(tester.platformDispatcher.clearTextScaleFactorTestValue);
      await TokenStorage().save((
        instance: Uri.parse('https://milo.example'),
        token: 'conversation-session',
      ));
      final voice = FixtureVoiceInput(permission: false);
      final requests = <RequestOptions>[];
      var enabled = true;
      var submissions = 0;
      String? thread;
      Map<String, Object?>? firstBody;
      Map<String, Object?>? saved;
      await _open(tester, requests, [], (request) {
        switch (request.path) {
          case '/api/v1/session':
            return (200, {'role': 'member'});
          case '/api/v1/instance':
            return (
              200,
              {
                'setup_required': false,
                'speech': 'custom',
                'conversation': enabled ? 'compatible' : 'disabled',
              },
            );
          case '/api/v1/library':
          case '/api/v1/library/refresh':
            return (200, _libraryData());
          case '/api/v1/conversation/threads':
            if (request.method == 'POST') {
              thread = (request.data as Map)['thread_id'] as String;
              return (201, {'thread_id': thread});
            }
            return (
              200,
              {
                'threads': [
                  if (thread != null)
                    {
                      'thread_id': thread,
                      'updated_at': '2026-01-05T12:00:00Z',
                      'turn_count': saved == null ? 0 : 1,
                    },
                ],
              },
            );
          case '/api/v1/titles/show/55':
            return (200, _catalogTitle('show', '55'));
        }
        if (request.path == '/api/v1/conversation/threads/$thread') {
          if (request.method == 'DELETE') {
            thread = null;
            saved = null;
            return (204, null);
          }
          return (
            200,
            {
              'thread_id': thread,
              'turns': [?saved],
            },
          );
        }
        if (request.path == '/api/v1/conversation/threads/$thread/turns') {
          expect(
            request.headers['Authorization'],
            'Bearer conversation-session',
          );
          final body = Map<String, Object?>.of(
            request.data as Map<String, Object?>,
          );
          expect(body['context_consent'], true);
          expect(body['library_consent'], false);
          expect(body['spoilers_allowed'], false);
          if (++submissions == 1) {
            firstBody = body;
            return (503, {'error': 'conversation_unavailable'});
          }
          expect(body, firstBody);
          final result = <String, Object?>{
            'turn_id': body['turn_id'],
            'state': 'completed',
            'reply': modelReply,
            'recommendations': [
              {
                ..._catalogTitle(
                  'show',
                  '55',
                  title: 'A long synthetic title with no poster available',
                ),
                'reason': 'One short season.',
              },
            ],
          };
          saved = {...result, 'text': body['text']};
          return (200, result);
        }
        throw StateError('Unexpected path ${request.path}');
      }, voice: voice);
      await tester.ensureVisible(find.text('Library'));
      await tester.tap(find.text('Library'));
      await tester.pumpAndSettle();
      await tester.tap(find.byTooltip('Conversations'));
      await tester.pumpAndSettle();
      await tester.tap(find.text('New conversation'));
      await tester.pumpAndSettle();
      await tester.tap(find.byTooltip('Conversation options'));
      await tester.pumpAndSettle();
      await tester.ensureVisible(find.text('Use earlier messages'));
      await tester.tap(find.text('Use earlier messages'));
      await tester.pumpAndSettle();
      await tester.tap(find.text('Done'));
      await tester.pumpAndSettle();

      await tester.tap(find.byTooltip('Voice input'));
      await tester.pumpAndSettle();
      await tester.ensureVisible(find.text('Press to talk'));
      await tester.tap(find.text('Press to talk'));
      await tester.pumpAndSettle();
      expect(voice.calls, ['stopSpeaking', 'discard', 'permission']);
      await tester.tap(find.byTooltip('Close voice input'));
      await tester.pumpAndSettle();

      await tester.enterText(find.byType(TextField), 'Suggest a short TV show');
      tester.view.viewInsets = const FakeViewPadding(bottom: 300);
      await tester.pumpAndSettle();
      final semantics = tester.ensureSemantics();
      expect(find.byTooltip('Send message'), findsOneWidget);
      expect(tester.getBottomRight(find.byType(TextField)).dy, lessThan(420));
      await tester.tap(find.byTooltip('Send message'));
      tester.view.resetViewInsets();
      await tester.pumpAndSettle();
      await tester.ensureVisible(find.text('Check turn'));
      await tester.tap(find.text('Check turn'));
      await tester.pumpAndSettle();
      final formattedReply = find.byWidgetPredicate(
        (widget) =>
            widget is SelectableText &&
            widget.textSpan?.toPlainText() == displayedReply,
      );
      expect(formattedReply, findsOneWidget);
      final spans = tester
          .widget<SelectableText>(formattedReply)
          .textSpan!
          .children!
          .cast<TextSpan>();
      expect(
        spans.singleWhere((span) => span.text == 'lighter').style?.fontStyle,
        FontStyle.italic,
      );
      expect(
        spans.singleWhere((span) => span.text == 'TV').style?.fontWeight,
        FontWeight.bold,
      );
      final reply = find.text('Read reply aloud');
      await Scrollable.ensureVisible(tester.element(reply), alignment: .5);
      await tester.pump();
      await tester.tap(reply);
      await tester.pumpAndSettle();
      expect(voice.calls.last, 'speak:$modelReply');
      await tester.tap(find.text('Stop playback'));
      await tester.pumpAndSettle();
      expect(voice.calls.last, 'stopSpeaking');
      final identity = find.text('TV show · 2025');
      await Scrollable.ensureVisible(tester.element(identity), alignment: .5);
      await tester.pump();
      await tester.tap(identity);
      await tester.pumpAndSettle();
      expect(find.text('Title details'), findsOneWidget);
      expect(find.text('One short season.'), findsOneWidget);
      expect(find.byType(BottomSheet), findsNothing);
      final expandDetails = find.byKey(
        const ValueKey('catalog-expand-details'),
      );
      await tester.ensureVisible(expandDetails);
      await tester.pumpAndSettle();
      await tester.tap(expandDetails);
      await tester.pumpAndSettle();
      expect(find.byType(BottomSheet), findsNothing);
      await tester.tap(find.byTooltip('Back').last);
      await tester.pumpAndSettle();
      expect(find.text('Conversation'), findsOneWidget);
      await tester.tap(find.byTooltip('Back').last);
      await tester.pumpAndSettle();
      final savedThread = find.text('1 turn');
      expect(savedThread, findsOneWidget);
      await Scrollable.ensureVisible(
        tester.element(savedThread),
        alignment: .5,
      );
      await tester.pumpAndSettle();
      await tester.tap(savedThread);
      await tester.pumpAndSettle();
      expect(formattedReply, findsOneWidget);
      await tester.pageBack();
      await tester.pumpAndSettle();
      final delete = find.byWidgetPredicate(
        (widget) =>
            widget is IconButton &&
            (widget.tooltip?.startsWith('Delete conversation from') ?? false),
      );
      await tester.tap(delete);
      await tester.pumpAndSettle();
      await tester.tap(find.text('Delete'));
      await tester.pumpAndSettle();
      expect(find.text('No saved conversations yet.'), findsOneWidget);
      enabled = false;
      await tester.pageBack();
      await tester.pumpAndSettle();
      await tester.tap(find.byTooltip('Conversations'));
      await tester.pumpAndSettle();
      expect(
        find.textContaining('Conversation model is disabled'),
        findsOneWidget,
      );
      expect(
        tester
            .widget<FilledButton>(
              find.ancestor(
                of: find.text('New conversation'),
                matching: find.byWidgetPredicate(
                  (widget) => widget is FilledButton,
                ),
              ),
            )
            .onPressed,
        isNull,
      );
      semantics.dispose();
      expect(tester.takeException(), isNull);
    },
  );

  testWidgets(
    'Inline actions require exact confirmation and recover by checking',
    (tester) async {
      tester.view.physicalSize = const Size(360, 720);
      tester.view.devicePixelRatio = 1;
      tester.platformDispatcher.textScaleFactorTestValue = 1.6;
      addTearDown(tester.view.resetPhysicalSize);
      addTearDown(tester.view.resetDevicePixelRatio);
      addTearDown(tester.platformDispatcher.clearTextScaleFactorTestValue);
      await TokenStorage().save((
        instance: Uri.parse('https://milo.example'),
        token: 'proposal-session',
      ));
      const thread = 'ad5b403f-fa8a-4446-b39f-6c516260d228';
      const proposal = 'fa136c40-1131-4762-9098-c8bc5633ceb5';
      const turn = '19bac077-a5b7-43ca-a9dd-f90ab11f54f2';
      const base = '/api/v1/conversation/threads/$thread';
      const actionPath = '$base/proposals/$proposal';
      final now = DateTime.now();
      final voice = FixtureVoiceInput();
      final requests = <RequestOptions>[];
      final writes = <String>[];
      final ordinary = <Map<String, Object?>>[];
      var state = 'pending';
      Map<String, Object?> proposalData() => {
        'id': proposal,
        'state': state,
        'action': 'episode_watched',
        'expires_at': now.add(const Duration(minutes: 2)).toIso8601String(),
        'target': {
          'type': 'anime',
          'id': '55',
          'title': 'The Orbital Station',
          'episode_title': 'A Very Long Morning',
          'numbering': 'absolute',
          'number': 403,
        },
      };
      Map<String, Object?> outcome(String state, bool canVerify) => {
        'state': state,
        'can_verify': canVerify,
        'can_retry': false,
      };
      await _open(tester, requests, [], (request) {
        switch (request.path) {
          case '/api/v1/session':
            return (200, {'role': 'member'});
          case '/api/v1/instance':
            return (
              200,
              {
                'setup_required': false,
                'speech': 'custom',
                'conversation': 'compatible',
              },
            );
          case '/api/v1/library':
          case '/api/v1/library/refresh':
            return (200, _libraryData());
          case '/api/v1/commands/transcribe':
            return (200, {'text': 'yes'});
          case '/api/v1/conversation/threads':
            return (
              200,
              {
                'threads': [
                  {
                    'thread_id': thread,
                    'updated_at': now.toIso8601String(),
                    'turn_count': 1,
                  },
                ],
              },
            );
          case base:
            return (
              200,
              {
                'thread_id': thread,
                'turns': [
                  {
                    'turn_id': turn,
                    'text': 'Mark this episode watched',
                    'state': 'completed',
                    'reply': 'Review the episode first.',
                    'proposal': proposalData(),
                  },
                  ...ordinary,
                ],
              },
            );
          case '$base/turns':
            final body = request.data as Map;
            final saved = <String, Object?>{
              'turn_id': body['turn_id'],
              'state': 'completed',
              'reply': 'That was a chat message.',
              'text': body['text'],
            };
            ordinary.add(saved);
            return (200, saved);
          case '$actionPath/confirm':
            expect(request.data, isEmpty);
            writes.add('confirm');
            state = 'confirmed';
            return (503, {'error': 'conversation_unavailable'});
          case actionPath:
            return (
              200,
              {
                'proposal': proposalData(),
                'outcome': outcome('accepted', true),
              },
            );
          case '$actionPath/verify':
            writes.add('verify');
            return (
              200,
              {
                'proposal': proposalData(),
                'outcome': outcome('already_watched', false),
              },
            );
        }
        throw StateError('Unexpected request ${request.path}');
      }, voice: voice);

      Future<void> tap(Finder finder) async {
        await Scrollable.ensureVisible(tester.element(finder), alignment: .5);
        await tester.pump();
        await tester.tap(finder);
        await tester.pumpAndSettle();
      }

      await tap(find.text('Library'));
      ProviderScope.containerOf(tester.element(find.byType(MiloApp)))
          .read(routerProvider)
          .go('/library/conversation');
      await tester.pumpAndSettle();
      expect(find.text('Saved conversations'), findsOneWidget);
      await tap(find.textContaining('turn'));
      expect(find.text('Episode 403 (absolute numbering)'), findsOneWidget);
      expect(find.text('Cancel'), findsOneWidget);
      expect(writes, isEmpty);
      await tap(find.text('Read action aloud'));
      expect(
        voice.calls.last,
        contains(
          'The Orbital Station. Anime. A Very Long Morning. Episode 403',
        ),
      );
      await tap(find.byTooltip('Voice input'));
      await tap(find.text('Press to talk'));
      await tap(find.text('Stop recording'));
      expect(writes, isEmpty);
      expect(find.text('Confirm'), findsOneWidget);
      final conversationComposer = find.byWidgetPredicate(
        (widget) =>
            widget is TextField &&
            widget.decoration?.hintText == 'Message Milo',
      );
      expect(
        tester.widget<TextField>(conversationComposer).controller!.text,
        'yes',
      );
      await tap(find.text('Confirm'));
      expect(writes, ['confirm']);
      await tap(find.text('Check action'));
      expect(writes, ['confirm']);
      await tap(find.text('Verify on SIMKL'));
      expect(writes, ['confirm', 'verify']);
      expect(find.text('Verified on SIMKL.'), findsOneWidget);
      expect(find.text('Episode 403 (absolute numbering)'), findsOneWidget);

      await tester.enterText(find.byType(TextField), 'yes');
      await tap(find.byTooltip('Send message'));
      expect(ordinary.single['text'], 'yes');
      voice.calls.clear();
      await tap(find.byTooltip('Voice input'));
      await tap(find.text('Press to talk'));
      await tap(find.text('Stop recording'));
      expect(ordinary.map((turn) => turn['text']), ['yes']);
      expect(writes, ['confirm', 'verify']);
      expect(
        tester.widget<TextField>(conversationComposer).controller!.text,
        'yes',
      );
      await tap(find.byTooltip('Send message'));
      expect(ordinary.map((turn) => turn['text']), ['yes', 'yes']);
      expect(find.text('That was a chat message.'), findsWidgets);
      expect(voice.calls, contains('speak:That was a chat message.'));
      voice.calls.clear();
      await tap(find.byTooltip('Voice input'));
      await tap(find.text('Press to talk'));
      await tap(find.text('Stop recording'));
      expect(ordinary.map((turn) => turn['text']), ['yes', 'yes']);
      await tester.enterText(conversationComposer, 'edited transcript');
      await tap(find.byTooltip('Send message'));
      expect(ordinary.last['text'], 'edited transcript');
      expect(voice.calls, isNot(contains('speak:That was a chat message.')));
      expect(tester.takeException(), isNull);
    },
  );

  testWidgets(
    'Discovery recovers, labels stale charts and opens the exact typed title',
    (tester) async {
      tester.view.physicalSize = const Size(320, 640);
      tester.view.devicePixelRatio = 1;
      tester.platformDispatcher.textScaleFactorTestValue = 2;
      addTearDown(tester.view.resetPhysicalSize);
      addTearDown(tester.view.resetDevicePixelRatio);
      addTearDown(tester.platformDispatcher.clearTextScaleFactorTestValue);
      await TokenStorage().save((
        instance: Uri.parse('https://milo.example'),
        token: 'discovery-session',
      ));
      final requests = <RequestOptions>[];
      var reads = 0;
      await _open(tester, requests, [], (request) {
        switch (request.path) {
          case '/api/v1/session':
            return (200, {'role': 'member'});
          case '/api/v1/library':
          case '/api/v1/library/refresh':
            return (200, _libraryData());
          case '/api/v1/discovery':
            expect(
              request.headers['Authorization'],
              'Bearer discovery-session',
            );
            reads++;
            return (
              200,
              {
                'source': 'SIMKL',
                'updated_at': '2026-01-05T12:00:00Z',
                'stale': true,
                'sections': [
                  for (final type in ['movie', 'show', 'anime'])
                    {
                      'type': type,
                      'items': [
                        _catalogTitle(
                            type,
                            '55',
                            title: 'A long shared title from the SIMKL charts',
                          )
                          ..remove('status')
                          ..['poster'] = switch (type) {
                            'movie' =>
                              'https://simkl.in/posters/18/abc123_m.jpg',
                            'show' =>
                              'https://other.example/posters/18/abc123_m.jpg',
                            _ => null,
                          },
                      ],
                    },
                ],
              },
            );
          case '/api/v1/titles/anime/55':
            return (200, _catalogTitle('anime', '55'));
          default:
            throw StateError('Unexpected path ${request.path}');
        }
      });
      await tester.ensureVisible(find.text('Library'));
      await tester.tap(find.text('Library'));
      await tester.pumpAndSettle();
      ProviderScope.containerOf(tester.element(find.byType(MiloApp)))
          .read(routerProvider)
          .go('/library/discovery');
      await tester.pumpAndSettle();
      expect(reads, 0);
      expect(find.text('SIMKL discovery is unavailable.'), findsOneWidget);
      await tester.tap(find.text('Try again'));
      await tester.pumpAndSettle();
      // `_open` starts a different `/discover` home-feed request; retrying
      // here is the first counted `/api/v1/discovery` request.
      expect(reads, 1);
      expect(find.text('Pick something for tonight'), findsOneWidget);
      final heading = find.text('SIMKL Trending');
      final feed = find
          .descendant(
            of: find.byKey(const ValueKey('trending-feed')),
            matching: find.byType(Scrollable),
          )
          .first;
      // The prominent Tonight CTA uses some of the short viewport. Scroll the
      // feed to its first section before inspecting its lazily built card.
      await tester.scrollUntilVisible(heading, 120, scrollable: feed);
      await Scrollable.ensureVisible(tester.element(heading), alignment: 0.2);
      await tester.pumpAndSettle();
      final featured = find.byType(DiscoveryCard).first;
      expect(
        tester.getTopLeft(heading).dy,
        lessThan(tester.getTopLeft(featured).dy),
      );
      final updated = find.textContaining(
        'Source updated Monday, January 5, 2026',
      );
      await tester.tap(find.text('SIMKL Trending'));
      await tester.pumpAndSettle();
      expect(updated, findsOneWidget);
      await tester.tap(find.text('Done'));
      await tester.pumpAndSettle();
      final staleMessage = find.text(
        'Showing the last available SIMKL charts.',
      );
      await tester.scrollUntilVisible(staleMessage, -150, scrollable: feed);
      await tester.pumpAndSettle();
      final semantics = tester.ensureSemantics();
      try {
        await tester.pump();
        expect(
          find.bySemanticsLabel('Showing the last available SIMKL charts.'),
          findsOneWidget,
        );
      } finally {
        semantics.dispose();
      }
      final movie = find.text('Movie · 2025');
      await tester.scrollUntilVisible(movie, 100, scrollable: feed);
      await tester.pumpAndSettle();
      expect(
        find.descendant(
          of: find.ancestor(of: movie, matching: find.byType(DiscoveryCard)),
          matching: find.byType(Image),
        ),
        findsWidgets,
      );
      final show = find.text('TV show · 2025');
      await tester.scrollUntilVisible(show, 100, scrollable: feed);
      await tester.pumpAndSettle();
      final showTile = find.ancestor(
        of: show,
        matching: find.byType(DiscoveryCard),
      );
      expect(
        find.descendant(of: showTile, matching: find.byType(Image)),
        findsNothing,
      );
      expect(
        find.descendant(of: showTile, matching: find.byIcon(Icons.tv_outlined)),
        findsOneWidget,
      );
      final result = find.byWidgetPredicate(
        (widget) =>
            widget is DiscoveryCard &&
            widget.item.title.key.id == '55' &&
            widget.item.title.key.type.name == 'anime',
      );
      await tester.scrollUntilVisible(result, 250, scrollable: feed);
      await tester.pumpAndSettle();
      await tester.tap(result);
      await tester.pumpAndSettle();
      expect(find.text('Title details'), findsOneWidget);
      final expandDetails = find.byKey(
        const ValueKey('catalog-expand-details'),
      );
      await tester.ensureVisible(expandDetails);
      await tester.tap(expandDetails);
      await tester.pumpAndSettle();
      expect(find.text('Anime · 2025'), findsWidgets);
      await tester.tap(find.byTooltip('Back').last);
      await tester.pumpAndSettle();
      expect(find.text('Trending'), findsOneWidget);
      expect(reads, 1);
    },
  );

  testWidgets('Recommendations show account freshness and the exact reason', (
    tester,
  ) async {
    await TokenStorage().save((
      instance: Uri.parse('https://milo.example'),
      token: 'recommendation-session',
    ));
    var reads = 0;
    var detailReads = 0;
    const reason = 'Based on your currently watching anime titles.';
    await _open(tester, [], [], (request) {
      switch (request.path) {
        case '/api/v1/session':
          return (200, {'role': 'member'});
        case '/api/v1/library':
        case '/api/v1/library/refresh':
          return (200, _libraryData());
        case '/api/v1/discovery':
          return (
            200,
            {
              'source': 'SIMKL',
              'updated_at': '2026-01-05T12:00:00Z',
              'stale': false,
              'sections': [],
            },
          );
        case '/api/v1/recommendations':
          expect(
            request.headers['Authorization'],
            'Bearer recommendation-session',
          );
          if (++reads == 1) {
            return (503, {'error': 'recommendations_unavailable'});
          }
          final coldStart = reads == 2;
          return (
            200,
            {
              'source': 'SIMKL',
              'updated_at': '2026-01-05T12:00:00Z',
              'stale': !coldStart,
              'library_updated_at': coldStart ? null : '2026-01-06T12:00:00Z',
              'library_stale': true,
              'cold_start': coldStart,
              'items': [
                if (!coldStart)
                  {..._catalogTitle('anime', '55'), 'reason': reason},
              ],
            },
          );
        case '/api/v1/titles/anime/55':
          detailReads++;
          return (200, _catalogTitle('anime', '55'));
        default:
          throw StateError('Unexpected path ${request.path}');
      }
    });
    await tester.tap(find.text('Library'));
    await tester.pumpAndSettle();
    ProviderScope.containerOf(tester.element(find.byType(MiloApp)))
        .read(routerProvider)
        .go('/library/discovery');
    await tester.pumpAndSettle();
    expect(reads, 0);
    final recommendations = find.text('Recommendations');
    final sources = find.byTooltip('Recommendation sources');
    expect(sources, findsNothing);
    await tester.tap(recommendations);
    await tester.pumpAndSettle();
    expect(find.text('SIMKL recommendations are unavailable.'), findsOneWidget);
    expect(sources, findsNothing);
    await tester.tap(find.text('Try again'));
    await tester.pumpAndSettle();
    final coldStart = find.textContaining(
      'until you have enough viewing history',
    );
    expect(find.text('SIMKL Trending recommendations'), findsOneWidget);
    expect(coldStart, findsOneWidget);
    expect(
      find.text('There are no recommendations to show right now.'),
      findsOneWidget,
    );
    expect(find.textContaining('Library synced'), findsNothing);
    expect(sources, findsOneWidget);
    await tester.tap(find.text('Trending'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Try again'));
    await tester.pumpAndSettle();
    expect(find.text('SIMKL Trending'), findsOneWidget);
    await tester.tap(recommendations);
    await tester.pumpAndSettle();
    // The recommendations feed is cached while the user visits Trending.
    expect(coldStart, findsOneWidget);
    await tester.drag(find.byType(ListView).last, const Offset(0, 420));
    await tester.pumpAndSettle();
    expect(coldStart, findsNothing);
    expect(find.text('Using the last available SIMKL charts.'), findsOneWidget);
    expect(find.text('Using your last synced SIMKL library.'), findsOneWidget);
    expect(find.text(reason), findsNothing);
    expect(detailReads, 0);
    expect(find.text('Based on SIMKL Trending'), findsNothing);
    expect(find.textContaining('Source updated'), findsNothing);
    expect(find.textContaining('Library synced'), findsNothing);
    await tester.tap(sources);
    await tester.pumpAndSettle();
    expect(find.text('Based on SIMKL Trending'), findsOneWidget);
    expect(find.textContaining('Source updated'), findsOneWidget);
    expect(
      find.textContaining('Library synced Tuesday, January 6, 2026'),
      findsOneWidget,
    );
    await tester.tap(find.text('Done'));
    await tester.pumpAndSettle();
    await tester.tap(
      find.byWidgetPredicate(
        (widget) => widget is DiscoveryCard && widget.item.title.key.id == '55',
      ),
    );
    await tester.pumpAndSettle();
    expect(find.text(reason), findsOneWidget);
    expect(detailReads, 0);
    await tester.tap(find.byKey(const ValueKey('catalog-expand-details')));
    await tester.pumpAndSettle();
    expect(detailReads, 1);
    expect(find.text('Title details'), findsOneWidget);
    expect(find.text('Anime · 2025'), findsWidgets);
    await tester.tap(find.byTooltip('Back').last);
    await tester.pumpAndSettle();
    expect(sources, findsOneWidget);
    expect(find.text('Based on SIMKL Trending'), findsNothing);
    expect(reads, 3);
  });

  testWidgets('search cancels superseded work and opens exact SIMKL identity', (
    tester,
  ) async {
    await TokenStorage().save((
      instance: Uri.parse('https://milo.example'),
      token: 'catalog-session',
    ));
    final requests = <RequestOptions>[];
    final first = Completer<(int, Object?)>();
    await _open(tester, requests, [], (request) {
      switch (request.path) {
        case '/api/v1/session':
          return (200, {'role': 'member'});
        case '/api/v1/library':
          return (200, _libraryData(synced: '2026-11-02T10:00:00Z'));
        case '/api/v1/search':
          expect(request.headers['Authorization'], 'Bearer catalog-session');
          expect(request.queryParameters['page'], '1');
          final query = request.queryParameters['q'];
          if (query == 'old') return first.future;
          expect(query, 'New Title');
          return (
            200,
            {
              'items': [
                _catalogTitle('movie', '55'),
                _catalogTitle('show', '55'),
                _catalogTitle('anime', '55'),
                _catalogTitle('anime', '55'),
              ],
              'page': 1,
              'has_more': false,
            },
          );
        case '/api/v1/titles/anime/55':
          return (200, _catalogTitle('anime', '55', status: 'watching'));
        default:
          throw StateError('Unexpected path ${request.path}');
      }
    });
    await tester.tap(find.text('Library'));
    await tester.pumpAndSettle();
    await tester.tap(find.byTooltip('Search SIMKL'));
    await tester.pumpAndSettle();
    final input = find.byType(TextField);
    await tester.enterText(input, 'draft');
    await tester.pump(const Duration(milliseconds: 150));
    await tester.enterText(input, 'old');
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 350));
    final superseded = requests.singleWhere(
      (request) => request.path == '/api/v1/search',
    );
    await tester.enterText(input, ' New Title ');
    await tester.pump();
    await tester.pump();
    expect(superseded.cancelToken?.isCancelled, isTrue);
    first.complete((
      200,
      {
        'items': [_catalogTitle('movie', '32', title: 'Superseded')],
        'page': 1,
        'has_more': false,
      },
    ));
    await tester.pumpAndSettle();
    expect(find.text('Superseded'), findsNothing);
    expect(find.text('Same Title'), findsNWidgets(3));
    expect(find.text('Movie · 2025 · SIMKL ID 55'), findsOneWidget);
    expect(find.text('TV show · 2025 · SIMKL ID 55'), findsOneWidget);
    await tester.tap(find.text('Anime · 2025 · SIMKL ID 55'));
    await tester.pumpAndSettle();
    expect(find.text('Title details'), findsOneWidget);
    final expandDetails = find.byKey(const ValueKey('catalog-expand-details'));
    await tester.ensureVisible(expandDetails);
    await tester.pumpAndSettle();
    await tester.tap(expandDetails);
    await tester.pumpAndSettle();
    expect(find.text('SIMKL · Watching'), findsOneWidget);
    expect(find.text('On hold'), findsOneWidget);
  });

  testWidgets(
    'restored Watchlist check unlocks retry for the saved operation',
    (tester) async {
      await TokenStorage().save((
        instance: Uri.parse('https://milo.example'),
        token: 'watchlist-session',
      ));
      const savedId = '0c430e94-5f3e-4feb-ae20-ef10f7f6d277';
      final requests = <RequestOptions>[];
      final checkResponse = Completer<void>();
      final retryResponse = Completer<void>();
      var checked = false;
      var verified = false;
      await _open(tester, requests, [], (request) async {
        switch ((request.method, request.path)) {
          case ('GET', '/api/v1/session'):
            return (200, {'role': 'member'});
          case ('GET', '/api/v1/library'):
          case ('POST', '/api/v1/library/refresh'):
            return (
              200,
              _libraryData(
                items: [
                  if (verified) ('55', 'movie', 'Same Title', 'plantowatch'),
                ],
              ),
            );
          case ('GET', '/api/v1/titles/movie/55'):
            return (
              200,
              {
                ..._catalogTitle('movie', '55', status: 'plantowatch'),
                if (!verified)
                  'pending_operation': {
                    'operation_id': savedId,
                    'requested_status': 'plantowatch',
                    'state': 'uncertain',
                    'can_verify': true,
                    'can_retry': false,
                    'retry_at': null,
                  },
              },
            );
          case ('POST', '/api/v1/watchlist/operations'):
            expect(request.data, {
              'operation_id': savedId,
              'action': checked ? 'retry' : 'verify',
              'type': 'movie',
              'id': '55',
              'status': 'plantowatch',
            });
            if (!checked) {
              checked = true;
              await checkResponse.future;
              return (
                200,
                {
                  'operation_id': savedId,
                  'state': 'retryable',
                  'status': null,
                  'can_verify': false,
                  'can_retry': true,
                  'retry_at': null,
                },
              );
            }
            await retryResponse.future;
            verified = true;
            return (
              200,
              {
                'operation_id': savedId,
                'state': 'already_set',
                'status': 'plantowatch',
                'can_verify': false,
                'can_retry': false,
                'retry_at': null,
              },
            );
          default:
            throw StateError('Unexpected path ${request.path}');
        }
      });
      final router = ProviderScope.containerOf(
        tester.element(find.byType(MiloApp)),
      ).read(routerProvider);
      router.go('/library/title/movie/55');
      await tester.pumpAndSettle();
      expect(find.text('Requested status: Plan to watch'), findsOneWidget);
      expect(
        find.text(
          'Milo could not verify the change. Check the status before trying again.',
        ),
        findsOneWidget,
      );
      expect(find.text('Retry status change'), findsNothing);
      expect(requests.where((request) => request.method == 'POST'), isEmpty);
      await tester.tap(find.text('Check SIMKL status'));
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 100));
      checkResponse.complete();
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 16));
      expect(
        find.textContaining('the requested status is absent'),
        findsOneWidget,
      );
      expect(find.text('SIMKL · Plan to watch'), findsNothing);
      expect(
        requests.where((request) => request.method == 'POST').single.path,
        '/api/v1/watchlist/operations',
      );
      await tester.tap(find.text('Retry status change'));
      await tester.pump();
      expect(tester.takeException(), isNull);
      expect(find.byType(LinearProgressIndicator), findsNWidgets(2));
      retryResponse.complete();
      await tester.pumpAndSettle();
      expect(find.text('SIMKL verified this status.'), findsOneWidget);
      expect(find.text('SIMKL · Plan to watch'), findsOneWidget);
      expect(
        requests
            .where((request) => request.method == 'POST')
            .map((request) => request.path),
        [
          '/api/v1/watchlist/operations',
          '/api/v1/watchlist/operations',
          '/api/v1/library/refresh',
        ],
      );
      await tester.pageBack();
      await tester.pumpAndSettle();
    },
  );

  testWidgets('Watchlist confirmation submits the exact status once', (
    tester,
  ) async {
    await TokenStorage().save((
      instance: Uri.parse('https://milo.example'),
      token: 'watchlist-session',
    ));
    final requests = <RequestOptions>[];
    final write = Completer<(int, Object?)>();
    await _open(tester, requests, [], (request) {
      return switch ((request.method, request.path)) {
        ('GET', '/api/v1/session') => (200, {'role': 'member'}),
        ('GET', '/api/v1/library') => (200, _libraryData()),
        ('GET', '/api/v1/titles/movie/55') => (
          200,
          _catalogTitle('movie', '55', status: 'completed'),
        ),
        ('POST', '/api/v1/watchlist/operations') => write.future,
        _ => throw StateError('Unexpected path ${request.path}'),
      };
    });
    ProviderScope.containerOf(tester.element(find.byType(MiloApp)))
        .read(routerProvider)
        .go('/library/title/movie/55');
    await tester.pumpAndSettle();
    await tester.tap(find.text('Plan to watch'));
    await tester.pumpAndSettle();
    final confirmation = find.text('Confirm');
    expect(confirmation, findsOneWidget);
    expect(requests.where((request) => request.method == 'POST'), isEmpty);
    final buttonPosition = tester.getCenter(confirmation);
    await tester.tap(confirmation);
    await tester.tapAt(buttonPosition);
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 300));
    final submitted = requests.singleWhere(
      (request) => request.method == 'POST',
    );
    final body = submitted.data as Map;
    final operationId = body['operation_id'];
    expect(operationId, matches(r'^[0-9a-f-]{36}$'));
    expect(body, {
      'operation_id': operationId,
      'action': 'submit',
      'type': 'movie',
      'id': '55',
      'status': 'plantowatch',
      'expected_status': 'completed',
    });
    write.complete((
      200,
      {
        'operation_id': operationId,
        'state': 'rejected',
        'status': null,
        'can_verify': false,
        'can_retry': false,
        'retry_at': null,
      },
    ));
    await tester.pumpAndSettle();
    expect(
      find.textContaining('The status change was rejected.'),
      findsOneWidget,
    );
    expect(find.text('SIMKL · Plan to watch'), findsNothing);
    expect(find.text('Retry status change'), findsNothing);
    expect(requests.where((request) => request.method == 'POST'), [submitted]);
  });

  testWidgets('Milo opens instance entry at large text scale', (tester) async {
    tester.view.devicePixelRatio = 1;
    tester.view.physicalSize = const Size(320, 540);
    tester.platformDispatcher.textScaleFactorTestValue = 2;
    addTearDown(tester.view.resetDevicePixelRatio);
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.platformDispatcher.clearTextScaleFactorTestValue);

    await tester.pumpWidget(const ProviderScope(child: MiloApp()));
    await tester.pumpAndSettle();

    await tester.tap(find.text('Connect to Milo'));
    await tester.pumpAndSettle();
    final input = find.byType(TextField);
    expect(find.text('Your Milo server'), findsOneWidget);
    expect(find.text('Instance URL'), findsOneWidget);
    expect(
      Theme.of(tester.element(input)).colorScheme.primary,
      MiloColors.primary,
    );

    tester.view.viewInsets = const FakeViewPadding(bottom: 260);
    addTearDown(tester.view.resetViewInsets);
    await tester.pumpAndSettle();
    await tester.ensureVisible(input);
    await tester.enterText(input, 'https://milo.example');
    await tester.pumpAndSettle();

    expect(find.text('https://milo.example'), findsOneWidget);
    expect(tester.takeException(), isNull);
  });

  testWidgets('setup binds browser completion to this device and logs out', (
    tester,
  ) async {
    final requests = <RequestOptions>[];
    final opened = <Uri>[];
    await _open(
      tester,
      requests,
      opened,
      (request) => switch ((request.method, request.path)) {
        ('GET', '/api/v1/instance') => (200, {'setup_required': true}),
        ('POST', '/api/v1/auth/attempts') => (201, _attempt),
        ('POST', '/api/v1/auth/attempts/attempt-one/complete') => (
          200,
          {'session_token': 'milo-session'},
        ),
        ('GET', '/api/v1/session') => (200, {'role': 'admin'}),
        ('POST', '/api/v1/session/logout') => (204, null),
        _ => throw StateError('Unexpected request'),
      },
    );

    await _connect(tester, 'http://milo.example');
    expect(
      find.text('Enter an HTTPS server address without a path.'),
      findsOneWidget,
    );
    expect(requests, isEmpty);

    await _connect(tester, 'https://milo.example');
    await tester.tap(find.text('Continue with SIMKL'));
    await tester.pumpAndSettle();
    expect(find.text('Set up Milo'), findsOneWidget);
    await tester.enterText(find.byType(TextField), 'single-use-credential');
    await tester.pump();
    await tester.tap(find.text('Open SIMKL'));
    await tester.pumpAndSettle();

    expect(opened, [Uri.parse(_attempt['authorization_url']!)]);
    expect(find.text('Trending'), findsOneWidget);
    await _openProfile(tester);
    expect(find.text('Instance Admin'), findsOneWidget);
    final start = requests[1].data as Map;
    final complete = requests[2].data as Map;
    final verifier = complete['device_verifier'] as String;
    expect(start['setup_credential'], 'single-use-credential');
    expect(
      start['device_challenge'],
      base64UrlEncode(sha256.convert(ascii.encode(verifier)).bytes)
          .replaceAll('=', ''),
    );
    expect(requests[3].headers['Authorization'], 'Bearer milo-session');
    expect(await TokenStorage().read(), (
      instance: Uri.parse('https://milo.example'),
      token: 'milo-session',
    ));

    await tester.tap(find.text('Sign out'));
    await tester.pumpAndSettle();
    expect(find.text('Signed out of Milo.'), findsOneWidget);
    expect(find.text('Setup credential'), findsNothing);
    expect(requests.last.headers['Authorization'], 'Bearer milo-session');
    expect(await TokenStorage().read(), (
      instance: Uri.parse('https://milo.example'),
      token: null,
    ));
  });

  testWidgets('cancel stops device polling and preserves its proof', (
    tester,
  ) async {
    final requests = <RequestOptions>[];
    await _open(
      tester,
      requests,
      [],
      (request) => switch ((request.method, request.path)) {
        ('GET', '/api/v1/instance') => (200, {'setup_required': false}),
        ('POST', '/api/v1/auth/attempts') => (201, _attempt),
        ('POST', '/api/v1/auth/attempts/attempt-one/complete') => (202, null),
        ('DELETE', '/api/v1/auth/attempts/attempt-one') => (204, null),
        _ => throw StateError('Unexpected request'),
      },
    );
    await _connect(tester, 'https://milo.example');
    await tester.tap(find.text('Continue with SIMKL'));
    final cancel = find.text('Cancel sign-in');
    for (var frame = 0; frame < 10 && cancel.evaluate().isEmpty; frame++) {
      await tester.pump(const Duration(milliseconds: 10));
    }
    await tester.tap(cancel);
    await tester.pump(const Duration(seconds: 3));
    await tester.pumpAndSettle();

    expect(find.text('SIMKL sign-in canceled.'), findsOneWidget);
    expect(requests.length, 4);
    expect(requests.last.data, requests[2].data);
    expect(await TokenStorage().read(), isNull);
  });

  for (final (status, error, message) in [
    (
      401,
      'attempt_binding_invalid',
      'Could not start or verify the browser handoff. Try again.',
    ),
    (
      409,
      'auth_denied',
      'SIMKL sign-in was canceled or the browser redirect could not be verified.',
    ),
    (
      409,
      'account_conflict',
      'This SIMKL account cannot sign in to this Milo instance.',
    ),
  ]) {
    testWidgets('failed handoff reports $error without saving a session', (
      tester,
    ) async {
      await _open(
        tester,
        [],
        [],
        (request) => switch ((request.method, request.path)) {
          ('GET', '/api/v1/instance') => (200, {'setup_required': false}),
          ('POST', '/api/v1/auth/attempts') => (201, _attempt),
          ('POST', '/api/v1/auth/attempts/attempt-one/complete') => (
            status,
            {'error': error},
          ),
          ('DELETE', '/api/v1/auth/attempts/attempt-one') => (204, null),
          _ => throw StateError('Unexpected request'),
        },
      );

      await _connect(tester, 'https://milo.example');
      await tester.tap(find.text('Continue with SIMKL'));
      await tester.pumpAndSettle();

      expect(find.text(message), findsOneWidget);
      expect(find.text('Continue with SIMKL'), findsOneWidget);
      expect(await TokenStorage().read(), isNull);
    });
  }

  for (final (error, expected) in [
    (
      'invite_invalid',
      'The invite code is invalid. Check the code and try again.',
    ),
    ('invite_expired', 'This invite expired. Ask your admin for a new code.'),
    (
      'invite_used',
      'This invite has already been used. Sign in if you already joined, or ask your admin for a new code.',
    ),
    (
      'invite_revoked',
      'This invite was revoked. Ask your admin for a new code.',
    ),
    (
      'invite_required',
      'Ask your Milo admin for an invite code to join this instance.',
    ),
  ]) {
    testWidgets('$error clears enrollment input and explains what to do', (
      tester,
    ) async {
      final requests = <RequestOptions>[];
      final required = error == 'invite_required';
      await _open(
        tester,
        requests,
        [],
        (request) => switch ((request.method, request.path)) {
          ('GET', '/api/v1/instance') => (200, {'setup_required': false}),
          ('POST', '/api/v1/auth/attempts') => (201, _attempt),
          ('POST', '/api/v1/auth/attempts/attempt-one/complete') => (
            409,
            {'error': error},
          ),
          ('DELETE', '/api/v1/auth/attempts/attempt-one') => (204, null),
          _ => throw StateError('Unexpected request'),
        },
      );
      await _connect(tester, 'https://milo.example');
      if (!required) {
        await tester.tap(find.text('Use invite code'));
        await tester.pumpAndSettle();
        await tester.enterText(find.byType(TextField), '  fake-invite  ');
        await tester.pump();
      }
      await tester.tap(
        find.text(required ? 'Continue with SIMKL' : 'Open SIMKL'),
      );
      await tester.pumpAndSettle();

      final body = requests[1].data as Map;
      expect(body.containsKey('setup_credential'), isFalse);
      expect(body.containsKey('invite_code'), !required);
      if (!required) expect(body['invite_code'], 'fake-invite');
      expect(find.text(expected), findsOneWidget);
      await tester.tap(find.text('Use invite code'));
      await tester.pumpAndSettle();
      expect(
        tester.widget<TextField>(find.byType(TextField)).controller?.text,
        isEmpty,
      );
      expect(await TokenStorage().read(), isNull);
    });
  }

  testWidgets('admin can copy issued code and confirm member revocation', (
    tester,
  ) async {
    final requests = <RequestOptions>[];
    await TokenStorage().save((
      instance: Uri.parse('https://milo.example'),
      token: 'admin-session',
    ));
    tester.view.physicalSize = const Size(800, 850);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    const code = 'fixture-invite-code';
    final invite = {'id': 'invite-1', 'expires_at': '2026-12-01T12:00:00Z'};
    var issued = false;
    var inviteRevoked = false;
    var memberRevoked = false;
    String? copied;
    final messenger = tester.binding.defaultBinaryMessenger;
    messenger.setMockMethodCallHandler(SystemChannels.platform, (call) async {
      if (call.method == 'Clipboard.setData') {
        copied = (call.arguments as Map)['text'] as String;
      }
      return null;
    });
    addTearDown(
      () => messenger.setMockMethodCallHandler(SystemChannels.platform, null),
    );
    await _open(tester, requests, [], (request) {
      expect(request.headers['Authorization'], 'Bearer admin-session');
      switch ((request.method, request.path)) {
        case ('GET', '/api/v1/session'):
          return (200, {'role': 'admin'});
        case ('GET', '/api/v1/admin/invites'):
          return (
            200,
            {
              'invites': [
                if (issued)
                  {...invite, 'status': inviteRevoked ? 'revoked' : 'active'},
              ],
            },
          );
        case ('POST', '/api/v1/admin/invites'):
          issued = true;
          return (201, {...invite, 'code': code});
        case ('DELETE', '/api/v1/admin/invites/invite-1'):
          inviteRevoked = true;
          return (204, null);
        case ('GET', '/api/v1/admin/members'):
          return (
            200,
            {
              'members': [
                {
                  'id': 'member-1',
                  'name': 'Fixture Member',
                  'status': memberRevoked ? 'revoked' : 'active',
                },
              ],
            },
          );
        case ('DELETE', '/api/v1/admin/members/member-1'):
          memberRevoked = true;
          return (204, null);
        default:
          throw StateError('Unexpected request');
      }
    });

    await tester.tap(find.text('Settings'));
    await tester.pumpAndSettle();
    expect(find.text('Fixture Member'), findsOneWidget);
    await tester.tap(find.text('Generate invite'));
    await tester.pumpAndSettle();
    expect(find.text(code), findsOneWidget);
    await tester.tap(find.text('Copy invite code'));
    await tester.pumpAndSettle();
    expect(copied, code);
    expect(find.text(code), findsNothing);

    await tester.tap(find.byTooltip('Revoke invite'));
    await tester.pumpAndSettle();
    expect(find.text('Revoke invite?'), findsOneWidget);
    expect(inviteRevoked, isFalse);
    await tester.tap(find.text('Cancel'));
    await tester.pumpAndSettle();
    await tester.tap(find.byTooltip('Revoke invite'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Revoke invite').last);
    await tester.pumpAndSettle();
    expect(inviteRevoked, isTrue);
    expect(find.byTooltip('Revoke invite'), findsNothing);
    expect(memberRevoked, isFalse);
    await tester.tap(find.byTooltip('Revoke member'));
    await tester.pumpAndSettle();
    expect(find.text('Revoke member access?'), findsOneWidget);
    await tester.tap(find.text('Cancel'));
    await tester.pumpAndSettle();
    expect(memberRevoked, isFalse);

    await tester.tap(find.byTooltip('Revoke member'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Revoke access'));
    await tester.pumpAndSettle();
    expect(memberRevoked, isTrue);
    expect(find.text('Revoke member'), findsNothing);
    expect(find.text('Revoked'), findsNWidgets(2));
    expect(find.text(code), findsNothing);
  });

  testWidgets('member reconnects and cannot open admin Settings', (
    tester,
  ) async {
    await TokenStorage().save((
      instance: Uri.parse('https://milo.example'),
      token: 'member-session',
    ));
    final requests = <RequestOptions>[];
    await _open(
      tester,
      requests,
      [],
      (request) => switch ((request.method, request.path)) {
        ('GET', '/api/v1/session') => (200, {'role': 'member'}),
        ('POST', '/api/v1/session/logout') => (204, null),
        ('POST', '/api/v1/auth/attempts') => (201, _attempt),
        ('POST', '/api/v1/auth/attempts/attempt-one/complete') => (
          200,
          {'session_token': 'new-member-session'},
        ),
        _ => throw StateError('Unexpected request'),
      },
    );
    expect(find.text('Instance Member'), findsOneWidget);
    final router = ProviderScope.containerOf(
      tester.element(find.byType(MiloApp)),
    ).read(routerProvider);
    router.go('/settings');
    await tester.pumpAndSettle();
    expect(find.text('Trending'), findsOneWidget);
    expect(find.text('Settings'), findsNothing);
    await _openProfile(tester);

    await tester.tap(find.text('Sign out'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Continue with SIMKL'));
    await tester.pumpAndSettle();
    await _openProfile(tester);
    expect(find.text('Instance Member'), findsOneWidget);
    expect(
      requests.where((request) => request.path.contains('/admin/')),
      isEmpty,
    );
    final start = requests.singleWhere(
      (request) => request.path == '/api/v1/auth/attempts',
    );
    expect((start.data as Map).containsKey('invite_code'), isFalse);
    expect((await TokenStorage().read())?.token, 'new-member-session');
  });

  testWidgets('offline instance keeps the address available to retry', (
    tester,
  ) async {
    var online = false;
    await _open(tester, [], [], (request) {
      expect(request.path, '/api/v1/instance');
      return online ? (200, {'setup_required': false}) : (503, null);
    });
    await _connect(tester, 'https://milo.example');
    expect(
      find.text(
        'Could not reach your Milo server. Check your connection and try again.',
      ),
      findsOneWidget,
    );
    expect(find.text('https://milo.example'), findsOneWidget);

    online = true;
    await tester.tap(find.text('Connect'));
    await tester.pumpAndSettle();
    expect(find.text('Continue with SIMKL'), findsOneWidget);
  });

  testWidgets('malformed saved sign-in can be cleared independently', (
    tester,
  ) async {
    FlutterSecureStorage.setMockInitialValues({
      'milo_simkl_instance_session': 'invalid-json',
      'other-credential': 'keep',
    });
    await tester.pumpWidget(const ProviderScope(child: MiloApp()));
    await tester.pumpAndSettle();
    expect(
      find.text('Could not open saved sign-in. Try again.'),
      findsOneWidget,
    );

    await tester.tap(find.text('Clear saved sign-in'));
    await tester.pumpAndSettle();
    expect(find.text('Connect to Milo'), findsOneWidget);
    expect(await TokenStorage().read(), isNull);
    expect(
      await const FlutterSecureStorage().read(key: 'other-credential'),
      'keep',
    );
  });

  testWidgets('revoked saved session removes the token and requests sign-in', (
    tester,
  ) async {
    await TokenStorage().save((
      instance: Uri.parse('https://milo.example'),
      token: 'revoked-session',
    ));
    final requests = <RequestOptions>[];
    await _open(
      tester,
      requests,
      [],
      (request) => request.path == '/api/v1/session'
          ? (401, {'error': 'session_invalid'})
          : throw StateError('Unexpected request'),
    );
    expect(
      find.text('Your session ended. Sign in with SIMKL again.'),
      findsOneWidget,
    );
    expect(requests.single.headers['Authorization'], 'Bearer revoked-session');
    expect(await TokenStorage().read(), (
      instance: Uri.parse('https://milo.example'),
      token: null,
    ));
  });

  testWidgets(
    'library loads the cache, refreshes explicitly and shows stale data',
    (tester) async {
      await TokenStorage().save((
        instance: Uri.parse('https://milo.example'),
        token: 'library-session',
      ));
      final requests = <RequestOptions>[];
      final initial = Completer<(int, Object?)>();
      var reads = 0;
      var refreshes = 0;
      final items = [
        ('1', 'movie', 'Library movie', 'completed'),
        ('1', 'show', 'Library show', 'plantowatch'),
        ('1', 'anime', 'Library anime', 'future_status'),
      ];
      const synced = '2026-11-01T10:00:00Z';
      await _open(tester, requests, [], (request) {
        expect(request.headers['Authorization'], 'Bearer library-session');
        switch ((request.method, request.path)) {
          case ('GET', '/api/v1/session'):
            return (200, {'role': 'member'});
          case ('GET', '/api/v1/library'):
            return reads++ == 0
                ? initial.future
                : (200, _libraryData(synced: '2026-11-02T10:00:00Z'));
          case ('POST', '/api/v1/library/refresh'):
            return switch (refreshes++) {
              0 => (
                200,
                _libraryData(items: items, synced: synced, tried: synced),
              ),
              1 => (
                429,
                _libraryData(
                  items: items,
                  synced: synced,
                  tried: '2026-11-01T10:01:00Z',
                  retry: DateTime.now()
                      .add(const Duration(seconds: 2))
                      .toUtc()
                      .toIso8601String(),
                ),
              ),
              2 => (
                503,
                {
                  'error': 'library_unavailable',
                  'snapshot': _libraryData(
                    items: items,
                    synced: synced,
                    tried: '2026-11-02T10:01:00Z',
                  ),
                },
              ),
              _ => (503, {'error': 'library_unavailable'}),
            };
          default:
            throw StateError('Unexpected request');
        }
      });

      await tester.tap(find.text('Library'));
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 400));
      expect(find.byType(LinearProgressIndicator), findsOneWidget);
      expect(refreshes, 0);
      initial.complete((503, null));
      await tester.pumpAndSettle();
      expect(
        find.text('Could not load your library. Try again.'),
        findsOneWidget,
      );
      await tester.tap(find.text('Retry'));
      await tester.pumpAndSettle();
      expect(
        find.text(
          'Your SIMKL library is empty. Add titles in SIMKL, then refresh here.',
        ),
        findsOneWidget,
      );
      expect(refreshes, 0);

      final refresh = find.byTooltip('Refresh library');
      await tester.tap(refresh);
      await tester.pumpAndSettle();
      expect(find.text('Library movie'), findsOneWidget);
      expect(find.text('Completed'), findsNWidgets(2));
      await tester.tap(find.text('TV Shows'));
      await tester.pumpAndSettle();
      expect(find.text('Library show'), findsOneWidget);
      expect(find.text('Plan to watch'), findsOneWidget);
      await tester.tap(find.text('Anime'));
      await tester.pumpAndSettle();
      expect(find.text('Library anime'), findsOneWidget);
      expect(find.text('future_status'), findsOneWidget);
      await tester.tap(find.text('Movies'));
      await tester.pumpAndSettle();
      await tester.tap(refresh);
      await tester.pumpAndSettle();
      expect(
        find.textContaining('SIMKL is limiting refreshes.'),
        findsOneWidget,
      );
      expect(find.text('Library movie'), findsOneWidget);
      final blockedRefresh = find.byTooltip(
        'Refresh is temporarily unavailable',
      );
      await tester.tap(blockedRefresh);
      await tester.pumpAndSettle();
      expect(refreshes, 2);
      await tester.pump(const Duration(seconds: 3));
      expect(refreshes, 2);

      await tester.tap(refresh);
      await tester.pumpAndSettle();
      expect(refreshes, 3);
      expect(find.text('Library movie'), findsOneWidget);

      await tester.tap(refresh);
      await tester.pumpAndSettle();
      expect(
        find.text('Refresh failed. Showing your saved library.'),
        findsOneWidget,
      );
      expect(find.text('Library movie'), findsOneWidget);
    },
  );

  testWidgets(
    'library ignores a prior session response and reloads on instance change',
    (tester) async {
      const origin = 'https://milo.example';
      const other = 'https://second.example';
      await TokenStorage().save((instance: Uri.parse(origin), token: 'first'));
      final delayed = Completer<(int, Object?)>();
      var activeToken = 'first';
      final requests = <RequestOptions>[];
      await _open(tester, requests, [], (request) {
        final token = request.headers['Authorization'];
        switch ((request.method, request.path)) {
          case ('GET', '/api/v1/instance'):
            return (200, {'setup_required': false});
          case ('GET', '/api/v1/session'):
            return (200, {'role': 'member'});
          case ('POST', '/api/v1/session/logout'):
            return (204, null);
          case ('POST', '/api/v1/auth/attempts'):
            return (201, _attempt);
          case ('POST', '/api/v1/auth/attempts/attempt-one/complete'):
            return (200, {'session_token': activeToken});
          case ('GET', '/api/v1/library'):
            return (
              200,
              _libraryData(
                items: [
                  ('1', 'show', '${request.uri.host} $token', 'watching'),
                ],
                synced: '2026-11-01T10:00:00Z',
              ),
            );
          case ('POST', '/api/v1/library/refresh'):
            return token == 'Bearer first' ? delayed.future : (401, null);
          default:
            throw StateError('Unexpected request');
        }
      });

      Future<void> openLibrary() async {
        await tester.tap(find.byTooltip('Library'));
        await tester.pumpAndSettle();
      }

      await openLibrary();
      await tester.tap(find.text('TV Shows'));
      await tester.pumpAndSettle();
      expect(find.text('milo.example Bearer first'), findsOneWidget);
      await tester.tap(find.byTooltip('Refresh library'));
      await tester.pump();
      await tester.pageBack();
      await tester.pumpAndSettle();
      await tester.tap(find.text('Sign out'));
      await tester.pumpAndSettle();
      activeToken = 'second';
      await tester.tap(find.text('Continue with SIMKL'));
      await tester.pumpAndSettle();
      await openLibrary();
      await tester.tap(find.text('TV Shows'));
      await tester.pumpAndSettle();
      expect(find.text('milo.example Bearer second'), findsOneWidget);
      delayed.complete((
        200,
        _libraryData(
          items: [('2', 'show', 'First account late result', 'hold')],
        ),
      ));
      await tester.pumpAndSettle();
      expect(find.text('milo.example Bearer first'), findsNothing);
      expect(find.text('First account late result'), findsNothing);

      await tester.tap(find.byTooltip('Refresh library'));
      await tester.pumpAndSettle();
      expect(
        find.text('Your session ended. Sign in with SIMKL again.'),
        findsOneWidget,
      );
      expect(find.text('milo.example Bearer second'), findsNothing);
      expect((await TokenStorage().read())?.token, isNull);
      final router = ProviderScope.containerOf(
        tester.element(find.byType(MiloApp)),
      ).read(routerProvider);
      router.go('/library');
      await tester.pumpAndSettle();
      expect(find.text('Continue with SIMKL'), findsOneWidget);

      await tester.tap(find.text('Change instance'));
      await tester.pumpAndSettle();
      expect(
        tester.widget<TextField>(find.byType(TextField)).controller?.text,
        'https://milo.example',
      );
      await tester.tap(find.text('Cancel'));
      await tester.pumpAndSettle();
      expect(find.byType(TextField), findsNothing);
      expect(find.text('Continue with SIMKL'), findsOneWidget);
      await tester.tap(find.text('Change instance'));
      await tester.pumpAndSettle();
      await _connect(tester, other);
      activeToken = 'third';
      await tester.tap(find.text('Continue with SIMKL'));
      await tester.pumpAndSettle();
      await openLibrary();
      await tester.tap(find.text('TV Shows'));
      await tester.pumpAndSettle();
      expect(find.text('second.example Bearer third'), findsOneWidget);
      expect(find.text('milo.example Bearer second'), findsNothing);
    },
  );

  testWidgets('Next Up scopes episodes by type and ID and labels cached data', (
    tester,
  ) async {
    tester.view.devicePixelRatio = 1;
    tester.view.physicalSize = const Size(320, 640);
    tester.platformDispatcher.textScaleFactorTestValue = 1;
    addTearDown(tester.view.resetDevicePixelRatio);
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.platformDispatcher.clearTextScaleFactorTestValue);
    final semantics = tester.ensureSemantics();
    await TokenStorage().save((
      instance: Uri.parse('https://milo.example'),
      token: 'next-up-session',
    ));
    final requests = <RequestOptions>[];
    var animeReads = 0;
    await _open(tester, requests, [], (request) {
      expect(request.method, 'GET');
      expect(request.headers['Authorization'], 'Bearer next-up-session');
      switch (request.path) {
        case '/api/v1/session':
          return (200, {'role': 'member'});
        case '/api/v1/library':
          // This test covers cached Next Up details, not a first-time import.
          return (
            200,
            _libraryData(
              items: [
                ('91', 'show', 'TV with the same title', 'watching'),
                ('91', 'anime', 'TV with the same title', 'watching'),
              ],
              synced: '2026-11-02T10:00:00Z',
            ),
          );
        case '/api/v1/next-up':
          final query = request.queryParameters;
          if (query.isEmpty) {
            return (200, _nextUpData(episode: _nextUpEpisode('Season finale')));
          }
          expect(query['id'], '91');
          if (query['type'] == 'show') {
            return (200, _nextUpData(state: 'no_eligible_episode'));
          }
          expect(query['type'], 'anime');
          return switch (animeReads++) {
            0 => (503, {'error': 'unavailable'}),
            1 => (200, _nextUpData(episode: _nextUpEpisode('Wrong episode'))),
            _ => (
              200,
              _nextUpData(
                type: 'anime',
                episode: _nextUpEpisode('Animation finale', absolute: true),
                attempt: '2026-11-02T10:02:00Z',
                retry: '2099-11-02T10:02:00Z',
              ),
            ),
          };
        default:
          throw StateError('Unexpected request');
      }
    });
    final library = find.text('Library');
    await tester.ensureVisible(library);
    await tester.tap(library);
    await tester.pumpAndSettle();
    await tester.tap(find.text('Next Up'));
    await tester.pumpAndSettle();
    expect(find.text('Season finale'), findsOneWidget);
    expect(find.text('Season 2, Episode 4'), findsOneWidget);
    expect(
      find.bySemanticsLabel(
        RegExp(r'TV with the same title\. Season finale\. Season 2, Episode 4'),
      ),
      findsOneWidget,
    );
    semantics.dispose();
    expect(tester.takeException(), isNull);

    await tester.pageBack();
    await tester.pumpAndSettle();
    await tester.tap(find.text('TV Shows'));
    await tester.pumpAndSettle();
    await tester.tap(find.byTooltip('Open Next Up for TV with the same title'));
    await tester.pumpAndSettle();
    expect(
      find.text('No eligible next episode for this series.'),
      findsOneWidget,
    );
    expect(find.text('Season finale'), findsNothing);

    await tester.pageBack();
    await tester.pumpAndSettle();
    await tester.tap(find.text('Anime'));
    await tester.pumpAndSettle();
    await tester.tap(find.byTooltip('Open Next Up for TV with the same title'));
    await tester.pumpAndSettle();
    expect(find.text('Could not load Next Up.'), findsOneWidget);
    await tester.tap(find.text('Try again'));
    await tester.pumpAndSettle();
    expect(find.text('Wrong episode'), findsNothing);
    expect(find.text('Could not load Next Up.'), findsOneWidget);
    await tester.tap(find.text('Try again'));
    await tester.pumpAndSettle();
    expect(
      find.text('Showing Next Up from the last successful sync.'),
      findsOneWidget,
    );
    expect(find.textContaining('Try refreshing after '), findsOneWidget);
    await tester.scrollUntilVisible(find.text('Animation finale'), 90);
    expect(find.text('Animation finale'), findsOneWidget);
    expect(find.text('Episode 403 (absolute numbering)'), findsOneWidget);
    expect(find.text('Season finale'), findsNothing);
    expect(tester.takeException(), isNull);

    final container = ProviderScope.containerOf(
      tester.element(find.byType(MiloApp)),
    );
    final session = container.read(instanceControllerProvider).verifiedSession!;
    final snapshot = container
        .read(
          nextUpProvider((
            session: session,
            selection: (type: NextUpMedia.anime, id: '91'),
          )),
        )
        .requireValue;
    expect(snapshot.episode?.target, (
      series: (type: NextUpMedia.anime, id: '91'),
      numbering: EpisodeNumbering.absolute,
      season: null,
      number: 403,
    ));
  });

  testWidgets(
    'Next Up handles empty, unsupported, missing and revoked states',
    (tester) async {
      await TokenStorage().save((
        instance: Uri.parse('https://milo.example'),
        token: 'next-up-session',
      ));
      final requests = <RequestOptions>[];
      await _open(tester, requests, [], (request) {
        switch (request.path) {
          case '/api/v1/session':
            return (200, {'role': 'admin'});
          case '/api/v1/library':
            return (200, _libraryData());
          case '/api/v1/next-up':
            return switch (request.queryParameters['id']) {
              null => (
                200,
                _nextUpData(state: 'no_eligible_episode', synced: null),
              ),
              '93' => (200, _nextUpData(state: 'unsupported')),
              '94' => (404, {'error': 'series_not_found'}),
              '95' => (401, {'error': 'session_invalid'}),
              _ => throw StateError('Unexpected series'),
            };
          default:
            throw StateError('Unexpected request');
        }
      });

      final router = ProviderScope.containerOf(
        tester.element(find.byType(MiloApp)),
      ).read(routerProvider);
      router.go('/library/next-up');
      await tester.pumpAndSettle();
      expect(
        find.text('Refresh your library to check for the next episode.'),
        findsOneWidget,
      );
      router.go('/library/next-up?type=anime&id=93');
      await tester.pumpAndSettle();
      expect(
        find.text('SIMKL could not verify the next episode for this series.'),
        findsOneWidget,
      );
      router.go('/library/next-up?type=show&id=94');
      await tester.pumpAndSettle();
      expect(
        find.text('This series is missing from your synced library.'),
        findsOneWidget,
      );
      final requestsBeforeInvalidSelection = requests
          .where((request) => request.path == '/api/v1/next-up')
          .length;
      router.go('/library/next-up?id=94');
      await tester.pumpAndSettle();
      expect(find.text('Next Up'), findsOneWidget);
      expect(
        requests.where((request) => request.path == '/api/v1/next-up').length,
        requestsBeforeInvalidSelection,
      );

      router.go('/library/next-up?type=show&id=95');
      await tester.pumpAndSettle();
      expect(
        find.text('Your session ended. Sign in with SIMKL again.'),
        findsOneWidget,
      );
      expect((await TokenStorage().read())?.token, isNull);
      final nextUpRequests = requests
          .where((request) => request.path == '/api/v1/next-up')
          .length;
      router.go('/library/next-up');
      await tester.pumpAndSettle();
      expect(find.text('Continue with SIMKL'), findsOneWidget);
      expect(
        requests.where((request) => request.path == '/api/v1/next-up'),
        hasLength(nextUpRequests),
      );
    },
  );
  testWidgets(
    'Mark watched keeps the confirmed target until an explicit retry succeeds',
    (tester) async {
      await TokenStorage().save((
        instance: Uri.parse('https://milo.example'),
        token: 'watched-session',
      ));
      final pending = Completer<(int, Object?)>();
      final requests = <RequestOptions>[];
      final actions = <Object?>[];
      var projectionAdvanced = false;
      await _open(tester, requests, [], (request) {
        switch (request.path) {
          case '/api/v1/session':
            return (200, {'role': 'member'});
          case '/api/v1/library':
            return (
              200,
              _libraryData(
                items: [
                  (
                    '91',
                    'show',
                    'TV with the same title',
                    projectionAdvanced ? 'completed' : 'watching',
                  ),
                ],
                synced: '2026-11-02T10:00:00Z',
              ),
            );
          case '/api/v1/next-up':
            return (
              200,
              _nextUpData(
                episode: projectionAdvanced
                    ? {..._nextUpEpisode('Following episode'), 'number': 5}
                    : _nextUpEpisode('Confirmed episode'),
              ),
            );
          case '/api/v1/episodes/watched':
            expect(request.method, 'POST');
            expect(request.headers['Authorization'], 'Bearer watched-session');
            final data = request.data as Map<String, Object?>;
            final action = data['action'];
            expect(data, {
              'type': 'show',
              'id': '91',
              'numbering': 'season',
              'season': 2,
              'number': 4,
              'action': action,
            });
            actions.add(action);
            switch (action) {
              case 'submit':
                return pending.future;
              case 'verify':
                return (
                  200,
                  _watchOutcome('temporarily_unavailable', canRetry: true),
                );
              case 'retry':
                return (200, _watchOutcome('already_watched'));
            }
          case '/api/v1/library/refresh':
            expect(actions, ['submit', 'verify', 'retry']);
            expect(request.method, 'POST');
            projectionAdvanced = true;
            return (200, _libraryData());
        }
        throw StateError('Unexpected request');
      });
      final router = ProviderScope.containerOf(
        tester.element(find.byType(MiloApp)),
      ).read(routerProvider);
      router.go('/library/next-up');
      await tester.pumpAndSettle();
      await tester.tap(find.text('Mark watched'));
      await tester.pumpAndSettle();
      expect(find.text('Mark this episode watched?'), findsOneWidget);
      expect(find.text('Confirmed episode'), findsOneWidget);
      expect(find.text('Season 2, Episode 4'), findsOneWidget);
      expect(actions, isEmpty);
      await tester.tap(find.text('Cancel'));
      await tester.pumpAndSettle();
      expect(actions, isEmpty);
      await tester.tap(find.text('Mark watched'));
      await tester.pumpAndSettle();
      await tester.tap(find.text('Confirm watched'));
      await tester.tap(find.text('Confirm watched'));
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 100));
      expect(find.bySemanticsLabel('Checking watched status'), findsOneWidget);
      expect(actions, ['submit']);

      pending.complete((503, {'error': 'episode_watched_unavailable'}));
      await tester.pumpAndSettle();
      expect(
        find.text('Could not verify whether this episode was marked watched.'),
        findsOneWidget,
      );
      expect(find.text('Retry mark watched'), findsNothing);
      expect(find.text('Following episode'), findsNothing);
      expect(requests.where((r) => r.path == '/api/v1/next-up'), hasLength(1));
      router.go('/library');
      await tester.pumpAndSettle();
      router.go('/library/next-up?type=show&id=91');
      await tester.pumpAndSettle();
      expect(find.text('Mark watched'), findsNothing);
      expect(actions, ['submit']);
      await tester.tap(find.text('Check result'));
      await tester.pumpAndSettle();
      expect(actions, ['submit', 'verify']);
      expect(find.text('Confirmed episode'), findsOneWidget);
      await tester.tap(find.text('Retry mark watched'));
      await tester.pumpAndSettle();
      expect(actions, ['submit', 'verify', 'retry']);
      expect(find.text('Episode marked watched'), findsOneWidget);
      expect(find.text('Confirmed episode'), findsOneWidget);
      expect(find.text('Following episode'), findsNothing);
      await tester.tap(find.text('Done'));
      await tester.pumpAndSettle();
      expect(find.text('Following episode'), findsOneWidget);
      router.go('/library');
      await tester.pumpAndSettle();
      await tester.ensureVisible(find.text('TV Shows'));
      await tester.tap(find.text('TV Shows'));
      await tester.pumpAndSettle();
      expect(find.text('TV with the same title'), findsOneWidget);
      expect(find.text('Completed'), findsNWidgets(2));
      expect(
        requests.where((r) => r.path == '/api/v1/library/refresh'),
        hasLength(1),
      );
    },
  );
  testWidgets(
    'Mark watched exposes acknowledgment and ignores late proof after sign-out',
    (tester) async {
      await TokenStorage().save((
        instance: Uri.parse('https://milo.example'),
        token: 'first',
      ));
      final verification = Completer<(int, Object?)>();
      final requests = <RequestOptions>[];
      await _open(tester, requests, [], (request) {
        final token = request.headers['Authorization'];
        switch ((request.method, request.path)) {
          case ('GET', '/api/v1/session'):
            return (200, {'role': 'member'});
          case ('POST', '/api/v1/session/logout'):
            return (204, null);
          case ('POST', '/api/v1/auth/attempts'):
            return (201, _attempt);
          case ('POST', '/api/v1/auth/attempts/attempt-one/complete'):
            return (200, {'session_token': 'second'});
          case ('GET', '/api/v1/library'):
            return (200, _libraryData());
          case ('GET', '/api/v1/next-up'):
            return (
              200,
              _nextUpData(
                type: 'anime',
                episode: _nextUpEpisode(
                  token == 'Bearer first'
                      ? 'First account episode'
                      : 'Second account episode',
                  absolute: true,
                ),
              ),
            );
          case ('POST', '/api/v1/episodes/watched'):
            expect(token, 'Bearer first');
            final data = request.data as Map<String, Object?>;
            final action = data['action'];
            expect(data, {
              'type': 'anime',
              'id': '91',
              'numbering': 'absolute',
              'season': null,
              'number': 403,
              'action': action,
            });
            return switch (action) {
              'submit' => (200, _watchOutcome('accepted', canVerify: true)),
              'verify' => verification.future,
              _ => throw StateError('Unexpected action'),
            };
        }
        throw StateError('Unexpected request');
      });
      final router = ProviderScope.containerOf(
        tester.element(find.byType(MiloApp)),
      ).read(routerProvider);
      router.go('/library/next-up?type=anime&id=91');
      await tester.pumpAndSettle();
      await tester.tap(find.text('Mark watched'));
      await tester.pumpAndSettle();
      expect(find.text('Episode 403 (absolute numbering)'), findsOneWidget);
      await tester.tap(find.text('Confirm watched'));
      await tester.pumpAndSettle();
      expect(find.text('Update sent'), findsOneWidget);
      expect(find.text('Episode marked watched'), findsNothing);
      expect(find.text('Retry mark watched'), findsNothing);
      await tester.tap(find.text('Check result'));
      await tester.pump();
      await tester.pump(const Duration(milliseconds: 100));
      expect(
        requests.where((r) => r.path == '/api/v1/episodes/watched'),
        hasLength(2),
      );
      router.go('/profile');
      await tester.pumpAndSettle();
      await tester.tap(find.text('Sign out'));
      await tester.pumpAndSettle();
      await tester.tap(find.text('Continue with SIMKL'));
      await tester.pumpAndSettle();
      router.go('/library/next-up?type=anime&id=91');
      await tester.pumpAndSettle();
      verification.complete((200, _watchOutcome('already_watched')));
      await tester.pumpAndSettle();
      expect(find.text('Second account episode'), findsOneWidget);
      expect(find.text('First account episode'), findsNothing);
      expect(find.text('Mark watched'), findsOneWidget);
      expect(find.text('Episode marked watched'), findsNothing);
      expect(
        requests.where((r) => r.path == '/api/v1/library/refresh'),
        isEmpty,
      );
    },
  );
  testWidgets(
    'Commands scope selection and confirmation to the visible episode',
    (tester) async {
      await TokenStorage().save((
        instance: Uri.parse('https://milo.example'),
        token: 'commands-session',
      ));
      const show = {
        'type': 'show',
        'id': '91',
        'numbering': 'season',
        'season': 2,
        'number': 4,
      };
      const anime = {
        'type': 'anime',
        'id': '91',
        'numbering': 'absolute',
        'season': null,
        'number': 403,
      };
      const named = 'Mark TV with the same title watched';
      const contextual = 'Mark this episode watched';
      final verification = Completer<(int, Object?)>();
      Map<String, Object?> prompt(Map<String, Object?> coordinates) => {
        'state': 'confirm',
        'target': {...coordinates, 'title': 'TV with the same title'},
        'confirmation_id': 'exact-prompt',
        'expires_at': DateTime.now()
            .add(const Duration(minutes: 2))
            .toIso8601String(),
      };
      final requests = <RequestOptions>[];
      await _open(tester, requests, [], (request) {
        switch ((request.method, request.path)) {
          case ('GET', '/api/v1/session'):
            return (200, {'role': 'member'});
          case ('GET', '/api/v1/library'):
            return (200, _libraryData(synced: '2026-11-02T10:00:00Z'));
          case ('POST', '/api/v1/library/refresh'):
            return (200, _libraryData());
          case ('GET', '/api/v1/next-up'):
            return (200, _nextUpData(episode: _nextUpEpisode('Season finale')));
          case ('POST', '/api/v1/commands/resolve'):
            final data = request.data as Map<String, Object?>;
            return switch (data['text']) {
              "What's next?" => (200, {'state': 'next_up'}),
              named when data.containsKey('selection') => (
                200,
                prompt(data['selection'] as Map<String, Object?>),
              ),
              named => (
                200,
                {
                  'state': 'choose',
                  'choices': [
                    {...show, 'title': 'TV with the same title'},
                    {...anime, 'title': 'TV with the same title'},
                  ],
                },
              ),
              contextual => (200, prompt(show)),
              'cancel' => (200, {'state': 'canceled'}),
              _ => (200, {'state': 'unsupported'}),
            };
          case ('POST', '/api/v1/commands/confirm'):
            return (
              200,
              requests.where((r) => r.path == request.path).length == 1
                  ? _watchOutcome('accepted', canVerify: true)
                  : {'state': 'stale'},
            );
          case ('POST', '/api/v1/commands/cancel'):
            return (200, {'state': 'canceled'});
          case ('POST', '/api/v1/episodes/watched'):
            return verification.future;
        }
        throw StateError('Unexpected request');
      });
      final router = ProviderScope.containerOf(
        tester.element(find.byType(MiloApp)),
      ).read(routerProvider);
      Future<void> openCommands() async {
        await tester.tap(find.byTooltip('Commands'));
        await tester.pumpAndSettle();
      }

      Future<void> send(String text) async {
        await tester.enterText(find.byType(TextField), text);
        await tester.tap(find.byTooltip('Send command'));
        await tester.pumpAndSettle();
      }

      Iterable<RequestOptions> commands(String action) =>
          requests.where((r) => r.path == '/api/v1/commands/$action');

      router.go('/library');
      await tester.pumpAndSettle();
      await openCommands();
      await send('yes');
      expect(find.text('There is no episode to confirm.'), findsOneWidget);
      expect(commands('resolve'), isEmpty);
      await send('Do not mark anything watched');
      expect(find.text('Confirm watched'), findsNothing);
      await send(named);
      expect(commands('resolve').last.data, {'text': named});
      final choice = find.bySemanticsLabel(
        'Choose TV with the same title. Episode 403 (absolute numbering)',
      );
      await Scrollable.ensureVisible(tester.element(choice), alignment: .5);
      await tester.pumpAndSettle();
      await tester.tap(choice);
      await tester.pumpAndSettle();
      expect(commands('resolve').last.data, {
        'text': named,
        'selection': anime,
      });
      expect(find.text('Episode 403 (absolute numbering)'), findsOneWidget);
      await send('cancel');
      expect(find.text('Command canceled.'), findsOneWidget);
      expect(commands('confirm'), isEmpty);
      expect(commands('cancel'), hasLength(1));
      expect(commands('cancel').single.data, {
        'confirmation_id': 'exact-prompt',
      });

      await send("What's next?");
      expect(find.text('Season finale'), findsOneWidget);
      await openCommands();
      await send(contextual);
      expect(commands('resolve').last.data, {
        'text': contextual,
        'context': show,
      });
      expect(find.text('Season 2, Episode 4'), findsOneWidget);
      router.pop();
      await tester.pumpAndSettle();
      expect(commands('cancel'), hasLength(2));
      await openCommands();
      await send('yes');
      expect(commands('confirm'), isEmpty);
      await send(contextual);
      final confirm = find.text('Confirm watched');
      await tester.ensureVisible(confirm);
      await tester.tap(confirm);
      await tester.tap(confirm);
      await tester.pumpAndSettle();
      expect(commands('confirm'), hasLength(1));
      expect(commands('confirm').single.data, {
        'confirmation_id': 'exact-prompt',
      });
      expect(find.text('Update sent'), findsOneWidget);
      expect(
        requests.where((r) => r.path == '/api/v1/library/refresh'),
        isEmpty,
      );
      router.pop();
      await tester.pumpAndSettle();
      await tester.tap(find.text('Check result'));
      await tester.pump(const Duration(milliseconds: 100));
      expect(
        requests.singleWhere((r) => r.path == '/api/v1/episodes/watched').data,
        {...show, 'action': 'verify'},
      );
      await openCommands();
      await send(contextual);
      await tester.enterText(find.byType(TextField), 'yes');
      await tester.tap(find.byTooltip('Send command'));
      await tester.pump(const Duration(milliseconds: 100));
      expect(commands('confirm'), hasLength(1));
      verification.complete((200, _watchOutcome('already_watched')));
      await tester.pumpAndSettle();
      expect(
        requests.where((r) => r.path == '/api/v1/library/refresh'),
        hasLength(1),
      );
      expect(commands('confirm'), hasLength(2));
      expect(
        find.textContaining('confirmation is no longer available'),
        findsOneWidget,
      );
      router.pop();
      await tester.pumpAndSettle();
      expect(find.text('Episode marked watched'), findsOneWidget);
      await openCommands();
      await send(contextual);
      await send('yes');
      expect(commands('confirm'), hasLength(3));
      expect(
        find.textContaining('confirmation is no longer available'),
        findsOneWidget,
      );
      router.pop();
      await tester.pumpAndSettle();
      expect(find.text('Episode marked watched'), findsOneWidget);
    },
  );

  for (final provider in ['disabled', 'groq']) {
    testWidgets(
      'Voice commands disclose $provider and protect exact confirmation',
      (tester) async {
        await TokenStorage().save((
          instance: Uri.parse('https://milo.example'),
          token: 'voice-session',
        ));
        final voice = FixtureVoiceInput(permission: false);
        final requests = <RequestOptions>[];
        final replies = <(int, Object?)>[
          (429, {'error': 'speech_rate_limited'}),
          (200, {'text': 99}),
          (200, {'text': 'yes'}),
          (200, {'text': ''}),
          (200, {'text': 'background noise'}),
          (200, {'text': 'Mark this episode watched'}),
          (429, {'error': 'speech_rate_limited'}),
          (200, {'text': 'yes'}),
        ];
        await _open(
          tester,
          requests,
          [],
          (request) => switch ((request.method, request.path)) {
            ('GET', '/api/v1/instance') => (
              200,
              {'setup_required': false, 'speech': provider},
            ),
            ('GET', '/api/v1/session') => (200, {'role': 'member'}),
            ('GET', '/api/v1/library') => (200, _libraryData()),
            ('GET', '/api/v1/next-up') => (
              200,
              _nextUpData(episode: _nextUpEpisode('Season finale')),
            ),
            ('POST', '/api/v1/commands/transcribe') => replies.removeAt(0),
            ('POST', '/api/v1/commands/resolve') => switch ((request.data
                as Map<String, Object?>)['text']) {
              '' || 'background noise' => (200, {'state': 'unsupported'}),
              _ => (
                200,
                {
                  'state': 'confirm',
                  'target': {
                    'type': 'show',
                    'id': '91',
                    'title': 'Fixture Show',
                    'numbering': 'season',
                    'season': 2,
                    'number': 4,
                  },
                  'confirmation_id': 'voice-prompt',
                  'expires_at': DateTime.now()
                      .add(const Duration(minutes: 2))
                      .toIso8601String(),
                },
              ),
            },
            ('POST', '/api/v1/commands/confirm') => (
              200,
              _watchOutcome('accepted', canVerify: true),
            ),
            _ => throw StateError('Unexpected request'),
          },
          voice: voice,
        );
        final router = ProviderScope.containerOf(
          tester.element(find.byType(MiloApp)),
        ).read(routerProvider);
        router.go('/library/next-up?type=show&id=91');
        await tester.pumpAndSettle();
        await tester.tap(find.byTooltip('Commands'));
        await tester.pumpAndSettle();
        expect(find.byType(TextField), findsOneWidget);
        if (provider == 'disabled') {
          expect(find.text('Press to talk'), findsNothing);
          expect(
            find.text('Voice commands are disabled on this instance.'),
            findsOneWidget,
          );
          expect(voice.calls, isEmpty);
          return;
        }
        Future<void> tap(String label) async {
          final item = find.text(label);
          await tester.ensureVisible(item);
          await tester.tap(item);
          await tester.pumpAndSettle();
        }

        Future<void> record() async {
          await tap('Press to talk');
          await tap('Stop recording');
        }

        Iterable<RequestOptions> calls(String action) =>
            requests.where((r) => r.path == '/api/v1/commands/$action');
        expect(
          find.byTooltip(
            'Audio goes through your Milo instance to Groq for transcription.',
          ),
          findsOneWidget,
        );
        expect(find.text('Audio via Milo → Groq'), findsOneWidget);
        await tap('Press to talk');
        expect(voice.calls, ['stopSpeaking', 'permission']);
        expect(
          find.text('Microphone access is off. You can still type a command.'),
          findsOneWidget,
        );
        expect(calls('transcribe'), isEmpty);
        voice.permission = true;
        await tap('Press to talk');
        tester.binding.handleAppLifecycleStateChanged(
          AppLifecycleState.inactive,
        );
        await tester.pumpAndSettle();
        tester.binding.handleAppLifecycleStateChanged(
          AppLifecycleState.resumed,
        );
        expect(voice.calls, contains('discard'));
        expect(
          find.text('Recording or transcription interrupted.'),
          findsOneWidget,
        );
        expect(calls('transcribe'), isEmpty);

        final validAudio = voice.audio;
        voice.audio = Uint8List(0);
        await record();
        expect(
          find.text('No usable audio was recorded. Try again.'),
          findsOneWidget,
        );
        voice.audio = Uint8List(maximumSpeechWavBytes + 1);
        await record();
        expect(
          find.text('Recording is too long. Try a shorter command.'),
          findsOneWidget,
        );
        expect(calls('transcribe'), isEmpty);
        voice.audio = validAudio;
        final gesture = await tester.startGesture(
          tester.getCenter(find.text('Press to talk')),
        );
        await tester.pump(const Duration(milliseconds: 700));
        expect(find.text('Stop recording'), findsOneWidget);
        await gesture.up();
        await tester.pumpAndSettle();
        expect(
          find.text('Voice transcription is busy. Try again shortly.'),
          findsOneWidget,
        );
        await record();
        expect(
          find.text(
            'Could not transcribe the recording. Try again or type a command.',
          ),
          findsOneWidget,
        );
        await record();
        expect(find.text('There is no episode to confirm.'), findsOneWidget);
        expect(calls('resolve').single.data, {
          'text': 'yes',
          'context': {
            'type': 'show',
            'id': '91',
            'numbering': 'season',
            'season': 2,
            'number': 4,
          },
          'scope': {'type': 'show', 'id': '91'},
        });
        expect(calls('confirm'), isEmpty);
        await record();
        expect(
          find.text(
            'Could not transcribe the recording. Try again or type a command.',
          ),
          findsOneWidget,
        );
        expect(calls('confirm'), isEmpty);
        await record();
        expect(calls('resolve').last.data, {
          'text': 'background noise',
          'context': {
            'type': 'show',
            'id': '91',
            'numbering': 'season',
            'season': 2,
            'number': 4,
          },
          'scope': {'type': 'show', 'id': '91'},
        });
        expect(calls('confirm'), isEmpty);
        await record();
        expect(find.text('Confirm watched'), findsOneWidget);
        expect(calls('resolve').last.data, {
          'text': 'Mark this episode watched',
          'context': {
            'type': 'show',
            'id': '91',
            'numbering': 'season',
            'season': 2,
            'number': 4,
          },
          'scope': {'type': 'show', 'id': '91'},
        });
        final spoken = voice.calls.last;
        expect(spoken, startsWith('speak:Mark watched:'));
        expect(spoken, contains('Season finale. Season 2, Episode 4.'));
        expect(calls('confirm'), isEmpty);
        await record();
        expect(
          find.text('Voice transcription is busy. Try again shortly.'),
          findsOneWidget,
        );
        await record();
        expect(find.text('Heard: yes'), findsOneWidget);
        expect(find.text('Confirm watched'), findsOneWidget);
        expect(calls('resolve').last.data, {
          'text': 'yes',
          'context': {
            'type': 'show',
            'id': '91',
            'numbering': 'season',
            'season': 2,
            'number': 4,
          },
          'scope': {'type': 'show', 'id': '91'},
        });
        expect(calls('confirm'), isEmpty);
        final confirmation = find.widgetWithText(
          FilledButton,
          'Confirm watched',
        );
        expect(tester.widget<FilledButton>(confirmation).onPressed, isNotNull);
        expect(find.text('Season 2, Episode 4'), findsOneWidget);
        expect(calls('confirm'), isEmpty);
        await tap('Confirm watched');
        expect(calls('confirm').single.data, {
          'confirmation_id': 'voice-prompt',
        });
        expect(calls('transcribe').last.contentType, 'audio/wav');
        expect(calls('transcribe').last.data, validAudio);
        expect(find.text('Update sent'), findsOneWidget);
      },
    );
  }
}

Map<String, Object?> _watchOutcome(
  String state, {
  bool canVerify = false,
  bool canRetry = false,
}) => {
  'state': state,
  'can_verify': canVerify,
  'can_retry': canRetry,
  'retry_at': null,
};

Map<String, Object?> _nextUpData({
  String state = 'ready',
  String type = 'show',
  Map<String, Object?>? episode,
  String? synced = '2026-11-02T10:00:00Z',
  String? attempt,
  String? retry,
}) => {
  'state': state,
  'series': episode == null
      ? null
      : {'id': '91', 'type': type, 'title': 'TV with the same title'},
  'episode': episode,
  'last_success_at': synced,
  'last_attempt_at': attempt,
  'retry_at': retry,
};

Map<String, Object?> _nextUpEpisode(String title, {bool absolute = false}) => {
  'title': title,
  'season': absolute ? null : 2,
  'number': absolute ? 403 : 4,
  'numbering': absolute ? 'absolute' : 'season',
  'air_date': '2026-11-01',
};

Map<String, Object?> _libraryData({
  List<(String, String, String, String)> items = const [],
  String? synced,
  String? tried,
  String? retry,
}) => {
  'items': [
    for (final (id, type, title, status) in items)
      {'id': id, 'type': type, 'title': title, 'status': status},
  ],
  'last_success_at': synced,
  'last_attempt_at': tried,
  'retry_at': retry,
};

const _attempt = {
  'attempt_id': 'attempt-one',
  'authorization_url': 'https://simkl.com/oauth2/authorize',
};

Future<void> _connect(WidgetTester tester, String url) async {
  if (find.byType(TextField).evaluate().isEmpty) {
    await tester.tap(find.text('Connect to Milo'));
    await tester.pumpAndSettle();
  }
  await tester.enterText(find.byType(TextField), url);
  await tester.tap(find.text('Connect'));
  await tester.pumpAndSettle();
}

Future<void> _openProfile(WidgetTester tester) async {
  await tester.tap(find.byTooltip('Profile'));
  await tester.pumpAndSettle();
}

Future<void> _open(
  WidgetTester tester,
  List<RequestOptions> requests,
  List<Uri> opened,
  FutureOr<(int, Object?)> Function(RequestOptions) response, {
  FixtureVoiceInput? voice,
}) async {
  await tester.pumpWidget(
    ProviderScope(
      overrides: [
        voiceInputProvider.overrideWithValue(
          voice ?? FixtureVoiceInput(supported: false),
        ),
        instanceApiProvider.overrideWithValue((instance) {
          final dio = Dio(BaseOptions(baseUrl: instance.origin));
          dio.interceptors.add(
            InterceptorsWrapper(
              onRequest: (options, handler) async {
                final onDiscoveryHome =
                    options.path == '/api/v1/discovery' &&
                    ProviderScope.containerOf(
                              find.byType(MiloApp).evaluate().single,
                            )
                            .read(routerProvider)
                            .routeInformationProvider
                            .value
                            .uri
                            .path ==
                        '/discover';
                if (!onDiscoveryHome) requests.add(options);
                final (status, data) = onDiscoveryHome
                    ? (503, {'error': 'fixture home feed unavailable'})
                    : await response(options);
                handler.resolve(
                  Response(
                    requestOptions: options,
                    statusCode: status,
                    data: data,
                  ),
                );
              },
            ),
          );
          return InstanceApi(dio);
        }),
        signInBrowserProvider.overrideWithValue((uri) async {
          opened.add(uri);
          return true;
        }),
      ],
      child: const MiloApp(),
    ),
  );
  await tester.pumpAndSettle();
  if (find.text('Trending').evaluate().isNotEmpty) {
    await _openProfile(tester);
  }
}

Map<String, Object?> _catalogTitle(
  String type,
  String id, {
  String title = 'Same Title',
  String? status,
}) => {
  'type': type,
  'id': id,
  'title': title,
  'year': 2025,
  'poster': null,
  'url': null,
  'status': status,
};
