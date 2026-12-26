# Performance — measured components, not service qualification

2026-10-12, Go1.27.2 linux/amd64, AMD EPYC9V74 container. Short benchmarks; scheduling/cache
variation is expected. Source outputs under docs/validation/phase3. Synthetic sorted domains
are d0000000.example etc. No production cloud artifact was available.

| Compact reader workload | Buffer bytes | Lookup ns/op | B/op | allocs/op |
|---|---:|---:|---:|---:|
| 10k entries | 260165 | 143.6 | 0 | 0 |
| 100k entries | 2600165 | 176.4 | 0 | 0 |
| 1M entries | 26000165 | 371.5 | 0 | 0 |

The1M buffer is24.8MiB. This excludes host/runtime/worker memory. Local exact-rule decision
421.8ns/op (128B,3 allocations), local subdomain decision618.8ns/op (160B,3 allocations).
Complete normalized policy +1M reader averaged646ns in the separate resource harness; this
is a different timing method, not a comparison proving improvement.

Resource harness (synthetic generation excluded from timing):1M activation with signature,
compressed/raw hashes, structural validation and disk publication134.8ms; warm-cache offline
re-verification177.3ms. Reader heap delta after GC about26.0MB. Go HeapSys125.3MB in that
process includes arenas retained from fixture generation and is **not service private RAM**.
No cold OS startup or real update peak RSS measurement. Both old/new buffers may coexist
at activation; raw safety limit512MiB can exceed the70MiB target substantially. Memory mapping
is not implemented or benchmarked; choosing the supplied compact buffer avoids unmap hazards.

| Other workload | ns/op | B/op | allocs/op |
|---|---:|---:|---:|
| Blocked DNS processing | 1005 | 240 | 7 |
| Allowed DNS via local fake upstream | 44368 | 7280 | 63 |
| Direct health API | 1729 | 2009 | 22 |
| Persisted flag update | 185374 | 22889 | 273 |
| Framed in-process IPC read | 52043 | 20103 | 320 |

DNS processing benchmarks do not include native adapter integration. In-process IPC includes
framing/client/handler but excludes Windows pipe/token/SCM. Do not equate it with native latency.

```sh
go test ./core/policy -run '^$' -bench . -benchtime=100ms -benchmem
go test ./enforcement/dns ./internal/api ./transport/server -run '^$' -bench . -benchtime=150ms -benchmem
go run scripts/measure_intelligence.go
```

The measurement script generates fixtures outside measured client timing; it is not a runtime
cloud compiler dependency. It reports reader bytes, GC heap delta, warm load and verification.
70MiB private RAM and <1% idle CPU remain unverified engineering targets. Process smaps_rollup
was inaccessible during the smoke test. Native Windows startup, steady/peak private memory,
idle CPU, update activation and graceful shutdown must be measured on supported VMs with a
real signed dataset and defined observation interval. No service performance guarantee follows
from these microbenchmarks.

## Phase4 continuation measurements (2026-10-14)

Go1.27.2 linux/amd64, same AMD EPYC9V74 container. Final short run, benchtime150ms;
recorded in docs/validation/phase4/final-benchmarks.txt. These samples are not production
throughput estimates and are not a controlled comparison against historical Phase3 values.

| Workload | ns/op | B/op | allocs/op |
|---|---:|---:|---:|
| Exact local policy | 394.4 | 128 | 3 |
| Subdomain local policy | 582.1 | 160 | 3 |
| SafeSearch policy decision | 484.4 | 144 | 3 |
| SafeSearch A mapping through local fake upstream | 64858 | 8622 | 90 |
| Blocked DNS | 813.8 | 240 | 7 |
| Allowed DNS through local fake upstream | 39801 | 7281 | 63 |
| Framed in-process IPC read | 55329 | 20125 | 320 |

SafeSearch DNS includes target exchange, parsing, policy checks, record filtering, synthesized
CNAME and bounded observation update. Its additional allocations are small per-request DNS
objects, not dataset copies or per-category maps. No optimization/production speed claim.
Observation storage is capped at12 records per listener; metadata requests do not trigger DNS.
Active verification creates at most two transient workers, never AI/UI runtime or busy polling.

Compiled Linux daemon smoke sampled2.573ms from process launch to parsed ready output and
1.023ms from SIGTERM to exit. One warm-cache run, two local rules plus enabled provider mappings,
no dataset, no native IPC/network attachment. See final-smoke.txt. OS startup/cold disk and
Windows SCM are not measured by this sample. /proc smaps_rollup was inaccessible; private RAM
and idle CPU are UNAVAILABLE, so70MiB/<1% targets remain unverified. Real dataset update memory
and native browser/provider response latency also remain unmeasured.

```sh
go test ./core/policy ./enforcement/dns ./transport/server -run '^$' \
  -bench 'SafeSearch|BlockedDNS|AllowedDNS|Exact|Subdomain|InProcessIPCRead' \
  -benchtime=150ms -benchmem
python3 scripts/smoke.py
```

## Phase4B measured samples (2026-10-14)

Go1.27.2 linux/amd64, AMD EPYC9V74, benchtime200ms. Final sequential samples are in
validation/phase4b/final-benchmarks.txt; an earlier run overlapped builds/race/fuzz workloads
and is retained separately. Do not infer a controlled speed comparison from historical samples.

| Workload | ns/op | B/op | allocs/op |
|---|---:|---:|---:|
| Exact policy | 406.4 | 128 | 3 |
| Subdomain policy | 605.2 | 160 | 3 |
| SafeSearch policy | 512.7 | 144 | 3 |
| SafeSearch target-cache hit DNS processing | 6324 | 2208 | 46 |
| SafeSearch target-cache miss, fake upstream | 62320 | 10515 | 114 |
| Allowed DNS, fake upstream | 46763 | 7280 | 63 |
| Parallel cached DNS processing | 2040 | 2208 | 46 |
| Framed in-process health request | 54369 | 20122 | 319 |

The parallel result is amortized throughput per operation, not individual response latency.
Cache-miss validation/copying adds allocations; cache hits avoid upstream IO. Real internet,
Windows pipe, system DNS and browser latency are not measured by these benchmarks. After a
benchmark-visible allocation increase in blocked responses, a no-observation fast path avoids
normalizing names when there is no provider evidence to invalidate; its separate blocked-DNS sample1017ns/op (240B,7 allocations)
is retained under validation/phase4b. No security check is bypassed on cached responses.

The portable harness ran10000 real local UDP requests:9999 target-cache hits/one miss, one
retained cache response86 serialized wire bytes. Runtime heap after traffic/GC314072 bytes,
HeapSys7798784 and stack589824 bytes, including the fake upstream and fixture host. These are
not installed-service private memory. Three goroutines remain after host shutdown (main and
fake upstream listeners). Mean local UDP RTT55.675us; in-process startup0.101ms/shutdown0.081ms.
Compiled-process smoke startup3.624ms/shutdown2.414ms was a separate warm, no-dataset sample.

Synthetic dataset rerun:10k/100k/1M reader buffers260165/2600165/26000165 bytes. The1M buffer
is24.8MiB; verification/activation158.254ms, warm offline re-verification251.253ms, GC heap delta
26009800 bytes. Fixture generation inflates HeapSys, so do not call it service RSS. No real
signed production dataset was provided. Old/new buffers may coexist during update.

Private RAM/working set, representative idle/load CPU and startup/update peaks remain
UNMEASURED on Windows.70MiB/<1% targets remain unverified. Reproduce native private/RSS/idle
CPU and Go runtime samples with windows-safesearch-verify.ps1, and SCM startup/CLI round-trip
with windows-check.ps1. See SAFESEARCH_VERIFICATION.md for exact workload/evidence restrictions.

```sh
go test ./core/policy ./enforcement/dns ./transport/server -run '^$' \
  -bench 'SafeSearch|Exact|Subdomain|BlockedDNS|AllowedDNS|InProcessIPCRead' \
  -benchtime=200ms -benchmem
go run scripts/measure_safesearch.go
go run scripts/measure_intelligence.go
```

## Phase 5 measurements

Run `python3 scripts/phase5-validate.py --benchmarks` for retained portable samples. These
are fake-upstream microbenchmarks, not internet DNS latency or Windows service measurements.
Use scripts/windows-resources.ps1 for explicitly labeled Idle, DNSLoad and opt-in
DatasetUpdate captures. It records sampled process private bytes/working set, CPU time,
Go heap/dataset metadata and request outcomes. Sampling can miss brief peaks; a run that
does not contain a completed new dataset update does not qualify update peak memory.
See WINDOWS_ACCEPTANCE.md for complete commands, scope and limitations. Windows startup,
shutdown, attachment/deactivation, crash/reboot and real-browser measurements remain
native acceptance requirements. No measured Windows 70MiB claim is made here.

Executed Phase5 samples (Go1.27.2 linux/amd64, Xeon Platinum8573C, shared runtime):
- Isolated follow-up: SafeSearch policy1486ns/op,144B/3allocs; cache-hit DNS22268ns/op,
  2208B/46allocs; fake-upstream miss303644ns/op,10518B/114allocs.
- Unmodified Phase4B measured in the same runtime:1716ns policy,23175ns cache hit,
  378234ns miss. These short samples do not establish a statistically significant speedup.
  The substantially lower historical handoff figures are not directly comparable here.
- Compiled Linux smoke startup24.243ms/shutdown19.990ms without dataset. The separate
  in-process fixture startup1.813ms/shutdown0.146ms is a different measurement boundary.
- Synthetic1M reader26000165bytes (~24.8MiB), heap delta26009400bytes. Harness generation
  leaves Go heap reservations; these numbers do not establish Windows private process memory.
- Portable resource run:10000 local UDP queries,mean376417ns round-trip,one retained86-byte
  wire-cache entry. Not internet latency, background-service private RAM or idle CPU.

Full logs, original failed attempts and final acceptance checks are retained under
validation/phase5. Windows private-memory/CPU and real update peaks remain unmeasured.
