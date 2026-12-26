# Platform support — Phase4B

| Capability | Linux workspace | Windows10/11 amd64 | macOS arm64 |
|---|---|---|---|
| Core/config/custom DNS | Tests/race/compiled UDP+TCP smoke passed | Cross-built | Cross-built |
| Compact dataset/signatures/recovery | Real supplied reader + signed synthetic fixture tests passed | Cross-built; native filesystem unverified | Cross-built |
| Category policy/CNAME/DNS swaps | Tests/race passed | Included | Included |
| Framed IPC/authorization policy | Portable simulated-identity tests passed | Pipe/token/DACL native UNVERIFIED | Native UDS UNVERIFIED |
| Native control transport | Existing socket test skipped EPERM | Implemented; UNVERIFIED | Cross-built only |
| Background service | Not implemented | SCM implemented; native qualification incomplete | Not implemented |
| DNS transactions/recovery | Model tests passed; native operations UNSUPPORTED | Conservative implementation; native UNVERIFIED | UNSUPPORTED |
| Production GitHub downloads | Trust absent, fail closed; mock HTTP tests passed | Same requirement | Same requirement |
| Google/Bing exact-host DNS mappings | UDP/TCP A/AAAA tests/race/smoke passed; browser UNVERIFIED | Cross-built; native/browser UNVERIFIED | Cross-built; native/browser UNVERIFIED |
| Image/text/video/app enforcement | UNAVAILABLE | UNAVAILABLE | UNAVAILABLE |

Cloud repository/public key/production release were not supplied. No native Windows settings,
service or pipe were exercised here. No native RAM/CPU/startup/shutdown/pipe latency or Windows
power-loss claim. CI is provided, not remotely run here. Android/iOS/ChromeOS hosts are deferred.
See WINDOWS_DNS_ENFORCEMENT.md for the intentionally narrow adapter/resolver scope. Successful
DNS settings do not guarantee every browser uses them; system-wide-enforced remains false.

Phase4B cache/protocol/provider-state tests and race checks pass on Linux. Builds pass for
Windows/Linux/macOS amd64 and arm64; this does not extend the native support claim. The
read-only Windows SafeSearch/resource capture harness is supplied but NOT EXECUTED here.
Browser results can be operator-recorded only; no automatic browser verification is claimed.
Private RAM/CPU and actual cloud deployment trust remain pending.

Phase 5 retains the existing Windows-only Bridge scope. Read WINDOWS_ACCEPTANCE.md before
native testing. The disposable-VM DNS script now additionally requires
`-AllowNetworkChanges -RecoveryPlan <machine-specific-plan.json>`. VM recognition and
operator recovery attestation are safeguards, not a hypervisor snapshot verification API.
Native PowerShell execution, Windows lifecycle/token/network behavior and browser results
must be captured on supported Windows systems; portable tests cannot satisfy those gates.
