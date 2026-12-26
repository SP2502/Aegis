import 'dart:io';

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';

import '../../core/backend/controller.dart';
import '../../core/backend/models.dart';
import '../../core/protocol/protocol.dart';
import '../../design/components.dart';
import '../../design/theme.dart';
import '../../design/icons.dart';

enum _Check {
  service('Background service', 'system.getHealth'),
  dns('Filter', 'dns.getStatus'),
  feed('Blocklist', 'intelligence.getDatasetInfo'),
  network('Windows connection', 'network.getStatus'),
  resources('Resources', 'system.getResources');

  const _Check(this.label, this.operation);
  final String label;
  final String operation;

  String describe(Json result) => switch (this) {
    service =>
      result['service_state'] == 'RUNNING'
          ? 'The backend responded and is running.'
          : 'Backend state: ${textOf(result, 'service_state')}.',
    dns =>
      result['running'] == false
          ? 'The local resolver is stopped.'
          : result['loopback_udp_verified'] == null
          ? 'The service reports a running local resolver. Update the service to run an active DNS probe.'
          : 'UDP ${result['loopback_udp_verified'] == true ? 'passed' : 'failed'} · '
                'TCP ${result['loopback_tcp_verified'] == true ? 'passed' : 'failed'}\n'
                '${textOf(result, 'listener')} · Direct loopback test',
    feed =>
      result['bundle_verified'] == true
          ? 'Signature and data verified · ${numberLabel(intOf(result, 'domain_count') ?? 0)} classified domains.'
          : result['bundle_verification'] == 'BUSY'
          ? 'Another feed verification is running. Try again when it finishes.'
          : result['available'] != true
          ? 'No signed bundle is loaded.'
          : result['bundle_verified'] == false
          ? 'The on-disk bundle did not match the verified active version. Check again after any feed update finishes.'
          : 'The loaded bundle reports a verified signature. Update the service to verify it from disk.',
    network => _networkDescription(result),
    resources => _resources(result),
  };
}

String _resources(Json state) {
  final heap = intOf(state, 'go_heap_alloc_bytes');
  final routines = intOf(state, 'go_goroutines');
  if (heap == null || routines == null) return 'Not reported';
  return '${bytesLabel(heap)} in use, $routines tasks';
}

String _networkStatus(Json state) => state['verified'] == true
    ? 'Verified'
    : state['recovery_required'] == true
    ? 'Recovery needed'
    : switch (state['state']) {
        'ISOLATED' => 'Isolated',
        'DISABLED' => 'Not attached',
        'DEGRADED' => 'Degraded',
        'ACTIVE' => 'Unverified',
        _ => 'Unavailable',
      };

String _networkDescription(Json state) => state['verified'] == true
    ? 'The sampled Windows DNS route passed verification.'
    : state['recovery_required'] == true
    ? 'Windows reports a DNS recovery issue.'
    : switch (state['state']) {
        'ISOLATED' =>
          'Test Mode uses direct loopback. Windows adapters are outside this test.',
        'DISABLED' => 'Aegis is not attached to Windows adapters.',
        'DEGRADED' => 'The Windows DNS route reports degraded coverage.',
        'ACTIVE' => 'The Windows DNS route is active and awaits verification.',
        _ => 'Windows DNS attachment status is unavailable.',
      };

class HealthPage extends StatefulWidget {
  const HealthPage({super.key, required this.controller});

  final BackendController controller;

  @override
  State<HealthPage> createState() => _HealthPageState();
}

class _HealthPageState extends State<HealthPage> {
  bool runningDiagnostics = false;

  Future<void> _runDiagnostics() => _runChecks(_Check.values);

  Future<void> _runChecks(List<_Check> checks) async {
    if (runningDiagnostics) return;
    setState(() => runningDiagnostics = true);
    // The third value is what may be shared: an error's code, never its text,
    // which could name a file or a website.
    final results = <(_Check, String, String)>[];
    try {
      for (final check in checks) {
        try {
          final result = requiredObjectOf(
            await widget.controller.client.call(check.operation),
            check.operation,
          );
          final text = check.describe(result);
          results.add((check, text, text));
        } on BackendException catch (error) {
          results.add((check, error.message, 'Failed: ${error.code}'));
        }
      }
      await widget.controller.refresh();
    } finally {
      if (mounted) setState(() => runningDiagnostics = false);
    }
    if (!mounted) return;
    await showDialog<void>(
      context: context,
      builder: (context) => AlertDialog(
        title: Text(checks.length == 1 ? checks.single.label : 'Check results'),
        content: SizedBox(
          width: 450,
          child: SingleChildScrollView(
            child: Column(
              mainAxisSize: MainAxisSize.min,
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                for (final (check, result, _) in results)
                  Padding(
                    padding: const EdgeInsets.only(bottom: AegisSpacing.md),
                    child: InfoRow(check.label, result),
                  ),
              ],
            ),
          ),
        ),
        actions: [
          TextButton(
            onPressed: () async {
              await Clipboard.setData(
                ClipboardData(
                  text: [
                    'Aegis health report',
                    'Windows: ${Platform.operatingSystemVersion}',
                    for (final (check, _, shared) in results)
                      '${check.label}: ${shared.replaceAll('\n', ' ')}',
                  ].join('\n'),
                ),
              );
              if (context.mounted) notice(context, 'Report copied.');
            },
            child: const Text('Copy report'),
          ),
          TextButton(
            onPressed: () => Navigator.pop(context),
            child: const Text('Done'),
          ),
        ],
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    final c = widget.controller;
    final s = c.snapshot;
    final p = context.palette;
    final dnsRunning = s.connected && s.health['dns_running'] == true;
    final repair = s.network['recovery_required'] == true;
    final canCheck = s.connected && !runningDiagnostics;

    final parts = [
      (
        'Background service',
        s.connected ? 'Running' : 'Not reachable',
        s.connected,
        s.connected
            ? 'Keeps filtering when this window is closed.'
            : 'Restart this PC. If it stays like this, run setup again.',
        _Check.service,
      ),
      (
        'Filter',
        !s.connected
            ? 'Unknown'
            : dnsRunning
            ? 'Running'
            : 'Stopped',
        dnsRunning,
        'Answers website lookups on this PC.',
        _Check.dns,
      ),
      (
        'Blocklist',
        !s.connected
            ? 'Unknown'
            : s.dataset.verified
            ? 'Verified'
            : 'Not verified',
        s.connected && s.dataset.verified,
        s.connected && s.dataset.count != null
            ? '${numberLabel(s.dataset.count)} websites'
            : 'No list information',
        _Check.feed,
      ),
      (
        'Windows connection',
        !s.connected ? 'Unknown' : c.protection.title,
        c.protection.isOn,
        s.connected ? c.protection.detail : 'Known once the service responds.',
        _Check.network,
      ),
    ];

    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        if (repair) ...[
          const NoteBar(
            'Restart this PC first. If this message stays, run "aegisctl --yes network recover" as administrator.',
            icon: AegisIcons.repair,
            tone: Tone.warn,
          ),
          const SizedBox(height: 16),
        ],
        SectionCard(
          title: 'Parts of Aegis',
          trailing: FilledButton(
            onPressed: canCheck ? _runDiagnostics : null,
            child: Text(runningDiagnostics ? 'Checking…' : 'Run full check'),
          ),
          child: Column(
            children: [
              for (final (index, part) in parts.indexed) ...[
                if (index > 0) Divider(height: 1, color: p.border),
                Padding(
                  padding: const EdgeInsets.symmetric(vertical: 12),
                  child: Row(
                    children: [
                      Icon(
                        part.$3
                            ? AegisIcons.good
                            : s.connected || index == 0
                            ? AegisIcons.problem
                            : AegisIcons.unknown,
                        size: 20,
                        color: part.$3
                            ? p.success
                            : s.connected || index == 0
                            ? p.warning
                            : p.muted,
                      ),
                      const SizedBox(width: 14),
                      Expanded(
                        child: Column(
                          crossAxisAlignment: CrossAxisAlignment.start,
                          children: [
                            Text(
                              part.$1,
                              style: context.text.bodyMedium?.copyWith(
                                fontWeight: FontWeight.w600,
                              ),
                            ),
                            Text(part.$4, style: context.text.bodySmall),
                          ],
                        ),
                      ),
                      const SizedBox(width: 16),
                      Text(
                        part.$2,
                        style: context.text.bodyMedium?.copyWith(
                          color: part.$3 ? p.text : p.muted,
                        ),
                      ),
                      const SizedBox(width: 8),
                      TextButton(
                        onPressed: canCheck
                            ? () => _runChecks([part.$5])
                            : null,
                        child: const Text('Check'),
                      ),
                    ],
                  ),
                ),
              ],
            ],
          ),
        ),
        const SizedBox(height: 16),
        SectionCard(
          title: 'Recent activity',
          subtitle:
              'Kept in memory only, and cleared when the service restarts.',
          child: s.events.isEmpty
              ? const EmptyState(
                  'Nothing yet',
                  'Changes to protection and connection problems appear here.',
                  icon: AegisIcons.history,
                )
              : Column(
                  children: [
                    for (final event in s.events.reversed.take(10))
                      InfoRow(dateLabel(event['at']), _eventText(event)),
                  ],
                ),
        ),
        const SizedBox(height: 16),
        DetailsPanel(
          title: 'Technical details',
          children: [
            InfoRow(
              'Service process',
              '${s.health['service_pid'] ?? 'Not reported'}',
            ),
            InfoRow(
              'Filter address',
              textOf(s.health, 'dns_listener', 'Not reported'),
            ),
            InfoRow('Windows DNS state', _networkStatus(s.network)),
            InfoRow(
              'Reason code',
              textOf(s.network, 'reason_code', 'Not reported'),
            ),
            InfoRow('Service memory', _resources(s.resources)),
          ],
        ),
      ],
    );
  }

  static String _eventText(Json event) => switch (textOf(
    event,
    'reason_code',
    '',
  )) {
    'CONTROL_HOST_STARTED' => 'The service started.',
    'CONTROL_HOST_STOPPING' => 'The service is stopping.',
    'WINDOWS_DNS_ATTACHED_BYPASS_POSSIBLE' => 'Filtering came on.',
    'VPN_DNS_FILTERED_BYPASS_POSSIBLE' => 'Filtering came on through your VPN.',
    'DNS_RESUME_VPN_FAILED' => 'Filtering through your VPN did not start.',
    'DNS_RESUME_PENDING' => 'Filtering is reconnecting.',
    'DNS_RESUME_WAITING_FOR_NETWORK' =>
      'The network went away. Filtering is waiting for it.',
    'DNS_RESUME_NETWORK_CONFLICT' =>
      'Filtering paused for a VPN or another network.',
    'DNS_RESUME_NETWORK_CHANGED' => 'The network changed.',
    final code when code.isNotEmpty => readable(code),
    _ => readable(textOf(event, 'type', 'Activity')),
  };
}
