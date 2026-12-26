# Contributing

Thank you for helping. The most useful thing right now is **testing on real Windows 11 PCs**.

## Testing

- Use a PC you can afford to fix. Aegis changes network settings and can't be removed while locked.
- Start with a 2-hour lock, not a partner lock.
- Try restart, sleep, changing Wi-Fi and your VPN, then
  [report what happened](https://github.com/SP2502/Aegis/issues/new/choose), including when it all worked.

## Code

Go 1.26 or later, and Flutter 3.47.7. Run `go test ./...` and `flutter test` before a pull request.

These rules don't change:

- No telemetry.
- No TCP or HTTP control interface.
- No DNS change without consent.
- A damaged settings file is never silently replaced with defaults.

For a way to get past the lock, follow [SECURITY](.github/SECURITY.md) instead of opening an issue.
