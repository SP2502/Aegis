import 'dart:io';

import 'package:aegis_desktop/core/backend/client.dart';
import 'package:aegis_desktop/core/backend/controller.dart';
import 'package:aegis_desktop/core/backend/models.dart';
import 'package:aegis_desktop/core/protocol/protocol.dart';
import 'package:aegis_desktop/core/transport/guard_lab_transport.dart';
import 'package:flutter_test/flutter_test.dart';

void main() {
  const daemon = String.fromEnvironment('AEGIS_LAB_TEST_DAEMON');
  test(
    'desktop transport connects to separate real Guard backends',
    () async {
      final lab = RpcClient(
        GuardLabTransport(executable: daemon),
        guardLab: true,
      );
      addTearDown(lab.close);
      final controller = BackendController(lab, guardLab: true);
      addTearDown(controller.dispose);
      await controller.refresh();
      expect(
        controller.snapshot.connected,
        true,
        reason: controller.failure?.message,
      );
      final status = objectOf(await lab.call('system.getHealth'));
      expect(status['service_state'], 'RUNNING');
      expect(status['dns_running'], true);
      final dns = objectOf(await lab.call('dns.getStatus'));
      expect(dns['loopback_udp_verified'], true);
      expect(dns['loopback_tcp_verified'], true);
      final network = objectOf(await lab.call('network.getStatus'));
      expect(network['state'], 'ISOLATED');
      expect(network['verified'], false);
      final package = File(daemon).parent.parent;
      if (File('${package.path}/intelligence/CURRENT.json').existsSync()) {
        final feed = objectOf(await lab.call('intelligence.getDatasetInfo'));
        expect(feed['bundle_verified'], true);
        expect(intOf(feed, 'domain_count'), greaterThan(0));
      }
      final first = objectOf(await lab.call('config.get'));
      expect(first['policy_version'], 1);
      await lab.call('commitment.requestChange', {
        'expected_version': 1,
        'command': 'arm_cooldown',
        'hours': 2,
      });
      await lab.call('commitment.requestChange', {
        'expected_version': 2,
        'command': 'request',
        'action': 'DISABLE_SAFESEARCH',
      });
      await expectLater(
        lab.call('safesearch.configure', {
          'expected_version': 3,
          'enabled': false,
          'providers': <String>[],
          'confirm_approval': true,
        }),
        throwsA(
          isA<BackendException>().having(
            (e) => e.code,
            'code',
            'POLICY_LOCKED',
          ),
        ),
      );
      await lab.call('lab.advanceCooldown');
      await lab.call('safesearch.configure', {
        'expected_version': 3,
        'enabled': false,
        'providers': <String>[],
        'confirm_approval': true,
      });
      final second = RpcClient(
        GuardLabTransport(executable: daemon),
        guardLab: true,
      );
      addTearDown(second.close);
      final restored = objectOf(await second.call('protection.getCoverage'));
      expect(objectOf(restored['guard'])['locked'], false);
    },
    timeout: const Timeout(Duration(minutes: 3)),
    skip: daemon.isEmpty ? 'Requires the compiled Guard lab backend.' : false,
  );
}
