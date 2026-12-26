import 'package:flutter/material.dart';
import 'package:flutter/services.dart';

import '../design/theme.dart';
import '../features/overview/site_check.dart' show siteHost;
import '../design/icons.dart';

class Command {
  const Command(this.label, this.icon, this.run, {this.hint, this.words = ''});
  final String label, words;
  final String? hint;
  final IconData icon;
  final VoidCallback run;
}

/// Commands whose words all start something in the label or keywords.
List<Command> matchCommands(List<Command> commands, String query) {
  final wanted = query.toLowerCase().split(RegExp(r'\s+'))
    ..removeWhere((word) => word.isEmpty);
  return [
    for (final command in commands)
      if (wanted.every(
        (word) => '${command.label} ${command.words}'
            .toLowerCase()
            .split(' ')
            .any((part) => part.startsWith(word)),
      ))
        command,
  ];
}

/// Go anywhere, run an action, or type a website. Returns after it closes, so
/// a chosen command runs with the page itself in focus.
Future<void> showCommandBar(
  BuildContext context, {
  required List<Command> commands,
  required List<Command> Function(String host) forWebsite,
}) async {
  final chosen = await showDialog<Command>(
    context: context,
    barrierColor: Colors.black.withValues(alpha: 0.45),
    builder: (context) => _CommandBar(commands, forWebsite),
  );
  chosen?.run();
}

class _CommandBar extends StatefulWidget {
  const _CommandBar(this.commands, this.forWebsite);
  final List<Command> commands;
  final List<Command> Function(String host) forWebsite;

  @override
  State<_CommandBar> createState() => _CommandBarState();
}

class _CommandBarState extends State<_CommandBar> {
  String _query = '';
  int _index = 0;

  List<Command> get _results {
    final host = siteHost(_query);
    return [
      if (host != null) ...widget.forWebsite(host),
      ...matchCommands(widget.commands, _query),
    ];
  }

  void _move(int by) {
    final count = _results.length;
    if (count > 0) setState(() => _index = (_index + by) % count);
  }

  void _choose(Command command) => Navigator.pop(context, command);

  @override
  Widget build(BuildContext context) {
    final p = context.palette;
    final results = _results;
    return Container(
      alignment: Alignment.topCenter,
      padding: const EdgeInsets.only(top: 96),
      child: Material(
        color: p.surface,
        shape: RoundedRectangleBorder(
          borderRadius: AegisRadii.card,
          side: BorderSide(color: p.strong),
        ),
        clipBehavior: Clip.antiAlias,
        child: SizedBox(
          width: 560,
          child: CallbackShortcuts(
            bindings: {
              const SingleActivator(LogicalKeyboardKey.arrowDown): () =>
                  _move(1),
              const SingleActivator(LogicalKeyboardKey.arrowUp): () =>
                  _move(-1),
            },
            child: Column(
              mainAxisSize: MainAxisSize.min,
              children: [
                TextField(
                  autofocus: true,
                  style: context.text.bodyMedium?.copyWith(fontSize: 16),
                  decoration: const InputDecoration(
                    hintText: 'Go to a page, or type a website',
                    prefixIcon: Icon(AegisIcons.search, size: 20),
                    filled: false,
                    border: InputBorder.none,
                    enabledBorder: InputBorder.none,
                    focusedBorder: InputBorder.none,
                    contentPadding: EdgeInsets.symmetric(vertical: 18),
                  ),
                  onChanged: (value) => setState(() {
                    _query = value;
                    _index = 0;
                  }),
                  onSubmitted: (_) {
                    if (results.isNotEmpty) _choose(results[_index]);
                  },
                ),
                Divider(height: 1, color: p.border),
                if (results.isEmpty)
                  Padding(
                    padding: const EdgeInsets.all(20),
                    child: Text(
                      'Nothing matches. Try "blocklist", "theme" or example.com.',
                      style: context.text.bodySmall,
                    ),
                  )
                else
                  ConstrainedBox(
                    constraints: const BoxConstraints(maxHeight: 440),
                    child: ListView.builder(
                      padding: const EdgeInsets.all(8),
                      shrinkWrap: true,
                      itemCount: results.length,
                      itemBuilder: (context, i) => _row(p, results[i], i),
                    ),
                  ),
              ],
            ),
          ),
        ),
      ),
    );
  }

  Widget _row(AegisPalette p, Command command, int i) {
    final selected = i == _index;
    return Semantics(
      selected: selected,
      button: true,
      child: Material(
        color: selected ? p.raised : Colors.transparent,
        borderRadius: AegisRadii.control,
        clipBehavior: Clip.antiAlias,
        child: InkWell(
          onTap: () => _choose(command),
          onHover: (over) {
            if (over && _index != i) setState(() => _index = i);
          },
          child: Padding(
            padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 11),
            child: Row(
              children: [
                Icon(
                  command.icon,
                  size: 18,
                  color: selected ? p.accent : p.muted,
                ),
                const SizedBox(width: 12),
                Expanded(
                  child: Text(
                    command.label,
                    overflow: TextOverflow.ellipsis,
                    style: context.text.bodyMedium,
                  ),
                ),
                if (command.hint != null)
                  Text(command.hint!, style: context.text.bodySmall),
              ],
            ),
          ),
        ),
      ),
    );
  }
}
