import 'dart:async';

import 'package:dio/dio.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../../commands/data/voice_input.dart';
import '../../instance/controller/instance_controller.dart';
import '../../instance/data/instance_api.dart';

class ConversationVoice extends ConsumerStatefulWidget {
  const ConversationVoice({
    super.key,
    required this.session,
    required this.enabled,
    required this.onRecording,
    required this.onTranscript,
  });

  final Object session;
  final bool enabled;
  final VoidCallback onRecording;
  final ValueChanged<String> onTranscript;

  @override
  ConsumerState<ConversationVoice> createState() => _ConversationVoiceState();
}

class _ConversationVoiceState extends ConsumerState<ConversationVoice> {
  late final VoiceInput _voice = ref.read(voiceInputProvider);
  late final AppLifecycleListener _lifecycle;
  Future<void>? _capture;
  CancelToken? _upload;
  Timer? _limit;
  bool _requestingPermission = false;
  bool _held = false;
  bool _foreground = true;
  String? _notice;

  @override
  void initState() {
    super.initState();
    _lifecycle = AppLifecycleListener(
      onResume: () => _foreground = true,
      onInactive: () {
        _foreground = false;
        if (!_requestingPermission && (_capture != null || _upload != null)) {
          _cancel('Voice input interrupted.');
        }
      },
    );
  }

  @override
  void dispose() {
    _lifecycle.dispose();
    _discard();
    super.dispose();
  }

  bool get _active => mounted && ModalRoute.of(context)?.isCurrent == true;

  void _discard() {
    _limit?.cancel();
    _upload?.cancel();
    if (_capture != null) _voice.discard().ignore();
    _upload = null;
    _capture = null;
    _held = false;
  }

  void _cancel(String message) {
    _discard();
    if (mounted) setState(() => _notice = message);
  }

  Future<void> _start() async {
    if (!_active ||
        !_foreground ||
        !widget.enabled ||
        _capture != null ||
        _requestingPermission) {
      return;
    }
    widget.onRecording();
    final capture = _begin();
    setState(() {
      _capture = capture;
      _notice = null;
    });
    try {
      await capture;
    } on Exception {
      if (_active && _capture == capture) {
        _cancel('Could not start the microphone. You can still type.');
      }
    }
  }

  Future<void> _begin() async {
    await _voice.stopSpeaking();
    final attempt = _capture;
    if (!_active || !_foreground || attempt == null) return;
    final allowed = await _voice.hasPermission();
    if (!_active || !_foreground || attempt != _capture) return;
    if (!allowed) {
      _discard();
      setState(() => _requestingPermission = true);
      var granted = false;
      try {
        granted = await _voice.requestPermission();
      } on Exception {
        // The system dialog may be unavailable while the app is inactive.
      } finally {
        if (mounted) {
          setState(() {
            _requestingPermission = false;
            _notice = granted
                ? 'Microphone ready. Press to talk.'
                : 'Microphone access is off. You can still type.';
          });
        }
      }
      return;
    }
    await _voice.start();
    if (!_active || attempt != _capture || _upload != null) return;
    _limit = Timer(const Duration(seconds: 15), () {
      if (_active && attempt == _capture) {
        setState(() => _notice = 'Recording limit reached. Release or stop.');
      }
    });
  }

  Future<void> _finish() async {
    final capture = _capture;
    if (!_active || capture == null || _upload != null) return;
    final upload = CancelToken();
    _limit?.cancel();
    setState(() {
      _upload = upload;
      _held = false;
    });
    try {
      await capture;
      if (!_active || upload != _upload) return;
      final audio = await _voice.finish();
      if (!_active || upload != _upload) return;
      final text = await ref
          .read(instanceControllerProvider.notifier)
          .withVerifiedSession(
            widget.session,
            (api, token) => api.transcribe(token, audio, upload),
          );
      if (!_active || upload != _upload) return;
      setState(() {
        _capture = null;
        _upload = null;
        _notice = null;
      });
      widget.onTranscript(text);
    } on Exception catch (error) {
      if (!_active || upload != _upload) return;
      _cancel(switch (error) {
        PlatformException(code: 'recording_interrupted') =>
          'Recording interrupted. Press to talk again.',
        TranscriptionFailure.disabled =>
          'Voice is disabled on this instance. You can still type.',
        TranscriptionFailure.invalidAudio => 'No usable audio was recorded.',
        TranscriptionFailure.tooLarge => 'Recording is too long.',
        TranscriptionFailure.busy || TranscriptionFailure.rateLimited =>
          'Transcription is busy. Try again shortly or type.',
        _ => 'Could not transcribe the recording. You can still type.',
      });
      if (error == TranscriptionFailure.disabled) {
        ref.invalidate(speechProvider(widget.session));
      }
    }
  }

  @override
  Widget build(BuildContext context) {
    if (!_voice.supported) return const SizedBox.shrink();
    final recording = _capture != null && _upload == null;
    final availability = ref.watch(speechProvider(widget.session));
    final provider = availability.valueOrNull;
    if (provider == null) {
      return availability.hasError
          ? TextButton(
              onPressed: () => ref.invalidate(speechProvider(widget.session)),
              child: const Text('Check voice availability'),
            )
          : const SizedBox.shrink();
    }
    if (provider == SpeechProvider.disabled) {
      return const Text(
        'Voice is disabled on this instance. You can still type.',
      );
    }
    final path = switch (provider) {
      SpeechProvider.openai => 'OpenAI',
      SpeechProvider.groq => 'Groq',
      _ => 'the configured speech provider',
    };
    final enabled = widget.enabled && _upload == null && !_requestingPermission;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Text(
          'Voice sends your recording to $path for transcription. Android reads replies aloud.',
        ),
        Wrap(
          spacing: 8,
          children: [
            GestureDetector(
              excludeFromSemantics: true,
              onLongPressStart: enabled && !recording
                  ? (_) {
                      _held = true;
                      unawaited(_start());
                    }
                  : null,
              onLongPressEnd: enabled
                  ? (_) {
                      if (_held) unawaited(_finish());
                    }
                  : null,
              onLongPressCancel: () {
                if (_held) _cancel('Recording canceled.');
              },
              child: OutlinedButton.icon(
                onPressed: enabled ? (recording ? _finish : _start) : null,
                icon: Icon(recording ? Icons.stop : Icons.mic_none),
                label: Text(recording ? 'Stop recording' : 'Press to talk'),
              ),
            ),
            if (_capture != null)
              TextButton(
                onPressed: () => _cancel('Recording canceled.'),
                child: const Text('Cancel recording'),
              ),
          ],
        ),
        if (_upload != null)
          const LinearProgressIndicator(
            semanticsLabel: 'Transcribing recording',
          ),
        if (_notice case final notice?)
          Semantics(liveRegion: true, child: Text(notice)),
      ],
    );
  }
}
