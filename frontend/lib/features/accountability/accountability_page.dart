import 'dart:io';

import 'package:flutter/material.dart';

import '../../core/backend/controller.dart';
import '../../core/backend/models.dart';
import '../../core/platform/elevation.dart';
import '../../core/protocol/protocol.dart';
import '../../design/components.dart';
import '../../design/theme.dart';
import 'guard_lab_actions.dart';
import '../../design/icons.dart';

enum _Mode { self, partner, off }

enum _Change {
  adult('DISABLE_ADULT_FILTER', 'disable-adult', 'Turn off adult filtering'),
  safeSearch('DISABLE_SAFESEARCH', 'disable-safesearch', 'Turn off SafeSearch'),
  uninstall('UNINSTALL', 'uninstall', 'Remove Aegis'),
  self('SWITCH_TO_COOLDOWN', 'switch-to-cooldown', 'Switch to self-commitment'),
  partner(
    'SWITCH_TO_PARTNER',
    'switch-to-partner',
    'Switch to partner-assisted',
  ),
  off('TURN_OFF_GUARD', 'turn-off-guard', 'End the commitment');

  const _Change(this.id, this.cli, this.label);
  final String id, cli, label;
}

class _ChoiceRow extends StatelessWidget {
  const _ChoiceRow({
    required this.label,
    required this.detail,
    required this.icon,
    required this.selected,
    required this.onTap,
  });

  final String label, detail;
  final IconData icon;
  final bool selected;
  final VoidCallback? onTap;

  @override
  Widget build(BuildContext context) {
    final p = context.palette;
    return Semantics(
      inMutuallyExclusiveGroup: true,
      checked: selected,
      child: Material(
        color: selected ? p.raised : Colors.transparent,
        shape: RoundedRectangleBorder(
          borderRadius: AegisRadii.tile,
          side: BorderSide(color: selected ? p.accent : p.border),
        ),
        clipBehavior: Clip.antiAlias,
        child: InkWell(
          onTap: onTap,
          child: Padding(
            padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 12),
            child: Row(
              children: [
                Icon(icon, size: 20, color: selected ? p.accent : p.muted),
                const SizedBox(width: 14),
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(
                        label,
                        style: context.text.bodyMedium?.copyWith(
                          fontWeight: FontWeight.w600,
                        ),
                      ),
                      Text(detail, style: context.text.bodySmall),
                    ],
                  ),
                ),
                Icon(
                  selected ? AegisIcons.radioOn : AegisIcons.radioOff,
                  size: 18,
                  color: selected ? p.accent : p.muted,
                ),
              ],
            ),
          ),
        ),
      ),
    );
  }
}

class AccountabilityPage extends StatefulWidget {
  const AccountabilityPage({
    super.key,
    this.reason = '',
    required this.controller,
    this.runAdmin = Elevation.run,
  });

  final BackendController controller;
  final Future<void> Function(List<String>) runAdmin;

  /// The person's own words, shown before they ask to loosen anything.
  final String reason;

  @override
  State<AccountabilityPage> createState() => _AccountabilityPageState();
}

class _AccountabilityPageState extends State<AccountabilityPage> {
  _Mode _mode = _Mode.self;
  int _hours = 2;
  bool _busy = false;

  Future<void> _run(
    List<String> args,
    String title,
    String message,
    String success,
  ) async {
    final lab = widget.controller.guardLab;
    if (_busy ||
        !await confirmAction(
          context,
          title,
          lab ? 'This change applies to the isolated test backend.' : message,
        ) ||
        !mounted) {
      return;
    }
    setState(() => _busy = true);
    try {
      await widget.controller.runElevatedAction(
        () => lab
            ? runGuardLabAction(context, widget.controller.client, args)
            : widget.runAdmin(args),
      );
      if (mounted) notice(context, success);
    } on BackendException catch (error) {
      if (mounted) notice(context, error.message);
    } finally {
      if (mounted) setState(() => _busy = false);
    }
  }

  Future<void> _openUninstaller() async {
    final programFiles = Platform.environment['ProgramFiles'];
    if (!Platform.isWindows || programFiles == null) return;
    try {
      await Process.start(
        '$programFiles\\AEGIS\\AegisUninstaller.exe',
        const [],
        mode: ProcessStartMode.detached,
      );
    } on ProcessException {
      if (mounted) notice(context, 'Open Aegis from Windows Installed apps.');
    }
  }

  @override
  Widget build(BuildContext context) {
    return ListenableBuilder(
      listenable: widget.controller,
      builder: (context, _) {
        final snapshot = widget.controller.snapshot;
        final guard = objectOf(snapshot.coverage['guard']);
        final known = guard['locked'] is bool;
        final locked = guard['locked'] == true;
        final partner = guard['partner_managed'] == true;
        final hours = guard['cooldown_hours'] as int? ?? 0;
        final supported = snapshot.supports('commitment.requestChange');
        final canAct =
            known &&
            supported &&
            !_busy &&
            !widget.controller.mutating &&
            !widget.controller.fixtureMode;
        final _Change? pending = _Change.values
            .where((item) => item.id == guard['pending_action'])
            .firstOrNull;
        final approval = guard['approval_state'];
        return Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            SectionCard(
              title: 'My lock',
              subtitle: !snapshot.connected
                  ? 'Connect to the background service to view your policy.'
                  : !known
                  ? 'Update the background service to manage your commitment here.'
                  : locked
                  ? 'Nothing can be loosened until the step you chose is complete. You can always block more.'
                  : 'Choose now what has to happen before any of this can be switched off.',
              trailing: StatusPill(
                !known
                    ? 'Unavailable'
                    : !locked
                    ? 'Off'
                    : partner
                    ? 'Partner-assisted'
                    : hours > 0
                    ? 'Self-commitment'
                    : 'Restricted',
                verified: known && locked,
              ),
              child: !known
                  ? Align(
                      alignment: Alignment.centerLeft,
                      child: OutlinedButton(
                        onPressed: widget.controller.refresh,
                        child: const Text('Refresh status'),
                      ),
                    )
                  : !locked
                  ? _enrollment(canAct)
                  : Text(
                      partner
                          ? 'Your partner approves each requested change with their passphrase.'
                          : hours > 0
                          ? 'Approved changes require a $hours-hour waiting period.'
                          : 'This installation uses a legacy policy.',
                    ),
            ),
            if (widget.controller.guardLab) ...[
              const SizedBox(height: AegisSpacing.lg),
              SectionCard(
                title: 'Test mode',
                subtitle:
                    'Connected to an isolated Aegis backend. Closing and reopening AegisDev starts a fresh session.',
                child: Text(
                  'Use a test passphrase. Your installed Guard and Windows DNS settings stay separate.',
                ),
              ),
            ],
            if (_busy) ...[
              const SizedBox(height: AegisSpacing.md),
              const LinearProgressIndicator(
                semanticsLabel: 'Waiting for administrator approval',
              ),
            ],
            if (pending != null) ...[
              const SizedBox(height: AegisSpacing.lg),
              _pendingRequest(pending, guard, canAct),
            ],
            if (locked && partner) ...[
              const SizedBox(height: AegisSpacing.lg),
              _partnerRecovery(guard, canAct),
            ],
            if (locked && (hours > 0 || partner)) ...[
              const SizedBox(height: AegisSpacing.lg),
              SectionCard(
                title: 'If you want to turn something off',
                subtitle: widget.reason.isEmpty
                    ? 'Is this you, or the urge? It will look different in ten minutes.'
                    : 'You wrote: “${widget.reason}”',
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: [
                    _protectionAction(
                      _Change.adult,
                      partner: partner,
                      enabled: snapshot.categories.enabled['adult'] == true,
                      pending: pending,
                      ready: approval == 'READY',
                      canAct: canAct,
                    ),
                    const Divider(),
                    _protectionAction(
                      _Change.safeSearch,
                      partner: partner,
                      enabled:
                          snapshot.safeSearch.raw['policy_enabled'] == true,
                      pending: pending,
                      ready: approval == 'READY',
                      canAct: canAct,
                    ),
                  ],
                ),
              ),
              if (guard['mode_changes'] == true) ...[
                const SizedBox(height: AegisSpacing.lg),
                _modeChanges(
                  partner: partner,
                  adultEnabled: snapshot.categories.enabled['adult'] == true,
                  pending: pending,
                  ready: approval == 'READY',
                  canAct: canAct,
                ),
              ],
            ],
            if (!widget.controller.guardLab &&
                !widget.controller.fixtureMode &&
                Platform.isWindows) ...[
              const SizedBox(height: AegisSpacing.lg),
              Align(
                alignment: AlignmentDirectional.centerStart,
                child: OutlinedButton(
                  onPressed: _busy ? null : _openUninstaller,
                  child: const Text('Open Aegis uninstaller'),
                ),
              ),
            ],
            if (widget.controller.guardLab &&
                locked &&
                (hours > 0 || partner)) ...[
              const SizedBox(height: AegisSpacing.lg),
              SectionCard(
                title: 'Test removal approval',
                subtitle:
                    'Runs the Guard check without removing any files or services.',
                child: OutlinedButton(
                  onPressed:
                      canAct &&
                          (pending == null ||
                              (pending == _Change.uninstall &&
                                  approval == 'READY'))
                      ? () => pending == _Change.uninstall
                            ? _run(
                                ['commitment', 'authorize-uninstall'],
                                'Apply the test removal approval?',
                                '',
                                'Test removal approved. No files or services were removed.',
                              )
                            : _run(
                                [
                                  'commitment',
                                  partner ? 'approve' : 'request',
                                  'uninstall',
                                ],
                                'Test removal authorization',
                                '',
                                partner
                                    ? 'Test partner approval saved.'
                                    : 'Test removal countdown started.',
                              )
                      : null,
                  child: Text(
                    pending == _Change.uninstall && approval == 'READY'
                        ? 'Apply test removal approval'
                        : 'Request test removal',
                  ),
                ),
              ),
            ],
          ],
        );
      },
    );
  }

  Widget _enrollment(bool canAct) {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        for (final (mode, label, detail, icon) in [
          (
            _Mode.self,
            'Self-commitment',
            'You wait 2 to 72 hours before anything can be turned off. Urges don’t last that long.',
            AegisIcons.wait,
          ),
          (
            _Mode.partner,
            'Partner-assisted',
            'Someone you trust approves changes with their own passphrase. Without them, it takes 7 days.',
            AegisIcons.partner,
          ),
          (
            _Mode.off,
            'No commitment for now',
            'You can switch everything off straight away, even in a weak moment.',
            AegisIcons.unlocked,
          ),
        ])
          Padding(
            padding: const EdgeInsets.only(bottom: 8),
            child: _ChoiceRow(
              label: label,
              detail: detail,
              icon: icon,
              selected: _mode == mode,
              onTap: canAct ? () => setState(() => _mode = mode) : null,
            ),
          ),
        if (!canAct && widget.controller.fixtureMode)
          Text(
            'Choices are switched off in this preview.',
            style: context.text.bodySmall,
          ),
        const SizedBox(height: AegisSpacing.lg),
        if (_mode == _Mode.off)
          const Text(
            'Porn stays blocked, but nothing stops you from unblocking it.',
          )
        else ...[
          if (_mode == _Mode.self)
            Padding(
              padding: const EdgeInsets.only(bottom: AegisSpacing.md),
              child: DropdownButtonFormField<int>(
                initialValue: _hours,
                decoration: const InputDecoration(labelText: 'Waiting period'),
                items: [
                  for (final hours in [2, 12, 24, 72])
                    DropdownMenuItem(value: hours, child: Text('$hours hours')),
                ],
                onChanged: canAct
                    ? (value) => setState(() => _hours = value ?? _hours)
                    : null,
              ),
            )
          else
            const Padding(
              padding: EdgeInsets.only(bottom: AegisSpacing.md),
              child: Text(
                'Have your partner enter and confirm their passphrase in the authorization window. Use at least 12 characters.',
              ),
            ),
          FilledButton(
            onPressed: !canAct
                ? null
                : () => _mode == _Mode.self
                      ? _run(
                          ['commitment', 'arm-cooldown', '$_hours'],
                          'Enable self-commitment',
                          'Aegis can’t be turned off, removed or updated until you ask and $_hours hours have passed. It also keeps blocking on every network you join. Windows will ask for administrator approval.',
                          'Self-commitment enabled.',
                        )
                      : _run(
                          ['commitment', 'arm-partner'],
                          'Enable partner-assisted commitment',
                          'Aegis can’t be turned off, removed or updated without your partner, or a 7-day wait. It also keeps blocking on every network you join. Windows will ask for administrator approval. Your partner then enters their passphrase in the authorization window.',
                          'Partner-assisted commitment enabled.',
                        ),
            child: const Text('Lock it'),
          ),
        ],
      ],
    );
  }

  Widget _partnerRecovery(Json guard, bool canAct) {
    final state = guard['recovery_state'];
    final at = guard['recovery_at'];
    return SectionCard(
      title: 'If your partner can’t help',
      subtitle: switch (state) {
        'READY' => 'The 7 days are over. You have 24 hours to end the lock.',
        'WAITING' when at is String =>
          'You can end the lock from ${dateLabel(at)}. It stays on until then.',
        _ =>
          'For a lost passphrase or a partner who is gone: wait 7 days, then end the lock without them.',
      },
      child: Wrap(
        spacing: AegisSpacing.md,
        runSpacing: AegisSpacing.sm,
        children: [
          if (state == 'READY')
            FilledButton(
              onPressed: canAct
                  ? () => _run(
                      ['commitment', 'turn-off'],
                      'End the partner lock?',
                      'Your filter settings will be kept. Windows will ask for administrator approval.',
                      'Lock ended.',
                    )
                  : null,
              child: const Text('End the lock'),
            ),
          if (state == 'WAITING' || state == 'READY')
            OutlinedButton(
              onPressed: canAct
                  ? () => _run(
                      ['commitment', 'cancel'],
                      'Keep the partner lock?',
                      'The wait is discarded. Starting again takes another 7 days.',
                      'Wait canceled.',
                    )
                  : null,
              child: const Text('Cancel the wait'),
            )
          else
            OutlinedButton(
              onPressed: canAct
                  ? () => _run(
                      ['commitment', 'recover'],
                      'Start the 7-day wait?',
                      'The lock stays on for 7 days. You then have 24 hours to end it. Windows will ask for administrator approval.',
                      '7-day wait started.',
                    )
                  : null,
              child: const Text('Start 7-day wait'),
            ),
        ],
      ),
    );
  }

  Widget _pendingRequest(_Change pending, Json guard, bool canAct) {
    final state = guard['approval_state'];
    final timestamp = guard['ready_at'];
    final subtitle = switch (state) {
      'READY' => 'Approval ready',
      'WAITING' when timestamp is String => 'Available ${dateLabel(timestamp)}',
      'WAITING' => 'Waiting period in progress',
      _ => 'Approval unavailable. Cancel this request to start another.',
    };
    return SectionCard(
      title: pending.label,
      subtitle: subtitle,
      child: Wrap(
        spacing: AegisSpacing.md,
        runSpacing: AegisSpacing.sm,
        children: [
          OutlinedButton(
            onPressed: !canAct
                ? null
                : () => _run(
                    ['commitment', 'cancel'],
                    'Cancel this request?',
                    'The pending approval will be discarded. Your commitment stays on.',
                    'Request canceled.',
                  ),
            child: const Text('Cancel request'),
          ),
          if (widget.controller.guardLab && state == 'WAITING')
            OutlinedButton(
              onPressed: canAct
                  ? () => _run(
                      ['lab', 'advance'],
                      'Advance the test countdown?',
                      '',
                      'The test approval is ready.',
                    )
                  : null,
              child: const Text('Advance test countdown'),
            ),
        ],
      ),
    );
  }

  Widget _modeChanges({
    required bool partner,
    required bool adultEnabled,
    required _Change? pending,
    required bool ready,
    required bool canAct,
  }) {
    final alternative = partner ? _Change.self : _Change.partner;
    final allowed = canAct && pending == null;
    return SectionCard(
      title: 'Change commitment style',
      subtitle: partner
          ? 'Your current partner must approve the new style.'
          : 'Your current waiting period applies before the new style can take effect.',
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          if (!adultEnabled)
            const Text('Turn adult filtering back on before switching styles.'),
          for (final change in [alternative, _Change.off])
            Padding(
              padding: const EdgeInsets.only(top: AegisSpacing.sm),
              child: OutlinedButton(
                onPressed: allowed && (adultEnabled || change == _Change.off)
                    ? () => _run(
                        [
                          'commitment',
                          partner ? 'approve' : 'request',
                          change.cli,
                        ],
                        change.label,
                        partner
                            ? 'Your current partner will enter their passphrase in the Windows authorization window.'
                            : 'This starts your existing waiting period. Your commitment stays on while you wait.',
                        partner
                            ? 'Partner approval saved.'
                            : 'Waiting period started.',
                      )
                    : null,
                child: Text(change.label),
              ),
            ),
          if (ready && (pending == alternative || pending == _Change.off)) ...[
            if (pending == _Change.self)
              Padding(
                padding: const EdgeInsets.only(top: AegisSpacing.md),
                child: DropdownButtonFormField<int>(
                  initialValue: _hours,
                  decoration: const InputDecoration(
                    labelText: 'New waiting period',
                  ),
                  items: [
                    for (final hours in [2, 12, 24, 72])
                      DropdownMenuItem(
                        value: hours,
                        child: Text('$hours hours'),
                      ),
                  ],
                  onChanged: canAct && adultEnabled
                      ? (value) => setState(() => _hours = value ?? _hours)
                      : null,
                ),
              ),
            const SizedBox(height: AegisSpacing.md),
            FilledButton(
              onPressed: canAct && (adultEnabled || pending == _Change.off)
                  ? () {
                      final args = switch (pending) {
                        _Change.self => [
                          'commitment',
                          'switch-cooldown',
                          '$_hours',
                        ],
                        _Change.partner => ['commitment', 'switch-partner'],
                        _ => ['commitment', 'turn-off'],
                      };
                      _run(
                        args,
                        'Apply the approved commitment change?',
                        pending == _Change.partner
                            ? 'The new partner enters and confirms their passphrase in the Windows authorization window.'
                            : 'Windows will ask for administrator approval. Your filter settings will be kept.',
                        'Commitment style updated.',
                      );
                    }
                  : null,
              child: const Text('Apply approved commitment change'),
            ),
          ],
        ],
      ),
    );
  }

  Widget _protectionAction(
    _Change change, {
    required bool partner,
    required bool enabled,
    required _Change? pending,
    required bool ready,
    required bool canAct,
  }) {
    final label = change == _Change.adult ? 'Adult filtering' : 'SafeSearch';
    final apply = ready && pending == change;
    final actionLabel = !enabled
        ? 'Turn back on'
        : apply
        ? 'Apply approval'
        : partner
        ? 'Ask partner'
        : 'Start waiting period';
    return Padding(
      padding: const EdgeInsets.symmetric(vertical: AegisSpacing.sm),
      child: Row(
        children: [
          Expanded(child: Text('$label is ${enabled ? 'on' : 'off'}')),
          OutlinedButton(
            onPressed: canAct && (pending == null || apply)
                ? () {
                    if (!enabled) {
                      final args = change == _Change.adult
                          ? ['protection', 'enable', 'adult']
                          : ['safesearch', 'restore'];
                      _run(
                        args,
                        'Turn on $label?',
                        'Windows will ask for administrator approval.',
                        '$label enabled.',
                      );
                    } else if (apply) {
                      final args = change == _Change.adult
                          ? [
                              'protection',
                              'disable',
                              'adult',
                              '--confirm-approval',
                            ]
                          : ['safesearch', 'disable', '--confirm-approval'];
                      _run(
                        args,
                        '${change.label}?',
                        'This uses the pending one-time approval. Other protections keep their current settings.',
                        '$label turned off.',
                      );
                    } else {
                      _run(
                        [
                          'commitment',
                          partner ? 'approve' : 'request',
                          change.cli,
                        ],
                        change.label,
                        partner
                            ? 'Windows will ask for administrator approval before your partner enters their passphrase.'
                            : 'Windows will ask for administrator approval to start the waiting period. Protection stays on during the wait.',
                        partner
                            ? 'Partner approval saved.'
                            : 'Waiting period started.',
                      );
                    }
                  }
                : null,
            child: Text(actionLabel),
          ),
        ],
      ),
    );
  }
}
