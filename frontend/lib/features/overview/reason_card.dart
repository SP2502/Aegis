import 'package:flutter/material.dart';

import '../../core/journey.dart';
import '../../design/components.dart';
import '../../design/theme.dart';

/// The person's own words, shown back to them when it is hard.
class ReasonCard extends StatefulWidget {
  const ReasonCard({super.key, required this.journey});
  final Journey journey;

  @override
  State<ReasonCard> createState() => _ReasonCardState();
}

class _ReasonCardState extends State<ReasonCard> {
  late final _input = TextEditingController(text: widget.journey.reason);
  late bool _editing = widget.journey.reason.isEmpty;

  @override
  void dispose() {
    _input.dispose();
    super.dispose();
  }

  void _save() {
    widget.journey.setReason(_input.text);
    setState(() => _editing = widget.journey.reason.isEmpty);
  }

  @override
  Widget build(BuildContext context) => SectionCard(
    title: 'Why you’re doing this',
    subtitle: _editing
        ? 'In your own words. Aegis shows it to you during an urge. It never leaves this PC.'
        : null,
    trailing: _editing
        ? null
        : TextButton(
            onPressed: () => setState(() => _editing = true),
            child: const Text('Change'),
          ),
    child: _editing
        ? Row(
            children: [
              Expanded(
                child: TextField(
                  controller: _input,
                  maxLength: 160,
                  decoration: const InputDecoration(
                    hintText: 'I want to…',
                    counterText: '',
                  ),
                  onSubmitted: (_) => _save(),
                ),
              ),
              const SizedBox(width: 8),
              OutlinedButton(onPressed: _save, child: const Text('Save')),
            ],
          )
        : Text(
            '“${widget.journey.reason}”',
            style: context.text.titleLarge?.copyWith(
              fontWeight: FontWeight.w500,
              height: 1.4,
            ),
          ),
  );
}
