import 'package:flutter_test/flutter_test.dart';
import 'package:milo/features/conversation/data/taste_proposal.dart';

void main() {
  test('parses explicit, inferred, and correction proposals', () {
    for (final kind in ['explicit', 'inferred', 'correction']) {
      final proposal = parseTasteProposal({
        'id': 'a81f6010-7691-4b0f-9f9c-efe1bac695a6',
        'kind': kind,
        'scope': 'all',
        'key': 'genre',
        'value': 'mystery',
        'polarity': 'like',
        if (kind == 'correction') 'previous_value': 'drama',
        'expires_at': '2026-12-05T12:00:00Z',
      });

      expect(proposal.kind, kind);
      expect(proposal.value, 'mystery');
      expect(proposal.previousValue, kind == 'correction' ? 'drama' : null);
      expect(proposal.expiresAt, DateTime.utc(2026, 12, 5, 12));
    }
  });

  test('rejects incomplete or unsafe proposal data', () {
    expect(
      () => parseTasteProposal({
        'id': 'bad-id',
        'kind': 'explicit',
        'scope': 'all',
        'key': 'genre',
        'value': 'mystery',
        'polarity': 'like',
        'expires_at': '2026-12-05T12:00:00Z',
      }),
      throwsFormatException,
    );
    expect(
      () => parseTasteProposal({
        'id': 'a81f6010-7691-4b0f-9f9c-efe1bac695a6',
        'kind': 'correction',
        'scope': 'all',
        'key': 'genre',
        'value': 'mystery',
        'polarity': 'like',
        'previous_value': ' ',
        'expires_at': '2026-12-05T12:00:00Z',
      }),
      throwsFormatException,
    );
  });
}
