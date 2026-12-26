param(
    [string]$InstallDir = "C:\Program Files\AEGIS",
    [string]$DataDir = "C:\ProgramData\AEGIS",
    [switch]$KeepSettings
)

$ErrorActionPreference = 'Stop'

function Get-RemovalItems([string]$Path, [string]$Root) {
    $item = Get-Item -LiteralPath $Path -Force
    if (($item.FullName -ne $Root -and
        !$item.FullName.StartsWith($Root + '\', [StringComparison]::OrdinalIgnoreCase)) -or
        ($item.Attributes -band [IO.FileAttributes]::ReparsePoint)) {
        throw "Unsafe removal path: $Path"
    }
    if ($item.PSIsContainer) {
        foreach ($child in Get-ChildItem -LiteralPath $Path -Force) {
            Get-RemovalItems $child.FullName $Root
        }
    }
    $item
}

# Removes only the values Setup recorded, and only while they are unchanged.
function Restore-BrowserSecureDns([string[]]$Browsers, [string]$Root = 'HKLM:\SOFTWARE\Policies') {
    foreach ($browser in $Browsers) {
        if ($browser -in @('Google\Chrome', 'Microsoft\Edge', 'BraveSoftware\Brave')) {
            $key = Join-Path $Root $browser
            if ((Get-ItemProperty -LiteralPath $key -ErrorAction SilentlyContinue).DnsOverHttpsMode -eq 'off') {
                Remove-ItemProperty -LiteralPath $key -Name DnsOverHttpsMode
            }
        } elseif ($browser -eq 'Mozilla\Firefox') {
            $key = Join-Path $Root 'Mozilla\Firefox\DNSOverHTTPS'
            $values = Get-ItemProperty -LiteralPath $key -ErrorAction SilentlyContinue
            if ($values -and $values.Enabled -eq 0 -and $values.Locked -eq 1) {
                Remove-ItemProperty -LiteralPath $key -Name Enabled, Locked
            }
        }
    }
}

try {
    $expectedInstall = Join-Path ([Environment]::GetFolderPath('ProgramFiles')) 'AEGIS'
    $expectedData = Join-Path ([Environment]::GetFolderPath('CommonApplicationData')) 'AEGIS'
    if ([IO.Path]::GetFullPath($InstallDir) -ne $expectedInstall -or [IO.Path]::GetFullPath($DataDir) -ne $expectedData) {
        throw 'Removal requires the canonical AEGIS paths.'
    }
    Get-RemovalItems $expectedInstall $expectedInstall | Out-Null
    if (!$KeepSettings -and (Test-Path -LiteralPath $expectedData)) {
        Get-RemovalItems $expectedData $expectedData | Out-Null
    }
    Add-Type -TypeDefinition @'
using System.Runtime.InteropServices;
public static class AegisRemoval {
    [DllImport("kernel32.dll", CharSet = CharSet.Unicode, SetLastError = true)]
    public static extern bool MoveFileEx(string existing, string target, uint flags);
}
'@
    Write-Output 'PROGRESS: 15 : Checking Guard authorization and restoring owned DNS settings.'
    & (Join-Path $expectedInstall 'aegisd.exe') service uninstall
    if ($LASTEXITCODE -ne 0) { throw 'The service did not authorize or complete removal.' }
    Write-Output 'PROGRESS: 70 : Service removed. Cleaning application files.'
    $items = @(Get-RemovalItems $expectedInstall $expectedInstall)
    if (!$KeepSettings -and (Test-Path -LiteralPath $expectedData)) {
        $items += @(Get-RemovalItems $expectedData $expectedData)
    }
    $pending = $false
    foreach ($item in $items) {
        try {
            if (!$item.PSIsContainer -or !(Get-ChildItem -LiteralPath $item.FullName -Force | Select-Object -First 1)) {
                Remove-Item -LiteralPath $item.FullName -Force -Confirm:$false
                continue
            }
        } catch [System.IO.IOException] {
            # The running uninstaller and runner DLLs can remain mapped until exit.
        } catch [System.UnauthorizedAccessException] {
            # Schedule protected files that the running process cannot unlink.
        }
        if (![AegisRemoval]::MoveFileEx($item.FullName, $null, 4)) {
            throw "Could not schedule file cleanup: $($item.FullName)"
        }
        $pending = $true
    }
    $registry = 'HKLM:\Software\Microsoft\Windows\CurrentVersion\Uninstall\AEGIS'
    if (Test-Path -LiteralPath $registry) {
        Restore-BrowserSecureDns @((Get-ItemProperty -LiteralPath $registry).BrowserPolicies)
        Remove-Item -LiteralPath $registry -Force
    }
    $menu = Join-Path ([Environment]::GetFolderPath('CommonPrograms')) 'AEGIS'
    $shortcut = Join-Path $menu 'AEGIS Desktop.lnk'
    if (Test-Path -LiteralPath $shortcut) { Remove-Item -LiteralPath $shortcut -Force }
    $desktop = Join-Path ([Environment]::GetFolderPath('CommonDesktopDirectory')) 'AEGIS Desktop.lnk'
    if (Test-Path -LiteralPath $desktop) { Remove-Item -LiteralPath $desktop -Force }
    if ((Test-Path -LiteralPath $menu) -and !(Get-ChildItem -LiteralPath $menu -Force | Select-Object -First 1)) {
        Remove-Item -LiteralPath $menu
    }
    if ($pending) { Write-Output 'RESTART_REQUIRED' }
    exit 0
} catch {
    [Console]::Error.WriteLine($_.Exception.Message)
    exit 1
}
