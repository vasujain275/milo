import 'dart:typed_data';

import 'package:milo/features/commands/data/voice_input.dart';

class FixtureVoiceInput implements VoiceInput {
  FixtureVoiceInput({this.permission = true, this.supported = true});

  bool permission;
  final calls = <String>[];
  Uint8List audio = _syntheticWav();

  @override
  final bool supported;
  @override
  Future<bool> hasPermission() async => permission;
  @override
  Future<bool> requestPermission() async {
    calls.add('permission');
    return permission;
  }

  @override
  Future<void> start() async => calls.add('start');
  @override
  Future<Uint8List> finish() async {
    calls.add('finish');
    return audio;
  }

  @override
  Future<void> discard() async => calls.add('discard');
  @override
  Future<void> speak(String text) async => calls.add('speak:$text');

  @override
  Future<void> readAction(String text) => speak(text);
  @override
  Future<void> stopSpeaking() async => calls.add('stopSpeaking');
}

Uint8List _syntheticWav() {
  const secondsPerSample = 16000;
  const samples = secondsPerSample ~/ 4;
  const pcmBytes = samples * 2;
  final wav = Uint8List(44 + pcmBytes);
  final header = ByteData.sublistView(wav);
  void string(int offset, String value) =>
      wav.setRange(offset, offset + value.length, value.codeUnits);
  string(0, 'RIFF');
  header.setUint32(4, 36 + pcmBytes, Endian.little);
  string(8, 'WAVEfmt ');
  header.setUint32(16, 16, Endian.little);
  header.setUint16(20, 1, Endian.little);
  header.setUint16(22, 1, Endian.little);
  header.setUint32(24, secondsPerSample, Endian.little);
  header.setUint32(28, secondsPerSample * 2, Endian.little);
  header.setUint16(32, 2, Endian.little);
  header.setUint16(34, 16, Endian.little);
  string(36, 'data');
  header.setUint32(40, pcmBytes, Endian.little);
  for (var i = 0; i < samples; i++) {
    header.setInt16(44 + i * 2, i % 40 < 20 ? 1200 : -1200, Endian.little);
  }
  return wav;
}
