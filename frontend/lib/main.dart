import 'dart:io';

import 'package:flutter/material.dart';
import 'package:screen_retriever/screen_retriever.dart';
import 'package:shared_preferences/shared_preferences.dart';
import 'package:window_manager/window_manager.dart';

import 'app/shell.dart';
import 'core/backend/client.dart';
import 'core/backend/controller.dart';
import 'core/platform/desktop_lifecycle.dart';
import 'core/transport/guard_lab_transport.dart';
import 'core/transport/transport.dart';
import 'features/settings/preferences.dart';
import 'installer/installer_app.dart';
import 'installer/uninstaller_app.dart';

Future<void> main(List<String> args) async {
  WidgetsFlutterBinding.ensureInitialized();
  await windowManager.ensureInitialized();

  final exeName = Uri.file(
    Platform.resolvedExecutable,
    windows: Platform.isWindows,
  ).pathSegments.last.toLowerCase();
  final isUninstaller =
      exeName == 'aegisuninstaller.exe' || args.contains('--uninstaller');
  final isInstaller =
      !isUninstaller &&
      (exeName == 'aegisinstaller.exe' || args.contains('--installer'));
  final guardLab = exeName == 'aegisdev.exe' || args.contains('--guard-lab');

  if (isInstaller) {
    final alreadyOpen = args.contains('--setup-already-open');
    await windowManager.waitUntilReadyToShow(
      WindowOptions(
        size: const Size(880, 620),
        minimumSize: const Size(840, 580),
        center: true,
        title: alreadyOpen ? 'AEGIS Setup Already Open' : 'AEGIS Desktop Setup',
        titleBarStyle: TitleBarStyle.hidden,
      ),
      () async {
        await windowManager.show();
        await windowManager.focus();
      },
    );
    runApp(
      InstallerApp(
        initialFrame: alreadyOpen ? InstallerFrameId.f10AlreadyRunning : null,
        initialAdmin: alreadyOpen ? false : null,
      ),
    );
    return;
  }

  if (isUninstaller) {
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
    return;
  }

  // Standard AEGIS Desktop Control Surface
  SharedPreferences? store;
  try {
    if (!guardLab) store = await SharedPreferences.getInstance();
  } catch (_) {
    /* Frontend preferences remain in-memory if storage is unavailable. */
  }
  final preferences = Preferences(store);
  final savedWindow = preferences.savedWindowState;

  // Live entry point has no fixture imports or automatic fallback to synthetic data.
  const unixPath = String.fromEnvironment('AEGIS_DEV_SOCKET');
  final BackendTransport transport = guardLab
      ? GuardLabTransport()
      : Platform.isWindows
      ? WindowsPipeTransport()
      : unixPath.isNotEmpty
      ? UnixSocketTransport(unixPath)
      : UnavailableTransport();
  final controller = BackendController(
    RpcClient(transport, guardLab: guardLab),
    guardLab: guardLab,
  );
  runApp(
    AegisApp(
      controller: controller,
      preferences: preferences,
      desktopLifecycle: Platform.isWindows && !guardLab
          ? MethodChannelDesktopLifecycle()
          : const UnavailableDesktopLifecycle(),
    ),
  );
  controller.start();

  await windowManager.waitUntilReadyToShow(
    WindowOptions(
      size: savedWindow?.size ?? const Size(1280, 800),
      minimumSize: const Size(1024, 700),
      center: savedWindow == null,
      backgroundColor: const Color(0xFF0A0B0E),
      title: guardLab ? 'AEGIS Test Mode' : 'AEGIS',
      titleBarStyle: TitleBarStyle.hidden,
      fullScreen: false,
    ),
    () async {
      try {
        await windowManager.setMaximizable(false);
        await windowManager.setFullScreen(false);
        if (savedWindow != null) {
          final displays = await screenRetriever.getAllDisplays();
          final candidate = savedWindow.position & savedWindow.size;
          final visible = displays.any((display) {
            final origin = display.visiblePosition ?? Offset.zero;
            final size = display.visibleSize ?? display.size;
            return (origin & size).intersect(candidate).size.longestSide >= 64;
          });
          if (visible) {
            await windowManager.setPosition(savedWindow.position);
          } else {
            await windowManager.setAlignment(Alignment.center);
          }
        }
      } catch (_) {
        // Corrupt or stale geometry must never make the frontend unreachable.
        await windowManager.setSize(const Size(1280, 800));
        await windowManager.setAlignment(Alignment.center);
      }
      await windowManager.show();
      await windowManager.focus();
    },
  );
}
