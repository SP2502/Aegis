param([string]$InstallRoot = "$env:ProgramFiles\AEGIS", [switch]$AdminMutations, [switch]$Restart, [int]$ObserveSeconds = 15)
$ErrorActionPreference = 'Stop'
$ctl = Join-Path $InstallRoot 'aegisctl.exe'
$daemon = Join-Path $InstallRoot 'aegisd.exe'
function Invoke-Control([string[]]$Arguments) {
    $text = (& $ctl --json @Arguments | Out-String)
    $exit = $LASTEXITCODE
    if (-not $text.Trim()) { throw 'No structured control response' }
    $response = $text | ConvertFrom-Json
    return @{ Exit=$exit; Response=$response }
}
$health = Invoke-Control -Arguments @('health')
if ($health.Exit -ne 0 -or -not $health.Response.success) { throw 'Health request failed' }
if ($health.Response.result.system_wide_enforced) { throw 'False system-wide coverage' }
if ($AdminMutations) {
    $add = Invoke-Control -Arguments @('rules','add','phase2-qualification.example')
    if ($add.Exit -ne 0) { throw 'Authorized mutation failed' }
    $test = Invoke-Control -Arguments @('rules','test','sub.phase2-qualification.example')
    if ($test.Response.result.action -ne 'BLOCK') { throw 'Real Core rule not applied' }
    if ($Restart) {
        & $daemon service stop
        if ($LASTEXITCODE -ne 0) { throw 'Stop failed' }
        $timer = [Diagnostics.Stopwatch]::StartNew()
        & $daemon service start
        if ($LASTEXITCODE -ne 0) { throw 'Start request failed' }
        $deadline = [DateTime]::UtcNow.AddSeconds(20)
        do {
            Start-Sleep -Milliseconds 200
            $ready = Invoke-Control -Arguments @('health')
        } while ($ready.Exit -ne 0 -and [DateTime]::UtcNow -lt $deadline)
        if ($ready.Exit -ne 0) { throw 'Service did not become ready' }
        $timer.Stop()
        Write-Output "SCM start-to-health milliseconds: $($timer.Elapsed.TotalMilliseconds)"
        $again = Invoke-Control -Arguments @('rules','test','sub.phase2-qualification.example')
        if ($again.Response.result.action -ne 'BLOCK') { throw 'Restart lost persisted rule' }
    }
    $remove = Invoke-Control -Arguments @('rules','remove','phase2-qualification.example')
    if ($remove.Exit -ne 0) { throw 'Qualification rule cleanup failed' }
} else {
    $denied = Invoke-Control -Arguments @('rules','add','phase2-qualification.example')
    if ($denied.Exit -eq 0 -or $denied.Response.error.code -ne 'PERMISSION_REQUIRED') { throw 'Expected unelevated mutation rejection' }
}
$status = (& $daemon service status | Out-String | ConvertFrom-Json)
if ($status.service -ne 'RUNNING') { throw 'Service not running' }
$processId = [int]$status.process_id
$before = Get-Process -Id $processId
$cpuBefore = $before.TotalProcessorTime.TotalSeconds
$timer = [Diagnostics.Stopwatch]::StartNew()
Start-Sleep -Seconds $ObserveSeconds
$after = Get-Process -Id $processId
$timer.Stop()
[pscustomobject]@{
    PrivateMiB = $after.PrivateMemorySize64 / 1MB
    IdleObservationSeconds = $timer.Elapsed.TotalSeconds
    IdleOneLogicalCPUPercent = (($after.TotalProcessorTime.TotalSeconds - $cpuBefore) / $timer.Elapsed.TotalSeconds) * 100
    Workload = 'Website-only installed service after read/write checks, no queries during idle observation'
}
$times = @()
1..10 | ForEach-Object {
    $timer = [Diagnostics.Stopwatch]::StartNew()
    $result = Invoke-Control -Arguments @('health')
    $timer.Stop()
    if ($result.Exit -ne 0) { throw 'Round-trip failed' }
    $times += $timer.Elapsed.TotalMilliseconds
}
Write-Output "CLI end-to-end health average milliseconds (includes process startup): $(($times | Measure-Object -Average).Average)"
