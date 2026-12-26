import 'dart:io';

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:aegis_desktop/core/journey.dart';
import 'package:aegis_desktop/core/backend/controller.dart';
import 'package:aegis_desktop/dev/fixture_client.dart';
import 'package:aegis_desktop/features/overview/overview_page.dart';

void main() {
  testWidgets('turn on filtering needs consent and sends one command', (
    tester,
  ) async {
    final calls = <Object?>[];
    const channel = MethodChannel('aegis/backend_v1');
    tester.binding.defaultBinaryMessenger.setMockMethodCallHandler(channel, (
      call,
    ) async {
      calls.add((call.arguments as Map)['arguments']);
      return 0;
    });
    addTearDown(
      () => tester.binding.defaultBinaryMessenger.setMockMethodCallHandler(
        channel,
        null,
      ),
    );
    tester.view.devicePixelRatio = 1;
    tester.view.physicalSize = const Size(1280, 900);
    addTearDown(tester.view.reset);
    final controller = BackendController(FixtureClient());
    addTearDown(controller.dispose);
    await controller.refresh();
    await tester.pumpWidget(
      MaterialApp(
        home: Scaffold(
          body: SingleChildScrollView(
            child: OverviewPage(
              journey: Journey(null),
              openUrge: () {},
              controller: controller,
              openProtection: () {},
              openHealth: () {},
            ),
          ),
        ),
      ),
    );
    await tester.pumpAndSettle();

    final button = find.text('Turn on filtering');
    expect(button, findsOneWidget);
    await tester.tap(button);
    await tester.pumpAndSettle();
    await tester.tap(find.text('Cancel'));
    await tester.pumpAndSettle();
    expect(calls, isEmpty);

    await tester.tap(button);
    await tester.pumpAndSettle();
    await tester.tap(find.widgetWithText(FilledButton, 'Turn on'));
    await tester.pumpAndSettle();
    expect(calls, [
      ['--yes', 'network', 'activate', '--resume-on-restart'],
    ]);
  }, skip: !Platform.isWindows); // Uses the Windows approval prompt.
}
