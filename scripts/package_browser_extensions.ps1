[CmdletBinding()]
param([Parameter(Mandatory)][string]$OutputDirectory)

$ErrorActionPreference = 'Stop'
$source = Join-Path (Split-Path -Parent $PSScriptRoot) 'browser-extension'
$output = [IO.Path]::GetFullPath($OutputDirectory)
$files = @(
    'manifest.json', 'settings.html', 'settings.css', 'settings.mjs',
    'sidebar-worker.js', 'blocklist.mjs', 'desktop-sync.mjs', 'safesearch.json',
    'blocked.html', 'blocked.mjs', 'block-page-rules.mjs', 'README.md'
)
foreach ($browser in 'Chromium', 'Firefox') {
    $directory = Join-Path $output "AEGIS-$browser"
    if (Test-Path -LiteralPath $directory) { throw "Choose a fresh output directory. Already exists: $directory" }
    New-Item -ItemType Directory -Path $directory | Out-Null
    foreach ($file in $files) { Copy-Item -LiteralPath (Join-Path $source $file) -Destination $directory }
    $manifestPath = Join-Path $directory 'manifest.json'
    $manifest = Get-Content -LiteralPath $manifestPath -Raw | ConvertFrom-Json -AsHashtable
    if ($browser -eq 'Firefox') {
        $manifest.Remove('minimum_chrome_version')
        $manifest.Remove('side_panel')
        $manifest.permissions = @($manifest.permissions | Where-Object { $_ -ne 'sidePanel' })
        $manifest.background = @{scripts = @('sidebar-worker.js'); type = 'module'}
        $manifest.sidebar_action = @{default_panel = 'settings.html'; default_title = 'AEGIS Browser Protection'; open_at_install = $false}
        $manifest.browser_specific_settings = @{
            gecko = @{
                id = 'aegis-browser@aegis.local'
                strict_min_version = '142.0'
                data_collection_permissions = @{required = @('none')}
            }
        }
        [IO.File]::WriteAllText($manifestPath, ($manifest | ConvertTo-Json -Depth 12), [Text.UTF8Encoding]::new($false))
    }
    $archive = Join-Path $output "AEGIS-$browser-$($manifest.version).zip"
    Compress-Archive -LiteralPath @($files | ForEach-Object { Join-Path $directory $_ }) -DestinationPath $archive
    Write-Output $archive
}
