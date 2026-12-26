import 'package:flutter/services.dart';

abstract interface class DesktopLifecycle {
  bool get supported;
  Future<bool> startupEnabled();
  Future<void> setStartupEnabled(bool value);
  Future<void> setTrayVisible(bool value);
  Future<void> showNotification(String title, String body);
  void setExitHandler(Future<void> Function()? handler);
}

class MethodChannelDesktopLifecycle implements DesktopLifecycle {
  MethodChannelDesktopLifecycle({MethodChannel? channel})
    : _channel = channel ?? const MethodChannel('aegis/desktop_v1');

  final MethodChannel _channel;
  Future<void> Function()? _exitHandler;

  void _installHandler() {
    _channel.setMethodCallHandler((call) async {
      if (call.method == 'exitRequested') await _exitHandler?.call();
    });
  }

  @override
  bool get supported => true;

  @override
  Future<bool> startupEnabled() async =>
      await _channel.invokeMethod<bool>('getStartupEnabled') ?? false;

  @override
  Future<void> setStartupEnabled(bool value) =>
      _channel.invokeMethod<void>('setStartupEnabled', {'enabled': value});

  @override
  Future<void> setTrayVisible(bool value) =>
      _channel.invokeMethod<void>('setTrayVisible', {'visible': value});

  @override
  Future<void> showNotification(String title, String body) => _channel
      .invokeMethod<void>('showNotification', {'title': title, 'body': body});

  @override
  void setExitHandler(Future<void> Function()? handler) {
    _exitHandler = handler;
    _installHandler();
  }
}

class UnavailableDesktopLifecycle implements DesktopLifecycle {
  const UnavailableDesktopLifecycle();

  @override
  bool get supported => false;

  Never _unsupported() =>
      throw UnsupportedError('Windows desktop integration is unavailable.');

  @override
  Future<bool> startupEnabled() async => false;

  @override
  Future<void> setStartupEnabled(bool value) async => _unsupported();

  @override
  Future<void> setTrayVisible(bool value) async => _unsupported();

  @override
  Future<void> showNotification(String title, String body) async =>
      _unsupported();

  @override
  void setExitHandler(Future<void> Function()? handler) {}
}
