import 'package:flutter/material.dart';
import 'package:shared_preferences/shared_preferences.dart';

import '../../core/journey.dart';

@immutable
class SavedWindowState {
  const SavedWindowState({
    required this.position,
    required this.size,
    required this.maximized,
  });

  final Offset position;
  final Size size;
  final bool maximized;
}

/// Only frontend preferences are stored here. No rules, credentials or protection state.
class Preferences extends ChangeNotifier {
  Preferences(this.store) {
    String? saved;
    try {
      saved = store?.getString('appearance');
    } catch (_) {
      saved = null;
    }
    mode = ThemeMode.values.firstWhere(
      (m) => m.name == saved,
      orElse: () => ThemeMode.system,
    );
    trayEnabled = _readBool('tray_enabled', false);
    closeToTray = trayEnabled && _readBool('close_to_tray', false);
    notificationsEnabled = _readBool('notifications_enabled', false);
    rememberWindowState = _readBool('remember_window_state', true);
  }
  final SharedPreferences? store;
  ThemeMode mode = ThemeMode.system;
  bool trayEnabled = false;
  bool closeToTray = false;
  bool notificationsEnabled = false;
  bool rememberWindowState = true;

  SavedWindowState? get savedWindowState {
    if (!rememberWindowState) return null;
    double? x;
    double? y;
    double? width;
    double? height;
    bool maximized;
    try {
      x = store?.getDouble('window_x');
      y = store?.getDouble('window_y');
      width = store?.getDouble('window_width');
      height = store?.getDouble('window_height');
      maximized = store?.getBool('window_maximized') ?? false;
    } catch (_) {
      return null;
    }
    if (x == null ||
        y == null ||
        width == null ||
        height == null ||
        !x.isFinite ||
        !y.isFinite ||
        !width.isFinite ||
        !height.isFinite ||
        width < 1024 ||
        height < 700 ||
        width > 7680 ||
        height > 4320) {
      return null;
    }
    return SavedWindowState(
      position: Offset(x, y),
      size: Size(width, height),
      maximized: maximized,
    );
  }

  Future<void> setMode(ThemeMode value) async {
    await _writeString('appearance', value.name);
    mode = value;
    notifyListeners();
  }

  Future<void> setTrayEnabled(bool value) async {
    await _writeBool('tray_enabled', value);
    trayEnabled = value;
    if (!value && closeToTray) {
      await _writeBool('close_to_tray', false);
      closeToTray = false;
    }
    notifyListeners();
  }

  Future<void> setCloseToTray(bool value) async {
    await _writeBool('close_to_tray', value);
    closeToTray = value;
    notifyListeners();
  }

  Future<void> setNotificationsEnabled(bool value) async {
    await _writeBool('notifications_enabled', value);
    notificationsEnabled = value;
    notifyListeners();
  }

  Future<void> setRememberWindowState(bool value) async {
    await _writeBool('remember_window_state', value);
    rememberWindowState = value;
    if (!value) await clearWindowState();
    notifyListeners();
  }

  Future<void> saveWindowState(SavedWindowState value) async {
    if (!rememberWindowState) return;
    final target = store;
    if (target == null) return;
    final writes = await Future.wait([
      target.setDouble('window_x', value.position.dx),
      target.setDouble('window_y', value.position.dy),
      target.setDouble('window_width', value.size.width),
      target.setDouble('window_height', value.size.height),
      target.setBool('window_maximized', value.maximized),
    ]);
    if (writes.any((ok) => !ok)) {
      throw StateError('Window state could not be saved.');
    }
  }

  Future<void> clearWindowState() async {
    final target = store;
    if (target == null) return;
    for (final key in const [
      'window_x',
      'window_y',
      'window_width',
      'window_height',
      'window_maximized',
    ]) {
      if (!await target.remove(key)) {
        throw StateError('Saved window state could not be cleared.');
      }
    }
  }

  Future<void> clear() async {
    final target = store;
    // Resetting how the window looks must not erase someone's days.
    for (final key in target?.getKeys().toList() ?? const <String>[]) {
      if (!key.startsWith(Journey.prefix)) await target!.remove(key);
    }
    mode = ThemeMode.system;
    trayEnabled = false;
    closeToTray = false;
    notificationsEnabled = false;
    rememberWindowState = true;
    notifyListeners();
  }

  Future<void> _writeBool(String key, bool value) async {
    final target = store;
    if (target != null && !await target.setBool(key, value)) {
      throw StateError('Preference could not be saved.');
    }
  }

  Future<void> _writeString(String key, String value) async {
    final target = store;
    if (target != null && !await target.setString(key, value)) {
      throw StateError('Preference could not be saved.');
    }
  }

  bool _readBool(String key, bool fallback) {
    try {
      return store?.getBool(key) ?? fallback;
    } catch (_) {
      return fallback;
    }
  }
}
