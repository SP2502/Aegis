import 'dart:async';
import 'dart:convert';
import 'dart:typed_data';
import 'package:flutter_test/flutter_test.dart';
import 'package:aegis_desktop/core/protocol/protocol.dart';
import 'package:aegis_desktop/core/transport/transport.dart';
import 'package:aegis_desktop/core/backend/client.dart';

class TestTransport implements BackendTransport {
  TestTransport(this.respond);
  final Future<Uint8List> Function(Json) respond;
  @override
  Future<Uint8List> exchange(Uint8List frame, Duration timeout) async =>
      respond(jsonDecode(utf8.decode(frame.sublist(4))) as Json);
  @override
  Future<void> close() async {}
}

Uint8List response(
  String id, {
  int version = 1,
  bool success = true,
  Object? error,
  Object? result,
}) => Uint8List.fromList(
  utf8.encode(
    jsonEncode({
      'protocol_version': version,
      'request_id': id,
      'success': success,
      'result': result,
      'error': error,
    }),
  ),
);
void main() {
  test('framing handles every split boundary', () {
    final frame = encodeFrame(const RpcRequest('id', 'system.getHealth', {}));
    expect(ByteData.sublistView(frame).getUint32(0), frame.length - 4);
    for (var split = 0; split < frame.length; split++) {
      final d = FrameDecoder();
      final messages = [
        ...d.add(frame.sublist(0, split)),
        ...d.add(frame.sublist(split)),
      ];
      expect(messages.length, 1);
      expect(
        jsonDecode(utf8.decode(messages.single))['operation'],
        'system.getHealth',
      );
      expect(d.incomplete, false);
    }
  });
  test('framing handles byte-by-byte and coalesced frames', () {
    final first = encodeFrame(const RpcRequest('one', 'system.getHealth', {}));
    final second = encodeFrame(
      const RpcRequest('two', 'system.getCapabilities', {}),
    );
    final decoder = FrameDecoder();
    final messages = <Uint8List>[];
    final both = Uint8List.fromList([...first, ...second]);
    for (final byte in both) {
      messages.addAll(decoder.add([byte]));
    }
    expect(messages.length, 2);
    expect(messages.map((m) => jsonDecode(utf8.decode(m))['request_id']), [
      'one',
      'two',
    ]);
    expect(decoder.incomplete, false);

    final coalesced = FrameDecoder().add(both);
    expect(coalesced.length, 2);
  });
  test('zero and oversized frames rejected before allocation', () {
    for (final size in [0, maxFrameBytes + 1]) {
      final header = Uint8List(4);
      ByteData.sublistView(header).setUint32(0, size);
      expect(
        () => FrameDecoder().add(header),
        throwsA(isA<BackendException>()),
      );
    }
  });
  test('version, request identity and response consistency checked', () {
    expect(
      () => RpcResponse.decode(response('a', version: 2), 'a'),
      throwsA(
        predicate(
          (e) => e is BackendException && e.code == 'PROTOCOL_VERSION_MISMATCH',
        ),
      ),
    );
    expect(
      () => RpcResponse.decode(response('b'), 'a'),
      throwsA(isA<BackendException>()),
    );
    expect(
      () => RpcResponse.decode(response('a', error: {'code': 'BAD'}), 'a'),
      throwsA(isA<BackendException>()),
    );
    expect(
      () => RpcResponse.decode(Uint8List.fromList([0xff]), 'a'),
      throwsA(isA<BackendException>()),
    );
  });
  test('uncertain committed writes surface without retry', () async {
    var calls = 0;
    final client = RpcClient(
      TestTransport((q) async {
        calls++;
        return response(
          q['request_id'] as String,
          success: false,
          error: {
            'code': 'PERSISTENCE_UNCERTAIN',
            'message': 'Refresh state',
            'committed': true,
          },
        );
      }),
    );
    await expectLater(
      client.call('rules.add', {
        'domain': 'example.com',
        'expected_version': 1,
      }),
      throwsA(predicate((e) => e is BackendException && e.committed)),
    );
    expect(calls, 1);
    await client.close();
  });
  test('requests serialize and generate unique IDs', () async {
    var active = 0, maxActive = 0;
    final ids = <String>{};
    final client = RpcClient(
      TestTransport((q) async {
        active++;
        if (active > maxActive) maxActive = active;
        ids.add(q['request_id'] as String);
        await Future<void>.delayed(const Duration(milliseconds: 2));
        active--;
        return response(q['request_id'] as String, result: {'ok': true});
      }),
    );
    await Future.wait(
      List.generate(12, (_) => client.call('system.getHealth')),
    );
    expect(maxActive, 1);
    expect(ids.length, 12);
    await client.close();
  });
  test('invented endpoints never reach transport', () async {
    var calls = 0;
    final client = RpcClient(
      TestTransport((q) async {
        calls++;
        return response(q['request_id'] as String);
      }),
    );
    await expectLater(
      client.call('cache.clear'),
      throwsA(isA<BackendException>()),
    );
    expect(calls, 0);
    await client.close();
  });
  test('timeouts follow backend contract', () {
    expect(requestTimeout('safesearch.verify').inSeconds, 20);
    expect(requestTimeout('network.activate').inSeconds, 95);
    expect(requestTimeout('network.getStatus').inSeconds, 10);
  });
  test('pending queue is bounded and closing rejects new calls', () async {
    final release = Completer<void>();
    final client = RpcClient(
      TestTransport((q) async {
        await release.future;
        return response(q['request_id'] as String);
      }),
    );
    final pending = List.generate(32, (_) => client.call('system.getHealth'));
    await expectLater(
      client.call('system.getHealth'),
      throwsA(predicate((e) => e is BackendException && e.code == 'BUSY')),
    );
    release.complete();
    await Future.wait(pending);
    await client.close();
    await expectLater(
      client.call('system.getHealth'),
      throwsA(
        predicate((e) => e is BackendException && e.code == 'DISCONNECTED'),
      ),
    );
  });
}
