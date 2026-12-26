# SafeSearch qualification — evidence layers

Portable Phase4B tests establish local resolver behavior. They do not prove native adapter
attachment, browser DNS routing or provider content filtering. No browser settings are read
or changed automatically by this backend. ENFORCED is never emitted by DNS-only probes.

| Fact | Available evidence | Remaining check |
|---|---|---|
| Configuration/policy | CAS persistence, selected providers, P01 parent, precedence tests | Native restart and role checks |
| Local DNS mapping | Real fixture UDP/TCP A/AAAA, EDNS, TTL/negative/cache tests | Real provider resolution on Windows |
| Windows system path | Bridge journal/verification code; model tests/cross-build | Disposable Windows10/11 activation and restoration |
| Browser DNS path | No automated detector; known bypass limitations | Browser-specific controlled testing |
| Provider filtering | Official documented mapping mechanism | Settings-page lock and filtering behavior |
| Signed dataset trust | Signature/hash/compatibility/offline fixture tests | Genuine protected repository/public key deployment |

## Reproduce portable evidence

```sh
go fmt ./...
go vet ./...
go test ./...
go test -race ./...
go test -race ./enforcement/dns ./internal/app ./internal/api -count=5
go test ./enforcement/dns -run '^$' -fuzz FuzzSafeSearchTarget -fuzztime=3s -parallel=2
go test ./transport/protocol -run '^$' -fuzz FuzzParse -fuzztime=3s -parallel=2
python3 scripts/smoke.py
go run scripts/measure_safesearch.go
go run scripts/measure_intelligence.go
```

Fakes are local; no public DNS/settings modifications. Resource harness includes its fake
upstream in Go runtime counters, not an isolated native service. Dataset harness uses signed
synthetic10k/100k/1M fixtures, not a production release. Logs: docs/validation/phase4b.

## Read-only native capture

Build/install using WINDOWS_SERVICE.md. Standard users must read health but cannot mutate
rules/config; enabled elevated administrator tokens are required for SafeSearch verification.
For ordinary local SafeSearch tests the virtual-account service is sufficient. System attachment
requires the separate experimental setup from WINDOWS_DNS_ENFORCEMENT.md, inside a disposable VM.

```powershell
go test ./... -v
go test -race ./...
go test ./transport/local ./bridge/windows/service ./bridge/networking -v
.\scripts\windows-check.ps1
# Elevated administrative session (enabling is an explicit configuration mutation):
& "$env:ProgramFiles\AEGIS\aegisctl.exe" safesearch enable google bing
.\scripts\windows-check.ps1 -AdminMutations -Restart -ObserveSeconds 60
.\scripts\windows-safesearch-verify.ps1 -VerifyDNS -ObserveSeconds 60 `
  -NetworkClass 'Locally managed physical adapter, one IPv4 resolver' `
  -OutputPath native-local.json
```

The new script does not activate DNS, change browser settings, stop services or select an
upstream. It captures actual Windows build, service/health/provider status, Go runtime counters,
private memory/working-set peaks during the idle window and one-logical-CPU consumption. Keep
service traffic/update activity idle or record it separately. Verification is excluded from
the CPU window. Existing windows-check reports SCM restart/CLI latency including process startup.
Startup/update memory peaks and loaded-service CPU need separate controlled traces; no guarantee
follows from one idle sample. Scripts are supplied, NOT EXECUTED in this Linux environment.

Add `-RecordBrowser` to capture one operator-reported case. Results are explicitly marked
OPERATOR_REPORTED_NOT_AUTOMATICALLY_VERIFIED and never change backend browser_verified:false.
Do not enter browsing histories, account details, private URLs, tokens or page contents.

## Browser matrix (all currently UNVERIFIED)

For Chrome, Edge, Firefox, and Brave where available, record exact browser/Windows versions,
network class, adapter attachment, address-family conditions, settings and observed DNS transport.
Test one case per file, with a fresh browser process and separately a cached session.

| Case | Test condition | Record |
|---|---|---|
| System DNS | Secure DNS off, no VPN/proxy | Local mapping and provider lock |
| Secure DNS | Browser default mode, then custom provider | Actual selected path and lock/bypass |
| Privacy mode | Private/incognito with same routing | Provider lock/path evidence |
| Cache | Fresh process versus cached answers | Cache bypass/delay and TTL behavior |
| VPN/proxy | Explicitly authorized enabled condition | Supported conflict or bypass |
| IPv6 | IPv6 network; absent/available target AAAA | Family results and IPv4 fallback |
| Multiple adapters | Initial supported homogeneous class | Attachment and exact recovery |
| Failure | Provider/upstream/service unavailable | Degradation and legitimate repair |

Use Google's https://www.google.com/safesearch and Bing's settings page to observe lock state;
Edge sidebar is a separate Bing hostname. A locked page alone can result from an account or
browser policy, so correlate it with separately established DNS-path evidence. Do not infer
all-browser protection from a nslookup result. Do not change settings without explicit consent.
Firefox default/increased/max/custom modes differ; never assume secure DNS uses system filtering.
The backend reports bypass_detection:NOT_IMPLEMENTED, not a fabricated measured bypass verdict.

## Recovery and trust prerequisites

Before VM DNS mutation, snapshot the VM and follow WINDOWS_DNS_ENFORCEMENT.md and
NETWORK_RECOVERY.md. Run windows-dns-check.ps1 -DisposableVM only after explicit network-capable
installation. Verify static/automatic modes, IPv4/IPv6, ordering, external-change conflicts,
shutdown, crash/reboot and exact owned restoration. A crashed process cannot recover itself.

Provision actual repository identity and an independently trusted base64 Ed25519 public key
while stopped, using config set-intelligence-trust as documented in CLOUD_INTEGRATION.md. Never
use the signing seed, manifest-supplied key or fixture test key. Then validate/restart, enqueue
intelligence update, inspect the completed verified version and test offline restart/recovery.
SafeSearch mappings do not need dataset cloud availability; category protection does need valid data.

Official references reviewed2026-10-14: [Google mapping](https://support.google.com/websearch/answer/186669?hl=en),
[Microsoft mapping](https://support.microsoft.com/en-us/bing/blocking-explicit-content-with-safesearch),
[Firefox protection modes](https://support.mozilla.org/en-US/kb/dns-over-https),
[negative DNS caching](https://www.rfc-editor.org/rfc/rfc2308).

Phase 5 Windows acceptance and resource procedures are centralized in WINDOWS_ACCEPTANCE.md.
A local provider CNAME response, a sampled Windows-default-DNS TXT challenge, browser DNS
routing and provider filtering are four separate observations. No browser evidence is
inferred from the first two. Operator-entered browser rows stay operator-reported.
