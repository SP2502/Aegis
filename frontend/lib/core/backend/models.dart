import '../protocol/protocol.dart';

Json objectOf(Object? value) =>
    value is Map<String, dynamic> ? value : <String, dynamic>{};
Json requiredObjectOf(Object? value, String operation) {
  if (value is! Map<String, dynamic>) {
    throw BackendException(
      'INVALID_RESPONSE',
      '$operation returned a non-object result.',
    );
  }
  return value;
}

T requiredValue<T>(Json value, String key, String operation) {
  final field = value[key];
  if (field is! T) {
    throw BackendException(
      'INVALID_RESPONSE',
      '$operation returned an invalid $key field.',
    );
  }
  return field;
}

String textOf(Json value, String key, [String fallback = 'Unavailable']) =>
    value[key] is String ? value[key] as String : fallback;
int? intOf(Json value, String key) =>
    value[key] is int ? value[key] as int : null;

class CategoryDefinition {
  const CategoryDefinition({
    required this.id,
    required this.name,
    this.domains = 0,
    this.percentage = 0,
  });
  final String id, name;
  final int domains, percentage;
}

class CategoryState {
  const CategoryState(
    this.enabled,
    this.version, [
    this.definitions = const [],
  ]);
  final Map<String, bool> enabled;
  final int? version;
  final List<CategoryDefinition> definitions;
  factory CategoryState.fromJson(Json json) {
    if (json.isEmpty) return const CategoryState({}, null);
    final settings = requiredObjectOf(
      json['settings'],
      'protection.getCategories',
    );
    final enabled = <String, bool>{};
    for (final category in const ['adult', 'gambling', 'malware', 'phishing']) {
      final wireKey = '${category}_enabled';
      enabled[category] = requiredValue<bool>(
        settings,
        settings.containsKey(wireKey) ? wireKey : category,
        'protection.getCategories',
      );
    }
    final defs = <CategoryDefinition>[];
    if (json['definitions'] is List) {
      for (final item in json['definitions'] as List) {
        if (item is Map<String, dynamic>) {
          defs.add(
            CategoryDefinition(
              id: textOf(item, 'id', ''),
              name: textOf(item, 'name', ''),
              domains: intOf(item, 'domains') ?? 0,
              percentage: intOf(item, 'percentage') ?? 0,
            ),
          );
        }
      }
    }
    return CategoryState(
      Map.unmodifiable(enabled),
      requiredValue<int>(json, 'policy_version', 'protection.getCategories'),
      defs,
    );
  }
}

class DatasetState {
  DatasetState(this.raw);
  final Json raw;
  bool get available => raw['available'] == true;
  bool get verified => available && raw['signature_verified'] == true;
  int? get version => intOf(raw, 'dataset_version');
  int? get count => intOf(raw, 'domain_count');
  String get update => textOf(raw, 'update_status');
}

class SafeSearchState {
  SafeSearchState(this.raw);
  final Json raw;
  bool get enabled => raw['policy_enabled'] == true;
  bool get localVerified => raw['dns_mapping_verified'] == true;
  bool get parentEnabled => raw['parent_enabled'] == true;
  List<Json> get providers =>
      (raw['providers'] is List ? raw['providers'] as List : const [])
          .map(objectOf)
          .toList();
  bool offers(String id) => providers.any((p) => p['provider_id'] == id);
  Set<String> get selected => providers
      .where((p) => p['configured_enabled'] == true)
      .map((p) => textOf(p, 'provider_id', ''))
      .toSet();
}

class RuleRecord {
  const RuleRecord({
    required this.id,
    required this.domain,
    required this.scope,
    required this.action,
    required this.category,
    required this.enabled,
    required this.source,
    this.notes = '',
    this.createdAt = '',
  });
  factory RuleRecord.fromJson(Json j) => RuleRecord(
    id: requiredValue<String>(j, 'id', 'rules.list'),
    domain: requiredValue<String>(j, 'domain', 'rules.list'),
    scope: requiredValue<String>(j, 'match_scope', 'rules.list'),
    action: requiredValue<String>(j, 'action', 'rules.list'),
    category: requiredValue<String>(j, 'category', 'rules.list'),
    enabled: requiredValue<bool>(j, 'enabled', 'rules.list'),
    source: requiredValue<String>(j, 'source', 'rules.list'),
    notes: textOf(j, 'notes', ''),
    createdAt: textOf(j, 'created_at', ''),
  );
  final String id, domain, scope, action, category, source, notes, createdAt;
  final bool enabled;
  Json replacement(bool value) => {
    'id': id,
    'domain': domain,
    'match_scope': scope,
    'category': category,
    'action': action,
    'enabled': value,
    if (notes.isNotEmpty) 'notes': notes,
  };
}

class BackendSnapshot {
  BackendSnapshot({
    this.connected = false,
    this.sampledAt,
    Json? health,
    Json? coverage,
    Json? network,
    Json? resources,
    Json? categories,
    Json? dataset,
    Json? safeSearch,
    Json? capabilities,
    Json? configuration,
    Json? commitment,
    this.rules = const [],
    this.events = const [],
    this.errors = const {},
  }) : health = health ?? {},
       coverage = coverage ?? {},
       network = network ?? {},
       resources = resources ?? {},
       categories = CategoryState.fromJson(categories ?? {}),
       dataset = DatasetState(dataset ?? {}),
       safeSearch = SafeSearchState(safeSearch ?? {}),
       capabilities = capabilities ?? {},
       configuration = configuration ?? {},
       commitment = commitment ?? {};
  final bool connected;
  final DateTime? sampledAt;
  final Json health,
      coverage,
      network,
      resources,
      capabilities,
      configuration,
      commitment;
  final CategoryState categories;
  final DatasetState dataset;
  final SafeSearchState safeSearch;
  final List<RuleRecord> rules;
  final List<Json> events;
  final Map<String, BackendException> errors;
  bool get policyLocked =>
      commitment['locked'] == true ||
      {
        'ACTIVE',
        'CHANGE_REQUESTED',
        'COOLDOWN',
        'RECOVERY',
      }.contains(commitment['state']) ||
      (coverage['modules'] is List &&
          (coverage['modules'] as List).any(
            (m) =>
                objectOf(m)['feature_id'] == 'P09' &&
                objectOf(m)['configured_enabled'] == true,
          ));
  bool get rulesReadable => connected && !errors.containsKey('rules.list');
  bool supports(String op) =>
      capabilities['supported_operations'] is List &&
      (capabilities['supported_operations'] as List).contains(op);
}
