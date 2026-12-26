import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:window_manager/window_manager.dart';

import '../core/backend/controller.dart';
import '../core/backend/protection_state.dart';
import '../core/journey.dart';
import '../core/platform/desktop_lifecycle.dart';
import '../design/components.dart';
import '../design/theme.dart';
import 'command_bar.dart';
import '../features/accountability/accountability_page.dart';
import '../features/health/health_page.dart';
import '../features/intelligence/intelligence_page.dart';
import '../features/overview/overview_page.dart';
import '../features/overview/site_check.dart';
import '../features/overview/turn_on.dart';
import '../features/progress/progress_page.dart';
import '../features/protection/protection_page.dart';
import '../features/rules/rules_page.dart';
import '../features/safesearch/safesearch_page.dart';
import '../features/settings/preferences.dart';
import '../features/settings/settings_page.dart';
import '../features/urge/block_site.dart';
import '../features/urge/urge_page.dart';
import '../design/icons.dart';

enum Destination {
  overview('Today', AegisIcons.today, ''),
  urge('Urge help', AegisIcons.urge, ''),
  progress(
    'My progress',
    AegisIcons.progress,
    'Every day counts, including the hard ones.',
  ),
  protection(
    'Blocked content',
    AegisIcons.block,
    'What can’t be opened on this PC.',
  ),
  safeSearch(
    'Safe search',
    AegisIcons.pictures,
    'Keeps explicit pictures and videos out of search.',
  ),
  rules(
    'My websites',
    AegisIcons.website,
    'Websites you block or allow yourself.',
  ),
  accountability(
    'My commitment',
    AegisIcons.lock,
    'Set while you’re strong. It holds when you’re not.',
  ),
  settings('Settings', AegisIcons.settings, 'How this window behaves.'),
  intelligence(
    'Block list',
    AegisIcons.blocklist,
    'The list of websites Aegis blocks from.',
  ),
  health(
    'Fix a problem',
    AegisIcons.repair,
    'Find out what is wrong when something isn’t working.',
  );

  const Destination(this.label, this.icon, this.summary);
  final String label, summary;
  final IconData icon;

  IconData get activeIcon => switch (this) {
    overview => AegisIcons.todayOn,
    urge => AegisIcons.urgeOn,
    progress => AegisIcons.progressOn,
    protection => AegisIcons.blockOn,
    safeSearch => AegisIcons.picturesOn,
    accountability => AegisIcons.lockOn,
    settings || intelligence || health => AegisIcons.settingsOn,
    rules => icon,
  };

  /// Reached from Settings, because nobody needs them on an ordinary day.
  bool get behindSettings => this == intelligence || this == health;
}

class _NavigateIntent extends Intent {
  const _NavigateIntent(this.destination);
  final Destination destination;
}

class _RefreshIntent extends Intent {
  const _RefreshIntent();
}

class _CommandIntent extends Intent {
  const _CommandIntent();
}

final _desktopShortcuts = <ShortcutActivator, Intent>{
  const SingleActivator(LogicalKeyboardKey.digit1, control: true):
      const _NavigateIntent(Destination.overview),
  const SingleActivator(LogicalKeyboardKey.digit2, control: true):
      const _NavigateIntent(Destination.urge),
  const SingleActivator(LogicalKeyboardKey.digit3, control: true):
      const _NavigateIntent(Destination.progress),
  const SingleActivator(LogicalKeyboardKey.digit4, control: true):
      const _NavigateIntent(Destination.protection),
  const SingleActivator(LogicalKeyboardKey.digit5, control: true):
      const _NavigateIntent(Destination.safeSearch),
  const SingleActivator(LogicalKeyboardKey.digit6, control: true):
      const _NavigateIntent(Destination.rules),
  const SingleActivator(LogicalKeyboardKey.digit7, control: true):
      const _NavigateIntent(Destination.accountability),
  const SingleActivator(LogicalKeyboardKey.digit8, control: true):
      const _NavigateIntent(Destination.settings),
  const SingleActivator(LogicalKeyboardKey.keyR, control: true):
      const _RefreshIntent(),
  const SingleActivator(LogicalKeyboardKey.keyK, control: true):
      const _CommandIntent(),
};

class AegisApp extends StatelessWidget {
  const AegisApp({
    super.key,
    required this.controller,
    required this.preferences,
    this.nativeWindow = true,
    this.desktopLifecycle = const UnavailableDesktopLifecycle(),
  });

  final BackendController controller;
  final Preferences preferences;
  final bool nativeWindow;
  final DesktopLifecycle desktopLifecycle;

  @override
  Widget build(BuildContext context) => ListenableBuilder(
    listenable: preferences,
    builder: (context, _) => MaterialApp(
      debugShowCheckedModeBanner: false,
      title: 'AEGIS',
      theme: aegisTheme(Brightness.light),
      darkTheme: aegisTheme(Brightness.dark),
      themeMode: preferences.mode,
      home: DesktopShell(
        controller: controller,
        preferences: preferences,
        nativeWindow: nativeWindow,
        desktopLifecycle: desktopLifecycle,
      ),
    ),
  );
}

class DesktopShell extends StatefulWidget {
  const DesktopShell({
    super.key,
    required this.controller,
    required this.preferences,
    required this.nativeWindow,
    required this.desktopLifecycle,
  });

  final BackendController controller;
  final Preferences preferences;
  final bool nativeWindow;
  final DesktopLifecycle desktopLifecycle;

  @override
  State<DesktopShell> createState() => _DesktopShellState();
}

class _DesktopShellState extends State<DesktopShell> with WindowListener {
  Destination destination = Destination.overview;
  final scroll = ScrollController();
  bool exiting = false;
  bool commandBarOpen = false;
  String? checkHost;
  bool startUrge = false;
  late final journey = Journey(widget.preferences.store);
  String? desktopError;

  @override
  void initState() {
    super.initState();
    if (widget.controller.guardLab) destination = Destination.accountability;
    if (widget.nativeWindow) {
      windowManager.addListener(this);
      widget.desktopLifecycle.setExitHandler(exitFrontend);
      unawaited(_initializeDesktop());
    }
  }

  @override
  void dispose() {
    if (widget.nativeWindow) windowManager.removeListener(this);
    widget.desktopLifecycle.setExitHandler(null);
    scroll.dispose();
    journey.dispose();
    super.dispose();
  }

  @override
  void onWindowBlur() {
    widget.controller.setObserving(false);
  }

  @override
  void onWindowFocus() {
    widget.controller.setObserving(true);
  }

  @override
  void onWindowClose() {
    unawaited(_handleWindowClose());
  }

  @override
  void onWindowResized() => unawaited(_saveWindowState());

  @override
  void onWindowMoved() => unawaited(_saveWindowState());

  @override
  void onWindowMaximize() => unawaited(_saveWindowState());

  @override
  void onWindowUnmaximize() => unawaited(_saveWindowState());

  Future<void> _initializeDesktop() async {
    try {
      await windowManager.setPreventClose(true);
      await windowManager.setMaximizable(false);
      await windowManager.setFullScreen(false);
      if (widget.desktopLifecycle.supported) {
        // The window opens only when the user opens it. This removes a sign-in
        // entry left by an earlier version; the service starts on its own.
        await widget.desktopLifecycle.setStartupEnabled(false);
        await widget.desktopLifecycle.setTrayVisible(
          widget.preferences.trayEnabled,
        );
      }
    } catch (error) {
      if (mounted) setState(() => desktopError = '$error');
    }
  }

  Future<void> _handleWindowClose() async {
    if (exiting) return;
    await _saveWindowState();
    if (widget.preferences.closeToTray && widget.preferences.trayEnabled) {
      await windowManager.hide();
      widget.controller.setObserving(false);
      if (widget.preferences.notificationsEnabled &&
          widget.desktopLifecycle.supported) {
        try {
          await widget.desktopLifecycle.showNotification(
            'AEGIS is still available',
            'The frontend is in the notification area. The protection service remains independent.',
          );
        } catch (_) {
          // Blocked notification does not invalidate a visible tray target.
        }
      }
      return;
    }
    await exitFrontend();
  }

  Future<void> exitFrontend() async {
    if (exiting) return;
    await _saveWindowState();
    exiting = true;
    widget.controller.dispose();
    await windowManager.destroy();
  }

  Future<void> _saveWindowState() async {
    if (!widget.nativeWindow ||
        !widget.preferences.rememberWindowState ||
        exiting) {
      return;
    }
    try {
      // Keep the ordinary size while maximized, so restoring returns to it.
      final full = await windowManager.isMaximized();
      final previous = full ? widget.preferences.savedWindowState : null;
      await widget.preferences.saveWindowState(
        SavedWindowState(
          position: previous?.position ?? await windowManager.getPosition(),
          size: previous?.size ?? await windowManager.getSize(),
          maximized: full,
        ),
      );
    } catch (error) {
      if (mounted) setState(() => desktopError = '$error');
    }
  }

  void go(Destination value) {
    setState(() {
      destination = value;
      checkHost = null;
      startUrge = false;
    });
    if (scroll.hasClients) scroll.jumpTo(0);
  }

  Widget page() => switch (destination) {
    Destination.overview => OverviewPage(
      controller: widget.controller,
      journey: journey,
      openProtection: () => go(Destination.protection),
      openHealth: () => go(Destination.health),
      openSafeSearch: () => go(Destination.safeSearch),
      openAccountability: () => go(Destination.accountability),
      openProgress: () => go(Destination.progress),
      openUrge: () {
        go(Destination.urge);
        setState(() => startUrge = true);
      },
    ),
    Destination.progress => ProgressPage(
      journey: journey,
      openUrge: () => go(Destination.urge),
    ),
    Destination.urge => UrgePage(
      controller: widget.controller,
      journey: journey,
      startNow: startUrge,
    ),
    Destination.protection => ProtectionPage(
      controller: widget.controller,
      openSafeSearch: () => go(Destination.safeSearch),
      openRules: () => go(Destination.rules),
      openAccountability: () => go(Destination.accountability),
    ),
    Destination.safeSearch => SafeSearchPage(controller: widget.controller),
    Destination.rules => Column(
      crossAxisAlignment: CrossAxisAlignment.stretch,
      children: [
        RulesPage(controller: widget.controller),
        WeakSpots(controller: widget.controller),
        const SizedBox(height: 16),
        SiteCheck(
          key: ValueKey(checkHost),
          initialHost: checkHost,
          filteringOn: widget.controller.protection.isOn,
          enabled:
              widget.controller.snapshot.connected &&
              !widget.controller.fixtureMode &&
              !widget.controller.guardLab,
        ),
      ],
    ),
    Destination.intelligence => IntelligencePage(controller: widget.controller),
    Destination.health => HealthPage(controller: widget.controller),
    Destination.accountability => AccountabilityPage(
      controller: widget.controller,
      reason: journey.reason,
    ),
    Destination.settings => SettingsPage(
      controller: widget.controller,
      preferences: widget.preferences,
      openIntelligence: () => go(Destination.intelligence),
      openHealth: () => go(Destination.health),
      desktopLifecycle: widget.desktopLifecycle,
      nativeWindow: widget.nativeWindow,
      desktopError: desktopError,
      exitFrontend: exitFrontend,
    ),
  };

  Future<void> _openCommandBar() async {
    if (commandBarOpen) return;
    commandBarOpen = true;
    final c = widget.controller;
    final s = c.snapshot;
    const keywords = {
      Destination.overview: 'home days reason',
      Destination.urge: 'help relapse tempted breathe slip',
      Destination.progress: 'days streak calendar pattern milestone',
      Destination.protection: 'adult porn gambling malware phishing',
      Destination.safeSearch:
          'pictures images google bing duckduckgo brave ecosia youtube',
      Destination.rules: 'block allow website reddit check',
      Destination.accountability: 'lock partner guard turn off',
      Destination.settings: 'theme dark light tray',
      Destination.intelligence: 'blocklist list update',
      Destination.health: 'problem repair check diagnostics',
    };
    final canAct = s.connected && !c.mutating;
    await showCommandBar(
      context,
      commands: [
        if (canAct &&
            c.protection.action == ProtectionAction.turnOn &&
            s.supports('network.activate'))
          Command(
            'Turn on filtering',
            AegisIcons.today,
            () => turnOnFiltering(context, c),
          ),
        for (final d in Destination.values)
          Command(
            d.label,
            d.icon,
            () => go(d),
            hint: d.behindSettings ? null : 'Ctrl+${d.index + 1}',
            words: keywords[d]!,
          ),
        if (canAct)
          Command(
            'Check for blocklist updates',
            AegisIcons.sync,
            () => backendAction(
              context,
              c,
              'intelligence.update',
              {},
              versioned: false,
              elevatedCli: const ['intelligence', 'update'],
              success: 'Looking for a newer blocklist…',
            ),
          ),
        Command(
          Theme.of(context).brightness == Brightness.dark
              ? 'Use light theme'
              : 'Use dark theme',
          AegisIcons.theme,
          () => widget.preferences.setMode(
            Theme.of(context).brightness == Brightness.dark
                ? ThemeMode.light
                : ThemeMode.dark,
          ),
          words: 'appearance colour color',
        ),
      ],
      forWebsite: (host) => [
        Command('Check $host', AegisIcons.websiteCheck, () {
          go(Destination.rules);
          setState(() => checkHost = host);
        }),
        if (canAct)
          Command(
            'Always block $host',
            AegisIcons.block,
            () => blockSite(context, c, host),
          ),
      ],
    );
    commandBarOpen = false;
  }

  void _showHelp() {
    showDialog<void>(
      context: context,
      builder: (context) => AlertDialog(
        title: const Text('Help'),
        content: SizedBox(
          width: 440,
          child: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              const Text(
                'Aegis helps you stay away from porn. It blocks adult sites, keeps explicit pictures out of search, and can lock itself so you can’t switch it off in a weak moment. It keeps working when this window is closed.',
              ),
              const SizedBox(height: 12),
              const Text(
                'If porn or sex is taking over your life, or you feel hopeless, talking to a doctor or counsellor helps. If you might hurt yourself, call your local emergency number now.',
              ),
              const SizedBox(height: 16),
              const InfoRow('Go to a page', 'Ctrl+1 to Ctrl+8'),
              const InfoRow('Search and quick actions', 'Ctrl+K'),
              const InfoRow('Refresh', 'Ctrl+R'),
              InfoRow(
                'Service version',
                widget.controller.snapshot.connected
                    ? 'Protocol 1'
                    : 'Not reachable',
              ),
            ],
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

  Widget _navButton({
    required IconData icon,
    required String label,
    required bool compact,
    required VoidCallback onTap,
    bool active = false,
  }) {
    final p = context.palette;
    return Padding(
      padding: const EdgeInsets.only(bottom: 2),
      child: Tooltip(
        message: label,
        // The label is already visible unless the sidebar is collapsed.
        waitDuration: compact
            ? const Duration(milliseconds: 250)
            : const Duration(days: 1),
        child: Semantics(
          button: true,
          selected: active,
          child: Material(
            color: active ? p.raised : Colors.transparent,
            borderRadius: AegisRadii.tile,
            clipBehavior: Clip.antiAlias,
            child: InkWell(
              onTap: onTap,
              child: Padding(
                padding: EdgeInsets.symmetric(
                  horizontal: compact ? 0 : 12,
                  vertical: 10,
                ),
                child: Row(
                  mainAxisAlignment: compact
                      ? MainAxisAlignment.center
                      : MainAxisAlignment.start,
                  children: [
                    Icon(icon, size: 20, color: active ? p.accent : p.muted),
                    if (!compact) ...[
                      const SizedBox(width: 12),
                      Expanded(
                        child: Text(
                          label,
                          style: context.text.bodyMedium?.copyWith(
                            fontWeight: active
                                ? FontWeight.w600
                                : FontWeight.w500,
                            color: active ? p.text : p.muted,
                          ),
                        ),
                      ),
                    ],
                  ],
                ),
              ),
            ),
          ),
        ),
      ),
    );
  }

  static const _groups = [
    [Destination.overview, Destination.urge, Destination.progress],
    [
      Destination.protection,
      Destination.safeSearch,
      Destination.rules,
      Destination.accountability,
    ],
  ];

  Widget _sidebar(bool compact) {
    final p = context.palette;
    Widget item(Destination d) => _navButton(
      icon:
          destination == d ||
              d == Destination.settings && destination.behindSettings
          ? d.activeIcon
          : d.icon,
      label: d.label,
      compact: compact,
      active:
          destination == d ||
          d == Destination.settings && destination.behindSettings,
      onTap: () => go(d),
    );
    return Container(
      width: compact ? 68 : 216,
      color: p.canvas,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          DragToMoveArea(
            child: SizedBox(
              height: 56,
              child: Padding(
                padding: EdgeInsets.symmetric(horizontal: compact ? 0 : 22),
                child: Row(
                  mainAxisAlignment: compact
                      ? MainAxisAlignment.center
                      : MainAxisAlignment.start,
                  children: [
                    Image.asset(
                      'assets/brand/logo_small.png',
                      width: 26,
                      height: 26,
                      filterQuality: FilterQuality.medium,
                      excludeFromSemantics: true,
                    ),
                    if (!compact) ...[
                      const SizedBox(width: 10),
                      Text(
                        'Aegis',
                        style: context.text.titleLarge?.copyWith(
                          fontWeight: FontWeight.w700,
                        ),
                      ),
                    ],
                  ],
                ),
              ),
            ),
          ),
          Expanded(
            child: ListView(
              padding: const EdgeInsets.fromLTRB(10, 8, 10, 8),
              children: [
                for (final (index, group) in _groups.indexed) ...[
                  if (index > 0) const SizedBox(height: 20),
                  for (final d in group) item(d),
                ],
              ],
            ),
          ),
          Padding(
            padding: const EdgeInsets.fromLTRB(10, 0, 10, 12),
            child: Column(
              children: [
                item(Destination.settings),
                _navButton(
                  icon: AegisIcons.help,
                  label: 'Help',
                  compact: compact,
                  onTap: _showHelp,
                ),
              ],
            ),
          ),
        ],
      ),
    );
  }

  Widget _titleBar() {
    final p = context.palette;
    final c = widget.controller;
    final view = c.protection;
    final color = switch (view.level) {
      ProtectionLevel.on => p.success,
      ProtectionLevel.attention => p.warning,
      ProtectionLevel.off => p.accent,
      ProtectionLevel.unavailable => p.muted,
    };
    return SizedBox(
      height: 48,
      child: Row(
        children: [
          const SizedBox(width: 12),
          // Overview already says this in full.
          if (destination != Destination.overview || c.fixtureMode)
            Tooltip(
              message: view.detail,
              child: InkWell(
                onTap: () => go(Destination.overview),
                borderRadius: AegisRadii.control,
                child: Padding(
                  padding: const EdgeInsets.symmetric(
                    horizontal: 8,
                    vertical: 6,
                  ),
                  child: Row(
                    mainAxisSize: MainAxisSize.min,
                    children: [
                      Container(
                        width: 8,
                        height: 8,
                        decoration: BoxDecoration(
                          color: color,
                          shape: BoxShape.circle,
                        ),
                      ),
                      const SizedBox(width: 8),
                      Text(
                        c.fixtureMode ? 'Preview with sample data' : view.title,
                        style: context.text.bodySmall?.copyWith(color: p.text),
                      ),
                    ],
                  ),
                ),
              ),
            ),
          Expanded(
            child: DragToMoveArea(child: Container(color: Colors.transparent)),
          ),
          Tooltip(
            message: 'Search and quick actions',
            child: Material(
              color: p.surface,
              shape: RoundedRectangleBorder(
                borderRadius: AegisRadii.control,
                side: BorderSide(color: p.border),
              ),
              clipBehavior: Clip.antiAlias,
              child: InkWell(
                onTap: _openCommandBar,
                child: SizedBox(
                  width: 232,
                  height: 32,
                  child: Padding(
                    padding: const EdgeInsets.symmetric(horizontal: 10),
                    child: Row(
                      children: [
                        Icon(AegisIcons.search, size: 16, color: p.muted),
                        const SizedBox(width: 8),
                        Expanded(
                          child: Text(
                            'Search or type a website',
                            style: context.text.bodySmall,
                          ),
                        ),
                        Text('Ctrl K', style: context.text.bodySmall),
                      ],
                    ),
                  ),
                ),
              ),
            ),
          ),
          const SizedBox(width: 8),
          SizedBox(
            width: 40,
            height: 40,
            child: c.refreshing
                ? Center(
                    child: SizedBox(
                      width: 14,
                      height: 14,
                      child: CircularProgressIndicator(
                        strokeWidth: 2,
                        color: p.muted,
                        semanticsLabel: 'Refreshing',
                      ),
                    ),
                  )
                : IconButton(
                    tooltip: 'Refresh (Ctrl+R)',
                    onPressed: c.refresh,
                    color: p.muted,
                    icon: const Icon(AegisIcons.refresh, size: 18),
                  ),
          ),
          const SizedBox(width: 8),
          _WindowCaptionButton(
            icon: AegisIcons.minimize,
            tooltip: 'Minimize',
            iconColor: p.muted,
            hoverColor: p.raised,
            onPressed: widget.nativeWindow ? windowManager.minimize : () {},
          ),
          _WindowCaptionButton(
            icon: AegisIcons.close,
            tooltip: 'Close window (protection keeps running)',
            iconColor: p.muted,
            hoverColor: const Color(0xFFE81123),
            hoverIconColor: Colors.white,
            onPressed: widget.nativeWindow ? _handleWindowClose : () {},
          ),
        ],
      ),
    );
  }

  @override
  Widget build(BuildContext context) {
    final c = widget.controller;
    return FocusableActionDetector(
      autofocus: true,
      shortcuts: _desktopShortcuts,
      actions: <Type, Action<Intent>>{
        _NavigateIntent: CallbackAction<_NavigateIntent>(
          onInvoke: (intent) => go(intent.destination),
        ),
        _RefreshIntent: CallbackAction<_RefreshIntent>(
          onInvoke: (_) => c.refreshing ? null : c.refresh(),
        ),
        _CommandIntent: CallbackAction<_CommandIntent>(
          onInvoke: (_) => _openCommandBar(),
        ),
      },
      child: Scaffold(
        body: LayoutBuilder(
          builder: (context, constraints) => Row(
            children: [
              RepaintBoundary(child: _sidebar(constraints.maxWidth < 1100)),
              Expanded(
                child: ListenableBuilder(
                  listenable: c,
                  builder: (context, _) => Column(
                    children: [
                      _titleBar(),
                      Expanded(child: _content(c)),
                    ],
                  ),
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }

  Widget _content(BackendController c) {
    final s = c.snapshot;
    final p = context.palette;
    return SingleChildScrollView(
      controller: scroll,
      padding: const EdgeInsets.fromLTRB(20, 8, 24, 32),
      child: Align(
        alignment: Alignment.topCenter,
        child: ConstrainedBox(
          constraints: const BoxConstraints(maxWidth: 1040),
          child: TweenAnimationBuilder<double>(
            // A short settle when the page changes; content is always visible.
            key: ValueKey(destination),
            tween: Tween(begin: 6, end: 0),
            duration: context.motion(),
            curve: Curves.easeOutCubic,
            builder: (context, offset, child) =>
                Transform.translate(offset: Offset(0, offset), child: child),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                if (destination.summary.isNotEmpty) ...[
                  Semantics(
                    header: true,
                    child: Text(
                      destination.label,
                      style: context.text.headlineLarge,
                    ),
                  ),
                  const SizedBox(height: 4),
                  Text(
                    destination.summary,
                    style: context.text.bodyMedium?.copyWith(color: p.muted),
                  ),
                  const SizedBox(height: 24),
                ],
                if (!s.connected &&
                    c.failure != null &&
                    destination != Destination.overview) ...[
                  NoteBar(
                    c.failure!.message,
                    icon: AegisIcons.disconnected,
                    action: TextButton(
                      onPressed: c.refreshing ? null : c.refresh,
                      child: const Text('Try again'),
                    ),
                  ),
                  const SizedBox(height: 16),
                ],
                if (s.policyLocked &&
                    const {
                      Destination.protection,
                      Destination.safeSearch,
                      Destination.rules,
                    }.contains(destination)) ...[
                  NoteBar(
                    'Your lock is on. You can always make this stricter; loosening it needs your lock first.',
                    icon: AegisIcons.lock,
                    action: TextButton(
                      onPressed: () => go(Destination.accountability),
                      child: const Text('My commitment'),
                    ),
                  ),
                  const SizedBox(height: 16),
                ],
                page(),
              ],
            ),
          ),
        ),
      ),
    );
  }
}

class _WindowCaptionButton extends StatefulWidget {
  const _WindowCaptionButton({
    required this.icon,
    required this.tooltip,
    required this.onPressed,
    required this.iconColor,
    required this.hoverColor,
    this.hoverIconColor,
  });

  final IconData icon;
  final String tooltip;
  final VoidCallback onPressed;
  final Color iconColor;
  final Color hoverColor;
  final Color? hoverIconColor;

  @override
  State<_WindowCaptionButton> createState() => _WindowCaptionButtonState();
}

class _WindowCaptionButtonState extends State<_WindowCaptionButton> {
  bool _hovered = false;

  @override
  Widget build(BuildContext context) {
    return Tooltip(
      message: widget.tooltip,
      waitDuration: const Duration(milliseconds: 500),
      child: MouseRegion(
        onEnter: (_) => setState(() => _hovered = true),
        onExit: (_) => setState(() => _hovered = false),
        child: GestureDetector(
          onTap: widget.onPressed,
          behavior: HitTestBehavior.opaque,
          child: Container(
            width: 38,
            height: 32,
            alignment: Alignment.center,
            decoration: BoxDecoration(
              color: _hovered ? widget.hoverColor : Colors.transparent,
              borderRadius: BorderRadius.circular(4),
            ),
            child: Icon(
              widget.icon,
              size: 16,
              color: _hovered && widget.hoverIconColor != null
                  ? widget.hoverIconColor
                  : widget.iconColor,
            ),
          ),
        ),
      ),
    );
  }
}
