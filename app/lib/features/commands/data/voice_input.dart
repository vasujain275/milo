import 'package:flutter/foundation.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../instance/controller/instance_controller.dart';
import '../../instance/data/instance_api.dart';

final voiceInputProvider = Provider<VoiceInput>(
  (ref) => const AndroidVoiceInput(),
);

final speechProvider = FutureProvider.autoDispose
    .family<SpeechProvider, Object>(
      (ref, session) => ref
          .read(instanceControllerProvider.notifier)
          .withVerifiedSession(session, (api, _) => api.speechProvider()),
    );

abstract interface class VoiceInput {
  bool get supported;
  Future<bool> hasPermission();
  Future<bool> requestPermission();
  Future<void> start();
  Future<Uint8List> finish();
  Future<void> discard();
  Future<void> speak(String text);
  Future<void> readAction(String text);
  Future<void> stopSpeaking();
}

class AndroidVoiceInput implements VoiceInput {
  const AndroidVoiceInput();

  static const _channel = MethodChannel('milo/voice');

  @override
  bool get supported =>
      !kIsWeb && defaultTargetPlatform == TargetPlatform.android;
  @override
  Future<bool> hasPermission() async =>
      await _channel.invokeMethod<bool>('hasPermission') ?? false;
  @override
  Future<bool> requestPermission() async =>
      await _channel.invokeMethod<bool>('requestPermission') ?? false;
  @override
  Future<void> start() => _channel.invokeMethod<void>('start');
  @override
  Future<Uint8List> finish() async =>
      await _channel.invokeMethod<Uint8List>('finish') ?? Uint8List(0);
  @override
  Future<void> discard() => _channel.invokeMethod<void>('discard');
  @override
  Future<void> speak(String text) => _channel.invokeMethod<void>('speak', text);
  @override
  Future<void> readAction(String text) =>
      _channel.invokeMethod<void>('readAction', text);
  @override
  Future<void> stopSpeaking() => _channel.invokeMethod<void>('stopSpeaking');
}
