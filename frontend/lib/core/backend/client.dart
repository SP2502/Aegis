import 'dart:async';
import 'dart:math';

import '../protocol/protocol.dart';
import '../transport/transport.dart';
import 'operations.g.dart';

abstract interface class BackendClient {
  Future<Object?> call(String operation, [Json payload = const {}]);
  Future<void> close();
}

class RpcClient implements BackendClient {
  RpcClient(this.transport, {this.guardLab = false});
  final BackendTransport transport;
  final bool guardLab;
  final _random = Random.secure();
  Future<void> _tail = Future.value();
  bool _closed = false;
  int _pending = 0;
  @override
  Future<Object?> call(String operation, [Json payload = const {}]) {
    if (_closed || _pending >= 32) {
      return Future.error(
        BackendException(
          _closed ? 'DISCONNECTED' : 'BUSY',
          _closed ? 'Client is closed.' : 'Too many pending backend requests.',
        ),
      );
    }
    if (!backendOperations.contains(operation) &&
        !(guardLab && operation == 'lab.advanceCooldown')) {
      return Future.error(
        const BackendException(
          'UNSUPPORTED',
          'Operation is not in the documented backend contract.',
        ),
      );
    }
    final completion = Completer<Object?>();
    _pending++;
    // Serialize calls; no mutation replay after a transport error.
    _tail = _tail.then((_) async {
      if (_closed) {
        _pending--;
        completion.completeError(
          const BackendException('DISCONNECTED', 'Client is closed.'),
        );
        return;
      }
      try {
        final id = List.generate(
          16,
          (_) => _random.nextInt(256).toRadixString(16).padLeft(2, '0'),
        ).join();
        final bytes = await transport.exchange(
          encodeFrame(RpcRequest(id, operation, payload)),
          requestTimeout(operation),
        );
        completion.complete(RpcResponse.decode(bytes, id).result);
      } catch (e, st) {
        completion.completeError(e, st);
      } finally {
        _pending--;
      }
    });
    return completion.future;
  }

  @override
  Future<void> close() async {
    _closed = true;
    await transport.close();
  }
}
