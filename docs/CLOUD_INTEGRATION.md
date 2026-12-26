# Cloud intelligence integration

The supplied `AEGIS_Cloud_Intelligence.zip` has module path `aegis-intelligence`, not a
published GitHub module. The owner reports the separately deployed cloud pipeline complete and working. This backend
checkout has not been supplied that deployment's actual repository identity, independently
trusted public verification key or release canaries. Updates therefore default to
**TRUST_NOT_CONFIGURED** here until provisioning; the pipeline itself is not being reopened. No test key is shipped
as production trust and no repository identity is invented.

`third_party/aegis-intelligence` contains the supplied four client packages and compatibility
fixtures. `UPSTREAM.json` pins the source archive and original file SHA-256 values. The local
Go module replacement makes this snapshot reproducible. Replace it with a pinned published
module only after the actual owner/module/tag is established. Cloud compiler commands,
fetchers, source processing, CI publisher and source downloads are absent from the host.

Local integration patches are recorded in `third_party/aegis-intelligence/PATCHES.md`:
exact-byte authentication before manifest interpretation, strict JSON, disk-backed artifact
verification/activation, valid predecessor retention and bounded generation cleanup. These
must be upstreamed/reconciled when replacing the snapshot. Supplied Blocklist Project license
and attribution notices are retained. The project source archive has no explicit overall
source-code license: the owner must establish that before public redistribution. Do not
assume the data source license licenses the entire software project.

The module's source is published at https://github.com/SP2502/Aegis_Database by the same author
under the MIT License. The copy here carries the changes listed in PATCHES.md.

## Configure trust

Obtain the **base64 Ed25519 public key** through an independently trusted administrative
channel from your cloud deployment. Never use the signing seed or a key downloaded with a
manifest as a trust anchor. Stop the backend first; on Windows use an elevated terminal:

```sh
aegisd config set-intelligence-trust --config <actual-config-path> \
  --repository <actual-owner>/<actual-repository> \
  --public-key-file <independently-trusted-verification.pub>
aegisd config validate --config <actual-config-path>
```

The key ID is derived with the cloud package's `release.KeyID`. Trust is persisted in the
owner-protected configuration and can change only offline, followed by restart. The running
service will not accept trust changes through general IPC. Configuration schema1 remains
compatible with existing files; omitted categories inherit adult=explicit_enabled, all other
categories=false. `intelligence:{}` leaves updates disabled.

## Verification and lifecycle

- Startup re-verifies the stored exact manifest bytes/signature and compressed/raw hashes,
  validates the binary, then opens one immutable buffer. Startup never waits for downloads.
- Without valid current data, try the recorded previous signed generation. Preserve the
  highest installed version during recovery. If both fail, local rules still work; dataset
  status is unavailable. No unsigned bundled category dataset is silently used.
- The managed SCM/foreground control host owns one cancellable scheduler. Next checks use
  24–30h jitter, persisted times, and 1/2/4/8/16h retry backoff after failed checks. No overlap;
  one queued manual update maximum. Plain development mode loads offline data without
  creating a competing updater/writer. Closing a frontend does not stop the scheduler.
- Fetch latest/download/manifest.json and manifest.sig; authenticate the exact bytes before
  JSON interpretation. A publication race causes verification failure and preserves old data.
- Signed artifact URLs must equal the expected repository/tag/name URL. HTTPS redirects are
  restricted to GitHub and its approved asset hosts, reject private/nonpublic resolved IPs,
  bound redirects/timeouts and do not use environment HTTP proxies. No per-domain requests.
- Compressed data streams to a private temporary file. Two disk-backed verification passes
  hash compressed data then decompress to a bounded raw buffer. Validate all records before
  atomic CURRENT.json replacement/publication. DNS continues through the old snapshot.
- Retain current and previous generations. After recovery, retain the actually valid previous
  snapshot rather than a corrupt high-water generation. Normal network downgrades and mutable
  same-version artifacts are rejected. Readers never unmap/close memory underneath a lookup.

Hard limits inherited from the supplied contract: manifest1MiB, compressed128MiB,
raw512MiB, ten million entries. No expansion into policy.Rule or per-category maps. A very
large permitted dataset can exceed the70MiB service target; limits are safety bounds, not
memory promises. During activation old and new raw buffers can coexist until GC. Windows
file rename/directory durability needs native power-loss qualification.

Manual `intelligence.update` / `checkForUpdates` queue the same verified check-and-apply job;
`accepted:true` confirms enqueueing only. Read intelligence.getStatus afterward. Conditional
HTTP/ETag requests and metered-network controls are not implemented. Failed-update status
never removes a working reader. API errors omit downloaded content and browsing domains.

Tests generate signed synthetic releases using the actual supplied compiler/verifier, also
consume the supplied format1 binary and normalization goldens. They are not proof that an
actual production GitHub release or signing deployment exists.

Phase 5 adds explicit public trust identity to intelligence status: trust_configured,
trusted_repository and trusted_key_id. These do not attest a genuine release download.
No genuine repository/key was supplied during this phase. Existing supplied verifier,
updater, immutable reader, origin restrictions, size bounds and anti-rollback remain the
implementation; no competing format or trust source was introduced. Native acceptance
instructions, including offline restart and owner-provided canaries, are in
WINDOWS_ACCEPTANCE.md.


## Outstanding backend deployment values at the Windows pause

| Value | State in this backend handoff | Source / handling |
|---|---|---|
| Actual GitHub owner/repository | Not supplied | Owner's working intelligence deployment; use exact owner/repository |
| Ed25519 public key (base64,32 decoded bytes) | Not supplied | Independently trusted channel; never obtain trust solely from the downloaded manifest |
| signing_key_id | Pending derivation | Existing CLI derives release.KeyID from that supplied public key; compare with deployment |
| Expected signed release tag/version | Not supplied | Known genuine release in that repository; retain manifest/signature/artifact hashes as evidence |
| Harmless known domains and expected masks | Not supplied | Owner-provided canaries for1/2/4/8 categories; not private browsing data |
| Download origin policy | Implemented, unchanged | github.com plus approved release-assets.githubusercontent.com / objects.githubusercontent.com redirects; signed repository/tag/artifact URL pinning |
| Production private signing key | Never needed by backend | Remains only in the cloud publisher's protected signing environment |

No GitHub access token or private signing seed is required for the documented public-release
client path. Do not place credentials in Flutter. Existing public-key provisioning command
above must run while the backend is stopped under the required administrative/file permissions,
then validate and restart. Report configured trust separately from successfully loaded signed
data. A temporary release-server outage does not disable independent local SafeSearch policy.
