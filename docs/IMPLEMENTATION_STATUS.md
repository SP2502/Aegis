# Implementation status — Phase 6 frontend; Phase 5B on hold

Windows adapter discovery ignores an empty DNS Client policy key and the
software loopback pseudo-interface. A Microsoft Wi-Fi Direct virtual adapter
can coexist with DNS attachment when it has no gateway, has only link-local
addresses, and has no DNS override or resolver beyond the observed legacy
IPv6 placeholders. Discovery rechecks those conditions across activation and
verification. Other active virtual interfaces and managed DNS still block
attachment. Live DNS attachment with Wi-Fi Direct enabled awaits qualification.

Windows DNS activation now reports which address family failed to apply and
distinguishes listener verification from a failed Windows DNS path probe.
The Windows helper has a 45-second deadline per invocation. Updates can
proceed after verified rollback to the original DNS configuration.

## Dual-stack Windows DNS attachment

Preparation can use multiple upstream DNS servers and both address families
when eligible adapters share the same ordered resolver list for each family.
Both loopback listeners apply the existing policy before forwarding. Failover
stays within the resolver's normal timeout and does not retry a valid NXDOMAIN
answer. The existing journal retains original lists and automatic/static modes.
The compatibility check uses the same selection rules as preparation.

An eligible DNS list can include the standard loopback address alongside
other resolvers. Aegis omits loopback from forwarding and waits for
activation consent before attempting an exclusive UDP/TCP bind. Occupied
listeners block activation before adapter writes. Recovery preserves the
original list, including loopback. Other loopback addresses, loopback-only
lists, mismatched adapters and scoped IPv6 remain unsupported.
Windows adapter writes, restart recovery and browser verification still
require native qualification.

## System Health diagnostics (2026-11-24)

System Health runs independent checks for the service, DNS, content feed,
Windows DNS attachment, and Go resource usage. DNS verification tests the
resolver's built-in challenge over both UDP and TCP. Feed verification
rechecks the saved bundle's signature and artifact against the active release.
The Windows attachment check reads the existing network status.

Test Mode starts a DNS listener on a private loopback port and can verify the
signed feed bundled with the Windows package. It runs without applying Windows
adapter settings or scheduling feed downloads.

## Isolated Commitment Guard test mode (2026-11-24)

Extract the Windows package and open `AegisDev.exe`. Accountability connects
to an Aegis backend child process with a temporary policy store and a private
standard-I/O connection. It exercises the regular Guard requests, partner
verification and retry delay, filter changes, and approval consumption.
Use **Advance test countdown** on a waiting change to move the test clock to
its deadline. Use a test passphrase. Close and reopen AegisDev to start over.
The test process runs outside the installed service with no Windows adapter
attachment, and it uses separate UI preferences.

The desktop reads the backend's category fields, including `adult_enabled`.
It accepts the older short field names for compatibility.

The optional `Update-Aegis.cmd` is a separate administrator workflow for an
installed service that has never attached Windows DNS. It stages updated
program files, keeps previous files for rollback, and verifies the service
and Guard after restart. It does not reinstall or require an uninstall
approval.

## Guard style changes and legacy setup repair (2026-11-24)

Accountability can request self-commitment, partner-assisted commitment, or
turning off Guard. A matching approval under the current policy is required.
Applying the request replaces the Guard and consumes the approval in one
configuration commit, with the filter selections preserved.

Windows setup permits one wizard per desktop session and one applying setup
or repair at a time. The legacy repair helper covers an unregistered
installation with an armed cooldown and no pending unlock. It keeps backups
of the old app and data, carries forward the cooldown and supported resolver
settings, and leaves Windows adapter DNS settings alone.

## Commitment Guard in the main desktop app (2026-11-23)

The Accountability page reads the active mode and pending approval from
`protection.getCoverage` in the ordinary desktop session. Windows elevation
allows enrollment, requests, approvals, cancellation, and re-enabling filters.
Partner passphrases are entered with echo disabled in the elevated console.
The page launches the installed uninstaller for removal. The service verifies
and consumes each approval for its designated action.

Desktop widget tests exercise the public summary and action confirmation.
Installed Windows UAC, console enrollment, removal, and DNS behavior still
require disposable-VM acceptance.

## SafeSearch change authorization (2026-11-23)

An elevated caller can request a cooldown with `aegisctl commitment request
disable-safesearch`, or submit partner approval for `disable-safesearch`
using the private stdin protocol. `aegisctl safesearch disable
--confirm-approval` consumes the matching approval in the same policy write.
The operation preserves the provider selection and adult-category policy.
Guarded SafeSearch can be re-enabled. Removing a provider from an active
guarded policy remains blocked.

## Restarting verified Windows DNS attachment (2026-11-23)

Explicit activation can authorize reattachment at Windows service startup.
Setup opts in as part of network setup. Service shutdown restores the original
settings and retains the restart flag. Startup reconciles the journal before
reattaching, compares adapter GUIDs and families, DNS modes, and resolver addresses,
then runs the existing local and sampled Windows DNS checks.

Explicit recovery revokes the restart authorization. Changed networks receive
no reattachment writes and report degraded coverage. Model tests cover clean
and interrupted shutdowns, changed adapters and resolvers, and revoked or absent
authorization. Native Windows reboot and browser acceptance remain open.

## Installer, removal and Commitment Guard integration (2026-11-21)

The admin CLI and local service support self-managed cooldown enrollment,
requests and cancellation, plus partner enrollment and action-specific
approval. The partner verifier uses salted PBKDF2-HMAC-SHA256, and a failed
approval persists a retry delay. The reviewed service-uninstall command
consumes a matching approval before stopping the service.

Setup uses Go service provisioning and checks DNS, signed dataset, SafeSearch
and enrollment before returning success. The removal wizard reads authoritative
Guard state, and its helper uses Go service removal and journaled DNS recovery.
Native Windows installation, browser behavior, restart persistence, and
scheduled file cleanup still require disposable-VM acceptance.

## Adult-category cooldown consumption (2026-11-21)

The elevated live CLI accepts `protection disable adult --confirm-cooldown`
for an existing, ready request for that exact action and current policy
version. The service saves consumption and the category change in a single
configuration commit. Ordinary category toggles cannot consume a request.
SafeSearch and legacy explicit rules retain their policy.

The 45 advertised operations are preserved. The category setter accepts the
optional confirmation field for this reviewed CLI flow. Creating cooldown
requests through the live service and enforcing the Guard on managed removal
remain future work.

## Self-managed Commitment Guard state (2026-11-21)

The Go core can serialize an opted-in cooldown with the reviewed 2, 12, 24,
and 72 hour durations. A pending request binds one action to one policy
version. A repeated request preserves its deadline. Expiry, cancellation, or
consumption keep the guard armed. Backward clock observations and persisted
deadlines that disagree with the selected delay are rejected. A ready request
can be consumed once within a 30-minute window.

This is the state foundation for adult-filter disable and uninstall requests.
Host transaction integration, partner approval, and installer and desktop
wiring remain pending. The v1 IPC contract is unchanged. Local wall-clock
validation provides no proof that the clock advanced correctly while offline.

## Configuration snapshot consistency (2026-11-21)

Configuration clones preserve empty JSON lists for compare-and-swap writes.
The host owns a copy of the input after construction and reload so edits by
callers cannot change the policy settings it reports. The configuration file
size check includes the trailing newline so a successful write stays within
the reader's limit.

## Dataset scheduler request ownership (2026-11-21)

Manual update requests reserve the scheduler slot until the worker publishes
a result, even between consuming the wake signal and marking the check active.
A scheduled check can satisfy a manual request queued at the same time.
Stopping the worker clears queued work and restores the previous check status
when cancellation interrupts an update. The local IPC contract is unchanged.

## Windows backend startup (2026-11-21)

The reviewed `aegisd service start` command waits for SCM Running, which the
service reports after opening the DNS listeners and control pipe. An existing
start in progress is observed without issuing another request. The status wait
is bounded and a failed transition returns the SCM state and exit codes.
Running confirms local service startup. The installed dataset, system DNS
attachment, and browser coverage require their own checks.

The packaged setup helper still uses its separate service registration and
configuration path. Replacing that path and qualifying the installed package
remain open. The v1 IPC contract and Commitment Guard scope are unchanged.

## v1 Phase 1 release-scope freeze (2026-11-02)

The first-release boundary is now recorded in `RELEASE_SCOPE_V1.md`. Protocol v1 remains fixed
at the 45 generated operations. `commitment.requestChange` and `events.subscribe` stay excluded;
Commitment Guard is status-only, events are bounded snapshots, and reviewed system-DNS lifecycle
operations remain administrator API/CLI surfaces rather than Flutter controls. All eight screens
and their visible controls are mapped to real backend operations or explicit local/unsupported
behavior. Tray, opt-in close-to-tray/start-at-login, notifications and window-state persistence
are included as later v1 construction work, not claimed complete. No runtime code changed during
this scope-freeze step. Executable Go and Flutter conformance tests now prevent the document from
drifting from the exact backend operation/permission contract, advertised frontend operations or
the eight app destinations. Phase 1 is complete for its scope-freeze construction gate; evidence
is in `docs/validation/v1-phase1/RESULTS.md`. This is not a release-readiness claim.

## v1 Phase 2 backend completion and hardening (2026-11-02)

The frozen 45-operation and permission contract now has an executable regression guard. Tests
exhaustively reject unauthenticated callers and reject ordinary users for every administrator
operation. The public/read diagnostic surface and private diagnostic reads have direct success
coverage. All 36 non-network operations execute through real handlers with valid payloads. A fully
injected network platform exercises all nine network operations, including
prepare/activate/verify/deactivate/recover, using only an in-memory adapter and temporary journal.
It performs no host DNS change.

Windows discovery now has deterministic fail-closed tests for address parsing, interface class,
managed/policy evidence, registry/profile evidence and static/effective DNS equality. Native
discovery preserves context cancellation, and the API returns structured `CANCELLED` errors for
network cancellation. Five uncached API/networking runs, full `go test ./...`, full `go vet ./...`
and the Go formatting gate pass. Native discovery allocation, retry and traversal limits are now
explicit. Flutter analysis and all Flutter tests also pass, including the scope conformance guard.
Evidence is in `docs/validation/v1-phase2/RESULTS.md`. Phase 2 is complete for the frozen backend
construction gate, not destructive Phase 5B acceptance or a release-readiness claim.

## v1 Phase 3 frontend functional completion (2026-11-02)

The Windows frontend source now implements the remaining frozen desktop lifecycle controls:
opt-in notification-area icon, close-to-tray, current-user start-at-login, local lifecycle
notifications, window size/position/maximized-state memory and explicit frontend exit. Risky
options default off; window memory defaults on. Closing or exiting never manages the independent
service. Invalid/off-screen geometry falls back to a centered reachable window.

The native adapter uses the existing Windows runner without adding another plugin. It limits
startup registration to the current user's Run key, refuses unexpected ownership, and provides a
tray Open/Exit menu plus bounded local notifications. Settings dependencies, disabled states,
failure messages and persistence are covered by new tests. Full Flutter analysis passes; 35 tests
pass and 18 platform-specific tests skip on Windows. Full Go tests, vet and formatting also pass.
Evidence is in `docs/validation/v1-phase3/RESULTS.md`.

Phase 3 is complete for source construction and portable frontend validation. Visual Studio C++
tooling is still unavailable, so Windows native compilation/launch and runtime lifecycle behavior
move to Phase 4. This is not release readiness or destructive Phase 5B acceptance.

## Phase 6B Windows continuation (2026-10-30, incomplete)

A D:-drive-only Windows continuation began from the supplied premium Phase 6A snapshot.
This is the Go/Flutter AEGIS project, not AegisCore. A dated source copy and SHA-256 manifest
were captured under `D:\projects\Aegis\backups\baseline_20261030_135227` before edits.

Frontend reliability work now coalesces concurrent refreshes, waits for an active refresh
before mutations, rejects malformed successful status/rule/mutation results, clears stale
evidence after protocol failures, blocks automatic retry for incompatible/invalid/identity
failures, validates committed mutation acknowledgements and avoids repeated whole-buffer
copies during fragmented frame decoding. The Custom Rules table renders at most 50 loaded
rows per page, retains failed/unattempted selection after partial bulk deletion and replaces
stale rule-state SnackBars. Regression source was added for fragmented/coalesced frames,
refresh coalescing, malformed responses, mutation acknowledgements and large rule paging.

The repository contract generator found the same 45 operations; its generated allowlist was
restored byte-for-byte after comparison so there is no contract churn. The original 112-file Go
baseline was preserved until a reproducible Windows compatibility defect was isolated: native
adapter discovery depended on `Get-NetAdapter`, which took 40–80 seconds on this host, exceeded
the fixed 20-second command deadline and aborted on adapters without both DNS-family CIM objects.
Read-only discovery now uses bounded Windows IP Helper APIs plus fail-closed domain/policy and
registry checks in `bridge/networking/discovery_windows.go`; mutation and verification scripts
are unchanged. The native discovery test now passes in about 0.15 seconds. One existing Go file
changed and one Windows-only Go file was added, so the original Go hash manifest intentionally
no longer matches those files. Full `go test ./...` and `go vet ./...` pass; one test-owned journal
write briefly returned Windows `Access is denied`, then passed three focused reruns and the final
full suite.

The exact Flutter 3.47.7/Dart 3.13.5 SDK was restored as a verified portable archive under
`D:\projects\Aegis\.toolchains` without changing system PATH. Formatting and analysis pass;
27 Flutter tests pass and 18 platform-specific tests skip on Windows (16 Linux goldens and
two Unix-socket tests). Visual Studio C++ desktop tooling is not discoverable, so Windows
compilation, native launch, scaling/accessibility checks, release packaging and performance
evidence have not run. No service, SCM, DNS, browser or machine-security settings were changed.
Phase 6B is not ready; tray/login/notification/window-state work and native validation remain.

## Phase6 visual refinement (2026-10-16)

All eight Flutter routes now use a refined shared visual system: bundled, licensed Inter,
midnight navigation, grouped destinations, neutral canvas, flatter rounded surfaces, clearer
focus hierarchy and contextual scope notes. Protection is consolidated into compact rows;
Overview, Intelligence, rule tables and appearance/health controls have updated layouts.
Sixteen Linux golden previews cover all eight screens in light and dark themes. See
`docs/validation/phase6-ui/RESULTS.md` for current checks. Backend behavior, caller authorization,
network settings and native acceptance scope are unchanged; the earlier handoff below is historical.

## Phase6 engineering handoff (2026-10-16)

Flutter/Dart source now lives in `frontend/`, preserving the independent Go backend and all
its regression tests. Eight desktop routes, responsive navigation/inspector, light/dark themes,
typed protocol-v1 models, bounded client queue, reconnection, CAS mutations, isolated fixtures,
and Windows/Linux/macOS runner projects are implemented. The Windows runner implements
authenticated service-pipe I/O and a narrowly restricted existing-CLI UAC adapter; neither
has native Windows runtime acceptance yet. The normal app remains `asInvoker`.

Read/mutation integration covers public protection/category/SafeSearch/intelligence/network/
health data and authorized rule operations. Private rules/configuration/Guard reads continue
to require backend administrator authorization; no privileged read broker was added. Reviewed
single-command UAC supports category, SafeSearch, update and rule-add workflows. Ordinary
Windows sessions cannot privately list/edit/delete rules through this frontend yet.
Accountability is an honest display of the existing foundation, not process/uninstall locking.

See `frontend/README.md` and `docs/validation/phase6/RESULTS.md` for commands, tests, build
limits and next checks. Non-destructive frontend CI is prepared for all three desktop hosts,
but not dispatched here. Existing Go CI and network-recovery safeguards are unchanged.
**Phase6 is an implemented first frontend milestone, not production/native acceptance.**
Windows Phase5B remains ON HOLD; no service, system DNS or browser settings were changed.

The following pause handoff and historical results retain their original scope and dates.

## Current manager decision (2026-10-15)

Phase5A portable engineering is complete with the retained Phase5 validation evidence.
**Phase5B is ON HOLD / NOT ACCEPTED:** no suitable Windows device or authorized disposable
Windows VM is available. Do not repeatedly attempt unavailable native tests or expand scope.
Phase1–5 Go code and all regression tests are preserved unchanged in this handoff.

The owner reports the separate cloud intelligence pipeline complete and working. The
backend checkout still lacks the actual deployed repository/public verification key and
release canaries needed to provision and verify that deployment. This is a client integration
configuration/evidence gap, not a statement that the cloud pipeline is unfinished.

The existing standard GitHub Actions Windows job is prepared for non-destructive foreground
pipe/token tests, adapter discovery, service startup-failure tests, portable regressions and
script parsing/helper checks. Workflow dispatch and verbose test/skip logs are available.
No workflow was dispatched here; no repository remote is configured in this checkout.
Hosted runner results cover only their recorded OS/token, not Windows10/11 end-to-end
acceptance or missing identity classes. No CI service install, DNS changes, browser settings,
crash or reboot tests are introduced. Free standard hosted usage applies to public repos;
private repository usage requires checking its included allowance/budget.

Pause handoff changes are documentation and CI only. BACKEND_API.md includes a source-checked
Flutter sequence, permissions, concurrency/versioning, failure and timeout behavior. Existing
network journal/rollback/consent, administrator authorization and Guard safeguards are intact.
WINDOWS_ACCEPTANCE.md records the exact deferred tests/prerequisites; CLOUD_INTEGRATION.md
records outstanding deployment values. No new Go/Flutter implementation or native acceptance
run was performed for this pause handoff. Historical evidence below retains its original scope.

## Historical Phase4B portable hardening

Completed code and portable validation; Windows/browser qualification and genuine production
cloud trust remain incomplete. No host DNS/browser settings were modified.

- Baseline existing vet/tests/race passed before edits; reviewed provider, DNS/Core, cloud trust,
  service/pipe/network, API and CLI code. Official Google/Bing mechanisms reconfirmed.
- Fixed CNAME coexistence with opposite-family data, minimum RRset TTLs, negative-answer SOA
  retention/TTL, synthesized EDNS/DO acknowledgement and malformed/multiple OPT validation.
- Added max32-key validated target cache, TTL aging/expiry, no failure/TTL0 retention, safe
  copied data, coalesced cancellable loads in existing workers, policy rechecks on hits/status.
  Fixed stale verification after dataset changes without a policy-version bump; policy checks
  invalidate proof without fabricating a new DNS timestamp.
- Preserved custom/category > SafeSearch > allows precedence and independent adult/SafeSearch
  controls. Added target-policy checks for non-address requests and Guard regression tests.
- Added provider-level configuration/adapter/failure/timestamps, explicit DNSSEC/bypass limits,
  source timestamps/cache flags, thirty-second verification cooldown and retry metadata.
- Added authenticated system.getResources / aegisctl resources; Go heap counters are not private
  process RAM. Read-only Windows/browser capture and portable fixture resource scripts supplied.
- Full fmt/vet/tests/race and repeated relevant race suites pass. Local UDP/TCP/EDNS/NODATA/
  cache/coalescing/expiry/policy/timeout/shutdown tests pass; compiled DNS/CLI smoke passes.
- Target-answer fuzz:51001 executions in initial3s run; IPC fuzz93211 executions; final target fuzz42630 executions also passed. Native Unix socket
  test remains skipped EPERM; native Windows/browser tests unavailable, not passed.
- Six Windows/Linux/macOS amd64/arm64 builds pass; target vet also run. Nested cloud pkg
  tests/race/vet pass unchanged, signed synthetic fixtures only. No genuine production key/repo.
- Benchmark/resource outputs retained in docs/validation/phase4b; PERFORMANCE.md gives samples,
  Go heap/cache/dataset measurements and explicitly pending private RAM/CPU/native peaks.
- CI now cross-compiles supported architecture targets; no network-changing/browser test in CI.

Pending: execute native scripts and Windows SCM/pipe/token/port53/discovery/activation/exact
restoration/crash tests on disposable Windows10/11 VMs; provision independently trusted actual
cloud repository/public key and qualify a genuine signed release; test browser lock/bypass
matrix, signed-zone validator behavior and native resource budgets. PowerShell is unavailable
here; the new script has not been parsed/executed by a native PowerShell runtime.

## Historical Phase4 implementation

## Current milestone: portable SafeSearch DNS hardening

Google/Bing exact-host CNAME adapters, live controls and DNS-path verification are implemented.
**Native Windows qualification, browser enforcement and production cloud trust remain incomplete.**
No system DNS, browser policy or hosts-file setting was changed in this environment.

### Completed in this continuation

- Reviewed current official provider DNS documentation. Exact www.google.com, www.bing.com and
  edgeservices.bing.com only; dynamically resolve forcesafesearch.google.com/strict.bing.com.
- Immutable mapping compilation in the existing policy engine, after all local/dataset blocks;
  selected mappings outrank user allows; P01 parent gates P01-A. No competing policy/resolver.
- Actual UDP/TCP A/AAAA mapping, bounded CNAME/terminal-address validation, safe NODATA, TTL cap,
  stripped additional/service-hint/signature data, blocked/private/ambiguous/cyclic target failure.
  Non-address types receive alias only; unrelated names are unchanged, provider-alias bypass refused.
- Existing CAS/persistence/live publication powers safesearch.configure and CLI enable/disable.
  New elevated safesearch.verify uses actual loopback requests (at most two workers, ten seconds,
  no overlapping host matrices); fixed probes bounded to twelve per endpoint.
- P01-A status distinguishes policy/parent, listener scope, adapter presence, current sampled DNS
  verification and browser/system coverage. Probes expire after five minutes and reset on restart;
  version changes/future timestamps/failures invalidate them. DNS-only success is PARTIALLY_ENFORCED;
  no browser_verified or system_wide_enforced claim. Absent families remain visible.
- Client/server verification deadlines 20/15 seconds; existing protocol1 additions only. CLI,
  framed IPC, active Core, restart persistence, permission and malicious payload tests.
- SAFESEARCH.md plus API/security/architecture/platform/development/performance docs updated.

### Executed evidence (2026-10-14, Go1.27.2 linux/amd64)

- Backend fmt/vet/tests/full race passed; DNS/API/policy/IPC repeated race runs (count5) passed.
- Nested supplied cloud client pkg tests/race/vet passed unchanged.
- Compiled daemon/CLI smoke passed UDP/TCP A/AAAA block/forward and all three provider mappings,
  offline policy diagnostics, SIGHUP reload, corrupt reload preservation and graceful SIGTERM.
- Windows amd64 build/vet and service/pipe/network/API/DNS test-binary compilation passed;
  macOS arm64 build passed. Native Windows binaries were NOT executed.
- Tests use local fake upstreams, not public Google/Bing DNS or browser automation. Portable
  framing authentication is simulated; native pipe/token/security remains UNVERIFIED.
- Benchmarks and smoke measurements saved under docs/validation/phase4; details PERFORMANCE.md.
  Linux startup/shutdown sampled without dataset. Private RAM/CPU inaccessible; targets unverified.
- Initial smoke assertion expected a top-level offline action; corrected to existing decision
  envelope and reran successfully. Initial failure log is preserved separately.

### Remaining for SafeSearch qualification

- Real provider behavior/browser locks, IPv6 absence/routing, DNSSEC-validating clients and
  encrypted-DNS/VPN/proxy/cache bypass diagnostics on supported native environments.
- Regional Google and other providers need explicitly reviewed additional host contracts.
  No automatic browser policy changes, DoH prevention or general HTTPS content acquisition.
- Production cloud key/repository deployment and all native Phase2/3 gaps below still apply.

## Phase3 foundation and historical evidence

Phase3 code is implemented and portable integration is tested. **Production cloud trust and
native Windows qualification remain incomplete.** No host DNS settings were changed here.
Do not describe this as a production-verified Windows enforcement release.

## Existing backend verified

Inspected Phase1 Core/config/DNS and Phase2 SCM/pipe/API/CLI code before extending. Baseline
Linux tests/vet passed. Preserved custom precedence, atomic config/CAS/runtime leases,
UDP/TCP/CNAME behavior, framing/caller-token checks and separate client lifecycle.
Phase2 native SCM/ACL/token/virtual-account/pipe checks remain UNVERIFIED.

## Completed

- Supplied pkg/domain/dataset/release/updater integrated as a hash-pinned local module snapshot;
  shared golden normalization and format1 fixture pass. No cloud compiler/source-fetch runtime.
- Independently configured repository/public-key/key ID; absent trust fails closed. Explicit
  stopped-host config provisioning command; no invented production identity or placeholder key.
- Exact-byte Ed25519 signature, strict manifest, compatibility/version/category/hash/binary
  validation; disk-backed artifact staging/decompression; immutable reader activation;
  current/previous generation recovery with retained high-water mark and valid predecessor.
- Managed background scheduler24–30h jitter, persisted check state, bounded retry backoff,
  one queued update/no overlap/cancellation. Plain dev loads offline without a competing writer.
- Compact category lookup in the actual Core evaluator and existing DNS/CNAME path; independent
  adult/gambling/malware/phishing flags persist through CAS; local/category blocks outrank allows.
  No expansion into policy.Rule, no per-domain cloud calls, no safe verdict for mask zero.
- Intelligence/category IPC and CLI. Lookup diagnostics are local; updates return queue acceptance,
  not fabricated download success. Structured status exposes version/age/count/recovery/errors.
- Windows native discovery/controlled fixed PowerShell DNS operations; conservative support scope,
  dual127.0.0.1/[::1] port53 UDP/TCP endpoints using same DNS/Core, direct/default Windows-client probes, durable transaction,
  consent/recheck/apply/verify, nonblocking status, Windows write-through journal replacement, owned-state restore and conflict reporting. Network read/write
  authorization retains Phase2 checks; default virtual account cannot modify DNS.
- Explicit experimental LocalSystem-capable installation; install never activates adapters.
  Startup restores pending transactions before config load; normal stop restores before listener
  closure; unresolved recovery blocks uninstall. Independent elevated recovery command preserves
  config, handles corrupt policy files and bypasses only voluntary Guard restrictions.
- Native interface events and production listener termination trigger verify/recovery. No automatic
  new-adapter attachment. Status separates dataset, DNS configuration, verification and coverage.
- Windows read-only qualification tests and an explicit disposable-VM network script provided.

## Executed evidence (2026-10-12, Go1.27.2 linux/amd64)

- Backend go fmt/vet/test/test-race passed, including policy/dataset swap and actual UDP/TCP
  A/AAAA/CNAME filtering, category mutations through API and offline restart persistence.
- Nested supplied client pkg tests/race/vet passed. Signed synthetic cloud-generated releases,
  invalid keys/signatures/schema/normalization/client requirements, sizes/hashes, gzip bomb/
  truncation, malformed binary offsets/lengths/category masks, recovery and downgrade tests.
- Manager scheduler test uses fake HTTP only: queued signed update reaches actual reader,
  overlap rejected, bad signature prevents artifact download and preserves loaded data; a subsequent signed activation remains consistent under concurrent real Core lookups.
- Network model tests: prepare without settings changes, explicit consent, homogeneous multiple
  adapters, partial apply rollback, interrupted activation/restart recovery, static ordering,
  automatic-source restoration, stable-GUID recovery after index changes, final cross-family verification, external changes, stale preparation and corrupt journal.
  These are model tests, not native Windows restoration evidence.
- IPC elevated/standard-user checks cover new category/update/network/recovery operations.
  Existing net.Pipe integration remains simulated identity, not native pipe authentication.
- Compiled local DNS smoke passed all UDP/TCP A/AAAA forward/block, reload/corrupt preservation
  and graceful SIGTERM checks, with no public DNS or adapter modification.
- One repeated race run exposed a test-only UDP-selected/TCP-busy port collision. Corrected
  fixture allocation; repeated DNS race tests (count5) and full race suite subsequently passed.
- Windows amd64 build/vet and service/pipe/network test-binary compilation passed; macOS arm64
  build passed. Native binaries were not executed. Native Unix socket test remains skipped EPERM.
- Short benchmarks and synthetic10k/100k/1M resource harness executed; logs under validation/phase3.
  1M compact buffer26000165 bytes (~24.8MiB); lookup371.5ns/op,0B/0alloc; full details PERFORMANCE.md.

## Remaining / limitations

- Supply actual deployed cloud repository and independently trusted verification key; then verify
  a real production signed release. No production GitHub download/deployment was tested.
- Windows service/ACL/token/SCM/source-mode/PowerShell/adapter/port53/IPv6/restart/power-loss
  qualification on disposable Windows10/11 VMs. Cross-builds and mocks do not satisfy this.
- Initial attachment accepts matching single IPv4 resolver environments, no separate effective
  IPv6 DNS server, no resolver failover/mixed/virtual/enterprise environment. Expand only after
  reviewed native tests and a safe multi-upstream/split-DNS design. Native APIs do not prevent
  DoH/VPN/proxy/direct-IP/cached-answer bypass. No universal enforcement claim.
- Crash recovery depends on one delayed SCM restart or manual elevated recovery; no independent
  watchdog guarantee. Missing adapters/external changes can require manual journal-aware repair.
- Windows directory durability and interrupted native command behavior remain unverified.
- Native service RAM/idle CPU/startup/shutdown/pipe latency and real-dataset update peak memory
  unmeasured.70MiB/<1% targets are not verified. Memory mapping not implemented/compared.
- Conditional HTTP, metered-network rules, comprehensive DNS-only/DoH monitoring, streaming,
  advanced Guard workflow and authorized cloud downgrade API remain deferred.
- Supplied source snapshot lacks an overall source-code license; establish owner licensing
  before public redistribution. Bundled source attribution/license notices are retained.

## Next concrete tasks

Provision independently trusted production cloud identity/key and verify a real signed release.
Qualify SCM/pipe/token/network discovery/source modes/activation/exact recovery on disposable
Windows10/11 VMs. Then test SafeSearch browser locks and bypass diagnostics by browser/version,
with real provider DNS and both address families. Expand provider/adapter support only after
those tests. No native Windows or universal browser enforcement guarantee is claimed.

## Phase 5 engineering continuation

Separate gates: engineering completion (5A) and native Windows acceptance (5B). No executing
host DNS/browser setting was changed. No Flutter, other-platform Bridge, browser extension,
cloud compiler, fabricated production trust or new privileged API was added.

Implemented:
- Per-listener random reserved-name TXT system-path challenge; native default Windows DNS
  query must return its exact value. Local connectivity no longer substitutes for this proof.
  Scope is sampled Windows default DNS only; system-wide/browser assertions remain false.
- Bounded recovery-journal reads before allocation; 60s startup recovery budget; SCM pending
  checkpoints joined before RUNNING/exit; missing config does not block prior journal recovery
  when canonical parent security is valid. Existing file ACL validation remains enforced.
- Activation rejects changed active/supported adapter membership and duplicate identities
  before apply. Failed restoration exposes recovery_required and remaining observed owned
  loopback settings; successful reverify clears DEGRADED; inactive journals restart DISABLED.
- TCP read/write deadlines separated so upstream timeout can return SERVFAIL. TCP acceptance
  uses bounded pre-Accept backpressure instead of resetting short valid connection bursts.
- Public configured trust identity exposed independently of verified dataset availability.
  Existing supplied release verifier, origin restrictions, limits and anti-rollback unchanged.
- Stronger disposable-VM runner: two opt-ins, VM hardware, matching UUID, operator-attested
  tested out-of-band recovery/snapshot, persisted baseline, checked restoration and independent
  recovery fallback. Hypervisor snapshot existence cannot be automatically established.
- Windows workload/resource capture and a portable validation runner; safe harness self-tests;
  CI PowerShell parsing/self-tests only, no automatic destructive network tests.

Audit evidence retained under docs/validation/phase5. Initial baseline/full validation exposed
an unreliable UDP-client teardown deadline and transient TCP resets. Fixed the test-owned UDP
socket cleanup and actual TCP acceptance/write behavior. General localhost integration fixture
budget increased from100ms to500ms for loaded runners; dedicated timeout behavior remains
covered, including TCP SERVFAIL. Five repeated DNS runs passed after the backpressure repair.
The isolated original shutdown test can pass on a rerun: its initial failure was timing-sensitive.
Initial failed logs are retained separately from final validation, not overwritten as success.

Current source includes regression coverage for path challenge protocol/isolation, unsupported
system proof rejection, journal bounds, activation membership changes, restoration conflict
status, inactive restart, re-verification, TCP timeout and short bursts. Portable final results
are in docs/validation/phase5/final/acceptance.json when the runner completes.

Genuine production repository/key/release verification remains absent. Native SCM/pipe/token,
PowerShell5.1 execution, adapter discovery/port53/IPv6, exact restoration, crash/reboot/power-loss,
browser DNS/provider behavior and Windows private-memory/CPU/update peaks remain UNVERIFIED.
PowerShell7 parser/harness self-tests run on Linux validate syntax/helper logic only, never
Windows cmdlet/network semantics. See WINDOWS_ACCEPTANCE.md for exact acceptance procedures.

Final engineering gate: **Phase5A PASS for portable engineering scope; Phase5B BLOCKED.**
Final validation runner recorded21/21 command groups passing: format/vet/full tests/full
race, nested cloud vet/race, compiled DNS smoke, three fuzz targets, six OS/architecture
builds, three Windows native-test compilations and benchmark suite (including Go version).
The existing native Unix-socket identity test was skipped because this runtime disallows
its socket; simulated IPC authorization remains distinct from native authentication.
PowerShell7.4.6 parsed all acceptance scripts and all three embedded native scripts;
opt-in refusal and pure restoration-helper tests passed on Linux. Those are not Windows
PowerShell5.1 or Windows cmdlet/runtime tests. Five repeated DNS runs passed after repairs.
A final whole-source test/vet pass and targeted DNS/network race pass additionally cover the
last inactive-journal restart and real UDP/TCP challenge regression additions; see their
separate final logs. Genuine signed release and all Windows/browser acceptance remain pending.

## 2026-12-12 — local importer safety; legacy guard launcher removed

- `aegis-import` changes nothing unless the config store grants the runtime lease and the
  Commitment Guard is off. It no longer replaces a blocklist from another trust source without
  `-replace`, no longer overwrites a damaged signing key, requires an existing config, and
  reports failure instead of warning and printing success. It still replaces the whole local
  list on each import; it does not merge.
- Removed `Setup-Commitment-Guard.bat` and `scripts/commitment_guard.ps1`: they wrote
  `commitment_lock.json`, which the service never enforced. Setup still refuses a leftover
  `commitment_lock.json`. Older copies remain in `dist/AEGIS_Setup`.
- Verified on Windows with Go tests only. `go test -race` did not run (cgo failure on this PC).
  Native service and DNS behaviour remain unverified.

## 2026-12-12 — Commitment Guard exits narrowed

- A locked service no longer accepts SCM Stop (`sc stop`, services.msc). Shutdown is still
  accepted. An authorized uninstall permits one stop window of five minutes.
- Live `network.recover` is refused while locked if the Windows DNS path verifies. This narrows
  the earlier rule that emergency recovery always bypasses the Guard; the independent
  `recover-network` command is unchanged. Disconnecting the network still makes the path fail.
- The Guard clock counts monotonic time after process start. A clock change followed by a
  restart or reboot still takes effect.
- Setup sets DoH-off policies for Chrome, Edge, Brave and Firefox (existing policies are kept)
  and uninstall removes its own. The resolver answers NXDOMAIN for `use-application-dns.net`.
  Chrome and Brave policy names were not checked against vendor documentation.
- SCM now restarts a crashed service every time, not once.
- These apply after a reinstall or update. Administrators can still bypass them (end the process
  repeatedly, disable startup, Safe Mode, edit the config). Verified with Go tests and a
  throwaway registry key only; no real SCM, DNS or browser was exercised.

## 2026-12-12 — installer and uninstaller screens

- The uninstaller no longer reports "no commitment" when it has not read the status, and Back on
  the administrator screen no longer leads to the final review.
- A cooldown starts only after typing "I want to remove AEGIS". Request state comes from the
  service (`approval_state`), not this PC's clock.
- Removed the invented recovery countdown (U09) and the claims of a 24-hour partner recovery.
- Removed the installer's statement and partner-name fields: neither was ever saved.
- Partner passphrase label now states the 12-character minimum; corrected error, DNS restore and
  upstream wording; removed one dead button on the install-failure screen.
- Flutter analyze clean and tests pass on a copy; nothing was run against a real service.
- `capture_screens_test.dart` loads no fonts and writes to hard-coded paths, including
  `docs/screenshots`, so every test run rewrites those images with block text.

## 2026-12-12 — unreadable DNS source no longer counts as restored

- A registry read failure was reported as `AUTOMATIC`, so restoring an automatic adapter could
  skip it, report success and stop the listeners while it still pointed at loopback.
- Such adapters are now marked unknown: restore reapplies the original when the effective server
  is still Aegis loopback, and reports `ROLLBACK_FAILED` (journal kept, listeners up) until the
  setting can be read. Covered by a fake-platform test; no real adapter was changed.

## 2026-12-12 — package rebuild

- New package `dist/AEGIS-Integrated-Windows-x64-20261212` (and `.zip`) in the layout of the
  latest packages plus the browser bridge, built with Flutter 3.47.7. Earlier packages are kept.
- The bundled dataset (20261013043024) loads and verifies with the packaged `verification.pub`.
  Installer, uninstaller and AegisDev start. Install, update and removal were not run.
- `update_installed.ps1` refuses while Windows DNS is attached, and does not apply the new browser
  policies or crash-restart setting; only a fresh install sets those.

## 2026-12-14 — updater works while DNS is attached

- `update_installed.ps1` accepts an attached, verified install whose journal is set to resume on
  restart; DNS is released while the service restarts and must reattach, or the update rolls back.
- It still refuses with a locked Commitment Guard (now with a clear message) and pending recovery.
- It now sets the repeating crash restart, and on attached installs turns off browser secure DNS
  and records that for uninstall. The browser function moved to `browser_secure_dns.ps1`.
- A failed update removes unused staging folders and restarts the service if a stop half-finished.
- Package `dist/AEGIS-Integrated-Windows-x64-20261214` supersedes 20261212 (same binaries).
- Verified with simulated installs (fake daemon, temp folders, HKCU key); not on a real service.

## 2026-12-14 — VPN pause and automatic reattachment (source only)

- A VPN or other unsupported adapter still blocks attachment; Aegis does not
  filter traffic that uses the VPN's DNS.
- When such a fault releases an attached network, the resume consent is now
  kept. The service rechecks every 15 seconds and reattaches only if the
  adapters and DNS lists match the approved ones exactly.
- A failed attempt no longer consumes the consent. Attempts that reached
  activation wait 15 seconds, doubling to 15 minutes.
- Status reasons now separate `DNS_RESUME_NETWORK_CONFLICT`,
  `DNS_RESUME_NETWORK_CHANGED`, `DNS_RESUME_BIND_FAILED` and
  `DNS_RESUME_FAILED`.
- While locked, `network.recover` is refused when no DNS settings are changed,
  so it cannot cancel the pending reattachment.
- Verified with fake adapters only. Not built into a package, not installed and
  not tried with a real VPN.

## 2026-12-14 — desktop screens show only reported data (source only)

- Removed made-up per-category counts and shares, a placeholder key ID and repository,
  and the "Enforcing" label that ignored whether filtering was verified.
- Removed controls that changed nothing: auto-update and frequency, three
  notification switches, settings tabs and the log folder entry.
- Threat-list update buttons now use the reviewed administrator command.
- The window no longer offers start at sign-in, and removes its own sign-in entry
  when opened. The service is unaffected. Setup now adds a desktop shortcut.
- Not built into a package and not installed.

## 2026-12-14 — package r2

- `dist/AEGIS-Integrated-Windows-x64-20261214-r2` contains the VPN pause and screen
  changes above and supersedes 20261214. Go tests passed; app tests passed on a copy.
- Installer, uninstaller and test-mode windows opened and were closed. No install,
  update or removal was run.

## 2026-12-14 — Turn on filtering button

- Overview shows it when the service reports Windows DNS unchanged. It asks for
  confirmation, then runs `aegisctl --yes network activate --resume-on-restart`
  through the reviewed UAC adapter, which now allows exactly that command.
- A manual activation that fails before writing settings no longer leaves a
  prepared transaction that blocks the next attempt.
- Real activation was not run; native DNS acceptance remains on hold.


- Package `dist/AEGIS-Integrated-Windows-x64-20261214-r3` includes the button and
  supersedes r2.

## 2026-12-24 — setup failure on adapters without IPv6

- An address family that Windows has disabled on an adapter is no longer
  selected for DNS writes; those writes could not be verified and ended in
  `NETWORK_CONFLICT`.
- DNS writes use `SetInterfaceDnsSettings`; the PowerShell script is the fallback.
- Setup checks and requests elevation without PowerShell. A failed run removes
  the service and folder it added unless a locked Guard refuses, so it can be
  retried. DNS failures have their own screen.
- Package `dist/AEGIS-Integrated-Windows-x64-20261224` supersedes 20261214-r3.
- Verified with unit tests, read-only native calls and simulated clean-up. No
  real DNS write or install was run.

- First real install of 20261224 on the owner's PC (2026-12-24): files match the
  package, service RUNNING, Windows DNS attached and verified on Wi-Fi with IPv6
  disabled. Default lookups: allowed site resolved, adult and gambling samples
  blocked, Google mapped to SafeSearch. Browsers, restart, VPN and removal not tested.
- Known: P01/P02 modules still report SYSTEM_DNS_NOT_ATTACHED while attached.

## 2026-12-24 — desktop redesign

- `core/backend/protection_state.dart` is the only source of the protection
  headline, its next step and the single suggestion. Only `network.verified`
  reads as on.
- Overview, Protection, SafeSearch, Custom Rules, Intelligence, System Health,
  Accountability and Settings rewritten in plain language; duplicate metrics removed.
- "Check a website" resolves a name through Windows. NXDOMAIN is described as
  blocked or nonexistent, because the two look the same.
- Quick add on Custom Rules now honors Block/Allow; before, the choice was ignored.
- Strengthening changes go straight to the Windows approval prompt. Changes that
  weaken protection still ask in the app first.
- Refresh no longer moves the page. Administrator-only reads are requested once per
  window, fresh status is reused for 5 seconds, and a paused network is checked
  every 5 seconds. The window draws its first frame before it is shown.
- Maximize works. Linux goldens in `frontend/test/goldens` predate this and need
  regenerating on Linux.

- Package `dist/AEGIS-Integrated-Windows-x64-20261224-r2` contains the redesign and
  supersedes 20261224; the service is unchanged. Test-mode window opened and captured.
  Content appeared after 5.1 and 5.3 s against 5.8 and 5.9 s before, on a busy PC.

- Installed on the owner's PC with the updater on 2026-12-24: files match r2, and
  filtering resumed by itself after the service restart. Live lookups blocked the
  adult and gambling samples. The SafeSearch test ran from the new screen.
- Fixed in source after r2: left alignment of text inside folded panels.

## 2026-12-24 — always-on service and faster window

- The service and the window are separate: the service starts with Windows and
  the window only when the user opens it. The service no longer uses delayed
  start and depends on Dnscache; the updater applies both to existing installs.
- Discovery now includes disconnected physical adapters as inactive, so losing
  Wi-Fi while attached restores DNS instead of ending in `ROLLBACK_CONFLICT`,
  and the service can start offline after a power loss. New reason:
  `DNS_RESUME_WAITING_FOR_NETWORK`. Reattachment is checked every 5 seconds.
- Impeller is disabled on Windows. On the owner's Intel HD 5500, three alternating
  runs went from 3.9-4.5 s to 0.7-0.9 s until data, and from 194 to 93 MB.
- Added a Ctrl+K command bar for pages, actions, and checking or blocking a website.
- Not verified on real hardware: reboot, a real Wi-Fi disconnect, power loss.

- Package `dist/AEGIS-Integrated-Windows-x64-20261224-r3` contains these changes and
  supersedes r2. Its first launch took 4.4 s and the next 0.7 s; not installed yet.

## 2026-12-24 — First Light look

- Overview is one scene: night when filtering is off, dawn when `network.verified`
  is true, in between when paused. `assets/scene/*.jpg` come from
  `frontend/tool/render_scene.py`; live drawing was too slow, a cross-fade is not.
- New palette in `design/theme.dart` (night blue, first-light orange), Fluent System
  Icons (Microsoft, MIT) through `design/icons.dart`, compact switches, borderless
  cards. The installer and uninstaller keep their monochrome rule and look.
- The developer reference section 16 still lists the previous color values.
- The maximize button added earlier on this date was removed again: project rules
  allow only minimize and close.

## 2026-12-24 — more SafeSearch providers and the logo

- Added DuckDuckGo, Brave Search, Ecosia, YouTube Restricted Mode and Google's
  country hosts; see `docs/SAFESEARCH.md`. All six providers passed a live check
  through the real resolver code on an isolated port with the owner's router upstream.
- Setup turns on the five search engines and falls back to Google and Bing if a
  smaller provider cannot be verified. Existing choices are not changed by an update;
  Overview suggests the missing engines. An older service rejects a policy that
  names the new providers, so remove them before going back to one.
- New mark from `frontend/tool/render_logo.py`: app icon and sidebar.
- The Overview headline no longer lists limits; they are in "How this is checked".

- Package `dist/AEGIS-Integrated-Windows-x64-20261224-r4` contains the First Light look,
  the logo, the new providers and everything in r3. Five alternating launches: median
  0.88 s to a visible window against 1.03 s for r3. Known: on Accountability the
  "Refresh status" button is stretched while the service is unreachable.

## 2026-12-25 — filtering did not return after an update

- The owner's router refused `. NS` over TCP in 33 of 40 tries while serving ordinary
  names 40 of 40. The listener readiness check needed NOERROR, so every reattachment
  stopped before touching Windows DNS and reported only `DNS_RESUME_FAILED`.
- The check now accepts a refusal as proof of the path, allows three tries of 2 s, and
  still fails on SERVFAIL. `VerifySystem` is unchanged. New reason:
  `DNS_RESUME_UPSTREAM_UNREACHABLE`.
- Package: `dist/AEGIS-Integrated-Windows-x64-20261225`, superseding 20261224-r4.

- Installed on the owner's PC on 2026-12-25: files match, and filtering came back by
  itself 28 s after the service started. Live lookups blocked the adult and gambling
  samples; Google (also google.co.in), Bing, DuckDuckGo, Brave and Ecosia all
  resolved to their strict addresses. A Windows restart and a Wi-Fi drop remain.

## 2026-12-25 - filtering through Proton VPN, and a proof that survives a busy PC

- Proton VPN in NRPT mode: `bridge/networking/tunnel.go`; behavior and limits are in
  `docs/NETWORK_RECOVERY.md`. A read-only probe on the owner's PC showed that Proton's
  firewall blocks loopback DNS but allows a listener on the tunnel's own address. Verified
  with a simulated VPN and a throwaway registry key; NOT yet with the real VPN.
- After a restart on 2026-12-25 filtering resumed by itself (15:12) until Proton connected
  (15:16). After the disconnect it dropped again: the PowerShell path proof took 27 s on the
  overloaded PC against a 45 s limit, and retries backed off to 15 minutes.
- The proof now calls `DnsQuery_W` directly (0.06 s there) with the same per-listener
  nonce. Retries back off to 2 minutes at most.
- Package: `dist/AEGIS-Integrated-Windows-x64-20261225-r2`, superseding 20261225.

- r2 was tried with the owner's real Proton VPN on 2026-12-25 (WireGuard protocol): attached
  and verified; example.com and wikipedia.org resolved, the adult and gambling samples were
  blocked, Google and DuckDuckGo used their strict addresses.

## 2026-12-25 - kill switch and general VPN support

- See `docs/NETWORK_RECOVERY.md`. Proton applies the same firewall rules with its kill switch
  on or off; the advanced mode keeps them after a disconnect, which now has its own state.
- Verified with a simulated VPN, a throwaway registry key and read-only detection on the live
  Proton tunnel. NOT tried: a real kill switch, or any VPN other than Proton.
- Package: `dist/AEGIS-Integrated-Windows-x64-20261225-r3`, superseding r2.

- r3 was tried on the owner's PC on 2026-12-25 with a real kill switch. Service history:
  18:04:30 waiting for the VPN, 18:08:55 filtering through the VPN again, 18:10:48
  disconnected, 18:11:09 back on the adapters. No NRPT rule was left behind. The rule in
  use before the disconnect had a non-version-4 GUID, as only rules made by Aegis do, so the
  general method appears to have carried that connection. Afterwards the adult and gambling
  samples were blocked. A Wi-Fi drop and VPNs other than Proton remain unconfirmed.

## 2026-12-26 - an app for quitting porn, not an antivirus

- Owner's direction. Page names and purpose: end of `docs/RELEASE_SCOPE_V1.md`.
- `rules.add` may add a whole-site block while a cooldown or partner commitment is active
  (`Host.AddBlock`); it can also turn the user's own allow rule for that same site into a
  block. Tests cover attempts to loosen anything through it.
- The headline reads as protected only if adult blocking is on and its list is loaded.
- The mark no longer uses a shield. The installer and uninstaller windows keep their look.
- An active commitment blocks updates, so the owner must end it before installing this.

- Package: `dist/AEGIS-Integrated-Windows-x64-20261226`, superseding 20261225-r3. All checks
  passed; not installed yet.

- Added My progress, first steps on Today, advice by feeling in Urge help, and setup screens
  in plain language. Two setup claims were wrong and are corrected: blocked names get
  NXDOMAIN, not 0.0.0.0, and the wait is the chosen 2 to 72 hours, not always 2.
- Package: `dist/AEGIS-Integrated-Windows-x64-20261226-r2`, superseding 20261226.

## 2026-12-26: the lock holds until its timer ends

Ways to end filtering while locked that were found by review and closed:

- Joining another network, or typing another DNS server into Windows settings, ended
  filtering because resume consent covered one network. Arming the lock is now consent for
  every network until it ends (`bridge/networking/insist.go`). An unlocked install still asks.
- `network.recover` during an outage spent the resume consent. While locked it repairs the
  network and filtering returns afterwards; the same applies to `service recover-network`.
- A DNS setting changed by someone else, or an unplugged adapter, could leave the journal in
  CONFLICT and stop the service from starting. Outside changes are kept as the new original;
  settings of a missing adapter are remembered and restored when it returns.
- Moving the Windows clock and restarting shortened a wait. Guard time now uses time since
  boot and a saved mark (`internal/app/guard_clock.go`).
- Administrators could disable or delete the service, or edit its files. While locked their
  access to the service, its registration, program and data folders is read-only
  (`bridge/windows/service/protect_windows.go`). It is restored when the lock permits a stop.
- A killed process restarts after 2 seconds instead of a minute.

Remaining, by design: Safe Mode, another operating system, taking ownership of the files, or
reinstalling Windows. Browsers with their own secure DNS and strict VPNs can bypass DNS
filtering, and so can an administrator who adds Windows name resolution rules. Checked with
`scripts/windows-lock-check.ps1` on a disposable GitHub-hosted Windows Server 2025 machine: 22
attempts to end a self-commitment and 2 to bypass a partner failed, and partner-approved removal
restored Windows DNS. Not covered there: real Wi-Fi hardware, the Windows Wi-Fi settings page
(simulated in unit tests only), a full reboot and Windows 11 itself.

Found while installing on a disposable GitHub-hosted Windows Server 2025 machine: an internal
virtual switch (Hyper-V, WSL, Docker) made activation fail with NETWORK_CONFLICT. A virtual
Ethernet adapter with no gateway, automatic DNS and only Windows placeholder servers is now
skipped, as Wi-Fi Direct already was. A lookup whose answer is lost is now asked once more
instead of failing after 1.5 seconds.

The same machine showed that a DNS server typed into both the physical and a virtual adapter
ended filtering while locked, because an unsupported adapter blocked reattachment. While
locked, every adapter with readable settings and no organization policy is now covered and
given back afterwards. A DNS server saved for the connected Wi-Fi network in Windows settings
is removed while locked and is not put back.

## One-file setup (2026-12-26)

`cmd/aegis-setup` (build tag `setup`) embeds the release zip, asks for administrator
approval, unpacks into an administrator-only folder under the Windows Temp folder, runs
`AegisInstaller.exe` and removes the folder. Published as `Aegis-1.0.0-Setup.exe` on the
v1.0.0 release. Verified: unpacked files are identical to the released zip, and the public
download matches the built file. Not verified: a full install started from this file.

## Partner lock recovery (2026-12-26)

A partner lock can now end without the partner: `commitment recover` starts a 7-day wait
(`partner_recovery` over IPC, elevated administrator only). After it, `turn-off` is allowed
for 24 hours; no other action is. Cancelling discards the wait. Shown on the lock screen,
in the uninstaller and in setup. Unit tested. Not released, and not tried on an installed
service or across a real 7 days. As with self-commitment, changing the clock while the PC
is off can shorten the wait.

## Health report copy (2026-12-26)

The check-results window has a "Copy report" button: Windows version and each check result;
failures show only their error code. Widget tested. Not released.

- 2026-12-26: after an outside review, a locked DNS activation always resumes after a restart; setup runs PowerShell by its full path; only the three expected DLLs are installed.

- 2026-12-26 (unreleased): inherited folder writers refused in the data folder; DNS listener retries passing errors, has more TCP slots and refuses looping fallbacks; extension handles google.com. ; CSV export escapes formulas.
