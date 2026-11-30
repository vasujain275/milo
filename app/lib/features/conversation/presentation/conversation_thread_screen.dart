import 'dart:async';
import 'dart:convert';

import 'package:dio/dio.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../../commands/data/voice_input.dart';
import '../../discovery/presentation/discovery_card.dart';
import '../../instance/data/instance_api.dart';
import '../data/conversation_repository.dart';
import 'conversation_voice.dart';

class ConversationThreadScreen extends ConsumerStatefulWidget {
  const ConversationThreadScreen({
    super.key,
    required this.session,
    required this.thread,
  });

  final Object session;
  final String thread;

  @override
  ConsumerState<ConversationThreadScreen> createState() =>
      _ConversationThreadScreenState();
}

class _ConversationThreadScreenState
    extends ConsumerState<ConversationThreadScreen> {
  final _input = TextEditingController();
  final _scroll = ScrollController();
  late final _voice = ref.read(voiceInputProvider);
  late final AppLifecycleListener _lifecycle;
  CancelToken? _request;
  ConversationDraft? _draft;
  SavedTurn? _lastResult;
  String? _playing;
  String? _notice;
  bool _voiceOpen = false;
  bool _wasVoiced = false;
  bool _foreground = true;
  bool _canceling = false;
  bool _needsTurnCheck = false;
  bool _historyConsent = false;
  bool _libraryConsent = false;
  bool _spoilers = false;

  ({Object session, String thread}) get _key =>
      (session: widget.session, thread: widget.thread);
  bool get _busy => _request != null || _needsTurnCheck;
  bool get _active => mounted && ModalRoute.of(context)?.isCurrent == true;

  @override
  void initState() {
    super.initState();
    _lifecycle = AppLifecycleListener(
      onResume: () => _foreground = true,
      onInactive: () {
        _foreground = false;
        _stopPlayback();
      },
    );
  }

  @override
  void dispose() {
    _lifecycle.dispose();
    _request?.cancel();
    if (_playing != null) _voice.stopSpeaking().ignore();
    _input.dispose();
    _scroll.dispose();
    super.dispose();
  }

  void _scrollToLatest() {
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (!mounted || !_scroll.hasClients) return;
      if (MediaQuery.disableAnimationsOf(context)) {
        _scroll.jumpTo(_scroll.position.maxScrollExtent);
      } else {
        unawaited(
          _scroll.animateTo(
            _scroll.position.maxScrollExtent,
            duration: const Duration(milliseconds: 220),
            curve: Curves.easeOut,
          ),
        );
      }
    });
  }

  Future<void> _submit(String value, {bool voiced = false}) async {
    if (_busy || !_active) return;
    final text = value.trim();
    if (text.isEmpty) return;
    if (utf8.encode(text).length > 2000) {
      setState(() => _notice = 'Write a shorter message (up to 2,000 bytes).');
      return;
    }
    final draft = ConversationDraft(
      id: newConversationId(),
      text: text,
      contextConsent: _historyConsent,
      libraryConsent: _libraryConsent,
      spoilers: _spoilers,
    );
    _stopPlayback();
    FocusScope.of(context).unfocus();
    setState(() {
      _draft = draft;
      _wasVoiced = voiced;
      _lastResult = null;
      _notice = null;
      _voiceOpen = false;
      if (!voiced) _input.clear();
    });
    unawaited(_send(draft));
    _scrollToLatest();
  }

  Future<void> _send(ConversationDraft draft, {bool cancel = false}) async {
    if (_canceling || (_request != null && !cancel)) return;
    if (cancel) {
      _request?.cancel();
      _stopPlayback();
      _wasVoiced = false;
    }
    final token = CancelToken();
    setState(() {
      _request = token;
      _canceling = cancel;
      _notice = null;
    });
    final repository = ref.read(conversationRepositoryProvider);
    try {
      final result = cancel
          ? await repository.cancel(
              widget.session,
              widget.thread,
              draft.id,
              token,
            )
          : await repository.submit(
              widget.session,
              widget.thread,
              draft,
              token,
            );
      if (!mounted || _request != token) return;
      setState(() {
        _request = null;
        _canceling = false;
        _needsTurnCheck = result.state == 'pending';
        if (!_needsTurnCheck) {
          _lastResult = (text: draft.text, result: result);
        }
      });
      if (_needsTurnCheck) return;
      ref.invalidate(savedConversationProvider(_key));
      if (_wasVoiced &&
          result.state == 'completed' &&
          result.reply.isNotEmpty) {
        unawaited(_play(result));
      }
      _scrollToLatest();
    } on Exception catch (error) {
      if (!mounted || _request != token) return;
      setState(() {
        _request = null;
        _canceling = false;
        _needsTurnCheck =
            error != ConversationFailure.threadMissing &&
            error != ConversationFailure.turnLimit &&
            !(cancel && error == ConversationFailure.turnMissing);
        _notice = switch (error) {
          ConversationFailure.busy =>
            'A turn is already active. Check again in a moment.',
          ConversationFailure.rateLimited =>
            'Conversation limit reached. Check again shortly.',
          ConversationFailure.threadMissing =>
            'This conversation is no longer available.',
          ConversationFailure.turnLimit =>
            'This conversation is full. Start a new one to continue.',
          ConversationFailure.turnMissing when cancel =>
            'The turn was not saved.',
          _ => 'Turn status could not be confirmed. Check this turn before sending another.',
        };
      });
      if (error == ConversationFailure.threadMissing) {
        ref.invalidate(savedConversationProvider(_key));
      }
      _scrollToLatest();
    }
  }

  void _stopPlayback() {
    if (_playing == null) return;
    if (mounted) setState(() => _playing = null);
    _voice.stopSpeaking().ignore();
  }

  Future<void> _play(ConversationResult result) async {
    if (!_active || !_foreground || !_voice.supported || _voiceOpen) return;
    setState(() => _playing = result.id);
    try {
      await _voice.speak(result.reply);
    } on Exception {
      if (mounted && _playing == result.id) {
        setState(() {
          _playing = null;
          _notice = 'Playback unavailable. You can read the reply here.';
        });
      }
    }
  }

  Future<void> _options() async {
    _stopPlayback();
    await showDialog<void>(
      context: context,
      builder: (context) => StatefulBuilder(
        builder: (context, change) => AlertDialog(
          title: const Text('Conversation options'),
          scrollable: true,
          contentPadding: const EdgeInsets.fromLTRB(12, 12, 12, 4),
          content: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              SwitchListTile.adaptive(
                contentPadding: EdgeInsets.zero,
                title: const Text('Use earlier messages'),
                subtitle: const Text(
                  'Send up to four recent messages from this thread to the model.',
                ),
                value: _historyConsent,
                onChanged: (value) {
                  setState(() => _historyConsent = value);
                  change(() {});
                },
              ),
              SwitchListTile.adaptive(
                contentPadding: EdgeInsets.zero,
                title: const Text('Use my SIMKL library'),
                subtitle: const Text(
                  'Use your watching and completed titles to filter suggestions and send counts by media type.',
                ),
                value: _libraryConsent,
                onChanged: (value) {
                  setState(() => _libraryConsent = value);
                  change(() {});
                },
              ),
              SwitchListTile.adaptive(
                contentPadding: EdgeInsets.zero,
                title: const Text('Allow spoilers'),
                value: _spoilers,
                onChanged: (value) {
                  setState(() => _spoilers = value);
                  change(() {});
                },
              ),
            ],
          ),
          actions: [
            TextButton(
              onPressed: () => Navigator.pop(context),
              child: const Text('Done'),
            ),
          ],
        ),
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    final saved = savedConversationProvider(_key);
    final turns = ref.watch(saved);
    final model = conversationModelProvider(widget.session);
    final provider = ref.watch(model);
    final available =
        provider.valueOrNull != null &&
        provider.valueOrNull != ConversationProvider.disabled;
    final hasThread = turns.hasValue;
    final savedTurns = turns.valueOrNull ?? const <SavedTurn>[];
    return Scaffold(
      appBar: AppBar(
        title: const Text('Conversation'),
        actions: [
          IconButton(
            tooltip: 'Conversation options',
            icon: const Icon(Icons.tune),
            onPressed: available && !_busy && !_voiceOpen ? _options : null,
          ),
        ],
      ),
      body: SafeArea(
        child: Align(
          alignment: Alignment.topCenter,
          child: ConstrainedBox(
            constraints: const BoxConstraints(maxWidth: 840),
            child: Column(
              children: [
                Expanded(
                  child: ListView(
                    controller: _scroll,
                    padding: const EdgeInsets.fromLTRB(16, 12, 16, 20),
                    keyboardDismissBehavior:
                        ScrollViewKeyboardDismissBehavior.onDrag,
                    children: [
                      _disclosure(provider, () => ref.invalidate(model)),
                      if (turns.isLoading && !hasThread)
                        const LinearProgressIndicator(
                          semanticsLabel: 'Loading conversation',
                        ),
                      if (turns.hasError && !hasThread) ...[
                        const Text(
                          'Could not open this conversation. It may have been deleted.',
                        ),
                        Align(
                          alignment: Alignment.centerLeft,
                          child: TextButton(
                            onPressed: () => ref.invalidate(saved),
                            child: const Text('Try again'),
                          ),
                        ),
                      ],
                      for (final turn in savedTurns)
                        if (turn.result.id != (_busy ? _draft?.id : null))
                          _turn(turn),
                      if (_lastResult case final turn?
                          when !savedTurns.any(
                            (saved) => saved.result.id == turn.result.id,
                          ))
                        _turn(turn),
                      if (_draft case final draft? when _busy) ...[
                        _question(draft.text),
                        Row(
                          children: [
                            if (_request != null)
                              const Padding(
                                padding: EdgeInsets.only(right: 12),
                                child: SizedBox.square(
                                  dimension: 20,
                                  child: CircularProgressIndicator(
                                    strokeWidth: 2.5,
                                  ),
                                ),
                              ),
                            Flexible(
                              child: Semantics(
                                liveRegion: true,
                                child: Text(
                                  _request == null
                                      ? 'Waiting for the turn status'
                                      : 'Waiting for Milo…',
                                ),
                              ),
                            ),
                          ],
                        ),
                        Wrap(
                          spacing: 8,
                          children: [
                            if (_request == null)
                              TextButton(
                                onPressed: () => _send(draft),
                                child: const Text('Check turn'),
                              ),
                            TextButton(
                              onPressed: _canceling
                                  ? null
                                  : () => _send(draft, cancel: true),
                              child: const Text('Cancel turn'),
                            ),
                          ],
                        ),
                      ],
                      if (_notice case final notice?)
                        Semantics(liveRegion: true, child: Text(notice)),
                    ],
                  ),
                ),
                if (available && hasThread) _composer(),
              ],
            ),
          ),
        ),
      ),
    );
  }

  Widget _disclosure(
    AsyncValue<ConversationProvider> availability,
    VoidCallback retry,
  ) {
    final provider = availability.valueOrNull;
    if (provider == null) {
      return availability.hasError
          ? Wrap(
              crossAxisAlignment: WrapCrossAlignment.center,
              children: [
                const Text('Could not check model availability.'),
                TextButton(onPressed: retry, child: const Text('Try again')),
              ],
            )
          : const Text('Checking model availability…');
    }
    if (provider == ConversationProvider.disabled) {
      return const Text(
        'Conversation model is disabled on this instance. You can still read saved conversations.',
      );
    }
    final destination = provider == ConversationProvider.openai
        ? 'OpenAI'
        : 'the configured model provider';
    return Padding(
      padding: const EdgeInsets.only(bottom: 16),
      child: Text(
        'Your message and SIMKL candidate details go to $destination. '
        'Earlier messages and library signals are opt-in in Conversation options.',
        style: Theme.of(context).textTheme.bodySmall,
      ),
    );
  }

  Widget _composer() => Material(
    color: Theme.of(context).colorScheme.surfaceContainer,
    child: Padding(
      padding: const EdgeInsets.fromLTRB(12, 6, 12, 8),
      child: Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          if (_voiceOpen)
            ConstrainedBox(
              constraints: BoxConstraints(
                maxHeight:
                    (MediaQuery.sizeOf(context).height -
                        MediaQuery.viewInsetsOf(context).bottom) *
                    .28,
              ),
              child: SingleChildScrollView(
                child: ConversationVoice(
                  session: widget.session,
                  enabled: !_busy,
                  onRecording: _stopPlayback,
                  onTranscript: (text) => _submit(text, voiced: true),
                ),
              ),
            ),
          Row(
            children: [
              if (_voice.supported)
                IconButton(
                  isSelected: _voiceOpen,
                  tooltip: _voiceOpen ? 'Close voice input' : 'Voice input',
                  icon: Icon(
                    _voiceOpen ? Icons.keyboard_outlined : Icons.mic_none,
                  ),
                  onPressed: _busy
                      ? null
                      : () {
                          _stopPlayback();
                          FocusScope.of(context).unfocus();
                          setState(() => _voiceOpen = !_voiceOpen);
                        },
                ),
              Expanded(
                child: TextField(
                  controller: _input,
                  decoration: const InputDecoration(
                    hintText: 'Message Milo',
                    isDense: true,
                  ),
                  minLines: 1,
                  maxLines: 2,
                  enabled: !_voiceOpen,
                  textInputAction: TextInputAction.send,
                  onSubmitted: _busy ? null : _submit,
                ),
              ),
              IconButton(
                tooltip: 'Send message',
                icon: const Icon(Icons.send),
                onPressed: _busy || _voiceOpen
                    ? null
                    : () => _submit(_input.text),
              ),
            ],
          ),
        ],
      ),
    ),
  );

  Widget _question(String text) => Align(
    alignment: Alignment.centerRight,
    child: ConstrainedBox(
      constraints: const BoxConstraints(maxWidth: 560),
      child: Card(
        color: Theme.of(context).colorScheme.secondaryContainer,
        child: Padding(
          padding: const EdgeInsets.all(12),
          child: Text(
            text,
            style: TextStyle(
              color: Theme.of(context).colorScheme.onSecondaryContainer,
            ),
          ),
        ),
      ),
    ),
  );

  Widget _turn(SavedTurn turn) {
    final result = turn.result;
    final message = switch (result.state) {
      'completed' => result.reply,
      'pending' => 'This turn is still running.',
      'canceled' => 'Turn canceled.',
      'disabled' => 'Conversation model is disabled on this instance.',
      'unavailable' => 'Conversation is temporarily unavailable.',
      _ => 'Milo could not finish this turn.',
    };
    return Padding(
      padding: const EdgeInsets.only(bottom: 16),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          _question(turn.text),
          if (message.isNotEmpty)
            Align(
              alignment: Alignment.centerLeft,
              child: ConstrainedBox(
                constraints: const BoxConstraints(maxWidth: 600),
                child: Padding(
                  padding: const EdgeInsets.symmetric(vertical: 10),
                  child: Semantics(
                    liveRegion: _lastResult?.result.id == result.id,
                    child: SelectableText(message),
                  ),
                ),
              ),
            ),
          if (result.state == 'completed' &&
              result.reply.isNotEmpty &&
              _voice.supported)
            TextButton.icon(
              onPressed: _voiceOpen
                  ? null
                  : _playing == result.id
                  ? _stopPlayback
                  : () => _play(result),
              icon: Icon(
                _playing == result.id ? Icons.stop : Icons.volume_up_outlined,
              ),
              label: Text(
                _playing == result.id ? 'Stop playback' : 'Read reply aloud',
              ),
            ),
          if (result.state == 'pending')
            TextButton(
              onPressed: () => ref.invalidate(savedConversationProvider(_key)),
              child: const Text('Refresh conversation'),
            ),
          if (result.state != 'completed' &&
              result.state != 'pending' &&
              !_busy &&
              result.id == _draft?.id)
            TextButton(
              onPressed: () => _submit(turn.text, voiced: _wasVoiced),
              child: const Text('Retry message'),
            ),
          if (result.state == 'completed' && result.cards.isNotEmpty)
            LayoutBuilder(
              builder: (context, constraints) {
                final scale = MediaQuery.textScalerOf(context).scale(16);
                final columns = constraints.maxWidth >= 690 && scale < 22
                    ? 3
                    : constraints.maxWidth >= 520 && scale < 26
                    ? 2
                    : 1;
                final width =
                    (constraints.maxWidth - (columns - 1) * 12) / columns;
                return Wrap(
                  spacing: 12,
                  runSpacing: 12,
                  children: [
                    for (final entry in result.cards)
                      SizedBox(
                        width: width,
                        child: DiscoveryCard(
                          item: entry.item,
                          reason: entry.reason,
                          featured: columns > 1,
                          onOpen: _stopPlayback,
                        ),
                      ),
                  ],
                );
              },
            ),
        ],
      ),
    );
  }
}
