import 'package:flutter/material.dart';

import '../../core/backend/controller.dart';
import '../../core/backend/models.dart';
import '../../core/backend/protection_state.dart';
import '../../core/journey.dart';
import '../../design/components.dart';
import '../../design/icons.dart';
import '../../design/theme.dart';
import 'first_steps.dart';
import 'horizon.dart';
import 'reason_card.dart';
import 'turn_on.dart';

class OverviewPage extends StatelessWidget {
  const OverviewPage({
    super.key,
    required this.controller,
    required this.journey,
    required this.openProtection,
    required this.openHealth,
    required this.openUrge,
    this.openSafeSearch,
    this.openAccountability,
    this.openProgress,
  });

  final BackendController controller;
  final Journey journey;
  final VoidCallback openProtection, openHealth, openUrge;
  final VoidCallback? openSafeSearch, openAccountability, openProgress;

  @override
  Widget build(BuildContext context) => ListenableBuilder(
    listenable: journey,
    builder: (context, _) {
      final s = controller.snapshot;
      final suggestion = Suggestion.next(s);
      final reason = ReasonCard(journey: journey);
      final next = FirstSteps.needed(controller, journey)
          ? FirstSteps(
              controller: controller,
              journey: journey,
              openCommitment: openAccountability,
            )
          : suggestion == null
          ? null
          : _SuggestionPanel(
              suggestion,
              onTap: switch (suggestion.target) {
                SuggestionTarget.protection => openProtection,
                SuggestionTarget.safeSearch => openSafeSearch,
                SuggestionTarget.accountability => openAccountability,
                SuggestionTarget.health => openHealth,
              },
            );
      return Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          _Hero(
            controller: controller,
            journey: journey,
            view: controller.protection,
            openHealth: openHealth,
            openUrge: openUrge,
            facts: s.connected ? _facts(s) : const [],
          ),
          const SizedBox(height: 16),
          LayoutBuilder(
            builder: (context, constraints) {
              if (next == null) return reason;
              if (constraints.maxWidth < 820) {
                return Column(
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: [reason, const SizedBox(height: 16), next],
                );
              }
              return IntrinsicHeight(
                child: Row(
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: [
                    Expanded(flex: 5, child: reason),
                    const SizedBox(width: 16),
                    Expanded(flex: 4, child: next),
                  ],
                ),
              );
            },
          ),
        ],
      );
    },
  );

  List<_Fact> _facts(BackendSnapshot s) {
    final live = controller.protection.isOn;
    final offered = searchEngines.where(s.safeSearch.offers).length;
    final covered = s.safeSearch.enabled
        ? searchEngines.where(s.safeSearch.selected.contains).length
        : 0;
    final guard = objectOf(s.coverage['guard']);
    final hours = guard['cooldown_hours'];
    return [
      _Fact('Porn sites', live ? 'Blocked' : 'Not blocked', openProtection),
      _Fact(
        'Pictures in search',
        !live || covered == 0
            ? 'Not filtered'
            : covered == offered
            ? 'Filtered'
            : 'Filtered in $covered of $offered',
        openSafeSearch,
      ),
      _Fact(
        'My lock',
        guard['locked'] is! bool
            ? (s.policyLocked ? 'On' : 'Unknown')
            : guard['locked'] != true
            ? 'Not set'
            : guard['partner_managed'] == true
            ? 'With a partner'
            : hours is int && hours > 0
            ? '$hours-hour wait'
            : 'On',
        openAccountability,
      ),
      _Fact('Urges beaten', '${journey.beaten}', openProgress ?? openUrge),
    ];
  }
}

class _Fact {
  const _Fact(this.label, this.value, this.onTap);
  final String label, value;
  final VoidCallback? onTap;
}

/// The answer, on the horizon. It is a night scene in both themes.
class _Hero extends StatelessWidget {
  const _Hero({
    required this.controller,
    required this.journey,
    required this.openUrge,
    required this.view,
    required this.openHealth,
    required this.facts,
  });

  final BackendController controller;
  final Journey journey;
  final ProtectionView view;
  final VoidCallback openHealth, openUrge;
  final List<_Fact> facts;

  @override
  Widget build(BuildContext context) => Theme(
    data: aegisTheme(Brightness.dark),
    child: Builder(
      builder: (context) => Horizon(
        level: view.level,
        child: ConstrainedBox(
          constraints: const BoxConstraints(minHeight: 420),
          child: Padding(
            padding: const EdgeInsets.fromLTRB(36, 36, 36, 20),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              mainAxisAlignment: MainAxisAlignment.spaceBetween,
              children: [
                _message(context),
                if (facts.isNotEmpty)
                  Padding(
                    padding: const EdgeInsets.only(top: 32),
                    // Hover and focus fill the padding, text aligns above.
                    child: Transform.translate(
                      offset: const Offset(-14, 0),
                      child: Row(
                        children: [
                          for (final fact in facts)
                            Expanded(child: _FactTile(fact)),
                        ],
                      ),
                    ),
                  ),
              ],
            ),
          ),
        ),
      ),
    ),
  );

  Widget _message(BuildContext context) {
    final p = context.palette;
    final verifiedAt = controller.snapshot.network['last_verified_at'];
    // Days are only the headline while they are really protected.
    final days = view.isOn && journey.started;
    final title = days ? 'Day ${journey.day}' : view.title;
    final turnOn =
        view.action == ProtectionAction.turnOn &&
        controller.snapshot.supports('network.activate');
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Semantics(
          header: true,
          liveRegion: true,
          child: AnimatedSwitcher(
            duration: context.motion(320),
            layoutBuilder: (current, previous) => Stack(
              alignment: Alignment.centerLeft,
              children: [...previous, ?current],
            ),
            child: Text(
              title,
              key: ValueKey(title),
              style: context.text.headlineLarge?.copyWith(
                fontSize: days ? 72 : 46,
                height: 1.05,
                letterSpacing: days ? -2.4 : -1.4,
              ),
            ),
          ),
        ),
        const SizedBox(height: 12),
        ConstrainedBox(
          constraints: const BoxConstraints(maxWidth: 500),
          child: Text(
            days ? '${_ahead(journey)} ${view.detail}' : view.detail,
            style: context.text.bodyMedium?.copyWith(
              fontSize: 15,
              height: 1.5,
              color: const Color(0xFFD3D9E8),
            ),
          ),
        ),
        const SizedBox(height: 22),
        Wrap(
          spacing: 10,
          runSpacing: 10,
          crossAxisAlignment: WrapCrossAlignment.center,
          children: [
            if (view.isOn)
              FilledButton.icon(
                onPressed: openUrge,
                icon: const Icon(AegisIcons.urgeOn, size: 18),
                label: const Text('I’m having an urge'),
              ),
            if (turnOn)
              FilledButton(
                onPressed: controller.mutating
                    ? null
                    : () => turnOnFiltering(context, controller),
                child: Text(
                  controller.mutating
                      ? 'Waiting for Windows…'
                      : 'Turn on filtering',
                ),
              ),
            if (view.action == ProtectionAction.openHealth)
              FilledButton(
                onPressed: openHealth,
                child: const Text('Fix a problem'),
              ),
            if (view.action == ProtectionAction.retry)
              FilledButton(
                onPressed: controller.refreshing ? null : controller.refresh,
                child: const Text('Try again'),
              ),
            if (controller.snapshot.connected)
              TextButton(
                style: TextButton.styleFrom(
                  backgroundColor: Colors.white.withValues(alpha: 0.08),
                  foregroundColor: p.text,
                ),
                onPressed: () => showCoverageDetails(context, controller),
                child: Text(
                  view.isOn && verifiedAt is String
                      ? 'Confirmed ${_when(verifiedAt)}'
                      : 'How this is checked',
                ),
              ),
          ],
        ),
      ],
    );
  }

  static String _ahead(Journey journey) {
    final next = journey.nextMilestone;
    if (next == null) return 'More than a year behind you.';
    final left = next - journey.finished;
    return '${left == 1 ? 'One more day' : '$left more days'} to ${next == 1 ? 'your first full day' : '$next days'}.';
  }

  static String _when(String value) {
    final at = DateTime.tryParse(value)?.toLocal();
    if (at == null) return dateLabel(value);
    final now = DateTime.now();
    final time = dateLabel(value).split(' ').last;
    return at.year == now.year && at.month == now.month && at.day == now.day
        ? 'today at $time'
        : dateLabel(value);
  }
}

class _FactTile extends StatelessWidget {
  const _FactTile(this.fact);
  final _Fact fact;

  @override
  Widget build(BuildContext context) => Material(
    color: Colors.transparent,
    child: InkWell(
      onTap: fact.onTap,
      borderRadius: AegisRadii.tile,
      child: Padding(
        padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 12),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Text(
              fact.label,
              style: context.text.bodySmall?.copyWith(
                color: const Color(0xFFD3D9E8),
              ),
            ),
            const SizedBox(height: 3),
            Text(
              fact.value,
              maxLines: 1,
              overflow: TextOverflow.ellipsis,
              style: context.text.titleMedium?.copyWith(
                fontSize: 16,
                fontWeight: FontWeight.w600,
              ),
            ),
          ],
        ),
      ),
    ),
  );
}

class _SuggestionPanel extends StatelessWidget {
  const _SuggestionPanel(this.suggestion, {required this.onTap});
  final Suggestion suggestion;
  final VoidCallback? onTap;

  @override
  Widget build(BuildContext context) => SectionCard(
    title: suggestion.title,
    subtitle: suggestion.detail,
    child: Align(
      alignment: Alignment.centerLeft,
      child: OutlinedButton(onPressed: onTap, child: Text(suggestion.button)),
    ),
  );
}
