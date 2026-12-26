# Network recovery

Protection favors recoverable connectivity. Keep ProgramData\AEGIS\network\transaction.json;
it contains the only authoritative original/applied DNS snapshot. Do not globally reset DNS
or delete configuration to work around a failure.

1. If the service is responsive, elevated CLI: `aegisctl --yes network recover`. While the
   Commitment Guard is locked this is accepted only when the Windows DNS path fails a live
   verification; a working install answers `POLICY_LOCKED`.
2. If unavailable, stop the service, then elevated `aegisd service recover-network --yes`.
   This acquires the same runtime lease, validates the canonical protected directory and
   reads only the recovery journal; it does not require valid policy configuration or UI.
3. Inspect reported conflicts. Restore only settings still matching AEGIS's applied loopback
   configuration. Missing adapters and external/user/VPN changes are preserved. Resolve these
   deliberately using the saved journal and Windows network administration tools.
4. Repair corrupt configuration/journal from a trusted backup. Corruption fails closed; no
   guessed DNS servers or blind DHCP reset occurs. Retry and verify ordinary DNS resolution.

Startup under the runtime lease restores interrupted/active transactions **before loading
policy configuration**, and begins unattached. A user must explicitly reactivate; restart does
not silently reapply adapter changes. Ordinary shutdown restores before stopping production
listeners. Uninstall refuses unresolved restoration state and preserves all user configuration.
The independent `recover-network` command bypasses voluntary Commitment Guard delays but still
requires native admin privileges and explicit consent. It needs the service stopped, and a locked
service does not accept a stop request. If a locked service misreports a broken path as working,
disable the `AEGIS` service's startup, reboot, then run `aegisd service recover-network --yes`.

If activation was allowed to resume after a restart, the same permission covers a
temporary fault such as a VPN connecting: owned DNS is restored, then reapplied only
when the adapters and DNS lists match the approved ones exactly. Deactivation or
recovery withdraws the permission. While the Guard is locked, recovery is refused
when no DNS settings are changed.

The same permission also covers Proton VPN. While it is connected, its firewall blocks
loopback DNS and one name resolution (NRPT) rule sends every lookup to its server. Aegis
then releases the adapters, listens on this PC's own tunnel address (that peer only), points
the rule at it, and forwards allowed lookups to the VPN's server. `network/tunnel.json` is
written before the change. The rule is compared before each write, so an external change is
kept, and the VPN deletes the rule itself on disconnect. Stop, recovery, uninstall and the
next service start put the original value back. If the service dies while the VPN is
connected, lookups fail until SCM restarts it. If the VPN holds its rule without a tunnel, as
a kill switch does, the original value is put back and Aegis waits (`DNS_RESUME_VPN_DISCONNECTED`).

For any other VPN that carries the default route and sets IPv4 DNS on its adapter, Aegis adds
one NRPT rule of its own and changes nothing of the VPN's. It first checks that the VPN's
firewall lets this PC reach a listener on the tunnel address, then on 127.0.0.1; only then is
the rule added, and it is kept only if the Windows path is proven. The rule is recorded first,
is recognized by its comment, and is deleted on disconnect, stop, recovery, uninstall and the
next start. VPNs whose firewall blocks all port 53 traffic except to their own server (the
WireGuard app with a full tunnel does) cannot be filtered this way: filtering pauses with
`DNS_RESUME_VPN_FAILED`. Organization-managed DNS and any foreign rule are left alone.

Crash recovery cannot run inside a dead process. SCM restarts a crashed service after
60s, every time. During that interval a machine may have broken DNS; if restart fails,
manual elevated recovery is required. There is no independent watchdog with a guaranteed
recovery deadline. Reboot, power loss, command failures, changed adapters and external DNS
changes require native VM tests; Windows directory durability is not guaranteed by this code.
Conflict recovery tries every owned family and preserves unresolved journal state. It never
overwrites a newer external configuration or claims successful restoration on failure.
