import 'dart:convert';

import 'package:flutter/foundation.dart';
import 'package:flutter/material.dart';
import 'package:window_manager/window_manager.dart';

import 'installer_service.dart';

/// All 23 frames defined in the AEGIS Desktop First Light & Neo-Minimalism Specification.
enum InstallerFrameId {
  // Core sequence
  i01Welcome,
  i02ProtectionSetup,
  i03ChooseCommitmentStyle,
  // Self-commitment branch
  i04sSelfCommitmentIntro,
  i05sSelfCommitmentSetup,
  i06sSelfCommitmentReview,
  // Partner-assisted branch
  i04pPartnerCommitmentIntro,
  i05pPartnerPasscodeSetup,
  i06pPartnerCommitmentReview,
  // Installation & verification
  i07ReviewInstall,
  i08WindowsAuthorization,
  i09Installing,
  i10FinalChecks,
  i11Ready,
  // Alternative & Failure frames
  f01CompatibilityIssue,
  f02PermissionDenied,
  f03DnsConfigFailure,
  f04ServiceInstallFailure,
  f05CommitmentActivationFailure,
  f06PartialInstallation,
  f07RestartRequired,
  f08CoverageUnverified,
  f09ResumeInterruptedSetup,
  f10AlreadyRunning,
}

class InstallerApp extends StatefulWidget {
  const InstallerApp({
    super.key,
    this.initialFrame,
    this.initialStep,
    this.initialAdmin,
    this.initialCommitmentType,
    this.initialCooldownHours,
    this.initialProgress,
    this.initialStatusMessage,
    this.initialDarkTheme = true,
    this.disableWindowManager = false,
  });

  final InstallerFrameId? initialFrame;
  final int? initialStep;
  final bool? initialAdmin;
  final String? initialCommitmentType;
  final int? initialCooldownHours;
  final double? initialProgress;
  final String? initialStatusMessage;
  final bool initialDarkTheme;
  final bool disableWindowManager;

  @override
  State<InstallerApp> createState() => _InstallerAppState();
}

class _InstallerAppState extends State<InstallerApp> {
  late InstallerFrameId _currentFrame;
  late bool _isDarkTheme;
  late bool _isAdmin;
  late bool _checkingAdmin;

  // Protection Categories
  bool _filterAdult = true;
  bool _filterMalware = true;
  bool _filterPhishing = true;
  bool _filterGambling = true;

  // Commitment Choice: null = none chosen yet, 'SELF', 'PARTNER', 'NONE'
  String? _selectedCommitmentType;

  // Self-Commitment State
  int _reflectionCooldownHours = 2;
  bool _selfConsentChecked = false;

  // Partner-Assisted State
  late TextEditingController _partnerPinController;
  late TextEditingController _partnerPinConfirmController;
  bool _partnerConsentChecked = false;
  String? _pinValidationError;

  // Installation Progress State
  double _installProgress = 0.0;
  String _installStatusMessage = 'Initializing setup environment...';
  String? _installError;
  int _completedTaskIndex = 0;

  // Verification State
  bool _dnsVerified = false;
  bool _serviceVerified = false;
  bool _databaseVerified = false;
  bool _lockVerified = false;

  @override
  void initState() {
    super.initState();
    _partnerPinController = TextEditingController();
    _partnerPinConfirmController = TextEditingController();

    if (widget.initialCommitmentType != null) {
      if (widget.initialCommitmentType == 'PARTNER_PIN') {
        _selectedCommitmentType = 'PARTNER';
      } else if (widget.initialCommitmentType == 'COOLDOWN' ||
          widget.initialCommitmentType == 'SELF_COMMITMENT') {
        _selectedCommitmentType = 'SELF';
      } else {
        _selectedCommitmentType = 'NONE';
      }
    }

    if (widget.initialCooldownHours != null) {
      _reflectionCooldownHours = widget.initialCooldownHours!;
    }
    if (widget.initialProgress != null) {
      _installProgress = widget.initialProgress!;
    }
    if (widget.initialStatusMessage != null) {
      _installStatusMessage = widget.initialStatusMessage!;
    }

    if (widget.initialFrame != null) {
      _currentFrame = widget.initialFrame!;
    } else if (widget.initialStep != null) {
      switch (widget.initialStep!) {
        case 0:
          _currentFrame = InstallerFrameId.i01Welcome;
          break;
        case 1:
          _currentFrame = InstallerFrameId.i02ProtectionSetup;
          break;
        case 2:
          _currentFrame = _selectedCommitmentType == 'PARTNER'
              ? InstallerFrameId.i05pPartnerPasscodeSetup
              : InstallerFrameId.i05sSelfCommitmentSetup;
          break;
        case 3:
          _currentFrame = InstallerFrameId.i09Installing;
          break;
        case 4:
          _currentFrame = InstallerFrameId.i11Ready;
          break;
        default:
          _currentFrame = InstallerFrameId.i01Welcome;
      }
    } else {
      _currentFrame = InstallerFrameId.i01Welcome;
      final existing = widget.disableWindowManager
          ? null
          : InstallerService.existingInstallationMessage();
      if (existing != null) {
        _currentFrame = InstallerFrameId.f09ResumeInterruptedSetup;
        _installError = existing;
      }
    }

    _isDarkTheme = widget.initialDarkTheme;
    if (widget.initialAdmin != null) {
      _isAdmin = widget.initialAdmin!;
      _checkingAdmin = false;
    } else {
      _isAdmin = false;
      _checkingAdmin = true;
      _checkElevation();
    }
  }

  @override
  void dispose() {
    _partnerPinController.dispose();
    _partnerPinConfirmController.dispose();
    super.dispose();
  }

  Future<void> _checkElevation() async {
    final admin = await InstallerService.isAdministrator();
    if (mounted) {
      setState(() {
        _isAdmin = admin;
        _checkingAdmin = false;
      });
    }
  }

  Future<void> _requestAdminElevation() async {
    try {
      await InstallerService.relaunchAsAdmin([
        '--installer',
        '--wait-for-setup-handoff',
      ]);
    } catch (_) {
      if (mounted) _navigateTo(InstallerFrameId.f02PermissionDenied);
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
      _isDarkTheme ? const Color(0xFF34D399) : const Color(0xFF059669);
  Color get _successContainer =>
      _isDarkTheme ? const Color(0xFF0F2A22) : const Color(0xFFECFDF5);
  Color get _errorColor =>
      _isDarkTheme ? const Color(0xFFF87171) : const Color(0xFFDC2626);

  // --- Navigation & Workflow Actions ---
  void _navigateTo(InstallerFrameId frame) {
    setState(() {
      _currentFrame = frame;
    });
  }

  void _onContinueFromCommitmentChoice() {
    if (_selectedCommitmentType == 'SELF') {
      _navigateTo(InstallerFrameId.i04sSelfCommitmentIntro);
    } else if (_selectedCommitmentType == 'PARTNER') {
      _navigateTo(InstallerFrameId.i04pPartnerCommitmentIntro);
    } else {
      _navigateTo(InstallerFrameId.i07ReviewInstall);
    }
  }

  void _validatePartnerPinAndProceed() {
    final pin = _partnerPinController.text.trim();
    final confirm = _partnerPinConfirmController.text.trim();
    final byteCount = utf8.encode(pin).length;
    if (byteCount < 12 || byteCount > 128) {
      setState(
        () => _pinValidationError = 'Use a passphrase of 12 to 128 bytes.',
      );
      return;
    }
    if (pin != confirm) {
      setState(
        () => _pinValidationError = 'Passcodes do not match. Please verify.',
      );
      return;
    }
    setState(() => _pinValidationError = null);
    _navigateTo(InstallerFrameId.i06pPartnerCommitmentReview);
  }

  void _startLiveInstallation() {
    _navigateTo(InstallerFrameId.i09Installing);
    setState(() {
      _installProgress = 0.05;
      _completedTaskIndex = 0;
      _installStatusMessage = 'Initializing elevated setup environment...';
      _installError = null;
    });

    final categories = <String>[];
    if (_filterAdult) categories.add('adult');
    if (_filterMalware) categories.add('malware');
    if (_filterPhishing) categories.add('phishing');
    if (_filterGambling) categories.add('gambling');

    final commitmentMode = _selectedCommitmentType == 'SELF'
        ? 'SELF_COMMITMENT'
        : _selectedCommitmentType == 'PARTNER'
        ? 'PARTNER_PIN'
        : 'NONE';

    InstallerService.runInstall(
      commitmentType: commitmentMode,
      cooldownHours: _reflectionCooldownHours,
      partnerPin: _partnerPinController.text.trim(),
      categories: categories,
    ).listen((event) {
      if (!mounted) return;
      if (event.containsKey('error')) {
        setState(() {
          _installError = event['error'] as String;
          _currentFrame = event['code'] == 'EXISTING_INSTALLATION'
              ? InstallerFrameId.f09ResumeInterruptedSetup
              : event['code'] == 'NETWORK'
              ? InstallerFrameId.f03DnsConfigFailure
              : InstallerFrameId.f04ServiceInstallFailure;
        });
      } else {
        final pct = (event['percent'] as int? ?? 50) / 100.0;
        final msg = event['message'] as String? ?? 'Installing...';
        setState(() {
          _installProgress = pct;
          _installStatusMessage = msg;
          if (pct >= 0.15) _completedTaskIndex = 1;
          if (pct >= 0.30) _completedTaskIndex = 2;
          if (pct >= 0.45) _completedTaskIndex = 3;
          if (pct >= 0.60) _completedTaskIndex = 4;
          if (pct >= 0.75) _completedTaskIndex = 5;
          if (pct >= 0.90) _completedTaskIndex = 6;
          if (event['verified'] == true) {
            _completedTaskIndex = 7;
            _dnsVerified = true;
            _serviceVerified = true;
            _databaseVerified = true;
            _lockVerified = true;
            _currentFrame = InstallerFrameId.i10FinalChecks;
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
            _buildCustomTitleBar(),
            Expanded(
              child: _checkingAdmin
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

  // --- Title Bar with Dragging, Theme Toggle, Frame Selector, Minimize & Close ---
  Widget _buildCustomTitleBar() {
    return DragToMoveArea(
      child: Container(
        height: 44,
        padding: const EdgeInsets.symmetric(horizontal: 16),
        decoration: BoxDecoration(
          color: _surface1,
          border: Border(bottom: BorderSide(color: _subtleBorder, width: 1)),
        ),
        child: Row(
          children: [
            // Shield Icon & Brand Name
            Container(
              width: 22,
              height: 22,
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
            const SizedBox(width: 10),
            Text(
              'Aegis setup',
              style: TextStyle(
                fontFamily: 'Inter',
                fontSize: 12.5,
                fontWeight: FontWeight.w600,
                color: _primaryText,
                letterSpacing: 0.3,
              ),
            ),
            const SizedBox(width: 8),
            Container(
              padding: const EdgeInsets.symmetric(horizontal: 6, vertical: 2),
              decoration: BoxDecoration(
                color: _surface3,
                borderRadius: BorderRadius.circular(4),
              ),
              child: Text(
                'v1.0.1',
                style: TextStyle(
                  fontFamily: 'Inter',
                  fontSize: 10,
                  color: _tertiaryText,
                  fontWeight: FontWeight.w500,
                ),
              ),
            ),
            const Spacer(),

            // Screen Selector (Allows reviewing any of the 23 frames on-demand)
            if (kDebugMode)
              PopupMenuButton<InstallerFrameId>(
                tooltip: 'Preview any of the 23 Installer Frames',
                initialValue: _currentFrame,
                onSelected: (frame) => setState(() => _currentFrame = frame),
                color: _surface1,
                shape: RoundedRectangleBorder(
                  borderRadius: BorderRadius.circular(10),
                  side: BorderSide(color: _subtleBorder),
                ),
                child: Container(
                  padding: const EdgeInsets.symmetric(
                    horizontal: 8,
                    vertical: 4,
                  ),
                  decoration: BoxDecoration(
                    color: _surface2,
                    borderRadius: BorderRadius.circular(6),
                    border: Border.all(color: _subtleBorder),
                  ),
                  child: Row(
                    mainAxisSize: MainAxisSize.min,
                    children: [
                      Icon(
                        Icons.layers_outlined,
                        size: 13,
                        color: _secondaryText,
                      ),
                      const SizedBox(width: 6),
                      Text(
                        _getFrameLabel(_currentFrame),
                        style: TextStyle(
                          fontFamily: 'Inter',
                          fontSize: 11,
                          color: _primaryText,
                          fontWeight: FontWeight.w500,
                        ),
                      ),
                      const SizedBox(width: 4),
                      Icon(
                        Icons.arrow_drop_down,
                        size: 14,
                        color: _secondaryText,
                      ),
                    ],
                  ),
                ),
                itemBuilder: (context) => [
                  _buildPopupSection('Core Sequence'),
                  _buildPopupItem(InstallerFrameId.i01Welcome, 'I01: Welcome'),
                  _buildPopupItem(
                    InstallerFrameId.i02ProtectionSetup,
                    'I02: Protection Setup',
                  ),
                  _buildPopupItem(
                    InstallerFrameId.i03ChooseCommitmentStyle,
                    'I03: Choose Commitment',
                  ),
                  _buildPopupItem(
                    InstallerFrameId.i07ReviewInstall,
                    'I07: Review Installation',
                  ),
                  _buildPopupItem(
                    InstallerFrameId.i08WindowsAuthorization,
                    'I08: Windows Authorization',
                  ),
                  _buildPopupItem(
                    InstallerFrameId.i09Installing,
                    'I09: Installing',
                  ),
                  _buildPopupItem(
                    InstallerFrameId.i10FinalChecks,
                    'I10: Verification Checks',
                  ),
                  _buildPopupItem(
                    InstallerFrameId.i11Ready,
                    'I11: Ready & Active',
                  ),
                  _buildPopupSection('Self-Commitment Branch'),
                  _buildPopupItem(
                    InstallerFrameId.i04sSelfCommitmentIntro,
                    'I04S: Self Introduction',
                  ),
                  _buildPopupItem(
                    InstallerFrameId.i05sSelfCommitmentSetup,
                    'I05S: Intent & Timer Setup',
                  ),
                  _buildPopupItem(
                    InstallerFrameId.i06sSelfCommitmentReview,
                    'I06S: Commitment Review',
                  ),
                  _buildPopupSection('Partner-Assisted Branch'),
                  _buildPopupItem(
                    InstallerFrameId.i04pPartnerCommitmentIntro,
                    'I04P: Partner Introduction',
                  ),
                  _buildPopupItem(
                    InstallerFrameId.i05pPartnerPasscodeSetup,
                    'I05P: Passcode Setup',
                  ),
                  _buildPopupItem(
                    InstallerFrameId.i06pPartnerCommitmentReview,
                    'I06P: Partner Review',
                  ),
                  _buildPopupSection('Failures & Alternative States'),
                  _buildPopupItem(
                    InstallerFrameId.f01CompatibilityIssue,
                    'F01: Compatibility Issue',
                  ),
                  _buildPopupItem(
                    InstallerFrameId.f02PermissionDenied,
                    'F02: Permission Denied',
                  ),
                  _buildPopupItem(
                    InstallerFrameId.f03DnsConfigFailure,
                    'F03: DNS Config Failure',
                  ),
                  _buildPopupItem(
                    InstallerFrameId.f04ServiceInstallFailure,
                    'F04: Service Install Failure',
                  ),
                  _buildPopupItem(
                    InstallerFrameId.f05CommitmentActivationFailure,
                    'F05: Lock Activation Failure',
                  ),
                  _buildPopupItem(
                    InstallerFrameId.f06PartialInstallation,
                    'F06: Partial Installation',
                  ),
                  _buildPopupItem(
                    InstallerFrameId.f07RestartRequired,
                    'F07: Restart Required',
                  ),
                  _buildPopupItem(
                    InstallerFrameId.f08CoverageUnverified,
                    'F08: Coverage Unverified',
                  ),
                  _buildPopupItem(
                    InstallerFrameId.f09ResumeInterruptedSetup,
                    'F09: Resume Interrupted Setup',
                  ),
                ],
              ),
            const SizedBox(width: 8),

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

            // Close Window (Does NOT kill background service)
            IconButton(
              icon: Icon(Icons.close, size: 16, color: _secondaryText),
              tooltip: 'Close Installer',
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

  PopupMenuEntry<InstallerFrameId> _buildPopupSection(String title) {
    return PopupMenuItem<InstallerFrameId>(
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

  PopupMenuItem<InstallerFrameId> _buildPopupItem(
    InstallerFrameId id,
    String label,
  ) {
    final isSelected = _currentFrame == id;
    return PopupMenuItem<InstallerFrameId>(
      value: id,
      height: 32,
      child: Text(
        label,
        style: TextStyle(
          fontFamily: 'Inter',
          fontSize: 12,
          fontWeight: isSelected ? FontWeight.w600 : FontWeight.w400,
          color: isSelected
              ? (_isDarkTheme ? Colors.white : const Color(0xFF0F172A))
              : _secondaryText,
        ),
      ),
    );
  }

  String _getFrameLabel(InstallerFrameId id) {
    switch (id) {
      case InstallerFrameId.i01Welcome:
        return 'I01: Welcome';
      case InstallerFrameId.i02ProtectionSetup:
        return 'I02: Categories';
      case InstallerFrameId.i03ChooseCommitmentStyle:
        return 'I03: Commitment';
      case InstallerFrameId.i04sSelfCommitmentIntro:
        return 'I04S: Self Intro';
      case InstallerFrameId.i05sSelfCommitmentSetup:
        return 'I05S: Self Setup';
      case InstallerFrameId.i06sSelfCommitmentReview:
        return 'I06S: Self Review';
      case InstallerFrameId.i04pPartnerCommitmentIntro:
        return 'I04P: Partner Intro';
      case InstallerFrameId.i05pPartnerPasscodeSetup:
        return 'I05P: Partner PIN';
      case InstallerFrameId.i06pPartnerCommitmentReview:
        return 'I06P: Partner Review';
      case InstallerFrameId.i07ReviewInstall:
        return 'I07: Review';
      case InstallerFrameId.i08WindowsAuthorization:
        return 'I08: Authorization';
      case InstallerFrameId.i09Installing:
        return 'I09: Installing';
      case InstallerFrameId.i10FinalChecks:
        return 'I10: Checks';
      case InstallerFrameId.i11Ready:
        return 'I11: Ready';
      case InstallerFrameId.f01CompatibilityIssue:
        return 'F01: Compatibility';
      case InstallerFrameId.f02PermissionDenied:
        return 'F02: Perm Denied';
      case InstallerFrameId.f03DnsConfigFailure:
        return 'F03: DNS Error';
      case InstallerFrameId.f04ServiceInstallFailure:
        return 'F04: Service Error';
      case InstallerFrameId.f05CommitmentActivationFailure:
        return 'F05: Lock Error';
      case InstallerFrameId.f06PartialInstallation:
        return 'F06: Partial';
      case InstallerFrameId.f07RestartRequired:
        return 'F07: Restart';
      case InstallerFrameId.f08CoverageUnverified:
        return 'F08: Unverified';
      case InstallerFrameId.f09ResumeInterruptedSetup:
        return 'F09: Resume';
      case InstallerFrameId.f10AlreadyRunning:
        return 'F10: Setup already open';
    }
  }

  // --- Frame Dispatcher ---
  Widget _buildCurrentFrame() {
    switch (_currentFrame) {
      case InstallerFrameId.i01Welcome:
        return _buildFrame01Welcome();
      case InstallerFrameId.i02ProtectionSetup:
        return _buildFrame02ProtectionSetup();
      case InstallerFrameId.i03ChooseCommitmentStyle:
        return _buildFrame03ChooseCommitmentStyle();
      case InstallerFrameId.i04sSelfCommitmentIntro:
        return _buildFrame04sSelfCommitmentIntro();
      case InstallerFrameId.i05sSelfCommitmentSetup:
        return _buildFrame05sSelfCommitmentSetup();
      case InstallerFrameId.i06sSelfCommitmentReview:
        return _buildFrame06sSelfCommitmentReview();
      case InstallerFrameId.i04pPartnerCommitmentIntro:
        return _buildFrame04pPartnerCommitmentIntro();
      case InstallerFrameId.i05pPartnerPasscodeSetup:
        return _buildFrame05pPartnerPasscodeSetup();
      case InstallerFrameId.i06pPartnerCommitmentReview:
        return _buildFrame06pPartnerCommitmentReview();
      case InstallerFrameId.i07ReviewInstall:
        return _buildFrame07ReviewInstall();
      case InstallerFrameId.i08WindowsAuthorization:
        return _buildFrame08WindowsAuthorization();
      case InstallerFrameId.i09Installing:
        return _buildFrame09Installing();
      case InstallerFrameId.i10FinalChecks:
        return _buildFrame10FinalChecks();
      case InstallerFrameId.i11Ready:
        return _buildFrame11Ready();
      case InstallerFrameId.f01CompatibilityIssue:
        return _buildFrameF01Compatibility();
      case InstallerFrameId.f02PermissionDenied:
        return _buildFrameF02PermissionDenied();
      case InstallerFrameId.f03DnsConfigFailure:
        return _buildFrameF03DnsConfigFailure();
      case InstallerFrameId.f04ServiceInstallFailure:
        return _buildFrameF04ServiceInstallFailure();
      case InstallerFrameId.f05CommitmentActivationFailure:
        return _buildFrameF05CommitmentActivationFailure();
      case InstallerFrameId.f06PartialInstallation:
        return _buildFrameF06PartialInstallation();
      case InstallerFrameId.f07RestartRequired:
        return _buildFrameF07RestartRequired();
      case InstallerFrameId.f08CoverageUnverified:
        return _buildFrameF08CoverageUnverified();
      case InstallerFrameId.f09ResumeInterruptedSetup:
        return _buildFrameF09ResumeInterruptedSetup();
      case InstallerFrameId.f10AlreadyRunning:
        return _buildFrameF10AlreadyRunning();
    }
  }

  // ==========================================
  // FRAME 1: WELCOME & INTRODUCTION (I01)
  // ==========================================
  Widget _buildFrame01Welcome() {
    return _buildStandardLayout(
      stepBadge: 'GETTING STARTED',
      title: 'You’ve decided to stop. This will help.',
      subtitle: 'For anyone who wants to quit porn, and mean it.',
      content: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          IntrinsicHeight(
            child: Row(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                Expanded(
                  child: _buildInfoCard(
                    icon: Icons.block_rounded,
                    title: 'Porn sites don’t open',
                    description:
                        'A list of millions of adult websites is blocked in every browser that uses this PC’s settings.',
                  ),
                ),
                const SizedBox(width: 14),
                Expanded(
                  child: _buildInfoCard(
                    icon: Icons.image_not_supported_outlined,
                    title: 'Search stays clean',
                    description:
                        'Explicit pictures and videos are kept out of Google, Bing and other search engines.',
                  ),
                ),
                const SizedBox(width: 14),
                Expanded(
                  child: _buildInfoCard(
                    icon: Icons.lock_clock_rounded,
                    title: 'A lock for weak moments',
                    description:
                        'Decide now, while you’re strong. Later you’ll have to wait, or ask someone you trust, to turn it off.',
                  ),
                ),
              ],
            ),
          ),
          const SizedBox(height: 20),
          _buildDisclosure(
            title: 'Nobody sees what you do',
            content:
                'Everything is checked on this PC. Aegis keeps no record of the websites you visit and sends nothing about you to anyone.',
          ),
        ],
      ),
      primaryActionLabel: 'Get Started',
      onPrimaryAction: _isAdmin
          ? () => _navigateTo(InstallerFrameId.i02ProtectionSetup)
          : _requestAdminElevation,
    );
  }

  // ==========================================
  // FRAME 2: PROTECTION CATEGORY SELECTION (I02)
  // ==========================================
  Widget _buildFrame02ProtectionSetup() {
    final activeCount = [
      _filterAdult,
      _filterMalware,
      _filterPhishing,
      _filterGambling,
    ].where((v) => v).length;

    return _buildStandardLayout(
      stepBadge: 'STEP 1 OF 3',
      title: 'Choose what stays closed',
      subtitle: 'Adult content is what Aegis is for. The others are extra.',
      content: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            mainAxisAlignment: MainAxisAlignment.spaceBetween,
            children: [
              Text(
                'BLOCK ON THIS PC',
                style: TextStyle(
                  fontFamily: 'Inter',
                  fontSize: 11,
                  fontWeight: FontWeight.w600,
                  color: _tertiaryText,
                  letterSpacing: 0.5,
                ),
              ),
              Container(
                padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 2),
                decoration: BoxDecoration(
                  color: _surface3,
                  borderRadius: BorderRadius.circular(10),
                ),
                child: Text(
                  '$activeCount of 4 on',
                  style: TextStyle(
                    fontFamily: 'Inter',
                    fontSize: 11,
                    fontWeight: FontWeight.w600,
                    color: _primaryText,
                  ),
                ),
              ),
            ],
          ),
          const SizedBox(height: 12),
          _buildCategoryTile(
            title: 'Porn and adult content',
            subtitle: 'Porn sites and other explicit websites.',
            value: _filterAdult,
            onChanged: (val) => setState(() => _filterAdult = val),
          ),
          const SizedBox(height: 10),
          _buildCategoryTile(
            title: 'Harmful software',
            subtitle: 'Websites known to spread viruses.',
            value: _filterMalware,
            onChanged: (val) => setState(() => _filterMalware = val),
          ),
          const SizedBox(height: 10),
          _buildCategoryTile(
            title: 'Scams',
            subtitle: 'Fake websites that try to steal passwords or money.',
            value: _filterPhishing,
            onChanged: (val) => setState(() => _filterPhishing = val),
          ),
          const SizedBox(height: 10),
          _buildCategoryTile(
            title: 'Gambling',
            subtitle: 'Online casinos and sports betting.',
            value: _filterGambling,
            onChanged: (val) => setState(() => _filterGambling = val),
          ),
          const SizedBox(height: 16),
          _buildDisclosure(
            title: 'How blocking works',
            content:
                'When something on this PC looks up a blocked website, Aegis answers that it doesn’t exist, so the page never loads.',
          ),
        ],
      ),
      secondaryActionLabel: 'Back',
      onSecondaryAction: () => _navigateTo(InstallerFrameId.i01Welcome),
      primaryActionLabel: 'Continue to Commitment',
      onPrimaryAction: () =>
          _navigateTo(InstallerFrameId.i03ChooseCommitmentStyle),
    );
  }

  // ==========================================
  // FRAME 3: COMMITMENT STYLE SELECTION (I03)
  // ==========================================
  Widget _buildFrame03ChooseCommitmentStyle() {
    return _buildStandardLayout(
      stepBadge: 'STEP 2 OF 3',
      title: 'Choose your lock',
      subtitle: 'What should have to happen before you can turn this off?',
      content: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Expanded(
                child: _buildCommitmentOptionCard(
                  typeKey: 'SELF',
                  title: 'Self-Commitment',
                  badge: 'YOU WAIT',
                  description:
                      'You wait 2 to 72 hours before anything can be turned off or removed. An urge doesn’t last that long.',
                  icon: Icons.person_outline_rounded,
                ),
              ),
              const SizedBox(width: 14),
              Expanded(
                child: _buildCommitmentOptionCard(
                  typeKey: 'PARTNER',
                  title: 'Partner-Assisted',
                  badge: 'THEY DECIDE',
                  description:
                      'Someone you trust sets a passcode. You need them to turn anything off or remove Aegis.',
                  icon: Icons.group_outlined,
                ),
              ),
              const SizedBox(width: 14),
              Expanded(
                child: _buildCommitmentOptionCard(
                  typeKey: 'NONE',
                  title: 'No Commitment for Now',
                  badge: 'NO LOCK',
                  description:
                      'Porn is blocked, but you can switch it off straight away, even in a weak moment.',
                  icon: Icons.bolt_outlined,
                ),
              ),
            ],
          ),
          const SizedBox(height: 18),
          Container(
            padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 10),
            decoration: BoxDecoration(
              color: _surface2,
              borderRadius: BorderRadius.circular(10),
              border: Border.all(color: _subtleBorder),
            ),
            child: Row(
              children: [
                Icon(Icons.info_outline, size: 16, color: _tertiaryText),
                const SizedBox(width: 10),
                Expanded(
                  child: Text(
                    'You can start without a lock and set one later in the app.',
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
      secondaryActionLabel: 'Back',
      onSecondaryAction: () => _navigateTo(InstallerFrameId.i02ProtectionSetup),
      primaryActionLabel: 'Continue',
      primaryActionEnabled: _selectedCommitmentType != null,
      onPrimaryAction: _onContinueFromCommitmentChoice,
    );
  }

  // ==========================================
  // FRAME 4S: SELF-COMMITMENT INTRODUCTION (I04S)
  // ==========================================
  Widget _buildFrame04sSelfCommitmentIntro() {
    return _buildStandardLayout(
      stepBadge: 'SELF-COMMITMENT',
      title: 'How the wait works',
      subtitle: 'Time between wanting to and being able to.',
      content: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          _buildInfoCard(
            icon: Icons.timelapse_rounded,
            title: 'You have to wait',
            description:
                'If you ask to turn something off or remove Aegis, nothing changes until the time you choose has passed.',
          ),
          const SizedBox(height: 14),
          _buildInfoCard(
            icon: Icons.edit_note_rounded,
            title: 'You can change your mind',
            description:
                'Cancel the request at any time, and everything simply stays blocked.',
          ),
          const SizedBox(height: 14),
          _buildInfoCard(
            icon: Icons.verified_outlined,
            title: 'No shame',
            description:
                'It is your PC and your decision. This only gives your better judgement time to arrive.',
          ),
        ],
      ),
      secondaryActionLabel: 'Back',
      onSecondaryAction: () =>
          _navigateTo(InstallerFrameId.i03ChooseCommitmentStyle),
      primaryActionLabel: 'Set Up Reflection & Intent',
      onPrimaryAction: () =>
          _navigateTo(InstallerFrameId.i05sSelfCommitmentSetup),
    );
  }

  // ==========================================
  // FRAME 5S: SELF-COMMITMENT SETUP (I05S)
  // ==========================================
  Widget _buildFrame05sSelfCommitmentSetup() {
    return _buildStandardLayout(
      stepBadge: 'SELF-COMMITMENT CONFIGURATION',
      title: 'Choose your waiting period',
      subtitle: 'Pick how long a protected change has to wait.',
      content: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(
            'REFLECTION COOLDOWN DURATION',
            style: TextStyle(
              fontFamily: 'Inter',
              fontSize: 11,
              fontWeight: FontWeight.w600,
              color: _tertiaryText,
              letterSpacing: 0.5,
            ),
          ),
          const SizedBox(height: 6),
          Row(
            children: [
              _buildDurationPill(2, '2 Hours (Recommended)'),
              const SizedBox(width: 8),
              _buildDurationPill(12, '12 Hours'),
              const SizedBox(width: 8),
              _buildDurationPill(24, '24 Hours'),
              const SizedBox(width: 8),
              _buildDurationPill(72, '72 Hours'),
            ],
          ),
          const SizedBox(height: 14),
          _buildDisclosure(
            title: 'Protected operations covered by this cooldown',
            content:
                '1. Turning off the adult filter or SafeSearch\n2. Uninstalling AEGIS\n3. Changing or turning off the commitment',
          ),
        ],
      ),
      secondaryActionLabel: 'Back',
      onSecondaryAction: () =>
          _navigateTo(InstallerFrameId.i04sSelfCommitmentIntro),
      primaryActionLabel: 'Review Commitment',
      onPrimaryAction: () =>
          _navigateTo(InstallerFrameId.i06sSelfCommitmentReview),
    );
  }

  Widget _buildDurationPill(int hours, String label) {
    final isSelected = _reflectionCooldownHours == hours;
    return InkWell(
      onTap: () => setState(() => _reflectionCooldownHours = hours),
      borderRadius: BorderRadius.circular(20),
      child: Container(
        padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 8),
        decoration: BoxDecoration(
          color: isSelected ? _surface3 : _surface2,
          borderRadius: BorderRadius.circular(20),
          border: Border.all(
            color: isSelected ? _primaryText : _subtleBorder,
            width: isSelected ? 1.5 : 1,
          ),
        ),
        child: Text(
          label,
          style: TextStyle(
            fontFamily: 'Inter',
            fontSize: 11.5,
            fontWeight: isSelected ? FontWeight.w600 : FontWeight.w400,
            color: isSelected ? _primaryText : _secondaryText,
          ),
        ),
      ),
    );
  }

  // ==========================================
  // FRAME 6S: SELF-COMMITMENT REVIEW (I06S)
  // ==========================================
  Widget _buildFrame06sSelfCommitmentReview() {
    return _buildStandardLayout(
      stepBadge: 'COMMITMENT CONFIRMATION',
      title: 'Review Your Self-Commitment',
      subtitle:
          'Please confirm that you understand how the reflection cooldown will operate.',
      content: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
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
                Row(
                  mainAxisAlignment: MainAxisAlignment.spaceBetween,
                  children: [
                    Text(
                      'Cooldown Period:',
                      style: TextStyle(
                        fontFamily: 'Inter',
                        fontSize: 12.5,
                        color: _tertiaryText,
                      ),
                    ),
                    Text(
                      '$_reflectionCooldownHours Hours',
                      style: TextStyle(
                        fontFamily: 'Inter',
                        fontSize: 12.5,
                        fontWeight: FontWeight.w600,
                        color: _primaryText,
                      ),
                    ),
                  ],
                ),
                const SizedBox(height: 6),
                Row(
                  mainAxisAlignment: MainAxisAlignment.spaceBetween,
                  children: [
                    Text(
                      'Protected Operations:',
                      style: TextStyle(
                        fontFamily: 'Inter',
                        fontSize: 12.5,
                        color: _tertiaryText,
                      ),
                    ),
                    Text(
                      'Uninstallation & Filtering Changes',
                      style: TextStyle(
                        fontFamily: 'Inter',
                        fontSize: 12.5,
                        fontWeight: FontWeight.w600,
                        color: _primaryText,
                      ),
                    ),
                  ],
                ),
              ],
            ),
          ),
          const SizedBox(height: 16),
          InkWell(
            onTap: () =>
                setState(() => _selfConsentChecked = !_selfConsentChecked),
            borderRadius: BorderRadius.circular(8),
            child: Container(
              padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 10),
              decoration: BoxDecoration(
                color: _surface2,
                borderRadius: BorderRadius.circular(8),
                border: Border.all(
                  color: _selfConsentChecked ? _primaryText : _subtleBorder,
                ),
              ),
              child: Row(
                children: [
                  Checkbox(
                    value: _selfConsentChecked,
                    onChanged: (val) =>
                        setState(() => _selfConsentChecked = val ?? false),
                    activeColor: _primaryText,
                    checkColor: _surface1,
                  ),
                  const SizedBox(width: 8),
                  Expanded(
                    child: Text(
                      'I understand that Aegis can’t be turned off or removed until I ask and $_reflectionCooldownHours hours have passed, on any network.',
                      style: TextStyle(
                        fontFamily: 'Inter',
                        fontSize: 12.5,
                        color: _primaryText,
                      ),
                    ),
                  ),
                ],
              ),
            ),
          ),
        ],
      ),
      secondaryActionLabel: 'Back',
      onSecondaryAction: () =>
          _navigateTo(InstallerFrameId.i05sSelfCommitmentSetup),
      primaryActionLabel: 'Confirm & Proceed to Review',
      primaryActionEnabled: _selfConsentChecked,
      onPrimaryAction: () => _navigateTo(InstallerFrameId.i07ReviewInstall),
    );
  }

  // ==========================================
  // FRAME 4P: PARTNER COMMITMENT INTRODUCTION (I04P)
  // ==========================================
  Widget _buildFrame04pPartnerCommitmentIntro() {
    return _buildStandardLayout(
      stepBadge: 'PARTNER-ASSISTED COMMITMENT',
      title: 'Partner-Assisted Accountability',
      subtitle:
          'Sharing your commitment with a trusted friend, partner, or family member.',
      content: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          _buildInfoCard(
            icon: Icons.handshake_outlined,
            title: 'Collaborative Ally',
            description:
                'Having an external accountability partner dramatically reduces impulsive relapses by adding healthy external validation.',
          ),
          const SizedBox(height: 14),
          _buildInfoCard(
            icon: Icons.pin_outlined,
            title: 'Partner Holds the Authorization Passcode',
            description:
                'Your partner sets a confidential passcode that only they know. If it is ever lost, ending the lock without it takes 7 days.',
          ),
          const SizedBox(height: 14),
          _buildInfoCard(
            icon: Icons.lock_reset_outlined,
            title: 'Partner Availability',
            description:
                'Choose someone you can reach when you need them to approve a change or removal.',
          ),
        ],
      ),
      secondaryActionLabel: 'Back',
      onSecondaryAction: () =>
          _navigateTo(InstallerFrameId.i03ChooseCommitmentStyle),
      primaryActionLabel: 'Set Up Partner Passcode',
      onPrimaryAction: () =>
          _navigateTo(InstallerFrameId.i05pPartnerPasscodeSetup),
    );
  }

  // ==========================================
  // FRAME 5P: PARTNER PASSCODE SETUP (I05P)
  // ==========================================
  Widget _buildFrame05pPartnerPasscodeSetup() {
    return _buildStandardLayout(
      stepBadge: 'PARTNER AUTHORIZATION',
      title: 'Set Partner Passcode',
      subtitle:
          'Please hand the keyboard to your trusted partner to set a private authorization code.',
      content: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      'PARTNER PASSCODE (MIN 12 CHARS)',
                      style: TextStyle(
                        fontFamily: 'Inter',
                        fontSize: 11,
                        fontWeight: FontWeight.w600,
                        color: _tertiaryText,
                        letterSpacing: 0.5,
                      ),
                    ),
                    const SizedBox(height: 6),
                    TextField(
                      controller: _partnerPinController,
                      obscureText: true,
                      style: TextStyle(
                        fontFamily: 'Inter',
                        fontSize: 13,
                        color: _primaryText,
                      ),
                      decoration: InputDecoration(
                        filled: true,
                        fillColor: _surface2,
                        contentPadding: const EdgeInsets.symmetric(
                          horizontal: 12,
                          vertical: 10,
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
                  ],
                ),
              ),
              const SizedBox(width: 12),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text(
                      'CONFIRM PASSCODE',
                      style: TextStyle(
                        fontFamily: 'Inter',
                        fontSize: 11,
                        fontWeight: FontWeight.w600,
                        color: _tertiaryText,
                        letterSpacing: 0.5,
                      ),
                    ),
                    const SizedBox(height: 6),
                    TextField(
                      controller: _partnerPinConfirmController,
                      obscureText: true,
                      style: TextStyle(
                        fontFamily: 'Inter',
                        fontSize: 13,
                        color: _primaryText,
                      ),
                      decoration: InputDecoration(
                        filled: true,
                        fillColor: _surface2,
                        contentPadding: const EdgeInsets.symmetric(
                          horizontal: 12,
                          vertical: 10,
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
                  ],
                ),
              ),
            ],
          ),
          if (_pinValidationError != null) ...[
            const SizedBox(height: 8),
            Text(
              _pinValidationError!,
              style: TextStyle(
                fontFamily: 'Inter',
                fontSize: 12,
                color: _errorColor,
              ),
            ),
          ],
          const SizedBox(height: 14),
          _buildDisclosure(
            title: 'Confidentiality notice for partner',
            content:
                'Only the partner should know this passphrase. The background service stores a salted password verifier.',
          ),
        ],
      ),
      secondaryActionLabel: 'Back',
      onSecondaryAction: () =>
          _navigateTo(InstallerFrameId.i04pPartnerCommitmentIntro),
      primaryActionLabel: 'Review Partner Agreement',
      onPrimaryAction: _validatePartnerPinAndProceed,
    );
  }

  // ==========================================
  // FRAME 6P: PARTNER COMMITMENT REVIEW (I06P)
  // ==========================================
  Widget _buildFrame06pPartnerCommitmentReview() {
    return _buildStandardLayout(
      stepBadge: 'PARTNER CONFIRMATION',
      title: 'Review Partner Commitment',
      subtitle:
          'Confirm that both you and your partner agree to this arrangement.',
      content: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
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
                Row(
                  mainAxisAlignment: MainAxisAlignment.spaceBetween,
                  children: [
                    Text(
                      'Passcode Status:',
                      style: TextStyle(
                        fontFamily: 'Inter',
                        fontSize: 12.5,
                        color: _tertiaryText,
                      ),
                    ),
                    Row(
                      children: [
                        Icon(
                          Icons.check_circle_rounded,
                          size: 14,
                          color: _successColor,
                        ),
                        const SizedBox(width: 4),
                        Text(
                          'Ready to enroll',
                          style: TextStyle(
                            fontFamily: 'Inter',
                            fontSize: 12.5,
                            fontWeight: FontWeight.w600,
                            color: _successColor,
                          ),
                        ),
                      ],
                    ),
                  ],
                ),
                const SizedBox(height: 10),
                Row(
                  mainAxisAlignment: MainAxisAlignment.spaceBetween,
                  children: [
                    Text(
                      'Approval:',
                      style: TextStyle(
                        fontFamily: 'Inter',
                        fontSize: 12.5,
                        color: _tertiaryText,
                      ),
                    ),
                    Text(
                      'Partner passphrase',
                      style: TextStyle(
                        fontFamily: 'Inter',
                        fontSize: 12.5,
                        fontWeight: FontWeight.w600,
                        color: _primaryText,
                      ),
                    ),
                  ],
                ),
              ],
            ),
          ),
          const SizedBox(height: 16),
          InkWell(
            onTap: () => setState(
              () => _partnerConsentChecked = !_partnerConsentChecked,
            ),
            borderRadius: BorderRadius.circular(8),
            child: Container(
              padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 10),
              decoration: BoxDecoration(
                color: _surface2,
                borderRadius: BorderRadius.circular(8),
                border: Border.all(
                  color: _partnerConsentChecked ? _primaryText : _subtleBorder,
                ),
              ),
              child: Row(
                children: [
                  Checkbox(
                    value: _partnerConsentChecked,
                    onChanged: (val) =>
                        setState(() => _partnerConsentChecked = val ?? false),
                    activeColor: _primaryText,
                    checkColor: _surface1,
                  ),
                  const SizedBox(width: 8),
                  Expanded(
                    child: Text(
                      'I agree that Aegis can’t be turned off or removed without my partner, or a 7-day wait.',
                      style: TextStyle(
                        fontFamily: 'Inter',
                        fontSize: 12.5,
                        color: _primaryText,
                      ),
                    ),
                  ),
                ],
              ),
            ),
          ),
        ],
      ),
      secondaryActionLabel: 'Back',
      onSecondaryAction: () =>
          _navigateTo(InstallerFrameId.i05pPartnerPasscodeSetup),
      primaryActionLabel: 'Confirm & Proceed to Review',
      primaryActionEnabled: _partnerConsentChecked,
      onPrimaryAction: () => _navigateTo(InstallerFrameId.i07ReviewInstall),
    );
  }

  // ==========================================
  // FRAME 7: OVERALL INSTALLATION REVIEW (I07)
  // ==========================================
  Widget _buildFrame07ReviewInstall() {
    final categoriesStr = [
      if (_filterAdult) 'Adult',
      if (_filterMalware) 'Malware',
      if (_filterPhishing) 'Phishing',
      if (_filterGambling) 'Gambling',
    ].join(', ');

    final commitmentStr = _selectedCommitmentType == 'SELF'
        ? 'Self-Commitment ($_reflectionCooldownHours-Hour Cooldown)'
        : _selectedCommitmentType == 'PARTNER'
        ? 'Partner-Assisted'
        : 'No Additional Lock Friction';

    return _buildStandardLayout(
      stepBadge: 'FINAL CONFIGURATION REVIEW',
      title: 'Review System Configuration',
      subtitle:
          'Please verify your installation preferences before applying changes to Windows.',
      content: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              Expanded(
                child: _buildReviewCard(
                  icon: Icons.block_rounded,
                  title: 'Active Categories',
                  value: categoriesStr.isEmpty
                      ? 'None selected'
                      : categoriesStr,
                ),
              ),
              const SizedBox(width: 12),
              Expanded(
                child: _buildReviewCard(
                  icon: Icons.lock_outline_rounded,
                  title: 'Commitment Guard',
                  value: commitmentStr,
                ),
              ),
            ],
          ),
          const SizedBox(width: 12, height: 12),
          Row(
            children: [
              Expanded(
                child: _buildReviewCard(
                  icon: Icons.dns_outlined,
                  title: 'DNS Engine Mode',
                  value:
                      'Local Loopback (127.0.0.1:53), Cloudflare family upstream (1.1.1.3)',
                ),
              ),
              const SizedBox(width: 12),
              Expanded(
                child: _buildReviewCard(
                  icon: Icons.folder_outlined,
                  title: 'Installation Paths',
                  value: 'C:\\Program Files\\AEGIS\nC:\\ProgramData\\AEGIS',
                ),
              ),
            ],
          ),
          const SizedBox(height: 14),
          _buildDisclosure(
            title: 'What changes will be made to Windows?',
            content:
                '1. Registering the AEGIS Protection Windows background service.\n2. Setting network adapter IPv4 DNS to loopback 127.0.0.1.\n3. Disabling browser DoH fallback in registry so rules cannot be silently bypassed.\n4. Registering AEGIS Uninstaller in Windows Control Panel.',
          ),
        ],
      ),
      secondaryActionLabel: 'Back',
      onSecondaryAction: () =>
          _navigateTo(InstallerFrameId.i03ChooseCommitmentStyle),
      primaryActionLabel: 'Proceed to Authorization',
      onPrimaryAction: () =>
          _navigateTo(InstallerFrameId.i08WindowsAuthorization),
    );
  }

  Widget _buildReviewCard({
    required IconData icon,
    required String title,
    required String value,
  }) {
    return Container(
      padding: const EdgeInsets.all(14),
      decoration: BoxDecoration(
        color: _surface1,
        borderRadius: BorderRadius.circular(12),
        border: Border.all(color: _subtleBorder),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              Icon(icon, size: 16, color: _primaryText),
              const SizedBox(width: 6),
              Text(
                title,
                style: TextStyle(
                  fontFamily: 'Inter',
                  fontSize: 11.5,
                  fontWeight: FontWeight.w600,
                  color: _tertiaryText,
                ),
              ),
            ],
          ),
          const SizedBox(height: 6),
          Text(
            value,
            style: TextStyle(
              fontFamily: 'Inter',
              fontSize: 12.5,
              fontWeight: FontWeight.w500,
              color: _primaryText,
            ),
          ),
        ],
      ),
    );
  }

  // ==========================================
  // FRAME 8: WINDOWS ADMIN AUTHORIZATION (I08)
  // ==========================================
  Widget _buildFrame08WindowsAuthorization() {
    return _buildStandardLayout(
      stepBadge: 'WINDOWS INTEGRATION',
      title: 'Administrator Authorization',
      subtitle:
          'Setup configures Windows DNS and authorizes Aegis to reconnect after restart when the approved network settings still match.',
      content: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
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
                Row(
                  children: [
                    Container(
                      width: 36,
                      height: 36,
                      decoration: BoxDecoration(
                        color: _surface2,
                        borderRadius: BorderRadius.circular(8),
                        border: Border.all(color: _strongBorder),
                      ),
                      child: Icon(
                        Icons.security_rounded,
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
                            'Why AEGIS needs elevation:',
                            style: TextStyle(
                              fontFamily: 'Inter',
                              fontSize: 13,
                              fontWeight: FontWeight.w600,
                              color: _primaryText,
                            ),
                          ),
                          Text(
                            'Windows requires elevated rights for service creation and DNS binding.',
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
                _buildAuthPoint(
                  Icons.settings_suggest_outlined,
                  'Register the AEGIS background service (aegisd.exe)',
                ),
                const SizedBox(height: 8),
                _buildAuthPoint(
                  Icons.dns_rounded,
                  'Assign active network adapter DNS servers to local loopback (127.0.0.1)',
                ),
                const SizedBox(height: 8),
                _buildAuthPoint(
                  Icons.lock_outline_rounded,
                  'Apply browser Group Policy flags to prevent stealth DoH bypassing',
                ),
              ],
            ),
          ),
          const SizedBox(height: 14),
          Container(
            padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 10),
            decoration: BoxDecoration(
              color: _isAdmin ? _successContainer : _surface2,
              borderRadius: BorderRadius.circular(10),
              border: Border.all(
                color: _isAdmin
                    ? _successColor.withValues(alpha: 0.3)
                    : _subtleBorder,
              ),
            ),
            child: Row(
              children: [
                Icon(
                  _isAdmin ? Icons.check_circle_rounded : Icons.info_outline,
                  size: 16,
                  color: _isAdmin ? _successColor : _tertiaryText,
                ),
                const SizedBox(width: 10),
                Expanded(
                  child: Text(
                    _isAdmin
                        ? 'Administrative elevation confirmed. Ready to proceed.'
                        : 'Clicking "Authorize & Install" will prompt the standard Windows User Account Control (UAC) dialog.',
                    style: TextStyle(
                      fontFamily: 'Inter',
                      fontSize: 12,
                      color: _isAdmin ? _successColor : _secondaryText,
                    ),
                  ),
                ),
              ],
            ),
          ),
        ],
      ),
      secondaryActionLabel: 'Back',
      onSecondaryAction: () => _navigateTo(InstallerFrameId.i07ReviewInstall),
      primaryActionLabel: _isAdmin
          ? 'Begin Installation'
          : 'Authorize & Install',
      onPrimaryAction: _isAdmin
          ? _startLiveInstallation
          : _requestAdminElevation,
    );
  }

  Widget _buildAuthPoint(IconData icon, String text) {
    return Row(
      children: [
        Icon(icon, size: 15, color: _secondaryText),
        const SizedBox(width: 8),
        Expanded(
          child: Text(
            text,
            style: TextStyle(
              fontFamily: 'Inter',
              fontSize: 12,
              color: _primaryText,
            ),
          ),
        ),
      ],
    );
  }

  // ==========================================
  // FRAME 9: INSTALLATION PROGRESS (I09)
  // ==========================================
  Widget _buildFrame09Installing() {
    final tasks = [
      'Create program & data directories',
      'Deploy core binaries & desktop UI',
      'Write DNS configuration & category rules',
      'Register AEGIS background service',
      'Configure local adapter loopback DNS',
      'Arm Commitment Guard policy',
      'Register Windows uninstaller',
    ];

    return _buildStandardLayout(
      stepBadge: 'INSTALLATION IN PROGRESS',
      title: 'Applying Configuration',
      subtitle: _installStatusMessage,
      content: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          ClipRRect(
            borderRadius: BorderRadius.circular(4),
            child: LinearProgressIndicator(
              value: _installProgress <= 0 ? null : _installProgress,
              backgroundColor: _surface2,
              valueColor: AlwaysStoppedAnimation<Color>(_primaryText),
              minHeight: 6,
            ),
          ),
          const SizedBox(height: 16),
          Container(
            padding: const EdgeInsets.all(14),
            decoration: BoxDecoration(
              color: _surface1,
              borderRadius: BorderRadius.circular(12),
              border: Border.all(color: _subtleBorder),
            ),
            child: Column(
              children: List.generate(tasks.length, (idx) {
                final isDone = idx < _completedTaskIndex;
                final isCurrent =
                    idx == _completedTaskIndex && _installProgress < 1.0;
                return Padding(
                  padding: const EdgeInsets.symmetric(vertical: 4),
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
                      const SizedBox(width: 10),
                      Expanded(
                        child: Text(
                          tasks[idx],
                          style: TextStyle(
                            fontFamily: 'Inter',
                            fontSize: 12.5,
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
        ],
      ),
      primaryActionLabel: 'Verifying...',
      primaryActionEnabled: false,
      onPrimaryAction: () {},
    );
  }

  // ==========================================
  // FRAME 10: CONFIGURATION VERIFICATION (I10)
  // ==========================================
  Widget _buildFrame10FinalChecks() {
    final allVerified =
        _dnsVerified && _serviceVerified && _databaseVerified && _lockVerified;

    return _buildStandardLayout(
      stepBadge: 'SYSTEM VERIFICATION',
      title: 'Making sure it works',
      subtitle:
          'Performing diagnostic self-tests to ensure local DNS filtering is active.',
      content: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Container(
            padding: const EdgeInsets.all(16),
            decoration: BoxDecoration(
              color: _surface1,
              borderRadius: BorderRadius.circular(14),
              border: Border.all(color: _subtleBorder),
            ),
            child: Column(
              children: [
                _buildVerificationRow(
                  'Local loopback DNS active on network adapters (127.0.0.1)',
                  _dnsVerified,
                ),
                const Divider(height: 20),
                _buildVerificationRow(
                  'AEGIS background service (aegisd) running',
                  _serviceVerified,
                ),
                const Divider(height: 20),
                _buildVerificationRow(
                  'Cryptographic trust anchor and blocklist synchronized',
                  _databaseVerified,
                ),
                const Divider(height: 20),
                _buildVerificationRow(
                  'Selected Commitment Guard mode confirmed',
                  _lockVerified,
                ),
              ],
            ),
          ),
          const SizedBox(height: 16),
          Container(
            padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 10),
            decoration: BoxDecoration(
              color: allVerified ? _successContainer : _surface2,
              borderRadius: BorderRadius.circular(10),
              border: Border.all(
                color: allVerified
                    ? _successColor.withValues(alpha: 0.3)
                    : _subtleBorder,
              ),
            ),
            child: Row(
              children: [
                Icon(
                  allVerified
                      ? Icons.check_circle_rounded
                      : Icons.hourglass_top_rounded,
                  size: 16,
                  color: allVerified ? _successColor : _tertiaryText,
                ),
                const SizedBox(width: 10),
                Expanded(
                  child: Text(
                    allVerified
                        ? 'Setup passed on the sampled Windows DNS path.'
                        : 'Waiting for system health checks...',
                    style: TextStyle(
                      fontFamily: 'Inter',
                      fontSize: 12,
                      color: allVerified ? _successColor : _secondaryText,
                    ),
                  ),
                ),
              ],
            ),
          ),
        ],
      ),
      primaryActionLabel: 'Finish Setup',
      primaryActionEnabled: allVerified,
      onPrimaryAction: () => _navigateTo(InstallerFrameId.i11Ready),
    );
  }

  Widget _buildVerificationRow(String label, bool verified) {
    return Row(
      children: [
        if (verified)
          Icon(Icons.check_circle_rounded, size: 18, color: _successColor)
        else
          SizedBox(
            width: 18,
            height: 18,
            child: CircularProgressIndicator(
              strokeWidth: 2,
              color: _primaryText,
            ),
          ),
        const SizedBox(width: 12),
        Expanded(
          child: Text(
            label,
            style: TextStyle(
              fontFamily: 'Inter',
              fontSize: 13,
              color: _primaryText,
            ),
          ),
        ),
        Text(
          verified ? 'PASSED' : 'CHECKING',
          style: TextStyle(
            fontFamily: 'Inter',
            fontSize: 11,
            fontWeight: FontWeight.w600,
            color: verified ? _successColor : _tertiaryText,
          ),
        ),
      ],
    );
  }

  // ==========================================
  // FRAME 11: READY & SUCCESS (I11)
  // ==========================================
  Widget _buildFrame11Ready() {
    return _buildStandardLayout(
      stepBadge: 'SETUP COMPLETE',
      title: 'It’s on.',
      subtitle:
          'Porn sites are now blocked on this PC, and it starts by itself with Windows.',
      content: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Container(
            padding: const EdgeInsets.all(20),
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
                      width: 44,
                      height: 44,
                      decoration: BoxDecoration(
                        color: _successContainer,
                        shape: BoxShape.circle,
                        border: Border.all(
                          color: _successColor.withValues(alpha: 0.3),
                        ),
                      ),
                      child: Icon(
                        Icons.check_circle_rounded,
                        size: 24,
                        color: _successColor,
                      ),
                    ),
                    const SizedBox(width: 14),
                    Expanded(
                      child: Column(
                        crossAxisAlignment: CrossAxisAlignment.start,
                        children: [
                          Text(
                            'Adult content is blocked',
                            style: TextStyle(
                              fontFamily: 'Inter',
                              fontSize: 14,
                              fontWeight: FontWeight.w700,
                              color: _primaryText,
                            ),
                          ),
                          Text(
                            'Working in the background',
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
                  'What happens next?',
                  style: TextStyle(
                    fontFamily: 'Inter',
                    fontSize: 12.5,
                    fontWeight: FontWeight.w600,
                    color: _primaryText,
                  ),
                ),
                const SizedBox(height: 6),
                Text(
                  '• You can close this window. Blocking keeps working in the background.\n• Open Aegis from the desktop or Start menu to count your days and get help with an urge.\n• If you set a lock, it is already on.',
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
        ],
      ),
      primaryActionLabel: 'Finish & Close',
      onPrimaryAction: () {
        if (!widget.disableWindowManager) {
          windowManager.destroy();
        }
      },
    );
  }

  // ==========================================
  // FAILURE & ALTERNATIVE FRAMES (F01 - F09)
  // ==========================================

  // F01: Compatibility Issue
  Widget _buildFrameF01Compatibility() {
    return _buildFailureLayout(
      code: 'F01',
      title: 'Port 53 Binding Conflict Detected',
      description:
          'Another local DNS resolver or service (such as Acrylic DNS or Windows ICS) is currently bound to 127.0.0.1:53.',
      recommendation:
          'Stop conflicting DNS applications or allow AEGIS to automatically reassign local port bindings.',
      primaryLabel: 'Retry Port Check',
      onPrimary: () => _navigateTo(InstallerFrameId.i08WindowsAuthorization),
      secondaryLabel: 'Manual Setup Guide',
      onSecondary: () {},
    );
  }

  // F02: Permission Denied
  Widget _buildFrameF02PermissionDenied() {
    return _buildFailureLayout(
      code: 'F02',
      title: 'Administrator Authorization Was Denied',
      description:
          'The Windows User Account Control (UAC) prompt was declined. AEGIS cannot bind loopback DNS without administrative privileges.',
      recommendation:
          'Please relaunch the installer and approve the standard Windows UAC prompt to complete setup.',
      primaryLabel: 'Relaunch with UAC',
      onPrimary: _requestAdminElevation,
      secondaryLabel: 'Cancel Setup',
      onSecondary: () => _navigateTo(InstallerFrameId.i01Welcome),
    );
  }

  // F03: DNS Configuration Failure
  Widget _buildFrameF03DnsConfigFailure() {
    return _buildFailureLayout(
      code: 'F03',
      title: 'Filtering could not be turned on',
      description:
          _installError ??
          'Windows DNS settings could not be changed or confirmed.',
      recommendation:
          'Disconnect any VPN and use one network connection, then try again.',
      primaryLabel: 'Try again',
      onPrimary: _startLiveInstallation,
      secondaryLabel: 'Close setup',
      onSecondary: _closeSetup,
    );
  }

  // F04: Service Installation Failure
  Widget _buildFrameF04ServiceInstallFailure() {
    return _buildFailureLayout(
      code: 'F04',
      title: 'Setup could not finish',
      description:
          _installError ??
          'The Windows Service Control Manager could not register aegisd.exe service.',
      recommendation:
          'Setup removed the files it added where it could. Try again, or close setup and keep this message.',
      primaryLabel: 'Retry Installation',
      onPrimary: _startLiveInstallation,
      secondaryLabel: 'Close setup',
      onSecondary: _closeSetup,
    );
  }

  // F05: Commitment Activation Failure
  Widget _buildFrameF05CommitmentActivationFailure() {
    return _buildFailureLayout(
      code: 'F05',
      title: 'Commitment Guard Lockfile Initialization Error',
      description:
          'Could not write commitment_lock.json to %ProgramData%\\AEGIS due to an access lock.',
      recommendation:
          'Your category preferences have been preserved. You can re-attempt commitment initialization.',
      primaryLabel: 'Retry Commitment Lock',
      onPrimary: () => _navigateTo(InstallerFrameId.i06sSelfCommitmentReview),
      secondaryLabel: 'Change Commitment Option',
      onSecondary: () => _navigateTo(InstallerFrameId.i03ChooseCommitmentStyle),
    );
  }

  // F06: Partial Installation
  Widget _buildFrameF06PartialInstallation() {
    return _buildFailureLayout(
      code: 'F06',
      title: 'Partial Installation State Detected',
      description:
          'AEGIS service was successfully registered, but network adapter loopback binding could not be finalized.',
      recommendation:
          'Choose whether to complete the remaining network configuration or safely roll back changes.',
      primaryLabel: 'Complete Adapter Setup',
      onPrimary: () => _navigateTo(InstallerFrameId.i09Installing),
      secondaryLabel: 'Clean Rollback',
      onSecondary: () => _navigateTo(InstallerFrameId.i01Welcome),
    );
  }

  // F07: Restart Required
  Widget _buildFrameF07RestartRequired() {
    return _buildFailureLayout(
      code: 'F07',
      title: 'System Restart Required',
      description:
          'Windows network stack requires a restart to release previous socket bindings and activate loopback filtering.',
      recommendation:
          'Save your open work and restart your computer to finalize AEGIS protection.',
      primaryLabel: 'Restart PC Now',
      onPrimary: () {},
      secondaryLabel: 'Restart Later',
      onSecondary: () => _navigateTo(InstallerFrameId.i11Ready),
    );
  }

  // F08: Coverage Unverified
  Widget _buildFrameF08CoverageUnverified() {
    return _buildFailureLayout(
      code: 'F08',
      title: 'DNS Filtering Coverage Unverified',
      description:
          'The local DNS resolver is running, but initial synthetic domain verification queries timed out.',
      recommendation:
          'External network connectivity may be restricted. You can continue to completion and verify in your browser.',
      primaryLabel: 'Proceed to Ready',
      onPrimary: () => _navigateTo(InstallerFrameId.i11Ready),
      secondaryLabel: 'Run Verification Again',
      onSecondary: () => _navigateTo(InstallerFrameId.i10FinalChecks),
    );
  }

  // F09: Resume Interrupted Setup
  Widget _buildFrameF09ResumeInterruptedSetup() {
    return _buildFailureLayout(
      code: 'F09',
      title: 'An earlier Aegis installation needs attention',
      description:
          _installError ??
          'Setup found files or a service from an earlier Aegis installation.',
      recommendation:
          'An administrator needs to review the earlier installation, including any saved Commitment Guard, before running setup again.',
      primaryLabel: 'Close setup',
      onPrimary: _closeSetup,
    );
  }

  Widget _buildFrameF10AlreadyRunning() {
    return _buildFailureLayout(
      code: 'F10',
      title: 'Another Aegis installer is already running',
      description: 'Only one Aegis Setup window can install at a time.',
      recommendation:
          'Continue in the first Setup window. To use this copy, close the first window and open this installer again.',
      primaryLabel: 'Close this window',
      onPrimary: _closeSetup,
    );
  }

  void _closeSetup() {
    if (!widget.disableWindowManager) windowManager.destroy();
  }

  // --- Common Layout Template for Standard Frames ---
  Widget _buildStandardLayout({
    required String stepBadge,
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
          // Header Section
          Container(
            padding: const EdgeInsets.symmetric(horizontal: 8, vertical: 3),
            decoration: BoxDecoration(
              color: _surface3,
              borderRadius: BorderRadius.circular(6),
            ),
            child: Text(
              stepBadge,
              style: TextStyle(
                fontFamily: 'Inter',
                fontSize: 10,
                fontWeight: FontWeight.w700,
                color: _secondaryText,
                letterSpacing: 0.8,
              ),
            ),
          ),
          const SizedBox(height: 8),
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

          // Bottom Action Bar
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

  // --- Common Layout Template for Failure & Recovery Frames ---
  Widget _buildFailureLayout({
    required String code,
    required String title,
    required String description,
    required String recommendation,
    required String primaryLabel,
    required VoidCallback onPrimary,
    String? secondaryLabel,
    VoidCallback? onSecondary,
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
                      color: _secondaryText,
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
                  if (secondaryLabel != null)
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

  // --- UI Components ---
  Widget _buildInfoCard({
    required IconData icon,
    required String title,
    required String description,
  }) {
    return Container(
      padding: const EdgeInsets.all(16),
      decoration: BoxDecoration(
        color: _surface1,
        borderRadius: BorderRadius.circular(14),
        border: Border.all(color: _subtleBorder),
      ),
      child: Column(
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
          const SizedBox(height: 12),
          Text(
            title,
            style: TextStyle(
              fontFamily: 'Inter',
              fontSize: 13,
              fontWeight: FontWeight.w600,
              color: _primaryText,
            ),
          ),
          const SizedBox(height: 4),
          Text(
            description,
            style: TextStyle(
              fontFamily: 'Inter',
              fontSize: 12,
              height: 1.4,
              color: _secondaryText,
            ),
          ),
        ],
      ),
    );
  }

  Widget _buildCategoryTile({
    required String title,
    required String subtitle,
    required bool value,
    required ValueChanged<bool> onChanged,
  }) {
    return InkWell(
      onTap: () => onChanged(!value),
      borderRadius: BorderRadius.circular(12),
      child: Container(
        padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 12),
        decoration: BoxDecoration(
          color: value ? _surface1 : _surface2.withValues(alpha: 0.5),
          borderRadius: BorderRadius.circular(12),
          border: Border.all(color: value ? _strongBorder : _subtleBorder),
        ),
        child: Row(
          children: [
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
            const SizedBox(width: 12),
            Switch(
              value: value,
              onChanged: onChanged,
              activeThumbColor: _primaryText,
              activeTrackColor: _surface3,
              inactiveThumbColor: _tertiaryText,
              inactiveTrackColor: _surface2,
            ),
          ],
        ),
      ),
    );
  }

  Widget _buildCommitmentOptionCard({
    required String typeKey,
    required String title,
    required String badge,
    required String description,
    required IconData icon,
  }) {
    final isSelected = _selectedCommitmentType == typeKey;

    return InkWell(
      onTap: () => setState(() => _selectedCommitmentType = typeKey),
      borderRadius: BorderRadius.circular(14),
      child: AnimatedContainer(
        duration: const Duration(milliseconds: 160),
        padding: const EdgeInsets.all(16),
        height: 220,
        decoration: BoxDecoration(
          color: isSelected ? _surface1 : _surface2,
          borderRadius: BorderRadius.circular(14),
          border: Border.all(
            color: isSelected ? _primaryText : _subtleBorder,
            width: isSelected ? 1.5 : 1.0,
          ),
        ),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              mainAxisAlignment: MainAxisAlignment.spaceBetween,
              children: [
                Container(
                  width: 32,
                  height: 32,
                  decoration: BoxDecoration(
                    color: _surface3,
                    borderRadius: BorderRadius.circular(8),
                    border: Border.all(color: _subtleBorder),
                  ),
                  child: Icon(icon, size: 16, color: _primaryText),
                ),
                Container(
                  width: 20,
                  height: 20,
                  decoration: BoxDecoration(
                    shape: BoxShape.circle,
                    border: Border.all(
                      color: isSelected ? _primaryText : _strongBorder,
                      width: isSelected ? 2 : 1,
                    ),
                    color: isSelected ? _primaryText : Colors.transparent,
                  ),
                  child: isSelected
                      ? Icon(Icons.check, size: 12, color: _bgBase)
                      : null,
                ),
              ],
            ),
            const SizedBox(height: 12),
            Container(
              padding: const EdgeInsets.symmetric(horizontal: 6, vertical: 2),
              decoration: BoxDecoration(
                color: _surface3,
                borderRadius: BorderRadius.circular(4),
              ),
              child: Text(
                badge,
                style: TextStyle(
                  fontFamily: 'Inter',
                  fontSize: 9.5,
                  fontWeight: FontWeight.w700,
                  color: _tertiaryText,
                  letterSpacing: 0.5,
                ),
              ),
            ),
            const SizedBox(height: 6),
            Text(
              title,
              style: TextStyle(
                fontFamily: 'Inter',
                fontSize: 14,
                fontWeight: FontWeight.w700,
                color: _primaryText,
              ),
            ),
            const SizedBox(height: 6),
            Expanded(
              child: Text(
                description,
                style: TextStyle(
                  fontFamily: 'Inter',
                  fontSize: 11.5,
                  height: 1.4,
                  color: _secondaryText,
                ),
              ),
            ),
          ],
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
