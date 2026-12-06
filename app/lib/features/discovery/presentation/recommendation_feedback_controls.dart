import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:material_ui/material_ui.dart';

import '../../catalog/data/catalog_repository.dart';
import '../../instance/controller/instance_controller.dart';
import '../../instance/data/instance_api.dart';
import '../data/discovery_repository.dart';
import '../data/recommendation_feedback_repository.dart';

class RecommendationFeedbackControls extends ConsumerStatefulWidget {
  const RecommendationFeedbackControls({
    required this.session,
    required this.candidateImpressionId,
    required this.mediaType,
    required this.simklItemId,
    super.key,
  });

  final Object session;
  final String? candidateImpressionId;
  final CatalogMedia mediaType;
  final String simklItemId;

  @override
  ConsumerState<RecommendationFeedbackControls> createState() =>
      _RecommendationFeedbackControlsState();
}

class _RecommendationFeedbackControlsState
    extends ConsumerState<RecommendationFeedbackControls>
    with AutomaticKeepAliveClientMixin {
  RecommendationFeedbackAction? _action;
  RecommendationFeedbackReason? _reason;
  final Map<String, String> _requestIds = {};
  _FeedbackStatus _status = _FeedbackStatus.idle;
  String? _statusMessage;

  bool get _hasImpression =>
      normalizeCandidateImpressionId(widget.candidateImpressionId) != null &&
      RegExp(r'^[1-9][0-9]*$').hasMatch(widget.simklItemId);

  bool get _isCurrentSession =>
      ref.read(instanceControllerProvider).verifiedSession == widget.session;

  @override
  bool get wantKeepAlive => _action != null;

  String _requestKey(
    RecommendationFeedbackAction action,
    RecommendationFeedbackReason? reason,
  ) =>
      '${recommendationFeedbackActionName(action)}:${reason == null ? '' : recommendationFeedbackReasonName(reason)}';

  void _select(RecommendationFeedbackAction action) {
    if (_status == _FeedbackStatus.pending ||
        _status == _FeedbackStatus.succeeded ||
        _status == _FeedbackStatus.unavailable ||
        !_hasImpression) {
      return;
    }
    if (action == RecommendationFeedbackAction.notForMe) {
      setState(() {
        _action = action;
        _reason = null;
        _status = _FeedbackStatus.idle;
        _statusMessage = null;
      });
      updateKeepAlive();
      return;
    }
    setState(() {
      _action = action;
      _reason = null;
      _status = _FeedbackStatus.idle;
      _statusMessage = null;
    });
    updateKeepAlive();
    _submit(action, null);
  }

  Future<void> _submit(
    RecommendationFeedbackAction action,
    RecommendationFeedbackReason? reason,
  ) async {
    if (_status == _FeedbackStatus.pending ||
        _status == _FeedbackStatus.succeeded ||
        _status == _FeedbackStatus.unavailable) {
      return;
    }
    if (!_isCurrentSession || !_hasImpression) {
      if (mounted) {
        setState(() {
          _status = _FeedbackStatus.failed;
          _statusMessage = 'Feedback is unavailable for this pick.';
        });
      }
      return;
    }
    final requestKey = _requestKey(action, reason);
    final requestId = _requestIds.putIfAbsent(requestKey, newTonightRequestId);
    setState(() {
      _status = _FeedbackStatus.pending;
      _statusMessage = 'Saving feedback…';
    });
    try {
      await submitRecommendationFeedback(
        instance: ref.read(instanceControllerProvider.notifier),
        session: widget.session,
        requestId: requestId,
        candidateImpressionId: normalizeCandidateImpressionId(
          widget.candidateImpressionId,
        )!,
        mediaType: widget.mediaType,
        simklItemId: widget.simklItemId,
        action: action,
        reason: reason,
      );
      if (!mounted || !_isCurrentSession) return;
      setState(() {
        _status = _FeedbackStatus.succeeded;
        _statusMessage = action == RecommendationFeedbackAction.notTonight
            ? 'Saved for this session only.'
            : 'Feedback saved.';
      });
    } on RecommendationFeedbackFailure catch (failure) {
      if (!mounted || !_isCurrentSession) return;
      setState(() {
        if (failure == RecommendationFeedbackFailure.unavailable ||
            failure == RecommendationFeedbackFailure.invalidResponse) {
          _status = _FeedbackStatus.failed;
          _statusMessage = 'Couldn’t save feedback. Try again.';
        } else {
          _status = _FeedbackStatus.unavailable;
          _statusMessage =
              'Feedback is unavailable or has already been recorded.';
        }
      });
    } on InstanceFailure catch (failure) {
      if (!mounted || !_isCurrentSession) return;
      setState(() {
        if (failure == InstanceFailure.unavailable) {
          _status = _FeedbackStatus.failed;
          _statusMessage = 'Couldn’t save feedback. Try again.';
        } else {
          _status = _FeedbackStatus.unavailable;
          _statusMessage = 'Feedback is unavailable. Check your sign-in.';
        }
      });
    } catch (_) {
      if (!mounted || !_isCurrentSession) return;
      setState(() {
        _status = _FeedbackStatus.failed;
        _statusMessage = 'Couldn’t save feedback. Try again.';
      });
    }
  }

  @override
  Widget build(BuildContext context) {
    super.build(context);
    if (!_hasImpression) {
      return Padding(
        padding: const EdgeInsets.fromLTRB(16, 0, 16, 12),
        child: Semantics(
          label: 'Feedback unavailable for this pick',
          child: Text('Feedback unavailable'),
        ),
      );
    }
    final pending = _status == _FeedbackStatus.pending;
    final terminal =
        _status == _FeedbackStatus.succeeded ||
        _status == _FeedbackStatus.unavailable;
    return Padding(
      padding: const EdgeInsets.fromLTRB(12, 0, 12, 12),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Wrap(
            spacing: 6,
            runSpacing: 4,
            children: [
              _actionButton(
                label: 'Loved it',
                key: const ValueKey('feedback-loved'),
                action: RecommendationFeedbackAction.loved,
                pending: pending || terminal,
              ),
              _actionButton(
                label: 'Not for me',
                key: const ValueKey('feedback-not-for-me'),
                action: RecommendationFeedbackAction.notForMe,
                pending: pending || terminal,
              ),
              _actionButton(
                label: 'Not tonight',
                key: const ValueKey('feedback-not-tonight'),
                action: RecommendationFeedbackAction.notTonight,
                pending: pending || terminal,
              ),
            ],
          ),
          if (_action == RecommendationFeedbackAction.notForMe &&
              !terminal) ...[
            const Padding(
              padding: EdgeInsets.only(top: 4),
              child: Text('Optional reason'),
            ),
            Wrap(
              spacing: 6,
              runSpacing: 0,
              children: [
                for (final reason in RecommendationFeedbackReason.values)
                  FilterChip(
                    key: ValueKey(
                      'feedback-reason-${recommendationFeedbackReasonName(reason)}',
                    ),
                    label: Text(_reasonLabel(reason)),
                    selected: _reason == reason,
                    onSelected: pending
                        ? null
                        : (selected) {
                            setState(() {
                              _reason = selected ? reason : null;
                              _status = _FeedbackStatus.idle;
                              _statusMessage = null;
                            });
                          },
                  ),
              ],
            ),
            Align(
              alignment: Alignment.centerLeft,
              child: TextButton(
                key: const ValueKey('feedback-submit'),
                onPressed: pending
                    ? null
                    : () => _submit(
                        RecommendationFeedbackAction.notForMe,
                        _reason,
                      ),
                child: const Text('Send feedback'),
              ),
            ),
          ],
          if (_statusMessage != null)
            Semantics(
              key: const ValueKey('feedback-status'),
              liveRegion: true,
              child: Row(
                mainAxisSize: MainAxisSize.min,
                children: [
                  Flexible(child: Text(_statusMessage!)),
                  if (_status == _FeedbackStatus.failed)
                    TextButton(
                      key: const ValueKey('feedback-retry'),
                      onPressed: () {
                        final action = _action;
                        if (action != null) _submit(action, _reason);
                      },
                      child: const Text('Retry'),
                    ),
                ],
              ),
            ),
        ],
      ),
    );
  }

  Widget _actionButton({
    required String label,
    required Key key,
    required RecommendationFeedbackAction action,
    required bool pending,
  }) => OutlinedButton(
    key: key,
    onPressed: pending ? null : () => _select(action),
    child: Text(label),
  );

  String _reasonLabel(RecommendationFeedbackReason reason) => switch (reason) {
    RecommendationFeedbackReason.tooSlow => 'Too slow',
    RecommendationFeedbackReason.tooDark => 'Too dark',
    RecommendationFeedbackReason.tooLong => 'Too long',
    RecommendationFeedbackReason.wrongMood => 'Wrong mood',
    RecommendationFeedbackReason.notMyGenre => 'Not my genre',
  };
}

enum _FeedbackStatus { idle, pending, succeeded, failed, unavailable }
