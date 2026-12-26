# Shared by install_helper.ps1 and update_installed.ps1.
# Browser secure DNS (DNS-over-HTTPS) sends lookups past AEGIS. A browser that
# already has a DoH policy is left alone. Returns the browsers that were changed.
function Disable-BrowserSecureDns([string]$Root = 'HKLM:\SOFTWARE\Policies') {
    foreach ($browser in @('Google\Chrome', 'Microsoft\Edge', 'BraveSoftware\Brave')) {
        $key = Join-Path $Root $browser
        if ((Get-Item -LiteralPath $key -ErrorAction SilentlyContinue).Property -contains 'DnsOverHttpsMode') { continue }
        if (!(Test-Path -LiteralPath $key)) { New-Item -Path $key -Force | Out-Null }
        New-ItemProperty -LiteralPath $key -Name DnsOverHttpsMode -Value 'off' -PropertyType String | Out-Null
        $browser
    }
    $key = Join-Path $Root 'Mozilla\Firefox\DNSOverHTTPS'
    if (!(Test-Path -LiteralPath $key)) {
        New-Item -Path $key -Force | Out-Null
        New-ItemProperty -LiteralPath $key -Name Enabled -Value 0 -PropertyType DWord | Out-Null
        New-ItemProperty -LiteralPath $key -Name Locked -Value 1 -PropertyType DWord | Out-Null
        'Mozilla\Firefox'
    }
}
