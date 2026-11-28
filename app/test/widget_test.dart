import 'package:material_ui/material_ui.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:milo/app/app.dart';
import 'package:milo/app/theme/colors.dart';

void main() {
  testWidgets('Milo opens instance entry at large text scale', (tester) async {
    tester.view.devicePixelRatio = 1;
    tester.view.physicalSize = const Size(320, 540);
    tester.platformDispatcher.textScaleFactorTestValue = 2;
    addTearDown(tester.view.resetDevicePixelRatio);
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.platformDispatcher.clearTextScaleFactorTestValue);

    await tester.pumpWidget(const ProviderScope(child: MiloApp()));
    await tester.pumpAndSettle();

    final input = find.byType(TextField);
    expect(find.text('Your Milo instance'), findsOneWidget);
    expect(find.text('Instance URL'), findsOneWidget);
    expect(
      Theme.of(tester.element(input)).colorScheme.primary,
      MiloColors.primary,
    );

    tester.view.viewInsets = const FakeViewPadding(bottom: 260);
    addTearDown(tester.view.resetViewInsets);
    await tester.pumpAndSettle();
    await tester.ensureVisible(input);
    await tester.enterText(input, 'https://milo.example');
    await tester.pumpAndSettle();

    expect(find.text('https://milo.example'), findsOneWidget);
    expect(tester.takeException(), isNull);
  });
}
