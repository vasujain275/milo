import 'dart:async';
import 'dart:convert';

import 'package:dio/dio.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:material_ui/material_ui.dart';

import '../../catalog/data/watchlist_operations.dart';
import '../../commands/data/voice_input.dart';
import '../../discovery/data/discovery_repository.dart';
import '../../discovery/presentation/discovery_card.dart';
import '../../discovery/presentation/recommendation_feedback_controls.dart';
import '../../instance/controller/instance_controller.dart';
import '../../instance/data/instance_api.dart';
import '../../library/controller/library_controller.dart';
import '../../next_up/data/next_up_repository.dart';
import '../../taste_memory/data/taste_memory_repository.dart';
import '../data/conversation_proposal.dart';
import '../data/conversation_repository.dart';
import '../data/taste_proposal.dart';
import 'conversation_action_card.dart';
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
  final _discussionTitle = TextEditingController();
  final _discussionYear = TextEditingController();
  final _discussionSeason = TextEditingController();
  final _discussionEpisode = TextEditingController();
  final _scroll = ScrollController();
  late final _voice = ref.read(voiceInputProvider);
  late final AppLifecycleListener _lifecycle;
  CancelToken? _request;
  CancelToken? _actionRequest;
  String? _actionInFlight;
  final _proposals = <String, ConversationProposal>{};
  final _proposalChecks = <String>{};
  final _tasteOutcomes = <String, String>{};
  final _tasteErrors = <String, TasteProposalFailure>{};
  final _tasteRequestedConfirm = <String, bool>{};
  String? _tasteInFlight;
  Timer? _proposalClock;
  ConversationDraft? _draft;
  SavedTurn? _lastResult;
  String? _playing;
  String? _notice;
  bool _voiceOpen = false;
  bool _voiceDraft = false;
  bool _wasVoiced = false;
  bool _foreground = true;
  bool _canceling = false;
  bool _needsTurnCheck = false;
  bool _historyConsent = false;
  bool _libraryConsent = false;
  bool _spoilers = false;
  String _discussionType = 'movie';
  bool _nextPickEnabled = false;
  String? _nextPickGenre;
  String? _nextPickMediaType;
  bool _nextPickUseTaste = false;
  TonightMode _nextPickMode = TonightMode.deterministic;
  bool _nextPickUseLibraryEvidence = false;

  static const _nextPickGenres = [
    'Action',
    'Adventure',
    'Animation',
    'Comedy',
    'Documentary',
    'Drama',
    'Fantasy',
    'Mystery',
    'Romance',
    'Science Fiction',
    'Thriller',
  ];

  ({Object session, String thread}) get _key =>
      (session: widget.session, thread: widget.thread);
  bool get _busy => _request != null || _needsTurnCheck;
  bool get _active => mounted && ModalRoute.of(context)?.isCurrent == true;

  Future<void> _respondToTasteProposal(
    TasteProposal proposal, {
    required bool confirm,
  }) async {
    if (!_active || !_foreground || _busy || _actionRequest != null) return;
    if (!proposal.expiresAt.isAfter(DateTime.now())) {
      setState(() => _tasteErrors[proposal.id] = TasteProposalFailure.stale);
      return;
    }
    final token = CancelToken();
    setState(() {
      _actionRequest = token;
      _tasteInFlight = proposal.id;
      _tasteErrors.remove(proposal.id);
      _tasteRequestedConfirm[proposal.id] = confirm;
    });
    try {
      await ref
          .read(conversationRepositoryProvider)
          .tasteProposal(
            widget.session,
            widget.thread,
            proposal,
            confirm,
            token,
          );
      if (!mounted || _actionRequest != token) return;
      setState(() {
        _tasteOutcomes[proposal.id] = confirm ? 'saved' : 'cancelled';
        _tasteErrors.remove(proposal.id);
        _tasteRequestedConfirm.remove(proposal.id);
      });
      if (confirm) ref.invalidate(tasteMemoryProvider(widget.session));
    } on TasteProposalFailure catch (error) {
      if (!mounted || _actionRequest != token) return;
      setState(() => _tasteErrors[proposal.id] = error);
    } on Exception {
      if (!mounted || _actionRequest != token) return;
      setState(
        () => _tasteErrors[proposal.id] = TasteProposalFailure.unexpected,
      );
    } finally {
      if (mounted && _actionRequest == token) {
        setState(() {
          _actionRequest = null;
          _tasteInFlight = null;
        });
      }
    }
  }

  Widget _tasteProposalCard(TasteProposal proposal) {
    final outcome = _tasteOutcomes[proposal.id];
    final failure = _tasteErrors[proposal.id];
    final working = _tasteInFlight == proposal.id;
    final enabled = _actionRequest == null && !_busy;
    final requestedConfirm = _tasteRequestedConfirm[proposal.id];
    final correction = proposal.kind == 'correction';
    final status = switch ((outcome, failure)) {
      ('saved', _) => 'Saved to Taste memory.',
      ('cancelled', _) => 'Dismissed.',
      (_, TasteProposalFailure.disabled) =>
        'Taste memory is off. Turn it on in Profile to manage this suggestion.',
      (_, TasteProposalFailure.stale) => 'This suggestion has expired or the saved preference changed. Ask Milo again.',
      (_, TasteProposalFailure.unavailable) =>
        'This suggestion is no longer available. Ask Milo again.',
      (_, TasteProposalFailure.unexpected) when requestedConfirm == false =>
        'Could not dismiss this suggestion. You can retry dismissing it.',
      (_, TasteProposalFailure.unexpected) =>
        'Could not save this preference. You can retry saving it.',
      _ when working =>
        requestedConfirm == false
            ? 'Dismissing this suggestion…'
            : 'Saving your choice…',
      _ when !proposal.expiresAt.isAfter(DateTime.now()) =>
        'This suggestion has expired. Ask Milo again.',
      _ =>
        proposal.kind == 'inferred'
            ? 'This may be a preference. Save it only if it is right.'
            : 'Milo heard a clear preference. Review it before saving.',
    };
    final detail =
        '${proposal.scope} · ${proposal.key} · '
        '${proposal.polarity == 'avoid' ? 'avoid' : 'like'}';
    final canRespond =
        outcome == null &&
        failure == null &&
        proposal.expiresAt.isAfter(DateTime.now());
    final canRetry =
        outcome == null &&
        failure != null &&
        failure != TasteProposalFailure.disabled &&
        failure != TasteProposalFailure.stale &&
        failure != TasteProposalFailure.unavailable &&
        proposal.expiresAt.isAfter(DateTime.now());
    return Semantics(
      container: true,
      explicitChildNodes: true,
      label:
          '${correction ? 'Update your saved preference' : 'Save this preference'}, $detail, ${proposal.value}',
      child: ConstrainedBox(
        constraints: const BoxConstraints(maxWidth: 600),
        child: Card(
          child: Padding(
            padding: const EdgeInsets.all(16),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  correction
                      ? 'Update your saved preference?'
                      : 'Save this preference?',
                  style: Theme.of(context).textTheme.titleMedium,
                ),
                const SizedBox(height: 8),
                if (correction && proposal.previousValue != null) ...[
                  Text('Before: ${proposal.previousValue}'),
                  const SizedBox(height: 4),
                  Text('After: ${proposal.value}'),
                ] else
                  Text(proposal.value),
                const SizedBox(height: 4),
                Text(detail),
                const SizedBox(height: 8),
                Semantics(liveRegion: true, child: Text(status)),
                if (canRespond || canRetry) ...[
                  const SizedBox(height: 12),
                  Wrap(
                    spacing: 8,
                    runSpacing: 8,
                    children: [
                      if (canRetry && requestedConfirm != null)
                        TextButton(
                          onPressed: enabled && !working
                              ? () => _respondToTasteProposal(
                                  proposal,
                                  confirm: requestedConfirm,
                                )
                              : null,
                          child: Text(
                            requestedConfirm ? 'Retry save' : 'Retry dismiss',
                          ),
                        )
                      else if (canRespond) ...[
                        FilledButton(
                          onPressed: enabled && !working
                              ? () => _respondToTasteProposal(
                                  proposal,
                                  confirm: true,
                                )
                              : null,
                          child: working
                              ? const Text('Saving…')
                              : const Text('Save preference'),
                        ),
                        OutlinedButton(
                          onPressed: enabled && !working
                              ? () => _respondToTasteProposal(
                                  proposal,
                                  confirm: false,
                                )
                              : null,
                          child: const Text('Not now'),
                        ),
                      ],
                    ],
                  ),
                ],
              ],
            ),
          ),
        ),
      ),
    );
  }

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
    _actionRequest?.cancel();
    _proposalClock?.cancel();
    if (_playing != null) _voice.stopSpeaking().ignore();
    _input.dispose();
    _discussionTitle.dispose();
    _discussionYear.dispose();
    _discussionSeason.dispose();
    _discussionEpisode.dispose();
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
    if (_busy || !_active || _actionRequest != null) return;
    final text = value.trim();
    if (text.isEmpty) return;
    if (utf8.encode(text).length > 2000) {
      setState(() => _notice = 'Write a shorter message (up to 2,000 bytes).');
      return;
    }
    final title = _discussionTitle.text.trim();
    final hasTargetDetail =
        _discussionYear.text.trim().isNotEmpty ||
        _discussionSeason.text.trim().isNotEmpty ||
        _discussionEpisode.text.trim().isNotEmpty;
    if (title.isEmpty && hasTargetDetail) {
      setState(
        () => _notice = 'Add an exact title to use release or episode details.',
      );
      return;
    }
    if (title.isNotEmpty &&
        (utf8.encode(title).length < 2 || utf8.encode(title).length > 120)) {
      setState(() => _notice = 'Use an exact title between 2 and 120 bytes.');
      return;
    }
    ConversationDiscussion? discussion;
    if (title.isNotEmpty) {
      final yearText = _discussionYear.text.trim();
      final year = yearText.isEmpty ? null : int.tryParse(yearText);
      final seasonText = _discussionSeason.text.trim();
      final episodeText = _discussionEpisode.text.trim();
      final season = seasonText.isEmpty ? null : int.tryParse(seasonText);
      final episode = episodeText.isEmpty ? null : int.tryParse(episodeText);
      final validYear =
          yearText.isEmpty || (year != null && year >= 1800 && year <= 9999);
      final hasEpisode = seasonText.isNotEmpty || episodeText.isNotEmpty;
      final validEpisode =
          !hasEpisode ||
          (episode != null &&
              episode >= 1 &&
              episode <= 10000 &&
              (_discussionType == 'anime' ||
                  (season != null && season >= 1 && season <= 1000)));
      if (!validYear || !validEpisode) {
        setState(
          () => _notice =
              'Use year 1800–9999 and complete episode values in range.',
        );
        return;
      }
      discussion = ConversationDiscussion(
        type: _discussionType,
        title: title,
        year: year,
        episode: hasEpisode
            ? ConversationEpisodeDiscussion(
                numbering: _discussionType == 'anime' ? 'absolute' : 'season',
                season: _discussionType == 'show' ? season : null,
                number: episode!,
              )
            : null,
      );
    }
    final draft = ConversationDraft(
      id: newConversationId(),
      text: text,
      contextConsent: _historyConsent,
      libraryConsent: _libraryConsent,
      spoilers: _spoilers,
      discussion: discussion,
      nextPick: _nextPickEnabled
          ? ConversationNextPick(
              mode: _nextPickMode,
              useLibraryEvidence:
                  _nextPickMode == TonightMode.ai &&
                  _nextPickUseLibraryEvidence,
              genre: _nextPickGenre,
              mediaType: _nextPickMediaType,
              useTasteProfile: _nextPickUseTaste,
            )
          : null,
    );
    _stopPlayback();
    FocusScope.of(context).unfocus();
    setState(() {
      _draft = draft;
      _wasVoiced = voiced;
      _lastResult = null;
      _notice = null;
      _voiceOpen = false;
      _voiceDraft = false;
      _discussionTitle.clear();
      _discussionYear.clear();
      _discussionSeason.clear();
      _discussionEpisode.clear();
      _spoilers = false;
      _nextPickEnabled = false;
      _nextPickGenre = null;
      _nextPickMediaType = null;
      _nextPickUseTaste = false;
      _nextPickMode = TonightMode.deterministic;
      _nextPickUseLibraryEvidence = false;
      _input.clear();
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
      if (_wasVoiced && result.state == 'completed') {
        if (result.proposal case final proposal? when _live(proposal)) {
          unawaited(_readAction(proposal));
        } else if (result.reply.isNotEmpty) {
          unawaited(_play(result));
        }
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

  bool _live(ConversationProposal proposal) =>
      proposal.state == 'pending' &&
      proposal.expiresAt.isAfter(DateTime.now()) &&
      !_proposalChecks.contains(proposal.id);

  Future<void> _readAction(ConversationProposal proposal) async {
    if (!_active ||
        !_foreground ||
        !_voice.supported ||
        !_live(proposal) ||
        _busy ||
        _actionRequest != null) {
      return;
    }
    _stopPlayback();
    setState(() => _playing = proposal.id);
    try {
      await _voice
          .readAction(proposalReadback(proposal, spokenConfirmation: false))
          .timeout(const Duration(seconds: 45));
      if (!_active || !_foreground || _playing != proposal.id) {
        return;
      }
      setState(() => _playing = null);
    } on Exception {
      if (mounted && _playing == proposal.id) {
        _stopPlayback();
        setState(() {
          _notice =
              'Playback unavailable. You can read and confirm the action here.';
        });
      }
    }
  }

  void _voiceTranscript(String text) {
    if (!_active || !_foreground) return;
    _stopPlayback();
    setState(() {
      _input.value = TextEditingValue(
        text: text,
        selection: TextSelection.collapsed(offset: text.length),
      );
      _voiceDraft = true;
      _voiceOpen = false;
      _notice = 'Transcript added to the message. Review it before sending.';
    });
  }

  Future<void> _performAction(
    ConversationProposal proposal,
    ProposalRequest action,
  ) async {
    if (!_active || !_foreground || _busy || _actionRequest != null) return;
    final edits =
        action == ProposalRequest.confirm || action == ProposalRequest.cancel;
    if (edits && !_live(proposal)) return;

    final token = CancelToken();
    _stopPlayback();
    setState(() {
      _voiceOpen = false;
      _actionRequest = token;
      _actionInFlight = proposal.id;
    });
    try {
      final result = await ref
          .read(conversationRepositoryProvider)
          .proposal(widget.session, widget.thread, proposal, action, token);
      if (!mounted || _actionRequest != token) return;
      setState(() {
        _proposals[result.id] = result;
        _proposalChecks.remove(result.id);
      });
      final outcome = result.outcome?.state;
      if ((outcome == 'already_set' || outcome == 'already_watched') &&
          proposal.outcome?.state != outcome) {
        try {
          await ref
              .read(instanceControllerProvider.notifier)
              .withVerifiedSession(
                widget.session,
                (api, token) => api.requestLibrary(token, refresh: true),
              );
        } on InstanceFailure {
          // SIMKL verification stands even when the library cannot sync.
        }
        if (!mounted || _actionRequest != token) return;
        ref.invalidate(libraryProvider(widget.session));
        ref.invalidate(nextUpProvider);
        ref.invalidate(recommendationsProvider(widget.session));
        ref.invalidate(catalogDetailsProvider);
      }
    } on Exception {
      if (!mounted || _actionRequest != token) return;
      setState(() => _proposalChecks.add(proposal.id));
    } finally {
      if (mounted && _actionRequest == token) {
        setState(() {
          _actionRequest = null;
          _actionInFlight = null;
        });
      }
    }
  }

  void _scheduleProposalClock(Iterable<ConversationProposal> proposals) {
    _proposalClock?.cancel();
    final now = DateTime.now();
    final dates =
        proposals
            .expand(
              (proposal) => [
                if (proposal.state == 'pending') proposal.expiresAt,
                ?proposal.outcome?.retryAt,
              ],
            )
            .where((time) => time.isAfter(now))
            .toList()
          ..sort();
    if (dates.isEmpty) return;
    _proposalClock = Timer(dates.first.difference(now), () {
      if (!mounted) return;
      setState(() {});
    });
  }

  Widget _actionCard(ConversationProposal proposal) {
    final working = _actionInFlight == proposal.id;
    final enabled = _actionRequest == null && !_busy;
    final needsCheck = _proposalChecks.contains(proposal.id);
    final live = _live(proposal);
    final outcome = proposal.outcome;
    final waiting = outcome?.retryAt?.isAfter(DateTime.now()) ?? false;
    final status = switch ((needsCheck, proposal.state, outcome?.state)) {
      _ when working => 'Checking this action…',
      (true, _, _) =>
        'Could not confirm the action status. Check before trying again.',
      (_, 'pending', _) when !live =>
        'Confirmation expired. Ask for a new proposal to make this change.',
      (_, 'pending', _) => 'Review this change before confirming.',
      (_, 'canceled', _) => 'Action canceled.',
      (_, 'expired', _) =>
        'Confirmation expired. Ask for a new proposal to make this change.',
      (_, 'stale' || 'unsupported', _) =>
        'This action is no longer available for the displayed target.',
      (_, 'claimed' || 'confirmed', 'already_set' || 'already_watched') =>
        'Verified on SIMKL.',
      (_, 'claimed' || 'confirmed', 'accepted') =>
        'SIMKL acknowledged the update. Check to verify it.',
      (_, 'claimed' || 'confirmed', 'rejected') =>
        'SIMKL rejected this update.',
      (_, 'claimed' || 'confirmed', 'retryable') =>
        'SIMKL did not apply the update. You can retry if available.',
      (_, 'claimed' || 'confirmed', 'temporarily_unavailable') =>
        'SIMKL is temporarily unavailable.',
      (_, 'claimed' || 'confirmed', _) =>
        'The update has not been verified. Check its status.',
      _ => 'Action unavailable.',
    };
    return ConversationActionCard(
      proposal: proposal,
      status: waiting && !working ? '$status Check again shortly.' : status,
      working: working,
      controls: [
        if (live) ...[
          FilledButton(
            onPressed: enabled
                ? () => _performAction(proposal, ProposalRequest.confirm)
                : null,
            child: const Text('Confirm'),
          ),
          OutlinedButton(
            onPressed: enabled
                ? () => _performAction(proposal, ProposalRequest.cancel)
                : null,
            child: const Text('Cancel'),
          ),
          if (_voice.supported && !_voiceOpen)
            TextButton.icon(
              onPressed: !enabled
                  ? null
                  : _playing == proposal.id
                  ? _stopPlayback
                  : () => _readAction(proposal),
              icon: Icon(
                _playing == proposal.id ? Icons.stop : Icons.volume_up_outlined,
              ),
              label: Text(
                _playing == proposal.id
                    ? 'Stop action playback'
                    : 'Read action aloud',
              ),
            ),
        ] else if (needsCheck ||
            ((proposal.state == 'confirmed' || proposal.state == 'claimed') &&
                outcome == null))
          TextButton(
            onPressed: enabled
                ? () => _performAction(proposal, ProposalRequest.check)
                : null,
            child: const Text('Check action'),
          )
        else ...[
          if (outcome?.canVerify == true)
            TextButton(
              onPressed: enabled && !waiting
                  ? () => _performAction(proposal, ProposalRequest.verify)
                  : null,
              child: const Text('Verify on SIMKL'),
            ),
          if (outcome?.canRetry == true)
            OutlinedButton(
              onPressed: enabled && !waiting
                  ? () => _performAction(proposal, ProposalRequest.retry)
                  : null,
              child: const Text('Retry update'),
            ),
        ],
      ],
    );
  }

  Future<void> _options() async {
    _stopPlayback();
    final tonightCapability = ref.read(
      tonightAICapabilityProvider(widget.session),
    );
    final aiTonightAvailable =
        tonightCapability.valueOrNull == AIWorkflowCapability.available;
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
                  'Share up to four recent messages from this thread. This is separate from title context and spoiler permission.',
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
              const Divider(),
              SwitchListTile.adaptive(
                contentPadding: EdgeInsets.zero,
                title: const Text('Find one thing to watch'),
                subtitle: const Text(
                  'Ask for one verified pick. Optional filters apply to this message only.',
                ),
                value: _nextPickEnabled,
                onChanged: (value) {
                  setState(() => _nextPickEnabled = value);
                  change(() {});
                },
              ),
              if (_nextPickEnabled) ...[
                if (aiTonightAvailable) ...[
                  const Divider(),
                  Semantics(
                    header: true,
                    child: Text(
                      'Recommendation specialist',
                      style: Theme.of(context).textTheme.titleSmall,
                    ),
                  ),
                  const SizedBox(height: 8),
                  SegmentedButton<TonightMode>(
                    key: const ValueKey('conversation-next-pick-mode'),
                    segments: const [
                      ButtonSegment(
                        value: TonightMode.deterministic,
                        label: Text('Regular'),
                      ),
                      ButtonSegment(
                        value: TonightMode.ai,
                        label: Text('AI Tonight'),
                      ),
                    ],
                    selected: {_nextPickMode},
                    onSelectionChanged: (selection) {
                      setState(() {
                        _nextPickMode = selection.first;
                        if (_nextPickMode != TonightMode.ai) {
                          _nextPickUseLibraryEvidence = false;
                        }
                      });
                      change(() {});
                    },
                  ),
                ] else
                  const Text(
                    'AI Tonight is unavailable on this instance. Regular picks remain available.',
                  ),
                if (_nextPickMode == TonightMode.ai) ...[
                  const SizedBox(height: 8),
                  SwitchListTile.adaptive(
                    key: const ValueKey('conversation-next-pick-library'),
                    contentPadding: EdgeInsets.zero,
                    title: const Text('Use my SIMKL library evidence'),
                    subtitle: const Text(
                      'Optional for this pick. Separate from permission to share your library with conversation.',
                    ),
                    value: _nextPickUseLibraryEvidence,
                    onChanged: (value) {
                      setState(() => _nextPickUseLibraryEvidence = value);
                      change(() {});
                    },
                  ),
                ],
                DropdownButtonFormField<String>(
                  initialValue: _nextPickGenre,
                  decoration: const InputDecoration(
                    labelText: 'Genre (optional)',
                  ),
                  items: [
                    const DropdownMenuItem<String>(
                      value: null,
                      child: Text('Any genre'),
                    ),
                    for (final genre in _nextPickGenres)
                      DropdownMenuItem(
                        value: genre,
                        child: Text(_genreLabel(genre)),
                      ),
                  ],
                  onChanged: (value) {
                    setState(() => _nextPickGenre = value);
                    change(() {});
                  },
                ),
                const SizedBox(height: 8),
                DropdownButtonFormField<String>(
                  initialValue: _nextPickMediaType,
                  decoration: const InputDecoration(
                    labelText: 'Media type (optional)',
                  ),
                  items: const [
                    DropdownMenuItem(value: null, child: Text('Any type')),
                    DropdownMenuItem(value: 'movie', child: Text('Movie')),
                    DropdownMenuItem(value: 'show', child: Text('Show')),
                    DropdownMenuItem(value: 'anime', child: Text('Anime')),
                  ],
                  onChanged: (value) {
                    setState(() => _nextPickMediaType = value);
                    change(() {});
                  },
                ),
                SwitchListTile.adaptive(
                  contentPadding: EdgeInsets.zero,
                  title: const Text('Use saved taste'),
                  subtitle: const Text(
                    'Use saved preferences as an additional filter.',
                  ),
                  value: _nextPickUseTaste,
                  onChanged: (value) {
                    setState(() => _nextPickUseTaste = value);
                    change(() {});
                  },
                ),
                const Text(
                  'You can also describe what you want in your message. These filters are separate from conversation history and SIMKL library sharing.',
                ),
              ],
              const Divider(),
              Align(
                alignment: Alignment.centerLeft,
                child: Text(
                  'Discuss a title in the next message',
                  style: Theme.of(context).textTheme.titleSmall,
                ),
              ),
              const SizedBox(height: 8),
              DropdownButtonFormField<String>(
                initialValue: _discussionType,
                decoration: const InputDecoration(labelText: 'Media type'),
                items: const [
                  DropdownMenuItem(value: 'movie', child: Text('Movie')),
                  DropdownMenuItem(value: 'show', child: Text('Show')),
                  DropdownMenuItem(value: 'anime', child: Text('Anime')),
                ],
                onChanged: (value) {
                  if (value == null) return;
                  setState(() {
                    _discussionType = value;
                    _spoilers = false;
                    _discussionSeason.clear();
                    _discussionEpisode.clear();
                  });
                  change(() {});
                },
              ),
              const SizedBox(height: 8),
              TextField(
                controller: _discussionTitle,
                textCapitalization: TextCapitalization.words,
                decoration: const InputDecoration(
                  labelText: 'Exact title',
                  hintText: 'Optional',
                ),
                onChanged: (_) {
                  setState(() => _spoilers = false);
                  change(() {});
                },
              ),
              const SizedBox(height: 8),
              TextField(
                controller: _discussionYear,
                keyboardType: TextInputType.number,
                decoration: const InputDecoration(
                  labelText: 'Release year (optional)',
                  helperText: '1800–9999',
                ),
                onChanged: (_) {
                  setState(() => _spoilers = false);
                  change(() {});
                },
              ),
              if (_discussionType != 'movie') ...[
                const SizedBox(height: 8),
                if (_discussionType == 'show')
                  TextField(
                    controller: _discussionSeason,
                    keyboardType: TextInputType.number,
                    decoration: const InputDecoration(
                      labelText: 'Season (optional)',
                      helperText: '1–1000',
                    ),
                    onChanged: (_) {
                      setState(() => _spoilers = false);
                      change(() {});
                    },
                  ),
                if (_discussionType == 'show') const SizedBox(height: 8),
                TextField(
                  controller: _discussionEpisode,
                  keyboardType: TextInputType.number,
                  decoration: InputDecoration(
                    labelText: _discussionType == 'anime'
                        ? 'Absolute episode number (optional)'
                        : 'Episode number (optional)',
                    helperText: '1–10000',
                  ),
                  onChanged: (_) {
                    setState(() => _spoilers = false);
                    change(() {});
                  },
                ),
              ],
              SwitchListTile.adaptive(
                contentPadding: EdgeInsets.zero,
                title: Text(
                  _discussionTitle.text.trim().isEmpty
                      ? 'Allow spoilers for this title'
                      : 'Allow spoilers for ${_discussionTitle.text.trim()}',
                ),
                subtitle: const Text(
                  'Applies to the next message only. Off by default; resets after sending or changing the title.',
                ),
                value: _spoilers,
                onChanged: _discussionTitle.text.trim().isEmpty
                    ? null
                    : (value) {
                        setState(() => _spoilers = value);
                        change(() {});
                      },
              ),
              const Text(
                'Title context and spoiler permission are separate from earlier-message and SIMKL-library sharing.',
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

  Future<void> _refineNextPick() async {
    if (!mounted || _busy) return;
    setState(() => _nextPickEnabled = true);
    await _options();
  }

  @override
  Widget build(BuildContext context) {
    final saved = savedConversationProvider(_key);
    final turns = ref.watch(saved);
    final model = conversationModelProvider(widget.session);
    final provider = ref.watch(model);
    ref.watch(tonightAICapabilityProvider(widget.session));
    final available =
        provider.valueOrNull != null &&
        provider.valueOrNull != ConversationProvider.disabled;
    final interacting = _actionRequest == null && !_busy;
    final hasThread = turns.hasValue;
    final savedTurns = turns.valueOrNull ?? const <SavedTurn>[];
    _scheduleProposalClock([
      for (final entry in [...savedTurns, ?_lastResult])
        if (entry.result.proposal case final proposal?)
          _proposals[proposal.id] ?? proposal,
    ]);
    return Scaffold(
      appBar: AppBar(
        centerTitle: true,
        title: const Text('Conversation'),
        actions: [
          IconButton(
            tooltip: 'Conversation options',
            icon: const Icon(Icons.tune),
            onPressed: available && interacting && !_voiceOpen
                ? _options
                : null,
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
                    padding: const EdgeInsets.fromLTRB(20, 16, 20, 24),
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
                                  dimension: 15,
                                  child: CircularProgressIndicator(
                                    strokeWidth: 2,
                                  ),
                                ),
                              ),
                            Flexible(
                              child: Semantics(
                                liveRegion: true,
                                child: Text(
                                  _request == null
                                      ? 'Waiting for the turn status'
                                      : 'Milo is thinking…',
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

  Widget _composer() {
    final interacting = _actionRequest == null && !_busy;
    return Material(
      color: Colors.transparent,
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
                    enabled: interacting,
                    onRecording: _stopPlayback,
                    onTranscript: _voiceTranscript,
                  ),
                ),
              ),
            Material(
              color: Theme.of(context).colorScheme.surfaceContainer,
              borderRadius: BorderRadius.circular(26),
              child: Padding(
                padding: const EdgeInsets.symmetric(horizontal: 5),
                child: Row(
                  children: [
                    if (_voice.supported)
                      IconButton(
                        isSelected: _voiceOpen,
                        tooltip: _voiceOpen
                            ? 'Close voice input'
                            : 'Voice input',
                        icon: Icon(
                          _voiceOpen ? Icons.keyboard_outlined : Icons.mic_none,
                        ),
                        onPressed: !interacting
                            ? null
                            : () {
                                _stopPlayback();
                                FocusScope.of(context).unfocus();
                                setState(() {
                                  _voiceOpen = !_voiceOpen;
                                });
                              },
                      ),
                    Expanded(
                      child: TextField(
                        controller: _input,
                        onChanged: (_) => _voiceDraft = false,
                        decoration: const InputDecoration(
                          hintText: 'Message Milo',
                          isDense: true,
                          filled: false,
                          border: InputBorder.none,
                          enabledBorder: InputBorder.none,
                          focusedBorder: InputBorder.none,
                          disabledBorder: InputBorder.none,
                        ),
                        minLines: 1,
                        maxLines: 2,
                        enabled: interacting && !_voiceOpen,
                        textInputAction: TextInputAction.send,
                        onSubmitted: interacting
                            ? (value) => _submit(value, voiced: _voiceDraft)
                            : null,
                      ),
                    ),
                    IconButton(
                      tooltip: 'Send message',
                      icon: const Icon(Icons.arrow_upward_rounded),
                      style: IconButton.styleFrom(
                        backgroundColor: Colors.white,
                        foregroundColor: Colors.black,
                      ),
                      onPressed: !interacting || _voiceOpen
                          ? null
                          : () => _submit(_input.text, voiced: _voiceDraft),
                    ),
                  ],
                ),
              ),
            ),
          ],
        ),
      ),
    );
  }

  Widget _question(String text) => Align(
    alignment: Alignment.centerRight,
    child: ConstrainedBox(
      constraints: const BoxConstraints(maxWidth: 560),
      child: DecoratedBox(
        decoration: BoxDecoration(
          color: Theme.of(context).colorScheme.surfaceContainerHigh,
          borderRadius: const BorderRadius.only(
            topLeft: Radius.circular(22),
            topRight: Radius.circular(22),
            bottomLeft: Radius.circular(22),
            bottomRight: Radius.circular(7),
          ),
        ),
        child: Padding(
          padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 12),
          child: Text(text),
        ),
      ),
    ),
  );

  // Match simple, balanced emphasis on one line. Leave other syntax as text.
  static final _replyEmphasis = RegExp(
    r'(?<![\\*])(\*{1,2})(?![\s*])([^*\r\n]*?[^\s*\\])\1(?!\*)',
  );

  Widget _selectableReply(String message) {
    final spans = <TextSpan>[];
    var offset = 0;
    for (final match in _replyEmphasis.allMatches(message)) {
      if (match.start > offset) {
        spans.add(TextSpan(text: message.substring(offset, match.start)));
      }
      spans.add(
        TextSpan(
          text: match[2],
          style: match[1] == '**'
              ? const TextStyle(fontWeight: FontWeight.bold)
              : const TextStyle(fontStyle: FontStyle.italic),
        ),
      );
      offset = match.end;
    }
    if (spans.isEmpty) return SelectableText(message);
    if (offset < message.length) {
      spans.add(TextSpan(text: message.substring(offset)));
    }
    return SelectableText.rich(TextSpan(children: spans));
  }

  Widget _turn(SavedTurn turn) {
    final result = turn.result;
    final aiPickSucceeded =
        result.state == 'completed' &&
        result.nextPickSource == ConversationNextPickSource.ai &&
        result.nextPickStatus == ConversationNextPickStatus.success &&
        result.cards.length == 1;
    final message = switch (result.state) {
      'completed' => result.reply,
      'pending' => 'This turn is still running.',
      'canceled' => 'Turn canceled.',
      'disabled' => 'Conversation model is disabled on this instance.',
      'unavailable' => 'Conversation is temporarily unavailable.',
      _ => 'Milo could not finish this turn.',
    };
    return Padding(
      key: ValueKey(result.id),
      padding: const EdgeInsets.only(bottom: 26),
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
                    child: TweenAnimationBuilder<double>(
                      tween: Tween(begin: 0, end: 1),
                      duration:
                          _lastResult?.result.id == result.id &&
                              !MediaQuery.disableAnimationsOf(context)
                          ? const Duration(milliseconds: 240)
                          : Duration.zero,
                      curve: Curves.easeOut,
                      builder: (context, opacity, child) =>
                          Opacity(opacity: opacity, child: child),
                      child: DecoratedBox(
                        decoration: BoxDecoration(
                          color: Theme.of(context)
                              .colorScheme
                              .surfaceContainerLow,
                          borderRadius: const BorderRadius.only(
                            topLeft: Radius.circular(22),
                            topRight: Radius.circular(22),
                            bottomRight: Radius.circular(22),
                            bottomLeft: Radius.circular(7),
                          ),
                          border: Border.all(
                            color: Theme.of(context).colorScheme.outlineVariant,
                          ),
                        ),
                        child: Padding(
                          padding: const EdgeInsets.fromLTRB(15, 12, 15, 14),
                          child: Column(
                            crossAxisAlignment: CrossAxisAlignment.start,
                            children: [
                              Row(
                                mainAxisSize: MainAxisSize.min,
                                children: [
                                  const Text(
                                    'milo',
                                    style: TextStyle(
                                      fontFamily: 'Manrope',
                                      fontWeight: FontWeight.w700,
                                      letterSpacing: .5,
                                    ),
                                  ),
                                  const SizedBox(width: 6),
                                  Container(
                                    width: 6,
                                    height: 6,
                                    decoration: const BoxDecoration(
                                      shape: BoxShape.circle,
                                      color: Color(0xFF64C46E),
                                    ),
                                  ),
                                  if (aiPickSucceeded) ...[
                                    const SizedBox(width: 8),
                                    const Chip(
                                      key: ValueKey(
                                        'conversation-ai-pick-badge',
                                      ),
                                      visualDensity: VisualDensity.compact,
                                      label: Text('AI Tonight pick'),
                                    ),
                                  ],
                                ],
                              ),
                              const SizedBox(height: 7),
                              _selectableReply(message),
                            ],
                          ),
                        ),
                      ),
                    ),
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
          if (result.proposal case final proposal?)
            _actionCard(_proposals[proposal.id] ?? proposal),
          if (result.tasteProposal case final proposal?)
            _tasteProposalCard(proposal),
          if (result.state == 'pending')
            TextButton(
              onPressed: () => ref.invalidate(savedConversationProvider(_key)),
              child: const Text('Refresh conversation'),
            ),
          if (result.nextPickState case final nextPickState?)
            _nextPickOutcome(
              nextPickState,
              hasCard: result.cards.isNotEmpty,
              status: result.nextPickStatus,
            ),
          if (result.state != 'completed' &&
              result.state != 'pending' &&
              !_busy &&
              result.id == _draft?.id)
            TextButton(
              onPressed: _draft == null ? null : () => _send(_draft!),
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
                        key: ValueKey((
                          widget.session,
                          result.id,
                          entry.candidateImpressionId ?? entry.item.title.key,
                          entry.item.title.key.type,
                          entry.item.title.key.id,
                        )),
                        width: width,
                        child: Column(
                          crossAxisAlignment: CrossAxisAlignment.stretch,
                          children: [
                            DiscoveryCard(
                              item: entry.item,
                              reason: entry.reason,
                              conversationPreview: true,
                              onOpen: () {
                                _stopPlayback();
                              },
                            ),
                            if (result.nextPickState == 'pick' &&
                                entry.reason.trim().isNotEmpty)
                              Padding(
                                padding: const EdgeInsets.fromLTRB(4, 8, 4, 4),
                                child: Text(
                                  entry.reason,
                                  style: Theme.of(context).textTheme.bodyMedium,
                                ),
                              ),
                            RecommendationFeedbackControls(
                              key: ValueKey((
                                'feedback',
                                widget.session,
                                result.id,
                                entry.candidateImpressionId ??
                                    entry.item.title.key,
                                entry.item.title.key.type,
                                entry.item.title.key.id,
                              )),
                              session: widget.session,
                              candidateImpressionId:
                                  entry.candidateImpressionId,
                              mediaType: entry.item.title.key.type,
                              simklItemId: entry.item.title.key.id,
                            ),
                          ],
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

  Widget _nextPickOutcome(
    String state, {
    required bool hasCard,
    ConversationNextPickStatus? status,
  }) {
    final message = switch (status) {
      ConversationNextPickStatus.disabled => 'AI Tonight is disabled on this instance. A regular pick was not substituted.',
      ConversationNextPickStatus.misconfigured => 'AI Tonight is not configured on this instance. A regular pick was not substituted.',
      ConversationNextPickStatus.providerUnavailable => 'AI Tonight is temporarily unavailable. Ask Milo to start a new AI Tonight pick.',
      ConversationNextPickStatus.timeout =>
        'AI Tonight timed out. Ask Milo to start a new AI Tonight pick.',
      ConversationNextPickStatus.noFit => 'No verified title matched those filters. A regular pick was not substituted.',
      ConversationNextPickStatus.staleEvidence => 'The title evidence changed before AI Tonight could finish. Ask for a fresh pick.',
      ConversationNextPickStatus.conflict => 'This AI Tonight request conflicts with an earlier attempt. Ask for a fresh pick.',
      ConversationNextPickStatus.inProgress => 'AI Tonight is still processing this request. Refresh the conversation to check it.',
      ConversationNextPickStatus.insufficientEvidence => 'There is not enough verified evidence for an AI Tonight pick. A regular pick was not substituted.',
      ConversationNextPickStatus.invalidModelOutput => 'AI Tonight could not verify its result as a title. A regular pick was not substituted.',
      ConversationNextPickStatus.indeterminate => 'AI Tonight could not confirm the result. A regular pick was not substituted.',
      ConversationNextPickStatus.success when hasCard => null,
      ConversationNextPickStatus.success =>
        'Milo could not show the verified AI Tonight pick for this turn.',
      null => switch (state) {
        'pick' when hasCard => null,
        'pick' => 'Milo couldn’t show a verified pick for this turn.',
        'no_fit' => 'I couldn’t find a verified fit for those filters.',
        'uncertain' => 'I couldn’t verify enough to make a safe pick.',
        _ => 'Pick status unavailable.',
      },
    };
    return Card(
      margin: const EdgeInsets.symmetric(vertical: 8),
      child: Padding(
        padding: const EdgeInsets.all(12),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            if (message != null)
              Text(message, style: Theme.of(context).textTheme.bodyMedium),
            Wrap(
              spacing: 8,
              children: [
                TextButton(
                  onPressed: _busy ? null : _refineNextPick,
                  child: const Text('Refine filters'),
                ),
                TextButton(
                  onPressed: () => context.go('/discover/tonight'),
                  child: const Text('Browse Tonight options'),
                ),
              ],
            ),
          ],
        ),
      ),
    );
  }

  static String _genreLabel(String genre) => genre
      .split(' ')
      .map((word) => '${word[0].toUpperCase()}${word.substring(1)}')
      .join(' ');
}
