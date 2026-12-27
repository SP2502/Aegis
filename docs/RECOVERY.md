# Recovery guide

> **Untested on a real PC.** These steps come from reading the code. Do not rely on them yet.

Two different things can go wrong. A lock you want to end early is handled by waiting.
A broken PC or network is a fault, and is repaired without waiting.

## Ending a lock

| Your lock | How it ends |
|---|---|
| Self-commitment | Ask to turn it off, then wait your 2, 12, 24 or 72 hours |
| Partner | Your partner types their passphrase |
| Partner lost, forgotten or unwilling | Start the 7-day wait with administrator approval, then end the lock within 24 hours |

## Internet stopped working

1. Restart the PC and wait two minutes.
2. Still broken: open PowerShell as administrator and run

   ```powershell
   & "C:\Program Files\AEGIS\aegisctl.exe" --yes network recover
   ```

3. If that says the service is unavailable, the service is not running. Run

   ```powershell
   & "C:\Program Files\AEGIS\aegisd.exe" service recover-network --yes
   ```

4. If the Aegis files are damaged or missing: open Windows Settings, Network & internet, your
   connection, DNS server assignment, Edit, and choose Automatic (or your own earlier setting).

While a lock is on, blocking comes back once the network works again.

## Damaged installation while locked

There is no supported one-click removal in this case. An administrator can start Windows in
Safe Mode and take ownership of `C:\Program Files\AEGIS` to repair or remove it. **This has not
been tested.** Back up your files first and ask for help if unsure.

## Known limits

- You need administrator rights for every recovery step.
- **A website blocked by mistake cannot be allowed while a lock is on.** If you depend on sites
  for work, study or health, check they open before you lock, and start with 2 hours.
