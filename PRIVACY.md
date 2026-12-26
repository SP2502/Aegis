# Privacy

Aegis has no account, no telemetry and no analytics. The project receives nothing from your PC.

## What stays on your PC

- Your reason, day count, urges and progress, in your Windows profile.
- Your lock and your own blocked websites, in `C:\ProgramData\AEGIS`.
- A partner passphrase is stored only as a salted hash, never as text.
- Recent service events are held in memory and contain no website names.

## What leaves your PC

- **Website lookups.** Blocked names are answered on your PC. Allowed names go to your
  network's own DNS server, which can see them, as it would without Aegis. If your networks
  disagree while Aegis is locked, it uses Cloudflare's family DNS server.
- **Block list updates.** Aegis downloads the signed list from
  [Aegis_Database](https://github.com/SP2502/Aegis_Database) on GitHub. GitHub sees your IP
  address, as for any download.

Downloading Aegis, visiting its website (GitHub Pages) or opening an issue is covered by
[GitHub's privacy statement](https://docs.github.com/site-policy/privacy-policies/github-general-privacy-statement).

**Issues are public.** Don't include anything personal, such as websites you visited or your
reason for using Aegis.
