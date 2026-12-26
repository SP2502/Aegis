<p align="center">
  <img src="docs/images/banner.jpg" alt="Aegis. Set it while you're strong. It holds when you're not." width="100%">
</p>

<p align="center">
  <a href="https://github.com/SP2502/Aegis/releases/latest"><img alt="Latest release" src="https://img.shields.io/github/v/release/SP2502/Aegis?label=release&color=ffb482&labelColor=0b0e17"></a>
  <img alt="Windows 11, 64-bit" src="https://img.shields.io/badge/Windows%2011-64--bit-ffb482?labelColor=0b0e17">
  <a href="LICENSE"><img alt="GPL-3.0" src="https://img.shields.io/badge/licence-GPL--3.0-ffb482?labelColor=0b0e17"></a>
  <img alt="No telemetry" src="https://img.shields.io/badge/telemetry-none-ffb482?labelColor=0b0e17">
</p>

<p align="center">
  <b><a href="https://github.com/SP2502/Aegis/releases/download/v1.0.1/Aegis-1.0.1-Setup.exe">Download for Windows</a></b>
  &nbsp;·&nbsp; <a href="https://sp2502.github.io/Aegis/">Website</a>
  &nbsp;·&nbsp; <a href="https://sp2502.github.io/Aegis/blog/">Blog</a>
  &nbsp;·&nbsp; <a href="PRIVACY.md">Privacy</a>
  &nbsp;·&nbsp; <a href=".github/SECURITY.md">Security</a>
</p>

---

**You've decided to stop. This will help.** Aegis is a free Windows 11 app for people who want
to quit porn. It keeps porn sites from opening, keeps explicit pictures out of search results,
and lets you lock it while you're strong, so it holds when you're not.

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

## Install

1. Download [`Aegis-1.0.1-Setup.exe`](https://github.com/SP2502/Aegis/releases/download/v1.0.1/Aegis-1.0.1-Setup.exe).
2. Open it and approve the Windows prompt.
3. Choose your lock. Start with 2 hours.

> [!IMPORTANT]
> **While a lock is on, you can't update or uninstall** until your wait has finished or your
> partner approves. If a partner passphrase is lost, or your partner is gone, you can start a
> **7-day wait** (it needs administrator approval) and then end the lock without them.

The app isn't code-signed yet, so Windows may show "Windows protected your PC". Choose **More
info**, then **Run anyway**, but only for a file from this repository. To check your download:

```powershell
Get-FileHash .\Aegis-1.0.1-Setup.exe
```

```text
7d7545e9cf7eab51a4468de76d9b5a9ea474f039b76681bffdeacbe76dfb32f8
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

> [!TIP]
> Internet broken while locked? Restart the PC. If that doesn't help, run this as
> administrator. Blocking comes back afterwards.
> ```powershell
> & "C:\Program Files\AEGIS\aegisctl.exe" --yes network recover
> ```

## What has been tested

| Tested | Not yet tested |
|---|---|
| 24 attempts to switch off or remove a locked Aegis, all refused | Everyday Windows 11 laptops |
| Removal after partner approval | Real Wi-Fi |
| Automatic code checks on Windows, Linux and macOS | A full restart |

The lock attempts ran on a throwaway Windows Server 2025 machine
([the script](scripts/windows-lock-check.ps1)). No independent security review has been done.

Aegis isn't medical care. If this is hurting your life, a doctor or therapist can help.

## Build it

Go 1.26 or later, and Flutter 3.47.7.

```sh
go build ./... && go test ./...
cd frontend && flutter test && flutter build windows --release
```

[Contributing](CONTRIBUTING.md) · [Architecture](docs/ARCHITECTURE.md) ·
[Security design](docs/SECURITY.md) · [Status and evidence](docs/IMPLEMENTATION_STATUS.md) ·
[Dependencies](docs/DEPENDENCIES.md)

## Licence

[GPL-3.0](LICENSE). Bundled parts keep their own licences: Inter (SIL OFL), the block list
reader from [Aegis_Database](https://github.com/SP2502/Aegis_Database) (MIT) and
[The Block List Project](third_party/aegis-intelligence/BLOCKLISTPROJECT-NOTICE.txt).
