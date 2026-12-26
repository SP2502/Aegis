<img src="docs/images/logo.png" width="96" alt="Aegis logo">

# Aegis

**You've decided to stop. This will help.**

Aegis is a free Windows 11 app for people who want to quit porn. It keeps porn sites from
opening, keeps explicit pictures out of search results, and lets you lock it while you're
strong, so it holds when you're not.

![Today: your day count, reason and lock](docs/images/today.png)

## What it does

- **Porn sites don't open.** A signed list of adult websites is blocked on this PC. Gambling,
  harmful software and scam sites can be blocked too.
- **Search stays clean.** SafeSearch is held on for Google, Bing, DuckDuckGo, Brave Search and
  Ecosia.
- **The lock.** Choose a wait of 2, 12, 24 or 72 hours, or give a passphrase to someone you
  trust. Until that wait or approval is finished, Aegis can't be switched off, removed or
  loosened with ordinary Windows tools. You can always block more.
- **Urge help.** Ten guided minutes, with advice that fits what is behind the urge.
- **My progress.** Your days, milestones and patterns. A slip is one square, not a zero.
- **Always running.** A small background service does the blocking. The window opens only when
  you open it.

| Urge help | My progress |
|---|---|
| ![Urge help](docs/images/urge-help.png) | ![My progress](docs/images/progress.png) |

*Pictures show sample data.*

## Private by design

There is no account, no telemetry and no browsing history. Website lookups are decided on your
PC. Your reason, days and urges stay in your Windows profile. Allowed lookups go to your
network's own DNS server; if your networks disagree while Aegis is locked, it uses Cloudflare's
family DNS server. The block list is downloaded from
[Aegis_Database](https://github.com/SP2502/Aegis_Database).

## Install

1. Download the zip from [Releases](../../releases), and extract all of it.
2. Run `AegisInstaller.exe` and approve the Windows prompt.
3. Choose your lock. **While it's on, you can't update or uninstall** until your wait or your
   partner's approval has finished, so start with 2 hours.

The app isn't code-signed yet, so Windows may show a SmartScreen warning. You can compare the
zip with the SHA-256 on the release page: `Get-FileHash .\Aegis-1.0.0-Windows-x64.zip`.

To update, end the lock in the app, close it, and run `Update-Aegis.cmd` from the new package.

## What it can't do

No blocker is perfect, and you should know the limits before you rely on it.

- It blocks whole websites. It can't see pictures inside an app or a site you still allow.
- Browsers with their own "secure DNS", some VPNs, and Windows name rules added by an administrator
  can go around it. Setup turns secure DNS
  off in Chrome, Edge, Brave and Firefox. Proton VPN has been tested; others may not work.
- Someone with administrator rights and enough time can still get past the lock, for example
  through Safe Mode or by reinstalling Windows. The lock is there to outlast an urge. For more,
  use partner approval and don't use an administrator account every day.

While a lock is on, Aegis takes over DNS on every network adapter, and it removes a DNS server you
saved for one Wi-Fi network in Windows settings. A work VPN's internal names may stop working. If
Aegis breaks your internet while it's locked, restart the PC. If that doesn't help, run
`"C:\Program Files\AEGIS\aegisctl.exe" --yes network recover` as administrator. It repairs the
connection, and blocking comes back afterwards.

Each release is installed on a throwaway Windows machine that then tries to turn it off:
see [the check](scripts/windows-lock-check.ps1). That machine runs Windows Server 2025 without
Wi-Fi, so it doesn't prove everything about your PC.

Aegis isn't medical care. If this is hurting your life, a doctor or therapist can help.

## Build it

Go 1.26 or later, and Flutter 3.47.7.

```sh
go build ./... && go test ./...
cd frontend && flutter test && flutter build windows --release
```

See [architecture](docs/ARCHITECTURE.md), [security](docs/SECURITY.md),
[status and evidence](docs/IMPLEMENTATION_STATUS.md) and [dependencies](docs/DEPENDENCIES.md).

## Licence

[GPL-3.0](LICENSE). Bundled parts keep their own licences: Inter (SIL OFL), the
block list reader from [Aegis_Database](https://github.com/SP2502/Aegis_Database) (MIT) and
[The Block List Project](third_party/aegis-intelligence/BLOCKLISTPROJECT-NOTICE.txt).
