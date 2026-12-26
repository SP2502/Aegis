import 'package:flutter/material.dart';

import '../../core/journey.dart';
import '../../design/components.dart';
import '../../design/theme.dart';

String daysLabel(int days) => days == 1 ? '1 day' : '$days days';

/// The person's days as they happened. A slip is one square, not a zero.
class ProgressPage extends StatelessWidget {
  const ProgressPage({
    super.key,
    required this.journey,
    required this.openUrge,
  });
  final Journey journey;
  final VoidCallback openUrge;

  @override
  Widget build(BuildContext context) => ListenableBuilder(
    listenable: journey,
    builder: (context, _) {
      if (!journey.started) {
        return SectionCard(
          title: 'Your days start when you say so',
          subtitle:
              'Aegis draws one square for each day. It counts only what you tell it, and it stays on this PC.',
          child: Align(
            alignment: Alignment.centerLeft,
            child: FilledButton(
              onPressed: journey.begin,
              child: const Text('Start counting my days'),
            ),
          ),
        );
      }
      final next = journey.nextMilestone;
      final pattern = journey.pattern;
      return Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          SectionCard(
            title: journey.finished == 0
                ? 'Today is day one'
                : '${daysLabel(journey.finished)} behind you',
            subtitle: next == null
                ? 'More than a year. You know how to do this now.'
                : journey.finished == 0
                ? 'Finish today and you have your first full day.'
                : '${daysLabel(next - journey.finished)} until ${daysLabel(next)}.',
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                if (next != null) ...[
                  ClipRRect(
                    borderRadius: AegisRadii.pill,
                    child: LinearProgressIndicator(
                      value: journey.finished / next,
                      minHeight: 8,
                      color: context.palette.accent,
                      backgroundColor: context.palette.raised,
                      semanticsLabel: 'Progress to ${daysLabel(next)}',
                    ),
                  ),
                  const SizedBox(height: 28),
                ],
                _Calendar(journey: journey),
              ],
            ),
          ),
          const SizedBox(height: 16),
          SectionCard(
            title: 'What you’ve learned about yourself',
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  pattern ??
                      'After a few urges, Aegis can show when they usually come and what is behind them. Tell it how you feel in Urge help.',
                  style: pattern == null
                      ? context.text.bodyMedium?.copyWith(
                          color: context.palette.muted,
                        )
                      : context.text.titleLarge?.copyWith(height: 1.4),
                ),
                if (pattern != null) ...[
                  const SizedBox(height: 6),
                  Text(
                    'Plan something else for that moment before it arrives.',
                    style: context.text.bodyMedium?.copyWith(
                      color: context.palette.muted,
                    ),
                  ),
                ],
                const SizedBox(height: 16),
                InfoRow('Longest run', daysLabel(journey.best)),
                InfoRow('Urges beaten', '${journey.beaten}'),
                InfoRow(
                  'Counting since',
                  dateLabel(journey.first!.toIso8601String()).split(' ').first,
                ),
                const SizedBox(height: 12),
                OutlinedButton(
                  onPressed: openUrge,
                  child: const Text('Open urge help'),
                ),
              ],
            ),
          ),
        ],
      );
    },
  );
}

class _Calendar extends StatelessWidget {
  const _Calendar({required this.journey});
  final Journey journey;

  static const _weeks = 16;
  static const _months = [
    'Jan',
    'Feb',
    'Mar',
    'Apr',
    'May',
    'Jun',
    'Jul',
    'Aug',
    'Sep',
    'Oct',
    'Nov',
    'Dec',
  ];

  @override
  Widget build(BuildContext context) {
    final p = context.palette;
    final today = journey.today;
    // Weeks start on Monday, and the last column holds today.
    final monday = DateTime(
      today.year,
      today.month,
      today.day - (today.weekday - 1) - 7 * (_weeks - 1),
    );
    DateTime at(int week, int weekday) =>
        DateTime(monday.year, monday.month, monday.day + week * 7 + weekday);

    Widget square(DateTime date) {
      final mark = journey.markOf(date);
      final beaten = journey.beatenOn(date);
      final text = switch (mark) {
        DayMark.clean => 'A day behind you',
        DayMark.slip => 'You slipped, and carried on',
        DayMark.today => 'Today',
        DayMark.untracked => 'Before you started',
        DayMark.future => '',
      };
      final cell = Container(
        width: 26,
        height: 26,
        decoration: BoxDecoration(
          borderRadius: const BorderRadius.all(Radius.circular(7)),
          color: switch (mark) {
            DayMark.clean => p.accent,
            DayMark.untracked => p.raised,
            _ => Colors.transparent,
          },
          border: switch (mark) {
            DayMark.today => Border.all(color: p.accent, width: 2),
            DayMark.slip => Border.all(color: p.muted, width: 1.5),
            _ => null,
          },
        ),
        alignment: Alignment.center,
        child: beaten == 0
            ? null
            : Text(
                '$beaten',
                style: TextStyle(
                  fontFamily: 'Inter',
                  fontSize: 12,
                  fontWeight: FontWeight.w700,
                  color: mark == DayMark.clean
                      ? (p.dark ? const Color(0xFF3A1D0A) : Colors.white)
                      : p.text,
                ),
              ),
      );
      if (mark == DayMark.future) return const SizedBox(width: 26, height: 26);
      final day = '${date.day} ${_months[date.month - 1]}';
      return Tooltip(
        message:
            '$day: $text${beaten == 0
                ? ''
                : beaten == 1
                ? ', one urge beaten'
                : ', $beaten urges beaten'}',
        child: cell,
      );
    }

    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        SingleChildScrollView(
          scrollDirection: Axis.horizontal,
          reverse: true,
          child: Row(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              for (var week = 0; week < _weeks; week++)
                Padding(
                  padding: const EdgeInsets.only(right: 6),
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      SizedBox(
                        width: 26,
                        height: 20,
                        child: OverflowBox(
                          maxWidth: 40,
                          alignment: Alignment.centerLeft,
                          child: Text(
                            week == 0 ||
                                    at(week, 0).month != at(week - 1, 0).month
                                ? _months[at(week, 0).month - 1]
                                : '',
                            style: context.text.bodySmall,
                          ),
                        ),
                      ),
                      for (var weekday = 0; weekday < 7; weekday++)
                        Padding(
                          padding: const EdgeInsets.only(bottom: 6),
                          child: square(at(week, weekday)),
                        ),
                    ],
                  ),
                ),
            ],
          ),
        ),
        const SizedBox(height: 10),
        Text(
          'Filled squares are days behind you. An outline is a slip. Numbers are urges you beat that day.',
          style: context.text.bodySmall,
        ),
      ],
    );
  }
}
