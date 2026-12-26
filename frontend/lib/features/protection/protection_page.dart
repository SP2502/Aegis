import 'package:flutter/material.dart';

import '../../core/backend/controller.dart';
import '../../core/backend/protection_state.dart';
import '../../design/components.dart';
import '../overview/turn_on.dart';
import '../../design/icons.dart';

class ProtectionPage extends StatelessWidget {
  const ProtectionPage({
    super.key,
    required this.controller,
    required this.openSafeSearch,
    required this.openRules,
    this.openAccountability,
  });

  final BackendController controller;
  final VoidCallback openSafeSearch, openRules;
  final VoidCallback? openAccountability;

  static const _categories = [
    (
      'adult',
      'Adult content',
      'Porn and other explicit websites.',
      AegisIcons.adult,
    ),
    (
      'gambling',
      'Gambling',
      'Online casinos, sports betting and lotteries.',
      AegisIcons.gambling,
    ),
    (
      'malware',
      'Malware',
      'Websites known to spread or control harmful software.',
      AegisIcons.malware,
    ),
    (
      'phishing',
      'Phishing',
      'Fake websites that try to steal passwords or money.',
      AegisIcons.phishing,
    ),
  ];

  @override
  Widget build(BuildContext context) {
    final s = controller.snapshot;
    final view = controller.protection;

    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        if (s.connected && !view.isOn) ...[
          NoteBar(
            '${view.title}. These choices take effect once filtering is on.',
            icon: AegisIcons.info,
            tone: Tone.warn,
            action:
                view.action == ProtectionAction.turnOn &&
                    s.supports('network.activate')
                ? TextButton(
                    onPressed: controller.mutating
                        ? null
                        : () => turnOnFiltering(context, controller),
                    child: const Text('Turn on filtering'),
                  )
                : null,
          ),
          const SizedBox(height: 16),
        ],
        SectionCard(
          title: 'Porn and explicit content',
          subtitle: !s.connected
              ? 'Connect to the background service to see your choices.'
              : s.dataset.verified
              ? 'Checked on this PC. Nobody is told what you try to open.'
              : 'The list of adult sites isn’t loaded yet.',
          child: Column(
            children: [
              _toggle(context, _categories.first),
              ChevronActionTile(
                icon: AegisIcons.pictures,
                title: 'Pictures and videos in search',
                subtitle: !s.connected
                    ? null
                    : s.safeSearch.enabled
                    ? 'Filtered in ${s.safeSearch.selected.map(readable).join(', ')}'
                    : 'Not filtered',
                onTap: openSafeSearch,
              ),
              ChevronActionTile(
                icon: AegisIcons.website,
                title: 'Other websites that tempt you',
                subtitle: 'Block Reddit, X or anything else you choose',
                onTap: openRules,
              ),
            ],
          ),
        ),
        const SizedBox(height: 16),
        DetailsPanel(
          title: 'Also block gambling, scams and harmful sites',
          children: [
            for (final category in _categories.skip(1))
              _toggle(context, category),
          ],
        ),
      ],
    );
  }

  Widget _toggle(
    BuildContext context,
    (String, String, String, IconData) category,
  ) {
    final s = controller.snapshot;
    final (id, title, subtitle, icon) = category;
    return PolicySwitch(
      title: title,
      subtitle: subtitle,
      icon: icon,
      value: s.connected ? s.categories.enabled[id] : null,
      enabled: s.connected && !controller.mutating,
      locked: s.policyLocked,
      onChanged: (value) => backendAction(
        context,
        controller,
        'protection.setCategoryEnabled',
        {'category': id, 'enabled': value},
        success: value
            ? '$title is now blocked.'
            : '$title is no longer blocked.',
        elevatedCli: ['protection', value ? 'enable' : 'disable', id],
        confirm: value
            ? null
            : (
                'Stop blocking $title?',
                'These websites will open again on this PC. Windows will ask for administrator approval.',
              ),
      ),
    );
  }
}
