import 'dart:io';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:aegis_desktop/app/shell.dart';
import 'package:aegis_desktop/core/backend/controller.dart';
import 'package:aegis_desktop/core/backend/operations.g.dart';
import 'package:aegis_desktop/dev/fixture_client.dart';
import 'package:aegis_desktop/features/settings/preferences.dart';

Future<BackendController> launch(
  WidgetTester tester, {
  Size size = const Size(1280, 800),
  bool locked = false,
  bool connected = true,
  bool dark = false,
  bool safeEnabled = true,
  FixtureClient? fixture,
}) async {
  tester.view.devicePixelRatio = 1;
  tester.view.physicalSize = size;
  addTearDown(tester.view.resetPhysicalSize);
  addTearDown(tester.view.resetDevicePixelRatio);
  final source = fixture ?? FixtureClient(locked: locked, available: connected)
    ..safeEnabled = safeEnabled;
  final c = BackendController(
    source,
    fixtureMode: true,
    now: () => DateTime.utc(2026, 10, 16),
  );
  await c.refresh();
  final prefs = Preferences(null);
  if (dark) await prefs.setMode(ThemeMode.dark);
  addTearDown(c.dispose);
  addTearDown(prefs.dispose);
  await tester.pumpWidget(
    AegisApp(controller: c, preferences: prefs, nativeWindow: false),
  );
  await tester.pumpAndSettle();
  return c;
}

/// Opens a page the way a person would, through Settings where needed.
Future<void> openPage(WidgetTester tester, Destination page) async {
  if (page.behindSettings) {
    await tester.tap(find.text(Destination.settings.label).first);
    await tester.pumpAndSettle();
    await tester.ensureVisible(find.text(page.label).last);
    await tester.pumpAndSettle();
    await tester.tap(find.text(page.label).last);
  } else {
    await tester.tap(find.text(page.label).first);
  }
  await tester.pumpAndSettle();
}

void main() {
  setUpAll(() async {
    final font = FontLoader('Inter')
      ..addFont(
        File(
          'assets/fonts/Inter.ttf',
        ).readAsBytes().then((bytes) => ByteData.sublistView(bytes)),
      );
    await font.load();
    final icons = FontLoader('MaterialIcons')
      ..addFont(
        File(
          'test/assets/MaterialIcons-Regular.otf',
        ).readAsBytes().then((bytes) => ByteData.sublistView(bytes)),
      );
    await icons.load();
  });
  test('release scope covers every route and advertised operation', () {
    final scope = File('../docs/RELEASE_SCOPE_V1.md').readAsStringSync();
    for (final destination in Destination.values) {
      expect(scope, contains(destination.label), reason: destination.name);
    }
    for (final operation in backendOperations) {
      expect(scope, contains('`$operation`'), reason: operation);
    }
  });
  testWidgets('all pages render at desktop size without overflow', (
    tester,
  ) async {
    await launch(tester);
    for (final destination in Destination.values) {
      await openPage(tester, destination);
      expect(tester.takeException(), isNull, reason: destination.name);
    }
  });
  testWidgets('desktop shortcuts navigate and refresh through the shell', (
    tester,
  ) async {
    final c = await launch(tester);
    await tester.sendKeyDownEvent(LogicalKeyboardKey.controlLeft);
    await tester.sendKeyEvent(LogicalKeyboardKey.digit5);
    await tester.sendKeyUpEvent(LogicalKeyboardKey.controlLeft);
    await tester.pumpAndSettle();
    expect(find.text('Safe search').first, findsOneWidget);

    await tester.sendKeyDownEvent(LogicalKeyboardKey.controlLeft);
    await tester.sendKeyEvent(LogicalKeyboardKey.keyR);
    await tester.sendKeyUpEvent(LogicalKeyboardKey.controlLeft);
    await tester.pumpAndSettle();
    expect(c.snapshot.connected, isTrue);
  });
  testWidgets('narrow desktop and dark appearance render without overflow', (
    tester,
  ) async {
    await launch(tester, size: const Size(1024, 700), dark: true);
    for (final name in [
      'Urge help',
      'My progress',
      'Blocked content',
      'Safe search',
      'My websites',
      'My commitment',
      'Settings',
    ]) {
      await tester.tap(find.byTooltip(name).first);
      await tester.pumpAndSettle();
      expect(tester.takeException(), isNull, reason: name);
    }
  });
  testWidgets('disconnected UI never indicates active protection', (
    tester,
  ) async {
    await launch(tester, connected: false);
    expect(find.text('Aegis isn’t responding'), findsOneWidget);
    expect(find.text('Adult content is blocked'), findsNothing);
    expect(
      find.textContaining('does not start or activate protection'),
      findsOneWidget,
    );
  });
  testWidgets('locked category row explains restrictions without mutation', (
    tester,
  ) async {
    final c = await launch(tester, locked: true);
    await tester.tap(find.text('Blocked content').first);
    await tester.pumpAndSettle();
    await tester.tap(find.text('Adult content'));
    await tester.pumpAndSettle();
    expect(
      find.text(
        'Your lock is on. You can ask for this change in My commitment.',
      ),
      findsOneWidget,
    );
    expect(c.snapshot.categories.enabled['adult'], true);
  });
  testWidgets('rule selection shows bulk bar and disable preserves row', (
    tester,
  ) async {
    final c = await launch(tester);
    await tester.tap(find.text('My websites').first);
    await tester.pumpAndSettle();
    await tester.tap(find.byType(Checkbox).at(1));
    await tester.pumpAndSettle();
    expect(find.text('1 rules selected'), findsOneWidget);
    await tester.tap(find.byType(Switch).first);
    await tester.pumpAndSettle();
    expect(c.snapshot.rules.length, 2);
    expect(c.snapshot.rules.first.enabled, false);
    expect(find.text('Undo'), findsOneWidget);
  });
  testWidgets('enabling one SafeSearch provider does not enable the other', (
    tester,
  ) async {
    final c = await launch(tester, safeEnabled: false);
    await tester.tap(find.text('Safe search').first);
    await tester.pumpAndSettle();
    await tester.tap(find.byType(Switch).first);
    await tester.pumpAndSettle();
    expect(c.snapshot.safeSearch.selected, {'google'});
    expect(c.snapshot.safeSearch.enabled, true);
  });
  testWidgets('custom rule dialog rejects URL paths before submission', (
    tester,
  ) async {
    await launch(tester);
    await tester.tap(find.text('My websites').first);
    await tester.pumpAndSettle();
    await tester.tap(find.text('Add rule'));
    await tester.pumpAndSettle();
    await tester.enterText(
      find.byType(TextField).last,
      'https://example.com/path',
    );
    await tester.pumpAndSettle();
    expect(
      find.text('Enter a domain without URLs, paths or spaces.'),
      findsOneWidget,
    );
    final save = tester.widget<FilledButton>(
      find.widgetWithText(FilledButton, 'Save rule'),
    );
    expect(save.onPressed, isNull);
  });
  testWidgets('large rule sets render in bounded pages', (tester) async {
    final fixture = FixtureClient();
    fixture.rules
      ..clear()
      ..addAll([
        for (var i = 0; i < 75; i++)
          {
            'id': 'fixture-$i',
            'domain': 'rule-$i.example',
            'match_scope': 'EXACT',
            'category': 'custom',
            'action': 'BLOCK',
            'enabled': true,
            'source': 'user',
            'revision': 1,
          },
      ]);
    await launch(tester, fixture: fixture);
    await tester.tap(find.text('My websites').first);
    await tester.pumpAndSettle();
    expect(find.text('rule-0.example'), findsOneWidget);
    expect(find.text('rule-50.example'), findsNothing);
    expect(find.textContaining('1–50 of 75'), findsOneWidget);
    final next = find.widgetWithText(TextButton, 'Next');
    await tester.ensureVisible(next);
    await tester.pumpAndSettle();
    await tester.tap(next);
    await tester.pumpAndSettle();
    expect(find.text('rule-0.example'), findsNothing);
    expect(find.text('rule-50.example'), findsOneWidget);
  });
  for (final dark in [false, true]) {
    for (final destination in Destination.values) {
      testWidgets('${destination.name} ${dark ? 'dark' : 'light'} screenshot', (
        tester,
      ) async {
        await launch(tester, dark: dark);
        await openPage(tester, destination);
        await expectLater(
          find.byType(Scaffold).first,
          matchesGoldenFile(
            'goldens/${destination.name}-${dark ? 'dark' : 'light'}.png',
          ),
        );
      }, skip: !Platform.isLinux);
    }
  }
}
