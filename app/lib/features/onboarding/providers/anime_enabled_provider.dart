import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:milo/app/providers.dart';

/// Provider that checks if anime features are enabled for the current user
/// Anime is enabled when AniList is connected
final animeEnabledProvider = FutureProvider<bool>((ref) async {
  final connectionsState = await ref.watch(providerConnectionsProvider.future);
  return connectionsState.isConnected('anilist');
});
