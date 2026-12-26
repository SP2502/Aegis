import 'package:flutter/material.dart';
import 'package:window_manager/window_manager.dart';

import 'installer/uninstaller_app.dart';

Future<void> main() async {
  WidgetsFlutterBinding.ensureInitialized();
  await windowManager.ensureInitialized();

  await windowManager.waitUntilReadyToShow(
    const WindowOptions(
      size: Size(820, 560),
      minimumSize: Size(780, 520),
      center: true,
      title: 'AEGIS Desktop Uninstaller',
      titleBarStyle: TitleBarStyle.hidden,
    ),
    () async {
      await windowManager.show();
      await windowManager.focus();
    },
  );

  runApp(const UninstallerApp());
}
