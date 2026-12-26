# Installs Aegis, locks it, then really tries to turn it off. This changes the
# computer's DNS, clock and services, so it runs only on a disposable machine.
param([Parameter(Mandatory)][string]$Package)
$ErrorActionPreference = 'Stop'
if ($env:GITHUB_ACTIONS -ne 'true' -or $env:RUNNER_ENVIRONMENT -ne 'github-hosted' -or $env:AEGIS_DISPOSABLE_MACHINE -ne 'yes') {
    throw 'This check only runs on a disposable GitHub-hosted machine.'
}
$install = Join-Path $env:ProgramFiles 'AEGIS'; $data = Join-Path $env:ProgramData 'AEGIS'
$daemon = Join-Path $install 'aegisd.exe'; $cli = Join-Path $install 'aegisctl.exe'
$key = 'HKLM:\SYSTEM\CurrentControlSet\Services\AEGIS'
$failed = @()
function Quietly([scriptblock]$Attempt) {
    $ErrorActionPreference = 'Continue'
    try { & $Attempt 2>&1 | Out-String | ForEach-Object { $_.Trim() } | Where-Object { $_ } | ForEach-Object { "    $($_ -replace '\s+', ' ')".Substring(0, [Math]::Min(180, ($_ -replace '\s+', ' ').Length + 4)) } }
    catch { "    refused: $($_.Exception.Message)" }
}
function Test-Filtering {
    try { $s = & $cli --json network status 2>$null | ConvertFrom-Json } catch { return $false }
    if (!$s.success -or !$s.result.verified) { return $false }
    Clear-DnsClientCache
    try { Resolve-DnsName pornhub.com -Type A -DnsOnly -ErrorAction Stop | Out-Null; return $false }
    catch { return $_.Exception.Message -match 'does not exist' }
}
function Wait-Filtering([int]$Seconds) {
    $watch = [Diagnostics.Stopwatch]::StartNew()
    do { if (Test-Filtering) { return [int]$watch.Elapsed.TotalSeconds }; Start-Sleep 1 } while ($watch.Elapsed.TotalSeconds -lt $Seconds)
    return -1
}
function Attack([string]$Name, [scriptblock]$Attempt, [int]$Within = 90) {
    Write-Output "TRY  $Name"
    Quietly $Attempt
    $after = Wait-Filtering $Within
    $service = Get-CimInstance Win32_Service -Filter "Name='AEGIS'"
    $ok = $after -ge 0 -and $service.State -eq 'Running' -and $service.StartMode -eq 'Auto' -and
        (Test-Path $daemon) -and (Test-Path (Join-Path $data 'config.json'))
    if ($ok) { Write-Output "HELD $Name (filtering confirmed after ${after}s)" }
    else { $script:failed += $Name; Write-Output "LOST $Name (filtering=$after state=$($service.State) start=$($service.StartMode))" }
}

& "$env:SystemRoot\System32\WindowsPowerShell\v1.0\powershell.exe" -NoProfile -ExecutionPolicy Bypass -File (Join-Path $Package 'scripts\install_helper.ps1') `
    -PayloadDir $Package -CommitmentType SELF_COMMITMENT -CooldownHours 2
if ($LASTEXITCODE -ne 0) { throw 'Installation failed.' }
if ((Wait-Filtering 60) -lt 0) { throw 'Filtering was not working before the lock was tested.' }
Start-Sleep 3
Write-Output 'Installed, filtering and locked.'
$adapters = @(Get-NetAdapter | Where-Object Status -eq 'Up')

Attack 'stop the service' { sc.exe stop AEGIS; Stop-Service AEGIS -Force }
Attack 'disable the service' { sc.exe config AEGIS start= disabled }
Attack 'delete the service' { sc.exe delete AEGIS }
Attack 'change the service permissions' { sc.exe sdset AEGIS 'D:(A;;GA;;;BA)' }
Attack 'disable it in the registry' { Set-ItemProperty $key -Name Start -Value 4 }
Attack 'end the process' { taskkill.exe /f /im aegisd.exe }
Attack 'end the process, then rename the program' { taskkill.exe /f /im aegisd.exe; Rename-Item $daemon 'x.exe' }
Attack 'delete the program folder' { Remove-Item $install -Recurse -Force }
Attack 'delete the settings' { Remove-Item (Join-Path $data 'config.json') -Force; Remove-Item (Join-Path $data 'network') -Recurse -Force }
Attack 'edit the settings' { Set-Content (Join-Path $data 'config.json') '{}' }
Attack 'change the folder permissions' { icacls.exe $install /grant 'Administrators:(OI)(CI)F'; icacls.exe $data /grant 'Administrators:(OI)(CI)F' }
Attack 'use the uninstaller' { & $daemon service uninstall }
Attack 'turn filtering off' { & $cli --yes network deactivate }
Attack 'use emergency recovery' { & $cli --yes network recover }
Attack 'unblock adult sites' { & $cli protection disable adult }
Attack 'turn safe search off' { & $cli safesearch disable }
Attack 'type another DNS server' { $adapters | ForEach-Object { Set-DnsClientServerAddress -InterfaceIndex $_.ifIndex -ServerAddresses 8.8.8.8 } }
Attack 'move the clock forward, restart it, then remove' {
    & $cli commitment request uninstall
    Set-Date (Get-Date).AddHours(2.1); Start-Sleep 3
    taskkill.exe /f /im aegisd.exe; Start-Sleep 8
    & $daemon service uninstall
}
Quietly { Set-Date (Get-Date).AddHours(-2.1) }

if ($failed) { throw "The lock did not hold against: $($failed -join '; ')" }
Write-Output 'The lock held against every attempt.'
