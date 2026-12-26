# Development

Go1.26 minimum, tested toolchain1.27.2. First dependency download needs network; ordinary
Go tests use local/in-process fixtures. Pinning is recorded in go.mod/go.sum.

## Offline Phase 1 mode (preserved)

```sh
go build -o bin/aegisd ./cmd/aegisd
go build -o bin/aegisctl ./cmd/aegisctl
./bin/aegisd config init --config state/config.json
./bin/aegisctl --offline --config state/config.json --scope EXACT rules add example.com
./bin/aegisctl --offline --config state/config.json rules list
./bin/aegisctl --offline --config state/config.json rules test example.com
./bin/aegisctl --offline --config state/config.json rules remove example.com
./bin/aegisd run --dev --config state/config.json --upstream 127.0.0.1:1053
```

Use a real selected upstream; none is implicit. `python3 scripts/smoke.py` supplies a local
fake upstream and exercises compiled daemon/CLI, UDP/TCP A/AAAA, SIGHUP and shutdown.
In this mode Unix SIGHUP reloads a newer policy with unchanged effective DNS config.

## Foreground control

```sh
./bin/aegisd run --dev --control --config state/config.json --upstream 127.0.0.1:1053
./bin/aegisctl --endpoint /absolute/path/to/state/ipc/control.sock --json health
./bin/aegisctl --endpoint /absolute/path/to/state/ipc/control.sock --json rules add example.com
```

Unix control is owner-private; only root peers get administrative mutations in the dev
adapter. Native Unix sockets were denied here, so these commands require a host allowing
that transport. Windows control uses AEGIS.Development.v1 and CLI
`--endpoint '\\.\pipe\AEGIS.Development.v1' --server-pid <trusted-startup-pid>`.
Windows live administrative writes require an elevated enabled administrator token.
A managed control host rejects offline writes and SIGHUP-style reload; use the shared API.

Windows CLI defaults to live service IPC; Unix defaults to offline. `--offline` explicitly
selects files. `--endpoint` implies live; no fallback when service or native transport fails.
`--json` prints the complete response envelope for live commands; default live output is
formatted result JSON. Offline data stays JSON/exit status. Flags precede CLI commands.
Live rule list returns the first100 records plus next_offset; API consumers can paginate.

## Checks

```sh
go fmt ./...
go vet ./...
go test ./...
go test -race ./...
go test ./transport/protocol -run '^$' -fuzz FuzzParse -fuzztime=3s
go test ./core/policy ./internal/api ./transport/server -run '^$' -bench . -benchmem
GOOS=windows GOARCH=amd64 go build ./...
GOOS=windows GOARCH=amd64 go vet ./...
GOOS=darwin GOARCH=arm64 go build ./...
```

Native socket tests skip explicitly when EPERM/EACCES prevents transport creation;
request-response integration still runs through net.Pipe with simulated authenticated
identities. This is actual framing/API/Core/persistence/DNS testing, not OS-token proof.
Windows-native tests are platform constrained. Build their binaries with `go test -c`,
then execute on Windows; compilation alone must never be marked a pass for native behavior.
See WINDOWS_SERVICE.md for elevated/unelevated/SCM qualification.


Phase3 checks also run `(cd third_party/aegis-intelligence && go test -race ./pkg/...)`.
See CLOUD_INTEGRATION.md for real trust provisioning and offline startup behavior. Plain
run --dev loads verified data offline without a second background writer; managed
run --dev --control starts updates. Never run network-changing tests on an uncontrolled
Windows machine. Benchmark reproduction is in PERFORMANCE.md; Windows qualification is
in WINDOWS_DNS_ENFORCEMENT.md. No automatic network activation occurs.

SafeSearch development: while stopped, set `safesearch` to
`{"enabled":true,"providers":["google","bing"]}` in validated config, keeping P01 enabled.
Managed clients use the live commands in SAFESEARCH.md. Do not edit files behind a control
host. Smoke tests resolve provider targets through their local fake upstream; no public DNS
or actual provider browsing is part of automated tests.
