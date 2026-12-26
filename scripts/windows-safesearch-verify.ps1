# Read-only native qualification capture. Does NOT change adapters/browser settings.
param(
 [string]$InstallRoot="$env:ProgramFiles\AEGIS",
 [string]$OutputPath='aegis-native-verification.json',
 [ValidateRange(5,300)][int]$ObserveSeconds=60,
 [string]$NetworkClass='UNRECORDED',
 [switch]$VerifyDNS,
 [switch]$RecordBrowser
)
$ErrorActionPreference='Stop'
$ctl=Join-Path $InstallRoot 'aegisctl.exe'
$daemon=Join-Path $InstallRoot 'aegisd.exe'
function Control([string[]]$Arguments){
 $text=(& $ctl --json @Arguments | Out-String)
 if ($LASTEXITCODE -ne 0){throw "Control operation failed: $Arguments"}
 return ($text | ConvertFrom-Json)
}
$service=(& $daemon service status | Out-String | ConvertFrom-Json)
if ($LASTEXITCODE -ne 0 -or $service.service -ne 'RUNNING'){throw 'Running installed service required'}
$before=Get-Process -Id $service.process_id
$os=Get-CimInstance -ClassName Win32_OperatingSystem
$report=[ordered]@{
 CapturedAtUTC=[DateTime]::UtcNow.ToString('o')
 WindowsVersion=$os.Version
 WindowsBuild=$os.BuildNumber
 WindowsCaption=$os.Caption
 NetworkClass=$NetworkClass
 ServiceState=$service.service
 Health=(Control -Arguments @('health')).result
 SafeSearchBefore=(Control -Arguments @('safesearch','status')).result
 GoRuntimeBefore=(Control -Arguments @('resources')).result
 NativeCheckScope='Operator-run capture; not automatic browser enforcement evidence'
}
if ($VerifyDNS){$report.SafeSearchProbe=(Control -Arguments @('safesearch','verify')).result}
$cpuBefore=(Get-Process -Id $service.process_id).TotalProcessorTime.TotalSeconds
$peakPrivate=0L;$peakWorkingSet=0L;$timer=[Diagnostics.Stopwatch]::StartNew()
1..$ObserveSeconds | ForEach-Object {
 Start-Sleep -Seconds 1
 $p=Get-Process -Id $service.process_id
 $peakPrivate=[Math]::Max($peakPrivate,$p.PrivateMemorySize64)
 $peakWorkingSet=[Math]::Max($peakWorkingSet,$p.WorkingSet64)
}
$timer.Stop();$after=Get-Process -Id $service.process_id
$report.Idle=[ordered]@{
 ObservationSeconds=$timer.Elapsed.TotalSeconds
 PeakPrivateMiB=$peakPrivate/1MB
 PeakWorkingSetMiB=$peakWorkingSet/1MB
 OneLogicalCPUPercent=(($after.TotalProcessorTime.TotalSeconds-$cpuBefore)/$timer.Elapsed.TotalSeconds)*100
 Workload='Operator must keep machine/service idle; DNS verification excluded from timed observation'
}
$report.GoRuntimeAfter=(Control -Arguments @('resources')).result
$report.SafeSearchAfter=(Control -Arguments @('safesearch','status')).result
$report.Browser=@{ Result='UNVERIFIED'; EvidenceKind='NONE' }
if ($RecordBrowser){
 $report.Browser=[ordered]@{
  EvidenceKind='OPERATOR_REPORTED_NOT_AUTOMATICALLY_VERIFIED'
  Browser=Read-Host 'Browser name (Chrome/Edge/Firefox/Brave)'
  BrowserVersion=Read-Host 'Exact browser version'
  DNSMode=Read-Host 'System/Secure DNS/custom provider and observed transport'
  PrivateMode=Read-Host 'Normal or private browsing mode'
  VPNProxy=Read-Host 'VPN/proxy disabled or enabled (no private server details)'
  IPv6=Read-Host 'IPv6 network condition'
  Provider=Read-Host 'Google or Bing'
  LockResult=Read-Host 'Provider settings-page locked on / unlocked / unavailable'
  CacheCondition=Read-Host 'Fresh browser process or cached session'
  RecoveryResult=Read-Host 'Result from separately authorized DNS restoration test, or NOT_TESTED'
 }
}
# UTF-8 without BOM, no browsing history or sensitive payloads.
[IO.File]::WriteAllText([IO.Path]::GetFullPath($OutputPath),($report | ConvertTo-Json -Depth 15),(New-Object Text.UTF8Encoding($false)))
Write-Output "Saved qualification capture: $OutputPath"
