import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:dio/dio.dart';
import 'package:material_ui/material_ui.dart';
import 'package:milo/features/instance/data/instance_api.dart';
import 'package:milo/features/taste_memory/data/taste_memory_repository.dart';
import 'package:milo/features/taste_memory/presentation/taste_memory_screen.dart';

void main() {
  testWidgets('off state explains scopes and confirms clear all', (
    tester,
  ) async {
    final repository = _FakeTasteMemoryRepository(
      memory: (
        enabled: false,
        preferences: <TastePreference>[],
        preferencesError: null,
      ),
    );
    await tester.pumpWidget(
      ProviderScope(
        overrides: [
          tasteMemoryRepositoryProvider.overrideWithValue(repository),
        ],
        child: const MaterialApp(
          home: TasteMemoryScreen(session: 'synthetic-account'),
        ),
      ),
    );
    await tester.pumpAndSettle();
    await tester.scrollUntilVisible(
      find.text('Taste memory is off'),
      300,
      scrollable: find.byType(Scrollable).first,
    );

    expect(find.text('Taste memory is off'), findsOneWidget);
    expect(find.text('SIMKL history'), findsOneWidget);
    expect(find.text('Saved preferences'), findsOneWidget);
    expect(find.text('This session'), findsOneWidget);
    expect(find.text('Add preference'), findsNothing);

    await tester.tap(find.text('Delete all saved preferences'));
    await tester.pumpAndSettle();
    expect(find.text('Delete all saved preferences?'), findsOneWidget);
    await tester.tap(find.text('Cancel'));
    await tester.pumpAndSettle();
    expect(repository.deleteAllCalls, 0);

    await tester.tap(find.text('Delete all saved preferences'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Delete all').last);
    await tester.pumpAndSettle();
    expect(repository.deleteAllCalls, 1);
  });

  testWidgets('enabled state lists explicit preferences with edit and delete', (
    tester,
  ) async {
    final repository = _FakeTasteMemoryRepository(
      memory: (
        enabled: true,
        preferences: [
          (
            id: 'fixture-id',
            scope: 'all',
            key: 'genre',
            value: 'science fiction',
            polarity: 'like',
            source: 'user_explicit',
          ),
        ],
        preferencesError: null,
      ),
    );
    await tester.pumpWidget(
      ProviderScope(
        overrides: [
          tasteMemoryRepositoryProvider.overrideWithValue(repository),
        ],
        child: const MaterialApp(
          home: TasteMemoryScreen(session: 'synthetic-account'),
        ),
      ),
    );
    await tester.pumpAndSettle();
    await tester.scrollUntilVisible(
      find.text('Your saved preferences'),
      300,
      scrollable: find.byType(Scrollable).first,
    );

    expect(find.text('Your saved preferences'), findsOneWidget);
    expect(find.text('Like science fiction'), findsOneWidget);
    expect(find.text('Edit science fiction'), findsOneWidget);
    expect(find.text('Delete science fiction'), findsOneWidget);
    expect(find.text('You explicitly saved this preference'), findsOneWidget);
  });

  testWidgets('list failure keeps consent and delete controls available', (
    tester,
  ) async {
    final repository = _FakeTasteMemoryRepository(
      memory: (
        enabled: true,
        preferences: <TastePreference>[],
        preferencesError: 'The service is temporarily unavailable.',
      ),
    );
    await tester.pumpWidget(
      ProviderScope(
        overrides: [
          tasteMemoryRepositoryProvider.overrideWithValue(repository),
        ],
        child: const MaterialApp(
          home: TasteMemoryScreen(session: 'synthetic-account'),
        ),
      ),
    );
    await tester.pumpAndSettle();
    await tester.scrollUntilVisible(
      find.text('Could not load saved preferences'),
      300,
      scrollable: find.byType(Scrollable).first,
    );

    expect(find.text('Could not load saved preferences'), findsOneWidget);
    expect(find.text('Delete all saved preferences'), findsOneWidget);
    expect(find.text('No saved preferences'), findsNothing);

    await tester.drag(find.byType(ListView), const Offset(0, 1000));
    await tester.pumpAndSettle();
    expect(find.text('Save explicit taste preferences'), findsOneWidget);

    await tester.scrollUntilVisible(
      find.text('Delete all saved preferences'),
      300,
      scrollable: find.byType(Scrollable).first,
    );
    await tester.tap(find.text('Delete all saved preferences'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Delete all').last);
    await tester.pumpAndSettle();
    expect(repository.deleteAllCalls, 1);
  });

  testWidgets('refresh hides prior preferences while the reload is held', (
    tester,
  ) async {
    final repository = _FakeTasteMemoryRepository(
      memory: (
        enabled: true,
        preferences: [_preference],
        preferencesError: null,
      ),
    );
    await tester.pumpWidget(
      ProviderScope(
        overrides: [
          tasteMemoryRepositoryProvider.overrideWithValue(repository),
        ],
        child: const MaterialApp(
          home: TasteMemoryScreen(session: 'synthetic-account'),
        ),
      ),
    );
    await tester.pumpAndSettle();
    await tester.scrollUntilVisible(
      find.text('Like science fiction'),
      300,
      scrollable: find.byType(Scrollable).first,
    );

    final container = ProviderScope.containerOf(
      tester.element(find.byType(TasteMemoryScreen)),
    );
    final reload = Completer<TasteMemory>();
    repository.loadOverride = () => reload.future;
    container.invalidate(tasteMemoryProvider('synthetic-account'));
    await tester.pump();

    expect(find.byType(CircularProgressIndicator), findsOneWidget);
    expect(find.text('Like science fiction'), findsNothing);

    reload.complete(repository.memory);
    await tester.pumpAndSettle();
    await tester.scrollUntilVisible(
      find.text('Like science fiction'),
      300,
      scrollable: find.byType(Scrollable).first,
    );
    expect(find.text('Like science fiction'), findsOneWidget);
  });

  testWidgets('external taste opt-out invalidates stale saved preferences', (
    tester,
  ) async {
    final repository = _FakeTasteMemoryRepository(
      memory: (
        enabled: true,
        preferences: [_preference],
        preferencesError: null,
      ),
    );
    await tester.pumpWidget(
      ProviderScope(
        overrides: [
          tasteMemoryRepositoryProvider.overrideWithValue(repository),
        ],
        child: const MaterialApp(
          home: TasteMemoryScreen(session: 'synthetic-account'),
        ),
      ),
    );
    await tester.pumpAndSettle();
    await tester.scrollUntilVisible(
      find.text('Like science fiction'),
      300,
      scrollable: find.byType(Scrollable).first,
    );

    var disabledResponse = true;
    repository.loadOverride = () async {
      if (disabledResponse) {
        disabledResponse = false;
        throw InstanceFailure.tasteMemoryDisabled;
      }
      return (
        enabled: false,
        preferences: <TastePreference>[],
        preferencesError: null,
      );
    };
    ProviderScope.containerOf(tester.element(find.byType(TasteMemoryScreen)))
        .invalidate(tasteMemoryProvider('synthetic-account'));
    await tester.pumpAndSettle();

    expect(repository.loadCalls, 3);
    expect(find.text('Like science fiction'), findsNothing);
    await tester.scrollUntilVisible(
      find.text('Taste memory is off'),
      300,
      scrollable: find.byType(Scrollable).first,
    );
    expect(find.text('Taste memory is off'), findsOneWidget);
  });

  testWidgets('mutation 403 reloads consent and hides stale preferences', (
    tester,
  ) async {
    final repository = _FakeTasteMemoryRepository(
      memory: (
        enabled: true,
        preferences: [_preference],
        preferencesError: null,
      ),
    );
    repository.deleteOverride = () async {
      repository.loadOverride = () async => (
        enabled: false,
        preferences: <TastePreference>[],
        preferencesError: null,
      );
      throw InstanceFailure.tasteMemoryDisabled;
    };
    await tester.pumpWidget(
      ProviderScope(
        overrides: [
          tasteMemoryRepositoryProvider.overrideWithValue(repository),
        ],
        child: const MaterialApp(
          home: TasteMemoryScreen(session: 'synthetic-account'),
        ),
      ),
    );
    await tester.pumpAndSettle();
    await tester.scrollUntilVisible(
      find.text('Delete science fiction'),
      300,
      scrollable: find.byType(Scrollable).first,
    );
    await tester.tap(find.text('Delete science fiction'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Delete preference'));
    await tester.pumpAndSettle();

    expect(repository.deleteCalls, 1);
    expect(repository.loadCalls, 2);
    expect(find.text('Like science fiction'), findsNothing);
    await tester.scrollUntilVisible(
      find.text('Taste memory is off'),
      300,
      scrollable: find.byType(Scrollable).first,
    );
    expect(find.text('Taste memory is off'), findsOneWidget);
  });
}

const TastePreference _preference = (
  id: 'fixture-id',
  scope: 'all',
  key: 'genre',
  value: 'science fiction',
  polarity: 'like',
  source: 'user_explicit',
);

class _FakeTasteMemoryRepository implements TasteMemoryRepository {
  _FakeTasteMemoryRepository({required this.memory});

  final TasteMemory memory;
  int deleteAllCalls = 0;
  int deleteCalls = 0;
  int loadCalls = 0;
  Future<TasteMemory> Function()? loadOverride;
  Future<void> Function()? deleteOverride;

  @override
  Future<void> delete(Object session, String? id) async {
    if (id != null) deleteCalls++;
    if (id == null) deleteAllCalls++;
    await deleteOverride?.call();
  }

  @override
  Future<TasteMemory> load(Object session, CancelToken cancel) {
    loadCalls++;
    return loadOverride?.call() ?? Future.value(memory);
  }

  @override
  Future<void> save(
    Object session,
    TastePreferenceDraft draft, {
    String? id,
  }) async {}

  @override
  Future<void> setEnabled(Object session, bool enabled) async {}
}
