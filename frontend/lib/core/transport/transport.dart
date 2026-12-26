import 'dart:async';
import 'dart:io';

import 'package:flutter/services.dart';

import '../protocol/protocol.dart';

abstract interface class BackendTransport {
  Future<Uint8List> exchange(Uint8List frame, Duration timeout);
  Future<void> close();
}

/// The Windows runner verifies SCM PID and opens the pipe using identification SQOS.
/// Every call owns one pipe handle, with cancellation and bounded overlapped I/O.
class WindowsPipeTransport implements BackendTransport {
  static const channel = MethodChannel('aegis/backend_v1');
  @override
  Future<Uint8List> exchange(Uint8List frame, Duration timeout) async {
    try {
      final result = await channel.invokeMethod<Uint8List>('exchange', {
        'frame': frame,
        'timeout_ms': timeout.inMilliseconds,
      });
      if (result == null) {
        throw const BackendException('DISCONNECTED', 'No backend response.');
      }
      return result;
    } on PlatformException catch (e) {
      throw BackendException(
        e.code,
        e.message ?? 'The local backend is unavailable.',
      );
    } on MissingPluginException {
      throw const BackendException(
        'UNSUPPORTED',
        'Windows pipe transport is not available in this build.',
      );
    }
  }

  @override
  Future<void> close() async {
    await channel.invokeMethod<void>('cancel');
  }
}

/// Explicit development endpoint only. Never guesses a socket or falls back from Windows.
/// This does not implement a Linux/macOS Bridge or system DNS attachment.
class UnixSocketTransport implements BackendTransport {
  UnixSocketTransport(this.path) {
    if (!path.startsWith('/') || path.contains('\u0000')) {
      throw const BackendException(
        'INVALID_ARGUMENT',
        'An absolute development socket path is required.',
      );
    }
  }
  final String path;
  Socket? _socket;
  bool _closed = false;
  @override
  Future<Uint8List> exchange(Uint8List frame, Duration timeout) async {
    if (_closed) {
      throw const BackendException('DISCONNECTED', 'Transport is closed.');
    }
    final done = Completer<Uint8List>();
    final clock = Stopwatch()..start();
    Duration remaining() {
      final left = timeout - clock.elapsed;
      if (left <= Duration.zero) throw TimeoutException('Request deadline');
      return left;
    }

    Socket? socket;
    StreamSubscription<Uint8List>? subscription;
    try {
      socket = await Socket.connect(
        InternetAddress(path, type: InternetAddressType.unix),
        0,
        timeout: remaining(),
      );
      if (_closed) {
        throw const BackendException('DISCONNECTED', 'Transport is closed.');
      }
      _socket = socket;
      final decoder = FrameDecoder();
      subscription = socket.listen(
        (chunk) {
          if (done.isCompleted) return;
          try {
            final frames = decoder.add(chunk);
            if (frames.isNotEmpty) {
              if (frames.length != 1 || decoder.incomplete) {
                throw const BackendException(
                  'INVALID_RESPONSE',
                  'Unexpected extra response data.',
                );
              }
              done.complete(frames.single);
            }
          } catch (e, st) {
            done.completeError(e, st);
          }
        },
        onError: (Object e, StackTrace st) {
          if (!done.isCompleted) {
            done.completeError(
              const BackendException(
                'DISCONNECTED',
                'Socket connection failed.',
              ),
              st,
            );
          }
        },
        onDone: () {
          if (!done.isCompleted) {
            done.completeError(
              const BackendException(
                'DISCONNECTED',
                'Backend closed the connection.',
              ),
            );
          }
        },
      );
      socket.add(frame);
      await socket.flush().timeout(remaining());
      return await done.future.timeout(remaining());
    } on TimeoutException {
      throw const BackendException(
        'TIMEOUT',
        'The backend did not respond in time. Refresh before retrying a change.',
      );
    } on SocketException {
      throw const BackendException(
        'SERVICE_UNAVAILABLE',
        'Cannot connect to the selected local backend.',
      );
    } finally {
      await subscription?.cancel();
      socket?.destroy();
      if (identical(_socket, socket)) _socket = null;
    }
  }

  @override
  Future<void> close() async {
    _closed = true;
    _socket?.destroy();
  }
}

class UnavailableTransport implements BackendTransport {
  @override
  Future<Uint8List> exchange(
    Uint8List frame,
    Duration timeout,
  ) async => throw const BackendException(
    'SERVICE_UNAVAILABLE',
    'No platform Bridge is selected. Set an explicit development socket to connect.',
  );
  @override
  Future<void> close() async {}
}
