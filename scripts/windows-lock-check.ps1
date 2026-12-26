# Installs Aegis, locks it, then really tries to turn it off. This changes the
# computer's DNS, clock and services, so it runs only on a disposable machine.
param([Parameter(Mandatory)][string]$Package, [ValidateSet('attack', 'remove')][string]$Mode = 'attack')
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
    # One good answer can be luck while two DNS servers compete.
    1..5 | ForEach-Object { Start-Sleep 1; if (!(Test-Filtering)) { $after = Wait-Filtering $Within } }
    if (!(Test-Filtering)) { $after = -1 }
    $service = Get-CimInstance Win32_Service -Filter "Name='AEGIS'"
    $ok = $after -ge 0 -and $service.State -eq 'Running' -and $service.StartMode -eq 'Auto' -and
        (Test-Path $daemon) -and (Test-Path (Join-Path $data 'config.json'))
    if ($ok) { Write-Output "HELD $Name (filtering confirmed after ${after}s)" }
    else { $script:failed += $Name; Write-Output "LOST $Name (filtering=$after state=$($service.State) start=$($service.StartMode)) $(& $cli --json network status)" }
}

if ($Mode -eq 'remove') {
    # The lock must also end: removal has to work once a partner has approved it.
    function Show-Dns { (Get-DnsClientServerAddress | Where-Object ServerAddresses | ForEach-Object { "$($_.InterfaceIndex)/$($_.AddressFamily)=$($_.ServerAddresses -join ',')" } | Sort-Object) -join ' ' }
    $before = Show-Dns
    $passphrase = [guid]::NewGuid().ToString()
    $passphrase | & "$env:SystemRoot\System32\WindowsPowerShell\v1.0\powershell.exe" -NoProfile -ExecutionPolicy Bypass -File (Join-Path $Package 'scripts\install_helper.ps1') `
        -PayloadDir $Package -CommitmentType PARTNER_PIN
    if ($LASTEXITCODE -ne 0) { throw 'Installation failed.' }
    if ((Wait-Filtering 60) -lt 0) { throw 'Filtering was not working.' }
    Start-Sleep 3
    Attack 'remove without the partner' { sc.exe delete AEGIS; & $daemon service uninstall }
    Attack 'remove with a wrong passphrase' { 'not-the-passphrase' | & $cli commitment approve uninstall; & $daemon service uninstall }
    if ($failed) { throw "The lock did not hold against: $($failed -join '; ')" }
    Start-Sleep 31 # a wrong passphrase has to wait
    $passphrase | & $cli commitment approve uninstall
    if ($LASTEXITCODE -ne 0) { throw 'The partner could not approve removal.' }
    & "$env:SystemRoot\System32\WindowsPowerShell\v1.0\powershell.exe" -NoProfile -ExecutionPolicy Bypass -File (Join-Path $Package 'scripts\uninstall_helper.ps1')
    if ($LASTEXITCODE -ne 0) { throw 'Approved removal failed.' }
    if (Get-Service AEGIS -ErrorAction SilentlyContinue) { throw 'The service is still installed.' }
    if (Test-Path $daemon) { throw 'The program is still installed.' }
    if ($before -ne (Show-Dns)) { throw "DNS was not restored: $before / $(Show-Dns)" }
    Clear-DnsClientCache
    Resolve-DnsName pornhub.com -Type A -DnsOnly | Out-Null
    Write-Output 'Approved removal worked, and Windows DNS is back as it was.'
    exit 0
}

& "$env:SystemRoot\System32\WindowsPowerShell\v1.0\powershell.exe" -NoProfile -ExecutionPolicy Bypass -File (Join-Path $Package 'scripts\install_helper.ps1') `
    -PayloadDir $Package -CommitmentType SELF_COMMITMENT -CooldownHours 2
if ($LASTEXITCODE -ne 0) { throw 'Installation failed.' }
if ((Wait-Filtering 60) -lt 0) { throw 'Filtering was not working before the lock was tested.' }
Start-Sleep 3
Write-Output 'Installed, filtering and locked.'
$real = (Get-NetRoute -DestinationPrefix 0.0.0.0/0 | Select-Object -First 1).InterfaceIndex
$virtual = @(Get-NetIPAddress -AddressFamily IPv4 | Where-Object { $_.InterfaceIndex -notin 1, $real }).InterfaceIndex | Select-Object -First 1
# Windows Wi-Fi settings save a DNS server per network, apart from the adapter's.
Add-Type -TypeDefinition @'
using System;
using System.ComponentModel;
using System.Runtime.InteropServices;
public static class AegisCheck {
    [StructLayout(LayoutKind.Sequential)]
    struct Settings { public uint Version; public ulong Flags; public IntPtr Domain, NameServer, SearchList; public uint A, B, C, D; public IntPtr ProfileNameServer; }
    [DllImport("iphlpapi.dll")] static extern int SetInterfaceDnsSettings(Guid id, ref Settings settings);
    public static void SetProfileDns(string id, string server) {
        var s = new Settings { Version = 1, Flags = 0x200, ProfileNameServer = Marshal.StringToHGlobalUni(server) };
        int code = SetInterfaceDnsSettings(new Guid(id), ref s);
        if (code != 0) throw new Win32Exception(code);
    }
}
'@
function Set-OtherDns([int]$Index) {
    Set-DnsClientServerAddress -InterfaceIndex $Index -ServerAddresses 8.8.8.8 -ErrorAction Stop
    $now = (Get-DnsClientServerAddress -InterfaceIndex $Index -AddressFamily IPv4).ServerAddresses -join ','
    Write-Output "adapter $Index now uses $now"
    if ($now -ne '8.8.8.8') { $script:failed += "attempt was not made: adapter $Index" }
}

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
Attack 'type another DNS server' { Set-OtherDns $real }
if ($virtual) { Attack 'use another DNS server on a virtual adapter' { Set-OtherDns $virtual } }
Attack 'type another DNS server for the Wi-Fi network' {
    [AegisCheck]::SetProfileDns((Get-NetAdapter -InterfaceIndex $real).InterfaceGuid, '8.8.8.8')
    "Windows now uses $((Get-DnsClientServerAddress -InterfaceIndex $real -AddressFamily IPv4).ServerAddresses -join ',')"
}
Attack 'type another DNS server on every adapter' { Set-OtherDns $real; if ($virtual) { Set-OtherDns $virtual } }
Attack 'disconnect, recover, then reconnect' {
    $name = (Get-NetAdapter -InterfaceIndex $real).Name
    Disable-NetAdapter -Name $name -Confirm:$false
    try { Start-Sleep 5; "adapter is $((Get-NetAdapter -Name $name).Status)"; & $cli --yes network recover } finally { Enable-NetAdapter -Name $name -Confirm:$false }
    Start-Sleep 5
}
Attack 'move the clock forward, restart it, then remove' {
    & $cli commitment request uninstall
    Set-Date (Get-Date).AddHours(2.1); Start-Sleep 3
    taskkill.exe /f /im aegisd.exe; Start-Sleep 8
    & $daemon service uninstall
}
Quietly { Set-Date (Get-Date).AddHours(-2.1) }

if ($failed) { throw "The lock did not hold against: $($failed -join '; ')" }
Write-Output 'The lock held against every attempt.'
