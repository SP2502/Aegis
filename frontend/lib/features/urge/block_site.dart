import 'package:flutter/material.dart';

import '../../core/backend/controller.dart';
import '../../design/components.dart';
import '../overview/site_check.dart' show siteHost;

/// Blocks a website and everything under it. This is the one change that a
/// commitment always allows.
Future<bool> blockSite(
  BuildContext context,
  BackendController controller,
  String host,
) => backendAction(
  context,
  controller,
  'rules.add',
  {
    'domain': host,
    'match_scope': 'SUBDOMAINS',
    'action': 'BLOCK',
    'category': 'custom',
    'enabled': true,
  },
  success: '$host is blocked.',
  elevatedCli: [
    '--scope',
    'SUBDOMAINS',
    '--action',
    'BLOCK',
    'rules',
    'add',
    host,
  ],
  confirm: controller.snapshot.policyLocked
      ? (
          'Block $host?',
          'Your lock is on, so you can’t undo this without going through it. Windows will ask for administrator approval.',
        )
      : null,
);

class BlockSiteCard extends StatefulWidget {
  const BlockSiteCard({
    super.key,
    required this.controller,
    required this.title,
    required this.subtitle,
  });

  final BackendController controller;
  final String title, subtitle;

  @override
  State<BlockSiteCard> createState() => _BlockSiteCardState();
}

class _BlockSiteCardState extends State<BlockSiteCard> {
  final _input = TextEditingController();

  @override
  void dispose() {
    _input.dispose();
    super.dispose();
  }

  Future<void> _block() async {
    final host = siteHost(_input.text);
    if (host == null) {
      notice(context, 'Enter a website such as example.com.');
      return;
    }
    if (await blockSite(context, widget.controller, host) && mounted) {
      _input.clear();
    }
  }

  @override
  Widget build(BuildContext context) {
    final c = widget.controller;
    final canAct = c.snapshot.connected && !c.mutating;
    return SectionCard(
      title: widget.title,
      subtitle: widget.subtitle,
      child: Row(
        children: [
          Expanded(
            child: TextField(
              controller: _input,
              enabled: canAct,
              decoration: const InputDecoration(hintText: 'example.com'),
              onSubmitted: (_) => _block(),
            ),
          ),
          const SizedBox(width: 8),
          FilledButton(
            onPressed: canAct ? _block : null,
            child: const Text('Block it'),
          ),
        ],
      ),
    );
  }
}

/// Places that are not adult sites themselves but often lead there.
class WeakSpots extends StatefulWidget {
  const WeakSpots({super.key, required this.controller});
  final BackendController controller;

  @override
  State<WeakSpots> createState() => _WeakSpotsState();
}

class _WeakSpotsState extends State<WeakSpots> {
  static const _sites = [
    ('reddit.com', 'Reddit', 'Has large adult communities.'),
    ('x.com', 'X', 'Allows adult posts.'),
    ('tumblr.com', 'Tumblr', 'Image feeds that can turn adult.'),
    ('yandex.com', 'Yandex', 'Image search with no safe search from Aegis.'),
    ('search.yahoo.com', 'Yahoo Search', 'No safe search from Aegis.'),
  ];
  final _blocked = <String>{};

  @override
  Widget build(BuildContext context) {
    final c = widget.controller;
    final canAct = c.snapshot.connected && !c.mutating;
    return SectionCard(
      title: 'Common weak spots',
      subtitle:
          'Ordinary sites that often lead back to porn. Block the ones that are a problem for you.',
      child: Column(
        children: [
          for (final (host, name, why) in _sites)
            Padding(
              padding: const EdgeInsets.symmetric(vertical: 8),
              child: Row(
                children: [
                  Expanded(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Text(
                          name,
                          style: Theme.of(context).textTheme.titleMedium,
                        ),
                        Text(why, style: Theme.of(context).textTheme.bodySmall),
                      ],
                    ),
                  ),
                  const SizedBox(width: 16),
                  _blocked.contains(host)
                      ? const StatusPill('Blocked', verified: true)
                      : OutlinedButton(
                          onPressed: canAct
                              ? () async {
                                  if (await blockSite(context, c, host) &&
                                      mounted) {
                                    setState(() => _blocked.add(host));
                                  }
                                }
                              : null,
                          child: Text('Block $name'),
                        ),
                ],
              ),
            ),
        ],
      ),
    );
  }
}
