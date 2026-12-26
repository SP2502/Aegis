import 'dart:io';

import 'package:flutter/services.dart';

import '../protocol/protocol.dart';

/// Explicit UAC consent for a single existing CLI command, never relaunches the UI.
/// Does not introduce a privileged backend interface or import protected data via files.
class Elevation {
  static const _channel = MethodChannel('aegis/backend_v1');
  static Future<void> run(List<String> args) async {
    if (!Platform.isWindows) {
      throw const BackendException(
        'PERMISSION_REQUIRED',
        'Use an authorized local backend session. No platform elevation adapter is available.',
      );
    }
    try {
      final exit = await _channel.invokeMethod<int>('elevateCli', {
        'arguments': args,
      });
      if (exit != 0) {
        throw const BackendException(
          'ADMIN_COMMAND_FAILED',
          'The authorized CLI command did not complete. Refresh state; do not blindly repeat a change.',
        );
      }
    } on PlatformException catch (e) {
      throw BackendException(
        e.code,
        e.message ?? 'Administrative consent was not completed.',
      );
    }
  }
}
