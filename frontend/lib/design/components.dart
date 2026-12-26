import 'package:flutter/material.dart';

import '../core/backend/controller.dart';
import '../core/platform/elevation.dart';
import '../core/protocol/protocol.dart';
import 'theme.dart';
import 'icons.dart';

const lockedMessage =
    'Your lock is on. You can ask for this change in My commitment.';

void notice(BuildContext context, String text) => ScaffoldMessenger.of(context)
  ..hideCurrentSnackBar()
  ..showSnackBar(
    SnackBar(
      content: Text(text),
      behavior: SnackBarBehavior.floating,
      width: 460,
      duration: const Duration(seconds: 5),
    ),
  );

/// A titled group of related content on one quiet surface.
class SectionCard extends StatelessWidget {
  const SectionCard({
    super.key,
    required this.title,
    this.subtitle,
    required this.child,
    this.trailing,
  });

  final String title;
  final String? subtitle;
  final Widget child;
  final Widget? trailing;

  @override
  Widget build(BuildContext context) => Container(
    padding: const EdgeInsets.all(24),
    decoration: BoxDecoration(
      color: context.palette.surface,
      borderRadius: AegisRadii.hero,
    ),
    child: Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        Row(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(title, style: context.text.titleLarge),
                  if (subtitle != null) ...[
                    const SizedBox(height: 4),
                    Text(
                      subtitle!,
                      style: context.text.bodyMedium?.copyWith(
                        fontSize: 13,
                        color: context.palette.muted,
                      ),
                    ),
                  ],
                ],
              ),
            ),
            if (trailing != null) ...[const SizedBox(width: 16), trailing!],
          ],
        ),
        const SizedBox(height: 16),
        child,
      ],
    ),
  );
}

enum Tone { neutral, good, warn, bad }

/// A short state label. Amber is kept for things that need attention.
class StatusPill extends StatelessWidget {
  const StatusPill(
    this.label, {
    super.key,
    this.verified = false,
    this.error = false,
    this.tone,
  });

  final String label;
  final bool verified, error;
  final Tone? tone;

  @override
  Widget build(BuildContext context) {
    final p = context.palette;
    final kind =
        tone ??
        (error
            ? Tone.bad
            : verified
            ? Tone.good
            : Tone.neutral);
    final (background, foreground, icon) = switch (kind) {
      Tone.good => (p.successSoft, p.success, AegisIcons.check),
      Tone.warn => (p.warningSoft, p.warning, AegisIcons.attention),
      Tone.bad => (p.dangerSoft, p.danger, AegisIcons.close),
      Tone.neutral => (p.raised, p.muted, null),
    };
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 4),
      decoration: BoxDecoration(
        color: background,
        borderRadius: AegisRadii.pill,
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          if (icon != null) ...[
            Icon(icon, size: 13, color: foreground),
            const SizedBox(width: 4),
          ],
          Flexible(
            child: Text(
              label,
              style: TextStyle(
                fontFamily: 'Inter',
                fontSize: 12,
                fontWeight: FontWeight.w600,
                color: foreground,
              ),
            ),
          ),
        ],
      ),
    );
  }
}

/// A one-line message with an optional action, used for page-level notes.
class NoteBar extends StatelessWidget {
  const NoteBar(
    this.message, {
    super.key,
    this.icon = AegisIcons.info,
    this.tone = Tone.neutral,
    this.action,
  });

  final String message;
  final IconData icon;
  final Tone tone;
  final Widget? action;

  @override
  Widget build(BuildContext context) {
    final p = context.palette;
    final (background, foreground) = switch (tone) {
      Tone.good => (p.successSoft, p.success),
      Tone.warn => (p.warningSoft, p.warning),
      Tone.bad => (p.dangerSoft, p.danger),
      Tone.neutral => (p.raised, p.muted),
    };
    return Container(
      constraints: const BoxConstraints(minHeight: 48),
      padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 8),
      decoration: BoxDecoration(
        color: background,
        borderRadius: AegisRadii.tile,
      ),
      child: Row(
        children: [
          Icon(icon, size: 18, color: foreground),
          const SizedBox(width: 12),
          Expanded(
            child: Text(
              message,
              style: context.text.bodyMedium?.copyWith(
                fontSize: 13,
                color: p.text,
              ),
            ),
          ),
          if (action != null) ...[const SizedBox(width: 12), action!],
        ],
      ),
    );
  }
}

class InfoRow extends StatelessWidget {
  const InfoRow(this.label, this.value, {super.key});
  final String label, value;

  @override
  Widget build(BuildContext context) => Padding(
    padding: const EdgeInsets.symmetric(vertical: 7),
    child: Row(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Expanded(
          flex: 2,
          child: Text(
            label,
            style: context.text.bodyMedium?.copyWith(
              fontSize: 13,
              color: context.palette.muted,
            ),
          ),
        ),
        const SizedBox(width: 16),
        Expanded(
          flex: 3,
          child: SelectableText(
            value,
            style: context.text.bodyMedium?.copyWith(fontSize: 13),
          ),
        ),
      ],
    ),
  );
}

class EmptyState extends StatelessWidget {
  const EmptyState(
    this.title,
    this.message, {
    super.key,
    this.icon = AegisIcons.info,
    this.action,
  });

  final String title, message;
  final IconData icon;
  final Widget? action;

  @override
  Widget build(BuildContext context) => Padding(
    padding: const EdgeInsets.symmetric(vertical: 24, horizontal: 16),
    child: Column(
      mainAxisSize: MainAxisSize.min,
      children: [
        Icon(
          icon,
          size: 28,
          color: Theme.of(
            context,
          ).colorScheme.onSurfaceVariant.withValues(alpha: 0.7),
        ),
        const SizedBox(height: 12),
        Text(
          title,
          style: Theme.of(context).textTheme.titleLarge?.copyWith(fontSize: 16),
          textAlign: TextAlign.center,
        ),
        const SizedBox(height: 6),
        Text(
          message,
          textAlign: TextAlign.center,
          style: Theme.of(context).textTheme.bodySmall,
        ),
        if (action != null) ...[const SizedBox(height: 16), action!],
      ],
    ),
  );
}

/// The Material switch at desktop size.
class AegisSwitch extends StatelessWidget {
  const AegisSwitch({super.key, required this.value, required this.onChanged});
  final bool value;
  final ValueChanged<bool>? onChanged;

  @override
  Widget build(BuildContext context) => SizedBox(
    width: 42,
    height: 28,
    child: FittedBox(
      child: Switch(
        value: value,
        onChanged: onChanged,
        materialTapTargetSize: MaterialTapTargetSize.shrinkWrap,
      ),
    ),
  );
}

/// One on/off choice. The whole row is the target.
class PolicySwitch extends StatelessWidget {
  const PolicySwitch({
    super.key,
    required this.title,
    required this.subtitle,
    required this.value,
    required this.enabled,
    this.locked = false,
    required this.onChanged,
    this.icon,
  });

  final String title, subtitle;

  /// Null while the state is not known.
  final bool? value;
  final bool enabled, locked;
  final ValueChanged<bool> onChanged;
  final IconData? icon;

  @override
  Widget build(BuildContext context) {
    final p = context.palette;
    final on = value == true;
    return MergeSemantics(
      child: Semantics(
        hint: locked ? 'Locked by your commitment' : null,
        child: Material(
          color: Colors.transparent,
          child: InkWell(
            // The switch is the feedback; the row lines up with its title.
            hoverColor: Colors.transparent,
            borderRadius: AegisRadii.tile,
            onTap: locked
                ? () => notice(context, lockedMessage)
                : enabled && value != null
                ? () => onChanged(!value!)
                : null,
            child: Padding(
              padding: const EdgeInsets.symmetric(vertical: 14),
              child: Row(
                children: [
                  if (icon != null) ...[
                    AnimatedContainer(
                      duration: context.motion(),
                      width: 40,
                      height: 40,
                      decoration: BoxDecoration(
                        color: on ? p.accent.withValues(alpha: 0.14) : p.raised,
                        borderRadius: AegisRadii.tile,
                      ),
                      child: Icon(
                        icon,
                        size: 20,
                        color: on ? p.accent : p.muted,
                      ),
                    ),
                    const SizedBox(width: 16),
                  ],
                  Expanded(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Text(
                          title,
                          style: context.text.titleMedium?.copyWith(
                            fontWeight: FontWeight.w600,
                          ),
                        ),
                        const SizedBox(height: 2),
                        Text(
                          subtitle,
                          style: context.text.bodyMedium?.copyWith(
                            fontSize: 13,
                            color: p.muted,
                          ),
                        ),
                      ],
                    ),
                  ),
                  const SizedBox(width: 16),
                  if (value == null)
                    const StatusPill('Unavailable')
                  else ...[
                    if (locked) ...[
                      Icon(AegisIcons.lockOn, size: 16, color: p.muted),
                      const SizedBox(width: 8),
                    ],
                    AbsorbPointer(
                      absorbing: locked,
                      child: AegisSwitch(
                        value: value!,
                        onChanged: enabled && !locked ? onChanged : null,
                      ),
                    ),
                  ],
                ],
              ),
            ),
          ),
        ),
      ),
    );
  }
}

Future<bool> confirmAction(
  BuildContext context,
  String title,
  String message, {
  String action = 'Continue',
}) async =>
    await showDialog<bool>(
      context: context,
      builder: (context) => AlertDialog(
        title: Text(
          title,
          style: Theme.of(
            context,
          ).textTheme.headlineSmall?.copyWith(fontSize: 17),
        ),
        content: ConstrainedBox(
          constraints: const BoxConstraints(maxWidth: 420),
          child: Text(message, style: Theme.of(context).textTheme.bodyMedium),
        ),
        actions: [
          TextButton(
            onPressed: () => Navigator.pop(context, false),
            child: const Text('Cancel'),
          ),
          FilledButton(
            onPressed: () => Navigator.pop(context, true),
            child: Text(action),
          ),
        ],
      ),
    ) ??
    false;

/// True once the service has accepted the change.
Future<bool> backendAction(
  BuildContext context,
  BackendController controller,
  String operation,
  Json payload, {
  required String success,
  bool versioned = true,
  List<String>? elevatedCli,
  (String, String)? confirm,
}) async {
  try {
    await controller.mutate(operation, payload, versioned: versioned);
    if (context.mounted) notice(context, success);
    return true;
  } on BackendException catch (e) {
    if (!context.mounted) return false;
    if (e.code == 'PERMISSION_REQUIRED' &&
        elevatedCli != null &&
        !controller.guardLab &&
        !controller.fixtureMode) {
      if (confirm != null) {
        final consent = await confirmAction(context, confirm.$1, confirm.$2);
        if (!consent || !context.mounted) return false;
      }
      try {
        await Elevation.run(elevatedCli);
        await controller.refresh();
        if (context.mounted) {
          notice(context, success);
        }
        return true;
      } on BackendException catch (error) {
        if (context.mounted) notice(context, error.message);
      }
    } else {
      notice(context, e.message);
    }
  } catch (_) {
    if (context.mounted) {
      notice(
        context,
        'The operation could not be completed. Refresh before trying again.',
      );
    }
  }
  return false;
}

String readable(String? value) => value == null || value.isEmpty
    ? 'Unavailable'
    : value
          .replaceAll('_', ' ')
          .toLowerCase()
          .split(' ')
          .map((w) => w.isEmpty ? w : '${w[0].toUpperCase()}${w.substring(1)}')
          .join(' ');

String bytesLabel(Object? value) => value is num
    ? '${(value / 1048576).toStringAsFixed(1)} MiB'
    : 'Not available';

String numberLabel(Object? value) => value is int
    ? value.toString().replaceAllMapped(
        RegExp(r'(\d)(?=(\d{3})+(?!\d))'),
        (m) => '${m[1]},',
      )
    : '—';

String dateLabel(Object? value) {
  final d = value is String ? DateTime.tryParse(value) : null;
  if (d == null || d.year < 2000) return 'Not recorded';
  final l = d.toLocal();
  return '${l.year}-${l.month.toString().padLeft(2, '0')}-${l.day.toString().padLeft(2, '0')} ${l.hour.toString().padLeft(2, '0')}:${l.minute.toString().padLeft(2, '0')}';
}

/// What the current status is based on, and where filtering cannot reach.
void showCoverageDetails(BuildContext context, BackendController controller) {
  final s = controller.snapshot;
  showDialog<void>(
    context: context,
    builder: (context) => AlertDialog(
      title: const Text('How this is checked'),
      content: SizedBox(
        width: 460,
        child: SingleChildScrollView(
          child: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(
                'Aegis asks Windows to look up a test name and checks that the answer came from its own filter.',
                style: context.text.bodyMedium,
              ),
              const SizedBox(height: 16),
              InfoRow(
                'Background service',
                controller.fixtureMode
                    ? 'Preview data'
                    : s.connected
                    ? 'Running'
                    : 'Not reachable',
              ),
              InfoRow(
                'Windows lookups',
                s.network['verified'] == true
                    ? 'Confirmed ${dateLabel(s.network['last_verified_at'])}'
                    : 'Not confirmed',
              ),
              const InfoRow(
                'Browsers',
                'Not checked one by one. A browser with its own secure DNS goes around Aegis.',
              ),
              const InfoRow(
                'VPNs and proxies',
                'Most VPNs are filtered too. Aegis pauses for a VPN that does not allow it. Proxies are not filtered.',
              ),
              const InfoRow(
                'Administrators',
                'Someone with administrator access can still remove Aegis by force.',
              ),
            ],
          ),
        ),
      ),
      actions: [
        TextButton(
          onPressed: () => Navigator.pop(context),
          child: const Text('Close'),
        ),
      ],
    ),
  );
}

/// Interactive tile with trailing chevron for right rail or action lists
class ChevronActionTile extends StatelessWidget {
  const ChevronActionTile({
    super.key,
    required this.icon,
    required this.title,
    this.subtitle,
    this.onTap,
    this.iconColor,
  });

  final IconData icon;
  final String title;
  final String? subtitle;
  final VoidCallback? onTap;
  final Color? iconColor;

  @override
  Widget build(BuildContext context) {
    final dark = Theme.of(context).brightness == Brightness.dark;
    return Material(
      color: Colors.transparent,
      child: InkWell(
        onTap: onTap,
        borderRadius: AegisRadii.control,
        child: Padding(
          padding: const EdgeInsets.symmetric(vertical: 8),
          child: Row(
            children: [
              Container(
                width: 32,
                height: 32,
                decoration: BoxDecoration(
                  color: dark
                      ? AegisColors.surface2Dark
                      : AegisColors.surface2Light,
                  borderRadius: AegisRadii.control,
                ),
                child: Icon(
                  icon,
                  size: 16,
                  color: iconColor ?? context.palette.muted,
                ),
              ),
              const SizedBox(width: 10),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      title,
                      style: const TextStyle(
                        fontFamily: 'Inter',
                        fontSize: 13,
                        fontWeight: FontWeight.w600,
                      ),
                    ),
                    if (subtitle != null) ...[
                      const SizedBox(height: 1),
                      Text(
                        subtitle!,
                        style: Theme.of(context).textTheme.bodySmall,
                      ),
                    ],
                  ],
                ),
              ),
              Icon(
                AegisIcons.forward,
                size: 16,
                color: Theme.of(
                  context,
                ).colorScheme.onSurfaceVariant.withValues(alpha: 0.6),
              ),
            ],
          ),
        ),
      ),
    );
  }
}

/// Facts most people never need, folded away by default.
class DetailsPanel extends StatelessWidget {
  const DetailsPanel({super.key, required this.title, required this.children});
  final String title;
  final List<Widget> children;

  @override
  Widget build(BuildContext context) {
    final p = context.palette;
    return Material(
      color: p.surface,
      shape: RoundedRectangleBorder(borderRadius: AegisRadii.hero),
      clipBehavior: Clip.antiAlias,
      child: ExpansionTile(
        shape: const Border(),
        collapsedShape: const Border(),
        iconColor: p.muted,
        collapsedIconColor: p.muted,
        tilePadding: const EdgeInsets.symmetric(horizontal: 24, vertical: 4),
        childrenPadding: const EdgeInsets.fromLTRB(24, 0, 24, 22),
        expandedCrossAxisAlignment: CrossAxisAlignment.start,
        expandedAlignment: Alignment.centerLeft,
        title: Text(
          title,
          style: context.text.titleMedium?.copyWith(
            fontSize: 14,
            fontWeight: FontWeight.w600,
          ),
        ),
        children: children,
      ),
    );
  }
}
