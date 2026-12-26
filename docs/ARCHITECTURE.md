# Architecture

Exactly three conceptual layers: portable Go Core, native OS Bridge, separate external
Frontend. A single Bridge host embeds the Core, DNS and bounded IPC/scheduler; there is no
per-feature service or always-running GUI. The Core contains no OS networking side effects.

`core/policy.CategorySource` accepts normalized names and returns mask/version from one
immutable snapshot. The existing evaluator normalizes once, matches local rules, queries
that source, intersects enabled flags, then applies established precedence: custom block,
local/category block, selected SafeSearch mapping, custom allow, default allow. Compiled local rules still have the100k
limit; millions of dataset entries never enter that compiler. Dataset zero is not a safety
verdict. DNS and CNAME checks call this same evaluator.

Configuration updates clone, validate/compile, CAS/persist then publish under Host.mu. File
locks/runtime leases prevent separate writers. Category settings are serialized in schema1
with a backward-compatible omitted-field default. Trust changes require a stopped host.

The Bridge dataset manager loads and verifies stored generations before serving, exposes a
lookup-only reader, and starts a cancellable24–30h scheduler in managed hosting. Downloads
and disk IO stay outside the DNS path. Signed artifact verification and immutable atomic
publication are implemented by the supplied client packages plus documented integration patches.
Readers own buffers and need no reference-counted unmapping. Old/new buffers temporarily coexist.

SCM startup validates ACLs, acquires runtime ownership, restores interrupted DNS transactions,
loads config/offline intelligence, binds development DNS and creates authenticated local IPC
before Running. A corrupt config does not prevent the independent elevated recovery command.
Stop closes IPC/cancels requests, restores owned DNS before closing production listeners, cancels
scheduler/DNS and releases runtime ownership. Failure codes remain1/2/3. A failed recovery may
require manual repair; a crashed process cannot restore its own state.

Network prepare creates dual loopback UDP/TCP production endpoints through the existing resolver
and writes the original/applied journal. Apply requires explicit consent, native privileges,
unchanged environment and an expiring transaction. Read-back plus forwarding probes reports
PARTIAL. Native interface events trigger re-verification/recovery, never auto-attach new adapters.
Windows source detection and transaction durability are not qualified on this Linux host.

Control remains OS-authenticated framed JSONv1. Sixteen clients, one outstanding request each,
1MiB frame cap,15s idle IO,5s ordinary handler/write limit,15s SafeSearch verification handler limit,60s network handler limit plus bounded
safety rollback. Typed explicit dispatch, no reflection or arbitrary shell requests.256 requests
per connection bound replay IDs; reconnect safely. Operational event history is bounded and
contains no query domains. Streaming/advanced commitment workflow remain NOT_IMPLEMENTED.

SafeSearch adapters compile exact-host mappings into the existing immutable policy snapshot.
P01 parent and selected provider policy must both be enabled. Blocks outrank redirects;
custom allows cannot disable them. A/AAAA forwarding queries the documented target using the
selected upstream, accepts only a bounded terminal-address/CNAME chain, and synthesizes the
original alias. Other types return an alias only. No target IPs or regional wildcard matching.
Provider probe matrices are bounded in memory and invalidated on config version, listener
restart, expiry or error. They prove sampled DNS behavior only; browser verification is false.
Verification uses the current production listeners if prepared, otherwise the development
listener. Up to two probe workers share a ten-second deadline; overlapping host probes do
not launch another matrix. See SAFESEARCH.md for transport and coverage details.

Phase4B adds a resolver-owned provider target cache, maximum32 reviewed key combinations.
Entries are sanitized target data, not original-host answers or browsing names. Existing
workers own bounded network loads; matching requests join a cancellable flight. Network IO
occurs outside cache/host locks. Immutable cached responses are copied and TTL-aged; current
Core policy is checked on hits and metadata snapshots, including dataset changes without a
config version bump. Cache restarts reset entries; verification invalidates entries without
abandoning existing flights. Metadata exposes cache wire bytes separately from runtime memory.
A thirty-second host cooldown supplements in-progress verification coalescing.

Phase 5 system-path verification uses per-production-listener random `.aegis.invalid.`
TXT challenges through the default Windows DNS client. Direct local listener probes and
adapter snapshots remain separate. A successful sampled path never establishes browser
or device-wide enforcement. See WINDOWS_ACCEPTANCE.md for qualification gates.
