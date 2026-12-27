# Contributing

Thank you for helping. The most useful thing right now is **testing on real Windows 11 PCs**.

## How a change gets in

1. **Open an issue first** for anything bigger than a small fix, so you don't build something that
   can't be accepted.
2. **Fork** the repository and make a branch.
3. **Make the change**, with a test that fails without it.
4. **Run the tests** (below).
5. **Open a pull request** and fill in the checklist.
6. **All tests must pass** on Windows, Linux and macOS.
7. **The owner reviews and approves it.** Nothing is merged into `main` without that approval.

Releases are made only by the owner, after the [lock tests](.github/workflows/lock-check.yml) pass.

## Run the tests

Go 1.26 or later, and Flutter 3.47.7.

```sh
gofmt -l .            # must print nothing
go vet ./...
go test ./...
cd frontend
dart format --output=none --set-exit-if-changed lib test
flutter analyze
flutter test
```

Never run the lock or network scripts in `scripts/` on your own PC. They are for throwaway machines.

## Rules that don't change

- No telemetry.
- No TCP or HTTP control interface.
- No DNS change without consent.
- A damaged settings file is never silently replaced with defaults.
- Nothing that makes the lock easier to get past, unless the owner asked for it.

## Testing on your PC

Use your own PC, with a backup, and read the [recovery guide](docs/RECOVERY.md) first. Follow the
[test sheet](docs/TESTING_CHECKLIST.md), then
[tell us what happened](https://github.com/SP2502/Aegis/issues/new/choose), including when it all worked.

For a way to get past the lock, follow [SECURITY](.github/SECURITY.md) instead of opening an issue.
