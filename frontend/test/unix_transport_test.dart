import 'dart:convert';
import 'dart:io';
import 'dart:typed_data';

import 'package:flutter_test/flutter_test.dart';
import 'package:aegis_desktop/core/backend/client.dart';
import 'package:aegis_desktop/core/protocol/protocol.dart';
import 'package:aegis_desktop/core/transport/transport.dart';

void main() {
  final skip = Platform.isWindows
      ? 'Unix transport is not selected on Windows.'
      : Platform.environment['AEGIS_SKIP_SOCKET_TESTS'] == '1'
      ? 'Host denies Unix socket creation; run on an unrestricted Unix host.'
      : false;
  test(
    'explicit Unix endpoint exchanges fragmented protocol v1 frames',
    () async {
      final dir = await Directory.systemTemp.createTemp('aegis-ipc-');
      final path = '${dir.path}/control.sock';
      final server = await ServerSocket.bind(
        InternetAddress(path, type: InternetAddressType.unix),
        0,
      );
      final sockets = <Socket>[];
      server.listen((socket) {
        sockets.add(socket);
        final decoder = FrameDecoder();
        socket.listen((data) async {
          for (final bytes in decoder.add(data)) {
            final request = jsonDecode(utf8.decode(bytes)) as Json;
            final body = utf8.encode(
              jsonEncode({
                'protocol_version': 1,
                'request_id': request['request_id'],
                'success': true,
                'error': null,
                'result': {'service_state': 'RUNNING'},
              }),
            );
            final response = Uint8List(body.length + 4);
            ByteData.sublistView(response).setUint32(0, body.length);
            response.setRange(4, response.length, body);
            socket.add(response.sublist(0, 2));
            await socket.flush();
            socket.add(response.sublist(2));
            await socket.flush();
          }
        });
      });
      final client = RpcClient(UnixSocketTransport(path));
      try {
        expect(await client.call('system.getHealth'), {
          'service_state': 'RUNNING',
        });
      } finally {
        await client.close();
        for (final socket in sockets) {
          socket.destroy();
        }
        await server.close();
        await dir.delete(recursive: true);
      }
    },
    skip: skip,
  );

  test('explicit Unix endpoint times out without replay', () async {
    final dir = await Directory.systemTemp.createTemp('aegis-timeout-');
    final path = '${dir.path}/control.sock';
    final server = await ServerSocket.bind(
      InternetAddress(path, type: InternetAddressType.unix),
      0,
    );
    final sockets = <Socket>[];
    server.listen(sockets.add);
    final transport = UnixSocketTransport(path);
    try {
      await expectLater(
        transport.exchange(
          encodeFrame(const RpcRequest('timeout', 'system.getHealth', {})),
          const Duration(milliseconds: 50),
        ),
        throwsA(predicate((e) => e is BackendException && e.code == 'TIMEOUT')),
      );
    } finally {
      await transport.close();
      for (final socket in sockets) {
        socket.destroy();
      }
      await server.close();
      await dir.delete(recursive: true);
    }
  }, skip: skip);
}
