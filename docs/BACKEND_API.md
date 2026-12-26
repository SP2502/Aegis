# Control protocol v1 and Flutter contract

## Connect

Windows service: `\\.\pipe\AEGIS.Control.v1` (local named pipe only).
Foreground Windows: `\\.\pipe\AEGIS.Development.v1`, with trusted expected server PID.
Linux/macOS development: explicit absolute Unix socket in an owner-private directory.
There is no HTTP/TCP control endpoint or transport fallback.

A native Windows client must open with specific access mask **0x00120083**, not generic
write (which also requests pipe-instance creation). Use byte mode, overlapped IO and
SECURITY_SQOS_PRESENT | SECURITY_IDENTIFICATION. The identity must be readable; anonymous
SQOS is rejected. Before sending payloads, query GetNamedPipeServerProcessId and compare
with the RUNNING AEGIS service PID obtained from SCM using query-only rights. A foreground
client must compare against a separately trusted startup PID. Do not rely on process name.

Flutter/Dart can implement native Win32 pipe I/O through a narrow platform plugin/FFI
adapter, then encode/decode JSON in Dart. No Go/CGo or Flutter package is needed in the
service. Closing Flutter closes only its handles. On EOF, timeout or disconnect, discard
the connection; reconnect and re-verify identity. The Go CLI uses `transport/client`.

## Framing and metadata

Each message is a 4-byte unsigned big-endian byte length followed by that many UTF-8
JSON bytes. Length 1..1,048,576. Reads/writes may be partial: accumulate exact lengths.
One request at a time per connection; up to 256 requests, then reconnect. No streaming.
Unknown fields, duplicate/noncanonical keys, invalid UTF-8, excessive nesting, non-object
payloads and unsupported versions are rejected. Keys use lowercase snake_case.

```json
{"protocol_version":1,"request_id":"unique-session-id","operation":"system.getHealth","payload":{}}
```

```json
{"protocol_version":1,"request_id":"unique-session-id","success":true,"result":{"service_state":"RUNNING","runtime_status":"PARTIAL","system_wide_enforced":false},"error":null}
```

Errors: `success:false`, `result:null` (or committed update metadata),
`error:{"code":"PERMISSION_REQUIRED","message":"Elevated administrator identity required"}`.
Malformed metadata/frame errors may have an empty request_id and close the connection.
No tokens, configuration values, raw DNS data or filesystem paths appear in API errors.

Repeated request IDs on one connection fail with DUPLICATE_REQUEST. Every configuration mutation
requires the current `expected_version` from config.get; stale or replayed mutations
fail CONFLICT, including after reconnect/restart. Never blindly replay a write after
connection loss: inspect state/version first. Versions/revisions are uint64; preserve
integer precision (do not decode through a floating-point number).

## Operations and payloads

**R**: authenticated interactive/service identity, non-sensitive read.
**A**: elevated administrator with an enabled administrator group; service identities
cannot perform A operations. Sensitive rule/config reads also use A for privacy.

| Operation | Access | Payload / behavior |
|---|---|---|
| system.getInfo / getCapabilities / getHealth | R | `{}`; platform, lifecycle, coverage and available operations |
| protection.getStatus / getModules / getCoverage | R | `{}`; module DTOs, system_wide_enforced:false |
| module.getStatus | R | `feature_id` |
| module.setEnabled | A | `expected_version`, `feature_id`, `enabled`; P01/P02/P01-A only |
| rules.list | A | Optional `offset`, `limit` (default100,max200); next_offset=-1 ends pagination |
| rules.add | A | `expected_version`, `domain`; optional id/match_scope/category/action/enabled |
| rules.update | A | Same, but `id` and replacement domain required; user source only |
| rules.delete | A | `expected_version`, exactly one of `id` or `domain`; ambiguous domain fails |
| rules.validate | R | Same rule fields; no mutation; expected_version not required |
| rules.test | A | `domain`; actual Core decision, not enforcement confirmation |
| dns.getStatus | R | `{}`; runtime/counters, no query history |
| dns.getConfiguration | A | `{}`; effective DNS settings |
| safesearch.getStatus / getProviders | R | `{}`; requested policy, sampled DNS mapping state and provider metadata |
| safesearch.verify | A | `{}`; bounded real UDP/TCP A/AAAA probes; failure/partial state in result |
| safesearch.configure | A | `expected_version`, `enabled`, `providers` array (google/bing). Under Commitment Guard, pass `enabled:false`, an empty provider array, and `confirm_approval:true` to spend a matching `DISABLE_SAFESEARCH` approval. The existing provider selection is preserved. |
| config.get | A | `{}`; effective settings, version/count, no full rule array |
| config.update | A | `expected_version`, optional explicit_enabled/custom_enabled (at least one) |
| config.validate | A | `{}`; validates ACTIVE_RUNTIME_CONFIGURATION, not arbitrary disk files |
| commitment.getStatus | A | `{}`; portable state; os_guard_enforced:false |
| commitment.requestChange | A | `expected_version` and `command`. Self-managed mode uses `arm_cooldown` with `hours` and `request` with an action. Partner mode uses `arm_partner` with a private `secret` and `approve_partner` with a secret and action. Actions are `DISABLE_ADULT_FILTER`, `DISABLE_SAFESEARCH`, and `UNINSTALL`. `cancel` discards the pending approval. The reviewed removal command consumes its approval using `authorize_uninstall`. `partner_recovery` (no other fields) starts a 7-day wait that then allows only `turn_off`, for 24 hours; `commitment.getStatus` reports `recovery_state` (`WAITING` or `READY`) and `recovery_at`. |
| events.listRecent | R | `{}`; bounded operational events without DNS names |
| events.clear | A | `{}`; clears in-memory history |
| events.subscribe | R | NOT_IMPLEMENTED; streaming contract reserved |

Rule defaults: SUBDOMAINS, custom, BLOCK, enabled:true. Scope EXACT or SUBDOMAINS;
action ALLOW or BLOCK; category custom or explicit. Source/revision are server-controlled;
new rule IDs default to a stable domain hash. Imported example rules cannot be edited via
user-rule endpoints. Updates increment revisions and policy versions. Mutations return
`{"policy_version":2,"committed":true}`. Locked commitments reject policy mutations.

DNS settings cannot be changed live in this phase; configure while stopped, validate
and restart explicitly. Network adapter changes use only the explicit, authorized network operations below; there is no arbitrary file or command execution API.
SafeSearch configuration success means persisted requested policy. Only successful current
DNS probes establish PARTIALLY_ENFORCED; browser_verified and system_wide_enforced remain false.

## Stable errors

INVALID_ARGUMENT, PROTOCOL_VERSION_MISMATCH, MESSAGE_TOO_LARGE, UNAUTHORIZED,
PERMISSION_REQUIRED, CONFLICT, POLICY_LOCKED, NOT_FOUND, UNSUPPORTED, NOT_IMPLEMENTED,
RESTART_REQUIRED, CANCELLED, DUPLICATE_REQUEST, PERSISTENCE_FAILED, PERSISTENCE_UNCERTAIN.
Go client-local transport errors: SERVICE_UNAVAILABLE and DISCONNECTED.

PERSISTENCE_UNCERTAIN has `error.committed:true` and result version/committed metadata:
the update is visible but final durability confirmation failed. Refresh state rather
than repeating it. Already-started filesystem commits cannot be interrupted mid-rename;
a cancelled/disconnected client must check the outcome on reconnect.

Public structures: `transport/protocol`, `internal/api/types.go`; typed dispatch:
`internal/api/handler.go`. Internal Go package layout is not a Flutter dependency.

## Phase3 intelligence/category operations

The same framing, caller tokens, response envelope and Flutter connection process apply.
No additional HTTP endpoint. R reads are non-sensitive; A requires elevated enabled admin.

| Operation | Access | Payload / behavior |
|---|---|---|
| intelligence.getStatus / getDatasetInfo / getLastError | R | `{}`; bounded status DTO: availability, signed version/count, buffer bytes, age, check/update/recovery times and stable last error code |
| intelligence.getCategories / protection.getCategories | R | `{}`; four definitions, independent settings, enabled mask and policy_version |
| intelligence.lookupDomain | A | `domain`; normalized_domain, category_mask, matched_enabled_categories, dataset_version and policy action; local only; absent data returns DATASET_NOT_FOUND |
| intelligence.update / checkForUpdates | A | `{}`; same verified check-and-apply job, queued asynchronously; accepted is not completion |
| protection.setCategoryEnabled | A | `expected_version`, `category` adult/gambling/malware/phishing, `enabled` boolean. The optional `confirm_cooldown: true` applies only to disabling the adult category with a matching, ready request. The confirmed write leaves SafeSearch policy active when already enabled. |
| network.getStatus / getRecoveryStatus | R | `{}`; configured/verified/state/last_verified_at/reason/conflict summary; no universal protected flag |
| network.getAdapters / checkCompatibility | A | `{}`; sensitive adapter inventory / preliminary support result; preparation remains authoritative |
| network.prepareActivation | A | `{}`; verifies listener/upstream, journals originals and returns transaction_id; no adapter changes |
| network.activate | A | `transaction_id`, `consent:true`, optional `resume_on_restart:true`. The prepare transaction expires after five minutes. On restart, Aegis attempts reattachment only if the adapter identities and DNS settings still match. |
| network.deactivate | A | `consent:true`; restore only owned settings; ordinary Guard restrictions apply |
| network.verify | A | `{}`; read-back, dual loopback transport probes and default Windows-client per-listener random TXT challenge; returns PARTIAL or explicit failure |
| network.recover | A | `consent:true`; emergency owned-state restoration bypasses voluntary Guard restrictions, never native privilege checks |

Read network status together with intelligence status and protection coverage. A verified
signed dataset does not prove DNS attachment. Attachment does not prove every browser uses
Windows DNS. system_wide_enforced remains false; system_dns_configured may be true when
supported settings are attached. SafeSearch has separate sampled DNS coverage; it is not equivalent to category blocking. Rule tests include
category masks/version, but are not proof that a particular query was enforced.

Network handlers have a60s limit plus bounded independent safety rollback; other handlers
retain5s. The Go client allows95s for maintenance and10s otherwise. A Dart client should allow
maintenance time and, after a disconnect, inspect status/recovery before any retry. No
operation can pass arbitrary commands, filesystem paths, addresses or adapter selections into
the network bridge. A prepared transaction is bound to the actual discovered snapshot. Only
explicitly network-capable elevated service identity can apply; default virtual account fails.

Additional codes: DATASET_NOT_FOUND, DATASET_SIGNATURE_INVALID, DATASET_HASH_MISMATCH,
DATASET_INCOMPATIBLE, DATASET_VERSION_REJECTED, DATASET_CORRUPT, UPDATE_UNAVAILABLE,
UPDATE_FAILED, CONSENT_REQUIRED, NETWORK_CONFLICT, DNS_BIND_FAILED, ENFORCEMENT_FAILED,
ROLLBACK_FAILED, RECOVERY_STATE_CORRUPT, NETWORK_OPERATION_FAILED. Updates failing after
queue acceptance report the reason in intelligence.getStatus; no payload/raw errors are logged.
Linux/macOS native network mutation is unsupported; no fabricated attachment success.

```sh
aegisctl intelligence status
aegisctl intelligence info
aegisctl intelligence update
aegisctl intelligence categories
aegisctl intelligence lookup example.test
aegisctl protection categories
aegisctl protection enable adult
aegisctl protection disable gambling
aegisctl network check
aegisctl --yes network activate
aegisctl network verify
aegisctl --yes network deactivate
aegisctl --yes network recover
```

All global flags precede commands. Windows uses verified service IPC by default; on Unix
specify the authenticated development endpoint. Phase6 now implements a Dart client in
`frontend/`; see its README and recorded validation scope. Native Windows runtime remains unverified.
Streaming and advanced commitment workflow remain explicitly NOT_IMPLEMENTED.

Offline rules test also loads verified local intelligence when trust is configured; it never starts downloads or claims live enforcement.

## Phase4 SafeSearch API (protocol1 additions)

`safesearch.getStatus` returns policy_enabled, parent_enabled, enforcement_state, reason_code,
adapter_available, dns_mapping_verified, browser_verified:false, system_wide_enforced:false,
system_dns_configured, scope, last_verified_at when complete, verification_in_progress and
endpoints. Scope is DEVELOPMENT_LISTENER or PRODUCTION_LOOPBACK_LISTENERS, independently of
adapter attachment. Each endpoint exposes policy version, fixed-host A/AAAA UDP/TCP probes,
verified/no_address, checked_at/valid_until. A probe matrix is valid only for the current
policy version, running listener and five-minute sample window. This is evidence of a recent
DNS path check, not continuous browser enforcement. Disabled parent yields PARENT_DISABLED.

`verify` returns an inspected status, not a fabricated success verdict: check dns_mapping_verified
and enforcement_state inside result. Protocol success means the inspection completed. Another
concurrent verification returns verification_in_progress:true without launching more requests.
The verifier has a ten-second bound; server allows fifteen seconds and Go client twenty seconds,
always respecting earlier caller cancellation. No raw upstream error or website content is exposed.
Provider descriptors now advertise adapter_available:true and strategy DNS_CNAME; supported_platforms
means portable resolver compatibility, not native Windows qualification. `rules.test` additionally
returns provider_id and redirect_target for REDIRECT decisions; these fields are diagnostic.

```sh
aegisctl safesearch providers
aegisctl safesearch enable google bing
aegisctl safesearch verify
aegisctl --json safesearch status
aegisctl safesearch disable
```

`enable` replaces the selected provider set, uses config.get/expected_version CAS, and enables
P01-A only. It does not enable a disabled P01 parent or attach system DNS. Disable preserves no
provider selection in the CLI; API callers may retain selections with enabled:false. Mutations
and verification require an elevated administrator; reads remain R. Flutter sends the same
framed JSON operations, checks the result fields, reconnects with new request IDs and obtains
current state. Phase4 did not verify Flutter/browser/Windows runtime; Phase6 Flutter tests
are recorded separately and do not establish native backend/browser enforcement.

## Phase4B compatible additions

Status additionally exposes policy_active, system_dns_verified, dnssec_compatibility,
bypass_detection:NOT_IMPLEMENTED, verification_throttled/retry_after_ms and provider summaries.
Provider rows contain identifier, configured_enabled, policy_active, local_adapter_state,
enforcement_state/reason, hostnames, current DNS evidence timestamps, system_dns_configured
and browser_verification:UNVERIFIED. Endpoint rows expose policy_conflicts (fixed provider
hosts only), target_cache counts/wire bytes and per-probe failure_reason, target_checked_at,
from_cache and policy_invalidated. Policy inspection preserves actual DNS timestamps;
POLICY_EVIDENCE_INVALIDATED means re-verification is needed after a restriction clears. All metrics are operational/provider-only; no query history is exposed.

Verification has one in-flight matrix and a thirty-second per-version cooldown. A throttled
call returns an inspected status with verification_throttled:true and retry_after_ms; it does
not issue probes. DNS verification invalidates stored target entries but joins in-flight loads.
Use structured result fields; protocol success alone never means provider/browser enforcement.

`system.getResources` (CLI `aegisctl resources`) returns sampled_at, go_heap_alloc_bytes,
go_heap_sys_bytes, go_stack_inuse_bytes, go_goroutines and scope
GO_RUNTIME_NOT_PROCESS_PRIVATE_MEMORY. Authenticated R access and strict empty payload apply.
It samples Go runtime counters on demand; no private-memory or CPU claim is derived from them.

Phase 5 protocol1 additive fields: intelligence status includes `trust_configured`,
`trusted_repository`, `trusted_key_id` (public administrative trust identity, not signing
secrets). Network status includes `verification_scope` and `recovery_required`.
`verified:true` now requires a sampled Windows-default-path challenge in addition to local
listener checks and owned adapter configuration. Scope is
`SAMPLED_WINDOWS_DEFAULT_DNS_PATH`; `system_wide_enforced` remains false. A rollback conflict
reports `system_dns_configured:true` when observed AEGIS loopback settings remain owned.
No new privileged endpoint or client-supplied redirect/challenge control is introduced.


## Flutter integration handoff — Windows acceptance on hold

This is the existing protocol used by the Phase6 client in `frontend/`. Network activation
and native acceptance remain deferred under the manager decision. Frontend implementation
and fixture tests do not establish installed protection. See `frontend/README.md` for current
screens, supported UAC commands and the private-data authorization limitation.

1. Discover SCM service state before opening the service pipe. Show NOT_INSTALLED, STOPPED,
   START_PENDING or unavailable distinctly. Service installation/start is an explicit
   administrative lifecycle action, not an implicit side effect of opening Flutter.
2. Open the named pipe using the access/SQOS requirements above; compare the server PID
   with the SCM RUNNING service PID. Never connect to an unverified fallback endpoint.
3. Send system.getInfo, system.getCapabilities and system.getHealth, then protection.getCoverage,
   intelligence.getStatus, protection.getCategories, safesearch.getStatus, network.getStatus,
   network.getRecoveryStatus and system.getResources, each with payload {}. Capabilities
   determine enabled controls. Keep policy, dataset, listener, system path and browser evidence
   separate. Resources are Go counters, not Windows private RAM/CPU.
4. For an authorized policy mutation, read config.get.result.policy_version and send it as
   expected_version. Example JSON (illustrative version2, not a value to hardcode):

```json
{"protocol_version":1,"request_id":"fresh-unique-id","operation":"safesearch.configure","payload":{"expected_version":2,"enabled":true,"providers":["google","bing"]}}
```

5. After success, refresh affected status. CONFLICT requires reading current state before a
   newly considered mutation. PERMISSION_REQUIRED requires an explicitly authorized elevated
   caller; the unelevated Flutter process cannot confer privilege through JSON or credentials.
   A future UI needs a reviewed, short-lived elevation flow invoking the same existing control
   plane; no new helper interface or shared password exists in this backend.
6. On disconnect/timeout, discard the handle and verify identity again on reconnect. Read the
   state/version before retrying a write. PERSISTENCE_UNCERTAIN can mean committed=true.
   Validate matching protocol_version/request_id and consistent success/error/result fields.
7. Use 10s ordinary,20s SafeSearch verification,95s network maintenance client bounds. Respect
   earlier cancellation and verification retry_after_ms. There is no events stream: events.listRecent
   is a bounded read; events.subscribe is NOT_IMPLEMENTED. Closing Flutter must not stop the service.

Policy mutations use expected_version. Diagnostic verification, update queueing, events.clear
and network maintenance have their own documented payloads and must not receive invented CAS
fields. Network activation requires the prepared transaction_id plus consent:true; preparation
alone does not attach DNS. Keep activation controls unavailable pending native qualification.
Commitment Guard may reject normal changes; authorized recovery bypasses voluntary Guard only.

Startup choices and explicit commands: DEVELOPMENT.md (foreground developer resolver/control
host), WINDOWS_SERVICE.md (future authorized protected installation/SCM), WINDOWS_ACCEPTANCE.md
(deferred native test matrix). No Flutter-to-HTTP adapter is provided or required.
