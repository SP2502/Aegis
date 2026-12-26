import 'package:aegis_desktop/core/backend/controller.dart';
import 'package:aegis_desktop/core/protocol/protocol.dart';
import 'package:aegis_desktop/dev/fixture_client.dart';
import 'package:aegis_desktop/features/health/health_page.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';

class _DiagnosticBackend extends FixtureClient {
  final operations = <String>[];

  @override
  Future<Object?> call(String op, [Json payload = const {}]) async {
    operations.add(op);
    if (op == 'dns.getStatus') {
      return {
        'running': true,
        'listener': '127.0.0.1:49152',
        'loopback_udp_verified': true,
        'loopback_tcp_verified': false,
      };
    }
    if (op == 'intelligence.getDatasetInfo') {
      throw const BackendException(
        'DATASET_NOT_FOUND',
        'No signed bundle is loaded.',
      );
    }
    return super.call(op, payload);
  }
}

void main() {
  testWidgets('full diagnostics continues after an unavailable check', (
    tester,
  ) async {
    tester.view.physicalSize = const Size(1200, 800);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.resetPhysicalSize);
    addTearDown(tester.view.resetDevicePixelRatio);
    final backend = _DiagnosticBackend();
    final controller = BackendController(backend, guardLab: true);
    addTearDown(controller.dispose);
    await controller.refresh();
    backend.operations.clear();
    await tester.pumpWidget(
      MaterialApp(
        home: Scaffold(
          body: SingleChildScrollView(
            child: HealthPage(controller: controller),
          ),
        ),
      ),
    );
    await tester.tap(find.text('Run full check'));
    await tester.pumpAndSettle();
    expect(backend.operations.take(5), [
      'system.getHealth',
      'dns.getStatus',
      'intelligence.getDatasetInfo',
      'network.getStatus',
      'system.getResources',
    ]);
    expect(find.text('Check results'), findsOneWidget);
    expect(find.textContaining('UDP passed · TCP failed'), findsOneWidget);
    expect(find.text('No signed bundle is loaded.'), findsOneWidget);
    expect(tester.takeException(), isNull);
  });
}
