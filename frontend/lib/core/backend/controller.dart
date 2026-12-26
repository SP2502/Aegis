import 'dart:async';

import 'package:flutter/foundation.dart';

import '../protocol/protocol.dart';
import 'client.dart';
import 'models.dart';
import 'protection_state.dart';

class BackendController extends ChangeNotifier {
  BackendController(
    this.client, {
    this.fixtureMode = false,
    this.guardLab = false,
    DateTime Function()? now,
  }) : _now = now ?? DateTime.now;
  final DateTime Function() _now;
  final BackendClient client;
  final bool fixtureMode;
  final bool guardLab;
  BackendSnapshot snapshot = BackendSnapshot();
  bool refreshing = false, mutating = false, _disposed = false;
  BackendException? failure;
  Timer? _timer;
  Future<void>? _refreshInFlight;
  int _failures = 0;
  bool _automaticRetryBlocked = false;
  bool _observing = false;
  // Reads that need an administrator stay refused for the life of this
  // unelevated window, so they are asked for only once.
  final Map<String, BackendException> _adminOnly = {};

  ProtectionView get protection =>
      ProtectionView.of(snapshot, connecting: failure == null);

  /// Look again soon while filtering is about to change by itself.
  int get _pollSeconds => switch (snapshot.network['reason_code']) {
    'DNS_RESUME_PENDING' ||
    'DNS_RESUME_WAITING_FOR_NETWORK' ||
    'DNS_RESUME_NETWORK_CONFLICT' ||
    'DNS_RESUME_VPN_FAILED' ||
    'DNS_RESUME_VPN_DISCONNECTED' ||
    'DNS_RESUME_UPSTREAM_UNREACHABLE' ||
    'DNS_RESUME_BIND_FAILED' => 5,
    _ => 30,
  };
  void start() {
    _observing = true;
    unawaited(refresh());
  }

  void setObserving(bool value) {
    _observing = value;
    _timer?.cancel();
    if (!value || _disposed) return;
    final sampled = snapshot.sampledAt;
    final age = sampled == null ? null : _now().difference(sampled);
    if (age != null && !age.isNegative && age.inSeconds < 5) {
      // Switching back and forth between windows needs no new request.
      _timer = Timer(Duration(seconds: _pollSeconds), refresh);
    } else {
      unawaited(refresh());
    }
  }

  Future<void> refresh() {
    if (_disposed) return Future.value();
    final active = _refreshInFlight;
    if (active != null) return active;
    if (mutating) return Future.value();
    final future = _performRefresh();
    _refreshInFlight = future;
    return future.whenComplete(() {
      if (identical(_refreshInFlight, future)) _refreshInFlight = null;
    });
  }

  Future<void> _performRefresh() async {
    refreshing = true;
    notifyListeners();
    try {
      final health = requiredObjectOf(
        await client.call('system.getHealth'),
        'system.getHealth',
      );
      requiredValue<String>(health, 'service_state', 'system.getHealth');
      final values = <String, Object?>{};
      final errors = <String, BackendException>{};
      for (final op in [
        'system.getCapabilities',
        'protection.getCoverage',
        'protection.getCategories',
        'safesearch.getStatus',
        'intelligence.getStatus',
        'network.getStatus',
        'system.getResources',
        'events.listRecent',
        'config.get',
        'commitment.getStatus',
      ]) {
        final refused = _adminOnly[op];
        if (refused != null) {
          errors[op] = refused;
          continue;
        }
        try {
          final value = await client.call(op);
          _validateRead(op, value);
          values[op] = value;
        } on BackendException catch (e) {
          if (_isConnectionFatal(e.code)) {
            rethrow;
          }
          if (e.code == 'PERMISSION_REQUIRED') _adminOnly[op] = e;
          errors[op] = e;
        }
      }
      final rules = <RuleRecord>[];
      try {
        final refused = _adminOnly['rules.list'];
        if (refused != null) throw refused;
        var offset = 0;
        // Bound materialization; backend owns the canonical rules and pagination.
        while (rules.length < 2000) {
          final page = requiredObjectOf(
            await client.call('rules.list', {'offset': offset, 'limit': 200}),
            'rules.list',
          );
          final rows = requiredValue<List>(page, 'rules', 'rules.list');
          rules.addAll(
            rows.map(
              (r) => RuleRecord.fromJson(requiredObjectOf(r, 'rules.list')),
            ),
          );
          final next = requiredValue<int>(page, 'next_offset', 'rules.list');
          if (next < 0) break;
          if (next <= offset || rows.isEmpty) {
            throw const BackendException(
              'INVALID_RESPONSE',
              'Invalid rules pagination.',
            );
          }
          offset = next;
          if (rules.length >= 2000) {
            errors['rules.limit'] = const BackendException(
              'LIMIT_REACHED',
              'Showing the first 2,000 rules. Narrow management through the backend CLI.',
            );
          }
        }
      } on BackendException catch (e) {
        if (_isConnectionFatal(e.code)) {
          rethrow;
        }
        if (e.code == 'PERMISSION_REQUIRED') _adminOnly['rules.list'] = e;
        errors['rules.list'] = e;
      }
      final eventValue = values['events.listRecent'];
      final events = eventValue == null
          ? <Json>[]
          : (eventValue as List)
                .map((event) => requiredObjectOf(event, 'events.listRecent'))
                .toList(growable: false);
      snapshot = BackendSnapshot(
        connected: true,
        sampledAt: _now(),
        health: health,
        coverage: objectOf(values['protection.getCoverage']),
        categories: objectOf(values['protection.getCategories']),
        safeSearch: objectOf(values['safesearch.getStatus']),
        dataset: objectOf(values['intelligence.getStatus']),
        network: objectOf(values['network.getStatus']),
        resources: objectOf(values['system.getResources']),
        capabilities: objectOf(values['system.getCapabilities']),
        configuration: objectOf(values['config.get']),
        commitment: objectOf(values['commitment.getStatus']),
        rules: List.unmodifiable(rules),
        events: events,
        errors: errors,
      );
      failure = null;
      _failures = 0;
      _automaticRetryBlocked = false;
    } on BackendException catch (e) {
      failure = e;
      snapshot = BackendSnapshot();
      _failures++;
      _automaticRetryBlocked = {
        'PROTOCOL_VERSION_MISMATCH',
        'INVALID_RESPONSE',
        'SERVER_IDENTITY_MISMATCH',
        'UNTRUSTED_INSTALLATION',
      }.contains(e.code);
    } catch (_) {
      failure = const BackendException(
        'CONNECTION_FAILED',
        'The backend could not be read. Retry to reconnect.',
      );
      snapshot = BackendSnapshot();
      _failures++;
    } finally {
      refreshing = false;
      if (!_disposed) {
        notifyListeners();
        _timer?.cancel();
        if (_observing && !_automaticRetryBlocked) {
          _timer = Timer(
            Duration(
              seconds: _failures == 0
                  ? _pollSeconds
                  : (2 << (_failures - 1).clamp(0, 4)).clamp(2, 30),
            ),
            refresh,
          );
        }
      }
    }
  }

  bool _isConnectionFatal(String code) => {
    'SERVICE_UNAVAILABLE',
    'DISCONNECTED',
    'TIMEOUT',
    'PROTOCOL_VERSION_MISMATCH',
    'INVALID_RESPONSE',
    'SERVER_IDENTITY_MISMATCH',
    'UNTRUSTED_INSTALLATION',
  }.contains(code);

  void _validateRead(String operation, Object? value) {
    if (operation == 'events.listRecent') {
      if (value is! List) {
        throw const BackendException(
          'INVALID_RESPONSE',
          'events.listRecent returned a non-list result.',
        );
      }
      return;
    }
    final result = requiredObjectOf(value, operation);
    switch (operation) {
      case 'system.getCapabilities':
        final operations = requiredValue<List>(
          result,
          'supported_operations',
          operation,
        );
        if (operations.any((item) => item is! String)) {
          throw const BackendException(
            'INVALID_RESPONSE',
            'system.getCapabilities returned invalid operation names.',
          );
        }
      case 'protection.getCoverage':
        requiredValue<List>(result, 'modules', operation);
      case 'protection.getCategories':
        CategoryState.fromJson(result);
      case 'safesearch.getStatus':
        requiredValue<bool>(result, 'policy_enabled', operation);
        requiredValue<bool>(result, 'parent_enabled', operation);
        requiredValue<bool>(result, 'dns_mapping_verified', operation);
        requiredValue<List>(result, 'providers', operation);
      case 'intelligence.getStatus':
        requiredValue<bool>(result, 'available', operation);
      case 'network.getStatus':
        requiredValue<bool>(result, 'verified', operation);
      case 'system.getResources':
        requiredValue<String>(result, 'scope', operation);
      case 'config.get':
        requiredValue<int>(result, 'policy_version', operation);
      case 'commitment.getStatus':
        requiredValue<String>(result, 'state', operation);
    }
  }

  Future<Object?> validateDomain(String domain, String scope) =>
      client.call('rules.validate', {
        'domain': domain,
        'match_scope': scope,
        'category': 'custom',
        'action': 'BLOCK',
        'enabled': true,
      });
  Future<void> runElevatedAction(Future<void> Function() action) async {
    final activeRefresh = _refreshInFlight;
    if (activeRefresh != null) await activeRefresh;
    if (_disposed || mutating) {
      throw const BackendException('BUSY', 'Another change is in progress.');
    }
    if (!snapshot.connected) {
      throw const BackendException(
        'SERVICE_UNAVAILABLE',
        'Connect to the background service before changing policy.',
      );
    }
    mutating = true;
    notifyListeners();
    try {
      await action();
    } finally {
      mutating = false;
      await refresh();
    }
  }

  Future<void> mutate(String op, Json payload, {bool versioned = true}) async {
    if (_disposed || mutating) {
      throw const BackendException('BUSY', 'Another change is in progress.');
    }
    final activeRefresh = _refreshInFlight;
    if (activeRefresh != null) await activeRefresh;
    if (!snapshot.connected) {
      throw const BackendException(
        'SERVICE_UNAVAILABLE',
        'Connect to the backend before changing policy.',
      );
    }
    if (!snapshot.supports(op)) {
      throw const BackendException(
        'UNSUPPORTED',
        'The backend does not advertise this operation.',
      );
    }
    if (snapshot.policyLocked &&
        op != 'safesearch.verify' &&
        op != 'intelligence.update' &&
        !(op == 'rules.add' && payload['action'] == 'BLOCK') &&
        !(op == 'safesearch.configure' && payload['enabled'] == true)) {
      throw const BackendException(
        'POLICY_LOCKED',
        'Your lock is on. You can ask for this change in My commitment.',
      );
    }
    mutating = true;
    notifyListeners();
    try {
      final data = <String, dynamic>{...payload};
      if (versioned) {
        final config = objectOf(await client.call('config.get'));
        final version = intOf(config, 'policy_version');
        if (version == null) {
          throw const BackendException(
            'INVALID_RESPONSE',
            'Missing current policy version.',
          );
        }
        data['expected_version'] = version;
      }
      final result = await client.call(op, data);
      _validateMutation(op, result, versioned: versioned);
    } finally {
      mutating = false;
      await refresh(); // Refresh even on uncertain commit; never automatically replay.
      if (!_disposed) notifyListeners();
    }
  }

  void _validateMutation(
    String operation,
    Object? value, {
    required bool versioned,
  }) {
    final result = requiredObjectOf(value, operation);
    if (versioned) {
      requiredValue<int>(result, 'policy_version', operation);
      if (requiredValue<bool>(result, 'committed', operation) != true) {
        throw BackendException(
          'INVALID_RESPONSE',
          '$operation did not confirm a committed change.',
        );
      }
      return;
    }
    if (operation == 'intelligence.update' &&
        requiredValue<bool>(result, 'accepted', operation) != true) {
      throw const BackendException(
        'INVALID_RESPONSE',
        'intelligence.update did not confirm queue acceptance.',
      );
    }
    if (operation == 'safesearch.verify') {
      requiredValue<String>(result, 'enforcement_state', operation);
      requiredValue<bool>(result, 'dns_mapping_verified', operation);
    }
  }

  @override
  void dispose() {
    _disposed = true;
    _timer?.cancel();
    unawaited(client.close());
    super.dispose();
  }
}
