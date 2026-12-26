import 'dart:convert';

import 'package:flutter/foundation.dart';
import 'package:shared_preferences/shared_preferences.dart';

/// What is usually underneath an urge.
enum Feeling {
  bored('Bored', 'when you’re bored'),
  lonely('Lonely', 'when you’re lonely'),
  stressed('Stressed', 'when you’re stressed'),
  tired('Tired', 'when you’re tired'),
  sad('Sad', 'when you’re sad'),
  curious('Just curious', 'out of curiosity');

  const Feeling(this.label, this.phrase);
  final String label, phrase;
}

@immutable
class UrgeEvent {
  const UrgeEvent(this.at, this.passed, [this.feeling]);
  final DateTime at;
  final bool passed;
  final Feeling? feeling;

  Map<String, dynamic> toJson() => {
    'at': at.toIso8601String(),
    'passed': passed,
    if (feeling != null) 'feeling': feeling!.name,
  };

  static UrgeEvent? fromJson(Object? value) {
    if (value is! Map) return null;
    final at = DateTime.tryParse('${value['at']}');
    final passed = value['passed'];
    if (at == null || passed is! bool) return null;
    return UrgeEvent(
      at,
      passed,
      Feeling.values.where((f) => f.name == value['feeling']).firstOrNull,
    );
  }
}

enum DayMark { untracked, clean, slip, today, future }

/// The person's own record. It stays on this PC, is never sent to the service,
/// and says nothing about what is blocked.
class Journey extends ChangeNotifier {
  Journey(this.store, {DateTime Function()? now}) : _now = now ?? DateTime.now {
    try {
      reason = store?.getString(_reason) ?? '';
      start = DateTime.tryParse(store?.getString(_start) ?? '');
      first = DateTime.tryParse(store?.getString(_first) ?? '') ?? start;
      beaten = store?.getInt(_beaten) ?? 0;
      longest = store?.getInt(_longest) ?? 0;
      final saved = jsonDecode(store?.getString(_events) ?? '[]');
      if (saved is List) {
        events.addAll(saved.map(UrgeEvent.fromJson).nonNulls);
      }
    } catch (_) {
      /* Unreadable storage starts empty; the app still works. */
    }
  }

  static const prefix = 'journey_';
  static const _reason = '${prefix}reason', _start = '${prefix}start';
  static const _first = '${prefix}first', _events = '${prefix}events';
  static const _beaten = '${prefix}beaten', _longest = '${prefix}longest';
  static const _kept = 500;
  static const milestones = [1, 3, 7, 14, 30, 60, 90, 180, 365];

  final SharedPreferences? store;
  final DateTime Function() _now;
  String reason = '';

  /// The current run, and the first day ever counted.
  DateTime? start, first;
  int beaten = 0, longest = 0;
  final List<UrgeEvent> events = [];

  bool get started => start != null;

  static DateTime dateOf(DateTime d) => DateTime(d.year, d.month, d.day);
  DateTime get today => dateOf(_now());

  static int _between(DateTime from, DateTime to) => DateTime.utc(
    to.year,
    to.month,
    to.day,
  ).difference(DateTime.utc(from.year, from.month, from.day)).inDays;

  /// The first day is day 1. Whole calendar days, so a clock change cannot
  /// add or lose one, and a start in the future counts as today.
  int get day {
    final from = start;
    if (from == null) return 0;
    final days = _between(from, today);
    return days < 0 ? 1 : days + 1;
  }

  /// Finished days in this run, and the best run including this one.
  int get finished => started ? day - 1 : 0;
  int get best => finished > longest ? finished : longest;

  int? get nextMilestone => milestones.where((m) => m > finished).firstOrNull;

  DayMark markOf(DateTime date) {
    final from = first;
    final ago = _between(date, today);
    if (ago < 0) return DayMark.future;
    if (from == null || _between(from, date) < 0) return DayMark.untracked;
    final slipped = events.any((e) => !e.passed && _between(e.at, date) == 0);
    if (slipped) return DayMark.slip;
    return ago == 0 ? DayMark.today : DayMark.clean;
  }

  int beatenOn(DateTime date) =>
      events.where((e) => e.passed && _between(e.at, date) == 0).length;

  /// One plain sentence about when urges come, once there is enough to say it.
  /// It needs five urges and a clear majority, so it never reads into noise.
  String? get pattern {
    if (events.length < 5) return null;
    String part(DateTime at) => switch (at.hour) {
      >= 5 && < 12 => 'in the morning',
      >= 12 && < 17 => 'in the afternoon',
      >= 17 && < 22 => 'in the evening',
      _ => 'late at night',
    };
    T? leader<T>(Iterable<T> values) {
      final counts = <T, int>{};
      for (final v in values) {
        counts[v] = (counts[v] ?? 0) + 1;
      }
      for (final e in counts.entries) {
        if (e.value * 2 > values.length) return e.key;
      }
      return null;
    }

    final when = leader(events.map((e) => part(e.at)));
    final felt = events.map((e) => e.feeling).nonNulls.toList();
    final why = felt.length < 5 ? null : leader(felt);
    if (when == null && why == null) return null;
    return 'Most of your urges come ${[?when, ?why?.phrase].join(', ')}.';
  }

  Future<void> begin() async {
    start = today;
    first ??= start;
    notifyListeners();
    await store?.setString(_start, start!.toIso8601String());
    await store?.setString(_first, first!.toIso8601String());
  }

  Future<void> setReason(String value) async {
    reason = value.trim();
    notifyListeners();
    await store?.setString(_reason, reason);
  }

  Future<void> _record(bool passed, Feeling? feeling) async {
    events.add(UrgeEvent(_now(), passed, feeling));
    if (events.length > _kept) events.removeRange(0, events.length - _kept);
    await store?.setString(
      _events,
      jsonEncode([for (final e in events) e.toJson()]),
    );
  }

  Future<void> urgePassed([Feeling? feeling]) async {
    beaten++;
    final saved = _record(true, feeling);
    notifyListeners();
    await saved;
    await store?.setInt(_beaten, beaten);
  }

  /// A slip restarts the days. The longest run and beaten urges are kept,
  /// because they still happened.
  Future<void> slipped([Feeling? feeling]) async {
    longest = best;
    final saved = _record(false, feeling);
    notifyListeners();
    await saved;
    await store?.setInt(_longest, longest);
    await begin();
  }
}
