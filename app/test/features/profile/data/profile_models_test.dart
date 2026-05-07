import 'package:flutter_test/flutter_test.dart';
import 'package:milo/features/profile/data/profile_models.dart';

void main() {
  group('Profile models', () {
    test('parses grouped memory payloads', () {
      final memory = ProfileMemoryData.fromJson({
        'fact_groups': [
          {
            'facts': [
              {
                'id': 'fact-1',
                'subject': 'You',
                'predicate': 'like',
                'object': 'action-heavy movies',
                'category': 'taste',
              },
              {
                'id': 'fact-2',
                'typed_key': 'genre_preference',
                'normalized_value': 'sci-fi',
                'category': 'taste',
              },
              {
                'id': 'fact-3',
                'evidence_quote': 'Rewatched the same thriller three times.',
                'category': 'behavior',
              },
            ],
          },
        ],
        'summary_groups': [
          {
            'summaries': [
              {
                'summary_text': 'Prefers high-energy action films.',
                'debug': {'nested': 'object'},
              },
              {'summary_text': 'Enjoys sci-fi when it is fast paced.'},
            ],
          },
        ],
      });

      expect(memory.facts, hasLength(3));
      expect(memory.facts[0].id, 'fact-1');
      expect(memory.facts[0].content, 'You like action-heavy movies');
      expect(memory.facts[0].category, 'taste');
      expect(memory.facts[1].content, 'genre_preference: sci-fi');
      expect(
        memory.facts[2].content,
        'Rewatched the same thriller three times.',
      );
      expect(memory.summaries, [
        'Prefers high-energy action films.',
        'Enjoys sci-fi when it is fast paced.',
      ]);
    });

    test('supports existing flat memory payloads', () {
      final memory = ProfileMemoryData.fromJson({
        'facts': [
          {
            'id': 'flat-fact-1',
            'content': 'Likes cozy mysteries.',
            'sensitivity': 'normal',
          },
        ],
        'summaries': ['Keeps a small watchlist.'],
      });

      expect(memory.facts, hasLength(1));
      expect(memory.facts.single.content, 'Likes cozy mysteries.');
      expect(memory.summaries, ['Keeps a small watchlist.']);
    });
  });
}
