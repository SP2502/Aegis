import 'package:flutter/material.dart';

import '../../core/backend/controller.dart';
import '../../core/backend/protection_state.dart';
import '../../design/components.dart';
import '../../design/icons.dart';
import '../../design/theme.dart';

class SafeSearchPage extends StatelessWidget {
  const SafeSearchPage({super.key, required this.controller});
  final BackendController controller;

  static const _names = {
    'google': ('Google', 'All country versions, such as google.co.in.'),
    'bing': ('Bing', 'Including search inside Microsoft Edge.'),
    'duckduckgo': ('DuckDuckGo', 'Always in strict mode.'),
    'brave': ('Brave Search', 'In every browser, not only Brave.'),
    'ecosia': ('Ecosia', 'Always in strict mode.'),
  };

  void _apply(BuildContext context, Set<String> chosen, {required bool less}) {
    final providers = chosen.toList()..sort();
    backendAction(
      context,
      controller,
      'safesearch.configure',
      {'enabled': providers.isNotEmpty, 'providers': providers},
      success: 'Safe search updated.',
      elevatedCli: providers.isEmpty
          ? ['safesearch', 'disable']
          : ['safesearch', 'enable', ...providers],
      confirm: less
          ? (
              'Turn this off?',
              'Explicit results can appear again. Windows will ask for administrator approval.',
            )
          : null,
    );
  }

  @override
  Widget build(BuildContext context) {
    final s = controller.snapshot;
    final safe = s.safeSearch;
    final active = safe.enabled ? safe.selected : const <String>{};
    final offered = _names.keys.where(safe.offers).toList();
    final missing = offered.where((id) => !active.contains(id)).length;
    final canAct = s.connected && !controller.mutating;

    Widget toggle(String id, String title, String subtitle, IconData icon) =>
        PolicySwitch(
          title: title,
          subtitle: subtitle,
          icon: icon,
          value: s.connected ? active.contains(id) : null,
          enabled: canAct,
          // A lock only stops turning one off.
          locked: s.policyLocked && active.contains(id),
          onChanged: (on) => _apply(
            context,
            on ? {...active, id} : ({...active}..remove(id)),
            less: !on,
          ),
        );

    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        if (s.connected && !safe.parentEnabled) ...[
          const NoteBar(
            'Website protection is switched off, so Safe search cannot work yet.',
            tone: Tone.warn,
          ),
          const SizedBox(height: 16),
        ],
        SectionCard(
          title: 'Search engines',
          subtitle:
              'Each one is held in its own strict mode, and the setting can’t be changed on the search page.',
          trailing: s.connected && missing > 1
              ? FilledButton(
                  onPressed: canAct
                      ? () => _apply(context, {
                          ...active,
                          ...searchEngines.where(safe.offers),
                        }, less: false)
                      : null,
                  child: const Text('Turn on all'),
                )
              : null,
          child: Column(
            children: [
              for (final id in s.connected ? offered : ['google', 'bing'])
                toggle(id, _names[id]!.$1, _names[id]!.$2, AegisIcons.search),
            ],
          ),
        ),
        if (safe.offers('youtube')) ...[
          const SizedBox(height: 16),
          SectionCard(
            title: 'Video',
            child: toggle(
              'youtube',
              'YouTube Restricted Mode',
              'Hides videos marked as mature. It also hides comments and some ordinary videos.',
              AegisIcons.enable,
            ),
          ),
        ],
        const SizedBox(height: 16),
        SectionCard(
          title: 'Is it working?',
          subtitle: 'Aegis can test its own answer for each one.',
          trailing: StatusPill(
            !s.connected
                ? 'Unavailable'
                : safe.localVerified
                ? 'Tested'
                : 'Not tested yet',
            verified: s.connected && safe.localVerified,
          ),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              InfoRow('Last test', dateLabel(safe.raw['last_verified_at'])),
              const SizedBox(height: 12),
              OutlinedButton(
                onPressed: canAct
                    ? () => backendAction(
                        context,
                        controller,
                        'safesearch.verify',
                        {},
                        versioned: false,
                        success: 'Safe search test finished.',
                        elevatedCli: ['safesearch', 'verify'],
                      )
                    : null,
                child: const Text('Test Safe search'),
              ),
            ],
          ),
        ),
        const SizedBox(height: 16),
        DetailsPanel(
          title: 'What this covers',
          children: [
            Text(
              'Aegis uses the strict addresses these companies publish for schools and families. '
              'Search engines that are not listed here still show explicit pictures. You can block them in My websites.',
              style: context.text.bodyMedium,
            ),
          ],
        ),
      ],
    );
  }
}
