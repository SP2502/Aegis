// DEVELOPMENT ONLY. Never imported by the live entry point.
import '../core/backend/client.dart';
import '../core/backend/operations.g.dart';
import '../core/protocol/protocol.dart';

class FixtureClient implements BackendClient {
  FixtureClient({this.locked = false, this.available = true});
  bool locked, available;
  int version = 7;
  bool safeEnabled = true;
  Set<String> providers = {'google', 'bing'};
  final categories = <String, dynamic>{
    'adult': true,
    'gambling': true,
    'malware': true,
    'phishing': true,
  };
  final rules = <Json>[
    {
      'id': 'fixture-1',
      'domain': 'example.com',
      'match_scope': 'SUBDOMAINS',
      'category': 'custom',
      'action': 'BLOCK',
      'enabled': true,
      'source': 'user',
      'revision': 1,
      'notes': 'Adult content manual block',
      'created_at': '2026-10-12T08:00:00Z',
    },
    {
      'id': 'fixture-2',
      'domain': 'allowed.example',
      'match_scope': 'EXACT',
      'category': 'custom',
      'action': 'ALLOW',
      'enabled': true,
      'source': 'user',
      'revision': 1,
      'notes': 'Company portal allowlist',
      'created_at': '2026-10-14T09:30:00Z',
    },
  ];
  @override
  Future<Object?> call(String op, [Json payload = const {}]) async {
    if (!available) {
      throw const BackendException(
        'SERVICE_UNAVAILABLE',
        'Development fixture disconnected.',
      );
    }
    switch (op) {
      case 'system.getHealth':
        return {
          'service_state': 'RUNNING',
          'runtime_status': 'PARTIAL',
          'dns_running': true,
          'system_wide_enforced': false,
        };
      case 'system.getCapabilities':
        return {
          'supported_operations': backendOperations.toList(),
          'native_network_qualification': 'UNVERIFIED',
        };
      case 'protection.getCoverage':
        return {
          'system_wide_enforced': false,
          'guard': {
            'locked': locked,
            'cooldown_hours': locked ? 24 : 0,
            'partner_managed': false,
          },
          'modules': [
            {
              'feature_id': 'P01',
              'configured_enabled': categories['adult'],
              'runtime_status': 'PARTIAL',
            },
            {
              'feature_id': 'P02',
              'configured_enabled': true,
              'runtime_status': 'PARTIAL',
            },
            {
              'feature_id': 'P01-A',
              'configured_enabled': safeEnabled,
              'runtime_status': 'PARTIAL',
            },
            {
              'feature_id': 'P09',
              'configured_enabled': locked,
              'runtime_status': locked ? 'PARTIAL' : 'DISABLED',
            },
          ],
        };
      case 'intelligence.getCategories':
      case 'protection.getCategories':
        return {
          'settings': Map<String, dynamic>.from(categories),
          'policy_version': version,
          'enabled_mask': 15,
          'definitions': [
            {
              'id': 'adult',
              'name': 'Adult Content',
              'domains': 1420315,
              'percentage': 33,
            },
            {
              'id': 'malware',
              'name': 'Malware Infrastructure',
              'domains': 1120000,
              'percentage': 26,
            },
            {
              'id': 'gambling',
              'name': 'Gambling',
              'domains': 612884,
              'percentage': 14,
            },
            {
              'id': 'phishing',
              'name': 'Phishing',
              'domains': 521770,
              'percentage': 12,
            },
          ],
        };
      case 'network.getStatus':
        return {
          'state': 'DISABLED',
          'verified': false,
          'system_dns_configured': false,
          'system_wide_enforced': false,
          'recovery_required': false,
          'reason_code': 'NOT_ATTACHED',
        };
      case 'system.getResources':
        return {
          'scope': 'GO_RUNTIME_NOT_PROCESS_PRIVATE_MEMORY',
          'go_heap_alloc_bytes': 26214400,
          'go_heap_sys_bytes': 33554432,
          'go_goroutines': 12,
        };
      case 'events.listRecent':
        return [
          {
            'reason_code': 'SYNTHETIC_FIXTURE_EVENT',
            'type': 'fixture',
            'at': '2026-10-16T00:00:00Z',
          },
        ];
      case 'config.get':
        return {
          'policy_version': version,
          'dns': {'listen': '127.0.0.1:5353'},
        };
      case 'commitment.getStatus':
        return {
          'state': locked ? 'ACTIVE' : 'INACTIVE',
          'os_guard_enforced': false,
        };
      case 'intelligence.getStatus':
        return {
          'available': true,
          'signature_verified': true,
          'dataset_version': 202610160001,
          'domain_count': 425000,
          'dataset_age_seconds': 7200,
          'created_at': '2026-10-16T00:00:00Z',
          'last_updated': '2026-10-16T00:02:00Z',
          'next_check': '2026-10-17T00:00:00Z',
          'update_status': 'IDLE',
          'recovery_status': 'CURRENT',
          'reader_bytes': 11050000,
          'trust_configured': true,
          'trusted_repository': 'fixture/not-a-deployment',
          'trusted_key_id': 'DEVELOPMENT_FIXTURE',
        };
      case 'safesearch.getStatus':
        return {
          'policy_enabled': safeEnabled,
          'parent_enabled': true,
          'dns_mapping_verified': false,
          'browser_verified': false,
          'system_wide_enforced': false,
          'enforcement_state': 'CONFIGURED',
          'dnssec_compatibility': 'SYNTHESIZED_NOT_VALIDATED',
          'providers': [
            for (final id in [
              'google',
              'bing',
              'duckduckgo',
              'brave',
              'ecosia',
              'youtube',
            ])
              {
                'provider_id': id,
                'configured_enabled': safeEnabled && providers.contains(id),
                'enforcement_state': 'CONFIGURED',
              },
          ],
        };
      case 'rules.list':
        final offset = payload['offset'] as int? ?? 0;
        final limit = payload['limit'] as int? ?? 200;
        final end = (offset + limit).clamp(0, rules.length);
        return {
          'rules': rules
              .skip(offset)
              .take(limit)
              .map((r) => Map<String, dynamic>.from(r))
              .toList(),
          'policy_version': version,
          'next_offset': end < rules.length ? end : -1,
        };
      case 'rules.validate':
        final d = payload['domain'];
        if (d is! String ||
            !d.contains('.') ||
            d.contains(RegExp(r'[\s/\\:*]'))) {
          throw const BackendException(
            'INVALID_ARGUMENT',
            'Domain rejected by development fixture.',
          );
        }
        return {'valid': true};
      case 'intelligence.update':
        return {'accepted': true, 'status': 'QUEUED'};
      case 'safesearch.verify':
        return {
          'enforcement_state': 'CONFIGURED',
          'dns_mapping_verified': false,
        };
    }
    if (locked) {
      throw const BackendException(
        'POLICY_LOCKED',
        'Fixture commitment is locked.',
      );
    }
    if (payload['expected_version'] != version) {
      throw const BackendException('CONFLICT', 'Stale fixture policy version.');
    }
    switch (op) {
      case 'protection.setCategoryEnabled':
        categories[payload['category'] as String] = payload['enabled'];
      case 'safesearch.configure':
        safeEnabled = payload['enabled'] == true;
        providers = Set<String>.from(payload['providers'] as List);
      case 'rules.add':
        rules.add(
          {
            'id': 'fixture-${version + 1}',
            ...payload,
            'source': 'user',
            'revision': 1,
          }..remove('expected_version'),
        );
      case 'rules.update':
        final i = rules.indexWhere((r) => r['id'] == payload['id']);
        if (i < 0) {
          throw const BackendException('NOT_FOUND', 'Fixture rule not found.');
        }
        rules[i] = {...rules[i], ...payload}..remove('expected_version');
      case 'rules.delete':
        rules.removeWhere((r) => r['id'] == payload['id']);
      default:
        throw const BackendException(
          'UNSUPPORTED',
          'Not implemented by the development fixture.',
        );
    }
    version++;
    return {'policy_version': version, 'committed': true};
  }

  @override
  Future<void> close() async {}
}
