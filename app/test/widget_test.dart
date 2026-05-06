import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:milo/app/app.dart';

void main() {
  testWidgets('MiloApp builds', (WidgetTester tester) async {
    await tester.pumpWidget(const ProviderScope(child: MiloApp()));
    expect(find.byType(MiloApp), findsOneWidget);
  });
}
