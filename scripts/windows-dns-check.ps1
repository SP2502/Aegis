# Changes network settings. Refuses physical/unidentified hosts and missing recovery evidence.
param(
 [switch]$DisposableVM,
 [switch]$AllowNetworkChanges,
 [string]$RecoveryPlan,
 [string]$OutputPath='aegis-network-acceptance.json',
 [string]$Bin='C:\Program Files\AEGIS'
)
$ErrorActionPreference='Stop'
if (!$DisposableVM -or !$AllowNetworkChanges) { throw 'Both -DisposableVM and -AllowNetworkChanges are required.' }
$identity=[Security.Principal.WindowsIdentity]::GetCurrent()
if (!(New-Object Security.Principal.WindowsPrincipal($identity)).IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)) { throw 'Elevated administrator required' }
$machine=Get-CimInstance Win32_ComputerSystem
$product=Get-CimInstance Win32_ComputerSystemProduct
if (($machine.Manufacturer+' '+$machine.Model) -notmatch 'Virtual Machine|VMware|VirtualBox|KVM|QEMU|Parallels|Xen|HVM domU') {
 throw 'Recognized virtual-machine hardware required; CI environment variables are insufficient.'
}
if (!$RecoveryPlan -or !(Test-Path -LiteralPath $RecoveryPlan -PathType Leaf)) { throw 'Machine-specific recovery plan JSON required' }
$plan=Get-Content -LiteralPath $RecoveryPlan -Raw | ConvertFrom-Json
if ($plan.machine_uuid -ne $product.UUID -or !$product.UUID -or [string]::IsNullOrWhiteSpace($plan.snapshot_reference) -or $plan.recovery_procedure_tested -ne $true) {
 throw 'Recovery plan must match this VM UUID, name a restorable snapshot, and attest a tested out-of-band recovery procedure.'
}
foreach($binary in @('aegisctl.exe','aegisd.exe')) {
 if (!(Test-Path -LiteralPath (Join-Path $Bin $binary) -PathType Leaf)) { throw "Missing binary: $binary" }
}
function Invoke-Control([string[]]$Arguments) {
 $output=(& "$Bin\aegisctl.exe" --json @Arguments | Out-String)
 if ($LASTEXITCODE -ne 0) { throw "Control failed: $Arguments" }
 $r=$output | ConvertFrom-Json
 if (!$r.success) { throw "Control rejected: $Arguments" }
 return $r.result
}
function Service-Command([string]$Operation) {
 & "$Bin\aegisd.exe" service $Operation | Out-Null
 if ($LASTEXITCODE -ne 0) { throw "Service $Operation failed" }
}
function Wait-Ready {
 $deadline=[DateTime]::UtcNow.AddSeconds(90)
 do {
  try { Invoke-Control -Arguments @('health') | Out-Null; return } catch { Start-Sleep -Milliseconds 250 }
 } while ([DateTime]::UtcNow -lt $deadline)
 throw 'Service readiness timed out'
}
function Assert-Restored($Original, $Current) {
 foreach($a in $Original) {
  $matches=@($Current | Where-Object { $_.id -eq $a.id -and $_.family -eq $a.family })
  if ($matches.Count -ne 1 -or $matches[0].mode -ne $a.mode) { throw 'Adapter identity/source mode not restored' }
  if ($a.mode -eq 'STATIC' -and (($a.servers -join ',') -cne ($matches[0].servers -join ','))) { throw 'Static DNS addresses/order not restored' }
 }
}
$report=[ordered]@{
 Schema=1; CapturedAtUTC=[DateTime]::UtcNow.ToString('o'); MachineUUID=$product.UUID
 Windows=(Get-CimInstance Win32_OperatingSystem | Select-Object Version,BuildNumber,OSArchitecture)
 RecoverySnapshotReference=$plan.snapshot_reference
 Result='INCOMPLETE'; NativeScope='Normal activation and service-stop restoration only; crash/reboot separate'
}
$before=@(Invoke-Control -Arguments @('network','adapters'))
$report.Before=$before
# Persist baseline before any network-changing command. A write error aborts the test.
$destination=[IO.Path]::GetFullPath($OutputPath)
[IO.File]::WriteAllText($destination,($report | ConvertTo-Json -Depth 15))
$failure=$null;$recoveryFailure=$null
try {
 Invoke-Control -Arguments @('network','check') | Out-Null
 $timer=[Diagnostics.Stopwatch]::StartNew()
 Invoke-Control -Arguments @('--yes','network','activate') | Out-Null
 $timer.Stop();$report.ActivationMilliseconds=$timer.Elapsed.TotalMilliseconds
 $status=Invoke-Control -Arguments @('network','verify')
 if (!$status.verified -or !$status.system_dns_configured -or $status.system_wide_enforced) { throw 'Inaccurate verification/coverage' }
 $report.Attached=$status
 $timer.Restart();Service-Command 'stop';$timer.Stop()
 $report.StopAndRestoreMilliseconds=$timer.Elapsed.TotalMilliseconds
 Service-Command 'start';Wait-Ready
 $status=Invoke-Control -Arguments @('network','status')
 if ($status.system_dns_configured) { throw 'Unexpected reattachment after restart' }
} catch { $failure=$_.Exception.Message }
finally {
 try {
  Invoke-Control -Arguments @('--yes','network','recover') | Out-Null
 } catch {
  try {
   Service-Command 'stop'
   & "$Bin\aegisd.exe" service recover-network --yes | Out-Null
   if ($LASTEXITCODE -ne 0) { throw 'Independent recovery failed; retain journal and restore VM snapshot' }
   Service-Command 'start';Wait-Ready
  } catch { $recoveryFailure=$_.Exception.Message }
 }
 try {
  $report.After=@(Invoke-Control -Arguments @('network','adapters'))
  Assert-Restored $before $report.After
  $report.Restoration='VERIFIED_SOURCE_MODE_AND_STATIC_ORDER'
 } catch { $recoveryFailure=$_.Exception.Message }
 if ($failure -or $recoveryFailure) { $report.Result='FAILED' } else { $report.Result='PASSED_FOR_RECORDED_SCOPE' }
 $report.Failure=$failure;$report.RecoveryFailure=$recoveryFailure
 [IO.File]::WriteAllText($destination,($report | ConvertTo-Json -Depth 15))
}
if ($recoveryFailure) { throw $recoveryFailure }
if ($failure) { throw $failure }
Write-Output "Acceptance evidence: $destination"
