[CmdletBinding(SupportsShouldProcess)]
param([switch]$Apply)

$ErrorActionPreference = 'Stop'
$programs = [Environment]::GetFolderPath('ProgramFiles')
$shared = [Environment]::GetFolderPath('CommonApplicationData')
$install = Join-Path $programs 'AEGIS'
$data = Join-Path $shared 'AEGIS'
$registry = 'HKLM:\Software\Microsoft\Windows\CurrentVersion\Uninstall\AEGIS'
$payload = Split-Path -Parent $PSScriptRoot
$lock = Join-Path $data 'commitment_lock.json'
$backupSuffix = '.LegacyBackup-' + [Guid]::NewGuid().ToString('N')
$oldInstall = $install + $backupSuffix
$oldData = $data + $backupSuffix

function Invoke-Checked([string]$Path, [string[]]$Arguments) {
    $output = & $Path @Arguments
    if ($LASTEXITCODE -ne 0) { throw "AEGIS repair command failed ($LASTEXITCODE): $($Arguments[0])" }
    $output
}

function Assert-LocalDirectory([string]$Path) {
    $dir = Get-Item -LiteralPath $Path -Force
    if (!$dir.PSIsContainer -or ($dir.Attributes -band [IO.FileAttributes]::ReparsePoint)) {
        throw "Repair requires ordinary local directories: $Path"
    }
}

function Protect-NewDirectory([string]$Path, [switch]$Desktop) {
    $grants = @('*S-1-5-18:(OI)(CI)(F)', '*S-1-5-32-544:(OI)(CI)(F)')
    if ($Desktop) { $grants += '*S-1-5-11:(OI)(CI)(RX)' }
    $aclTool = Join-Path ([Environment]::SystemDirectory) 'icacls.exe'
    Invoke-Checked $aclTool (@($Path, '/inheritance:r', '/grant:r') + $grants) | Out-Null
    Invoke-Checked $aclTool @($Path, '/setowner', '*S-1-5-32-544') | Out-Null
}

function Test-ServicePresent {
    Test-Path -LiteralPath 'HKLM:\SYSTEM\CurrentControlSet\Services\AEGIS'
}

function Find-LocalListener {
    foreach ($candidate in @(5353, 0, 0, 0)) {
        $udp = [Net.Sockets.Socket]::new('InterNetwork', 'Dgram', 'Udp')
        $tcp = [Net.Sockets.Socket]::new('InterNetwork', 'Stream', 'Tcp')
        try {
            $udp.ExclusiveAddressUse = $true
            $tcp.ExclusiveAddressUse = $true
            $loopback = [Net.IPAddress]::Loopback
            $udp.Bind([Net.IPEndPoint]::new($loopback, $candidate))
            $port = $udp.LocalEndPoint.Port
            $tcp.Bind([Net.IPEndPoint]::new($loopback, $port))
            return "127.0.0.1:$port"
        } catch {
            # A Windows feature may already own the same port on one protocol.
        } finally {
            $tcp.Dispose()
            $udp.Dispose()
        }
    }
    throw 'No free local DNS port was found for both UDP and TCP.'
}

function Assert-Repairable {
    if (Test-ServicePresent) { throw 'An Aegis service is already registered. This repair only covers a legacy setup without a service.' }
    foreach ($folder in @($programs, $shared, $install, $data)) { Assert-LocalDirectory $folder }
    if ($payload -eq $install -or $payload.StartsWith($install + '\', [StringComparison]::OrdinalIgnoreCase)) {
        throw 'Extract the new Aegis package outside the existing installation directory.'
    }
    $lockFile = Get-Item -LiteralPath $lock -Force
    if ($lockFile.PSIsContainer -or $lockFile.Length -gt 16384 -or ($lockFile.Attributes -band [IO.FileAttributes]::ReparsePoint)) {
        throw 'The saved Commitment Guard could not be validated.'
    }
    $legacy = Get-Content -LiteralPath $lock -Raw | ConvertFrom-Json
    $armedAt = [DateTimeOffset]::MinValue
    if ($legacy.lock_type -ne 'COOLDOWN' -or $legacy.armed -isnot [bool] -or !$legacy.armed -or
        $legacy.unlock_requested -isnot [bool] -or $legacy.unlock_requested -or $legacy.unlock_ready_at -or
        ($legacy.cooldown_hours -isnot [int] -and $legacy.cooldown_hours -isnot [long]) -or
        $legacy.cooldown_hours -notin @(2, 12, 24, 72) -or
        ![DateTimeOffset]::TryParse([string]$legacy.armed_at, [ref]$armedAt) -or $armedAt -gt [DateTimeOffset]::UtcNow) {
        throw 'This repair requires an armed legacy cooldown with a supported duration and no pending unlock.'
    }
    $oldConfig = Join-Path $data 'config.json'
    $legacyConfig = Get-Item -LiteralPath $oldConfig -Force
    if ($legacyConfig.PSIsContainer -or $legacyConfig.Length -gt 16384 -or ($legacyConfig.Attributes -band [IO.FileAttributes]::ReparsePoint)) {
        throw 'The legacy configuration could not be validated.'
    }
    $shape = Get-Content -LiteralPath $oldConfig -Raw | ConvertFrom-Json
    if ($shape.PSObject.Properties.Name -contains 'schema_version' -or
        ($shape.PSObject.Properties.Name | Where-Object { $_ -notin @('service','safesearch','intelligence') })) {
        throw 'The configuration format is outside the supported legacy setup.'
    }
    $upstream = @($shape.service.upstream_servers)[0]
    if ($shape.service.bind_address -ne '127.0.0.1:53' -or $upstream -isnot [string] -or
        $shape.safesearch.enabled -isnot [bool] -or $shape.safesearch.google -isnot [bool] -or
        $shape.safesearch.bing -isnot [bool]) {
        throw 'The saved DNS and SafeSearch preferences do not match this repair path.'
    }
    foreach ($name in @('bin\aegisd.exe', 'bin\aegisctl.exe', 'aegis_desktop.exe', 'AegisUninstaller.exe',
            'data\app.so', 'flutter_windows.dll', 'scripts\uninstall_helper.ps1', 'verification.pub', 'intelligence\CURRENT.json')) {
        if (!(Test-Path -LiteralPath (Join-Path $payload $name) -PathType Leaf)) {
            throw "Extract the complete Aegis package. Missing $name."
        }
    }
    $providers = @()
    if ($shape.safesearch.google) { $providers += 'google' }
    if ($shape.safesearch.bing) { $providers += 'bing' }
    [PSCustomObject]@{
        Hours = $legacy.cooldown_hours
        Upstream = $upstream
        SafeSearchEnabled = $shape.safesearch.enabled
        Providers = $providers
    }
}

function Initialize-ReplacementConfig([string]$Daemon, [string]$Config, $Plan, [string]$Listener) {
    Invoke-Checked $Daemon @('config','init','--config',$Config) | Out-Null
    Invoke-Checked $Daemon @('config','set-intelligence-trust','--config',$Config,'--repository',
        'SP2502/Aegis_Database','--public-key-file',(Join-Path $payload 'verification.pub')) | Out-Null
    $new = Get-Content -LiteralPath $Config -Raw | ConvertFrom-Json
    $new.dns.listen = $Listener
    $new.dns.upstream = $Plan.Upstream
    $new.safesearch.enabled = $Plan.SafeSearchEnabled
    $new.safesearch.providers = $Plan.Providers
    $new.commitment.state = 'ACTIVE'
    $new.commitment.last_observed = [DateTime]::UtcNow.ToString('o')
    $new.commitment | Add-Member -NotePropertyName 'cooldown_hours' -NotePropertyValue $Plan.Hours
    [IO.File]::WriteAllText($Config, ($new | ConvertTo-Json -Depth 12), [Text.UTF8Encoding]::new($false))
    Invoke-Checked $Daemon @('config','validate','--config',$Config) | Out-Null
}

$plan = Assert-Repairable
$hours = $plan.Hours
if (!$Apply) {
    Write-Output "Legacy setup found. Repair can carry forward the existing $hours-hour Commitment Guard."
    Write-Output 'Repair creates separate backups of the old app and data. Windows DNS adapter settings are kept.'
    return
}

$principal = [Security.Principal.WindowsPrincipal]::new([Security.Principal.WindowsIdentity]::GetCurrent())
if (!$principal.IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)) {
    throw 'Run legacy repair with Windows administrator approval.'
}
if (Get-Process -Name AegisInstaller,AegisUninstaller,aegis_desktop,aegis_preview,aegisd -ErrorAction SilentlyContinue) {
    throw 'Close all Aegis windows before running legacy repair.'
}
if (!$PSCmdlet.ShouldProcess($install, "Restore Aegis with the existing $hours-hour Guard and back up the earlier installation")) { return }

$setupWriter = [Threading.Mutex]::new($false, 'Global\AEGIS.SetupWriter.v1')
$writerOwned = $false
$renamedInstall = $false
$renamedData = $false
$createdInstall = $false
$createdData = $false
try {
    try { $writerOwned = $setupWriter.WaitOne(0) }
    catch [Threading.AbandonedMutexException] { $writerOwned = $true }
    if (!$writerOwned) { throw 'Another Aegis setup or repair is running.' }
    $plan = Assert-Repairable
    $hours = $plan.Hours
    $listener = Find-LocalListener
    [IO.Directory]::Move($install, $oldInstall)
    $renamedInstall = $true
    [IO.Directory]::Move($data, $oldData)
    $renamedData = $true

    New-Item -ItemType Directory -Path $install | Out-Null
    $createdInstall = $true
    Protect-NewDirectory $install -Desktop
    New-Item -ItemType Directory -Path $data | Out-Null
    $createdData = $true
    Protect-NewDirectory $data
    New-Item -ItemType Directory -Path (Join-Path $install 'scripts') | Out-Null
    foreach ($name in @('aegisd.exe','aegisctl.exe')) {
        Copy-Item -LiteralPath (Join-Path $payload "bin\$name") -Destination $install
    }
    Get-ChildItem -LiteralPath $payload -File |
        Where-Object { $_.Name -in @('flutter_windows.dll','screen_retriever_windows_plugin.dll','window_manager_plugin.dll','aegis_desktop.exe','AegisUninstaller.exe','native_assets.json') } |
        Copy-Item -Destination $install
    Copy-Item -LiteralPath (Join-Path $payload 'data') -Destination $install -Recurse
    Copy-Item -LiteralPath (Join-Path $payload 'intelligence') -Destination $data -Recurse
    Copy-Item -LiteralPath (Join-Path $payload 'scripts\uninstall_helper.ps1') -Destination (Join-Path $install 'scripts')

    $daemon = Join-Path $install 'aegisd.exe'
    $cli = Join-Path $install 'aegisctl.exe'
    $config = Join-Path $data 'config.json'
    Initialize-ReplacementConfig $daemon $config $plan $listener

    $aclTool = Join-Path ([Environment]::SystemDirectory) 'icacls.exe'
    foreach ($folder in @($install, $data)) {
        Invoke-Checked $aclTool @($folder,'/setowner','*S-1-5-32-544','/T') | Out-Null
    }
    Invoke-Checked $daemon @('service','install','--system-dns-capable') | Out-Null
    Invoke-Checked $daemon @('service','start') | Out-Null
    $health = Invoke-Checked $cli @('--json','health') | ConvertFrom-Json
    $guard = Invoke-Checked $cli @('--json','commitment','status') | ConvertFrom-Json
    if (!$health.success -or !$health.result.dns_running -or !$guard.success -or
        !$guard.result.locked -or $guard.result.cooldown_hours -ne $hours) {
        throw 'The new service did not confirm the matching cooldown and local DNS listener.'
    }
    if (!(Test-Path -LiteralPath $registry)) { New-Item -Path $registry | Out-Null }
    Set-ItemProperty -Path $registry -Name DisplayName -Value 'AEGIS Desktop'
    Set-ItemProperty -Path $registry -Name InstallLocation -Value $install
    Set-ItemProperty -Path $registry -Name UninstallString -Value ('"{0}"' -f (Join-Path $install 'AegisUninstaller.exe'))
    $menu = Join-Path ([Environment]::GetFolderPath('CommonPrograms')) 'AEGIS'
    New-Item -ItemType Directory -Path $menu -Force | Out-Null
    $shell = New-Object -ComObject WScript.Shell
    $shortcut = $shell.CreateShortcut((Join-Path $menu 'AEGIS Desktop.lnk'))
    $shortcut.TargetPath = Join-Path $install 'aegis_desktop.exe'
    $shortcut.WorkingDirectory = $install
    $shortcut.Save()
    Write-Output "Aegis Desktop repaired with the existing $hours-hour Guard."
    Write-Output 'Windows DNS attachment still needs separate verification.'
    Write-Output "Original files: $oldInstall and $oldData"
} catch {
    $failure = $_.Exception.Message
    if (!(Test-ServicePresent)) {
        try {
            if ($createdData) { [IO.Directory]::Move($data, $oldData + '.FailedRepair') }
            if ($renamedData) { [IO.Directory]::Move($oldData, $data) }
            if ($createdInstall) { [IO.Directory]::Move($install, $oldInstall + '.FailedRepair') }
            if ($renamedInstall) { [IO.Directory]::Move($oldInstall, $install) }
        } catch {
            $failure += " Automatic rollback stopped. Original locations: $oldInstall and $oldData."
        }
    } else {
        $failure += " The registered service and its Guard were retained. Original files: $oldInstall and $oldData."
    }
    throw $failure
} finally {
    if ($writerOwned) { $setupWriter.ReleaseMutex() }
    $setupWriter.Dispose()
}
