import 'package:flutter/material.dart';

import '../../core/backend/controller.dart';
import '../../core/backend/models.dart';
import '../../core/journey.dart';
import '../../design/components.dart';
import '../../design/icons.dart';
import '../../design/theme.dart';

/// Three things that make the difference, in order. It disappears once done.
class FirstSteps extends StatelessWidget {
  const FirstSteps({
    super.key,
    required this.controller,
    required this.journey,
    required this.openCommitment,
  });
  final BackendController controller;
  final Journey journey;
  final VoidCallback? openCommitment;

  static bool _locked(BackendController c) =>
      c.snapshot.policyLocked ||
      objectOf(c.snapshot.coverage['guard'])['locked'] == true;

  /// Only once protection works; before that, turning it on is the only step.
  static bool needed(BackendController c, Journey journey) =>
      c.protection.isOn &&
      (journey.reason.isEmpty || !journey.started || !_locked(c));

  @override
  Widget build(BuildContext context) {
    final locked = _locked(controller);
    final steps = [
      (
        journey.reason.isNotEmpty,
        'Write down why',
        'You’ll see it when it’s hard. Use the box beside this.',
        null,
        null,
      ),
      (
        journey.started,
        'Start with today',
        'One day is enough to begin.',
        'Start day one',
        journey.begin,
      ),
      (
        locked,
        'Lock it while you’re strong',
        'So you can’t switch it off in a weak moment.',
        'Set my lock',
        openCommitment,
      ),
    ];
    final current = steps.indexWhere((s) => !s.$1);
    return SectionCard(
      title: 'Three steps to begin',
      child: Column(
        children: [
          for (final (i, (done, title, detail, button, act)) in steps.indexed)
            Padding(
              padding: const EdgeInsets.symmetric(vertical: 8),
              child: Row(
                children: [
                  Icon(
                    done ? AegisIcons.good : AegisIcons.radioOff,
                    size: 20,
                    color: done
                        ? context.palette.success
                        : i == current
                        ? context.palette.accent
                        : context.palette.muted,
                    semanticLabel: done ? 'Done' : 'To do',
                  ),
                  const SizedBox(width: 14),
                  Expanded(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Text(
                          title,
                          style: context.text.titleMedium?.copyWith(
                            fontWeight: FontWeight.w600,
                            color: done ? context.palette.muted : null,
                          ),
                        ),
                        if (!done) Text(detail, style: context.text.bodySmall),
                      ],
                    ),
                  ),
                  if (!done && button != null) ...[
                    const SizedBox(width: 12),
                    OutlinedButton(onPressed: act, child: Text(button)),
                  ],
                ],
              ),
            ),
        ],
      ),
    );
  }
}
