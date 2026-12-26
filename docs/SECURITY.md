# Security — Phase4B

## Boundaries

Core/Bridge run independently of clients. DNS is loopback data-plane traffic; it is not
administrative IPC. Privileged network operations use the same authenticated API with explicit consent and ownership-aware recovery.
Windows service defaults to dedicated virtual account `NT SERVICE\AEGIS`. An explicit experimental --system-dns-capable install selects LocalSystem for native DNS configuration. ProgramData configuration has a protected inheritable DACL for SYSTEM,
Administrators and that service SID. The executable/ancestor paths must be under protected
Program Files, owned by SYSTEM/Administrators/TrustedInstaller, without untrusted effective
write ACEs or reparse points. Conservative unsupported ACL forms fail closed.

Install/start/stop/uninstall are explicit elevated SCM operations. Service object DACL
allows SYSTEM/Administrators management and interactive users query status only. Recovery
restarts a crashed or ended process after 2 to 10 seconds. No
automatic elevation, hidden persistence, deletion of configuration or network activation during installation.

## Pipe authentication and authorization

- go-winio's first named-pipe creation uses exclusive FILE_CREATE semantics; an existing
  name makes startup fail. Remote clients are rejected by the native pipe type.
- Protected pipe DACL grants SYSTEM/Administrators/current owner full access and interactive
  users only 0x00120083. Standard users cannot create competing pipe instances (bit0x4 absent).
- Authenticate after reading each frame using ImpersonateNamedPipeClient, OS thread pinning,
  OpenThreadToken, token user/groups and TokenElevation. Administrator group must be enabled,
  not deny-only; elevation is separately required. No JSON field can assert identity.
- Impersonation covers token queries only; always RevertToSelf before dispatch/storage.
  Pipe handle closure is synchronized with authentication to avoid handle-reuse races.
  A failed identity restoration aborts that worker without unpinning the contaminated thread;
  no privileged handler executes on it.
- Service identities receive non-sensitive read access only. Every operation has explicit
  backend permission; rules/config details and mutations require elevated admin identity.
- Clients use SECURITY_IDENTIFICATION, which limits a hostile server to identity inspection.
  The installed-service client verifies actual pipe server PID against SCM before sending
  any payload. Foreground clients require a separately trusted PID. No insecure fallback.

A standard Flutter process can read health/coverage. Authorized changes require a narrow
separate elevated administrative helper/workflow. The backend performs token checks regardless
of UI behavior. This repository does not implement a Flutter elevation dialog/helper.

While a voluntary commitment is locked, administrators have read-only access to the service, its
registration, program files and data, until the chosen wait or partner approval has finished. A partner lock also ends after a 7-day wait started by an administrator, so a lost passphrase or an unwilling partner cannot hold a PC closed for good.
There is no driver, hidden file or critical process. Safe Mode and taking ownership of the files
remain possible for repair. Without a lock, local administrators/device owners remain trusted
and can stop/remove/change the service.
There is no anti-owner or tamper-proof security claim. Native ACL/token/virtual-account
behavior remains UNVERIFIED until the Windows tests and manual role checks run.

## Bounds and input

16 admitted IPC connections with backpressure before accept; one handler per connection;
1 MiB frame bound; 15s idle IO,5s ordinary handler/write,15s SafeSearch verification and60s network handler deadlines plus bounded safety rollback; 256 requests/session. Unknown
fields, duplicate/noncanonical keys, invalid UTF-8 and nesting >32 are rejected. Sessions
keep only bounded replay IDs. Required expected_version plus persisted CAS protects concurrent
and cross-session duplicate mutations. No arbitrary method invocation, shell command, file path
or executable object is accepted by the API. Authenticated clients can consume the bounded
control slots; per-identity fairness/rate quotas are future hardening. DNS remains independent.

## Persistence and recovery

Serialize validate/compile/persist/publish, then atomically replace the Core snapshot. OS-held
writer/runtime locks release on exit. Offline writes are refused during control hosting.
Compare the entire persisted baseline, not just a version. Invalid/corrupt data never resets to
defaults. Random private temp files and fsync/rename preserve the previous valid config before
replacement; post-replacement durability uncertainty is explicitly returned and published.
No secure downgrade counter or complete power-loss guarantee is claimed.

Unix private directories/socket ownership and kernel peer credentials are implemented for dev.
Native socket creation was denied in this workspace, so tests use in-process duplex connections
with simulated identity for portable protocol/authorization behavior. No production transport
fallback was added. Windows/native filesystem durability still requires target-platform tests.

## Privacy and feature limits

No telemetry, browsing-history logs, raw content, token logs, mandatory account, model download
or cloud classifier. DNS forwarding goes only to a explicitly selected upstream, which can see
allowed names. Routine errors use reason codes. The bounded operational event ring contains no
query domains, clears on restart and has no streaming yet. stdout/stderr retention is owned by
the caller; no persistent log collection is shipped.

SafeSearch DNS mappings are implemented for exact reviewed provider hosts; browser behavior is unverified. Content acquisition/models and advanced Commitment Guard are unavailable. Windows DNS transaction code is implemented but native qualification is incomplete. Existing guard state restricts ordinary changes; clocks are not
trusted. DNSSEC validation and comprehensive DNAME/HTTPS/SVCB alias analysis remain deferred.

References reviewed: Microsoft named-pipe impersonation/security documentation, Microsoft
service-account documentation, and the pinned go-winio v0.6.3 source. This was an in-session
code/security review, not an independent audit or native Windows qualification.

## Signed data and network transaction safety

Trust is an independently configured protected repository/key/derived key ID, not manifest
content. Default absent trust fails closed. Exact64-byte Ed25519 signature verifies exact
manifest bytes before interpretation. Strict JSON, compatibility, UTC timestamp versions,
canonical category table, pinned artifact URL, sizes, compressed/raw/payload hashes and all
index offsets are checked. HTTPS redirects/destinations and public resolved IPs are bounded;
no environment proxy fallback. Normal downgrades are rejected; local signed previous recovery
retains the high-water mark. No individual domain is sent to GitHub.

One managed updater owns a protected state directory under the runtime lease. Downloads are
staged on disk; compact reader snapshots are immutable buffers with GC lifetime. Atomic
CURRENT publication separates preparation from active state. Corrupt data leaves local custom
rules operating and category coverage unavailable. Bounds can still exceed memory targets;
large permitted artifacts and Windows durable-renaming/power-loss behavior require qualification.

Network prepare probes both production loopbacks/transports before journaling. Native discovery
rejects known enterprise/VPN/unsupported source environments, and initial scope rejects resolver
failover/differing address-family environments instead of discarding them. Apply rechecks state,
checks real native service privileges and per-operation caller authorization, requires explicit
consent and a prepared random transaction. Constant fixed-executable PowerShell receives typed
JSON values, no script/path interpolation. Elevated users cannot request arbitrary OS commands.

Restore compares current settings with AEGIS's applied settings, preserves external changes,
records unresolved conflicts, retains original static ordering or automatic source mode. Emergency
recovery is independently runnable under native elevation and bypasses policy delays. Shutdown,
restart and uninstall invoke recovery; no guaranteed crash-time execution or independent watchdog
is claimed. Interface-change notifications and production-listener termination trigger recovery;
comprehensive DNS-only/DoH/VPN change detection is not implemented. Windows native DACL/source
mode/SCM/PowerShell/adapter verification is still unverified on this host. Review LocalSystem
service attack surface and qualify on disposable VMs before production use.

## SafeSearch DNS adapter boundaries

Only reviewed Google/Bing host/target pairs compiled from local policy can redirect; IPC cannot
supply targets or IPs. Custom/category blocks win, including blocks of target-chain names.
A/AAAA replies discard additional/authority records, signatures and unrelated answers; accept
at most 64 answer records and eight chain owners; reject cycles, ambiguous aliases, local/
private/multicast targets and unproven empty address responses. NODATA needs a relevant SOA.
CNAME TTLs/address TTLs are capped at 60 seconds. AD is cleared; this is not a DNSSEC validator
and synthesized aliases do not preserve provider DNSSEC signatures. Validating downstream
clients may reject rewritten zones. Trustworthy upstream DNS remains required: local packet
validation is not cryptographic authentication of a provider's DNS response.

Non-address mapped queries return only the reviewed CNAME, avoiding original-host HTTPS/SVCB
address hints. Unrelated names receive no rewriting; an upstream alias to a mapped search host
is conservatively refused. DNAME and alternate search domains remain uncovered. Verification
requires an elevated admin, is coalesced per host, bounded by ten seconds plus earlier caller
cancellation, and creates at most two transient workers. Provider-only observations (12 per
listener) retain five minutes of sample validity, never browsing history. All-family NODATA
reports DEGRADED; IPv6 absence with working IPv4 remains explicit in probe results. Status
never claims browser validation or universal system enforcement. No automatic DoH disabling,
policy registry edits, hosts-file changes, HTTPS interception or certificates are installed.

## Phase4B cache and verification controls

Only fixed reviewed provider targets populate at most32 cache keys. Cache publication requires
response identity/question validation and bounded sanitized CNAME/address/SOA data; no raw
additional/signature records are retained. Coalesced work executes in existing bounded workers,
never detached resolver goroutines. Network IO holds no cache/host lock. Entries are copied,
TTL-aged, never retained after failure/TTL0, reset on restart and rechecked against current
Core policy. Policy conflict detection handles category swaps without a config version change.
This is not cryptographic upstream authentication; a malicious configured resolver is still
inside the DNS trust boundary. DNSSEC validating clients remain a documented limitation.

Explicit verification keeps the elevation requirement and adds per-version30s cooldown plus
in-flight coalescing; metadata/disabled-policy calls perform no DNS checks. Cache wire-byte
metrics and Go resource counters contain no browsing data. General per-identity IPC quotas,
DNSSEC validation and automated browser DoH detection remain unimplemented. Native token/ACL/
SCM/recovery and new PowerShell harness execution remain unverified on this Linux environment.

Phase 5 hardening bounds recovery-journal reads before allocation (128KiB plus one
sentinel byte), bounds startup recovery to 60 seconds, rejects inactive/unsupported/new or
duplicate active adapter identities before activation, and retains recovery-required
status on restoration failure. This does not eliminate native time-of-check/time-of-use
races against concurrent administrator/network changes. Ownership checks and conflict
preservation remain mandatory; native interruption tests remain a release gate.

The system DNS TXT challenge is per listener, generated with crypto/rand, zero TTL and
restricted to one unpredictable reserved name. It distinguishes sampled DNS routing from
ordinary internet connectivity; it is not authentication against a local attacker. Its
response has no DNSSEC AD claim. Browser DoH/proxy/VPN paths remain outside this evidence.

TCP service acceptance now reserves a bounded slot before Accept. The OS backlog provides
short-burst backpressure without creating an unbounded worker queue. Read and write deadlines
are independent, including bounded writes for upstream-failure SERVFAIL responses.
