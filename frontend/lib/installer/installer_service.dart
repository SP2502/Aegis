import 'dart:async';
import 'dart:convert';
import 'dart:ffi';
import 'dart:io';

class CommitmentLockData {
  const CommitmentLockData({
    required this.lockType,
    required this.armed,
    required this.armedAt,
    required this.cooldownHours,
    required this.pinHash,
    required this.unlockRequested,
    required this.unlockReadyAt,
    this.statementOfIntent = '',
    this.partnerNickname = '',
    this.recoveryPolicy = '',
    this.approvalState = '',
    this.recoveryState = '',
    this.recoveryAt = '',
  });

  final String
  lockType; // 'SELF_COMMITMENT' (or 'COOLDOWN'), 'PARTNER_PIN', or 'NONE'
  final bool armed;
  final String armedAt;
  final int cooldownHours;
  final String pinHash;
  final bool unlockRequested;
  final String unlockReadyAt;
  final String statementOfIntent;
  final String partnerNickname;
  final String recoveryPolicy;

  /// The service's own verdict on a pending request: WAITING, READY or
  /// UNAVAILABLE. Preferred over comparing times with this PC's clock.
  final String approvalState;

  /// The 7-day way out of a partner lock: '', WAITING or READY.
  final String recoveryState;
  final String recoveryAt;

  bool get isWaiting =>
      unlockRequested &&
      (approvalState.isEmpty ? !isCooldownExpired : approvalState == 'WAITING');

  bool get isPartnerPin =>
      lockType == 'PARTNER_PIN' || lockType == 'PARTNER_ASSISTED';
  bool get isCooldown =>
      lockType == 'COOLDOWN' || lockType == 'SELF_COMMITMENT';
  bool get isNoCommitment =>
      lockType == 'NONE' || lockType == 'NO_COMMITMENT' || !armed;

  Duration get remainingCooldown {
    if (!unlockRequested || unlockReadyAt.isEmpty) {
      return Duration(hours: cooldownHours);
    }
    final ready = DateTime.tryParse(unlockReadyAt)?.toUtc();
    if (ready == null) return Duration(hours: cooldownHours);
    final now = DateTime.now().toUtc();
    final diff = ready.difference(now);
    return diff.isNegative ? Duration.zero : diff;
  }

  bool get isCooldownExpired {
    final ready = DateTime.tryParse(unlockReadyAt);
    return unlockRequested && ready != null && !DateTime.now().isBefore(ready);
  }

  bool get approvalAvailable {
    if (approvalState.isNotEmpty) return approvalState == 'READY';
    final ready = DateTime.tryParse(unlockReadyAt);
    if (!unlockRequested || ready == null) return false;
    final now = DateTime.now();
    return !now.isBefore(ready) &&
        now.isBefore(ready.add(const Duration(minutes: 30)));
  }

  factory CommitmentLockData.fromJson(Map<String, dynamic> json) {
    return CommitmentLockData(
      lockType: json['lock_type'] as String? ?? 'SELF_COMMITMENT',
      armed: json['armed'] as bool? ?? false,
      armedAt: json['armed_at'] as String? ?? '',
      cooldownHours: json['cooldown_hours'] as int? ?? 2,
      pinHash: json['pin_hash'] as String? ?? '',
      unlockRequested: json['unlock_requested'] as bool? ?? false,
      unlockReadyAt: json['unlock_ready_at'] as String? ?? '',
      statementOfIntent: json['statement_of_intent'] as String? ?? '',
      partnerNickname: json['partner_nickname'] as String? ?? '',
      recoveryPolicy: json['recovery_policy'] as String? ?? '',
    );
  }

  Map<String, dynamic> toJson() => {
    'lock_type': lockType,
    'armed': armed,
    'armed_at': armedAt,
    'cooldown_hours': cooldownHours,
    'pin_hash': pinHash,
    'unlock_requested': unlockRequested,
    'unlock_ready_at': unlockReadyAt,
    'statement_of_intent': statementOfIntent,
    'partner_nickname': partnerNickname,
    'recovery_policy': recoveryPolicy,
  };
}

class InstallerService {
  /// A full path, so a file planted beside the installer is never run instead.
  static const _powershell =
      r'C:\Windows\System32\WindowsPowerShell\v1.0\powershell.exe';

  static const String defaultInstallDir = r'C:\Program Files\AEGIS';
  static const String defaultDataDir = r'C:\ProgramData\AEGIS';

  static String? existingInstallationMessage() {
    if (!Platform.isWindows) return null;
    if (File('$defaultDataDir\\commitment_lock.json').existsSync()) {
      return 'Setup found legacy Commitment Guard data from an earlier Aegis installation.';
    }
    if (Directory(defaultInstallDir).existsSync()) {
      return 'Setup found an existing Aegis installation folder.';
    }
    return null;
  }

  /// Check if the current process has Windows Administrator privileges.
  static Future<bool> isAdministrator() async {
    if (!Platform.isWindows) return true;
    try {
      return DynamicLibrary.open(
            'shell32.dll',
          ).lookupFunction<Int32 Function(), int Function()>(
            'IsUserAnAdmin',
          )() !=
          0;
    } catch (_) {
      return false;
    }
  }

  /// Request elevated restart of the current executable. The arguments are
  /// fixed switches, so they need no quoting.
  static Future<void> relaunchAsAdmin([
    List<String> additionalArgs = const [],
  ]) async {
    if (!Platform.isWindows) return;
    if (!_shellRunAs(Platform.resolvedExecutable, additionalArgs.join(' '))) {
      throw StateError('Windows administrator approval was unavailable.');
    }
    exit(0);
  }

  static bool _shellRunAs(String file, String parameters) {
    final ole32 = DynamicLibrary.open('ole32.dll');
    final allocate = ole32
        .lookupFunction<
          Pointer<Uint16> Function(IntPtr),
          Pointer<Uint16> Function(int)
        >('CoTaskMemAlloc');
    final release = ole32
        .lookupFunction<
          Void Function(Pointer<Uint16>),
          void Function(Pointer<Uint16>)
        >('CoTaskMemFree');
    final execute = DynamicLibrary.open('shell32.dll')
        .lookupFunction<
          IntPtr Function(
            IntPtr,
            Pointer<Uint16>,
            Pointer<Uint16>,
            Pointer<Uint16>,
            Pointer<Uint16>,
            Int32,
          ),
          int Function(
            int,
            Pointer<Uint16>,
            Pointer<Uint16>,
            Pointer<Uint16>,
            Pointer<Uint16>,
            int,
          )
        >('ShellExecuteW');
    final owned = <Pointer<Uint16>>[];
    Pointer<Uint16> wide(String value) {
      final units = value.codeUnits;
      final memory = allocate((units.length + 1) * 2);
      if (memory == nullptr) throw StateError('Out of memory.');
      owned.add(memory);
      memory.asTypedList(units.length + 1)
        ..setAll(0, units)
        ..[units.length] = 0;
      return memory;
    }

    try {
      // ShellExecute reports success as a value above 32.
      return execute(
            0,
            wide('runas'),
            wide(file),
            wide(parameters),
            nullptr,
            1,
          ) >
          32;
    } finally {
      owned.forEach(release);
    }
  }

  /// Resolve the script from the package or the protected installation.
  static File? findScript(String scriptName) {
    final root = scriptName == 'uninstall_helper.ps1'
        ? defaultInstallDir
        : File(Platform.resolvedExecutable).parent.path;
    final script = File('$root\\scripts\\$scriptName');
    return script.existsSync() ? script : null;
  }

  static Future<CommitmentLockData?> readCommitmentLock() async {
    try {
      final status = await _guardCommand(['status']);
      final locked = status['locked'];
      if (locked is! bool) return null;
      final hours = status['cooldown_hours'] as int? ?? 0;
      final mode = status['partner_managed'] == true
          ? 'PARTNER_PIN'
          : hours > 0
          ? 'SELF_COMMITMENT'
          : locked
          ? 'RESTRICTED'
          : 'NONE';
      return CommitmentLockData(
        lockType: mode,
        armed: locked,
        armedAt: '',
        cooldownHours: hours,
        pinHash: '',
        unlockRequested: status['pending_action'] == 'UNINSTALL',
        unlockReadyAt: status['ready_at'] as String? ?? '',
        approvalState: status['approval_state'] as String? ?? '',
        recoveryState: status['recovery_state'] as String? ?? '',
        recoveryAt: status['recovery_at'] as String? ?? '',
      );
    } catch (_) {
      return null;
    }
  }

  static Future<void> approvePartnerRemoval(String passphrase) async {
    await _guardCommand(['approve', 'uninstall'], secret: passphrase);
  }

  static Future<CommitmentLockData?> startPartnerRecovery() async {
    await _guardCommand(['recover']);
    return readCommitmentLock();
  }

  static Future<CommitmentLockData?> endPartnerLock() async {
    await _guardCommand(['turn-off']);
    return readCommitmentLock();
  }

  static Future<CommitmentLockData?> requestUnlockCooldown() async {
    await _guardCommand(['request', 'uninstall']);
    return readCommitmentLock();
  }

  static Future<void> cancelRemovalApproval() async {
    await _guardCommand(['cancel']);
  }

  static Future<Map<String, dynamic>> _guardCommand(
    List<String> args, {
    String? secret,
  }) async {
    final process = await Process.start('$defaultInstallDir\\aegisctl.exe', [
      '--json',
      'commitment',
      ...args,
    ]);
    final output = process.stdout.transform(utf8.decoder).join();
    final errors = process.stderr.transform(utf8.decoder).join();
    process.stdin.encoding = utf8;
    if (secret != null) process.stdin.writeln(secret);
    await process.stdin.close();
    final code = await process.exitCode;
    final reply = jsonDecode(await output) as Map<String, dynamic>;
    await errors;
    if (code != 0 || reply['success'] != true) {
      final error = reply['error'] as Map<String, dynamic>?;
      throw StateError(error?['message'] as String? ?? 'Guard request failed.');
    }
    return reply['result'] as Map<String, dynamic>;
  }

  /// Whether setup stopped at Windows DNS rather than at the service itself.
  static bool isNetworkFailure(String error) =>
      RegExp(r'NETWORK_|DNS_|ROLLBACK_FAILED|network activate').hasMatch(error);

  /// Executes the full installation pipeline and yields progress percentage & status messages.
  static Stream<Map<String, dynamic>> runInstall({
    required String commitmentType,
    int cooldownHours = 2,
    String partnerPin = '',
    List<String> categories = const [
      'adult',
      'malware',
      'phishing',
      'gambling',
    ],
    String installDir = defaultInstallDir,
    String dataDir = defaultDataDir,
  }) async* {
    yield {
      'percent': 5,
      'message': 'Initializing elevated setup environment...',
    };

    final script = findScript('install_helper.ps1');
    if (script == null) {
      yield {'error': 'Could not locate install_helper.ps1 deployment engine.'};
      return;
    }

    final payloadDir = File(Platform.resolvedExecutable).parent.path;
    final args = [
      '-NoProfile',
      '-ExecutionPolicy',
      'Bypass',
      '-File',
      script.path,
      '-InstallDir',
      installDir,
      '-DataDir',
      dataDir,
      '-PayloadDir',
      payloadDir,
      '-CommitmentType',
      commitmentType,
      '-CooldownHours',
      '$cooldownHours',
      '-Categories',
      categories.join(','),
    ];

    try {
      final process = await Process.start(_powershell, args);
      final errors = process.stderr.transform(utf8.decoder).join();
      process.stdin.encoding = utf8;
      if (commitmentType == 'PARTNER_PIN') process.stdin.writeln(partnerPin);
      await process.stdin.close();
      final lines = process.stdout
          .transform(utf8.decoder)
          .transform(const LineSplitter());

      await for (final line in lines) {
        if (line.startsWith('PROGRESS:')) {
          final parts = line.split(':');
          if (parts.length >= 3) {
            final pct = int.tryParse(parts[1].trim()) ?? 50;
            final msg = parts.sublist(2).join(':').trim();
            yield {'percent': pct, 'message': msg};
          }
        }
      }

      final exitCode = await process.exitCode;
      final err = await errors;
      if (exitCode == 0) {
        yield {
          'percent': 100,
          'message': 'Setup verified the active Windows DNS path.',
          'verified': true,
        };
      } else if (exitCode == 23) {
        yield {'code': 'EXISTING_INSTALLATION', 'error': err.trim()};
      } else {
        yield {
          if (isNetworkFailure(err)) 'code': 'NETWORK',
          'error': 'Installation failed (Exit code $exitCode): $err',
        };
      }
    } catch (e) {
      yield {'error': 'Execution error: $e'};
    }
  }

  /// Executes the full uninstallation pipeline and yields progress updates.
  static Stream<Map<String, dynamic>> runUninstall({
    String installDir = defaultInstallDir,
    String dataDir = defaultDataDir,
    bool keepSettings = false,
  }) async* {
    yield {
      'percent': 5,
      'message': 'Verifying uninstallation authorization...',
    };

    final script = findScript('uninstall_helper.ps1');
    if (script == null) {
      yield {'error': 'Could not locate uninstall_helper.ps1 removal engine.'};
      return;
    }

    final args = [
      '-NoProfile',
      '-ExecutionPolicy',
      'Bypass',
      '-File',
      script.path,
      '-InstallDir',
      installDir,
      '-DataDir',
      dataDir,
      if (keepSettings) '-KeepSettings',
    ];

    try {
      final process = await Process.start(_powershell, args);
      final errors = process.stderr.transform(utf8.decoder).join();
      final lines = process.stdout
          .transform(utf8.decoder)
          .transform(const LineSplitter());

      var restartRequired = false;
      await for (final line in lines) {
        if (line == 'RESTART_REQUIRED') restartRequired = true;
        if (line.startsWith('PROGRESS:')) {
          final parts = line.split(':');
          if (parts.length >= 3) {
            final pct = int.tryParse(parts[1].trim()) ?? 50;
            final msg = parts.sublist(2).join(':').trim();
            yield {'percent': pct, 'message': msg};
          }
        }
      }

      final exitCode = await process.exitCode;
      final err = await errors;
      if (exitCode == 0) {
        yield {
          'percent': 100,
          'message': 'AEGIS service removed and owned DNS settings restored.',
          'restart_required': restartRequired,
        };
      } else {
        yield {'error': 'Uninstallation failed (Exit code $exitCode): $err'};
      }
    } catch (e) {
      yield {'error': 'Execution error: $e'};
    }
  }
}
