# Real-PC test sheet

Use only your own non-critical PC, with a backup and the [recovery guide](RECOVERY.md) saved
offline. Never a work or school computer. Start with short locks. Every case is "Not tested"
until someone has run it on a real PC.

## Cases

1. Clean installation — The exact published Setup.exe installs successfully and the service and UI operate correctly.
2. Explicit consent — Declining protection activation leaves DNS and networking settings unchanged.
3. Normal internet access — Legitimate websites and ordinary applications continue working after protection is enabled.
4. Content filtering — Known safe filtering-test domains are blocked and supported SafeSearch enforcement works.
5. Full restart — Protection and internet connectivity behave correctly after restarting Windows.
6. Sleep and resume — Internet access and protection recover correctly after sleep or hibernation.
7. Network switching — Switching between Wi-Fi networks, Ethernet or a mobile hotspot causes no persistent connectivity failure.
8. Captive portals — Test connection to a network requiring a browser-based login.
9. VPN compatibility — VPN behaviour matches documented limitations without permanently breaking connectivity.
10. Timed commitment lock — Normal configuration and removal restrictions work during a short lock; expiry works as documented.
11. Partner commitment lock — Authorized unlocking works and the documented seven-day recovery mechanism operates correctly.
12. Technical failure recovery — The device owner can safely recover normal system operation after a simulated application or networking failure.
13. Manual update — An unlocked v1.0.0 installation upgrades to v1.0.1 correctly; locked updates follow documented restrictions.
14. Uninstallation — Normal authorized removal restores the original networking configuration and removes application-owned components.
15. Privacy and diagnostics — No prohibited telemetry or control interface is observed; exported diagnostics contain no private domains, names or recovery information.

## Rules for testing 1.0.2

- Case 1: use the exact candidate installer and record its SHA-256; do not require it to be publicly released first.
- Cases 2/14: record original DNS configuration and verify consent cancellation and restoration for relevant adapters.
- Case 3: include a harmless simulated false positive for an essential resource while locked. Require a safe, prompt remediation path; no real medical or other urgent resource should be put at risk.
- Case 11: record a real elapsed seven-day recovery test on a non-critical device; do not count accelerated unit tests as equivalent. Document administrator requirement.
- Case 12: separately verify dead-service connectivity recovery and damaged-install recovery under a lock. The test remains failed/blocked if the recovery route is unsupported or unverified. Do not attempt fault injection without a known independent recovery plan.
- Case 13: verify upgrades from both published versions to 1.0.2 when unlocked; confirm locked update policy without forcing an upgrade.
- Case 15: inspect the four reported fixes via targeted regression tests (permission checks, DNS robustness, extension normalization, CSV escaping). These are additional release-specific regression evidence, not substitutes for physical validation. Verify privacy by code/config review and appropriate controlled observation; absence of observed traffic alone is not proof.

### Test record template (copy per device and candidate)

- Version / commit / installer SHA-256:
- Windows 11 edition/build and architecture:
- Physical device or VM:
- Network types (no identifying SSIDs or IPs required):
- Tester pseudonym (optional):
- Date / test environment:

| Case | Result (Pass / Fail / Blocked / Not tested / N/A with reason) | Evidence / issue ID (redacted) |
|---|---|---|
| 1 | Not tested | |
| 2 | Not tested | |
| 3 | Not tested | |
| 4 | Not tested | |
| 5 | Not tested | |
| 6 | Not tested | |
| 7 | Not tested | |
| 8 | Not tested | |
| 9 | Not tested | |
| 10 | Not tested | |
| 11 | Not tested | |
| 12 | Not tested | |
| 13 | Not tested | |
| 14 | Not tested | |
| 15 | Not tested | |

No critical case may be waived as N/A for a feature that is advertised or enabled. An individual network-specific case may be N/A on one device if covered elsewhere. The physical owner gate requires the core install, consent, connectivity, restart, short-lock, recovery and removal tests to pass on a real PC before external installer recruitment. A supported recovery plan is required before fault injection. Stable release requires second-device critical coverage, all applicable cases covered, actual elapsed seven-day recovery verified if offered, and zero unresolved critical defects. Ten satisfied independent testers are a separate broad-promotion gate, not a safety certification.

## Correct public wording

In a controlled Windows Server 2025 environment, Aegis refused all 24 tested attempts to switch off or remove it while locked. Physical Windows 11 validation is pending. These results do not demonstrate that Aegis is impossible to bypass or independently security-audited.

