import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:milo/core/cache/keep_alive.dart';

void main() {
  test(
    'auto-disposed resources survive tab switches within the idle window',
    () async {
      var requests = 0;
      final provider = Provider.autoDispose<int>((ref) {
        keepAliveWhileIdle(ref, const Duration(milliseconds: 50));
        return ++requests;
      });
      final container = ProviderContainer();
      addTearDown(container.dispose);

      final first = container.listen(
        provider,
        (_, _) {},
        fireImmediately: true,
      );
      expect(first.read(), 1);
      first.close();

      final switchedBack = container.listen(
        provider,
        (_, _) {},
        fireImmediately: true,
      );
      expect(switchedBack.read(), 1);
      expect(requests, 1);
      switchedBack.close();

      await Future<void>.delayed(const Duration(milliseconds: 70));
      final afterExpiry = container.listen(
        provider,
        (_, _) {},
        fireImmediately: true,
      );
      expect(afterExpiry.read(), 2);
      expect(requests, 2);
      afterExpiry.close();
    },
  );

  test('explicit invalidation bypasses the idle cache', () {
    var requests = 0;
    final provider = Provider.autoDispose<int>((ref) {
      keepAliveWhileIdle(ref, const Duration(minutes: 10));
      return ++requests;
    });
    final container = ProviderContainer();
    addTearDown(container.dispose);

    final subscription = container.listen(
      provider,
      (_, _) {},
      fireImmediately: true,
    );
    expect(subscription.read(), 1);
    container.invalidate(provider);
    expect(subscription.read(), 2);
    expect(requests, 2);
    subscription.close();
  });

  test(
    'family requests deduplicate per scope and invalidation rejects old data',
    () async {
      final pending = <String, List<Completer<int>>>{};
      final provider = FutureProvider.autoDispose.family<int, String>((
        ref,
        key,
      ) {
        keepAliveWhileIdle(ref, const Duration(minutes: 10));
        final request = Completer<int>();
        pending.putIfAbsent(key, () => []).add(request);
        return request.future;
      });
      final container = ProviderContainer();
      addTearDown(container.dispose);

      final a1 = container.listen(provider('account-a'), (_, _) {});
      final a2 = container.listen(provider('account-a'), (_, _) {});
      final b = container.listen(provider('account-b'), (_, _) {});
      await Future<void>.delayed(Duration.zero);
      expect(pending['account-a'], hasLength(1));
      expect(pending['account-b'], hasLength(1));

      container.invalidate(provider('account-a'));
      final a3 = container.listen(provider('account-a'), (_, _) {});
      await Future<void>.delayed(Duration.zero);
      expect(pending['account-a'], hasLength(2));

      pending['account-a']![1].complete(2);
      await Future<void>.delayed(Duration.zero);
      pending['account-a']![0].complete(1);
      pending['account-b']![0].complete(9);
      await Future<void>.delayed(Duration.zero);
      expect(a3.read().value, 2);
      expect(b.read().value, 9);
      expect(a1.read().value, 2);
      expect(a2.read().value, 2);
      a1.close();
      a2.close();
      a3.close();
      b.close();
    },
  );
}
