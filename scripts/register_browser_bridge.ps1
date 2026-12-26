[CmdletBinding(SupportsShouldProcess)]
param(
    [Parameter(Mandatory)][ValidateSet('Chrome', 'Edge', 'Brave', 'Vivaldi', 'Firefox')][string]$Browser,
    [Parameter(Mandatory)][string]$ExtensionId,
    [Parameter(Mandatory)][string]$HostPath
)

$ErrorActionPreference = 'Stop'
$hostItem = Get-Item -LiteralPath $HostPath
if ($hostItem.PSIsContainer -or $hostItem.Name -ine 'aegis-browser-host.exe' -or
    ($hostItem.Attributes -band [IO.FileAttributes]::ReparsePoint)) {
    throw 'Select the built aegis-browser-host.exe file.'
}
if ($Browser -eq 'Firefox') {
    if ($ExtensionId -cne 'aegis-browser@aegis.local') { throw 'Use the ID from the AEGIS Firefox package.' }
} elseif ($ExtensionId -cnotmatch '^[a-p]{32}$') {
    throw 'Use the 32-character ID displayed by the browser for the AEGIS extension.'
}
$vendor = @{
    Chrome = 'Google\Chrome'
    Edge = 'Microsoft\Edge'
    Brave = 'BraveSoftware\Brave-Browser'
    Vivaldi = 'Vivaldi'
    Firefox = 'Mozilla'
}[$Browser]
$hostName = 'com.aegis.browser'
$registryPath = "HKCU:\Software\$vendor\NativeMessagingHosts\$hostName"
$directory = Join-Path $env:LOCALAPPDATA 'AEGIS\BrowserBridge'
$manifestPath = Join-Path $directory "$hostName.$Browser.json"
if (!$PSCmdlet.ShouldProcess($registryPath, "Register AEGIS browser bridge for $ExtensionId")) { return }
New-Item -ItemType Directory -Path $directory -Force | Out-Null
$manifest = @{
    name = $hostName
    description = 'AEGIS read-only browser sync'
    path = $hostItem.FullName
    type = 'stdio'
}
if ($Browser -eq 'Firefox') { $manifest.allowed_extensions = @($ExtensionId) }
else { $manifest.allowed_origins = @("chrome-extension://$ExtensionId/") }
[IO.File]::WriteAllText($manifestPath, ($manifest | ConvertTo-Json), [Text.UTF8Encoding]::new($false))
New-Item -Path $registryPath -Force | Out-Null
Set-Item -LiteralPath $registryPath -Value $manifestPath
