[CmdletBinding()]
param([switch]$Apply)

$ErrorActionPreference = 'Stop'
$install = Join-Path ([Environment]::GetFolderPath('ProgramFiles')) 'AEGIS'
$data = Join-Path ([Environment]::GetFolderPath('CommonApplicationData')) 'AEGIS'
$package = Split-Path -Parent $PSScriptRoot
$uninstallKey = 'HKLM:\Software\Microsoft\Windows\CurrentVersion\Uninstall\AEGIS'
. (Join-Path $PSScriptRoot 'browser_secure_dns.ps1')
$daemon = Join-Path $install 'aegisd.exe'
$cli = Join-Path $install 'aegisctl.exe'
$items = @(
    'aegisd.exe', 'aegisctl.exe', 'aegis_desktop.exe', 'AegisUninstaller.exe',
    'flutter_windows.dll', 'screen_retriever_windows_plugin.dll',
    'window_manager_plugin.dll', 'data', 'scripts\uninstall_helper.ps1'
)

function Get-PayloadItem([string]$Item) {
    if ($Item -in 'aegisd.exe','aegisctl.exe') { return Join-Path $package "bin\$Item" }
    return Join-Path $package $Item
}

function Invoke-Checked([string]$Program, [string[]]$Arguments) {
    $lines = & $Program @Arguments
    if ($LASTEXITCODE -ne 0) { throw "AEGIS command failed ($LASTEXITCODE): $($Arguments -join ' ')" }
    $lines
}

function Read-Status([string[]]$Command) {
    $reply = Invoke-Checked $cli (@('--json') + $Command) | ConvertFrom-Json
    if (!$reply.success) { throw "AEGIS did not confirm $($Command -join ' ')." }
    $reply.result
}

function Assert-RegularItem([string]$Path) {
    $item = Get-Item -LiteralPath $Path -Force
    if ($item.Attributes -band [IO.FileAttributes]::ReparsePoint) {
        throw "Update requires a regular file or directory: $Path"
    }
}

function Assert-Eligible {
    $service = Get-Service -Name AEGIS -ErrorAction SilentlyContinue
    $image = Get-ItemPropertyValue -LiteralPath 'HKLM:\SYSTEM\CurrentControlSet\Services\AEGIS' -Name ImagePath -ErrorAction SilentlyContinue
    $configPath = Join-Path $data 'config.json'
    $prefix = '"' + $daemon + '" service run --config '
    if (!$service -or $service.Status -ne 'Running' -or
        $image -notin @(($prefix + $configPath), ($prefix + '"' + $configPath + '"'))) {
        throw 'A running Aegis service installed in Program Files is required.'
    }
    Assert-RegularItem $install
    Assert-RegularItem (Join-Path $install 'scripts')
    Assert-RegularItem $data
    foreach ($item in $items) {
        Assert-RegularItem (Join-Path $install $item)
        Assert-RegularItem (Get-PayloadItem $item)
    }
    if ($package -eq $install -or $package.StartsWith($install + '\', [StringComparison]::OrdinalIgnoreCase)) {
        throw 'Extract the new package outside the installed Aegis folder.'
    }
    $network = Read-Status @('network', 'status')
    if ($network.recovery_required -ne $false) {
        throw 'Update paused because Windows DNS recovery is pending. Finish recovery first.'
    }
    if (Test-DnsAttached $network) { return $true }
    # Off for any reason, including a failed resume, is safe to restart.
    if ($network.system_dns_configured -ne $false) {
        throw "Update paused because Windows DNS filtering is not in a settled state ($($network.reason_code))."
    }
    return $false
}

function Test-DnsAttached($Network) {
    $Network.state -eq 'PARTIAL' -and $Network.verified -eq $true -and $Network.system_dns_configured -eq $true
}

# Stopping the service returns the original DNS. It reattaches on start only if
# that was allowed when filtering was turned on.
function Assert-DnsResumes {
    $journal = Get-Content -LiteralPath (Join-Path $data 'network\transaction.json') -Raw | ConvertFrom-Json
    # Behind a supported VPN the adapters are released, so the phase is INACTIVE.
    if ($journal.phase -notin 'ACTIVE','INACTIVE' -or $journal.resume_on_restart -ne $true) {
        throw 'Windows DNS filtering is on but is not set to resume after a restart. Run "aegisctl --yes network deactivate", update, then turn filtering on again.'
    }
}

function Wait-DnsAttached {
    $deadline = [datetime]::UtcNow.AddSeconds(30)
    do {
        $network = Read-Status @('network', 'status')
        if (Test-DnsAttached $network) { return }
        Start-Sleep -Seconds 1
    } while ([datetime]::UtcNow -lt $deadline)
    throw "Windows DNS filtering did not resume ($($network.reason_code))."
}

$attached = Assert-Eligible
if (!$Apply) {
    Write-Output 'Update is eligible. It will replace the app and service files, keep a rollback copy, and preserve the installed policy.'
    if ($attached) { Write-Output 'DNS filtering pauses while the service restarts, then resumes.' }
    else { Write-Output 'Windows DNS filtering is off right now. Check it in Aegis after updating.' }
    Write-Output 'A locked Commitment Guard still blocks the update; that is checked with administrator approval.'
    return
}

$principal = [Security.Principal.WindowsPrincipal]::new([Security.Principal.WindowsIdentity]::GetCurrent())
if (!$principal.IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)) {
    throw 'Run the update with Windows administrator approval.'
}
if (Get-Process -Name aegis_desktop,AegisUninstaller -ErrorAction SilentlyContinue) {
    throw 'Close Aegis Desktop and any uninstaller window before applying the update.'
}

$mutex = [Threading.Mutex]::new($false, 'Global\AEGIS.SetupWriter.v1')
$owned = $false
$id = [Guid]::NewGuid().ToString('N')
$staging = Join-Path $install "Update-Staged-$id"
$backup = Join-Path $install "Update-Backup-$id"
$replaced = [Collections.Generic.List[string]]::new()
$saved = [Collections.Generic.List[string]]::new()
$stopped = $false
$startedReplacement = $false
$stopRequested = $false
$updated = $false
try {
    try { $owned = $mutex.WaitOne(0) }
    catch [Threading.AbandonedMutexException] { $owned = $true }
    if (!$owned) { throw 'Another Aegis setup or repair is running.' }
    $attached = Assert-Eligible
    if ($attached) { Assert-DnsResumes }
    if ((Read-Status @('commitment','status')).locked -ne $false) {
        throw 'The Commitment Guard is locked, so the service cannot be stopped for an update.'
    }
    foreach ($folder in @($staging, $backup)) {
        New-Item -ItemType Directory -Path (Join-Path $folder 'scripts') | Out-Null
    }
    foreach ($item in $items) {
        Copy-Item -LiteralPath (Get-PayloadItem $item) -Destination (Join-Path $staging $item) -Recurse
    }
    $aclTool = Join-Path ([Environment]::SystemDirectory) 'icacls.exe'
    Invoke-Checked $aclTool @($staging, '/setowner', '*S-1-5-32-544', '/T') | Out-Null
    Invoke-Checked (Join-Path $staging 'aegisd.exe') @('config','validate','--config',(Join-Path $data 'config.json')) | Out-Null
    $policyBefore = (Read-Status @('commitment','status')) | ConvertTo-Json -Depth 8 -Compress
    if ((Assert-Eligible) -ne $attached) { throw 'Windows DNS filtering changed during the update. Try again.' }
    $stopRequested = $true
    Invoke-Checked $daemon @('service','stop') | Out-Null
    $stopped = $true
    foreach ($item in $items) {
        Move-Item -LiteralPath (Join-Path $install $item) -Destination (Join-Path $backup $item)
        $saved.Add($item)
        Move-Item -LiteralPath (Join-Path $staging $item) -Destination (Join-Path $install $item)
        $replaced.Add($item)
    }
    $startedReplacement = $true
    Invoke-Checked $daemon @('service','start') | Out-Null
    $health = Read-Status @('health')
    $policyAfter = (Read-Status @('commitment','status')) | ConvertTo-Json -Depth 8 -Compress
    if ($health.service_state -ne 'RUNNING' -or !$health.dns_running -or $policyAfter -ne $policyBefore) {
        throw 'The updated service could not confirm health and the existing Commitment Guard.'
    }
    if ($attached) { Wait-DnsAttached }
    $updated = $true
    Remove-Item -LiteralPath $staging -Recurse -Force -ErrorAction SilentlyContinue

    # Settings that Setup makes and older installs lack. The update itself is done.
    & (Join-Path ([Environment]::SystemDirectory) 'sc.exe') failure AEGIS 'reset=' 86400 'actions=' restart/60000 | Out-Null
    if ($LASTEXITCODE -ne 0) { Write-Warning 'The crash-restart setting could not be updated.' }
    # Older installs waited about two minutes after Windows started.
    & (Join-Path ([Environment]::SystemDirectory) 'sc.exe') config AEGIS 'start=' auto 'depend=' Dnscache | Out-Null
    if ($LASTEXITCODE -ne 0) { Write-Warning 'The start-with-Windows setting could not be updated.' }
    if ($attached -or (Test-DnsAttached (Read-Status @('network','status')))) {
        try {
            # Uninstall undoes only what is recorded here, so do nothing without the record.
            $record = Get-ItemProperty -LiteralPath $uninstallKey
            $changed = @(Disable-BrowserSecureDns)
            if ($changed) {
                $all = [string[]]@(@($record.BrowserPolicies) + $changed | Where-Object { $_ } | Select-Object -Unique)
                Set-ItemProperty -LiteralPath $uninstallKey -Name BrowserPolicies -Value $all -Type MultiString
                Write-Output "Secure DNS turned off in: $($changed -join ', '). Restart those browsers."
            }
        } catch {
            Write-Warning "Browser secure DNS could not be turned off: $($_.Exception.Message)"
        }
    }
    Write-Output 'Aegis updated. Open AEGIS Desktop from Start.'
    Write-Output "Rollback files are in $backup"
} catch {
    $failure = $_.Exception.Message
    if (!$stopped) {
        # Nothing was replaced; drop the unused copies.
        foreach ($folder in @($staging, $backup)) {
            if (Test-Path -LiteralPath $folder) { Remove-Item -LiteralPath $folder -Recurse -Force -ErrorAction SilentlyContinue }
        }
        if ($stopRequested -and (Get-Service -Name AEGIS).Status -ne 'Running') {
            try { Invoke-Checked $daemon @('service','start') | Out-Null }
            catch { $failure += ' The Aegis service is not running. Start it or restart Windows.' }
        }
    } elseif (!$updated) {
        try {
            if ($startedReplacement -and (Get-Service -Name AEGIS).Status -ne 'Stopped') {
                Invoke-Checked $daemon @('service','stop') | Out-Null
            }
            foreach ($item in $replaced) {
                Move-Item -LiteralPath (Join-Path $install $item) -Destination (Join-Path $staging $item)
            }
            foreach ($item in $saved) {
                Move-Item -LiteralPath (Join-Path $backup $item) -Destination (Join-Path $install $item)
            }
            Invoke-Checked $daemon @('service','start') | Out-Null
            $failure += ' The previous version was restarted.'
            if ($attached) {
                try { Wait-DnsAttached; $failure += ' DNS filtering is on.' }
                catch { $failure += ' DNS filtering is OFF. Turn it on again in Aegis.' }
            }
        } catch {
            $failure += " Automatic rollback stopped. Original files are in $backup."
        }
    }
    throw $failure
} finally {
    if ($owned) { $mutex.ReleaseMutex() }
    $mutex.Dispose()
}
