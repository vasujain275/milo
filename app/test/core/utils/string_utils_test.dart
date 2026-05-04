import 'package:flutter_test/flutter_test.dart';
import 'package:milo/core/utils/string_utils.dart';

void main() {
  group('StringHtmlCleaner.cleanHtml', () {
    test('strips tags, decodes entities, and normalizes whitespace', () {
      const input = '''
        <p>  Hello &amp; <strong>world</strong>
        &nbsp; &#39;Flutter&#39; &quot;rocks&quot;
        &lt;span&gt;escaped&lt;/span&gt;
        </p>
      ''';

      expect(input.cleanHtml(), 'Hello & world \'Flutter\' "rocks" escaped');
    });

    test('trims and collapses plain whitespace', () {
      expect('  spaced   text \n here '.cleanHtml(), 'spaced text here');
    });
  });
}
