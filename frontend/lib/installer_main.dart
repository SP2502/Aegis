import 'package:flutter/material.dart';
import 'package:window_manager/window_manager.dart';

import 'installer/installer_app.dart';

Future<void> main() async {
  WidgetsFlutterBinding.ensureInitialized();
  await windowManager.ensureInitialized();

  await windowManager.waitUntilReadyToShow(
    const WindowOptions(
      size: Size(880, 620),
      minimumSize: Size(840, 580),
      center: true,
      title: 'AEGIS Desktop Setup',
      titleBarStyle: TitleBarStyle.hidden,
    ),
    () async {
      await windowManager.show();
      await windowManager.focus();
    },
  );

  runApp(const InstallerApp());
}
