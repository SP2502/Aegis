# AEGIS Browser Protection

This Manifest V3 prototype lets you paste a website address and block its
domain and subdomains immediately in your browser profile. The sidebar also
applies Google SafeSearch to search navigations on
`google.com` and `www.google.com`. The extension popup lets users block up to
200 domains and their subdomains in the current browser profile. The block list
starts empty and stays in the browser's local rules. Site blocks take priority
over SafeSearch redirects.
Search links with a percent-encoded SafeSearch parameter are blocked because
Chromium can preserve that spelling alongside the replacement parameter.

## Load the development build

Build separate Chromium and Firefox packages with
`pwsh ./scripts/package_browser_extensions.ps1 -OutputDirectory <directory>`.

1. Open the browser's extensions page in Chrome, Edge, Brave, Vivaldi, or Opera.
2. Enable **Developer mode**, select **Load unpacked**, and pick this directory.
3. Select the AEGIS toolbar icon to open the sidebar. Use **Block site** for a
   single address and **Your blocked sites** to review or remove custom rules.

For Firefox desktop, open `about:debugging#/runtime/this-firefox`, select
**Load Temporary Add-on**, and select the manifest in the generated
`AEGIS-Firefox` folder. The toolbar icon opens the Firefox sidebar.
Chromium browsers without the Side Panel API open the controls in a small
extension window.

To show the AEGIS notice in the main tab, choose **Enable AEGIS blocked page**
in the sidebar and approve the browser's site access prompt. Without the
optional access, Chromium displays its standard blocked message. Embedded
frames continue to use the browser's blocking rules.

Coverage applies to the browser profile where the extension is enabled. The
Windows service continues to own system DNS, its signed dataset, and
Commitment Guard. Bing uses the desktop product's existing DNS mapping.

## Desktop pilot sync

Use a desktop service build that exposes `browser.getBlockSnapshot`. Build
`cmd/aegis-browser-host` with the same checkout, then run
`scripts/register_browser_bridge.ps1` with the browser, development extension
ID, and path to the host executable. Click **Sync from desktop** in the sidebar.
The Windows registration script supports Chrome, Edge, Brave, Vivaldi, and
Firefox. Pass `aegis-browser@aegis.local` as the extension ID for Firefox.
Opera desktop sync awaits native bridge qualification. Safari requires an
Apple-platform extension package and a platform-specific desktop bridge.

The pilot checks eight exact hostnames against the signed feed and active
desktop policy. Browser rules update together and the prior rules stay active
if the desktop cannot provide a valid snapshot. Manual domain rules are saved
separately. The extension sends a fixed sync request with no browsing data.
