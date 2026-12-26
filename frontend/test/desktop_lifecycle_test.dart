import 'package:aegis_desktop/design/components.dart';
import 'package:aegis_desktop/core/backend/controller.dart';
import 'package:aegis_desktop/core/platform/desktop_lifecycle.dart';
import 'package:aegis_desktop/dev/fixture_client.dart';
import 'package:aegis_desktop/features/settings/preferences.dart';
import 'package:aegis_desktop/features/settings/settings_page.dart';
import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:shared_preferences/shared_preferences.dart';

class FakeDesktopLifecycle implements DesktopLifecycle {
  bool startup = false;
  bool tray = false;
  int startupWrites = 0;
  int trayWrites = 0;
  Future<void> Function()? exitHandler;

  @override
  bool get supported => true;

  @override
  Future<bool> startupEnabled() async => startup;

  @override
  Future<void> setStartupEnabled(bool value) async {
    startup = value;
    startupWrites++;
  }

  @override
  Future<void> setTrayVisible(bool value) async {
    tray = value;
    trayWrites++;
  }

  @override
  Future<void> showNotification(String title, String body) async {}

  @override
  void setExitHandler(Future<void> Function()? handler) {
    exitHandler = handler;
  }
}

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  test('method channel uses the frozen desktop adapter contract', () async {
    const channel = MethodChannel('test/aegis_desktop');
    final calls = <MethodCall>[];
    TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger
        .setMockMethodCallHandler(channel, (call) async {
          calls.add(call);
          if (call.method == 'getStartupEnabled') return true;
          return null;
        });
    addTearDown(
      () => TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger
          .setMockMethodCallHandler(channel, null),
    );
    final lifecycle = MethodChannelDesktopLifecycle(channel: channel);

    expect(await lifecycle.startupEnabled(), isTrue);
    await lifecycle.setStartupEnabled(false);
    await lifecycle.setTrayVisible(true);
    await lifecycle.showNotification('Title', 'Body');

    expect(calls.map((call) => call.method), [
      'getStartupEnabled',
      'setStartupEnabled',
      'setTrayVisible',
      'showNotification',
    ]);
    expect(calls[1].arguments, {'enabled': false});
    expect(calls[2].arguments, {'visible': true});
    expect(calls[3].arguments, {'title': 'Title', 'body': 'Body'});
  });

  test('desktop preferences default to safe opt-in behavior', () async {
    SharedPreferences.setMockInitialValues({});
    final preferences = Preferences(await SharedPreferences.getInstance());
    addTearDown(preferences.dispose);

    expect(preferences.trayEnabled, isFalse);
    expect(preferences.closeToTray, isFalse);
    expect(preferences.notificationsEnabled, isFalse);
    expect(preferences.rememberWindowState, isTrue);
  });

  test('corrupt local preference types fail back to safe defaults', () async {
    SharedPreferences.setMockInitialValues({
      'appearance': 7,
      'tray_enabled': 'yes',
      'close_to_tray': true,
      'notifications_enabled': 1,
      'remember_window_state': 'yes',
      'window_width': 'wide',
    });
    final preferences = Preferences(await SharedPreferences.getInstance());
    addTearDown(preferences.dispose);

    expect(preferences.mode, ThemeMode.system);
    expect(preferences.trayEnabled, isFalse);
    expect(preferences.closeToTray, isFalse);
    expect(preferences.notificationsEnabled, isFalse);
    expect(preferences.rememberWindowState, isTrue);
    expect(preferences.savedWindowState, isNull);
  });

  test('window geometry persists, validates and clears locally', () async {
    SharedPreferences.setMockInitialValues({});
    final store = await SharedPreferences.getInstance();
    final preferences = Preferences(store);
    addTearDown(preferences.dispose);

    await preferences.saveWindowState(
      const SavedWindowState(
        position: Offset(24, 40),
        size: Size(1280, 800),
        maximized: true,
      ),
    );
    final restored = preferences.savedWindowState;
    expect(restored?.position, const Offset(24, 40));
    expect(restored?.size, const Size(1280, 800));
    expect(restored?.maximized, isTrue);

    await preferences.setRememberWindowState(false);
    expect(preferences.savedWindowState, isNull);
    expect(store.containsKey('window_width'), isFalse);
  });

  test('disabling tray also disables close-to-tray', () async {
    SharedPreferences.setMockInitialValues({});
    final preferences = Preferences(await SharedPreferences.getInstance());
    addTearDown(preferences.dispose);

    await preferences.setTrayEnabled(true);
    await preferences.setCloseToTray(true);
    await preferences.setTrayEnabled(false);

    expect(preferences.trayEnabled, isFalse);
    expect(preferences.closeToTray, isFalse);
  });

  testWidgets('settings require tray before dependent lifecycle options', (
    tester,
  ) async {
    final lifecycle = FakeDesktopLifecycle();
    final preferences = Preferences(null);
    final controller = BackendController(FixtureClient(), fixtureMode: true);
    addTearDown(preferences.dispose);
    addTearDown(controller.dispose);

    await tester.pumpWidget(
      MaterialApp(
        home: Scaffold(
          body: SingleChildScrollView(
            child: SettingsPage(
              controller: controller,
              preferences: preferences,
              openIntelligence: () {},
              openHealth: () {},
              desktopLifecycle: lifecycle,
              nativeWindow: true,
              exitFrontend: () async {},
            ),
          ),
        ),
      ),
    );
    await tester.pumpAndSettle();

    Switch closeSwitch() => tester.widget<Switch>(
      find.descendant(
        of: find.widgetWithText(
          PolicySwitch,
          'Close window to notification area',
        ),
        matching: find.byType(Switch),
      ),
    );
    expect(closeSwitch().onChanged, isNull);

    await tester.tap(
      find.widgetWithText(PolicySwitch, 'Show notification-area icon'),
    );
    await tester.pumpAndSettle();
    expect(lifecycle.tray, isTrue);
    expect(preferences.trayEnabled, isTrue);
    expect(closeSwitch().onChanged, isNotNull);

    expect(find.text('Start frontend when I sign in'), findsNothing);
    expect(lifecycle.startupWrites, 0);
  });
}
