import 'dart:io';

import 'package:aegis_desktop/core/backend/controller.dart';
import 'package:aegis_desktop/core/backend/models.dart';
import 'package:aegis_desktop/core/protocol/protocol.dart';
import 'package:aegis_desktop/dev/fixture_client.dart';
import 'package:aegis_desktop/features/accountability/accountability_page.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';

class _DesktopSession extends FixtureClient {
  Json guard = {'locked': false};

  @override
  Future<Object?> call(String op, [Json payload = const {}]) async {
    if (op == 'commitment.getStatus') {
      throw const BackendException(
        'PERMISSION_REQUIRED',
        'Run elevated to read detailed Guard status.',
      );
    }
    final value = await super.call(op, payload);
    if (op == 'protection.getCoverage') {
      return {...objectOf(value), 'guard': guard};
    }
    return value;
  }
}

void main() {
  testWidgets(
    'Accountability uses live summaries and action-specific commands',
    (tester) async {
      final session = _DesktopSession();
      final controller = BackendController(session);
      final commands = <List<String>>[];
      addTearDown(controller.dispose);
      await controller.refresh();
      await tester.pumpWidget(
        MaterialApp(
          home: Scaffold(
            body: SingleChildScrollView(
              child: AccountabilityPage(
                controller: controller,
                runAdmin: (args) async => commands.add(args),
              ),
            ),
          ),
        ),
      );

      await tester.tap(find.text('Partner-assisted'));
      await tester.pumpAndSettle();
      await tester.tap(find.text('Lock it'));
      await tester.pumpAndSettle();
      expect(commands, isEmpty);
      await tester.tap(find.text('Continue'));
      await tester.pumpAndSettle();
      expect(commands, [
        ['commitment', 'arm-partner'],
      ]);

      session.guard = {
        'locked': true,
        'cooldown_hours': 2,
        'pending_action': 'DISABLE_SAFESEARCH',
        'approval_state': 'WAITING',
      };
      await controller.refresh();
      await tester.pumpAndSettle();
      expect(find.text('Waiting period in progress'), findsOneWidget);
      expect(find.text('Apply approval'), findsNothing);

      session.guard = {...session.guard, 'approval_state': 'READY'};
      await controller.refresh();
      await tester.pumpAndSettle();
      expect(find.text('Approval ready'), findsOneWidget);
      expect(find.text('Apply approval'), findsOneWidget);
      await tester.tap(find.text('Apply approval'));
      await tester.pumpAndSettle();
      expect(commands, hasLength(1));
      await tester.tap(find.text('Continue'));
      await tester.pumpAndSettle();
      expect(commands.last, ['safesearch', 'disable', '--confirm-approval']);

      session.guard = {
        'locked': true,
        'cooldown_hours': 2,
        'mode_changes': true,
      };
      await controller.refresh();
      await tester.pumpAndSettle();
      final switchToPartner = find.text('Switch to partner-assisted');
      await tester.ensureVisible(switchToPartner);
      await tester.tap(switchToPartner);
      await tester.pumpAndSettle();
      await tester.tap(find.text('Continue'));
      await tester.pumpAndSettle();
      expect(commands.last, ['commitment', 'request', 'switch-to-partner']);

      session.guard = {
        ...session.guard,
        'pending_action': 'SWITCH_TO_PARTNER',
        'approval_state': 'READY',
      };
      await controller.refresh();
      await tester.pumpAndSettle();
      final apply = find.text('Apply approved commitment change');
      await tester.ensureVisible(apply);
      await tester.tap(apply);
      await tester.pumpAndSettle();
      await tester.tap(find.text('Continue'));
      await tester.pumpAndSettle();
      expect(commands.last, ['commitment', 'switch-partner']);

      // The way out without the partner: start, wait, then end the lock.
      Future<void> confirm(String button) async {
        await tester.ensureVisible(find.text(button));
        await tester.tap(find.text(button));
        await tester.pumpAndSettle();
        await tester.tap(find.text('Continue'));
        await tester.pumpAndSettle();
      }

      Future<void> show(Json guard) async {
        session.guard = {'locked': true, 'partner_managed': true, ...guard};
        await controller.refresh();
        await tester.pumpAndSettle();
      }

      await show({});
      expect(find.text('End the lock'), findsNothing);
      await confirm('Start 7-day wait');
      expect(commands.last, ['commitment', 'recover']);
      await show({
        'recovery_state': 'WAITING',
        'recovery_at': '2027-01-02T10:00:00Z',
      });
      expect(find.text('End the lock'), findsNothing);
      await confirm('Cancel the wait');
      expect(commands.last, ['commitment', 'cancel']);
      await show({'recovery_state': 'READY'});
      await confirm('End the lock');
      expect(commands.last, ['commitment', 'turn-off']);
    },
    skip: !Platform.isWindows, // Uses the Windows approval prompt.
  );
}
