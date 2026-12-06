import 'dart:async';
import 'dart:convert';

import 'package:dio/dio.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../../../app/theme/colors.dart';
import '../../instance/controller/instance_controller.dart';
import '../../instance/data/instance_api.dart';
import '../../next_up/data/episode_watched.dart';
import '../../next_up/data/next_up_repository.dart';
import '../../next_up/presentation/episode_watch_widgets.dart';
import '../data/command_repository.dart';
import '../data/voice_input.dart';

class CommandsScreen extends ConsumerWidget {
  const CommandsScreen({super.key, this.source});

  final CommandContext? source;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final (session, phase) = ref.watch(
      instanceControllerProvider.select(
        (state) => (state.verifiedSession, state.phase),
      ),
    );
    final currentSource = source?.session == session ? source : null;
    return Scaffold(
      appBar: AppBar(title: const Text('Commands')),
      body: session == null || phase != InstancePhase.signedIn
          ? null
          : _CommandEntry(
              key: ValueKey((session, currentSource)),
              session: session,
              source: currentSource,
            ),
    );
  }
}

class _CommandEntry extends ConsumerStatefulWidget {
  const _CommandEntry({super.key, required this.session, required this.source});

  final Object session;
  final CommandContext? source;

  @override
  ConsumerState<_CommandEntry> createState() => _CommandEntryState();
}

class _CommandEntryState extends ConsumerState<_CommandEntry> {
  final _input = TextEditingController();
  Timer? _expiry;
  bool _resolving = false;
  bool _confirming = false;
  String? _message;
  String? _choiceText;
  CommandPrompt? _prompt;
  List<DisplayedEpisode> _choices = [];
  DisplayedEpisode? _resolvedEpisode;
  late final VoiceInput _voice;
  late final AppLifecycleListener _lifecycle;
  Future<void>? _capture;
  Timer? _recordingLimit;
  int _recordingGeneration = 0;
  CancelToken? _transcription;
  bool _askingPermission = false;
  bool _held = false;
  bool _foreground = true;
  bool _choiceVoiced = false;
  String? _heard;
  String? _voiceMessage;

  bool get _voiceBusy =>
      _capture != null || _transcription != null || _askingPermission;

  @override
  void initState() {
    super.initState();
    _voice = ref.read(voiceInputProvider);
    _lifecycle = AppLifecycleListener(
      onResume: () => _foreground = true,
      onInactive: () {
        _foreground = false;
        if (_askingPermission) return;
        _interruptVoice('Recording or transcription interrupted.');
      },
    );
  }

  @override
  void dispose() {
    _lifecycle.dispose();
    _discardVoice();
    _expiry?.cancel();
    _input.dispose();
    super.dispose();
  }

  void _discardVoice() {
    _recordingGeneration++;
    _recordingLimit?.cancel();
    if (_capture != null || _transcription != null) {
      unawaited(_ignoreVoiceError(_voice.discard));
    }
    _capture = null;
    _transcription?.cancel();
    _transcription = null;
    _held = false;
    if (_voice.supported) unawaited(_ignoreVoiceError(_voice.stopSpeaking));
  }

  Future<void> _ignoreVoiceError(Future<void> Function() task) async {
    try {
      await task();
    } on Exception {
      // The platform may already have stopped recording or speech.
    }
  }

  void _interruptVoice(String message) {
    final wasBusy = _capture != null || _transcription != null;
    _discardVoice();
    if (wasBusy && mounted) setState(() => _voiceMessage = message);
  }

  Future<void> _startVoice() async {
    if (!_activeRoute ||
        !_foreground ||
        _voiceBusy ||
        _resolving ||
        _confirming) {
      return;
    }
    FocusScope.of(context).unfocus();
    final capture = _beginCapture(++_recordingGeneration);
    setState(() {
      _capture = capture;
      _heard = null;
      _voiceMessage = null;
    });
    try {
      await capture;
    } on Exception {
      if (!_activeRoute || _capture != capture) return;
      _interruptVoice('Could not start the microphone. Try again.');
    }
  }

  Future<void> _beginCapture(int generation) async {
    await _voice.stopSpeaking();
    if (!_activeRoute || generation != _recordingGeneration) return;
    final capture = _capture;
    final allowed = await _voice.hasPermission();
    if (!_activeRoute || _capture != capture) return;
    if (allowed) {
      await _voice.start();
      if (!_activeRoute || _capture != capture || _transcription != null) {
        return;
      }
      _recordingLimit = Timer(const Duration(seconds: 15), () {
        if (_activeRoute && _capture == capture) {
          setState(
            () => _voiceMessage =
                'Recording limit reached. Release or stop to send.',
          );
        }
      });
      return;
    }
    setState(() {
      _capture = null;
      _transcription?.cancel();
      _transcription = null;
      _held = false;
      _askingPermission = true;
    });
    var granted = false;
    try {
      granted = await _voice.requestPermission();
    } finally {
      if (mounted) {
        setState(() {
          _askingPermission = false;
          _voiceMessage = granted
              ? 'Microphone ready. Press to talk.'
              : 'Microphone access is off. You can still type a command.';
        });
      }
    }
  }

  Future<void> _finishVoice() async {
    final capture = _capture;
    if (capture == null || _transcription != null || !_activeRoute) return;
    final cancel = CancelToken();
    _recordingLimit?.cancel();
    setState(() {
      _transcription = cancel;
      _held = false;
    });
    try {
      await capture;
      if (!_activeRoute || _transcription != cancel) return;
      final wav = await _voice.finish();
      if (!_activeRoute || _transcription != cancel) return;
      final text = await ref
          .read(instanceControllerProvider.notifier)
          .withVerifiedSession(
            widget.session,
            (api, token) => api.transcribe(token, wav, cancel),
          );
      if (!_activeRoute || _transcription != cancel) return;
      setState(() {
        _capture = null;
        _transcription = null;
        _heard = text;
      });
      _processText(text, voiced: true);
    } on Exception catch (error) {
      if (!_activeRoute || _transcription != cancel) return;
      _interruptVoice(switch (error) {
        PlatformException(code: 'recording_interrupted') =>
          'Recording interrupted. Press to talk to try again.',
        TranscriptionFailure.disabled =>
          'Voice commands are disabled on this instance.',
        TranscriptionFailure.invalidAudio =>
          'No usable audio was recorded. Try again.',
        TranscriptionFailure.tooLarge =>
          'Recording is too long. Try a shorter command.',
        TranscriptionFailure.busy || TranscriptionFailure.rateLimited =>
          'Voice transcription is busy. Try again shortly.',
        _ => 'Could not transcribe the recording. Try again or type a command.',
      });
      if (error == TranscriptionFailure.disabled) {
        ref.invalidate(speechProvider(widget.session));
      }
    }
  }

  Future<void> _readPrompt(CommandPrompt prompt) async {
    if (!_foreground) return;
    final displayed = prompt.episode;
    try {
      await _voice.speak(
        [
          'Mark watched: ${displayed.series.title}',
          ?displayed.episode.title,
          episodeCoordinateLabel(displayed.episode.target),
          'Select Confirm watched to approve this action.',
        ].join('. '),
      );
    } on Exception {
      if (_activeRoute && _prompt == prompt) {
        setState(
          () => _voiceMessage =
              'Spoken playback is unavailable. Read the episode below.',
        );
      }
    }
  }

  DisplayedEpisode? _currentEpisode({required bool watch}) {
    final source = widget.source;
    if (source == null) return null;
    final episode = source.episode;
    if (episode == null) return null;
    final provider = nextUpProvider((
      session: widget.session,
      selection: source.selection,
    ));
    final result = watch ? ref.watch(provider) : ref.read(provider);
    final snapshot = result.valueOrNull;
    if (result.isLoading ||
        result.hasError ||
        snapshot?.episode?.target != episode.episode.target) {
      return null;
    }
    return episode;
  }

  void _clearInteraction() {
    _expiry?.cancel();
    _prompt = null;
    _choices = [];
    _choiceText = null;
    _choiceVoiced = false;
    _resolvedEpisode = null;
    _message = null;
  }

  void _cancelPrompt() {
    final prompt = _prompt;
    if (prompt == null) return;
    if (_voice.supported) unawaited(_ignoreVoiceError(_voice.stopSpeaking));
    final controller = ref.read(instanceControllerProvider.notifier);
    final session = widget.session;
    unawaited(_cancelConfirmation(controller, session, prompt.id));
  }

  Future<void> _cancelConfirmation(
    InstanceController controller,
    Object session,
    String id,
  ) async {
    try {
      await controller.withVerifiedSession(
        session,
        (api, token) => api.cancelCommand(token, id),
      );
    } on InstanceFailure {
      // The prompt has been discarded locally and the server will expire it.
    }
  }

  bool get _activeRoute => mounted && ModalRoute.of(context)?.isCurrent == true;

  void _submit() {
    final text = _input.text.trim();
    if (_voiceBusy ||
        text.isEmpty ||
        _resolving ||
        _confirming ||
        !_activeRoute) {
      return;
    }
    if (utf8.encode(text).length > 512) {
      setState(
        () => _message = 'This command is too long. Shorten it and try again.',
      );
      return;
    }
    FocusScope.of(context).unfocus();
    _input.clear();
    setState(() => _heard = null);
    _processText(text);
  }

  void _processText(String text, {bool voiced = false}) {
    if (RegExp(r'^yes[.!?]*$', caseSensitive: false).hasMatch(text)) {
      final prompt = _prompt;
      if (voiced) {
        // Route recognized speech normally, but retain the prompt and require
        // the explicit control to authorize a watched operation.
        unawaited(_resolve(text, voiced: true, preservePrompt: true));
      } else if (prompt == null) {
        setState(() => _message = 'There is no episode to confirm.');
      } else {
        unawaited(_confirm(prompt));
      }
      return;
    }
    unawaited(_resolve(text, voiced: voiced));
  }

  Future<void> _resolve(
    String text, {
    NextUpTarget? selection,
    bool voiced = false,
    bool preservePrompt = false,
  }) async {
    if (_resolving || !_activeRoute) return;
    final contextEpisode = _currentEpisode(watch: false);
    final pendingPrompt = _prompt;
    if (!preservePrompt) _cancelPrompt();
    setState(() {
      if (!preservePrompt) _clearInteraction();
      _resolving = true;
    });
    CommandResolution result;
    try {
      result = await resolveCommand(
        ref.read(instanceControllerProvider.notifier),
        widget.session,
        text,
        contextTarget: contextEpisode?.episode.target,
        scope: widget.source?.selection,
        selection: selection,
      );
    } on InstanceFailure {
      if (!mounted) return;
      setState(() {
        _resolving = false;
        _message = 'Could not resolve the command. Try again.';
      });
      return;
    }
    if (!mounted || !_activeRoute) return;
    if (preservePrompt) {
      setState(() {
        _resolving = false;
        _message = pendingPrompt == null
            ? 'There is no episode to confirm.'
            : 'Select Confirm watched to approve this action.';
      });
      return;
    }
    if (result.state == CommandState.nextUp) {
      if (voiced) {
        ScaffoldMessenger.of(context)
            .showSnackBar(SnackBar(content: Text('Heard: $text')));
      }
      context.goNamed(
        'next-up',
        queryParameters: nextUpSelectionParameters(widget.source?.selection),
      );
      return;
    }
    final prompt = result.prompt;
    setState(() {
      _resolving = false;
      switch (result.state) {
        case CommandState.choose:
          _choiceText = text;
          _choiceVoiced = voiced;
          _choices = result.choices;
        case CommandState.confirm:
          if (prompt != null && prompt.expiresAt.isAfter(DateTime.now())) {
            final displayed = _currentEpisode(watch: false);
            _prompt =
                displayed != null &&
                    displayed.episode.target == prompt.episode.episode.target
                ? (
                    episode: displayed,
                    id: prompt.id,
                    expiresAt: prompt.expiresAt,
                  )
                : prompt;
            _expiry = Timer(
              prompt.expiresAt.difference(DateTime.now()),
              _expire,
            );
          } else {
            _message = _staleMessage;
          }
        case CommandState.unsupported:
          _message =
              'Milo could not match that command to an episode or Next Up.';
        case CommandState.canceled:
          _message = 'Command canceled.';
        case CommandState.stale:
          _message = 'Refresh Library before trying this command again.';
        case CommandState.nextUp:
          break;
      }
    });
    if (_prompt case final exact? when voiced) unawaited(_readPrompt(exact));
  }

  static const _staleMessage =
      'This confirmation is no longer available. Enter the command again.';

  void _expire() {
    if (_voice.supported) unawaited(_ignoreVoiceError(_voice.stopSpeaking));
    setState(() {
      _prompt = null;
      _message = _staleMessage;
    });
  }

  Future<void> _confirm(CommandPrompt prompt) async {
    if (!_activeRoute || _voiceBusy || _prompt != prompt) return;
    if (!prompt.expiresAt.isAfter(DateTime.now())) {
      _expire();
      return;
    }
    if (_voice.supported) unawaited(_ignoreVoiceError(_voice.stopSpeaking));
    setState(() {
      _clearInteraction();
      _confirming = true;
      _resolvedEpisode = prompt.episode;
    });
    final current = await ref
        .read(episodeWatchedProvider.notifier)
        .perform(
          widget.session,
          prompt.episode.episode.target,
          WatchAction.submit,
          confirmationId: prompt.id,
        );
    if (!_activeRoute) return;
    setState(() {
      _confirming = false;
      if (!current) {
        _resolvedEpisode = null;
        _message = _staleMessage;
      }
    });
  }

  @override
  Widget build(BuildContext context) {
    final currentEpisode = _currentEpisode(watch: true);
    final prompt = _prompt;
    final resolved = _resolvedEpisode;
    final target = resolved?.episode.target;
    final watched = ref.watch(episodeWatchedProvider)[target];
    final choiceText = _choiceText;
    final busy =
        _resolving || _confirming || (resolved != null && watched == null);
    final controlsEnabled = !busy && !_voiceBusy;
    return PopScope(
      onPopInvokedWithResult: (didPop, _) {
        if (didPop) {
          _discardVoice();
          _cancelPrompt();
        }
      },
      child: SafeArea(
        child: Align(
          alignment: Alignment.topCenter,
          child: ConstrainedBox(
            constraints: const BoxConstraints(maxWidth: 720),
            child: ListView(
              padding: const EdgeInsets.fromLTRB(20, 18, 20, 24),
              keyboardDismissBehavior: ScrollViewKeyboardDismissBehavior.onDrag,
              children: [
                TextField(
                  controller: _input,
                  enabled: controlsEnabled,
                  textInputAction: TextInputAction.send,
                  onSubmitted: (_) => _submit(),
                  decoration: InputDecoration(
                    labelText: 'Command',
                    hintText: currentEpisode == null
                        ? 'What’s next?'
                        : 'Mark this episode watched',
                    suffixIcon: IconButton(
                      tooltip: 'Send command',
                      onPressed: controlsEnabled ? _submit : null,
                      icon: const Icon(Icons.arrow_upward_rounded),
                    ),
                    filled: true,
                    fillColor: MiloColors.surfaceContainerLow,
                    border: OutlineInputBorder(
                      borderRadius: BorderRadius.circular(18),
                      borderSide: BorderSide.none,
                    ),
                    enabledBorder: OutlineInputBorder(
                      borderRadius: BorderRadius.circular(18),
                      borderSide: const BorderSide(
                        color: MiloColors.outlineVariant,
                      ),
                    ),
                    focusedBorder: OutlineInputBorder(
                      borderRadius: BorderRadius.circular(18),
                      borderSide: const BorderSide(color: MiloColors.primary),
                    ),
                  ),
                ),
                const SizedBox(height: 16),
                if (_message case final message?)
                  Semantics(
                    liveRegion: true,
                    child: Text(message, textAlign: TextAlign.center),
                  ),
                if (_voice.supported) _voiceControls(context, busy),
                if (_heard case final heard?)
                  Semantics(
                    liveRegion: true,
                    child: Text('Heard: $heard', textAlign: TextAlign.center),
                  ),
                if (_voiceMessage case final message?)
                  Semantics(
                    liveRegion: true,
                    child: Text(message, textAlign: TextAlign.center),
                  ),
                const SizedBox(height: 12),
                if (_resolving)
                  const LinearProgressIndicator(
                    semanticsLabel: 'Resolving command',
                  ),
                if (choiceText != null) ...[
                  Text(
                    'Choose an episode',
                    textAlign: TextAlign.center,
                    style: Theme.of(context).textTheme.titleMedium,
                  ),
                  for (final choice in _choices) ...[
                    const SizedBox(height: 14),
                    _card(
                      choice,
                      OutlinedButton(
                        onPressed: _voiceBusy
                            ? null
                            : () => _resolve(
                                choiceText,
                                selection: choice.episode.target,
                                voiced: _choiceVoiced,
                              ),
                        child: Text(
                          'Choose',
                          semanticsLabel:
                              'Choose ${choice.series.title}. '
                              '${episodeCoordinateLabel(choice.episode.target)}',
                        ),
                      ),
                    ),
                  ],
                  Align(
                    alignment: Alignment.center,
                    child: TextButton(
                      onPressed: _voiceBusy
                          ? null
                          : () => setState(_clearInteraction),
                      child: const Text('Cancel'),
                    ),
                  ),
                ],
                if (prompt != null)
                  _card(
                    prompt.episode,
                    WatchConfirmation(
                      onConfirm: _voiceBusy ? null : () => _confirm(prompt),
                      onCancel: () {
                        _discardVoice();
                        _cancelPrompt();
                        setState(_clearInteraction);
                      },
                    ),
                  ),
                if (resolved != null)
                  _card(
                    resolved,
                    _confirming || watched == null
                        ? const LinearProgressIndicator(
                            semanticsLabel: 'Checking watched status',
                          )
                        : WatchResult(
                            outcome: watched,
                            onDone: () => setState(_clearInteraction),
                            onVerify: () =>
                                _watch(resolved, WatchAction.verify),
                            onRetry: () => _watch(resolved, WatchAction.retry),
                            onConfirm: null,
                          ),
                  ),
              ],
            ),
          ),
        ),
      ),
    );
  }

  Widget _voiceControls(BuildContext context, bool busy) {
    final provider = ref.watch(speechProvider(widget.session));
    final recipient = switch (provider.valueOrNull) {
      SpeechProvider.openai => 'OpenAI',
      SpeechProvider.groq => 'Groq',
      SpeechProvider.custom =>
        'the transcription service configured by your admin',
      _ => null,
    };
    if (recipient == null) {
      if (provider.hasError) {
        return Center(
          child: TextButton(
            onPressed: () => ref.invalidate(speechProvider(widget.session)),
            child: const Text('Could not check voice settings. Try again'),
          ),
        );
      }
      return provider.isLoading
          ? const SizedBox.shrink()
          : const Text(
              'Voice commands are disabled on this instance.',
              textAlign: TextAlign.center,
            );
    }
    final recording = _capture != null && _transcription == null;
    final enabled =
        !busy &&
        _transcription == null &&
        !_askingPermission &&
        !provider.isLoading;
    final motion = MediaQuery.disableAnimationsOf(context)
        ? Duration.zero
        : const Duration(milliseconds: 180);
    final disclosure =
        'Audio goes through your Milo instance to $recipient for transcription.';
    return Column(
      children: [
        const SizedBox(height: 16),
        Listener(
          onPointerCancel: (_) {
            if (_held) _interruptVoice('Recording canceled.');
          },
          child: GestureDetector(
            onLongPressStart: enabled && !recording
                ? (_) {
                    _held = true;
                    unawaited(_startVoice());
                  }
                : null,
            onLongPressEnd: (_) {
              if (_held) unawaited(_finishVoice());
            },
            child: FilledButton.icon(
              style: FilledButton.styleFrom(
                backgroundColor: recording
                    ? MiloColors.error
                    : MiloColors.onSurface,
                foregroundColor: MiloColors.onPrimary,
                minimumSize: const Size(160, 52),
              ),
              onPressed: enabled
                  ? (recording ? _finishVoice : _startVoice)
                  : null,
              icon: AnimatedSwitcher(
                duration: motion,
                child: Icon(
                  key: ValueKey(recording),
                  recording ? Icons.stop_rounded : Icons.mic_none_rounded,
                ),
              ),
              label: Text(recording ? 'Stop recording' : 'Press to talk'),
            ),
          ),
        ),
        const SizedBox(height: 8),
        Tooltip(
          message: disclosure,
          child: ExcludeSemantics(
            child: Text(
              'Audio via Milo → $recipient',
              style: Theme.of(context).textTheme.bodySmall
                  ?.copyWith(color: MiloColors.onSurfaceVariant),
              textAlign: TextAlign.center,
            ),
          ),
        ),
        if (_transcription != null) ...[
          const SizedBox(height: 12),
          const LinearProgressIndicator(
            semanticsLabel: 'Transcribing recording',
          ),
        ],
        if (recording || _transcription != null)
          TextButton(
            onPressed: () => _interruptVoice('Recording canceled.'),
            child: const Text('Cancel recording'),
          ),
      ],
    );
  }

  void _watch(DisplayedEpisode displayed, WatchAction action) => unawaited(
    ref
        .read(episodeWatchedProvider.notifier)
        .perform(widget.session, displayed.episode.target, action),
  );

  EpisodeCard _card(DisplayedEpisode displayed, Widget actions) => EpisodeCard(
    series: displayed.series,
    episode: displayed.episode,
    actions: actions,
  );
}
