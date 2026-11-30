import 'dart:async';
import 'dart:convert';

import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../../instance/controller/instance_controller.dart';
import '../../instance/data/instance_api.dart';
import '../../next_up/data/episode_watched.dart';
import '../../next_up/data/next_up_repository.dart';
import '../../next_up/presentation/episode_watch_widgets.dart';
import '../data/command_repository.dart';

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

  @override
  void dispose() {
    _expiry?.cancel();
    _input.dispose();
    super.dispose();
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
    _resolvedEpisode = null;
    _message = null;
  }

  void _cancelPrompt() {
    final prompt = _prompt;
    if (prompt == null) return;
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
    if (text.isEmpty || _resolving || _confirming || !_activeRoute) return;
    if (utf8.encode(text).length > 512) {
      setState(
        () => _message = 'This command is too long. Shorten it and try again.',
      );
      return;
    }
    FocusScope.of(context).unfocus();
    _input.clear();
    if (RegExp(r'^yes[.!?]*$', caseSensitive: false).hasMatch(text)) {
      final prompt = _prompt;
      if (prompt == null) {
        setState(() => _message = 'There is no episode to confirm.');
      } else {
        unawaited(_confirm(prompt));
      }
      return;
    }
    unawaited(_resolve(text));
  }

  Future<void> _resolve(String text, {NextUpTarget? selection}) async {
    if (_resolving || !_activeRoute) return;
    final contextEpisode = _currentEpisode(watch: false);
    _cancelPrompt();
    setState(() {
      _clearInteraction();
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
    if (result.state == CommandState.nextUp) {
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
  }

  static const _staleMessage =
      'This confirmation is no longer available. Enter the command again.';

  void _expire() {
    setState(() {
      _prompt = null;
      _message = _staleMessage;
    });
  }

  Future<void> _confirm(CommandPrompt prompt) async {
    if (!_activeRoute || _prompt != prompt) return;
    if (!prompt.expiresAt.isAfter(DateTime.now())) {
      _expire();
      return;
    }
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
    return PopScope(
      onPopInvokedWithResult: (didPop, _) {
        if (didPop) _cancelPrompt();
      },
      child: SafeArea(
        child: Align(
          alignment: Alignment.topCenter,
          child: ConstrainedBox(
            constraints: const BoxConstraints(maxWidth: 720),
            child: ListView(
              padding: const EdgeInsets.all(16),
              children: [
                TextField(
                  controller: _input,
                  enabled: !busy,
                  textInputAction: TextInputAction.send,
                  onSubmitted: (_) => _submit(),
                  decoration: const InputDecoration(labelText: 'Command'),
                ),
                Align(
                  alignment: AlignmentDirectional.centerStart,
                  child: FilledButton(
                    onPressed: busy ? null : _submit,
                    child: const Text('Send command'),
                  ),
                ),
                if (_message == null &&
                    prompt == null &&
                    choiceText == null &&
                    resolved == null &&
                    !_resolving)
                  Text(
                    currentEpisode == null
                        ? 'Try “What is next?” or “Mark [series title] watched”.'
                        : 'Try “What is next?” or “Mark this episode watched”.',
                  ),
                if (_message case final message?)
                  Semantics(liveRegion: true, child: Text(message)),
                if (_resolving)
                  const LinearProgressIndicator(
                    semanticsLabel: 'Resolving command',
                  ),
                if (choiceText != null) ...[
                  const Text('Choose an episode'),
                  for (final choice in _choices)
                    _card(
                      choice,
                      OutlinedButton(
                        onPressed: () => _resolve(
                          choiceText,
                          selection: choice.episode.target,
                        ),
                        child: Text(
                          'Choose',
                          semanticsLabel:
                              'Choose ${choice.series.title}. '
                              '${episodeCoordinateLabel(choice.episode.target)}',
                        ),
                      ),
                    ),
                  Align(
                    alignment: AlignmentDirectional.centerStart,
                    child: TextButton(
                      onPressed: () => setState(_clearInteraction),
                      child: const Text('Cancel'),
                    ),
                  ),
                ],
                if (prompt != null)
                  _card(
                    prompt.episode,
                    WatchConfirmation(
                      onConfirm: () => _confirm(prompt),
                      onCancel: () {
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
