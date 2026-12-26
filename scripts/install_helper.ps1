param(
    [string]$InstallDir = "C:\Program Files\AEGIS",
    [string]$DataDir = "C:\ProgramData\AEGIS",
    [string]$PayloadDir = "",
    [ValidateSet("SELF_COMMITMENT", "PARTNER_PIN", "NONE")]
    [string]$CommitmentType = "SELF_COMMITMENT",
    [ValidateSet(2, 12, 24, 72)]
    [int]$CooldownHours = 2,
    [string]$Categories = "adult,malware,phishing,gambling"
)

$ErrorActionPreference = "Stop"
$OutputEncoding = [System.Text.UTF8Encoding]::new($false)
[Console]::InputEncoding = $OutputEncoding

function Emit-Progress([int]$Percent, [string]$Message) {
    Write-Output "PROGRESS: $Percent : $Message"
}

function Invoke-Aegis([string]$File, [string[]]$Command) {
    $result = & $File @Command
    if ($LASTEXITCODE -ne 0) {
        throw "AEGIS command failed ($LASTEXITCODE): $($Command -join ' ')"
    }
    return $result
}

function Read-Aegis([string[]]$Command) {
    $response = Invoke-Aegis $cli (@('--json') + $Command) | ConvertFrom-Json
    if (-not $response.success) { throw "AEGIS did not confirm $($Command -join ' ')" }
    return $response.result
}

. (Join-Path $PSScriptRoot 'browser_secure_dns.ps1')

$setupWriter = $null
$writerOwned = $false
$createdInstall = $false
$guardConfirmed = $false
$networkAttached = $false
try {
    $setupWriter = [Threading.Mutex]::new($false, 'Global\AEGIS.SetupWriter.v1')
    try { $writerOwned = $setupWriter.WaitOne(0) }
    catch [Threading.AbandonedMutexException] { $writerOwned = $true }
    if (!$writerOwned) {
        [Console]::Error.WriteLine('Another Aegis setup or repair is running.')
        exit 24
    }
    $expectedInstall = Join-Path ([Environment]::GetFolderPath("ProgramFiles")) "AEGIS"
    $expectedData = Join-Path ([Environment]::GetFolderPath("CommonApplicationData")) "AEGIS"
    if ([IO.Path]::GetFullPath($InstallDir) -ne $expectedInstall -or [IO.Path]::GetFullPath($DataDir) -ne $expectedData) {
        throw "Setup requires the canonical Windows AEGIS paths."
    }
    if (Test-Path -LiteralPath (Join-Path $DataDir 'commitment_lock.json')) {
        [Console]::Error.WriteLine('Setup found legacy Commitment Guard data from an earlier Aegis installation.')
        exit 23
    }
    if ((Test-Path -LiteralPath $InstallDir) -or (Get-Service AEGIS -ErrorAction SilentlyContinue)) {
        [Console]::Error.WriteLine('Setup found an existing Aegis installation folder or service.')
        exit 23
    }
    if (!$PayloadDir) { $PayloadDir = Split-Path -Parent $PSScriptRoot }
    $selected = @($Categories.Split(',') | Where-Object { $_ })
    $known = @("adult", "malware", "phishing", "gambling")
    foreach ($category in $selected) {
        if ($category -notin $known) { throw "Unknown protection category." }
    }
    if ($CommitmentType -ne "NONE" -and "adult" -notin $selected) {
        throw "Enable adult filtering before enrolling a Commitment Guard."
    }
    if ($CommitmentType -eq "PARTNER_PIN") {
        $partnerSecret = [Console]::In.ReadLine()
        if (!$partnerSecret -or [Text.Encoding]::UTF8.GetByteCount($partnerSecret) -lt 12 -or
            [Text.Encoding]::UTF8.GetByteCount($partnerSecret) -gt 128) {
            throw "A partner passphrase of 12 to 128 bytes is required."
        }
    }
    $required = @(
        'bin\aegisd.exe', 'bin\aegisctl.exe', 'aegis_desktop.exe', 'AegisUninstaller.exe',
        'flutter_windows.dll', 'data', 'verification.pub', 'scripts\uninstall_helper.ps1',
        'scripts\browser_secure_dns.ps1'
    )
    foreach ($entry in $required) {
        if (!(Test-Path -LiteralPath (Join-Path $PayloadDir $entry))) { throw "Missing package file: $entry" }
    }

    Emit-Progress 15 "Preparing protected AEGIS directories."
    New-Item -ItemType Directory -Path $InstallDir | Out-Null
    $createdInstall = $true
    Invoke-Aegis "$env:SystemRoot\System32\icacls.exe" @($InstallDir, '/inheritance:r', '/grant:r',
        '*S-1-5-18:(OI)(CI)(F)', '*S-1-5-32-544:(OI)(CI)(F)', '*S-1-5-11:(OI)(CI)(RX)') | Out-Null
    New-Item -ItemType Directory -Path (Join-Path $InstallDir 'scripts') | Out-Null

    Emit-Progress 30 "Installing the Go service and desktop files."
    foreach ($name in @('aegisd.exe', 'aegisctl.exe')) {
        Copy-Item -LiteralPath (Join-Path $PayloadDir "bin\$name") -Destination $InstallDir
    }
    Get-ChildItem -LiteralPath $PayloadDir -File | Where-Object {
        $_.Name -in @('flutter_windows.dll', 'screen_retriever_windows_plugin.dll', 'window_manager_plugin.dll',
            'aegis_desktop.exe', 'AegisUninstaller.exe', 'native_assets.json')
    } | Copy-Item -Destination $InstallDir
    Copy-Item -LiteralPath (Join-Path $PayloadDir 'data') -Destination $InstallDir -Recurse
    Copy-Item -LiteralPath (Join-Path $PayloadDir 'scripts\uninstall_helper.ps1') -Destination (Join-Path $InstallDir 'scripts')
    Invoke-Aegis "$env:SystemRoot\System32\icacls.exe" @($InstallDir, '/setowner', '*S-1-5-32-544', '/T') | Out-Null

    $daemon = Join-Path $InstallDir 'aegisd.exe'
    $cli = Join-Path $InstallDir 'aegisctl.exe'
    $config = Join-Path $DataDir 'config.json'
    Emit-Progress 45 "Provisioning service configuration and the packaged dataset trust anchor."
    Invoke-Aegis $daemon @('service', 'install', '--system-dns-capable', '--upstream', '1.1.1.3:53') | Out-Null
    Invoke-Aegis $daemon @('config', 'set-intelligence-trust', '--config', $config, '--repository',
        'SP2502/Aegis_Database', '--public-key-file', (Join-Path $PayloadDir 'verification.pub')) | Out-Null
    $seed = Join-Path $PayloadDir 'intelligence'
    $intelligenceDir = Join-Path $DataDir 'intelligence'
    if ((Test-Path -LiteralPath (Join-Path $seed 'CURRENT.json')) -and !(Test-Path -LiteralPath $intelligenceDir)) {
        Copy-Item -LiteralPath $seed -Destination $intelligenceDir -Recurse
    }
    Invoke-Aegis $daemon @('service', 'start') | Out-Null
    $health = Read-Aegis @('health')
    if (!$health.dns_running) { throw "The local DNS listener is unavailable." }
    foreach ($category in $known) {
        $operation = if ($category -in $selected) { 'enable' } else { 'disable' }
        Read-Aegis @('protection', $operation, $category) | Out-Null
    }
    Read-Aegis @('safesearch', 'enable', 'google', 'bing', 'duckduckgo', 'brave', 'ecosia') | Out-Null

    Emit-Progress 65 "Waiting for the verified domain dataset."
    $deadline = [datetime]::UtcNow.AddMinutes(2)
    do {
        $dataset = Read-Aegis @('intelligence', 'status')
        if ($dataset.available -and $dataset.signature_verified) { break }
        if ([datetime]::UtcNow -ge $deadline -or $dataset.update_status -eq 'FAILED') {
            throw "A signed domain dataset could not be loaded ($($dataset.last_error_code))."
        }
        Start-Sleep -Milliseconds 300
    } while ($true)

    Emit-Progress 80 "Verifying SafeSearch and journaled Windows DNS routing."
    $safe = Read-Aegis @('safesearch', 'verify')
    if ($safe.enforcement_state -ne 'PARTIALLY_ENFORCED') {
        # A smaller provider being unreachable must not stop the installation.
        Read-Aegis @('safesearch', 'enable', 'google', 'bing') | Out-Null
        $safe = Read-Aegis @('safesearch', 'verify')
    }
    if ($safe.enforcement_state -ne 'PARTIALLY_ENFORCED') {
        throw "Local SafeSearch verification did not pass."
    }
    $network = Read-Aegis @('--yes', 'network', 'activate', '--resume-on-restart')
    $networkAttached = [bool]$network.verified
    if (!$network.verified) { throw "Windows DNS routing could not be verified." }

    Emit-Progress 92 "Enrolling the selected Commitment Guard."
    switch ($CommitmentType) {
        'SELF_COMMITMENT' { Read-Aegis @('commitment', 'arm-cooldown', "$CooldownHours") | Out-Null }
        'PARTNER_PIN' {
            $partnerSecret | & $cli commitment arm-partner | Out-Null
            $partnerSecret = $null
            if ($LASTEXITCODE -ne 0) { throw "Partner enrollment failed." }
        }
    }
    $guard = Read-Aegis @('commitment', 'status')
    if ([bool]$guard.locked -ne ($CommitmentType -ne 'NONE')) { throw "The Guard did not confirm enrollment." }
    $guardConfirmed = $true

    $uninstallReg = 'HKLM:\Software\Microsoft\Windows\CurrentVersion\Uninstall\AEGIS'
    New-Item -Path $uninstallReg -Force | Out-Null
    Set-ItemProperty -Path $uninstallReg -Name DisplayName -Value 'AEGIS Desktop'
    Set-ItemProperty -Path $uninstallReg -Name UninstallString -Value ('"{0}"' -f (Join-Path $InstallDir 'AegisUninstaller.exe'))
    Set-ItemProperty -Path $uninstallReg -Name InstallLocation -Value $InstallDir
    $shell = New-Object -ComObject WScript.Shell
    $menu = Join-Path ([Environment]::GetFolderPath('CommonPrograms')) 'AEGIS'
    New-Item -ItemType Directory -Path $menu -Force | Out-Null
    $shortcut = $shell.CreateShortcut((Join-Path $menu 'AEGIS Desktop.lnk'))
    $shortcut.TargetPath = Join-Path $InstallDir 'aegis_desktop.exe'
    $shortcut.WorkingDirectory = $InstallDir
    $shortcut.Save()
    $desktop = $shell.CreateShortcut((Join-Path ([Environment]::GetFolderPath('CommonDesktopDirectory')) 'AEGIS Desktop.lnk'))
    $desktop.TargetPath = Join-Path $InstallDir 'aegis_desktop.exe'
    $desktop.WorkingDirectory = $InstallDir
    $desktop.Save()

    Emit-Progress 95 "Turning off secure DNS in Chrome, Edge, Brave and Firefox."
    try {
        $changed = @(Disable-BrowserSecureDns)
        Set-ItemProperty -Path $uninstallReg -Name BrowserPolicies -Value ([string[]]$changed) -Type MultiString
    } catch {
        [Console]::Error.WriteLine("Browser secure DNS could not be turned off: $($_.Exception.Message)")
    }
    Emit-Progress 98 "Service, signed dataset, sampled Windows DNS and Guard selection confirmed."
    exit 0
} catch {
    $failure = $_.Exception.Message
    if ($networkAttached -and !$guardConfirmed) {
        try { Read-Aegis @('--yes', 'network', 'recover') | Out-Null }
        catch { $failure += " Network recovery also failed. Inspect the AEGIS recovery journal." }
    }
    if ($createdInstall -and !$guardConfirmed) {
        # The folder did not exist before this run. The service itself refuses
        # removal while a saved Commitment Guard is locked.
        try {
            $removed = $true
            if (Get-Service AEGIS -ErrorAction SilentlyContinue) {
                & (Join-Path $InstallDir 'aegisd.exe') service uninstall | Out-Null
                $removed = $LASTEXITCODE -eq 0
            }
            if ($removed) { Remove-Item -LiteralPath $InstallDir -Recurse -Force }
            else { $failure += ' The service was left installed.' }
        } catch { $failure += " Some setup files were left in $InstallDir." }
    }
    [Console]::Error.WriteLine($failure)
    exit 1
} finally {
    if ($writerOwned) { $setupWriter.ReleaseMutex() }
    if ($setupWriter) { $setupWriter.Dispose() }
}
