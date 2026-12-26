# Phase 5 acceptance gates — native phase on hold


Manager decision2026-10-15: native Phase5B acceptance is deferred until a suitable Windows
10/11 device or controlled disposable VM with tested recovery is available. Do not run the
procedures merely to retry the same missing prerequisites. No remaining gate is waived.

| Deferred acceptance | Exact scope | Required environment/evidence |
|---|---|---|
| SCM lifecycle | Install/start/stop/restart/uninstall, repeated cycles, delayed boot start, readiness/cancellation; corrupt/missing configuration; missing/invalid dataset; offline start | Protected installation, elevated installer, recorded Windows/Go versions; real SCM/PID/health states and exit codes |
| Caller authorization | Read and mutation behavior for standard user, filtered admin, elevated admin, another local user, unauthorized noninteractive process and service identity; pipe ACL/first instance/PID/SQOS/impersonation cleanup; malformed and concurrent frames | Separate real token sessions and real named pipe; foreground CI covers only its current token, record SKIP prerequisites |
| DNS attachment | Prepare without writes, explicit consent, port53 UDP/TCP on IPv4/IPv6, upstream/loop rejection, read-back and random system-path challenge, allowed/domain/category blocking and SafeSearch | Authorized disposable VM, both opt-ins, matching UUID/recovery plan, restorable snapshot, baseline and journal saved before apply |
| Exact restoration | Normal deactivation/stop, ordered static DNS and automatic source mode, partial activation/rollback, interrupted restoration, external edits, removed/replaced adapter, VPN/multiple-adapter/managed or unsupported environment handling | Same VM plus out-of-band console/recovery; verify owned-only restoration and preservation of unrelated changes |
| Failure/reboot recovery | Forced service termination, delayed SCM restart, reboot/power interruption, config failure during startup recovery, corrupt journal refusal, independent authorized recovery while service unavailable | Disposable snapshot/console, retained transaction metadata, documented safe manual/hypervisor repair and observed timings |
| Browser/provider scope | Chrome/Edge/Firefox and feasible Brave, system/custom Secure DNS, IPv4/IPv6, fresh/cached/private sessions, VPN/proxy/adapters; actual Google/Bing filter lock | Actual browser/Windows versions, explicit browser-setting test authorization, separate path/provider evidence and recorded bypass/recovery outcomes |
| Native resources | Service private bytes/working set, idle/load CPU, Go heap, startup/shutdown, attach/deactivate timings, concurrent/cache hit/miss DNS and genuine update/startup peaks | Representative Windows workload and real dataset, counts/duration/architecture, commands and samples; no Flutter/models;70MiB target evaluated rather than assumed |
| Genuine release integration | Real manifest/signature/artifact download, signature/hash/format/version checks, canary masks, policy/DNS decisions, offline restart and failed-update preservation | Independently trusted production repo/public key and owner-provided harmless canaries; cloud pipeline itself is owner-reported working |

Standard public-repository GitHub-hosted runners can execute the non-destructive subset.
The existing workflow uses standard ubuntu-latest/windows-latest/macos-latest labels; no
larger or paid runner is requested. Public-repository standard runner usage is free per
https://docs.github.com/en/actions/concepts/billing-and-usage . Private repository allowances
and budgets must be checked separately. Do not publish code solely to obtain CI without
resolving the already-documented source licensing/attribution question.

Push the backend source as the repository root with .github/workflows/go.yml retained, then
use Actions > Go foundation > Run workflow, or a normal push/PR. No remote or hosted run was
available in this handoff. Inspect every FAIL/SKIP and the Windows token/OS scope in logs.
Hosted Windows is not automatically a suitable disposable environment for destructive tests,
and a passing hosted test does not complete Phase5B. Do not add secrets or destructive jobs.

Phase 5A engineering changes and Phase 5B native acceptance are separate. Portable
regressions and cross-builds do not establish Windows runtime correctness. Read
IMPLEMENTATION_STATUS.md for the executed result, not just this procedure.

## Portable checks

With the repository's Go toolchain available:

```sh
python3 scripts/phase5-validate.py --benchmarks
```

Logs and acceptance.json record each command/result. A skipped native test remains
pending even if the Go package exits successfully. CI parses PowerShell scripts on
Windows without executing network-changing runners. No destructive network test runs
in CI. Native-only test compilation is explicitly distinguished from execution.

## Provision actual cloud trust

Use CLOUD_INTEGRATION.md and the existing stopped-service command. Obtain the real
owner/repository and public key through an independently trusted channel. Derive the
key ID locally; never import a manifest-provided key or private signing seed.

After restart, `aegisctl --json intelligence status` must show trust_configured=true,
trusted_repository and trusted_key_id matching independently supplied values. This
only proves configured identity, not a successful production download.

Run `aegisctl intelligence update`, poll status until a completed check, and confirm
available=true, signature_verified=true and the expected dataset version. Use
`aegisctl intelligence lookup <known-domain>` for owner-provided harmless canaries and
check their category masks (1/2/4/8). Check policy_action separately: category lookup
alone does not prove blocking. Query the running DNS resolver for the same canaries,
with the intended categories enabled. Do not record private browsing history.

Disconnect networking and restart the service; the same signed dataset must reload.
Invalid-signature and rollback destructive fixtures belong in a separate test data
root/VM, never by corrupting the only installed working dataset.

## Native checks without adapter changes

On Windows 10/11, run Go tests including bridge/windows/service, transport/local and
bridge/networking. Execute under both unelevated and elevated interactive administrator
tokens, plus separate local-user and service-identity sessions where controlled.

Current authorization: admitted authenticated interactive users and service identities
can read public status. Privileged mutations require an enabled elevated administrator
token and reject service identities, including LocalSystem. Noninteractive, nonservice
identities without an elevated enabled admin group are rejected. Client-supplied identity
is ignored. There is no per-user policy ownership model: interactive local users share
read access. Diagnostic domain lookup and adapter listing remain administrative.

Use WINDOWS_SERVICE.md for explicit installation into protected Program Files and
canonical ProgramData configuration. The default virtual service identity remains;
LocalSystem networking capability is a separate explicit install choice. Installation
never attaches DNS. Test install/start/stop/restart/uninstall, startup failures and offline
startup independently of the network-changing test.

Use `scripts/windows-check.ps1` first unelevated, then with `-AdminMutations -Restart`
from an elevated terminal. Capture exit codes and failed/skipped test names. These are
not proof of another user's token or all possible ACL configurations.

## Controlled network changes

Do not run on a primary machine. Create a restorable disposable VM snapshot and test
out-of-band restoration first. Save a local recovery-plan JSON, replacing values:

```json
{
  "machine_uuid": "UUID from Get-CimInstance Win32_ComputerSystemProduct",
  "snapshot_reference": "Actual hypervisor snapshot identifier",
  "recovery_procedure_tested": true
}
```

The attestation is operator evidence; the runner cannot verify a hypervisor snapshot
exists or is restorable. It additionally requires recognized VM hardware, matching UUID,
elevation, both opt-ins, installed binaries and successful baseline evidence persistence.
A CI environment variable alone never establishes safety.

```powershell
.\scripts\windows-dns-check.ps1 -DisposableVM -AllowNetworkChanges `
  -RecoveryPlan .\recovery-plan.json -OutputPath .\network-evidence.json
```

This tests normal attachment, sampled default Windows DNS routing, service-stop
restoration and restart without reattachment opt-in. It compares stable identities, source modes,
and ordered static DNS servers. DHCP addresses may legitimately change. Recovery always
uses ownership-aware backend logic; no global DHCP reset. If service IPC fails, stop and
use the independent elevated `aegisd service recover-network --yes` command. Preserve
transaction.json on conflict; restore the VM snapshot if independent recovery fails.

Separately test explicit deactivation duration, forced termination, SCM delayed restart,
reboot, interrupted restoration, missing/replaced adapters, concurrent DNS changes, VPN,
and corrupted recovery metadata. Record initial/final settings, transaction ID and elapsed
time for each. No runner here claims those scenarios executed. Keep a hypervisor console
available. Repeat supported cases on Windows 10/11 with IPv4 and IPv6 conditions. Existing
adapter restrictions remain conservative; separate effective IPv6 resolvers and multiple
upstream/failover environments are refused.

### Packaged restart with an active Guard

Install the restart-enabled Windows package inside the attested VM and select
self-managed Commitment Guard in Setup. When Setup passes, run the following
from an elevated console. The reboot check only reads Aegis and Windows status
and writes evidence to the specified files.

```powershell
& (Join-Path $env:ProgramFiles 'AEGIS\aegisctl.exe') commitment request uninstall
.\scripts\windows-reboot-check.ps1 -Phase Before -RecoveryPlan .\recovery-plan.json
```

Restart Windows from the VM console. Log in before the cooldown expires and
wait for the Aegis service to finish starting. Use the same evidence directory
and recovery plan after reboot.

```powershell
.\scripts\windows-reboot-check.ps1 -Phase After -RecoveryPlan .\recovery-plan.json
```

Save both JSON files. A pass demonstrates a new boot, a new verified DNS
attachment transaction, a loaded signed dataset, and the same pending
uninstall deadline and policy version. Verify browser SafeSearch separately.
The VM snapshot remains the fallback if journaled network recovery fails.

## System-path evidence scope

Production DNS listeners each have a random reserved `.aegis.invalid.` TXT challenge.
Only that exact name receives the per-listener random value, with TTL zero and no AD bit.
It cannot redirect or allow real websites. Native verification asks the default Windows
DNS client (no explicit server) and requires the expected TXT value. A successful probe
proves one sampled default path reached a production listener. It does not prove every
adapter/family, browser or future request uses that path. Direct UDP/TCP probes separately
check both loopback listeners. Missing system probe support fails closed.

The challenge is diagnostic evidence, not an authentication boundary against a hostile
local administrator. Its TXT record is not DNSSEC authenticated. There is no browser
interception, browser configuration change or Secure DNS override.

## Browser evidence

Use SAFESEARCH_VERIFICATION.md and windows-safesearch-verify.ps1. Record Chrome, Edge,
Firefox and feasible Brave versions, each DNS mode, IPv4/IPv6, private mode, cache,
VPN/proxy and adapter state. Check the provider settings page's SafeSearch lock separately
from DNS. Operator-entered evidence is never silently promoted into backend verification.
A bypass is a scoped failure, not a reason to modify browser settings without authorization.

## Resources

```powershell
.\scripts\windows-resources.ps1 -Workload Idle -Seconds 60 -OutputPath idle.json
.\scripts\windows-resources.ps1 -Workload DNSLoad -Requests 1000 -DNSPort 5353 -OutputPath load.json
.\scripts\windows-resources.ps1 -Workload DatasetUpdate -AllowDatasetUpdate -Seconds 120 -OutputPath update.json
```

Use port 53 only after production listeners are prepared. The default 5353 targets the
service's configured local listener; change it if the configuration differs. These scripts
sample one installed service PID, CPU time, private bytes, working set, Go resources and
dataset state. DNS load is one sequential client against fixed example.com; it is not a
concurrent benchmark or isolated service processing latency. An update observation that
ends while CHECKING or without a new version is not an update-peak qualification. Samples
at 250ms can miss brief peaks. Record Go version, dataset count/bytes, VM architecture,
request count, upstream mode and duration with the evidence. Existing Go benchmarks cover
cache hits/misses/concurrent requests separately using a fake upstream. The 70MiB private
memory target remains a target until native representative measurements demonstrate it.

## Release decision

5A requires passing portable checks, complete required engineering and reviewed safety.
5B additionally requires real service/token/network/recovery/browser evidence, a genuine
signed production dataset and representative Windows resource measurements. Missing any
release-blocking evidence keeps 5B blocked; no universal device protection claim is allowed.

### Separate crash/reboot procedure (operator-controlled VM only)

After passing the normal runner, retain its VM snapshot and hypervisor console. Before
any intentional crash/reboot, save fresh `network adapters` JSON and the prepared journal.
The runner's prior PASS does not cover this new scenario. Use installed binaries from an
elevated console in that same controlled VM:

```powershell
# Save BEFORE activation; do not use this on a primary computer.
.\aegisctl.exe --json network adapters | Set-Content .\crash-before.json
.\aegisctl.exe --yes network activate
# Confirm activation succeeded and save its status/transaction ID first.
.\aegisctl.exe --json network verify | Set-Content .\crash-active.json
$state=(.\aegisd.exe service status | ConvertFrom-Json)
if ($state.service -ne 'RUNNING' -or !$state.process_id) { throw 'No identified service to crash' }
Stop-Process -Id $state.process_id -Force
```

Observe SCM state and elapsed time. Installation configures one delayed restart, not a
watchdog guarantee. Once restarted, check `network status` and `network adapters`: original
source modes/static ordering must return, system_dns_configured must be false, and health
must respond. Record results against crash-before.json; do not substitute the configured
restart policy for observed recovery evidence.

If recovery has not completed, stop the service and use the independently authorized path:

```powershell
.\aegisd.exe service stop
.\aegisd.exe service recover-network --yes
# Check the exit code; on failure retain transaction.json and restore the VM snapshot.
```

For reboot, repeat the fresh baseline/activation/verification capture, then reboot that VM
using the hypervisor console. After login, capture SCM status, health, network status and
adapters. Verify exact static order/source-mode restoration before declaring success. This
is a separate observation from crash recovery. Capture evidence even when startup fails
because configuration or dataset validation fails. Never corrupt the sole recovery journal
to test a scenario without a restorable snapshot and tested out-of-band recovery.
