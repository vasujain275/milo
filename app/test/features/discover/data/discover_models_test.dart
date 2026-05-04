import 'package:flutter_test/flutter_test.dart';
import 'package:milo/features/discover/data/discover_models.dart';

void main() {
  group('Discover models', () {
    test('parses feed payloads and nested recommendation context', () {
      final generatedAt = DateTime.utc(2026, 5, 4, 10, 30);
      final expiresAt = DateTime.utc(2026, 5, 4, 12, 0);

      final feed = DiscoverFeed.fromJson({
        'feed_id': 'discover-feed-1',
        'feed_version': 'v3',
        'generated_at': generatedAt.toIso8601String(),
        'expires_at': expiresAt.toIso8601String(),
        'is_stale': true,
        'sections': [
          {
            'section_id': 'section-1',
            'section_type': 'recommended',
            'title': 'Because you watched',
            'narration': 'Hand-picked based on recent activity.',
            'cards': [
              {
                'unified_title_id': 'title-1',
                'title_type': 'anime',
                'canonical_name': 'Skybound Echo',
                'poster_url': 'https://example.com/poster.png',
                'year': 2024,
                'short_rationale': 'Strong overlap with your interests.',
                'matched_signals': ['space', 'teamwork'],
                'available_actions': ['add_to_watchlist', 'hide'],
                'narration': 'Recommended because it keeps the momentum going.',
              },
            ],
          },
        ],
      });

      expect(feed.feedId, 'discover-feed-1');
      expect(feed.feedVersion, 'v3');
      expect(feed.generatedAt, generatedAt);
      expect(feed.expiresAt, expiresAt);
      expect(feed.isStale, isTrue);
      expect(feed.sections, hasLength(1));

      final section = feed.sections.single;
      expect(section.sectionId, 'section-1');
      expect(section.sectionType, 'recommended');
      expect(section.title, 'Because you watched');
      expect(section.narration, 'Hand-picked based on recent activity.');
      expect(section.cards, hasLength(1));

      final card = section.cards.single;
      expect(card.unifiedTitleId, 'title-1');
      expect(card.titleType, 'anime');
      expect(card.canonicalName, 'Skybound Echo');
      expect(card.posterUrl, 'https://example.com/poster.png');
      expect(card.year, 2024);
      expect(card.shortRationale, 'Strong overlap with your interests.');
      expect(card.matchedSignals, ['space', 'teamwork']);
      expect(card.availableActions, ['add_to_watchlist', 'hide']);
      expect(card.recommendationContext, isNotNull);
      expect(
        card.recommendationContext!.rationale,
        'Strong overlap with your interests.',
      );
      expect(card.recommendationContext!.matchedSignals, ['space', 'teamwork']);
      expect(
        card.recommendationContext!.sectionNarration,
        'Recommended because it keeps the momentum going.',
      );
    });

    test('removeTitle prunes matching cards and drops empty sections', () {
      final feed = DiscoverFeed(
        feedId: 'discover-feed-2',
        feedVersion: 'v1',
        generatedAt: null,
        expiresAt: null,
        isStale: false,
        sections: [
          DiscoverSection(
            sectionId: 'section-keep',
            sectionType: 'mixed',
            title: 'Keep',
            narration: 'Keep this section.',
            cards: const [
              DiscoverCard(
                unifiedTitleId: 'title-keep',
                titleType: 'film',
                canonicalName: 'Keep Me',
                posterUrl: null,
                year: null,
                shortRationale: 'A control card.',
                matchedSignals: ['signal-a'],
                availableActions: ['more_like_this'],
              ),
              DiscoverCard(
                unifiedTitleId: 'title-remove',
                titleType: 'film',
                canonicalName: 'Remove Me',
                posterUrl: null,
                year: null,
                shortRationale: 'Should be removed.',
                matchedSignals: ['signal-b'],
                availableActions: ['less_like_this'],
              ),
            ],
          ),
          DiscoverSection(
            sectionId: 'section-drop',
            sectionType: 'mixed',
            title: 'Drop',
            narration: 'Remove this entire section.',
            cards: const [
              DiscoverCard(
                unifiedTitleId: 'title-remove',
                titleType: 'film',
                canonicalName: 'Remove Me Too',
                posterUrl: null,
                year: null,
                shortRationale: 'Also removed.',
                matchedSignals: ['signal-c'],
                availableActions: ['hide'],
              ),
            ],
          ),
        ],
      );

      final pruned = feed.removeTitle('title-remove');

      expect(pruned.feedId, feed.feedId);
      expect(pruned.feedVersion, feed.feedVersion);
      expect(pruned.isStale, feed.isStale);
      expect(pruned.sections, hasLength(1));
      expect(pruned.sections.single.sectionId, 'section-keep');
      expect(pruned.sections.single.cards, hasLength(1));
      expect(pruned.sections.single.cards.single.unifiedTitleId, 'title-keep');
      expect(feed.sections.first.cards, hasLength(2));
      expect(feed.sections.last.cards, hasLength(1));
    });

    test('serializes action requests and parses action responses', () {
      final request = DiscoverActionRequest(
        actionType: DiscoverActionTypes.addToWatchlist,
        unifiedTitleId: 'title-1',
        feedId: 'discover-feed-1',
        sectionId: 'section-1',
      );

      expect(request.toJson(), {
        'action_type': 'add_to_watchlist',
        'unified_title_id': 'title-1',
        'feed_id': 'discover-feed-1',
        'section_id': 'section-1',
      });

      final createdAt = DateTime.utc(2026, 5, 4, 11, 0);
      final expiresAt = DateTime.utc(2026, 5, 4, 12, 0);
      final response = DiscoverActionResponse.fromJson({
        'action_id': 'action-1',
        'action_type': 'add_to_watchlist',
        'unified_title_id': 'title-1',
        'feed_id': 'discover-feed-1',
        'section_id': 'section-1',
        'created_at': createdAt.toIso8601String(),
        'persisted': true,
        'expires_at': expiresAt.toIso8601String(),
      });

      expect(response.actionId, 'action-1');
      expect(response.actionType, 'add_to_watchlist');
      expect(response.unifiedTitleId, 'title-1');
      expect(response.feedId, 'discover-feed-1');
      expect(response.sectionId, 'section-1');
      expect(response.createdAt, createdAt);
      expect(response.persisted, isTrue);
      expect(response.expiresAt, expiresAt);
    });
  });
}
