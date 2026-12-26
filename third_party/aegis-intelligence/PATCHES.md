# Client snapshot integration patches

Source: user-supplied AEGIS_Cloud_Intelligence.zip. Original archive/file digests are
in UPSTREAM.json. No published remote module/tag or overall source-code license was
available. This copy contains only supplied client packages and fixtures, with these
reviewable local changes (no binary-format or normalizer divergence):

- release: authenticate exact bytes/64-byte signature against pinned keys before parsing;
  reject duplicate/noncanonical JSON keys, invalid UTF-8 and excessive nesting; typed
  signature/compatibility/integrity errors; stream file-backed compressed hash then bounded
  gzip decompression rather than copying compressed and raw buffers into memory together.
- updater: fetch latest signature before interpreting downloaded manifest; publication
  races fail closed. Stage artifact on disk, ActivateFile re-verifies before commit.
- store: use Windows MoveFileEx write-through replacement (existing host x/sys dependency), persist immutable compressed generations and atomic high-water pointer, publish
  committed snapshot before post-rename fsync confirmation; retain the actually valid previous
  snapshot after corruption recovery; prune only obsolete numeric generation directories.
- tests: shared normalization/binary goldens retained, signature/binary/streaming hardening
  coverage added. Existing upstream tests still run separately from backend tests.

No compiler/publisher/source-download processes run in the backend. Reconcile these changes
with the upstream before switching to a released version. Windows rename/durability behavior
still needs native qualification. The compatibility Activate(bytes) path is retained for
existing tests/callers; the host uses file-backed downloads.
