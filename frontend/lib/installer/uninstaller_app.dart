import 'dart:async';

import 'package:flutter/foundation.dart';
import 'package:flutter/material.dart';
import 'package:window_manager/window_manager.dart';

import 'installer_service.dart';

/// All 19 principal and conditional frames defined in the AEGIS Desktop Uninstaller Specification.
enum UninstallerFrameId {
  // GROUP A: Common Removal Flow
  u01RemoveAegis,
  u10FinalRemovalReview,
  u11WindowsAuthorization,
  u12Removing,
  u13NetworkRestoration,
  u14RemovalComplete,

  // GROUP B: Self-Commitment Branch
  u02SelfCommitmentOverview,
  u03StatementConfirmation,
  u04SelfWaitingPeriod,
  u05WaitingPeriodComplete,

  // GROUP C: Partner-Assisted Branch
  u06PartnerOverview,
  u07PartnerPasscode,
  u08PartnerRecovery,

  // GROUP D: Errors & Recovery States
  u15PartialRemoval,
  u16NetworkRestorationFailure,
  u17ServiceUnavailable,
  u18AuthorizationFailed,
  u19RestartRequired,
}

class UninstallerApp extends StatefulWidget {
  const UninstallerApp({
    super.key,
    this.initialFrame,
    this.initialLock,
    this.initialAdmin,
    this.initialUnlocked = false,
    this.initialUninstalling = false,
    this.initialProgress = 0.0,
    this.initialStatusMessage = 'Preparing uninstallation...',
    this.initialComplete = false,
    this.initialDarkTheme = true,
    this.disableWindowManager = false,
  });

  final UninstallerFrameId? initialFrame;
  final CommitmentLockData? initialLock;
  final bool? initialAdmin;
  final bool initialUnlocked;
  final bool initialUninstalling;
  final double initialProgress;
  final String initialStatusMessage;
  final bool initialComplete;
  final bool initialDarkTheme;
  final bool disableWindowManager;

  @override
  State<UninstallerApp> createState() => _UninstallerAppState();
}

class _UninstallerAppState extends State<UninstallerApp> {
  late UninstallerFrameId _currentFrame;
  late bool _isDarkTheme;
  late bool _isAdmin;
  late bool _loading;
  CommitmentLockData? _lock;
  Timer? _countdownTimer;

  // Typed confirmation before a cooldown starts
  static const String _confirmationPhrase = 'I want to remove AEGIS';
  final TextEditingController _statementConfirmController =
      TextEditingController();
  String? _requestError;
  bool _statementMatches = false;

  // Partner PIN state
  final TextEditingController _pinController = TextEditingController();
  bool _obscurePin = true;
  String? _pinError;
  bool _checkingApproval = false;
  bool _unlocked = false;

  // Final removal review options
  bool _keepSettings = false;

  // Uninstall execution state
  double _uninstallProgress = 0.0;
  String _statusMessage = 'Preparing uninstallation...';
  int _completedTaskIndex = 0;
  String? _uninstallError;

  @override
  void initState() {
    super.initState();
    _isDarkTheme = widget.initialDarkTheme;
    _unlocked = widget.initialUnlocked;
    _uninstallProgress = widget.initialProgress;
    _statusMessage = widget.initialStatusMessage;

    if (widget.initialLock != null) {
      _lock = widget.initialLock;
    }

    if (widget.initialFrame != null) {
      _currentFrame = widget.initialFrame!;
      _loading = false;
      _isAdmin = widget.initialAdmin ?? true;
    } else if (widget.initialUninstalling) {
      _currentFrame = UninstallerFrameId.u12Removing;
      _loading = false;
      _isAdmin = widget.initialAdmin ?? true;
    } else if (widget.initialComplete) {
      _currentFrame = UninstallerFrameId.u14RemovalComplete;
      _loading = false;
      _isAdmin = widget.initialAdmin ?? true;
    } else if (widget.initialUnlocked) {
      _currentFrame = UninstallerFrameId.u10FinalRemovalReview;
      _loading = false;
      _isAdmin = widget.initialAdmin ?? true;
    } else {
      _currentFrame = UninstallerFrameId.u01RemoveAegis;
      _loading = true;
      _isAdmin = widget.initialAdmin ?? false;
      _initialize();
    }

    if (_lock != null && _lock!.isCooldown && _lock!.isWaiting) {
      _startTimer();
    }
  }

  @override
  void dispose() {
    _countdownTimer?.cancel();
    _statementConfirmController.dispose();
    _pinController.dispose();
    super.dispose();
  }

  Future<void> _initialize() async {
    final admin = await InstallerService.isAdministrator();
    final lock = admin ? await InstallerService.readCommitmentLock() : null;

    if (mounted) {
      setState(() {
        _isAdmin = admin;
        _lock = lock;
        _loading = false;
        _currentFrame = UninstallerFrameId.u01RemoveAegis;
      });

      if (lock != null && lock.isCooldown && lock.isWaiting) {
        _startTimer();
      }
    }
  }

  void _startTimer() {
    _countdownTimer?.cancel();
    _countdownTimer = Timer.periodic(const Duration(seconds: 1), (timer) async {
      if (!mounted) return;
      setState(() {});
      // The service decides when the wait is over; ask it every few seconds
      // once this PC's clock says it should be.
      if (_lock?.isCooldownExpired != true || timer.tick % 5 != 0) return;
      final lock = await InstallerService.readCommitmentLock();
      if (!mounted || !timer.isActive || lock == null) return;
      setState(() => _lock = lock);
      if (lock.approvalAvailable) {
        timer.cancel();
        if (_currentFrame == UninstallerFrameId.u04SelfWaitingPeriod) {
          _navigateTo(UninstallerFrameId.u05WaitingPeriodComplete);
        }
      }
    });
  }

  Future<void> _requestAdminElevation() async {
    try {
      await InstallerService.relaunchAsAdmin(['--uninstaller']);
    } catch (_) {
      if (mounted) _navigateTo(UninstallerFrameId.u18AuthorizationFailed);
    }
  }

  // --- Strict Monochrome & Cool Slate Design Tokens (ABSOLUTELY ZERO AMBER) ---
  Color get _bgBase =>
      _isDarkTheme ? const Color(0xFF0A0B0E) : const Color(0xFFF8FAFC);
  Color get _surface1 =>
      _isDarkTheme ? const Color(0xFF14161B) : const Color(0xFFFFFFFF);
  Color get _surface2 =>
      _isDarkTheme ? const Color(0xFF1E2128) : const Color(0xFFF1F5F9);
  Color get _surface3 =>
      _isDarkTheme ? const Color(0xFF262A33) : const Color(0xFFE2E8F0);
  Color get _subtleBorder =>
      _isDarkTheme ? const Color(0xFF23262E) : const Color(0xFFE2E8F0);
  Color get _strongBorder =>
      _isDarkTheme ? const Color(0xFF3A3F4B) : const Color(0xFFCBD5E1);
  Color get _primaryText =>
      _isDarkTheme ? const Color(0xFFF5F6F8) : const Color(0xFF0F172A);
  Color get _secondaryText =>
      _isDarkTheme ? const Color(0xFFA7ADBA) : const Color(0xFF475569);
  Color get _tertiaryText =>
      _isDarkTheme ? const Color(0xFF8A90A0) : const Color(0xFF64748B);
  Color get _primaryCtaBg =>
      _isDarkTheme ? const Color(0xFFFFFFFF) : const Color(0xFF0F172A);
  Color get _primaryCtaText =>
      _isDarkTheme ? const Color(0xFF0A0B0E) : const Color(0xFFFFFFFF);
  Color get _successColor =>
      _isDarkTheme ? const Color(0xFF34D399) : const Color(0xFF047857);
  Color get _successContainer =>
      _isDarkTheme ? const Color(0xFF0F2A22) : const Color(0xFFECFDF5);
  Color get _errorColor =>
      _isDarkTheme ? const Color(0xFFF87171) : const Color(0xFFB91C1C);

  // Active Milestone: 1 = Review, 2 = Remove & Restore, 3 = Complete
  int get _activeMilestone {
    switch (_currentFrame) {
      case UninstallerFrameId.u01RemoveAegis:
      case UninstallerFrameId.u02SelfCommitmentOverview:
      case UninstallerFrameId.u03StatementConfirmation:
      case UninstallerFrameId.u04SelfWaitingPeriod:
      case UninstallerFrameId.u05WaitingPeriodComplete:
      case UninstallerFrameId.u06PartnerOverview:
      case UninstallerFrameId.u07PartnerPasscode:
      case UninstallerFrameId.u08PartnerRecovery:
      case UninstallerFrameId.u10FinalRemovalReview:
        return 1;
      case UninstallerFrameId.u11WindowsAuthorization:
      case UninstallerFrameId.u12Removing:
      case UninstallerFrameId.u13NetworkRestoration:
        return 2;
      case UninstallerFrameId.u14RemovalComplete:
      case UninstallerFrameId.u15PartialRemoval:
      case UninstallerFrameId.u16NetworkRestorationFailure:
      case UninstallerFrameId.u17ServiceUnavailable:
      case UninstallerFrameId.u18AuthorizationFailed:
      case UninstallerFrameId.u19RestartRequired:
        return 3;
    }
  }

  void _navigateTo(UninstallerFrameId frame) {
    setState(() => _currentFrame = frame);
  }

  void _onContinueFromOverview() {
    if (!_isAdmin) {
      _navigateTo(UninstallerFrameId.u11WindowsAuthorization);
      return;
    }
    final lock = _lock;
    if (lock == null ||
        (lock.armed && !lock.isPartnerPin && !lock.isCooldown)) {
      _navigateTo(UninstallerFrameId.u17ServiceUnavailable);
      return;
    }
    if (lock.armed && !_unlocked) {
      if (lock.isPartnerPin) {
        _navigateTo(
          lock.approvalAvailable
              ? UninstallerFrameId.u10FinalRemovalReview
              : UninstallerFrameId.u06PartnerOverview,
        );
        return;
      }
      if (lock.isCooldown) {
        if (lock.isWaiting) {
          _navigateTo(UninstallerFrameId.u04SelfWaitingPeriod);
          return;
        }
        if (lock.approvalAvailable) {
          _navigateTo(UninstallerFrameId.u05WaitingPeriodComplete);
          return;
        }
        _navigateTo(UninstallerFrameId.u02SelfCommitmentOverview);
        return;
      }
    }
    _navigateTo(UninstallerFrameId.u10FinalRemovalReview);
  }

  Future<void> _verifyPartnerPin() async {
    final pin = _pinController.text.trim();
    if (_lock?.isPartnerPin != true || _checkingApproval || pin.isEmpty) return;
    setState(() => _checkingApproval = true);
    try {
      await InstallerService.approvePartnerRemoval(pin);
      if (!mounted) return;
      _pinController.clear();
      setState(() {
        _pinError = null;
        _unlocked = true;
      });
      _navigateTo(UninstallerFrameId.u10FinalRemovalReview);
    } catch (_) {
      if (mounted) {
        setState(
          () => _pinError =
              'Approval failed. Check the passphrase or wait before retrying.',
        );
      }
    } finally {
      if (mounted) setState(() => _checkingApproval = false);
    }
  }

  Future<void> _partnerRecovery() async {
    final ready = _lock?.recoveryState == 'READY';
    try {
      final updated = ready
          ? await InstallerService.endPartnerLock()
          : await InstallerService.startPartnerRecovery();
      if (!mounted) return;
      if (updated == null) {
        _navigateTo(UninstallerFrameId.u17ServiceUnavailable);
        return;
      }
      setState(() => _lock = updated);
      if (ready) _navigateTo(UninstallerFrameId.u10FinalRemovalReview);
    } catch (error) {
      _showRequestError(error);
    }
  }

  String get _recoveryText {
    final at = DateTime.tryParse(_lock?.recoveryAt ?? '')?.toLocal();
    return switch (_lock?.recoveryState) {
      'READY' =>
        'The 7 days are over. You have 24 hours to end the partner lock and continue removing Aegis.',
      'WAITING' when at != null =>
        'The wait is running. Come back on ${at.day}/${at.month}/${at.year} after ${at.hour.toString().padLeft(2, '0')}:${at.minute.toString().padLeft(2, '0')}. You then have 24 hours to end the lock.',
      _ =>
        'Ask your partner first. If the passphrase is lost or they are gone, you can wait 7 days and then end the lock without them.',
    };
  }

  Future<void> _initiateCooldown() async {
    if (_lock == null) return;
    try {
      final updated = await InstallerService.requestUnlockCooldown();
      if (!mounted) return;
      if (updated == null) {
        _navigateTo(UninstallerFrameId.u17ServiceUnavailable);
        return;
      }
      setState(() {
        _lock = updated;
      });
      _startTimer();
      _navigateTo(UninstallerFrameId.u04SelfWaitingPeriod);
    } catch (error) {
      _showRequestError(error);
    }
  }

  Future<void> _cancelRemovalRequest() async {
    try {
      await InstallerService.cancelRemovalApproval();
      final lock = await InstallerService.readCommitmentLock();
      if (!mounted) return;
      _countdownTimer?.cancel();
      setState(() {
        _lock = lock;
        _unlocked = false;
        _currentFrame = UninstallerFrameId.u01RemoveAegis;
      });
    } catch (error) {
      _showRequestError(error);
    }
  }

  void _showRequestError(Object error) {
    if (!mounted) return;
    _requestError = error is StateError ? error.message : null;
    _navigateTo(UninstallerFrameId.u18AuthorizationFailed);
  }

  void _startLiveUninstallation() {
    _navigateTo(UninstallerFrameId.u12Removing);
    setState(() {
      _uninstallProgress = 0.05;
      _completedTaskIndex = 0;
      _statusMessage = 'Verifying removal authorization...';
      _uninstallError = null;
    });

    InstallerService.runUninstall(keepSettings: _keepSettings).listen((event) {
      if (!mounted) return;
      if (event.containsKey('error')) {
        setState(() {
          _uninstallError = event['error'] as String;
          _requestError = _uninstallError;
          _currentFrame = _uninstallError!.contains('POLICY_LOCKED')
              ? UninstallerFrameId.u18AuthorizationFailed
              : UninstallerFrameId.u16NetworkRestorationFailure;
        });
      } else {
        final pct = (event['percent'] as int? ?? 50) / 100.0;
        final msg = event['message'] as String? ?? 'Removing...';
        setState(() {
          _uninstallProgress = pct;
          _statusMessage = msg;
          if (pct >= 0.25) _completedTaskIndex = 1;
          if (pct >= 0.50) _completedTaskIndex = 2;
          if (pct >= 0.75) {
            _completedTaskIndex = 3;
          }
          if (pct >= 1.0) {
            _completedTaskIndex = 4;
            _navigateTo(
              event['restart_required'] == true
                  ? UninstallerFrameId.u19RestartRequired
                  : UninstallerFrameId.u14RemovalComplete,
            );
          }
        });
      }
    });
  }

  @override
  Widget build(BuildContext context) {
    return MaterialApp(
      debugShowCheckedModeBanner: false,
      theme: _isDarkTheme ? ThemeData.dark() : ThemeData.light(),
      home: Scaffold(
        backgroundColor: _bgBase,
        body: Column(
          children: [
            _buildCustomHeader(),
            Expanded(
              child: _loading
                  ? Center(
                      child: CircularProgressIndicator(color: _primaryText),
                    )
                  : _buildCurrentFrame(),
            ),
          ],
        ),
      ),
    );
  }

  // --- Header Shell: Logo, Wordmark, Frame Selector, 3-Milestone Stepper & Window Controls ---
  Widget _buildCustomHeader() {
    return DragToMoveArea(
      child: Container(
        height: 60,
        padding: const EdgeInsets.symmetric(horizontal: 16),
        decoration: BoxDecoration(
          color: _surface1,
          border: Border(bottom: BorderSide(color: _subtleBorder, width: 1)),
        ),
        child: Row(
          children: [
            // Left: Shield & Wordmark
            Container(
              width: 24,
              height: 24,
              decoration: BoxDecoration(
                color: _surface2,
                borderRadius: BorderRadius.circular(6),
                border: Border.all(color: _subtleBorder),
              ),
              child: Icon(
                Icons.wb_twilight_rounded,
                size: 14,
                color: _primaryText,
              ),
            ),
            const SizedBox(width: 8),
            Text(
              'AEGIS Uninstaller',
              style: TextStyle(
                fontFamily: 'Inter',
                fontSize: 12.5,
                fontWeight: FontWeight.w700,
                color: _primaryText,
                letterSpacing: 0.2,
              ),
            ),
            const SizedBox(width: 8),

            // Screen Selector (Review any of the 19 uninstaller screens)
            if (kDebugMode)
              PopupMenuButton<UninstallerFrameId>(
                tooltip:
                    'Current: ${_getFrameLabel(_currentFrame)} (Click to switch)',
                initialValue: _currentFrame,
                onSelected: (frame) => setState(() => _currentFrame = frame),
                color: _surface1,
                shape: RoundedRectangleBorder(
                  borderRadius: BorderRadius.circular(10),
                  side: BorderSide(color: _subtleBorder),
                ),
                child: Container(
                  padding: const EdgeInsets.symmetric(
                    horizontal: 6,
                    vertical: 3,
                  ),
                  decoration: BoxDecoration(
                    color: _surface2,
                    borderRadius: BorderRadius.circular(5),
                    border: Border.all(color: _subtleBorder),
                  ),
                  child: Row(
                    mainAxisSize: MainAxisSize.min,
                    children: [
                      Text(
                        _getFrameCode(_currentFrame),
                        style: TextStyle(
                          fontFamily: 'Inter',
                          fontSize: 10.5,
                          color: _primaryText,
                          fontWeight: FontWeight.w600,
                        ),
                      ),
                      const SizedBox(width: 2),
                      Icon(
                        Icons.arrow_drop_down,
                        size: 13,
                        color: _secondaryText,
                      ),
                    ],
                  ),
                ),
                itemBuilder: (context) => [
                  _buildPopupSection('Group A: Common Removal'),
                  _buildPopupItem(
                    UninstallerFrameId.u01RemoveAegis,
                    'U01: Remove AEGIS',
                  ),
                  _buildPopupItem(
                    UninstallerFrameId.u10FinalRemovalReview,
                    'U10: Final Review',
                  ),
                  _buildPopupItem(
                    UninstallerFrameId.u11WindowsAuthorization,
                    'U11: Windows Authorization',
                  ),
                  _buildPopupItem(
                    UninstallerFrameId.u12Removing,
                    'U12: Removing',
                  ),
                  _buildPopupItem(
                    UninstallerFrameId.u13NetworkRestoration,
                    'U13: Network Restoration',
                  ),
                  _buildPopupItem(
                    UninstallerFrameId.u14RemovalComplete,
                    'U14: Removal Complete',
                  ),
                  _buildPopupSection('Group B: Self-Commitment'),
                  _buildPopupItem(
                    UninstallerFrameId.u02SelfCommitmentOverview,
                    'U02: Self Overview',
                  ),
                  _buildPopupItem(
                    UninstallerFrameId.u03StatementConfirmation,
                    'U03: Statement Confirmation',
                  ),
                  _buildPopupItem(
                    UninstallerFrameId.u04SelfWaitingPeriod,
                    'U04: Self Waiting Period',
                  ),
                  _buildPopupItem(
                    UninstallerFrameId.u05WaitingPeriodComplete,
                    'U05: Waiting Complete',
                  ),
                  _buildPopupSection('Group C: Partner-Assisted'),
                  _buildPopupItem(
                    UninstallerFrameId.u06PartnerOverview,
                    'U06: Partner Overview',
                  ),
                  _buildPopupItem(
                    UninstallerFrameId.u07PartnerPasscode,
                    'U07: Partner Passcode',
                  ),
                  _buildPopupItem(
                    UninstallerFrameId.u08PartnerRecovery,
                    'U08: Partner Recovery',
                  ),
                  _buildPopupSection('Group D: Errors & Recovery'),
                  _buildPopupItem(
                    UninstallerFrameId.u15PartialRemoval,
                    'U15: Partial Removal',
                  ),
                  _buildPopupItem(
                    UninstallerFrameId.u16NetworkRestorationFailure,
                    'U16: Network Failure',
                  ),
                  _buildPopupItem(
                    UninstallerFrameId.u17ServiceUnavailable,
                    'U17: Service Unavailable',
                  ),
                  _buildPopupItem(
                    UninstallerFrameId.u18AuthorizationFailed,
                    'U18: Authorization Failed',
                  ),
                  _buildPopupItem(
                    UninstallerFrameId.u19RestartRequired,
                    'U19: Restart Required',
                  ),
                ],
              ),
            const Spacer(),

            // Middle: Three-Milestone Stepper (01 Review, 02 Remove, 03 Complete)
            Row(
              mainAxisSize: MainAxisSize.min,
              children: [
                _buildMilestonePill(1, 'Review'),
                _buildMilestoneDivider(),
                _buildMilestonePill(2, 'Remove'),
                _buildMilestoneDivider(),
                _buildMilestonePill(3, 'Complete'),
              ],
            ),
            const Spacer(),

            // Light/Dark Theme Switcher
            IconButton(
              icon: Icon(
                _isDarkTheme
                    ? Icons.light_mode_outlined
                    : Icons.dark_mode_outlined,
                size: 16,
                color: _secondaryText,
              ),
              tooltip: _isDarkTheme
                  ? 'Switch to Light Theme'
                  : 'Switch to Dark Theme',
              splashRadius: 16,
              onPressed: () => setState(() => _isDarkTheme = !_isDarkTheme),
            ),

            // Minimize Window
            IconButton(
              icon: Icon(Icons.remove, size: 16, color: _secondaryText),
              tooltip: 'Minimize',
              splashRadius: 16,
              onPressed: widget.disableWindowManager
                  ? null
                  : () => windowManager.minimize(),
            ),

            // Close Window
            IconButton(
              icon: Icon(Icons.close, size: 16, color: _secondaryText),
              tooltip: 'Close Uninstaller',
              splashRadius: 16,
              onPressed: widget.disableWindowManager
                  ? null
                  : () => windowManager.destroy(),
            ),
          ],
        ),
      ),
    );
  }

  Widget _buildMilestonePill(int index, String label) {
    final isActive = _activeMilestone == index;
    final isDone = _activeMilestone > index;

    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 4),
      decoration: BoxDecoration(
        color: isActive
            ? _surface3
            : isDone
            ? _surface2
            : Colors.transparent,
        borderRadius: BorderRadius.circular(12),
        border: Border.all(color: isActive ? _primaryText : _subtleBorder),
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          if (isDone)
            Icon(Icons.check, size: 11, color: _successColor)
          else
            Text(
              '$index',
              style: TextStyle(
                fontFamily: 'Inter',
                fontSize: 10.5,
                fontWeight: FontWeight.w700,
                color: isActive ? _primaryText : _tertiaryText,
              ),
            ),
          const SizedBox(width: 6),
          Text(
            label,
            style: TextStyle(
              fontFamily: 'Inter',
              fontSize: 11,
              fontWeight: isActive ? FontWeight.w600 : FontWeight.w400,
              color: isActive
                  ? _primaryText
                  : isDone
                  ? _primaryText
                  : _tertiaryText,
            ),
          ),
        ],
      ),
    );
  }

  Widget _buildMilestoneDivider() {
    return Container(
      width: 14,
      height: 1,
      color: _subtleBorder,
      margin: const EdgeInsets.symmetric(horizontal: 4),
    );
  }

  PopupMenuEntry<UninstallerFrameId> _buildPopupSection(String title) {
    return PopupMenuItem<UninstallerFrameId>(
      enabled: false,
      height: 24,
      child: Text(
        title.toUpperCase(),
        style: TextStyle(
          fontFamily: 'Inter',
          fontSize: 9.5,
          fontWeight: FontWeight.w700,
          color: _tertiaryText,
          letterSpacing: 0.8,
        ),
      ),
    );
  }

  PopupMenuItem<UninstallerFrameId> _buildPopupItem(
    UninstallerFrameId id,
    String label,
  ) {
    final isSelected = _currentFrame == id;
    return PopupMenuItem<UninstallerFrameId>(
      value: id,
      height: 32,
      child: Text(
        label,
        style: TextStyle(
          fontFamily: 'Inter',
          fontSize: 12,
          fontWeight: isSelected ? FontWeight.w600 : FontWeight.w400,
          color: isSelected ? _primaryText : _secondaryText,
        ),
      ),
    );
  }

  String _getFrameCode(UninstallerFrameId id) {
    switch (id) {
      case UninstallerFrameId.u01RemoveAegis:
        return 'U01';
      case UninstallerFrameId.u02SelfCommitmentOverview:
        return 'U02';
      case UninstallerFrameId.u03StatementConfirmation:
        return 'U03';
      case UninstallerFrameId.u04SelfWaitingPeriod:
        return 'U04';
      case UninstallerFrameId.u05WaitingPeriodComplete:
        return 'U05';
      case UninstallerFrameId.u06PartnerOverview:
        return 'U06';
      case UninstallerFrameId.u07PartnerPasscode:
        return 'U07';
      case UninstallerFrameId.u08PartnerRecovery:
        return 'U08';
      case UninstallerFrameId.u10FinalRemovalReview:
        return 'U10';
      case UninstallerFrameId.u11WindowsAuthorization:
        return 'U11';
      case UninstallerFrameId.u12Removing:
        return 'U12';
      case UninstallerFrameId.u13NetworkRestoration:
        return 'U13';
      case UninstallerFrameId.u14RemovalComplete:
        return 'U14';
      case UninstallerFrameId.u15PartialRemoval:
        return 'U15';
      case UninstallerFrameId.u16NetworkRestorationFailure:
        return 'U16';
      case UninstallerFrameId.u17ServiceUnavailable:
        return 'U17';
      case UninstallerFrameId.u18AuthorizationFailed:
        return 'U18';
      case UninstallerFrameId.u19RestartRequired:
        return 'U19';
    }
  }

  String _getFrameLabel(UninstallerFrameId id) {
    switch (id) {
      case UninstallerFrameId.u01RemoveAegis:
        return 'U01: Remove AEGIS';
      case UninstallerFrameId.u02SelfCommitmentOverview:
        return 'U02: Self Overview';
      case UninstallerFrameId.u03StatementConfirmation:
        return 'U03: Statement Match';
      case UninstallerFrameId.u04SelfWaitingPeriod:
        return 'U04: Self Cooldown';
      case UninstallerFrameId.u05WaitingPeriodComplete:
        return 'U05: Cooldown Done';
      case UninstallerFrameId.u06PartnerOverview:
        return 'U06: Partner Overview';
      case UninstallerFrameId.u07PartnerPasscode:
        return 'U07: Partner PIN';
      case UninstallerFrameId.u08PartnerRecovery:
        return 'U08: Partner Recovery';
      case UninstallerFrameId.u10FinalRemovalReview:
        return 'U10: Final Review';
      case UninstallerFrameId.u11WindowsAuthorization:
        return 'U11: Windows UAC';
      case UninstallerFrameId.u12Removing:
        return 'U12: Removing';
      case UninstallerFrameId.u13NetworkRestoration:
        return 'U13: Network Detail';
      case UninstallerFrameId.u14RemovalComplete:
        return 'U14: Complete';
      case UninstallerFrameId.u15PartialRemoval:
        return 'U15: Partial';
      case UninstallerFrameId.u16NetworkRestorationFailure:
        return 'U16: Network Error';
      case UninstallerFrameId.u17ServiceUnavailable:
        return 'U17: Service Error';
      case UninstallerFrameId.u18AuthorizationFailed:
        return 'U18: Auth Failed';
      case UninstallerFrameId.u19RestartRequired:
        return 'U19: Restart Needed';
    }
  }

  // --- Frame Dispatcher ---
  Widget _buildCurrentFrame() {
    switch (_currentFrame) {
      case UninstallerFrameId.u01RemoveAegis:
        return _buildFrameU01RemoveAegis();
      case UninstallerFrameId.u02SelfCommitmentOverview:
        return _buildFrameU02SelfCommitmentOverview();
      case UninstallerFrameId.u03StatementConfirmation:
        return _buildFrameU03StatementConfirmation();
      case UninstallerFrameId.u04SelfWaitingPeriod:
        return _buildFrameU04SelfWaitingPeriod();
      case UninstallerFrameId.u05WaitingPeriodComplete:
        return _buildFrameU05WaitingPeriodComplete();
      case UninstallerFrameId.u06PartnerOverview:
        return _buildFrameU06PartnerOverview();
      case UninstallerFrameId.u07PartnerPasscode:
        return _buildFrameU07PartnerPasscode();
      case UninstallerFrameId.u08PartnerRecovery:
        return _buildFrameU08PartnerRecovery();
      case UninstallerFrameId.u10FinalRemovalReview:
        return _buildFrameU10FinalRemovalReview();
      case UninstallerFrameId.u11WindowsAuthorization:
        return _buildFrameU11WindowsAuthorization();
      case UninstallerFrameId.u12Removing:
        return _buildFrameU12Removing();
      case UninstallerFrameId.u13NetworkRestoration:
        return _buildFrameU13NetworkRestoration();
      case UninstallerFrameId.u14RemovalComplete:
        return _buildFrameU14RemovalComplete();
      case UninstallerFrameId.u15PartialRemoval:
        return _buildFrameU15PartialRemoval();
      case UninstallerFrameId.u16NetworkRestorationFailure:
        return _buildFrameU16NetworkRestorationFailure();
      case UninstallerFrameId.u17ServiceUnavailable:
        return _buildFrameU17ServiceUnavailable();
      case UninstallerFrameId.u18AuthorizationFailed:
        return _buildFrameU18AuthorizationFailed();
      case UninstallerFrameId.u19RestartRequired:
        return _buildFrameU19RestartRequired();
    }
  }

  // ==========================================
  // PAGE U01: REMOVE AEGIS (ENTRY PAGE)
  // ==========================================
  Widget _buildFrameU01RemoveAegis() {
    final lock = _lock;
    final String policyDesc;
    final String policyBadge;
    if (lock == null) {
      policyBadge = 'NOT CHECKED';
      policyDesc = _isAdmin
          ? 'AEGIS couldn\'t read the commitment status from its service.'
          : 'Administrator approval is needed to check whether a commitment applies to removal.';
    } else if (!lock.armed) {
      policyBadge = 'STANDARD REMOVAL';
      policyDesc =
          'No additional commitment is active. Standard removal applies.';
    } else if (lock.isPartnerPin) {
      policyBadge = 'PARTNER-ASSISTED';
      policyDesc =
          'Partner-Assisted Commitment is configured. Removal requires your partner\'s passphrase.';
    } else if (lock.isCooldown) {
      policyBadge = 'SELF-COMMITMENT';
      policyDesc =
          'Self-Commitment is configured. Removal requires completing your configured ${lock.cooldownHours}-hour reflection cooldown.';
    } else {
      policyBadge = 'LOCKED';
      policyDesc = 'A commitment is active and removal is currently locked.';
    }

    return _buildStandardLayout(
      title: 'Remove AEGIS',
      subtitle:
          'We\'ll guide you through removing AEGIS and restoring the system settings it changed.',
      content: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          // Left: What will happen
          Expanded(
            flex: 6,
            child: Container(
              padding: const EdgeInsets.all(20),
              decoration: BoxDecoration(
                color: _surface1,
                borderRadius: BorderRadius.circular(16),
                border: Border.all(color: _subtleBorder),
              ),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(
                    'What will happen',
                    style: TextStyle(
                      fontFamily: 'Inter',
                      fontSize: 14,
                      fontWeight: FontWeight.w600,
                      color: _primaryText,
                    ),
                  ),
                  const SizedBox(height: 14),
                  _buildRemovalRow(
                    Icons.inventory_2_outlined,
                    'Application files',
                    'AEGIS application components will be removed.',
                  ),
                  const SizedBox(height: 12),
                  _buildRemovalRow(
                    Icons.miscellaneous_services_outlined,
                    'Background service',
                    'The AEGIS background service will be stopped and unregistered.',
                  ),
                  const SizedBox(height: 12),
                  _buildRemovalRow(
                    Icons.settings_ethernet_rounded,
                    'Network settings',
                    'AEGIS will attempt to restore the network configuration it previously changed.',
                  ),
                  const SizedBox(height: 12),
                  _buildRemovalRow(
                    Icons.folder_shared_outlined,
                    'Local data',
                    'Saved settings and local logs will be cleaned up based on your final review.',
                  ),
                ],
              ),
            ),
          ),
          const SizedBox(width: 16),

          // Right: Read-only Saved Commitment Summary
          Expanded(
            flex: 4,
            child: Container(
              padding: const EdgeInsets.all(20),
              decoration: BoxDecoration(
                color: _surface1,
                borderRadius: BorderRadius.circular(16),
                border: Border.all(color: _subtleBorder),
              ),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Container(
                    padding: const EdgeInsets.symmetric(
                      horizontal: 8,
                      vertical: 3,
                    ),
                    decoration: BoxDecoration(
                      color: _surface3,
                      borderRadius: BorderRadius.circular(6),
                    ),
                    child: Text(
                      policyBadge,
                      style: TextStyle(
                        fontFamily: 'Inter',
                        fontSize: 10,
                        fontWeight: FontWeight.w700,
                        color: _tertiaryText,
                        letterSpacing: 0.5,
                      ),
                    ),
                  ),
                  const SizedBox(height: 10),
                  Text(
                    'Active Policy',
                    style: TextStyle(
                      fontFamily: 'Inter',
                      fontSize: 14,
                      fontWeight: FontWeight.w600,
                      color: _primaryText,
                    ),
                  ),
                  const SizedBox(height: 8),
                  Text(
                    policyDesc,
                    style: TextStyle(
                      fontFamily: 'Inter',
                      fontSize: 12.5,
                      height: 1.45,
                      color: _secondaryText,
                    ),
                  ),
                  const Divider(height: 24, thickness: 1),
                  Row(
                    children: [
                      Icon(
                        Icons.lock_outline_rounded,
                        size: 14,
                        color: _tertiaryText,
                      ),
                      const SizedBox(width: 6),
                      Expanded(
                        child: Text(
                          lock == null
                              ? 'Status not read yet'
                              : 'Status from the AEGIS service',
                          style: TextStyle(
                            fontFamily: 'Inter',
                            fontSize: 11,
                            color: _tertiaryText,
                          ),
                        ),
                      ),
                    ],
                  ),
                ],
              ),
            ),
          ),
        ],
      ),
      secondaryActionLabel: 'Cancel and close',
      onSecondaryAction: () => windowManager.destroy(),
      primaryActionLabel: 'Continue',
      onPrimaryAction: _onContinueFromOverview,
    );
  }

  Widget _buildRemovalRow(IconData icon, String title, String description) {
    return Row(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Container(
          width: 32,
          height: 32,
          decoration: BoxDecoration(
            color: _surface2,
            borderRadius: BorderRadius.circular(8),
            border: Border.all(color: _subtleBorder),
          ),
          child: Icon(icon, size: 16, color: _primaryText),
        ),
        const SizedBox(width: 12),
        Expanded(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(
                title,
                style: TextStyle(
                  fontFamily: 'Inter',
                  fontSize: 13,
                  fontWeight: FontWeight.w600,
                  color: _primaryText,
                ),
              ),
              const SizedBox(height: 2),
              Text(
                description,
                style: TextStyle(
                  fontFamily: 'Inter',
                  fontSize: 12,
                  color: _secondaryText,
                ),
              ),
            ],
          ),
        ),
      ],
    );
  }

  // ==========================================
  // PAGE U02: SELF-COMMITMENT OVERVIEW
  // ==========================================
  Widget _buildFrameU02SelfCommitmentOverview() {
    final lock = _lock;
    final hours = lock?.cooldownHours ?? 2;

    return _buildStandardLayout(
      title: 'Your personal commitment',
      subtitle:
          'This installation has a self-managed commitment. Here\'s what applies before removal can continue.',
      content: Container(
        padding: const EdgeInsets.all(24),
        decoration: BoxDecoration(
          color: _surface1,
          borderRadius: BorderRadius.circular(16),
          border: Border.all(color: _subtleBorder),
        ),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            _buildTimelineItem(
              stepNumber: 1,
              title: 'Confirm your request',
              subtitle:
                  'Type a short sentence saying you want to remove AEGIS.',
              statusText: 'Required',
              isCompleted: false,
            ),
            const Divider(height: 32, thickness: 1),
            _buildTimelineItem(
              stepNumber: 2,
              title: 'Waiting period',
              subtitle:
                  'Complete your configured $hours-hour reflection waiting period.',
              statusText: 'Configured',
              isCompleted: false,
            ),
            const SizedBox(height: 20),
            _buildDisclosure(
              title: 'Why was this reflection period configured?',
              content:
                  'During setup, you chose a self-managed commitment to ensure that changes or removal occur after a calm pause rather than an impulsive decision.',
            ),
          ],
        ),
      ),
      secondaryActionLabel: 'Back',
      onSecondaryAction: () => _navigateTo(UninstallerFrameId.u01RemoveAegis),
      primaryActionLabel: 'Continue',
      onPrimaryAction: () =>
          _navigateTo(UninstallerFrameId.u03StatementConfirmation),
    );
  }

  Widget _buildTimelineItem({
    required int stepNumber,
    required String title,
    required String subtitle,
    required String statusText,
    required bool isCompleted,
  }) {
    return Row(
      children: [
        Container(
          width: 32,
          height: 32,
          decoration: BoxDecoration(
            color: isCompleted ? _successContainer : _surface2,
            shape: BoxShape.circle,
            border: Border.all(
              color: isCompleted ? _successColor : _strongBorder,
            ),
          ),
          child: Center(
            child: isCompleted
                ? Icon(Icons.check, size: 16, color: _successColor)
                : Text(
                    '$stepNumber',
                    style: TextStyle(
                      fontFamily: 'Inter',
                      fontSize: 12,
                      fontWeight: FontWeight.w700,
                      color: _primaryText,
                    ),
                  ),
          ),
        ),
        const SizedBox(width: 14),
        Expanded(
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(
                title,
                style: TextStyle(
                  fontFamily: 'Inter',
                  fontSize: 13.5,
                  fontWeight: FontWeight.w600,
                  color: _primaryText,
                ),
              ),
              const SizedBox(height: 2),
              Text(
                subtitle,
                style: TextStyle(
                  fontFamily: 'Inter',
                  fontSize: 12,
                  color: _secondaryText,
                ),
              ),
            ],
          ),
        ),
        Container(
          padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 3),
          decoration: BoxDecoration(
            color: _surface3,
            borderRadius: BorderRadius.circular(6),
          ),
          child: Text(
            statusText,
            style: TextStyle(
              fontFamily: 'Inter',
              fontSize: 11,
              fontWeight: FontWeight.w600,
              color: _tertiaryText,
            ),
          ),
        ),
      ],
    );
  }

  // ==========================================
  // PAGE U03: SELF-STATEMENT CONFIRMATION
  // ==========================================
  Widget _buildFrameU03StatementConfirmation() {
    return _buildStandardLayout(
      title: 'Confirm your request',
      subtitle: 'Pause and confirm that you want to start the waiting period.',
      content: Container(
        padding: const EdgeInsets.all(24),
        decoration: BoxDecoration(
          color: _surface1,
          borderRadius: BorderRadius.circular(16),
          border: Border.all(color: _subtleBorder),
        ),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Text(
              'TYPE THIS SENTENCE',
              style: TextStyle(
                fontFamily: 'Inter',
                fontSize: 11,
                fontWeight: FontWeight.w700,
                color: _tertiaryText,
                letterSpacing: 0.5,
              ),
            ),
            const SizedBox(height: 8),
            Container(
              padding: const EdgeInsets.all(14),
              decoration: BoxDecoration(
                color: _surface2,
                borderRadius: BorderRadius.circular(10),
                border: Border.all(color: _subtleBorder),
              ),
              child: Text(
                _confirmationPhrase,
                style: TextStyle(
                  fontFamily: 'Inter',
                  fontSize: 13,
                  height: 1.45,
                  fontStyle: FontStyle.italic,
                  color: _primaryText,
                ),
              ),
            ),
            const SizedBox(height: 18),
            Text(
              'CONFIRMATION',
              style: TextStyle(
                fontFamily: 'Inter',
                fontSize: 11,
                fontWeight: FontWeight.w700,
                color: _tertiaryText,
                letterSpacing: 0.5,
              ),
            ),
            const SizedBox(height: 8),
            TextField(
              controller: _statementConfirmController,
              maxLines: 2,
              style: TextStyle(
                fontFamily: 'Inter',
                fontSize: 13,
                color: _primaryText,
              ),
              onChanged: (text) {
                setState(() {
                  final typed = text.trim().replaceFirst(RegExp(r'\.$'), '');
                  _statementMatches =
                      typed.toLowerCase() == _confirmationPhrase.toLowerCase();
                });
              },
              decoration: InputDecoration(
                filled: true,
                fillColor: _surface2,
                hintText: 'Type the sentence above',
                hintStyle: TextStyle(
                  fontFamily: 'Inter',
                  fontSize: 12.5,
                  color: _tertiaryText,
                ),
                contentPadding: const EdgeInsets.all(12),
                border: OutlineInputBorder(
                  borderRadius: BorderRadius.circular(10),
                  borderSide: BorderSide(color: _subtleBorder),
                ),
                enabledBorder: OutlineInputBorder(
                  borderRadius: BorderRadius.circular(10),
                  borderSide: BorderSide(color: _subtleBorder),
                ),
                focusedBorder: OutlineInputBorder(
                  borderRadius: BorderRadius.circular(10),
                  borderSide: BorderSide(color: _strongBorder),
                ),
              ),
            ),
            const SizedBox(height: 12),
            Row(
              children: [
                Icon(Icons.info_outline, size: 14, color: _tertiaryText),
                const SizedBox(width: 8),
                Expanded(
                  child: Text(
                    'After confirmation, the configured waiting period will begin.',
                    style: TextStyle(
                      fontFamily: 'Inter',
                      fontSize: 12,
                      color: _secondaryText,
                    ),
                  ),
                ),
              ],
            ),
          ],
        ),
      ),
      secondaryActionLabel: 'Back',
      onSecondaryAction: () =>
          _navigateTo(UninstallerFrameId.u02SelfCommitmentOverview),
      primaryActionLabel: 'Confirm and continue',
      primaryActionEnabled: _statementMatches,
      onPrimaryAction: _initiateCooldown,
    );
  }

  // ==========================================
  // PAGE U04: SELF-COMMITMENT WAITING PERIOD
  // ==========================================
  Widget _buildFrameU04SelfWaitingPeriod() {
    final lock = _lock;
    final remaining =
        lock?.remainingCooldown ?? Duration(hours: lock?.cooldownHours ?? 2);
    final hoursStr = remaining.inHours.toString().padLeft(2, '0');
    final minutesStr = (remaining.inMinutes % 60).toString().padLeft(2, '0');
    final secondsStr = (remaining.inSeconds % 60).toString().padLeft(2, '0');
    final formattedTime = '$hoursStr:$minutesStr:$secondsStr';

    final totalSeconds = (lock?.cooldownHours ?? 2) * 3600;
    final progress = totalSeconds > 0
        ? (1.0 - (remaining.inSeconds / totalSeconds)).clamp(0.05, 0.95)
        : 0.5;

    return _buildStandardLayout(
      title: 'Waiting period in progress',
      subtitle:
          'Your configured waiting period is active. Removal can continue when it ends.',
      content: Center(
        child: Container(
          width: 540,
          padding: const EdgeInsets.all(32),
          decoration: BoxDecoration(
            color: _surface1,
            borderRadius: BorderRadius.circular(20),
            border: Border.all(color: _subtleBorder),
          ),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              Text(
                'TIME REMAINING',
                style: TextStyle(
                  fontFamily: 'Inter',
                  fontSize: 11,
                  fontWeight: FontWeight.w700,
                  color: _tertiaryText,
                  letterSpacing: 0.8,
                ),
              ),
              const SizedBox(height: 8),
              Text(
                formattedTime,
                style: TextStyle(
                  fontFamily: 'Inter',
                  fontSize: 44,
                  fontWeight: FontWeight.w700,
                  color: _primaryText,
                  fontFeatures: const [FontFeature.tabularFigures()],
                  letterSpacing: 2,
                ),
              ),
              const SizedBox(height: 4),
              Text(
                'Configured duration: ${lock?.cooldownHours ?? 2} hours',
                style: TextStyle(
                  fontFamily: 'Inter',
                  fontSize: 12,
                  color: _secondaryText,
                ),
              ),
              const SizedBox(height: 24),
              ClipRRect(
                borderRadius: BorderRadius.circular(4),
                child: LinearProgressIndicator(
                  value: progress,
                  backgroundColor: _surface3,
                  valueColor: AlwaysStoppedAnimation<Color>(_primaryText),
                  minHeight: 6,
                ),
              ),
              const SizedBox(height: 8),
              Row(
                mainAxisAlignment: MainAxisAlignment.spaceBetween,
                children: [
                  Text(
                    'Waiting period in progress',
                    style: TextStyle(
                      fontFamily: 'Inter',
                      fontSize: 11,
                      color: _tertiaryText,
                    ),
                  ),
                  Text(
                    '${(progress * 100).toInt()}% completed',
                    style: TextStyle(
                      fontFamily: 'Inter',
                      fontSize: 11,
                      fontWeight: FontWeight.w600,
                      color: _secondaryText,
                    ),
                  ),
                ],
              ),
              const Divider(height: 32, thickness: 1),
              Container(
                padding: const EdgeInsets.all(12),
                decoration: BoxDecoration(
                  color: _surface2,
                  borderRadius: BorderRadius.circular(8),
                ),
                child: Row(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Icon(
                      Icons.access_time_rounded,
                      size: 16,
                      color: _secondaryText,
                    ),
                    const SizedBox(width: 8),
                    Expanded(
                      child: Text(
                        'Closing this uninstaller will NOT reset your timer. The countdown persists in the background. You can reopen this uninstaller when the time has elapsed.',
                        style: TextStyle(
                          fontFamily: 'Inter',
                          fontSize: 12,
                          height: 1.45,
                          color: _secondaryText,
                        ),
                      ),
                    ),
                  ],
                ),
              ),
            ],
          ),
        ),
      ),
      secondaryActionLabel: 'Cancel removal request',
      onSecondaryAction: _cancelRemovalRequest,
      primaryActionLabel: 'Waiting…',
      primaryActionEnabled: false,
      onPrimaryAction: () {},
    );
  }

  // ==========================================
  // PAGE U05: WAITING PERIOD COMPLETE
  // ==========================================
  Widget _buildFrameU05WaitingPeriodComplete() {
    return _buildStandardLayout(
      title: 'Waiting period complete',
      subtitle:
          'Your configured waiting period has ended. You can continue with removal.',
      content: Center(
        child: Container(
          width: 520,
          padding: const EdgeInsets.all(32),
          decoration: BoxDecoration(
            color: _surface1,
            borderRadius: BorderRadius.circular(20),
            border: Border.all(color: _subtleBorder),
          ),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              Container(
                width: 48,
                height: 48,
                decoration: BoxDecoration(
                  color: _successContainer,
                  shape: BoxShape.circle,
                  border: Border.all(
                    color: _successColor.withValues(alpha: 0.3),
                  ),
                ),
                child: Icon(Icons.check, size: 24, color: _successColor),
              ),
              const SizedBox(height: 16),
              Text(
                'Reflection Requirement Satisfied',
                style: TextStyle(
                  fontFamily: 'Inter',
                  fontSize: 16,
                  fontWeight: FontWeight.w700,
                  color: _primaryText,
                ),
              ),
              const SizedBox(height: 6),
              Text(
                'Your configured waiting period has elapsed. You are now authorized to proceed to the Final Removal Review.',
                textAlign: TextAlign.center,
                style: TextStyle(
                  fontFamily: 'Inter',
                  fontSize: 13,
                  height: 1.45,
                  color: _secondaryText,
                ),
              ),
            ],
          ),
        ),
      ),
      secondaryActionLabel: 'Cancel and close',
      onSecondaryAction: () => windowManager.destroy(),
      primaryActionLabel: 'Continue removal',
      onPrimaryAction: () =>
          _navigateTo(UninstallerFrameId.u10FinalRemovalReview),
    );
  }

  // ==========================================
  // PAGE U06: PARTNER-AUTHORIZATION OVERVIEW
  // ==========================================
  Widget _buildFrameU06PartnerOverview() {
    return _buildStandardLayout(
      title: 'Partner authorization',
      subtitle:
          'This installation uses partner-assisted commitment. Approval is required for the protected removal action.',
      content: Container(
        padding: const EdgeInsets.all(24),
        decoration: BoxDecoration(
          color: _surface1,
          borderRadius: BorderRadius.circular(16),
          border: Border.all(color: _subtleBorder),
        ),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              children: [
                Container(
                  width: 36,
                  height: 36,
                  decoration: BoxDecoration(
                    color: _surface2,
                    borderRadius: BorderRadius.circular(8),
                  ),
                  child: Icon(
                    Icons.group_outlined,
                    size: 20,
                    color: _primaryText,
                  ),
                ),
                const SizedBox(width: 12),
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(
                        'Configured Partner Authorization',
                        style: TextStyle(
                          fontFamily: 'Inter',
                          fontSize: 14,
                          fontWeight: FontWeight.w600,
                          color: _primaryText,
                        ),
                      ),
                      Text(
                        'Your partner holds the passphrase',
                        style: TextStyle(
                          fontFamily: 'Inter',
                          fontSize: 12.5,
                          color: _secondaryText,
                        ),
                      ),
                    ],
                  ),
                ),
              ],
            ),
            const Divider(height: 28, thickness: 1),
            Text(
              'Use the authorization passcode created during partner-assisted setup. The passcode will be validated locally against the stored cryptographic hash.',
              style: TextStyle(
                fontFamily: 'Inter',
                fontSize: 13,
                height: 1.5,
                color: _secondaryText,
              ),
            ),
            const SizedBox(height: 20),
            _buildDisclosure(
              title: 'If your trusted person is unavailable',
              content:
                  'There is no delayed or automatic alternative. Removal through AEGIS needs your partner\'s passphrase.',
            ),
          ],
        ),
      ),
      secondaryActionLabel: 'Back',
      onSecondaryAction: () => _navigateTo(UninstallerFrameId.u01RemoveAegis),
      primaryActionLabel: 'Enter Passcode',
      onPrimaryAction: () => _navigateTo(UninstallerFrameId.u07PartnerPasscode),
    );
  }

  // ==========================================
  // PAGE U07: PARTNER PASSCODE ENTRY
  // ==========================================
  Widget _buildFrameU07PartnerPasscode() {
    return _buildStandardLayout(
      title: 'Enter partner authorization',
      subtitle:
          'Enter the authorization passcode configured during partner-assisted setup.',
      content: Center(
        child: Container(
          width: 520,
          padding: const EdgeInsets.all(32),
          decoration: BoxDecoration(
            color: _surface1,
            borderRadius: BorderRadius.circular(20),
            border: Border.all(color: _subtleBorder),
          ),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text(
                'AUTHORIZATION PASSCODE',
                style: TextStyle(
                  fontFamily: 'Inter',
                  fontSize: 11,
                  fontWeight: FontWeight.w700,
                  color: _tertiaryText,
                  letterSpacing: 0.5,
                ),
              ),
              const SizedBox(height: 8),
              TextField(
                controller: _pinController,
                obscureText: _obscurePin,
                style: TextStyle(
                  fontFamily: 'Inter',
                  fontSize: 14,
                  letterSpacing: 2,
                  color: _primaryText,
                ),
                decoration: InputDecoration(
                  filled: true,
                  fillColor: _surface2,
                  hintText: 'Enter passcode',
                  hintStyle: TextStyle(
                    fontFamily: 'Inter',
                    fontSize: 13,
                    letterSpacing: 0,
                    color: _tertiaryText,
                  ),
                  contentPadding: const EdgeInsets.symmetric(
                    horizontal: 14,
                    vertical: 12,
                  ),
                  suffixIcon: IconButton(
                    icon: Icon(
                      _obscurePin
                          ? Icons.visibility_outlined
                          : Icons.visibility_off_outlined,
                      size: 18,
                      color: _secondaryText,
                    ),
                    onPressed: () => setState(() => _obscurePin = !_obscurePin),
                  ),
                  border: OutlineInputBorder(
                    borderRadius: BorderRadius.circular(10),
                    borderSide: BorderSide(color: _subtleBorder),
                  ),
                  enabledBorder: OutlineInputBorder(
                    borderRadius: BorderRadius.circular(10),
                    borderSide: BorderSide(color: _subtleBorder),
                  ),
                  focusedBorder: OutlineInputBorder(
                    borderRadius: BorderRadius.circular(10),
                    borderSide: BorderSide(color: _strongBorder),
                  ),
                ),
              ),
              if (_pinError != null) ...[
                const SizedBox(height: 8),
                Text(
                  _pinError!,
                  style: TextStyle(
                    fontFamily: 'Inter',
                    fontSize: 12,
                    color: _errorColor,
                  ),
                ),
              ],
              const SizedBox(height: 12),
              Text(
                'The passcode is verified locally against the configured authorization policy.',
                style: TextStyle(
                  fontFamily: 'Inter',
                  fontSize: 11.5,
                  color: _tertiaryText,
                ),
              ),
              const Divider(height: 28, thickness: 1),
              InkWell(
                onTap: () => _navigateTo(UninstallerFrameId.u08PartnerRecovery),
                child: Text(
                  'Partner unavailable? View recovery options',
                  style: TextStyle(
                    fontFamily: 'Inter',
                    fontSize: 12,
                    fontWeight: FontWeight.w500,
                    color: _secondaryText,
                    decoration: TextDecoration.underline,
                  ),
                ),
              ),
            ],
          ),
        ),
      ),
      secondaryActionLabel: 'Back',
      onSecondaryAction: () =>
          _navigateTo(UninstallerFrameId.u06PartnerOverview),
      primaryActionLabel: 'Verify and continue',
      onPrimaryAction: _verifyPartnerPin,
    );
  }

  // ==========================================
  // PAGE U08: PARTNER UNAVAILABLE (RECOVERY)
  // ==========================================
  Widget _buildFrameU08PartnerRecovery() {
    return _buildStandardLayout(
      title: 'Can\'t complete partner authorization?',
      subtitle: 'The lock stays on until one of these happens.',
      content: Container(
        padding: const EdgeInsets.all(24),
        decoration: BoxDecoration(
          color: _surface1,
          borderRadius: BorderRadius.circular(16),
          border: Border.all(color: _subtleBorder),
        ),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              children: [
                Container(
                  width: 36,
                  height: 36,
                  decoration: BoxDecoration(
                    color: _surface2,
                    borderRadius: BorderRadius.circular(8),
                  ),
                  child: Icon(
                    Icons.hourglass_empty_rounded,
                    size: 20,
                    color: _primaryText,
                  ),
                ),
                const SizedBox(width: 12),
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(
                        'Partner approval required',
                        style: TextStyle(
                          fontFamily: 'Inter',
                          fontSize: 14,
                          fontWeight: FontWeight.w600,
                          color: _primaryText,
                        ),
                      ),
                      Text(
                        'Removal authorization',
                        style: TextStyle(
                          fontFamily: 'Inter',
                          fontSize: 12,
                          color: _secondaryText,
                        ),
                      ),
                    ],
                  ),
                ),
              ],
            ),
            const Divider(height: 24, thickness: 1),
            Text(
              _recoveryText,
              style: TextStyle(
                fontFamily: 'Inter',
                fontSize: 13,
                height: 1.5,
                color: _secondaryText,
              ),
            ),
            const SizedBox(height: 16),
            Container(
              padding: const EdgeInsets.all(12),
              decoration: BoxDecoration(
                color: _surface2,
                borderRadius: BorderRadius.circular(8),
              ),
              child: Row(
                children: [
                  Icon(
                    Icons.wb_twilight_rounded,
                    size: 16,
                    color: _tertiaryText,
                  ),
                  const SizedBox(width: 8),
                  Expanded(
                    child: Text(
                      'Network recovery restores settings AEGIS changed and does not approve application removal.',
                      style: TextStyle(
                        fontFamily: 'Inter',
                        fontSize: 12,
                        color: _secondaryText,
                      ),
                    ),
                  ),
                ],
              ),
            ),
          ],
        ),
      ),
      secondaryActionLabel: 'Back to passcode',
      onSecondaryAction: () =>
          _navigateTo(UninstallerFrameId.u07PartnerPasscode),
      primaryActionLabel: switch (_lock?.recoveryState) {
        'READY' => 'End the lock',
        'WAITING' => 'Waiting',
        _ => 'Start 7-day wait',
      },
      primaryActionEnabled: _isAdmin && _lock?.recoveryState != 'WAITING',
      onPrimaryAction: _isAdmin && _lock?.recoveryState != 'WAITING'
          ? _partnerRecovery
          : null,
    );
  }

  // ==========================================
  // PAGE U10: FINAL REMOVAL REVIEW
  // ==========================================
  Widget _buildFrameU10FinalRemovalReview() {
    return _buildStandardLayout(
      title: 'Ready to remove AEGIS',
      subtitle:
          'Review the changes before AEGIS begins removing its components.',
      content: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              if (_lock?.armed == true)
                Container(
                  padding: const EdgeInsets.symmetric(
                    horizontal: 8,
                    vertical: 3,
                  ),
                  decoration: BoxDecoration(
                    color: _successContainer,
                    borderRadius: BorderRadius.circular(6),
                  ),
                  child: Row(
                    mainAxisSize: MainAxisSize.min,
                    children: [
                      Icon(Icons.check, size: 12, color: _successColor),
                      const SizedBox(width: 4),
                      Text(
                        'AUTHORIZATION CONFIRMED',
                        style: TextStyle(
                          fontFamily: 'Inter',
                          fontSize: 10,
                          fontWeight: FontWeight.w700,
                          color: _successColor,
                          letterSpacing: 0.5,
                        ),
                      ),
                    ],
                  ),
                ),
            ],
          ),
          const SizedBox(height: 12),
          Container(
            padding: const EdgeInsets.all(16),
            decoration: BoxDecoration(
              color: _surface1,
              borderRadius: BorderRadius.circular(14),
              border: Border.all(color: _subtleBorder),
            ),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  'A. Components being removed',
                  style: TextStyle(
                    fontFamily: 'Inter',
                    fontSize: 13,
                    fontWeight: FontWeight.w600,
                    color: _primaryText,
                  ),
                ),
                const SizedBox(height: 8),
                Text(
                  '• AEGIS Desktop Application components\n• AEGIS Windows Service (aegisd.exe)\n• Local DNS loopback binding and rules',
                  style: TextStyle(
                    fontFamily: 'Inter',
                    fontSize: 12.5,
                    height: 1.45,
                    color: _secondaryText,
                  ),
                ),
                const Divider(height: 24, thickness: 1),
                Text(
                  'B. Network restoration',
                  style: TextStyle(
                    fontFamily: 'Inter',
                    fontSize: 13,
                    fontWeight: FontWeight.w600,
                    color: _primaryText,
                  ),
                ),
                const SizedBox(height: 6),
                Text(
                  'AEGIS will attempt to restore the network settings it changed during installation, reverting adapter DNS to automatic DHCP or previous resolvers.',
                  style: TextStyle(
                    fontFamily: 'Inter',
                    fontSize: 12.5,
                    height: 1.45,
                    color: _secondaryText,
                  ),
                ),
                const Divider(height: 24, thickness: 1),
                Text(
                  'C. Local data handling',
                  style: TextStyle(
                    fontFamily: 'Inter',
                    fontSize: 13,
                    fontWeight: FontWeight.w600,
                    color: _primaryText,
                  ),
                ),
                const SizedBox(height: 6),
                Row(
                  children: [
                    Checkbox(
                      value: _keepSettings,
                      onChanged: (val) =>
                          setState(() => _keepSettings = val ?? false),
                      activeColor: _primaryText,
                      checkColor: _surface1,
                    ),
                    const SizedBox(width: 4),
                    Expanded(
                      child: Text(
                        'Keep configuration backup in %ProgramData%\\AEGIS for future reinstallation',
                        style: TextStyle(
                          fontFamily: 'Inter',
                          fontSize: 12,
                          color: _primaryText,
                        ),
                      ),
                    ),
                  ],
                ),
              ],
            ),
          ),
        ],
      ),
      secondaryActionLabel: 'Cancel and close',
      onSecondaryAction: () => windowManager.destroy(),
      primaryActionLabel: 'Remove AEGIS',
      onPrimaryAction: () {
        if (_isAdmin) {
          _startLiveUninstallation();
        } else {
          _navigateTo(UninstallerFrameId.u11WindowsAuthorization);
        }
      },
    );
  }

  // ==========================================
  // PAGE U11: WINDOWS ADMINISTRATOR AUTHORIZATION
  // ==========================================
  Widget _buildFrameU11WindowsAuthorization() {
    return _buildStandardLayout(
      title: 'Windows permission required',
      subtitle:
          'Administrator approval is needed to remove the background service and restore supported system settings.',
      content: Container(
        padding: const EdgeInsets.all(24),
        decoration: BoxDecoration(
          color: _surface1,
          borderRadius: BorderRadius.circular(16),
          border: Border.all(color: _subtleBorder),
        ),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            _buildTimelineItem(
              stepNumber: 1,
              title: 'Windows requests approval',
              subtitle:
                  'The operating system prompts for elevated privileges via User Account Control (UAC).',
              statusText: 'Pending',
              isCompleted: false,
            ),
            const SizedBox(height: 16),
            _buildTimelineItem(
              stepNumber: 2,
              title: 'AEGIS performs authorized removal',
              subtitle:
                  'Stops and deletes the Windows service and resets network adapter DNS.',
              statusText: 'Pending',
              isCompleted: false,
            ),
            const SizedBox(height: 16),
            _buildTimelineItem(
              stepNumber: 3,
              title: 'AEGIS reports the results',
              subtitle:
                  'Shows whether removal finished or what still needs attention.',
              statusText: 'Final',
              isCompleted: false,
            ),
          ],
        ),
      ),
      secondaryActionLabel: 'Back',
      onSecondaryAction: () => _navigateTo(UninstallerFrameId.u01RemoveAegis),
      primaryActionLabel: 'Authorize with UAC',
      onPrimaryAction: _requestAdminElevation,
    );
  }

  // ==========================================
  // PAGE U12: REMOVING AEGIS (PROGRESS)
  // ==========================================
  Widget _buildFrameU12Removing() {
    final tasks = [
      'Stopping background service (aegisd)',
      'Removing service components and registry entries',
      'Restoring network adapter DNS configuration',
      'Cleaning up application files & binaries',
    ];

    return _buildStandardLayout(
      title: 'Removing AEGIS',
      subtitle: _statusMessage,
      content: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          ClipRRect(
            borderRadius: BorderRadius.circular(4),
            child: LinearProgressIndicator(
              value: _uninstallProgress <= 0 ? null : _uninstallProgress,
              backgroundColor: _surface3,
              valueColor: AlwaysStoppedAnimation<Color>(_primaryText),
              minHeight: 6,
            ),
          ),
          const SizedBox(height: 20),
          Container(
            padding: const EdgeInsets.all(16),
            decoration: BoxDecoration(
              color: _surface1,
              borderRadius: BorderRadius.circular(14),
              border: Border.all(color: _subtleBorder),
            ),
            child: Column(
              children: List.generate(tasks.length, (idx) {
                final isDone = idx < _completedTaskIndex;
                final isCurrent =
                    idx == _completedTaskIndex && _uninstallProgress < 1.0;

                return Padding(
                  padding: const EdgeInsets.symmetric(vertical: 6),
                  child: Row(
                    children: [
                      if (isDone)
                        Icon(
                          Icons.check_circle_rounded,
                          size: 16,
                          color: _successColor,
                        )
                      else if (isCurrent)
                        SizedBox(
                          width: 16,
                          height: 16,
                          child: CircularProgressIndicator(
                            strokeWidth: 2,
                            color: _primaryText,
                          ),
                        )
                      else
                        Icon(
                          Icons.radio_button_unchecked,
                          size: 16,
                          color: _tertiaryText,
                        ),
                      const SizedBox(width: 12),
                      Expanded(
                        child: Text(
                          tasks[idx],
                          style: TextStyle(
                            fontFamily: 'Inter',
                            fontSize: 13,
                            color: isDone
                                ? _primaryText
                                : isCurrent
                                ? _primaryText
                                : _tertiaryText,
                            fontWeight: isCurrent
                                ? FontWeight.w600
                                : FontWeight.w400,
                          ),
                        ),
                      ),
                    ],
                  ),
                );
              }),
            ),
          ),
          const SizedBox(height: 14),
          InkWell(
            onTap: () => _navigateTo(UninstallerFrameId.u13NetworkRestoration),
            child: Row(
              children: [
                Icon(Icons.info_outline, size: 14, color: _tertiaryText),
                const SizedBox(width: 6),
                Text(
                  'View network restoration details',
                  style: TextStyle(
                    fontFamily: 'Inter',
                    fontSize: 12,
                    color: _secondaryText,
                    decoration: TextDecoration.underline,
                  ),
                ),
              ],
            ),
          ),
        ],
      ),
      primaryActionLabel: 'Removing…',
      primaryActionEnabled: false,
      onPrimaryAction: () {},
    );
  }

  // ==========================================
  // PAGE U13: NETWORK RESTORATION DETAIL
  // ==========================================
  Widget _buildFrameU13NetworkRestoration() {
    return _buildStandardLayout(
      title: 'Restoring network settings',
      subtitle:
          'AEGIS is restoring the network configuration it previously changed.',
      content: Container(
        padding: const EdgeInsets.all(20),
        decoration: BoxDecoration(
          color: _surface1,
          borderRadius: BorderRadius.circular(14),
          border: Border.all(color: _subtleBorder),
        ),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              children: [
                Icon(
                  Icons.settings_ethernet_rounded,
                  size: 20,
                  color: _primaryText,
                ),
                const SizedBox(width: 10),
                Text(
                  'Windows DNS restoration',
                  style: TextStyle(
                    fontFamily: 'Inter',
                    fontSize: 13.5,
                    fontWeight: FontWeight.w600,
                    color: _primaryText,
                  ),
                ),
              ],
            ),
            const Divider(height: 24, thickness: 1),
            Text(
              'Current Operation:',
              style: TextStyle(
                fontFamily: 'Inter',
                fontSize: 12,
                color: _tertiaryText,
              ),
            ),
            const SizedBox(height: 4),
            Text(
              _statusMessage,
              style: TextStyle(
                fontFamily: 'Inter',
                fontSize: 13,
                fontWeight: FontWeight.w500,
                color: _primaryText,
              ),
            ),
            const SizedBox(height: 16),
            Text(
              'Restoration steps:',
              style: TextStyle(
                fontFamily: 'Inter',
                fontSize: 12,
                fontWeight: FontWeight.w600,
                color: _tertiaryText,
              ),
            ),
            const SizedBox(height: 6),
            Text(
              '1. Removing the 127.0.0.1 address AEGIS set on each adapter\n2. Restoring the DNS settings each adapter had before',
              style: TextStyle(
                fontFamily: 'Inter',
                fontSize: 12.5,
                height: 1.5,
                color: _secondaryText,
              ),
            ),
          ],
        ),
      ),
      secondaryActionLabel: 'Back to Progress',
      onSecondaryAction: () => _navigateTo(UninstallerFrameId.u12Removing),
      primaryActionLabel: 'Restoring…',
      primaryActionEnabled: false,
      onPrimaryAction: () {},
    );
  }

  // ==========================================
  // PAGE U14: UNINSTALL SUCCESSFUL
  // ==========================================
  Widget _buildFrameU14RemovalComplete() {
    return _buildStandardLayout(
      title: 'AEGIS has been removed',
      subtitle:
          'Removal is complete. Here\'s a summary of the confirmed changes.',
      content: Center(
        child: Container(
          width: 540,
          padding: const EdgeInsets.all(28),
          decoration: BoxDecoration(
            color: _surface1,
            borderRadius: BorderRadius.circular(20),
            border: Border.all(color: _subtleBorder),
          ),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              Container(
                width: 44,
                height: 44,
                decoration: BoxDecoration(
                  color: _successContainer,
                  shape: BoxShape.circle,
                  border: Border.all(
                    color: _successColor.withValues(alpha: 0.3),
                  ),
                ),
                child: Icon(Icons.check, size: 22, color: _successColor),
              ),
              const SizedBox(height: 16),
              Text(
                'System Restored Successfully',
                style: TextStyle(
                  fontFamily: 'Inter',
                  fontSize: 16,
                  fontWeight: FontWeight.w700,
                  color: _primaryText,
                ),
              ),
              const SizedBox(height: 16),
              _buildResultRow('Background service', 'Stopped and removed'),
              const Divider(height: 16, thickness: 1),
              _buildResultRow(
                'Network settings',
                'Previous configuration restored',
              ),
              const Divider(height: 16, thickness: 1),
              _buildResultRow(
                'Application files',
                'Removed from Program Files',
              ),
              const Divider(height: 16, thickness: 1),
              _buildResultRow(
                'Local data',
                _keepSettings ? 'Preserved in ProgramData' : 'Cleaned up',
              ),
            ],
          ),
        ),
      ),
      primaryActionLabel: 'Finish & Close',
      onPrimaryAction: () {
        if (!widget.disableWindowManager) {
          windowManager.destroy();
        }
      },
    );
  }

  Widget _buildResultRow(String label, String value) {
    return Row(
      mainAxisAlignment: MainAxisAlignment.spaceBetween,
      children: [
        Text(
          label,
          style: TextStyle(
            fontFamily: 'Inter',
            fontSize: 12.5,
            color: _tertiaryText,
          ),
        ),
        const SizedBox(width: 12),
        Flexible(
          child: Text(
            value,
            style: TextStyle(
              fontFamily: 'Inter',
              fontSize: 12.5,
              fontWeight: FontWeight.w600,
              color: _primaryText,
            ),
            textAlign: TextAlign.right,
          ),
        ),
      ],
    );
  }

  // ==========================================
  // GROUP D: ERRORS & RECOVERY STATES (U15 - U19)
  // ==========================================

  // U15: Partial Removal
  Widget _buildFrameU15PartialRemoval() {
    return _buildErrorLayout(
      code: 'U15',
      title: 'Removal completed with remaining items',
      description:
          'Some components were removed, but one or more cleanup operations still need attention.',
      recommendation:
          'The background service has been stopped, but certain file locks in C:\\Program Files\\AEGIS could not be deleted immediately.',
      primaryLabel: 'Retry Cleanup',
      onPrimary: _startLiveUninstallation,
      secondaryLabel: 'Close Uninstaller',
      onSecondary: () => windowManager.destroy(),
    );
  }

  // U16: Network Restoration Failure
  Widget _buildFrameU16NetworkRestorationFailure() {
    return _buildErrorLayout(
      code: 'U16',
      title: 'Removal didn\'t finish',
      description: _uninstallError ?? 'AEGIS couldn\'t complete the removal.',
      recommendation:
          'Fix the problem shown, then retry. If your internet stopped working, run "aegisctl --yes network recover" as administrator.',
      primaryLabel: 'Retry removal',
      onPrimary: _startLiveUninstallation,
      secondaryLabel: 'Close Uninstaller',
      onSecondary: () => windowManager.destroy(),
    );
  }

  // U17: Service Unavailable
  Widget _buildFrameU17ServiceUnavailable() {
    return _buildErrorLayout(
      code: 'U17',
      title: 'Unable to verify removal requirements',
      description:
          'AEGIS couldn\'t get the commitment status from its background service.',
      recommendation: 'Check that the AEGIS service is running, then retry.',
      primaryLabel: 'Retry Status Check',
      onPrimary: _initialize,
      secondaryLabel: 'Cancel',
      onSecondary: () => windowManager.destroy(),
    );
  }

  // U18: Authorization Failed or Expired
  Widget _buildFrameU18AuthorizationFailed() {
    return _buildErrorLayout(
      code: 'U18',
      title: 'Authorization wasn\'t completed',
      description: _requestError ?? 'AEGIS couldn\'t complete the request.',
      recommendation:
          'Check the current status and try again. Closing this window changes nothing.',
      primaryLabel: 'Start over',
      onPrimary: _initialize,
      secondaryLabel: 'Close Uninstaller',
      onSecondary: () => windowManager.destroy(),
    );
  }

  // U19: Restart Required
  Widget _buildFrameU19RestartRequired() {
    return _buildErrorLayout(
      code: 'U19',
      title: 'A restart is needed',
      description:
          'The service has been removed and its DNS changes restored. Windows is holding some application files open.',
      recommendation:
          'Save your work and restart Windows to finish removing those files.',
      primaryLabel: 'Finish & Restart Later',
      onPrimary: () => windowManager.destroy(),
      secondaryLabel: 'Close',
      onSecondary: () => windowManager.destroy(),
    );
  }

  // --- Common Layout Template for Standard Frames ---
  Widget _buildStandardLayout({
    required String title,
    required String subtitle,
    required Widget content,
    String? secondaryActionLabel,
    VoidCallback? onSecondaryAction,
    required String primaryActionLabel,
    VoidCallback? onPrimaryAction,
    bool primaryActionEnabled = true,
  }) {
    return Padding(
      padding: const EdgeInsets.symmetric(horizontal: 40, vertical: 24),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(
            title,
            style: TextStyle(
              fontFamily: 'Inter',
              fontSize: 24,
              fontWeight: FontWeight.w700,
              color: _primaryText,
            ),
          ),
          const SizedBox(height: 4),
          Text(
            subtitle,
            style: TextStyle(
              fontFamily: 'Inter',
              fontSize: 13,
              color: _secondaryText,
            ),
          ),
          const SizedBox(height: 20),

          // Main Body
          Expanded(child: SingleChildScrollView(child: content)),

          // Bottom Action Bar (76px high)
          const SizedBox(height: 16),
          Row(
            children: [
              if (secondaryActionLabel != null) ...[
                OutlinedButton(
                  style: OutlinedButton.styleFrom(
                    foregroundColor: _primaryText,
                    side: BorderSide(color: _subtleBorder),
                    shape: RoundedRectangleBorder(
                      borderRadius: BorderRadius.circular(24),
                    ),
                    padding: const EdgeInsets.symmetric(
                      horizontal: 20,
                      vertical: 14,
                    ),
                  ),
                  onPressed: onSecondaryAction,
                  child: Text(
                    secondaryActionLabel,
                    style: const TextStyle(
                      fontFamily: 'Inter',
                      fontSize: 13,
                      fontWeight: FontWeight.w500,
                    ),
                  ),
                ),
                const SizedBox(width: 12),
              ],
              const Spacer(),
              ElevatedButton(
                style: ElevatedButton.styleFrom(
                  backgroundColor: _primaryCtaBg,
                  foregroundColor: _primaryCtaText,
                  disabledBackgroundColor: _surface3,
                  disabledForegroundColor: _tertiaryText,
                  shape: RoundedRectangleBorder(
                    borderRadius: BorderRadius.circular(24),
                  ),
                  padding: const EdgeInsets.symmetric(
                    horizontal: 28,
                    vertical: 14,
                  ),
                  elevation: 0,
                ),
                onPressed: primaryActionEnabled ? onPrimaryAction : null,
                child: Text(
                  primaryActionLabel,
                  style: const TextStyle(
                    fontFamily: 'Inter',
                    fontSize: 13,
                    fontWeight: FontWeight.w600,
                  ),
                ),
              ),
            ],
          ),
        ],
      ),
    );
  }

  // --- Common Error / Recovery Layout Template (Strictly Monochrome + Semantic Failure) ---
  Widget _buildErrorLayout({
    required String code,
    required String title,
    required String description,
    required String recommendation,
    required String primaryLabel,
    required VoidCallback onPrimary,
    required String secondaryLabel,
    required VoidCallback onSecondary,
  }) {
    return Padding(
      padding: const EdgeInsets.symmetric(horizontal: 48, vertical: 32),
      child: Center(
        child: Container(
          width: 580,
          padding: const EdgeInsets.all(28),
          decoration: BoxDecoration(
            color: _surface1,
            borderRadius: BorderRadius.circular(16),
            border: Border.all(color: _subtleBorder),
          ),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Row(
                children: [
                  Container(
                    width: 40,
                    height: 40,
                    decoration: BoxDecoration(
                      color: _surface2,
                      shape: BoxShape.circle,
                      border: Border.all(color: _strongBorder),
                    ),
                    child: Icon(
                      Icons.info_outline_rounded,
                      size: 22,
                      color: _primaryText,
                    ),
                  ),
                  const SizedBox(width: 12),
                  Expanded(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Container(
                          padding: const EdgeInsets.symmetric(
                            horizontal: 6,
                            vertical: 2,
                          ),
                          decoration: BoxDecoration(
                            color: _surface3,
                            borderRadius: BorderRadius.circular(4),
                          ),
                          child: Text(
                            code,
                            style: TextStyle(
                              fontFamily: 'Inter',
                              fontSize: 10,
                              fontWeight: FontWeight.w700,
                              color: _tertiaryText,
                            ),
                          ),
                        ),
                        const SizedBox(height: 4),
                        Text(
                          title,
                          style: TextStyle(
                            fontFamily: 'Inter',
                            fontSize: 16,
                            fontWeight: FontWeight.w700,
                            color: _primaryText,
                          ),
                        ),
                      ],
                    ),
                  ),
                ],
              ),
              const Divider(height: 28, thickness: 1),
              Text(
                description,
                style: TextStyle(
                  fontFamily: 'Inter',
                  fontSize: 13,
                  height: 1.5,
                  color: _secondaryText,
                ),
              ),
              const SizedBox(height: 12),
              Container(
                padding: const EdgeInsets.all(12),
                decoration: BoxDecoration(
                  color: _surface2,
                  borderRadius: BorderRadius.circular(8),
                  border: Border.all(color: _subtleBorder),
                ),
                child: Row(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Icon(
                      Icons.lightbulb_outline_rounded,
                      size: 16,
                      color: _primaryText,
                    ),
                    const SizedBox(width: 8),
                    Expanded(
                      child: Text(
                        recommendation,
                        style: TextStyle(
                          fontFamily: 'Inter',
                          fontSize: 12,
                          height: 1.4,
                          color: _primaryText,
                        ),
                      ),
                    ),
                  ],
                ),
              ),
              const SizedBox(height: 24),
              Wrap(
                alignment: WrapAlignment.end,
                crossAxisAlignment: WrapCrossAlignment.center,
                spacing: 10,
                runSpacing: 8,
                children: [
                  OutlinedButton(
                    style: OutlinedButton.styleFrom(
                      foregroundColor: _primaryText,
                      side: BorderSide(color: _subtleBorder),
                      shape: RoundedRectangleBorder(
                        borderRadius: BorderRadius.circular(20),
                      ),
                      padding: const EdgeInsets.symmetric(
                        horizontal: 18,
                        vertical: 12,
                      ),
                    ),
                    onPressed: onSecondary,
                    child: Text(
                      secondaryLabel,
                      style: const TextStyle(
                        fontFamily: 'Inter',
                        fontSize: 12.5,
                      ),
                    ),
                  ),
                  ElevatedButton(
                    style: ElevatedButton.styleFrom(
                      backgroundColor: _primaryCtaBg,
                      foregroundColor: _primaryCtaText,
                      shape: RoundedRectangleBorder(
                        borderRadius: BorderRadius.circular(20),
                      ),
                      padding: const EdgeInsets.symmetric(
                        horizontal: 22,
                        vertical: 12,
                      ),
                      elevation: 0,
                    ),
                    onPressed: onPrimary,
                    child: Text(
                      primaryLabel,
                      style: const TextStyle(
                        fontFamily: 'Inter',
                        fontSize: 12.5,
                        fontWeight: FontWeight.w600,
                      ),
                    ),
                  ),
                ],
              ),
            ],
          ),
        ),
      ),
    );
  }

  Widget _buildDisclosure({required String title, required String content}) {
    return Material(
      color: _surface1,
      shape: RoundedRectangleBorder(
        borderRadius: BorderRadius.circular(10),
        side: BorderSide(color: _subtleBorder),
      ),
      child: Theme(
        data: Theme.of(context).copyWith(dividerColor: Colors.transparent),
        child: ExpansionTile(
          tilePadding: const EdgeInsets.symmetric(horizontal: 14, vertical: 0),
          childrenPadding: const EdgeInsets.fromLTRB(14, 0, 14, 12),
          title: Text(
            title,
            style: TextStyle(
              fontFamily: 'Inter',
              fontSize: 12,
              fontWeight: FontWeight.w500,
              color: _secondaryText,
            ),
          ),
          iconColor: _secondaryText,
          collapsedIconColor: _tertiaryText,
          children: [
            Text(
              content,
              style: TextStyle(
                fontFamily: 'Inter',
                fontSize: 12,
                height: 1.45,
                color: _tertiaryText,
              ),
            ),
          ],
        ),
      ),
    );
  }
}
