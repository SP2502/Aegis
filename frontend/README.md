# AEGIS Desktop — Phase 6

Flutter desktop control surface for the independent Go backend. Windows, Linux and macOS
runner projects are included. Native builds and Windows pipe/UAC interaction still require
corresponding hosts; Windows backend Phase 5B remains on hold.

## Run

Validated tooling: Flutter **3.47.7**, Dart **3.13.5**. Install each platform's Flutter desktop
build prerequisites; use the checked-in `pubspec.lock`. From this directory:

```sh
flutter pub get --enforce-lockfile
flutter run -d windows
# Compile on the corresponding host:
flutter build windows --release
flutter build linux --release
flutter build macos --release
```

The live entry point is `lib/main.dart`. It never imports fixtures and never starts, stops,
installs or attaches the Go service. Install/start the backend separately using the existing
[service instructions](../docs/WINDOWS_SERVICE.md). Closing or exiting Flutter closes only its
IPC handles. The Windows manifest explicitly requests `asInvoker`; do not run the UI as
administrator.

An isolated visual/development preview, with a permanent fixture banner and no backend IPC:

```sh
flutter run -d linux -t lib/dev/preview_main.dart
```

On Unix hosts there is no production Bridge. The live app displays unavailable by default.
For an explicitly started development backend only, use an owner-private absolute socket:

```sh
flutter run -d linux --dart-define=AEGIS_DEV_SOCKET=/absolute/private/aegis.sock
```

This is an opt-in development transport, not DNS attachment or a Linux/macOS service. macOS
sandbox permissions can restrict socket locations. No endpoint scanning or transport fallback.

## Screens and behavior

Overview, Protection, SafeSearch, Custom Rules, Intelligence, System Health, Accountability,
and Settings. The desktop layout uses a 220px sidebar and a 320px inspector at wide sizes;
the inspector becomes a drawer on smaller desktops. Light/dark/system appearance persists
locally. Midnight navigation, a soft neutral canvas, flat bordered cards, bundled Inter typography, Material icons, keyboard focus, standard
switches, and explicit loading/disconnected/private-data states follow the supplied design.

On desktop, `Ctrl+1` through `Ctrl+8` move directly through the eight routes in sidebar order;
`Ctrl+R` refreshes the current backend evidence. These invoke the same navigation and refresh
actions as the visible controls and remain available when the sidebar is compact.

Windows Settings includes opt-in notification-area presence, close-to-tray, current-user
start-at-login and local lifecycle notifications. Window size, reachable position and maximized
state are remembered locally by default. The tray menu can reopen or explicitly exit the
frontend. These controls affect only the unelevated frontend and never imply service or protection
state. Unexpected startup-entry ownership and preference failures are shown instead of overwritten.

Configured policy, loaded dataset, local DNS verification, sampled system DNS and browser
verification stay distinct. No invented recent blocks, counts, CPU/private RAM, coverage or
tamper history. Synthetic preview values are never live evidence.

## Connection and authorization

The source-of-truth contract is [BACKEND_API.md](../docs/BACKEND_API.md). Requests use v1,
4-byte big-endian length plus UTF-8 JSON, maximum 1MiB. Typed DTOs and a generated operation
allowlist sit behind `BackendTransport`. The native Windows runner performs bounded,
overlapped named-pipe I/O, identification SQOS and service-PID validation against SCM before
sending data. A single worker keeps I/O off the Flutter thread. The Dart queue is bounded
to 32 requests; rules materialization is capped at 2,000 records. No automatic mutation replay.

Public status can be read unelevated. `config.get`, private rules/Guard data and mutations
retain backend OS-token authorization. On permission denial, reviewed actions can request
explicit UAC consent for the existing, protected `%ProgramFiles%\AEGIS\aegisctl.exe`:
category enable/disable, Google/Bing SafeSearch enable/disable/verify, dataset update, and
adding a domain rule. The CLI obtains the current CAS version; the frontend stays unelevated.
Only fixed commands are accepted natively. A canceled or timed-out action is not replayed.

This adapter is implementation, not native security acceptance. No CLI executable is bundled
or downloaded. Missing/untrusted installation fails closed. Private rule listing/editing,
disable/undo and deletion require an already authorized backend session; there is no new
privileged data broker. Their full flows are tested with isolated fixtures. Bulk deletion is
limited to 20 separately committed changes with partial-failure messaging.

## Scope boundaries

- Only the existing exact-host Google/Bing DNS adapters are exposed; no DuckDuckGo/YouTube,
  moderate mode, browser DoH enforcement, TLS interception or VPN detection is invented.
- Dataset verification, downloading, atomic activation and recovery stay in Go. The app
  displays backend data and queues the actual update operation; no SQLite, remote manifest
  fetch, delta stream, signature verification or production key is duplicated in Flutter.
- Accountability displays the existing Commitment Guard foundation. No uninstall/process
  protection, trusted-clock unlock, partner email/password or tamper simulation is claimed.
- Pause/scheduling, cache flush, service restart, restore defaults and imports/export remain
  explicitly unavailable. There are no system DNS mutation controls. Frontend-only Windows
  lifecycle controls use the current-user native adapter and remain separate from service state.

## Validate

```sh
python tool/generate_contract.py
dart format --output=none --set-exit-if-changed lib test
flutter analyze --no-pub
TZ=UTC flutter test --no-pub --reporter expanded
```

Widget/state/protocol tests cover eight routes, 1024×700 dark layout, disconnected and locked
states, rule disable/undo/selection, version/identity/framing errors, CAS and no replay. Linux
goldens cover all eight routes in both themes, using bundled Inter and test-only Material icon
fonts with licenses. Set `TZ=UTC` for reproducible Linux goldens; Windows/macOS skip pixel comparisons.
Unix transport tests exercise a real local socket against a synthetic protocol peer. Only in
a host that forbids socket creation, set `AEGIS_SKIP_SOCKET_TESTS=1` and record the skip.
Normal CI never sets it. This is not real Go service integration or native Windows acceptance.

The 2026-10-30 Phase 6B continuation adds strict successful-result and mutation-acknowledgement
validation, refresh/mutation serialization, bounded-copy frame decoding and 50-row Custom Rules
pages. See `../docs/validation/phase6b-windows/RESULTS.md`. The exact Flutter 3.47.7/Dart 3.13.5
SDK was restored portably on D:. Formatting and analysis pass; 27 tests pass and 18 expected
platform-specific tests skip on Windows. The Windows build remains blocked by missing Visual
Studio C++ desktop tooling.

The 2026-11-02 Phase 3 construction pass adds the Windows frontend lifecycle source and increases
portable Flutter coverage to 35 passing tests with the same 18 platform-specific skips. See
`../docs/validation/v1-phase3/RESULTS.md`. Native Windows compilation and runtime behavior remain
unverified until Visual Studio C++ desktop tooling is available.

[`frontend.yml`](../.github/workflows/frontend.yml) prepares non-destructive tests and release
compilation on standard hosted Windows, Linux and macOS. It has not been dispatched here.
Signing, notarization, packaging, native interaction/accessibility checks and performance
profiling remain release work. See [Phase 6 validation](../docs/validation/phase6/RESULTS.md).

The visual refinement and its validation are recorded in [UI refresh evidence](../docs/validation/phase6-ui/RESULTS.md). All 16 current screen previews live in `test/goldens/`.
