# Windows DNS enforcement — experimental, native UNVERIFIED

No adapter settings were modified during implementation. All Windows networking code is
cross-built only here. Use disposable Windows10/11 VMs for qualification before production
use. Existing Phase2 ACL, identity, SCM and virtual-account tests also remain mandatory.

## Initial supported scope

Active physical Ethernet/Wi-Fi adapters in a locally managed environment can use
multiple IPv4 and IPv6 resolvers. Participating adapters must agree on the ordered
resolver list for each address family. The loopback listeners share an upstream
pool, with IPv4 entries followed by IPv6 entries. A mixed list can include the
standard loopback address together with a non-loopback resolver in the same
family. Aegis skips loopback when forwarding and requires an exclusive UDP/TCP
bind after activation consent before writing adapter settings. It backs up and
restores the entire original list. Occupied listeners, other loopback addresses,
loopback-only lists, scoped or link-local IPv6 resolvers, split DNS,
virtual/tunnel/VPN interfaces, domain/recognized MDM policies, NRPT and
unverified DNS-source overrides are rejected.
Automatic IPv6 mode with no resolver is backed up and restored. This is deliberately narrower
than all Windows machines. Different providers, adapter conditions or missing permissions
must produce conflicts rather than broad overwrite.

Discovery uses fixed, bounded PowerShell commands: Get-NetAdapter, Get-DnsClientServerAddress,
CIM domain membership, known policy locations and registry static/automatic source evidence.
Modification selects one verified interface GUID/index and one address-family CIM object,
then calls Set-DnsClientServerAddress or ResetServerAddresses. Values arrive as JSON stdin,
never interpolated code; executable is fixed System32 PowerShell, NoProfile/NonInteractive.
Profiles/unrecognized configurations fail closed. Source reference:
https://learn.microsoft.com/en-us/powershell/module/dnsclient/set-dnsclientserveraddress

## Service installation and explicit consent

The default service remains `NT SERVICE\AEGIS`; it cannot modify DNS. For experimental
network qualification only, explicitly install from protected Program Files as an elevated
administrator using **--system-dns-capable**. This selects LocalSystem because the chosen
DNS configuration mechanism requires administrator-level native access. It is a materially
larger privilege boundary and needs native security review; it is not an automatic upgrade
of an existing virtual-account service. Existing install conflicts are never overwritten.

```powershell
.\aegisd.exe service install --system-dns-capable --upstream <existing-numeric-resolver:port>
.\aegisd.exe service start
.\aegisctl.exe network adapters
.\aegisctl.exe network check
.\aegisctl.exe --yes network activate
.\aegisctl.exe network verify
.\aegisctl.exe network status
.\aegisctl.exe --yes network deactivate
```

Use `aegisctl --yes network activate --resume-on-restart` to authorize automatic
reattachment. Setup requests this option when it configures Windows DNS. Service
shutdown still restores DNS before closing the listeners. On startup Aegis
reattaches only when the previously approved adapter GUIDs and families, DNS
modes, and resolver addresses match. Explicit deactivation or recovery clears
that authorization. If reattachment fails, the dashboard reports degraded
coverage. This behavior still requires native reboot qualification.

Install alone does not start protection or alter adapters. The service's development
listener remains available; production creates127.0.0.1:53 and[::1]:53 with the same DNS
implementation/Core during preparation, or after consent if the existing adapter
lists contain loopback. Both UDP/TCP binds and root NS forwarding
probes must succeed. Production upstreams come from the inspected existing adapters;
no third-party resolver is silently introduced. Loopback/port conflicts are rejected.

Preparation records original modes, ordered addresses, applied loopback addresses,
interface identity, timestamp, primary upstream and random transaction ID in a durable
journal before mutation. Windows journal replacement requests MoveFileEx write-through; this still requires native power-loss tests. No DNS setting changes occur in prepare. Activate requires an
unexpired prepared transaction, explicit consent, elevated authenticated administrator,
privileged service identity and unchanged network configuration. Changes are re-read and
all four loopback transport probes plus a default Windows DNS-client root NS lookup verified. A failed apply/verify uses an independent
bounded rollback context. Clear-DnsClientCache follows each native setting change.

Status reports system_dns_configured and last_verified_at separately. Successful attachment
is PARTIAL and system_wide_enforced remains false: endpoint/Windows DNS-client root verification plus adapter settings does not prove every browser uses that path. Dataset availability is separate.
Native interface notifications reverify active attachment; new adapters are never auto-attached.
A stopped production listener triggers owned-state recovery. External DNS-only changes may
require explicit network.verify; comprehensive DNS/DoH/VPN monitoring is not implemented.

## Qualification

```powershell
go test ./transport/local ./bridge/windows/service ./bridge/networking -v
.\scripts\windows-dns-check.ps1 -DisposableVM
```

The latter changes DNS and requires the explicit experimental service setup. Also test
standard/filtered/elevated administrator roles, port53 collision, hardware changes, disconnected
adapters, static/automatic modes, conflicts, partial native apply failure, killed service/reboot,
corrupt configuration and journal, failed startup, uninstall recovery, and power interruption.
The script does not verify that a machine is disposable; operator responsibility is required.
Mock tests verify transaction logic but not Windows commands/source detection or restoration.

Known bypasses: browser/application DoH, proxies, VPNs, private resolvers, direct IPs and cached
answers. No HTTPS interception, certificates, drivers or stealth persistence. Adapter DNS does
not enforce mandatory SafeSearch; provider enforcement remains Phase4.

Windows-client probe reference: https://learn.microsoft.com/en-us/powershell/module/dnsclient/resolve-dnsname

Phase5: see WINDOWS_ACCEPTANCE.md for required VM checks, recovery-plan schema, scoped
system-path evidence and separate crash/reboot qualification.
