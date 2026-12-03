import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../core/cache/keep_alive.dart';
import '../../instance/controller/instance_controller.dart';
import '../../instance/data/instance_api.dart';

enum NextUpMedia { show, anime }

enum EpisodeNumbering { season, absolute }

enum NextUpState { ready, noEligibleEpisode, unsupported, seriesMissing }

typedef NextUpSelection = ({NextUpMedia type, String id});
typedef NextUpSeries = ({
  NextUpSelection selection,
  String title,
  String? poster,
});
typedef NextUpTarget = ({
  NextUpSelection series,
  EpisodeNumbering numbering,
  int? season,
  int number,
});
typedef NextUpEpisode = ({
  NextUpTarget target,
  String? title,
  DateTime? airDate,
});
typedef DisplayedEpisode = ({NextUpSeries series, NextUpEpisode episode});

Map<String, String> nextUpSelectionParameters(NextUpSelection? selection) => {
  if (selection != null) ...{'type': selection.type.name, 'id': selection.id},
};

Map<String, Object?> episodeCoordinates(NextUpTarget target) => {
  ...nextUpSelectionParameters(target.series),
  'numbering': target.numbering.name,
  'season': target.season,
  'number': target.number,
};
typedef NextUpSnapshot = ({
  NextUpState state,
  NextUpSeries? series,
  NextUpEpisode? episode,
  DateTime? lastSuccessAt,
  DateTime? lastAttemptAt,
  DateTime? retryAt,
});

NextUpSelection? parseNextUpSelection(String? type, String? id) {
  if (id == null || !RegExp(r'^[1-9][0-9]*$').hasMatch(id)) return null;
  return switch (type) {
    'show' => (type: NextUpMedia.show, id: id),
    'anime' => (type: NextUpMedia.anime, id: id),
    _ => null,
  };
}

final nextUpProvider = FutureProvider.autoDispose
    .family<NextUpSnapshot, ({Object session, NextUpSelection? selection})>((
      ref,
      key,
    ) {
      keepAliveWhileIdle(ref, const Duration(minutes: 10));
      return ref.read(instanceControllerProvider.notifier).withVerifiedSession(
        key.session,
        (api, token) async {
          final selection = key.selection;
          final data = await api.requestNextUp(
            token,
            query: nextUpSelectionParameters(selection),
          );
          return _snapshot(data, selection);
        },
      );
    });

NextUpSnapshot _snapshot(Object? data, NextUpSelection? selection) {
  if (data == null) {
    return (
      state: NextUpState.seriesMissing,
      series: null,
      episode: null,
      lastSuccessAt: null,
      lastAttemptAt: null,
      retryAt: null,
    );
  }
  if (data case {
    'state': final String state,
    'series': final seriesData,
    'episode': final episodeData,
    'last_success_at': final lastSuccess,
    'last_attempt_at': final lastAttempt,
    'retry_at': final retry,
  }) {
    final series = _series(seriesData);
    if (selection != null && series != null && selection != series.selection) {
      throw InstanceFailure.unexpectedResponse;
    }
    final resultState = switch (state) {
      'ready' when series != null && episodeData != null => NextUpState.ready,
      'no_eligible_episode' when episodeData == null =>
        NextUpState.noEligibleEpisode,
      'unsupported' when episodeData == null => NextUpState.unsupported,
      _ => throw InstanceFailure.unexpectedResponse,
    };
    return (
      state: resultState,
      series: series,
      episode: resultState == NextUpState.ready
          ? _episode(episodeData, series!.selection)
          : null,
      lastSuccessAt: _date(lastSuccess),
      lastAttemptAt: _date(lastAttempt),
      retryAt: _date(retry),
    );
  }
  throw InstanceFailure.unexpectedResponse;
}

NextUpSeries? _series(Object? data) {
  if (data == null) return null;
  if (data
      case {
        'id': final String id,
        'type': final String type,
        'title': final String title,
      }
      when title.trim().isNotEmpty) {
    final selection = parseNextUpSelection(type, id);
    if (selection != null) {
      return (
        selection: selection,
        title: title,
        poster: _trustedPoster(data['poster']),
      );
    }
  }
  throw InstanceFailure.unexpectedResponse;
}

String? _trustedPoster(Object? value) {
  if (value is! String) return null;
  final uri = Uri.tryParse(value);
  if (uri == null ||
      uri.scheme != 'https' ||
      uri.host != 'simkl.in' ||
      uri.hasQuery ||
      uri.hasFragment ||
      !RegExp(r'^/posters/[0-9]{2}/[A-Za-z0-9]{1,64}_m\.jpg$')
          .hasMatch(uri.path)) {
    return null;
  }
  return value;
}

NextUpEpisode _episode(Object? data, NextUpSelection series) {
  if (data
      case {
        'title': final String? title,
        'season': final int? season,
        'number': final int number,
        'numbering': final String numbering,
        'air_date': final airDate,
      }
      when number > 0) {
    final scheme = switch (numbering) {
      'season' when season != null && season > 0 => EpisodeNumbering.season,
      'absolute' when season == null && series.type == NextUpMedia.anime =>
        EpisodeNumbering.absolute,
      _ => throw InstanceFailure.unexpectedResponse,
    };
    return (
      target: (
        series: series,
        numbering: scheme,
        season: season,
        number: number,
      ),
      title: title == null || title.trim().isEmpty ? null : title,
      airDate: _date(airDate),
    );
  }
  throw InstanceFailure.unexpectedResponse;
}

DateTime? _date(Object? value) {
  if (value == null) return null;
  if (value is String) {
    final date = DateTime.tryParse(value);
    if (date != null) return date;
  }
  throw InstanceFailure.unexpectedResponse;
}
