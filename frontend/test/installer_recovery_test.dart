import 'dart:ui';

import 'package:aegis_desktop/installer/installer_app.dart';
import 'package:flutter_test/flutter_test.dart';

void main() {
  testWidgets('duplicate setup offers only closing this window', (
    tester,
  ) async {
    tester.view.physicalSize = const Size(880, 620);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    await tester.pumpWidget(
      const InstallerApp(
        initialFrame: InstallerFrameId.f10AlreadyRunning,
        initialAdmin: false,
        disableWindowManager: true,
      ),
    );
    await tester.pumpAndSettle();
    expect(
      find.text('Another Aegis installer is already running'),
      findsOneWidget,
    );
    expect(find.text('Close this window'), findsOneWidget);
    expect(find.text('Continue'), findsNothing);
    expect(tester.takeException(), isNull);
  });
}
