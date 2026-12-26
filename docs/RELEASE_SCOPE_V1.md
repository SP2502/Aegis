# AEGIS v1 release scope freeze

Status: **Phase 1 scope frozen for implementation**  
Date: 2026-11-02  
Applies to: Go backend, Windows Bridge, Flutter desktop frontend and reviewed CLI

This document is the product boundary for the first AEGIS desktop release. It does not claim
that the release has passed native qualification. A feature is release-ready only after its
later build and testing gates pass. Protocol v1 remains fixed; no endpoint may be invented to
make a UI control appear complete.

## Release definition

AEGIS v1 is a Windows desktop control surface for an independent Go protection service. It
provides local DNS policy, four intelligence categories, exact-host Google/Bing SafeSearch,
custom domain rules, signed-dataset status/update requests, health evidence, bounded operational
events and Commitment Guard status. The service remains authoritative. The frontend
does not imply protection merely because it is open or a switch is configured.

The ordinary frontend runs unelevated. Public evidence is readable by an ordinary authenticated
local user. Private policy/rule data and mutations retain backend administrator authorization.
Reviewed one-shot mutations may use the existing fixed `aegisctl.exe` elevation allowlist with
explicit UAC consent. Flutter itself is never elevated.

## Frozen product decisions

- Windows is the only production desktop target for v1. Other runners remain development source,
  not production enforcement claims.
- Protocol v1 advertises the 46 implemented operations listed below.
- `events.subscribe` is excluded from the advertised contract.
- Commitment Guard supports self-managed and partner authorization for adult-category disable,
  SafeSearch disable, and Windows service removal. External clock and native Windows
  qualification remain pending.
- Events are bounded snapshots. Streaming is not part of v1.
- System-DNS activation, deactivation and recovery are reviewed administrator API/CLI functions.
  Since 2026-12-14 the Overview screen (and Protection since 2026-12-24) offers "Turn on filtering" (confirmation, then UAC, with
  resume after restart). The UI has no control to deactivate or recover.
- SafeSearch covers Google (with country hosts), Bing, DuckDuckGo, Brave Search and Ecosia, and
  YouTube Restricted Mode as a separate choice (extended at the owner's request on 2026-12-24).
  It does not claim other engines, browser DoH control, general VPN/proxy support or HTTPS interception.
- Proton VPN is filtered through its tunnel, and other full-tunnel VPNs where their firewall
  permits it (added at the owner's request on 2026-12-25). Otherwise filtering pauses. No VPN
  is claimed as supported until it has been tried.
- Dataset verification, download, activation, rollback and trust remain in Go. Flutter only
  displays backend evidence and requests a queued update.
- Restore defaults is excluded because protocol v1 has no reset operation.
- The window opens only when the user opens it; start-at-login was removed on 2026-12-14. Tray,
  explicit close-to-tray, notifications and window-state persistence are
  included in the v1 desktop build scope. Their Phase 3 source is implemented; native Windows
  compilation and runtime acceptance remain later gates.
- Production release requires an independently trusted repository/key configuration. Fixture
  keys, preview data and synthetic manifests are never production identity.

## Backend operation contract

Permission meanings: **Read** is available to an authenticated local caller; **Admin** requires
an elevated administrator token. “UI core” means the Flutter release consumes the operation.
“API/CLI” means supported backend behavior without a v1 GUI control.

| Operation | Permission | v1 consumer and disposition |
|---|---|---|
| `system.getInfo` | Read | API/CLI diagnostics; copyable app information may include safe fields |
| `system.getResources` | Read | UI core: backend Go resource evidence |
| `system.getCapabilities` | Read | UI core: feature/operation capability gating |
| `system.getHealth` | Read | UI core: connection and service health anchor |
| `protection.getStatus` | Read | API/CLI compatibility status |
| `protection.getModules` | Read | API/CLI module inventory |
| `protection.getCoverage` | Read | UI core: verified coverage evidence |
| `protection.getCategories` | Read | UI core: four category settings and policy version |
| `protection.setCategoryEnabled` | Admin | UI core: reviewed versioned category mutation |
| `module.getStatus` | Read | API/CLI module diagnostic |
| `module.setEnabled` | Admin | API/CLI compatibility mutation; no generic UI switch |
| `rules.list` | Admin | UI core: private paged rule management |
| `rules.add` | Admin | UI core: reviewed versioned add |
| `rules.update` | Admin | UI core: edit/enable/disable/undo with CAS |
| `rules.delete` | Admin | UI core: single/bounded bulk delete with partial-result handling |
| `rules.validate` | Read | UI core: domain/scope validation before submission |
| `rules.test` | Admin | API/CLI policy diagnostic; no v1 GUI tester |
| `dns.getStatus` | Read | API/CLI DNS listener diagnostic |
| `dns.getConfiguration` | Admin | API/CLI private configuration diagnostic |
| `safesearch.getStatus` | Read | UI core: configuration and verification evidence |
| `safesearch.getProviders` | Read | API/CLI provider inventory; UI remains Google/Bing only |
| `safesearch.configure` | Admin | UI core: independent Google/Bing versioned mutation |
| `safesearch.verify` | Admin | UI core: explicit local DNS mapping verification |
| `config.get` | Admin | UI core: fresh policy version and private configuration |
| `config.validate` | Admin | API/CLI validation of the active runtime configuration |
| `config.update` | Admin | API/CLI full versioned configuration update |
| `browser.getBlockSnapshot` | Read | Verified pilot browser block list and its dataset and policy versions |
| `commitment.getStatus` | Admin | UI core when authorized; otherwise restricted status |
| `commitment.requestChange` | Admin | Guard enrollment, request, partner approval, cancellation, and removal authorization |
| `events.listRecent` | Read | UI core: bounded operational events, never browsing history |
| `events.clear` | Admin | API/CLI maintenance; no v1 GUI control |
| `intelligence.getStatus` | Read | UI core: dataset availability/authenticity/recovery evidence |
| `intelligence.getDatasetInfo` | Read | API/CLI alias/detail surface |
| `intelligence.getCategories` | Read | API/CLI category definitions |
| `intelligence.getLastError` | Read | API/CLI update diagnostic |
| `intelligence.lookupDomain` | Admin | API/CLI diagnostic; explicitly not a safety verdict |
| `intelligence.checkForUpdates` | Admin | API/CLI queue alias |
| `intelligence.update` | Admin | UI core: queue request only, not completion evidence |
| `network.getStatus` | Read | UI core: attachment/recovery/verification evidence |
| `network.getRecoveryStatus` | Read | API/CLI recovery alias |
| `network.getAdapters` | Admin | API/CLI native adapter inventory |
| `network.checkCompatibility` | Admin | API/CLI fail-closed compatibility result |
| `network.prepareActivation` | Admin | Reviewed API/CLI preparation; no settings change |
| `network.activate` | Admin | Reviewed API/CLI only; explicit transaction and consent |
| `network.deactivate` | Admin | Reviewed API/CLI only; explicit consent and Guard checks |
| `network.verify` | Admin | API/CLI system DNS-path verification |
| `network.recover` | Admin | Emergency reviewed API/CLI recovery with explicit consent |

The following dispatcher stubs are not protocol-v1 operations and must not be advertised or
called by the frontend:

| Excluded operation | v1 decision |
|---|---|
| `events.subscribe` | Deferred; bounded polling is sufficient for v1 |

## UI control contract

| Surface | Control | Source of truth | Permission and outcome |
|---|---|---|---|
| Global | Eight sidebar destinations | Local navigation | Unelevated; selected state and keyboard semantics required |
| Global | `Ctrl+1`–`Ctrl+8`, `Ctrl+R` | Local navigation / backend refresh | Unelevated; refresh never mutates policy |
| Global | Refresh evidence | Read operations above | Shows loading, disconnected and protocol-failure states |
| Global | Minimize, maximize, close, exit | Native window adapter | UI process only; never stops the service |
| Overview | Review protection | Local navigation | Opens Protection; does not activate protection |
| Overview | Inspect health/coverage details | Local navigation/read evidence | Never converts configured state into verified coverage |
| Protection | Four category switches | `protection.setCategoryEnabled` | Admin/UAC path; confirmation when reducing protection; refresh after outcome |
| Protection | SafeSearch/custom-rule links | Local navigation | No mutation |
| SafeSearch | Independent Google/Bing switches | `safesearch.configure` | Admin/UAC path; no unsupported providers or modes |
| SafeSearch | Verify local DNS mapping | `safesearch.verify` | Admin; reports sampled DNS evidence only |
| Custom Rules | Search/filter/page/select | Local view over `rules.list` | Private data cleared when authorization is lost |
| Custom Rules | Add | `rules.validate`, `rules.add` | Validation plus reviewed admin/UAC path |
| Custom Rules | Edit/enable/disable/undo | `rules.update` | Requires an already authorized private-rule session |
| Custom Rules | Delete/bulk delete | `rules.delete` | Admin; maximum 20 per batch; partial failures preserved |
| Intelligence | Check for updates | `intelligence.update` | Admin/UAC path; success means queued only |
| System Health | Refresh | Read operations | Non-mutating; simple/advanced views remain evidence-based |
| Accountability | Mode and pending approval | `protection.getCoverage`, `commitment.getStatus` | Desktop reads the public Guard summary. Detailed status requires an administrator. |
| Accountability | Enroll, request, approve, or cancel | `commitment.requestChange` | Windows elevation is scoped to the selected action. A partner enters their passphrase in the elevated console. |
| Accountability | Apply approval | `protection.setCategoryEnabled`, `safesearch.configure` | The service checks and consumes the matching approval. |
| Accountability | Remove Aegis | Installed Aegis uninstaller | Opens the uninstaller to request or apply removal authorization. |
| Settings | System/light/dark appearance | Local preference | Unelevated and persisted locally |
| Settings | Copy application information | Local clipboard plus safe evidence | Copy failure must be visible |
| Settings | Tray/close/startup/notification/window options | Native desktop adapters | Included v1 build scope; opt-in except benign state memory |
| Settings | Restore defaults | None | Disabled; no reset endpoint exists |

## Required behavior across every control

- Loading, success, permission denial, policy lock, cancellation, timeout, conflict, disconnected
  and malformed-response states must be explicit.
- A queued request is not a completed update; a configured switch is not verified enforcement.
- Writes are never automatically replayed after an uncertain transport outcome.
- Versioned mutations fetch a fresh policy version and surface conflicts for user review.
- Losing authorization clears private rule/configuration/Commitment data.
- Fixture mode is visibly permanent and never falls back from a failed production connection.
- Unsupported actions remain disabled with a concrete explanation; no cosmetic success paths.

## Build-phase exit criteria

Phase 1 is complete when this document and the generated operation allowlist agree, every
visible control is represented above, and later work does not add an endpoint or feature without
an explicit scope amendment. Phase 2 must implement/harden the backend within this boundary.
Formal release testing does not begin until all construction phases have their own exit gates.

## Purpose and pages (2026-12-26)

Aegis is for people who want to quit porn. It is not presented as a security product. Pages:
Today (own day count, reason, urge button), Urge help (guided ten minutes by feeling, block a
website), My progress (calendar, milestones, own patterns),
Blocked content, Safe search, My websites, My commitment, Settings, and behind Settings the
Block list and Fix a problem. Earlier page names in this document mean Overview = Today,
Protection = Blocked content, Custom Rules = My websites, Intelligence = Block list, System
Health = Fix a problem, Accountability = My commitment.

- The day count, reason, urge history (time, feeling, outcome) and beaten urges are the person's own record in frontend preferences.
  They are never sent to the service or anywhere else and are not evidence of anything.
- While a commitment is active the service accepts one kind of rule change: a new block for a
  whole site (`rules.add`). Everything that could loosen protection stays refused.
