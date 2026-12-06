import 'dart:async';
import 'dart:convert';
import 'dart:typed_data';

import 'package:dio/dio.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:material_ui/material_ui.dart' hide Color;
import 'package:milo/features/catalog/data/catalog_repository.dart';
import 'package:milo/features/discovery/presentation/recommendation_feedback_controls.dart';
import 'package:milo/features/instance/controller/instance_controller.dart';
import 'package:milo/features/instance/data/instance_api.dart';

void main() {
  testWidgets('missing impression stays visible but never offers actions', (
    tester,
  ) async {
    await tester.pumpWidget(
      const ProviderScope(
        child: MaterialApp(
          home: Scaffold(
            body: RecommendationFeedbackControls(
              session: 'feedback-test',
              candidateImpressionId: null,
              mediaType: CatalogMedia.movie,
              simklItemId: '123',
            ),
          ),
        ),
      ),
    );

    expect(find.text('Feedback unavailable'), findsOneWidget);
    expect(find.text('Loved it'), findsNothing);
  });

  testWidgets('Not for me offers only the allowlisted optional reasons', (
    tester,
  ) async {
    await tester.pumpWidget(
      const ProviderScope(
        child: MaterialApp(
          home: Scaffold(
            body: RecommendationFeedbackControls(
              session: 'feedback-test',
              candidateImpressionId: '00000000-0000-4000-8000-000000000001',
              mediaType: CatalogMedia.movie,
              simklItemId: '123',
            ),
          ),
        ),
      ),
    );

    await tester.tap(find.text('Not for me'));
    await tester.pump();

    expect(find.text('Optional reason'), findsOneWidget);
    expect(find.text('Too slow'), findsOneWidget);
    expect(find.text('Too dark'), findsOneWidget);
    expect(find.text('Too long'), findsOneWidget);
    expect(find.text('Wrong mood'), findsOneWidget);
    expect(find.text('Not my genre'), findsOneWidget);
    expect(find.text('Send feedback'), findsOneWidget);
  });

  testWidgets('settles a pending request when a route covers the card', (
    tester,
  ) async {
    final adapter = _QueuedFeedbackAdapter();
    final api = _api(adapter);
    await tester.pumpWidget(
      ProviderScope(
        overrides: [
          instanceControllerProvider.overrideWith(() => _FeedbackSession(api)),
        ],
        child: MaterialApp(
          home: Builder(
            builder: (context) => Scaffold(
              body: Column(
                children: [
                  RecommendationFeedbackControls(
                    session: 'feedback-test',
                    candidateImpressionId: _candidateId,
                    mediaType: CatalogMedia.movie,
                    simklItemId: '123',
                  ),
                  TextButton(
                    onPressed: () => Navigator.of(context).push<void>(
                      MaterialPageRoute<void>(
                        builder: (context) => Scaffold(
                          body: TextButton(
                            onPressed: () => Navigator.of(context).pop(),
                            child: const Text('Return to card'),
                          ),
                        ),
                      ),
                    ),
                    child: const Text('Cover card'),
                  ),
                ],
              ),
            ),
          ),
        ),
      ),
    );

    await tester.tap(find.text('Loved it'));
    await tester.pump();
    expect(find.text('Saving feedback…'), findsOneWidget);
    await tester.tap(find.text('Cover card'));
    await tester.pumpAndSettle();

    adapter.pending.single.complete(
      _response({
        'request_id': _requestId(adapter.requests.single),
        'candidate_impression_id': _candidateId,
        'action': 'loved',
        'scope': 'solo',
        'expires_at': '2027-01-01T00:00:00Z',
      }),
    );
    await tester.pump();
    await tester.tap(find.text('Return to card'));
    await tester.pumpAndSettle();

    expect(find.text('Feedback saved.'), findsOneWidget);
  });

  testWidgets('malformed success and server error retry with the same UUID', (
    tester,
  ) async {
    final adapter = _QueuedFeedbackAdapter()
      ..responses.addAll([
        _response({
          'request_id': '00000000-0000-4000-8000-000000000099',
          'candidate_impression_id': _candidateId,
          'action': 'loved',
          'scope': 'solo',
          'expires_at': '2027-01-01T00:00:00Z',
        }),
        _response({'error': 'temporarily_unavailable'}, status: 500),
      ]);
    await tester.pumpWidget(_feedbackApp(adapter));

    await tester.tap(find.text('Loved it'));
    await tester.pumpAndSettle();
    expect(find.text('Couldn’t save feedback. Try again.'), findsOneWidget);
    final id = _requestId(adapter.requests[0]);

    await tester.tap(find.text('Retry'));
    await tester.pumpAndSettle();
    expect(find.text('Couldn’t save feedback. Try again.'), findsOneWidget);
    expect(_requestId(adapter.requests[1]), id);

    adapter.responses.add(
      _response({
        'request_id': id,
        'candidate_impression_id': _candidateId,
        'action': 'loved',
        'scope': 'solo',
        'expires_at': '2027-01-01T00:00:00Z',
      }),
    );
    await tester.tap(find.text('Retry'));
    await tester.pumpAndSettle();
    expect(_requestId(adapter.requests[2]), id);
    expect(find.text('Feedback saved.'), findsOneWidget);
  });

  testWidgets('Discover-style rows retain a reason draft and retry UUID', (
    tester,
  ) async {
    final adapter = _QueuedFeedbackAdapter()
      ..responses.add(
        _response({'error': 'temporarily_unavailable'}, status: 503),
      );
    adapter.responder = (request) => _response({
      'request_id': _requestId(request),
      'candidate_impression_id': _candidateId,
      'action': 'not_for_me',
      'scope': 'solo',
      'expires_at': '2027-01-01T00:00:00Z',
    });
    final controller = ScrollController();
    await tester.pumpWidget(
      ProviderScope(
        overrides: [
          instanceControllerProvider.overrideWith(
            () => _FeedbackSession(_api(adapter)),
          ),
        ],
        child: MaterialApp(
          home: Scaffold(
            body: ListView.builder(
              controller: controller,
              itemExtent: 300,
              itemCount: 40,
              itemBuilder: (context, index) => RecommendationFeedbackControls(
                key: ValueKey(('feedback-test', index)),
                session: 'feedback-test',
                candidateImpressionId: index == 0
                    ? _candidateId
                    : '00000000-0000-4000-8000-${(index + 2).toRadixString(16).padLeft(12, '0')}',
                mediaType: CatalogMedia.movie,
                simklItemId: '${index + 123}',
              ),
            ),
          ),
        ),
      ),
    );

    await tester.tap(find.text('Not for me').first);
    await tester.pump();
    await tester.tap(find.text('Too slow'));
    await tester.pump();

    controller.jumpTo(300 * 30);
    await tester.pumpAndSettle();
    expect(find.text('Too slow'), findsNothing);
    controller.jumpTo(0);
    await tester.pumpAndSettle();
    final tooSlow = tester.widget<FilterChip>(
      find.byKey(const ValueKey('feedback-reason-too_slow')),
    );
    expect(tooSlow.selected, isTrue);

    await tester.tap(find.text('Send feedback'));
    await tester.pumpAndSettle();
    expect(adapter.requests, hasLength(1));
    final id = _requestId(adapter.requests.single);
    expect((adapter.requests.single.data as Map)['reason'], 'too_slow');
    expect(find.text('Couldn’t save feedback. Try again.'), findsOneWidget);

    controller.jumpTo(300 * 30);
    await tester.pumpAndSettle();
    expect(find.text('Retry'), findsNothing);
    controller.jumpTo(0);
    await tester.pumpAndSettle();
    expect(find.text('Retry'), findsOneWidget);

    await tester.tap(find.text('Retry'));
    await tester.pumpAndSettle();
    expect(adapter.requests, hasLength(2));
    expect(_requestId(adapter.requests[1]), id);
    expect((adapter.requests[1].data as Map)['reason'], 'too_slow');
    expect(find.text('Feedback saved.'), findsOneWidget);

    controller.jumpTo(300 * 30);
    await tester.pumpAndSettle();
    expect(find.text('Feedback saved.'), findsNothing);
    controller.jumpTo(0);
    await tester.pumpAndSettle();
    expect(find.text('Feedback saved.'), findsOneWidget);
    controller.dispose();
  });
}

const _candidateId = '00000000-0000-4000-8000-000000000002';

Widget _feedbackApp(_QueuedFeedbackAdapter adapter) => ProviderScope(
  overrides: [
    instanceControllerProvider.overrideWith(
      () => _FeedbackSession(_api(adapter)),
    ),
  ],
  child: const MaterialApp(
    home: Scaffold(
      body: RecommendationFeedbackControls(
        session: 'feedback-test',
        candidateImpressionId: _candidateId,
        mediaType: CatalogMedia.movie,
        simklItemId: '123',
      ),
    ),
  ),
);

InstanceApi _api(HttpClientAdapter adapter) => InstanceApi(
  Dio(BaseOptions(baseUrl: 'https://milo.test'))..httpClientAdapter = adapter,
);

String _requestId(RequestOptions request) =>
    (request.data as Map)['request_id'] as String;

ResponseBody _response(Object body, {int status = 200}) =>
    ResponseBody.fromString(
      jsonEncode(body),
      status,
      headers: {
        Headers.contentTypeHeader: [Headers.jsonContentType],
      },
    );

class _FeedbackSession extends InstanceController {
  _FeedbackSession(this.api);

  final InstanceApi api;

  @override
  InstanceState build() => (
    phase: InstancePhase.signedIn,
    instance: Uri.parse('https://milo.test'),
    setupRequired: false,
    role: 'member',
    verifiedSession: 'feedback-test',
    message: null,
  );

  @override
  Future<T> withVerifiedSession<T>(
    Object session,
    Future<T> Function(InstanceApi api, String token) operation,
  ) => operation(api, 'synthetic-token');
}

class _QueuedFeedbackAdapter implements HttpClientAdapter {
  final List<RequestOptions> requests = [];
  final List<Completer<ResponseBody>> pending = [];
  final List<ResponseBody> responses = [];
  ResponseBody Function(RequestOptions request)? responder;

  @override
  Future<ResponseBody> fetch(
    RequestOptions options,
    Stream<Uint8List>? requestStream,
    Future<void>? cancelFuture,
  ) {
    requests.add(options);
    if (responses.isNotEmpty) return Future.value(responses.removeAt(0));
    if (responder case final responder?) {
      return Future.value(responder(options));
    }
    final completer = Completer<ResponseBody>();
    pending.add(completer);
    return completer.future;
  }

  @override
  void close({bool force = false}) {}
}
