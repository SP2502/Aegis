import 'package:flutter/material.dart';

import '../../core/backend/controller.dart';
import '../../core/backend/models.dart';
import '../../design/components.dart';
import '../../design/theme.dart';

class IntelligencePage extends StatelessWidget {
  const IntelligencePage({super.key, required this.controller});

  final BackendController controller;

  @override
  Widget build(BuildContext context) {
    final s = controller.snapshot;
    final d = s.dataset;
    final p = context.palette;
    final checking = d.update == 'CHECKING';
    String reported(String key) {
      final value = textOf(d.raw, key, '');
      return value.isEmpty ? 'Not reported' : value;
    }

    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        SectionCard(
          title: 'Blocklist',
          trailing: StatusPill(
            !s.connected
                ? 'Unavailable'
                : d.verified
                ? 'Verified'
                : 'Not verified',
            tone: !s.connected
                ? Tone.neutral
                : d.verified
                ? Tone.good
                : Tone.warn,
          ),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(
                s.connected && d.count != null
                    ? '${numberLabel(d.count)} websites'
                    : 'No list information',
                style: context.text.headlineMedium,
              ),
              const SizedBox(height: 4),
              Text(
                d.verified
                    ? 'The list is stored on this PC. Its digital signature matches the publisher’s, so it has not been altered.'
                    : 'Aegis only blocks from a list whose signature it has verified.',
                style: context.text.bodyMedium?.copyWith(color: p.muted),
              ),
              const SizedBox(height: 16),
              InfoRow('Published', dateLabel(d.raw['created_at'])),
              InfoRow(
                'Last checked for updates',
                dateLabel(d.raw['last_checked']),
              ),
              InfoRow('Next automatic check', dateLabel(d.raw['next_check'])),
              const SizedBox(height: 16),
              FilledButton(
                onPressed: s.connected && !controller.mutating && !checking
                    ? () => backendAction(
                        context,
                        controller,
                        'intelligence.update',
                        {},
                        versioned: false,
                        elevatedCli: const ['intelligence', 'update'],
                        success: 'Looking for a newer blocklist…',
                      )
                    : null,
                child: Text(checking ? 'Checking…' : 'Check for updates'),
              ),
            ],
          ),
        ),
        const SizedBox(height: 16),
        DetailsPanel(
          title: 'Technical details',
          children: [
            InfoRow('Version', d.version?.toString() ?? 'Not reported'),
            InfoRow('Publisher key', reported('trusted_key_id')),
            InfoRow('Source', reported('trusted_repository')),
            InfoRow('Memory used', bytesLabel(d.raw['reader_bytes'])),
            InfoRow('Update state', readable(d.update)),
          ],
        ),
      ],
    );
  }
}
