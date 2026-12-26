# Dependency decisions

Two direct dependencies are justified:

- `github.com/miekg/dns v1.1.73`: BSD-3-Clause DNS parser/packer and upstream client.
  It handles real record types, compression, EDNS, truncation and TCP framing primitives
  more reliably than an ad hoc protocol parser. AEGIS owns bounded server lifecycle;
  the dependency's generic server is only used as a fake test upstream.
  Primary source: https://github.com/miekg/dns
- `golang.org/x/net v0.61.0` (`idna`): BSD-3-Clause Go extended library for Unicode/IDNA
  normalization. Reimplementing punycode/context validation would be a security burden.
  Primary source: https://pkg.go.dev/golang.org/x/net/idna

Resolved indirect dependencies are x/sys v0.49.0 and x/text v0.43.0. Packages and their
LICENSE files were inspected locally. Standard library provides everything else.
Dependencies were resolved from their current module proxy releases during this task
and are pinned by go.mod/go.sum. This is not a full supply-chain/vulnerability audit.
No inference runtime/database/HTTP framework/CGO is used. Binary sizes and benchmark
allocations are recorded separately; process private-memory targets remain unverified.

SafeSearch metadata reviewed against primary provider documentation on 2026-10-11:
https://support.google.com/websearch/answer/186669?hl=en
https://support.microsoft.com/en-us/bing/blocking-explicit-content-with-safesearch

Google's managed-network target and Bing's strict target are candidates, not hardcoded
IP addresses. Phase 1 performs no rewrites. Validate provider behavior, A/AAAA mapping,
regional host catalogs and bypass diagnosis before implementing enforcement.

## Phase 2

Added direct `github.com/Microsoft/go-winio v0.6.3` (MIT), maintained Microsoft Win32
asynchronous named-pipe IO. Inspected its source for exclusive first creation, local-only
pipe type, specific client rights and identification SQOS. Its native FD is used for scoped
Windows token queries; no third-party auth framework is added. `golang.org/x/sys v0.49.0`
is now direct for SCM, token/security and Unix peer/lock APIs. Dependencies remain pinned.
Licenses inspected; no Flutter, HTTP framework or cryptographic secret-auth library added.
Primary references:
https://github.com/microsoft/go-winio
https://learn.microsoft.com/windows/win32/ipc/impersonating-a-named-pipe-client
https://learn.microsoft.com/windows/win32/ipc/named-pipe-security-and-access-rights
https://learn.microsoft.com/windows/security/identity-protection/access-control/service-accounts

Only source is packaged; native binaries are not distributed in the source archive.
