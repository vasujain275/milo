import '../../catalog/data/catalog_repository.dart';
import '../../catalog/data/watchlist_operations.dart';
import '../../instance/data/instance_api.dart';
import '../../next_up/data/next_up_repository.dart';

enum ProposalAction { watchlist, episodeWatched }

enum ProposalRequest { check, confirm, cancel, verify, retry }

typedef ProposalTarget = ({
  CatalogMedia type,
  String id,
  String title,
  int? year,
  WatchlistStatus? status,
  EpisodeNumbering? numbering,
  int? season,
  int? number,
  String? episodeTitle,
});

typedef ProposalOutcome = ({
  String state,
  bool canVerify,
  bool canRetry,
  DateTime? retryAt,
});

typedef ConversationProposal = ({
  String id,
  String state,
  ProposalAction action,
  ProposalTarget target,
  String? currentStatus,
  DateTime expiresAt,
  ProposalOutcome? outcome,
});

ConversationProposal parseConversationProposal(
  Object? value, {
  Object? outcome,
}) {
  if (value
      case {
        'id': final String id,
        'state': final String state,
        'action': final String action,
        'expires_at': final String expiry,
        'target': {
          'type': final String type,
          'id': final String targetId,
          'title': final String title,
        },
      }
      when _uuid.hasMatch(id) &&
          _simklId.hasMatch(targetId) &&
          title.trim().isNotEmpty) {
    final target = value['target'] as Map;
    final expiresAt = DateTime.tryParse(expiry);
    final media = CatalogMedia.values.asNameMap()[type];
    final status = WatchlistStatus.values.asNameMap()[target['status']];
    final numbering = EpisodeNumbering.values.asNameMap()[target['numbering']];
    final season = target['season'];
    final number = target['number'];
    final parsedAction = switch (action) {
      'watchlist' when status != null => ProposalAction.watchlist,
      'episode_watched'
          when (media == CatalogMedia.show || media == CatalogMedia.anime) &&
              number is int &&
              number > 0 &&
              (numbering == EpisodeNumbering.season &&
                      season is int &&
                      season > 0 ||
                  numbering == EpisodeNumbering.absolute && season == null) =>
        ProposalAction.episodeWatched,
      _ => null,
    };
    if (expiresAt != null && media != null && parsedAction != null) {
      final current = target['current_status'];
      final year = target['year'];
      final episodeTitle = target['episode_title'];
      return (
        id: id,
        state: state,
        action: parsedAction,
        target: (
          type: media,
          id: targetId,
          title: title,
          year: year is int ? year : null,
          status: status,
          numbering: numbering,
          season: season is int ? season : null,
          number: number is int ? number : null,
          episodeTitle: episodeTitle is String ? episodeTitle : null,
        ),
        currentStatus: current is String ? current : null,
        expiresAt: expiresAt,
        outcome: _parseOutcome(outcome ?? value['outcome']),
      );
    }
  }
  throw InstanceFailure.unexpectedResponse;
}

ProposalOutcome? _parseOutcome(Object? raw) {
  if (raw case {'state': final String state}) {
    final retryAt = raw['retry_at'];
    return (
      state: state,
      canVerify: raw['can_verify'] == true,
      canRetry: raw['can_retry'] == true,
      retryAt: retryAt is String ? DateTime.tryParse(retryAt) : null,
    );
  }
  return null;
}

final _uuid = RegExp(
  r'^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$',
);
final _simklId = RegExp(r'^[1-9][0-9]*$');
