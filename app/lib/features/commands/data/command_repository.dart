import '../../instance/controller/instance_controller.dart';
import '../../instance/data/instance_api.dart';
import '../../next_up/data/next_up_repository.dart';

enum CommandState { nextUp, choose, confirm, unsupported, canceled, stale }

typedef CommandPrompt = ({
  DisplayedEpisode episode,
  String id,
  DateTime expiresAt,
});

typedef CommandResolution = ({
  CommandState state,
  List<DisplayedEpisode> choices,
  CommandPrompt? prompt,
});

typedef CommandContext = ({
  Object session,
  NextUpSelection? selection,
  DisplayedEpisode? episode,
});

Future<CommandResolution> resolveCommand(
  InstanceController controller,
  Object session,
  String text, {
  NextUpTarget? contextTarget,
  NextUpSelection? scope,
  NextUpTarget? selection,
}) => controller.withVerifiedSession(session, (api, token) async {
  final data = await api.resolveCommand(token, {
    'text': text,
    if (contextTarget != null) 'context': episodeCoordinates(contextTarget),
    if (scope != null) 'scope': nextUpSelectionParameters(scope),
    if (selection != null) 'selection': episodeCoordinates(selection),
  });
  final state = switch (data['state']) {
    'next_up' => CommandState.nextUp,
    'choose' => CommandState.choose,
    'confirm' => CommandState.confirm,
    'unsupported' => CommandState.unsupported,
    'canceled' => CommandState.canceled,
    'stale' => CommandState.stale,
    _ => throw InstanceFailure.unexpectedResponse,
  };
  if (state == CommandState.choose) {
    final choices = data['choices'];
    if (choices is! List || choices.isEmpty) {
      throw InstanceFailure.unexpectedResponse;
    }
    return (
      state: state,
      choices: choices.map(_episode).toList(),
      prompt: null,
    );
  }
  if (state == CommandState.confirm) {
    final id = data['confirmation_id'];
    final deadline = data['expires_at'];
    final expiresAt = deadline is String ? DateTime.tryParse(deadline) : null;
    final episode = _episode(data['target']);
    if (id is! String ||
        id.isEmpty ||
        expiresAt == null ||
        (selection != null && episode.episode.target != selection)) {
      throw InstanceFailure.unexpectedResponse;
    }
    return (
      state: state,
      choices: const <DisplayedEpisode>[],
      prompt: (episode: episode, id: id, expiresAt: expiresAt),
    );
  }
  return (state: state, choices: const <DisplayedEpisode>[], prompt: null);
});

DisplayedEpisode _episode(Object? data) {
  if (data
      case {
        'title': final String title,
        'type': final String type,
        'id': final String id,
        'numbering': final String numbering,
        'number': final int number,
      }
      when number > 0 && title.trim().isNotEmpty) {
    final series = parseNextUpSelection(type, id);
    final season = data['season'];
    final target = switch ((series, numbering, season)) {
      (final series?, 'season', final int season)
          when series.type == NextUpMedia.show && season > 0 =>
        (
          series: series,
          numbering: EpisodeNumbering.season,
          season: season,
          number: number,
        ),
      (final series?, 'absolute', null) when series.type == NextUpMedia.anime =>
        (
          series: series,
          numbering: EpisodeNumbering.absolute,
          season: null,
          number: number,
        ),
      _ => null,
    };
    if (target != null) {
      return (
        series: (selection: target.series, title: title, poster: null),
        episode: (target: target, title: null, airDate: null),
      );
    }
  }
  throw InstanceFailure.unexpectedResponse;
}
