import 'dart:async';

import 'package:flutter_test/flutter_test.dart';
import 'package:aegis_desktop/core/backend/client.dart';
import 'package:aegis_desktop/core/backend/controller.dart';
import 'package:aegis_desktop/core/protocol/protocol.dart';
import 'package:aegis_desktop/dev/fixture_client.dart';

class DeniedClient implements BackendClient {
  final fixture = FixtureClient();
  @override
  Future<Object?> call(String op, [Json payload = const {}]) {
    if ({'config.get', 'rules.list', 'commitment.getStatus'}.contains(op)) {
      throw const BackendException(
        'PERMISSION_REQUIRED',
        'Administrator required',
      );
    }
    return fixture.call(op, payload);
  }

  @override
  Future<void> close() async {}
}

class DelayedClient extends FixtureClient {
  final gate = Completer<void>();
  int healthCalls = 0;

  @override
  Future<Object?> call(String op, [Json payload = const {}]) async {
    if (op == 'system.getHealth') {
      healthCalls++;
      await gate.future;
    }
    return super.call(op, payload);
  }
}

class MalformedClient extends FixtureClient {
  MalformedClient(this.operation, this.value);
  final String operation;
  final Object? value;

  @override
  Future<Object?> call(String op, [Json payload = const {}]) async {
    if (op == operation) return value;
    return super.call(op, payload);
  }
}

void main() {
  test('launch is not evidence of protection', () {
    final c = BackendController(FixtureClient());
    expect(c.snapshot.connected, false);
    expect(c.protection.isOn, isFalse);
    c.dispose();
  });
  test('local DNS does not imply system/browser coverage', () async {
    final c = BackendController(FixtureClient());
    await c.refresh();
    expect(c.snapshot.connected, true);
    expect(c.protection.title, 'Adult content is not blocked');
    expect(c.snapshot.safeSearch.localVerified, false);
    expect(c.snapshot.network['verified'], false);
    c.dispose();
  });
  test('disconnect invalidates evidence; reconnect refreshes', () async {
    final f = FixtureClient();
    final c = BackendController(f);
    await c.refresh();
    f.available = false;
    await c.refresh();
    expect(c.snapshot.connected, false);
    expect(c.snapshot.dataset.verified, false);
    f.available = true;
    await c.refresh();
    expect(c.snapshot.connected, true);
    c.dispose();
  });
  test(
    'concurrent refreshes coalesce into one backend snapshot read',
    () async {
      final f = DelayedClient();
      final c = BackendController(f);
      final first = c.refresh();
      final second = c.refresh();
      expect(f.healthCalls, 1);
      f.gate.complete();
      await Future.wait([first, second]);
      expect(f.healthCalls, 1);
      expect(c.snapshot.connected, true);
      c.dispose();
    },
  );
  test('malformed successful status clears stale evidence', () async {
    final c = BackendController(
      MalformedClient('system.getHealth', {'dns_running': true}),
    );
    await c.refresh();
    expect(c.snapshot.connected, false);
    expect(c.failure?.code, 'INVALID_RESPONSE');
    c.dispose();
  });
  test('mutation acknowledgement must confirm committed version', () async {
    final f = MalformedClient('protection.setCategoryEnabled', {'ok': true});
    final c = BackendController(f);
    await c.refresh();
    await expectLater(
      c.mutate('protection.setCategoryEnabled', {
        'category': 'adult',
        'enabled': false,
      }),
      throwsA(
        predicate((e) => e is BackendException && e.code == 'INVALID_RESPONSE'),
      ),
    );
    c.dispose();
  });
  test(
    'private access denial preserves public health and denies writes',
    () async {
      final c = BackendController(DeniedClient());
      await c.refresh();
      expect(c.snapshot.connected, true);
      expect(c.snapshot.rulesReadable, false);
      expect(c.snapshot.errors['rules.list']?.code, 'PERMISSION_REQUIRED');
      await expectLater(
        c.mutate('protection.setCategoryEnabled', {
          'category': 'adult',
          'enabled': false,
        }),
        throwsA(isA<BackendException>()),
      );
      c.dispose();
    },
  );
  test('CAS category writes remain independent of SafeSearch', () async {
    final f = FixtureClient();
    final c = BackendController(f);
    await c.refresh();
    await c.mutate('protection.setCategoryEnabled', {
      'category': 'adult',
      'enabled': false,
    });
    expect(c.snapshot.categories.enabled['adult'], false);
    expect(c.snapshot.safeSearch.enabled, true);
    expect(c.snapshot.safeSearch.parentEnabled, true);
    expect(f.version, 8);
    c.dispose();
  });
  test('guard rejects writes without local countdown bypass', () async {
    final c = BackendController(FixtureClient(locked: true));
    await c.refresh();
    expect(c.snapshot.policyLocked, true);
    await expectLater(
      c.mutate('rules.delete', {'id': 'fixture-1'}),
      throwsA(
        predicate((e) => e is BackendException && e.code == 'POLICY_LOCKED'),
      ),
    );
    c.dispose();
  });
  test('disable keeps rule and undo uses fresh CAS', () async {
    final c = BackendController(FixtureClient());
    await c.refresh();
    final r = c.snapshot.rules.first;
    await c.mutate('rules.update', r.replacement(false));
    expect(c.snapshot.rules.length, 2);
    expect(c.snapshot.rules.first.enabled, false);
    await c.mutate('rules.update', r.replacement(true));
    expect(c.snapshot.rules.first.enabled, true);
    c.dispose();
  });
}
