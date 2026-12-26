import 'package:flutter/material.dart';
import 'package:window_manager/window_manager.dart';
import '../app/shell.dart';
import '../core/backend/controller.dart';
import '../features/settings/preferences.dart';
import 'fixture_client.dart';

Future<void> main() async {
  WidgetsFlutterBinding.ensureInitialized();
  await windowManager.ensureInitialized();
  await windowManager.waitUntilReadyToShow(
    const WindowOptions(
      size: Size(1280, 800),
      minimumSize: Size(1024, 700),
      title: 'AEGIS DEVELOPMENT FIXTURE',
      titleBarStyle: TitleBarStyle.hidden,
    ),
    () async {
      await windowManager.show();
    },
  );
  final controller = BackendController(FixtureClient(), fixtureMode: true);
  runApp(AegisApp(controller: controller, preferences: Preferences(null)));
  controller.start();
}
