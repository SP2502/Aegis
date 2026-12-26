
import 'package:aegis_desktop/installer/installer_app.dart';
import 'package:aegis_desktop/installer/installer_service.dart';
import 'package:aegis_desktop/installer/uninstaller_app.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';

Future<void> show(WidgetTester tester, Widget app) async {
  tester.view.physicalSize = const Size(1040, 720);
  tester.view.devicePixelRatio = 1;
  addTearDown(tester.view.resetPhysicalSize);
  addTearDown(tester.view.resetDevicePixelRatio);
  await tester.pumpWidget(app);
  await tester.pumpAndSettle();
}

CommitmentLockData pending(String approvalState, DateTime readyAt) =>
    CommitmentLockData(
      lockType: 'SELF_COMMITMENT',
      armed: true,
      armedAt: '',
      cooldownHours: 2,
      pinHash: '',
      unlockRequested: true,
      unlockReadyAt: readyAt.toUtc().toIso8601String(),
      approvalState: approvalState,
    );

void main() {
  test('DNS failures are not reported as service failures', () {
    expect(
      InstallerService.isNetworkFailure(
        'NETWORK_CONFLICT: Network operation failed; inspect recovery status',
      ),
      isTrue,
    );
    expect(InstallerService.isNetworkFailure('Missing package file'), isFalse);
  });
  testWidgets('an unread commitment is not reported as absent', (tester) async {
    await show(
      tester,
      const UninstallerApp(
        initialFrame: UninstallerFrameId.u01RemoveAegis,
        initialAdmin: false,
        disableWindowManager: true,
      ),
    );
    expect(find.text('NOT CHECKED'), findsOneWidget);
    expect(find.textContaining('No additional commitment'), findsNothing);

    await tester.tap(find.text('Continue'));
    await tester.pumpAndSettle();
    expect(find.text('Windows permission required'), findsOneWidget);
    await tester.tap(find.text('Back'));
    await tester.pumpAndSettle();
    expect(find.text('NOT CHECKED'), findsOneWidget);
    expect(find.text('Ready to remove AEGIS'), findsNothing);
  });

  testWidgets('only the confirmation sentence starts a cooldown', (
    tester,
  ) async {
    await show(
      tester,
      const UninstallerApp(
        initialFrame: UninstallerFrameId.u03StatementConfirmation,
        initialAdmin: true,
        disableWindowManager: true,
      ),
    );
    ElevatedButton button() => tester.widget<ElevatedButton>(
      find.widgetWithText(ElevatedButton, 'Confirm and continue'),
    );
    await tester.enterText(find.byType(TextField), 'aaaaaaaaaaaaaaaa');
    await tester.pump();
    expect(button().onPressed, isNull);
    await tester.enterText(find.byType(TextField), 'i want to remove aegis.');
    await tester.pump();
    expect(button().onPressed, isNotNull);
  });

  testWidgets('partner setup states the real minimum and asks for no name', (
    tester,
  ) async {
    await show(
      tester,
      const InstallerApp(
        initialFrame: InstallerFrameId.i05pPartnerPasscodeSetup,
        initialAdmin: true,
        disableWindowManager: true,
      ),
    );
    expect(find.text('PARTNER PASSCODE (MIN 12 CHARS)'), findsOneWidget);
    expect(find.byType(TextField), findsNWidgets(2));
  });

  test('the service verdict outranks this PC clock', () {
    final past = DateTime.now().subtract(const Duration(minutes: 1));
    expect(pending('WAITING', past).isWaiting, isTrue);
    expect(pending('WAITING', past).approvalAvailable, isFalse);
    final future = DateTime.now().add(const Duration(hours: 1));
    expect(pending('READY', future).approvalAvailable, isTrue);
    expect(pending('UNAVAILABLE', past).approvalAvailable, isFalse);
  });
}
