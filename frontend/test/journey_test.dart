import 'package:aegis_desktop/app/shell.dart';
import 'package:aegis_desktop/core/backend/controller.dart';
import 'package:aegis_desktop/core/backend/models.dart';
import 'package:aegis_desktop/core/backend/protection_state.dart';
import 'package:aegis_desktop/core/journey.dart';
import 'package:aegis_desktop/core/protocol/protocol.dart';
import 'package:aegis_desktop/dev/fixture_client.dart';
import 'package:aegis_desktop/features/settings/preferences.dart';
import 'package:aegis_desktop/features/urge/urge_page.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:shared_preferences/shared_preferences.dart';

import 'widgets_test.dart' show launch, openPage;

class _LockedService extends FixtureClient {
  _LockedService() : super(locked: true);
  final sent = <(String, Json)>[];

  @override
  Future<Object?> call(String op, [Json payload = const {}]) async {
    if (op == 'rules.add' || op == 'rules.delete') {
      sent.add((op, payload));
      return {'policy_version': 2, 'committed': true};
    }
    return super.call(op, payload);
  }
}

void main() {
  Future<SharedPreferences> storage([
    Map<String, Object> values = const {},
  ]) async {
    SharedPreferences.setMockInitialValues(values);
    return SharedPreferences.getInstance();
  }

  test('days count calendar days and survive a restart', () async {
    var now = DateTime(2026, 12, 26, 23, 50);
    final store = await storage();
    final journey = Journey(store, now: () => now);
    expect(journey.day, 0);
    await journey.begin();
    expect(journey.day, 1);
    now = DateTime(2026, 12, 27, 0, 5);
    expect(journey.day, 2);
    now = DateTime(2027, 4, 26);
    expect(Journey(store, now: () => now).day, 122);
    now = DateTime(2026, 12, 1);
    expect(journey.day, 1, reason: 'a clock set back must not go negative');
  });

  test('a slip restarts the days but keeps what was earned', () async {
    var now = DateTime(2026, 12, 1);
    final store = await storage();
    final journey = Journey(store, now: () => now);
    await journey.begin();
    await journey.urgePassed();
    now = DateTime(2026, 12, 11);
    await journey.slipped();
    expect((journey.day, journey.beaten, journey.longest), (1, 1, 10));
    now = DateTime(2026, 12, 13);
    await journey.slipped();
    expect(journey.longest, 10);
    expect(Journey(store, now: () => now).longest, 10);
  });

  test('squares tell the truth about each day', () async {
    var now = DateTime(2026, 12, 1, 9);
    final store = await storage();
    final journey = Journey(store, now: () => now);
    await journey.begin();
    now = DateTime(2026, 12, 4, 23);
    await journey.urgePassed(Feeling.bored);
    await journey.urgePassed();
    now = DateTime(2026, 12, 6, 1);
    await journey.slipped(Feeling.tired);
    now = DateTime(2026, 12, 8, 9);
    final again = Journey(store, now: () => now);
    for (final j in [journey, again]) {
      expect(
        [for (var d = 30; d <= 39; d++) j.markOf(DateTime(2026, 11, d))],
        [
          DayMark.untracked,
          for (var d = 1; d <= 5; d++) DayMark.clean,
          DayMark.slip,
          DayMark.clean,
          DayMark.today,
          DayMark.future,
        ],
      );
      expect(j.beatenOn(DateTime(2026, 12, 4)), 2);
      expect((j.finished, j.best, j.nextMilestone), (2, 5, 3));
    }
    expect(again.events.last.feeling, Feeling.tired);
  });

  test('a pattern needs enough urges and a clear majority', () async {
    var now = DateTime(2026, 12, 1, 23);
    final journey = Journey(await storage(), now: () => now);
    for (var i = 0; i < 4; i++) {
      await journey.urgePassed(Feeling.lonely);
    }
    expect(journey.pattern, isNull, reason: 'four is too few');
    await journey.slipped(Feeling.lonely);
    expect(
      journey.pattern,
      'Most of your urges come late at night, when you’re lonely.',
    );
    now = DateTime(2026, 12, 2, 9);
    for (var i = 0; i < 5; i++) {
      await journey.urgePassed(Feeling.bored);
    }
    expect(journey.pattern, isNull, reason: 'an even split says nothing');
  });

  test('damaged history starts empty instead of breaking the app', () async {
    for (final bad in ['{', '[1,{"at":"x"}]', '{"a":1}']) {
      final journey = Journey(
        await storage({'journey_reason': 'Mine', 'journey_events': bad}),
      );
      expect(journey.events, isEmpty);
      expect(journey.reason, 'Mine');
    }
  });

  test('resetting preferences keeps the days and the reason', () async {
    final store = await storage({'appearance': 'dark'});
    final journey = Journey(store);
    await journey.begin();
    await journey.setReason('  My family  ');
    await Preferences(store).clear();
    expect(store.getString('appearance'), isNull);
    final again = Journey(store);
    expect((again.reason, again.started), ('My family', true));
  });

  test('the headline never claims more than is really blocked', () {
    ProtectionView of({
      bool adult = true,
      bool list = true,
      bool safe = true,
    }) => ProtectionView.of(
      BackendSnapshot(
        connected: true,
        network: {'verified': true},
        dataset: {'available': list, 'signature_verified': list},
        safeSearch: {'policy_enabled': safe},
        categories: {
          'settings': {
            'adult': adult,
            'gambling': true,
            'malware': true,
            'phishing': true,
          },
          'policy_version': 1,
        },
      ),
    );
    expect(of().isOn, isTrue);
    expect(of(adult: false).isOn, isFalse);
    expect(of(list: false).isOn, isFalse);
    expect(of(safe: false).detail, contains('can still show explicit'));
  });

  testWidgets('ten minutes count down, and passing one is remembered', (
    tester,
  ) async {
    tester.view.devicePixelRatio = 1;
    tester.view.physicalSize = const Size(1280, 900);
    addTearDown(tester.view.reset);
    final journey = Journey(null);
    await journey.setReason('My family');
    final controller = BackendController(FixtureClient(), fixtureMode: true);
    addTearDown(controller.dispose);
    await controller.refresh();
    await tester.pumpWidget(
      MaterialApp(
        home: Scaffold(
          body: SingleChildScrollView(
            child: UrgePage(controller: controller, journey: journey),
          ),
        ),
      ),
    );
    await tester.tap(find.text('Start ten minutes'));
    await tester.pump(const Duration(seconds: 1));
    expect(find.text('9:59'), findsOneWidget);
    expect(find.text('“My family”'), findsOneWidget);
    await tester.pump(const Duration(seconds: 60));
    for (var i = 0; i < 600; i++) {
      await tester.pump(const Duration(seconds: 1));
    }
    expect(find.text('It passed.'), findsOneWidget);
    expect(journey.beaten, 1);
    await tester.pumpAndSettle();
    expect(tester.takeException(), isNull);
  });

  testWidgets('the main page leads to help, and slipping is not a dead end', (
    tester,
  ) async {
    await launch(tester, fixture: _On());
    await tester.tap(find.text('Start day one'));
    await tester.pumpAndSettle();
    expect(find.text('Day 1'), findsOneWidget);
    await tester.tap(find.text('I’m having an urge'));
    await tester.pump(const Duration(seconds: 1));
    await tester.pump(const Duration(seconds: 1));
    expect(find.text('It passed'), findsOneWidget, reason: 'starts at once');
    await tester.tap(find.text('I slipped'));
    await tester.pumpAndSettle();
    expect(find.text('Start again from here.'), findsOneWidget);
    expect(find.text('Block it'), findsOneWidget);
  });

  testWidgets('help changes with the feeling, and it is remembered', (
    tester,
  ) async {
    await launch(tester, fixture: _On());
    await openPage(tester, Destination.urge);
    await tester.tap(find.text('Start ten minutes'));
    await tester.pump(const Duration(seconds: 1));
    await tester.tap(find.text('Lonely'));
    await tester.pump(const Duration(seconds: 1));
    expect(find.textContaining('You want a person'), findsOneWidget);
    await tester.tap(find.text('It passed'));
    await tester.pumpAndSettle();
    await openPage(tester, Destination.progress);
    await tester.tap(find.text('Start counting my days'));
    await tester.pumpAndSettle();
    expect(find.text('Today is day one'), findsOneWidget);
    expect(find.textContaining('your first full day'), findsOneWidget);
    expect(find.byTooltip(RegExp('Today, one urge beaten')), findsOneWidget);
    expect(tester.takeException(), isNull);
  });

  testWidgets('a lock still lets you block more, and only that', (
    tester,
  ) async {
    final service = _LockedService();
    final c = await launch(tester, fixture: service);
    await openPage(tester, Destination.urge);
    await tester.enterText(
      find.byType(TextField),
      'https://tempting.example/x',
    );
    await tester.tap(find.text('Block it'));
    await tester.pumpAndSettle();
    expect(service.sent.single.$1, 'rules.add');
    expect(service.sent.single.$2['domain'], 'tempting.example');
    expect(service.sent.single.$2['action'], 'BLOCK');
    for (final (op, payload) in [
      (
        'rules.add',
        <String, dynamic>{'domain': 'a.example', 'action': 'ALLOW'},
      ),
      ('rules.delete', <String, dynamic>{'domain': 'tempting.example'}),
      ('safesearch.configure', <String, dynamic>{'enabled': false}),
    ]) {
      await expectLater(
        c.mutate(op, payload),
        throwsA(
          isA<BackendException>().having(
            (e) => e.code,
            'code',
            'POLICY_LOCKED',
          ),
        ),
      );
    }
    expect(service.sent, hasLength(1));
  });
}

class _On extends FixtureClient {
  @override
  Future<Object?> call(String op, [Json payload = const {}]) async {
    if (op == 'network.getStatus') {
      return {
        'state': 'PARTIAL',
        'verified': true,
        'system_dns_configured': true,
        'recovery_required': false,
      };
    }
    return super.call(op, payload);
  }
}
