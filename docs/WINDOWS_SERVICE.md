# Windows service setup, qualification and recovery

The SCM implementation and native pipe tests cross-compile. **They have not run on
Windows in this workspace.** Installation/ACL/token/account/recovery behavior must be
qualified on Windows 10/11 before deployment. Do not silently substitute LocalSystem,
a broad pipe ACL or an insecure endpoint if an environment rejects the setup.

## Prepare the binary (explicit elevated terminal)

Build both Windows binaries from the repository on Windows:

```powershell
go build -o bin/aegisd.exe ./cmd/aegisd
go build -o bin/aegisctl.exe ./cmd/aegisctl
```

Use a fresh protected directory; inspect any existing installation before replacing it.
Example explicit setup in an elevated PowerShell terminal:

```powershell
$install = Join-Path $env:ProgramFiles 'AEGIS'
New-Item -ItemType Directory -Path $install
icacls $install /inheritance:r
icacls $install /grant:r '*S-1-5-18:(OI)(CI)(F)' '*S-1-5-32-544:(OI)(CI)(F)' '*S-1-5-11:(OI)(CI)(RX)'
icacls $install /setowner '*S-1-5-32-544'
Copy-Item .\bin\aegisd.exe $install
Copy-Item .\bin\aegisctl.exe $install
icacls $install /setowner '*S-1-5-32-544' /T
Set-Location $install
```

The SID spelling avoids localized account names. Authenticated users have read/execute
only. Installation inspects executable and Program Files ancestors and refuses untrusted
writers, owners, reparse paths or unsupported ACL forms rather than silently correcting them.
These commands are setup instructions, not actions executed in this workspace.

## Install and operate

```powershell
.\aegisd.exe service install --upstream <your-explicit-numeric-IP:port>
.\aegisd.exe service start
.\aegisd.exe service status
.\aegisctl.exe --json health
.\aegisctl.exe --json status
.\aegisctl.exe --json capabilities
.\aegisctl.exe --json modules list
.\aegisctl.exe --json rules add phase2-test.example
.\aegisctl.exe --json rules test sub.phase2-test.example
.\aegisctl.exe --json rules remove phase2-test.example
.\aegisd.exe service stop
.\aegisd.exe service uninstall
```

Account: **NT SERVICE\AEGIS**, a Windows-managed dedicated virtual account. The installer
creates the service entry first so its SID can be resolved, provisions the canonical
ProgramData\AEGIS directory with private inheritable ACLs, initializes configuration only
when missing, and validates existing data. It never replaces an existing installation.
Failure after creating the new service entry attempts to remove only that new entry;
configuration remains for inspection/recovery. First initialization requires an explicit
numeric DNS upstream; an existing valid config is preserved and its upstream is used.

The service starts automatically with Windows, without the delayed-start wait, once the
DNS Client service is up. The Flutter window is separate and never starts by itself.
Installation does not start the service immediately. Runtime config is the KnownFolder ProgramData path, not current directory
or a user-supplied environment path. DNS listens on configured loopback (default5353)
without touching adapter DNS. Startup loads persisted valid policy, reserves the pipe,
starts DNS/control hosting, then reports RUNNING. The Flutter process is unnecessary.

A standard interactive terminal can run status/health/capabilities/modules/DNS/SafeSearch
status. Private rules/config and mutations require an enabled administrator group and
an elevated token. Group membership alone does not suffice. Do not elevate the whole UI.

## Native qualification

From Windows, first run:

```powershell
go test ./... -v
go test -race ./...
go test ./transport/local ./bridge/windows/service -v
```

Native pipe tests use the real kernel pipe/DACL/token impersonation, reject a competing
server name, compare effective token permissions and reject anonymous SQOS. Service tests
check startup failure never reports Running and reject a user-controlled executable.
These foreground tests do not substitute for an actual SCM lifecycle test.

Run the following manual checks after explicit install:

1. Standard user and unelevated administrator: health/status connect; rules add/config
   access fails PERMISSION_REQUIRED. Verify no persisted/running change occurred.
2. Elevated administrator: add/remove a reserved test domain; verify rules.test and a real
   DNS request to loopback port5353 (e.g. `nslookup -port=5353 phase2-test.example 127.0.0.1`).
3. Close CLI/frontend processes; service and DNS remain alive.
4. Stop/start service; custom rule and version persist. Repeat multiple times.
5. Malformed/oversized frames and disconnects cannot crash or mutate the service.
6. Confirm account, directory/file DACLs, enabled/elevated token checks, pipe-instance rights,
   remote client rejection, service DACL read/manage separation and SCM PID verification.
7. Reserve the pipe from an untrusted process before startup: service must fail startup;
   clients must not send payloads to the fake server. Do not terminate unknown processes
   automatically. Perform this only in a disposable test environment.
8. Crash service during an update: locks must release; load either prior or committed valid
   config. Check that each crash is followed by a restart after 60s.
9. Temporarily invalid config prevents startup without resetting data. Restore the backed-up
   valid config and restart. Uninstall never deletes config.

Use `scripts/windows-check.ps1` for read/write role, restart and basic process measurement
checks. It assumes an installed service; its mutation/restart flags are explicit.
Enterprise logon policies, virtual-account behavior, native impersonation restoration and
power-loss durability remain target-platform qualification tasks.

## Recovery

`aegisd service status` reports installed/stopped/pending/running state and SCM exit codes.
Service-specific codes: 1 startup, 2 control-host failure, 3 shutdown failure. For further
OS diagnostics inspect Windows Event Viewer/SCM events. Never add an insecure pipe fallback.

Stop the service before offline config maintenance. `aegisctl --offline --config
"C:\ProgramData\AEGIS\config.json" config validate` validates disk data. A control host's
runtime lease makes offline writes fail while active. OS locks release on process exit;
leftover lock/runtime files are not automatically errors. Inspect/remove orphan random
`.tmp` files only after stopping writers, preserving valid config and backups.

Stop failure times out after15s and prevents uninstall. Uninstall removes only the SCM
registration after verified stop, not private configuration. A failed install/recovery
never needs adapter DNS rollback because this phase makes no adapter changes.

## Phase3 account and restoration extension

Default installation retains the virtual account above. Explicit --system-dns-capable selects
LocalSystem only for experimental native DNS configuration; no existing installation is
silently upgraded and no install activates adapters. See WINDOWS_DNS_ENFORCEMENT.md for
supported scope and consent. Recover owned DNS before uninstall; an unresolved journal blocks
uninstall. Stop/SCM StopPending now permits90s for safe recovery; management waits up to95s.
Independent emergency command: `aegisd service recover-network --yes` after stopping the
service. Trust configuration uses config set-intelligence-trust while the host is stopped.
Native qualification remains incomplete.

Phase5 adds SCM startup/shutdown checkpoint reporting. Reporting finishes before RUNNING or
service exit. Startup journal recovery has a60s budget. A missing config file under the
validated canonical protected parent can reach journal recovery before configuration loading
fails; existing files must still pass ACL checks. This is implemented, not native-qualified.
See WINDOWS_ACCEPTANCE.md for controlled lifecycle/crash/reboot tests and exact evidence gates.

While the Commitment Guard is locked the service does not accept SCM Stop (`sc stop` and
services.msc report that the control is not valid). Shutdown is accepted, and an authorized
uninstall permits one stop.
