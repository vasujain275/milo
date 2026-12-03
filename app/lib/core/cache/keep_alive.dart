import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';

/// Keeps a tab's last result briefly after it loses its last listener.
///
/// Riverpod still disposes the provider when [duration] expires, and an
/// explicit invalidation always bypasses this grace period.
void keepAliveWhileIdle(Ref ref, Duration duration) {
  final link = ref.keepAlive();
  Timer? timer;
  ref.onCancel(() {
    timer?.cancel();
    timer = Timer(duration, link.close);
  });
  ref.onResume(() => timer?.cancel());
  ref.onDispose(() => timer?.cancel());
}
