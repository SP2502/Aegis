<p align="center">
  <img src="docs/images/banner.jpg" alt="Aegis. Set it while you're strong. It holds when you're not." width="100%">
</p>

<p align="center">
  <a href="https://github.com/SP2502/Aegis/releases/latest"><img alt="Latest release" src="https://img.shields.io/github/v/release/SP2502/Aegis?label=release&color=ffb482&labelColor=0b0e17"></a>
  <img alt="Windows 11, 64-bit" src="https://img.shields.io/badge/Windows%2011-64--bit-ffb482?labelColor=0b0e17">
  <a href="LICENSE"><img alt="GPL-3.0" src="https://img.shields.io/badge/licence-GPL--3.0-ffb482?labelColor=0b0e17"></a>
  <a href="https://github.com/SP2502/Aegis/actions/workflows/go.yml"><img alt="Tests" src="https://github.com/SP2502/Aegis/actions/workflows/go.yml/badge.svg?branch=main"></a>
  <img alt="No telemetry" src="https://img.shields.io/badge/telemetry-none-ffb482?labelColor=0b0e17">
</p>

<h3 align="center">You've decided to stop. This helps it stick.</h3>

<p align="center">
A free Windows 11 app that keeps porn sites from opening, keeps explicit pictures out of
search, and locks itself while you're strong, so it holds when you're not.
</p>

<p align="center">
  <b><a href="https://github.com/SP2502/Aegis/releases/download/v1.0.2/Aegis-1.0.2-Setup.exe">⬇ Download for Windows</a></b>
  &nbsp;·&nbsp; <a href="https://sp2502.github.io/Aegis/">Website</a>
  &nbsp;·&nbsp; <a href="https://sp2502.github.io/Aegis/urge.html">Urge timer</a>
  &nbsp;·&nbsp; <a href="https://sp2502.github.io/Aegis/blog/">Blog</a>
  &nbsp;·&nbsp; <a href="#contributing">Contribute</a>
</p>

---

## Contents

[What it does](#what-it-does) · [See it](#see-it) · [How the lock works](#how-the-lock-works) ·
[Install](#install) · [Privacy](#private-by-design) · [Limits](#what-it-cant-do) ·
[If something breaks](#if-something-breaks) · [Contributing](#contributing)

## What it does

| | |
|---|---|
| **Porn sites don't open** | A signed list of adult websites is blocked on your PC. Gambling, harmful software and scam sites can be blocked too. |
| **Search stays clean** | SafeSearch is held on for Google, Bing, DuckDuckGo, Brave Search and Ecosia. |
| **A lock that holds** | Choose a wait of 2, 12, 24 or 72 hours, or give a passphrase to someone you trust. |
| **Help in the moment** | Ten guided minutes, with advice that fits what is behind the urge. |
| **Progress without shame** | Your days, milestones and patterns. A slip is one square, not a zero. |
| **Always on** | A small background service does the blocking. The window opens only when you open it. |

## See it

| Your lock | Safe search |
|:---:|:---:|
| <img src="docs/images/lock.png" alt="The commitment screen with a 24-hour waiting period" width="420"> | <img src="docs/images/search.png" alt="Safe search switched on for five search engines" width="420"> |

| Urge help | My progress |
|:---:|:---:|
| <img src="docs/images/urge-help.png" alt="Ten guided minutes of urge help" width="420"> | <img src="docs/images/progress.png" alt="Days, milestones and patterns" width="420"> |

<sub>Every picture is the real app, showing sample data.</sub>

## How the lock works

```mermaid
flowchart LR
    A([A clear moment]) --> B[You choose a lock]
    B --> C{An urge arrives}
    C -->|Try to switch it off| D[You wait, or ask your partner]
    D --> E([The urge has time to pass])
```

While the lock is on, Aegis can't be switched off, removed or loosened with ordinary Windows
tools. You can always block more.

| Lock | How it ends |
|---|---|
| Self | Ask to turn it off, then wait 2, 12, 24 or 72 hours |
| Partner | Your partner types their passphrase |
| Partner unavailable | Start a 7-day wait with administrator approval, then end the lock |

## Install

1. Download [`Aegis-1.0.2-Setup.exe`](https://github.com/SP2502/Aegis/releases/download/v1.0.2/Aegis-1.0.2-Setup.exe).
2. Open it and approve the Windows prompt.
3. Choose your lock. **Start with 2 hours.** While it's on, you can't update or uninstall.

The app isn't code-signed yet, so Windows may show "Windows protected your PC". Choose **More
info**, then **Run anyway**, but only for a file from this repository. Never turn Windows security
off for it. To check your download:

```powershell
Get-FileHash .\Aegis-1.0.2-Setup.exe
```

```text
d2ae4c51e5e94beafc466d33180de600b4398fe69f8f021aa6fdfddf9c1842d2
```

To update, end the lock, close the app, extract the whole zip of the new release and run
`Update-Aegis.cmd`.

## Private by design

No account, no telemetry and no browsing history. Website lookups are decided on your PC, and
your reason, days and urges stay in your Windows profile. [What leaves your PC, exactly.](PRIVACY.md)

## What it can't do

No blocker is perfect. Know the limits before you rely on it.

- It blocks whole websites. It can't see pictures inside an app or a site you still allow.
- Browsers with their own "secure DNS", some VPNs, and Windows name rules added by an
  administrator can go around it. Setup turns secure DNS off in Chrome, Edge, Brave and
  Firefox. Proton VPN has been tested; others may not work.
- Someone with administrator rights and enough time can still get past the lock, for example
  through Safe Mode or by reinstalling Windows. The lock is there to outlast an urge.
- A work VPN's internal names may stop working while a lock is on, and Aegis removes a DNS
  server you saved for one Wi-Fi network in Windows settings.
- A site blocked by mistake can't be allowed while a lock is on. Check that the sites you need
  open before you lock.

## If something breaks

**Internet stopped working:** restart the PC. If that doesn't help, run this as administrator.
Blocking comes back afterwards.

```powershell
& "C:\Program Files\AEGIS\aegisctl.exe" --yes network recover
```

The [recovery guide](docs/RECOVERY.md) covers the harder cases.

## What has been tested

| Tested | Not yet tested |
|---|---|
| 24 attempts to switch off or remove a locked Aegis, all refused | Everyday Windows 11 laptops |
| Removal after partner approval | Real Wi-Fi |
| Automatic code checks on Windows, Linux and macOS | A full restart |

The lock attempts ran on a throwaway Windows Server 2025 machine
([the script](scripts/windows-lock-check.ps1)). No independent security review has been done.

Aegis isn't medical care. If this is hurting your life, a doctor or therapist can help.

## Contributing

Ideas, bug reports, test results and code are welcome. Every change goes the same way:

```mermaid
flowchart LR
    A[Fork and branch] --> B[Pull request] --> C{All tests pass?}
    C -->|No| A
    C -->|Yes| D{Owner approves?}
    D -->|Changes asked| A
    D -->|Yes| E([Merged])
```

Read [CONTRIBUTING.md](CONTRIBUTING.md) first. The most useful help right now is
[testing on a real Windows 11 PC](docs/TESTING_CHECKLIST.md).

## Build it

Go 1.26 or later, and Flutter 3.47.7.

```sh
go build ./... && go test ./...
cd frontend && flutter test && flutter build windows --release
```

[Architecture](docs/ARCHITECTURE.md) · [Security design](docs/SECURITY.md) ·
[Status and evidence](docs/IMPLEMENTATION_STATUS.md) · [Build record](docs/BUILD_RECORD.md) ·
[Dependencies](docs/DEPENDENCIES.md) · [Report a security problem](.github/SECURITY.md)

## Licence

[GPL-3.0](LICENSE). Bundled parts keep their own licences: Inter (SIL OFL), the block list
reader from [Aegis_Database](https://github.com/SP2502/Aegis_Database) (MIT) and
[The Block List Project](third_party/aegis-intelligence/BLOCKLISTPROJECT-NOTICE.txt).
