import 'package:flutter_test/flutter_test.dart';
import 'package:milo/features/titles/data/title_detail_models.dart';

void main() {
  group('TitleDetail.fromJson', () {
    test('parses core fields and nested recommendation context', () {
      final detail = TitleDetail.fromJson({
        'title_id': 'tt-123',
        'title_type': 'tv_series',
        'canonical_name': 'Galaxy Run',
        'poster_url': 'https://example.com/poster.png',
        'release_year': '2024',
        'synopsis': 'An interstellar crew finds a new home.',
        'genres': ['Action', 'Sci-Fi', '', 42],
        'themes': ['Found family', 'Adventure'],
        'metadata': {
          'content_rating': 'TV-14',
          'awards': ['Anime Award', 'Viewer Choice'],
        },
        'related_titles': [
          {
            'id': 'rel-1',
            'type': 'film',
            'canonical_name': 'Galaxy Run: Prelude',
            'reason': 'Shares the same world',
            'poster': 'https://example.com/related.png',
            'year': 2022,
          },
        ],
        'recommendation_context': {
          'rationale': 'Strong thematic match',
          'matched_signals': ['space', 'friendship'],
          'section_narration': 'Because you liked similar adventures.',
        },
      });

      expect(detail.titleId, 'tt-123');
      expect(detail.titleType, 'tv_series');
      expect(detail.title, 'Galaxy Run');
      expect(detail.posterUrl, 'https://example.com/poster.png');
      expect(detail.year, 2024);
      expect(detail.synopsis, 'An interstellar crew finds a new home.');
      expect(detail.genres, ['Action', 'Sci-Fi', '42']);
      expect(detail.themes, ['Found family', 'Adventure']);
      expect(detail.metadataLabels, [
        'Content Rating: TV-14',
        'Awards: Anime Award, Viewer Choice',
      ]);
      expect(detail.relatedTitles, hasLength(1));
      expect(detail.relatedTitles.first.titleId, 'rel-1');
      expect(detail.relatedTitles.first.title, 'Galaxy Run: Prelude');
      expect(detail.relatedTitles.first.titleType, 'film');
      expect(detail.relatedTitles.first.reason, 'Shares the same world');
      expect(detail.relatedTitles.first.posterUrl,
          'https://example.com/related.png');
      expect(detail.relatedTitles.first.year, 2022);
      expect(detail.recommendationContext, isNotNull);
      expect(detail.recommendationContext!.rationale, 'Strong thematic match');
      expect(detail.recommendationContext!.matchedSignals,
          ['space', 'friendship']);
      expect(detail.recommendationContext!.sectionNarration,
          'Because you liked similar adventures.');
    });

    test('falls back when title data is missing and formats metadata labels', () {
      final detail = TitleDetail.fromJson({
        'id': 'tt-999',
        'type': 'tv_series',
        'summary': 'A show about solving mysteries.',
        'metadata_labels': ['Seasonal favorite', 'Cult classic'],
        'discover_context': {
          'short_rationale': 'Matches your recent watch history.',
          'matched_signals': ['mystery'],
          'narration': 'Recommended because it keeps the suspense going.',
        },
      });

      expect(detail.titleId, 'tt-999');
      expect(detail.titleType, 'tv_series');
      expect(detail.title, 'Untitled title');
      expect(detail.posterUrl, '');
      expect(detail.year, isNull);
      expect(detail.displayMetadata, [
        'Tv Series',
        'Seasonal favorite',
        'Cult classic',
      ]);
      expect(detail.relatedTitles, isEmpty);
      expect(detail.recommendationContext, isNotNull);
      expect(detail.recommendationContext!.rationale,
          'Matches your recent watch history.');
      expect(detail.recommendationContext!.matchedSignals, ['mystery']);
      expect(detail.recommendationContext!.sectionNarration,
          'Recommended because it keeps the suspense going.');

      final related = TitleRelatedTitle.fromJson({
        'id': 'rel-2',
        'type': 'spin_off',
        'reason': 'Same universe',
        'release_year': '2001',
      });

      expect(related.titleId, 'rel-2');
      expect(related.title, 'Related title');
      expect(related.titleType, 'spin_off');
      expect(related.reason, 'Same universe');
      expect(related.year, 2001);
    });
  });
}
