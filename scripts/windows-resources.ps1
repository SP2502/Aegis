# Observes only the installed service. DatasetUpdate explicitly queues a signed update.
param(
 [string]$InstallRoot="$env:ProgramFiles\AEGIS",
 [ValidateSet('Idle','DNSLoad','DatasetUpdate')][string]$Workload='Idle',
 [ValidateRange(5,300)][int]$Seconds=60,
 [ValidateRange(1,10000)][int]$Requests=1000,
 [ValidateRange(1,65535)][int]$DNSPort=5353,
 [switch]$AllowDatasetUpdate,
 [string]$OutputPath='aegis-resources.json'
)
$ErrorActionPreference='Stop'
$ctl=Join-Path $InstallRoot 'aegisctl.exe';$daemon=Join-Path $InstallRoot 'aegisd.exe'
function Control([string[]]$Arguments) {
 $text=(& $ctl --json @Arguments | Out-String)
 if ($LASTEXITCODE -ne 0) { throw 'Control request failed' }
 $r=$text | ConvertFrom-Json
 if (!$r.success) { throw 'Backend rejected request' }
 return $r.result
}
if ($Workload -eq 'DatasetUpdate' -and !$AllowDatasetUpdate) { throw '-AllowDatasetUpdate required for update workload' }
$status=(& $daemon service status | Out-String | ConvertFrom-Json)
if ($LASTEXITCODE -ne 0 -or $status.service -ne 'RUNNING') { throw 'Running installed service required' }
$serviceId=[int]$status.process_id
$initial=Get-Process -Id $serviceId
$cpu=$initial.TotalProcessorTime.TotalSeconds
$report=[ordered]@{
 CapturedAtUTC=[DateTime]::UtcNow.ToString('o'); Workload=$Workload
 Windows=(Get-CimInstance Win32_OperatingSystem | Select-Object Version,BuildNumber,OSArchitecture)
 CPU=(Get-CimInstance Win32_Processor | Select-Object Name,NumberOfLogicalProcessors)
 RuntimeBefore=(Control -Arguments @('resources')); DatasetBefore=(Control -Arguments @('intelligence','status'))
 Scope='Installed service only; sampled memory peaks, no Flutter. DNS load includes local network and upstream latency.'
}
$job=$null;$samples=@();$cpu=(Get-Process -Id $serviceId).TotalProcessorTime.TotalSeconds
$timer=[Diagnostics.Stopwatch]::StartNew()
try {
 if ($Workload -eq 'DatasetUpdate') { $report.UpdateQueue=(Control -Arguments @('intelligence','update')) }
 if ($Workload -eq 'DNSLoad') {
  $job=Start-Job -ArgumentList $Requests,$DNSPort,$Seconds -ScriptBlock {
   param($count,$port,$duration)
   $client=New-Object Net.Sockets.UdpClient
   $client.Client.ReceiveTimeout=1000
   $client.Connect('127.0.0.1',$port)
   # Fixed example.com A packet, unrelated to browsing history.
   [byte[]]$packet=0x41,0x45,1,0,0,1,0,0,0,0,0,0,7,101,120,97,109,112,108,101,3,99,111,109,0,0,1,0,1
   $remote=New-Object Net.IPEndPoint([Net.IPAddress]::Any,0)
   $elapsed=[Diagnostics.Stopwatch]::StartNew();$ok=0;$failed=0;$latencies=@()
   try {
    for($i=0;$i -lt $count -and $elapsed.Elapsed.TotalSeconds -lt $duration;$i++) {
     $packet[0]=[byte](($i -shr 8) -band 255);$packet[1]=[byte]($i -band 255)
     $query=[Diagnostics.Stopwatch]::StartNew()
     try {
      [void]$client.Send($packet,$packet.Length)
      $answer=$client.Receive([ref]$remote)
      if ($answer.Length -lt 12 -or $answer[0] -ne $packet[0] -or $answer[1] -ne $packet[1] -or ($answer[3] -band 15) -ne 0) { throw 'Invalid or failed DNS reply' }
      $query.Stop();$latencies+=$query.Elapsed.TotalMilliseconds;$ok++
     } catch { $failed++ }
    }
   } finally { $client.Close() }
   [pscustomobject]@{Completed=$ok;Failed=$failed;Seconds=$elapsed.Elapsed.TotalSeconds;AverageMilliseconds=($latencies | Measure-Object -Average).Average;ConcurrentClients=1}
  }
 }
 while($timer.Elapsed.TotalSeconds -lt $Seconds) {
  $process=Get-Process -Id $serviceId
  $samples+=[pscustomobject]@{Seconds=$timer.Elapsed.TotalSeconds;PrivateBytes=$process.PrivateMemorySize64;WorkingSetBytes=$process.WorkingSet64}
  Start-Sleep -Milliseconds 250
 }
 $after=Get-Process -Id $serviceId
 $timer.Stop()
 $report.ObservationSeconds=$timer.Elapsed.TotalSeconds
 $report.OneLogicalCPUPercent=(($after.TotalProcessorTime.TotalSeconds-$cpu)/$timer.Elapsed.TotalSeconds)*100
 $report.SampledPeakPrivateBytes=($samples | Measure-Object PrivateBytes -Maximum).Maximum
 $report.SampledPeakWorkingSetBytes=($samples | Measure-Object WorkingSetBytes -Maximum).Maximum
 $report.Samples=$samples
 if ($job) {
  $finished=Wait-Job $job -Timeout 5
  if (!$finished -or $job.State -ne 'Completed') { throw 'DNS workload did not complete' }
  $report.DNSWorkload=Receive-Job $job -ErrorAction Stop
 }
 $report.RuntimeAfter=(Control -Arguments @('resources'))
 $report.DatasetAfter=(Control -Arguments @('intelligence','status'))
 $report.Result='CAPTURED_NOT_AN_ACCEPTANCE_DECISION'
} finally {
 if ($job) { Stop-Job $job -ErrorAction SilentlyContinue;Remove-Job $job -Force -ErrorAction SilentlyContinue }
 [IO.File]::WriteAllText([IO.Path]::GetFullPath($OutputPath),($report | ConvertTo-Json -Depth 15))
}
