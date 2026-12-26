# Captures evidence only. The operator installs and reboots the disposable VM.
[CmdletBinding()]
param(
    [Parameter(Mandatory)]
    [ValidateSet('Before', 'After')]
    [string]$Phase,
    [Parameter(Mandatory)]
    [string]$RecoveryPlan,
    [string]$BaselinePath = 'aegis-reboot-before.json',
    [string]$OutputPath
)

$ErrorActionPreference = 'Stop'

function Read-Aegis([string[]]$Command) {
    $output = & $cli --json @Command
    if ($LASTEXITCODE -ne 0) { throw "Aegis command failed: $($Command -join ' ')" }
    $reply = $output | ConvertFrom-Json
    if ($reply.success -ne $true) { throw "Aegis rejected: $($Command -join ' ')" }
    return $reply.result
}

function Assert-RebootSnapshot($Snapshot) {
    if ($Snapshot.ServiceRunning -ne $true -or $Snapshot.LocalDNSRunning -ne $true) {
        throw 'The background service and local DNS must be running.'
    }
    if ($Snapshot.NetworkVerified -ne $true -or $Snapshot.SystemDNSConfigured -ne $true -or
        $Snapshot.SystemWideEnforced -ne $false -or
        $Snapshot.NetworkScope -ne 'SAMPLED_WINDOWS_DEFAULT_DNS_PATH' -or
        $Snapshot.TransactionID -notmatch '^[0-9a-f]{32}$') {
        throw 'The sampled Windows DNS path is unverified or its scope is inaccurate.'
    }
    $boot = [DateTimeOffset]$Snapshot.BootAt
    $checked = [DateTimeOffset]$Snapshot.NetworkVerifiedAt
    $captured = [DateTimeOffset]$Snapshot.CapturedAt
    if ($checked -lt $boot -or $checked -gt $captured) {
        throw 'The DNS verification is outside this boot and capture period.'
    }
    if ($Snapshot.DatasetVerified -ne $true -or $Snapshot.DatasetVersion -le 0) {
        throw 'No verified signed dataset is loaded.'
    }
    if ($Snapshot.GuardLocked -ne $true -or $Snapshot.GuardState -ne 'COOLDOWN' -or
        $Snapshot.PendingAction -ne 'UNINSTALL' -or $Snapshot.PolicyVersion -le 0 -or
        [DateTimeOffset]$Snapshot.CooldownReadyAt -le $captured) {
        throw 'An active, unexpired self-managed uninstall cooldown is required.'
    }
}

function Assert-RebootEvidence($Before, $After) {
    Assert-RebootSnapshot $Before
    Assert-RebootSnapshot $After
    if ($Before.MachineUUID -ne $After.MachineUUID -or
        $Before.SnapshotReference -ne $After.SnapshotReference -or
        [DateTimeOffset]$After.BootAt -le [DateTimeOffset]$Before.CapturedAt) {
        throw 'Evidence must come from a new Windows boot on the same attested VM.'
    }
    if ($Before.TransactionID -eq $After.TransactionID) {
        throw 'A new DNS attachment transaction was not observed.'
    }
    if ($Before.PolicyVersion -ne $After.PolicyVersion -or
        [DateTimeOffset]$Before.CooldownReadyAt -ne [DateTimeOffset]$After.CooldownReadyAt) {
        throw 'The policy version or cooldown deadline changed during restart.'
    }
}

if (!$OutputPath) {
    $OutputPath = if ($Phase -eq 'Before') { $BaselinePath } else { 'aegis-reboot-after.json' }
}
if ($Phase -eq 'After' -and [IO.Path]::GetFullPath($OutputPath) -eq [IO.Path]::GetFullPath($BaselinePath)) {
    throw 'After evidence must have a separate path from the baseline.'
}
$machine = Get-CimInstance Win32_ComputerSystem
$product = Get-CimInstance Win32_ComputerSystemProduct
$os = Get-CimInstance Win32_OperatingSystem
$plan = Get-Content -LiteralPath $RecoveryPlan -Raw | ConvertFrom-Json
if (($machine.Manufacturer + ' ' + $machine.Model) -notmatch 'Virtual Machine|VMware|VirtualBox|KVM|QEMU|Parallels|Xen|HVM domU' -or
    !$product.UUID -or $plan.machine_uuid -ne $product.UUID -or
    [string]::IsNullOrWhiteSpace($plan.snapshot_reference) -or $plan.recovery_procedure_tested -ne $true) {
    throw 'An attested disposable VM with a tested snapshot recovery plan is required.'
}

$cli = Join-Path ([Environment]::GetFolderPath('ProgramFiles')) 'AEGIS\aegisctl.exe'
$health = Read-Aegis @('health')
$network = Read-Aegis @('network', 'status')
$guard = Read-Aegis @('commitment', 'status')
$policy = Read-Aegis @('protection', 'categories')
$capture = [pscustomobject]@{
    MachineUUID = $product.UUID
    SnapshotReference = $plan.snapshot_reference
    WindowsBuild = $os.BuildNumber
    BootAt = ([DateTimeOffset]$os.LastBootUpTime).ToUniversalTime().ToString('o')
    CapturedAt = [DateTimeOffset]::UtcNow.ToString('o')
    ServiceRunning = $health.service_state -eq 'RUNNING'
    LocalDNSRunning = $health.dns_running
    NetworkVerified = $network.verified
    SystemDNSConfigured = $network.system_dns_configured
    SystemWideEnforced = $network.system_wide_enforced
    NetworkScope = $network.verification_scope
    NetworkVerifiedAt = $network.last_verified_at
    TransactionID = $network.transaction_id
    DatasetVerified = $health.intelligence.signature_verified
    DatasetVersion = $health.intelligence.dataset_version
    GuardLocked = $guard.locked
    GuardState = $guard.state
    PendingAction = $guard.pending_action
    CooldownReadyAt = $guard.ready_at
    PolicyVersion = $policy.policy_version
    Result = 'CAPTURED'
    Failure = $null
}
try {
    if ($Phase -eq 'Before') {
        Assert-RebootSnapshot $capture
        $capture.Result = 'BASELINE_VERIFIED'
    } else {
        $baseline = Get-Content -LiteralPath $BaselinePath -Raw | ConvertFrom-Json
        if ($baseline.Result -ne 'BASELINE_VERIFIED') { throw 'The baseline did not pass.' }
        Assert-RebootEvidence $baseline $capture
        $capture.Result = 'PASSED_FOR_RECORDED_SCOPE'
    }
} catch {
    $capture.Result = 'FAILED'
    $capture.Failure = $_.Exception.Message
} finally {
    [IO.File]::WriteAllText([IO.Path]::GetFullPath($OutputPath), ($capture | ConvertTo-Json -Depth 5))
}
if ($capture.Failure) { throw $capture.Failure }
Write-Output "$($capture.Result): $OutputPath"
