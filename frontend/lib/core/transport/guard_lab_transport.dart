import 'dart:async';
import 'dart:io';
import 'dart:typed_data';

import '../protocol/protocol.dart';
import 'transport.dart';

class GuardLabTransport implements BackendTransport {
  GuardLabTransport({String? executable}) {
    final root = File(Platform.resolvedExecutable).parent.path;
    final suffix = Platform.isWindows ? '.exe' : '';
    final separator = Platform.pathSeparator;
    _process = _start(
      executable ?? '$root${separator}bin${separator}aegisd$suffix',
    );
  }

  late final Future<Process> _process;
  StreamIterator<Uint8List>? _responses;
  bool _closed = false;
  bool _awaitingFirstReply = true;

  Future<Process> _start(String executable) async {
    try {
      final process = await Process.start(executable, const ['guard-lab']);
      unawaited(process.stderr.drain<void>());
      final decoder = FrameDecoder();
      _responses = StreamIterator(
        process.stdout.expand<Uint8List>(decoder.add),
      );
      return process;
    } on ProcessException {
      throw const BackendException(
        'SERVICE_UNAVAILABLE',
        'Open AegisDev from the fully extracted Windows package.',
      );
    }
  }

  @override
  Future<Uint8List> exchange(Uint8List frame, Duration timeout) async {
    if (_closed) {
      throw const BackendException('DISCONNECTED', 'The test backend closed.');
    }
    try {
      final deadline = _awaitingFirstReply
          ? const Duration(seconds: 75)
          : timeout;
      final reply = await _exchange(frame).timeout(deadline);
      _awaitingFirstReply = false;
      return reply;
    } on TimeoutException {
      unawaited(close());
      throw const BackendException(
        'TIMEOUT',
        'The test backend stopped responding. Reopen AegisDev for a new session.',
      );
    } on IOException {
      throw const BackendException(
        'DISCONNECTED',
        'The test backend closed. Reopen AegisDev for a new session.',
      );
    } on StateError {
      throw const BackendException(
        'DISCONNECTED',
        'The test connection closed. Reopen AegisDev for a new session.',
      );
    }
  }

  Future<Uint8List> _exchange(Uint8List frame) async {
    final process = await _process;
    final responses = _responses!;
    process.stdin.add(frame);
    await process.stdin.flush();
    if (await responses.moveNext()) return responses.current;
    throw const BackendException(
      'DISCONNECTED',
      'The test backend exited. Reopen AegisDev for a new session.',
    );
  }

  @override
  Future<void> close() async {
    if (_closed) return;
    _closed = true;
    Process? process;
    try {
      process = await _process;
      await process.stdin.close().timeout(const Duration(seconds: 2));
      await process.exitCode.timeout(const Duration(seconds: 4));
    } on TimeoutException {
      process?.kill();
    } on BackendException {
      // No child was available.
    } on IOException {
      process?.kill();
    } finally {
      await _responses?.cancel();
    }
  }
}
