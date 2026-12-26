import 'package:flutter/material.dart';

import '../../core/backend/controller.dart';
import '../../core/platform/desktop_lifecycle.dart';
import '../../design/components.dart';
import '../../design/theme.dart';
import 'preferences.dart';
import '../../design/icons.dart';

class SettingsPage extends StatefulWidget {
  const SettingsPage({
    super.key,
    required this.controller,
    required this.preferences,
    required this.openIntelligence,
    required this.openHealth,
    required this.desktopLifecycle,
    required this.nativeWindow,
    required this.exitFrontend,
    this.desktopError,
  });

  final BackendController controller;
  final Preferences preferences;
  final VoidCallback openIntelligence, openHealth;
  final DesktopLifecycle desktopLifecycle;
  final bool nativeWindow;
  final Future<void> Function() exitFrontend;
  final String? desktopError;

  @override
  State<SettingsPage> createState() => _SettingsPageState();
}

class _SettingsPageState extends State<SettingsPage> {
  bool busy = false;
  String? error;

  bool get desktopAvailable =>
      widget.nativeWindow && widget.desktopLifecycle.supported;

  Future<void> _change(Future<void> Function() action, String success) async {
    if (busy) return;
    setState(() {
      busy = true;
      error = null;
    });
    try {
      await action();
      if (mounted) notice(context, success);
    } catch (exception) {
      if (mounted) setState(() => error = '$exception');
    } finally {
      if (mounted) setState(() => busy = false);
    }
  }

  Future<void> _reset() async {
    final confirmed = await confirmAction(
      context,
      'Reset app preferences?',
      'Theme, tray and window size go back to their defaults. Your days, your reason and your blocking stay as they are.',
      action: 'Reset',
    );
    if (!confirmed || !mounted) return;
    await _change(() async {
      await widget.preferences.clear();
      if (desktopAvailable) await widget.desktopLifecycle.setTrayVisible(false);
    }, 'App preferences reset.');
  }

  Widget _switch(
    String title,
    String subtitle, {
    required bool value,
    required Future<void> Function(bool) onChanged,
    bool enabled = true,
  }) => PolicySwitch(
    title: title,
    subtitle: subtitle,
    value: value,
    enabled: desktopAvailable && !busy && enabled,
    onChanged: (next) => _change(() => onChanged(next), 'Saved.'),
  );

  @override
  Widget build(BuildContext context) {
    final preferences = widget.preferences;
    final p = context.palette;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        if (error != null || widget.desktopError != null) ...[
          NoteBar(
            error ?? 'Windows did not allow a desktop feature to start.',
            icon: AegisIcons.error,
            tone: Tone.bad,
          ),
          const SizedBox(height: 16),
        ],
        SectionCard(
          title: 'Appearance',
          child: Align(
            alignment: Alignment.centerLeft,
            child: SegmentedButton<ThemeMode>(
              showSelectedIcon: false,
              style: SegmentedButton.styleFrom(
                foregroundColor: p.muted,
                selectedForegroundColor: p.text,
              ),
              segments: const [
                ButtonSegment(
                  value: ThemeMode.system,
                  label: Text('Match Windows'),
                ),
                ButtonSegment(value: ThemeMode.light, label: Text('Light')),
                ButtonSegment(value: ThemeMode.dark, label: Text('Dark')),
              ],
              selected: {preferences.mode},
              onSelectionChanged: busy
                  ? null
                  : (value) => _change(
                      () => preferences.setMode(value.single),
                      'Theme updated.',
                    ),
            ),
          ),
        ),
        const SizedBox(height: 16),
        SectionCard(
          title: 'Window',
          subtitle:
              'Aegis opens only when you open it. Protection runs in the background either way.',
          child: Material(
            color: Colors.transparent,
            child: Column(
              children: [
                _switch(
                  'Show notification-area icon',
                  'Reopen Aegis from the icons near the clock.',
                  value: preferences.trayEnabled,
                  onChanged: (value) async {
                    await widget.desktopLifecycle.setTrayVisible(value);
                    try {
                      await preferences.setTrayEnabled(value);
                    } catch (_) {
                      await widget.desktopLifecycle.setTrayVisible(!value);
                      rethrow;
                    }
                  },
                ),
                _switch(
                  'Close window to notification area',
                  preferences.trayEnabled
                      ? 'The close button hides the window instead of ending the app.'
                      : 'Turn on the notification-area icon first.',
                  value: preferences.closeToTray,
                  enabled: preferences.trayEnabled,
                  onChanged: preferences.setCloseToTray,
                ),
                _switch(
                  'Tell me when the window is hidden',
                  'A short Windows notification.',
                  value: preferences.notificationsEnabled,
                  enabled: preferences.closeToTray,
                  onChanged: preferences.setNotificationsEnabled,
                ),
                _switch(
                  'Remember window size and position',
                  'Open where you left it.',
                  value: preferences.rememberWindowState,
                  onChanged: preferences.setRememberWindowState,
                ),
              ],
            ),
          ),
        ),
        const SizedBox(height: 16),
        SectionCard(
          title: 'Behind the scenes',
          child: Column(
            children: [
              ChevronActionTile(
                icon: AegisIcons.repair,
                title: 'Fix a problem',
                subtitle: 'When blocking doesn’t seem to work',
                onTap: widget.openHealth,
              ),
              ChevronActionTile(
                icon: AegisIcons.blocklist,
                title: 'Block list',
                subtitle: 'Check it or look for a newer one',
                onTap: widget.openIntelligence,
              ),
            ],
          ),
        ),
        const SizedBox(height: 16),
        DetailsPanel(
          title: 'Files and reset',
          children: [
            const InfoRow('Program', r'C:\Program Files\AEGIS'),
            const InfoRow('Data', r'C:\ProgramData\AEGIS'),
            const SizedBox(height: 12),
            OutlinedButton(
              onPressed: busy ? null : _reset,
              child: const Text('Reset app preferences'),
            ),
          ],
        ),
      ],
    );
  }
}
