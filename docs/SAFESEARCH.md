# SafeSearch — exact-host DNS adapters

Official documentation reviewed on 2026-10-14; rows from DuckDuckGo down on 2026-12-24:

| Provider | Exact queried host | CNAME target | Official source |
|---|---|---|---|
| Google | www.google.com | forcesafesearch.google.com | [Google](https://support.google.com/websearch/answer/186669?hl=en) |
| Bing | www.bing.com | strict.bing.com | [Microsoft](https://support.microsoft.com/en-us/bing/blocking-explicit-content-with-safesearch) |
| Bing Edge sidebar | edgeservices.bing.com | strict.bing.com | Same Microsoft source |
| Google country hosts | 186 hosts in `core/safesearch/google_domains.go` | forcesafesearch.google.com | [Google list](https://www.google.com/supported_domains) |
| DuckDuckGo | duckduckgo.com | safe.duckduckgo.com | [DuckDuckGo](https://duckduckgo.com/duckduckgo-help-pages/features/safe-search) |
| Brave Search | search.brave.com | forcesafe.search.brave.com | [Brave](https://search.brave.com/help/safesearch) |
| Ecosia | www.ecosia.org | strict-safe-search.ecosia.org | [Ecosia](https://support.ecosia.org/article/562-how-to-enforce-safe-search-at-your-organization) |
| YouTube Restricted Mode | www.youtube.com, m.youtube.com, youtubei.googleapis.com, youtube.googleapis.com, www.youtube-nocookie.com | restrict.youtube.com | [Google](https://knowledge.workspace.google.com/admin/youtube/control-youtube-content-available-to-users) |

Brave's page refuses automated reading; its record was taken from a search summary of that
page and then confirmed by a live lookup and TLS check. YouTube is never part of the default
set, because Restricted Mode also hides comments and many ordinary videos. Country hosts share
Google's mapping but are not probed, and a visit to one is not kept as evidence.

No provider IP is hardcoded. The configured upstream resolves target A/AAAA records on
requests; no GitHub/content-classification call is involved. Exact normalization supports
case/trailing dots and domain boundaries. No wildcard is
included. Other providers and search domains remain outside this adapter's coverage.

## Policy and DNS behavior

P01 and SafeSearch policy must both be enabled, with selected provider IDs.
Custom blocks and enabled category blocks outrank mappings. Custom allow rules do not bypass
a selected mapping. Disabling P01 disables P01-A effectively while preserving its preference.
Commitment Guard continues to restrict ordinary configuration mutations. Network emergency
recovery remains independent; it is not blocked by SafeSearch policy.

A/AAAA queries map to the canonical provider target and accept only the relevant bounded
CNAME/address chain. Successful replies preserve client question/ID and synthesize the
original-host CNAME, with TTLs capped at 60 seconds and AD cleared. A failed target, cycle,
blocked target, private address or malformed answer yields SERVFAIL instead of forwarding the
original search name. Valid address absence needs a relevant SOA and is reported as no_address; a bare empty AAAA
answer is also accepted, since home routers drop the SOA and IPv4 still needs an address.
NODATA for both families is DEGRADED, not verified usable protection.

CNAME, HTTPS/SVCB, TXT and other record queries receive only the mandatory alias. Original-host
service hints are not forwarded. Unrelated queries keep the ordinary forwarding path. An
upstream alias into a mapped search host is refused rather than modifying the unrelated query.
There is no guarantee for DNAME, alternative endpoints, direct IPs or existing cached answers.
Synthesized mapping is incompatible with independently validating signed-provider DNSSEC;
AEGIS neither validates DNSSEC nor manufactures valid signatures. Trustworthy upstream DNS
is still required. No local hosts-file, browser policy, DoH, certificate or firewall changes.

## Live commands

Windows commands use authenticated SCM-verified service IPC by default. Run configuration
changes and active verification from an appropriately elevated administrative CLI; leave the
future UI unelevated. On Unix, provide the authenticated development socket endpoint; mutations
require a root peer. There is no fallback to an unauthenticated listener.

```sh
aegisctl safesearch providers
aegisctl safesearch enable google bing
aegisctl safesearch verify
aegisctl --json safesearch status
aegisctl rules test www.google.com
aegisctl safesearch disable
```

Enable replaces selected providers; it does not attach Windows DNS or enable a disabled P01.
CAS persists and updates the live Core atomically. Unknown/duplicate providers and arbitrary
target fields are rejected. Rules test reports a decision only. Offline SafeSearch status
reports configuration and cannot inspect a live resolver. See BACKEND_API.md for JSON framing.

Verification sends fixed provider A/AAAA queries through the running resolver over UDP/TCP;
if production endpoints have been prepared, both IPv4/IPv6 loopback listeners are checked.
Otherwise it checks the development listener. One host-level matrix at a time; at most two
workers and a ten-second deadline. Server/client bounds are 15/20 seconds respectively.
No background polling or content downloads. Repeated explicit verification has a thirty-second
cooldown for the same policy version; fresh configuration permits a new check. Twelve bounded observations per endpoint, reset
on restart and rejected on policy-version mismatch, future timestamps or five-minute expiry.
A busy second call returns verification_in_progress:true without another probe matrix.

## Status meaning

- DISABLED: SafeSearch or its P01 parent disabled.
- UNAVAILABLE: listener stopped, mappings not yet verified, incomplete/expired matrix.
- DEGRADED: target resolution/probe failed or neither family has a usable target address.
- PARTIALLY_ENFORCED: current complete DNS matrix passed; browser effects remain unverified.
- ENFORCED is never emitted by these DNS-only probes.

`system_dns_configured` is a separate native attachment fact. `system_wide_enforced:false` and
`browser_verified:false` remain explicit even if production listener probes pass. Each
no_address result identifies absent IPv6/IPv4 data; DNS success does not imply both families
have endpoints. Probe timestamps are recent samples, not continuous enforcement guarantees.
DoH, Secure DNS, VPNs, proxies, alternate search domains, cached answers and application-specific
resolvers can bypass this path. Bypass limitations are reported; automatic detection or browser
policy changes are not implemented. No browser automation was performed for this milestone.

## Native/browser qualification still required

On disposable Windows10/11 VMs, first qualify SCM/pipe authorization, adapter source modes and
restoration from Phase2/3. With independently provisioned production cloud trust, verify real
category blocking and allowed resolution, then explicit DNS activation/rollback. Test both
production loopbacks/transports/families, port conflicts, network changes and restart recovery.

In each supported browser, test ordinary Windows DNS and Secure DNS enabled/disabled; inspect
Google's SafeSearch page and Bing settings for the provider lock, test Edge sidebar, cached
answers, VPN/proxy bypass and network loss. Record results by browser/version/configuration.
Do not interpret this manual checklist or cross-compilation as passed runtime evidence.

## Reproduce portable tests

```sh
go test -race ./core/policy ./core/safesearch ./enforcement/dns ./internal/api ./internal/app ./cmd/aegisctl ./transport/...
python3 scripts/smoke.py
go test ./core/policy ./enforcement/dns -run '^$' -bench SafeSearch -benchtime=150ms -benchmem
```

Fixtures are local fake DNS servers. Tests cover exact matching, block/category/allow precedence,
UDP/TCP A/AAAA, NODATA, wrong/ambiguous/cyclic/blocked/private targets, stripped extras,
non-address aliases, concurrent reload, cancellation, restart/expiry, API authorization,
CAS persistence, framed IPC and compiled daemon/CLI behavior. Native Windows/browser coverage
and encrypted-DNS bypass prevention remain unverified.

## Phase4B corrections

Target requests coalesce in existing workers; validated positive and SOA-proven NODATA data
cache for at most60s, bounded by the smallest answer TTL and SOA TTL/MINIMUM. TTL0 and errors
are not retained. Each hit returns a private copy with aged TTLs and rechecks current policy.
Verification invalidates entries while preserving flights. Cache is max32 combinations,
never ordinary queried names. TargetCheckedAt/from_cache distinguish upstream data age from
local DNS observation time; entries reset on resolver restart. Dataset policy conflicts also
invalidate evidence without requiring a config version increment.

CNAME/data coexistence is rejected across both address families, not only the requested type.
Address RRsets use their minimum TTL; negative replies retain one relevant bounded SOA.
Synthesized responses acknowledge EDNS and DO while stripping options/ECS and clearing AD.
Malformed/non-root/multiple OPT records fail safely; supported UDP truncation falls back to
TCP for upstream targets. Non-address provider replies still carry only the reviewed alias.

Provider summaries expose configured/active/local states, latest DNS check, failure reason,
current system-DNS facts and browser UNVERIFIED. DNSSEC compatibility is explicitly
SYNTHESIZED_NOT_VALIDATED. Bypass detection is NOT_IMPLEMENTED: known limitations do not
pretend to be measured browser settings. See SAFESEARCH_VERIFICATION.md for actual qualification.
