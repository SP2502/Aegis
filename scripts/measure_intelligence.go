//go:build ignore

// Run explicitly; synthetic fixture generation is outside the measured client path.
package main

import (
	"aegis-intelligence/pkg/dataset"
	"aegis-intelligence/pkg/release"
	"aegis-intelligence/pkg/updater"
	"aegis/core/policy"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"time"
)

func main() {
	for _, n := range []int{10000, 100000, 1000000} {
		measure(n)
	}
}
func measure(n int) {
	dir, e := os.MkdirTemp("", "aegis-measure-*")
	must(e)
	defer os.RemoveAll(dir)
	entries := make([]dataset.Entry, n)
	for i := range entries {
		entries[i] = dataset.Entry{Domain: fmt.Sprintf("d%07d.example", i), Exact: 1}
	}
	raw, e := dataset.Compile(entries)
	must(e)
	compressed, e := release.Compress(raw)
	must(e)
	pub, key, e := ed25519.GenerateKey(rand.Reader)
	must(e)
	m := release.Manifest{SchemaVersion: 1, DatasetVersion: 20261012060000, CreatedAt: "2026-10-12T06:00:00Z", MinimumClientVersion: release.ClientVersion, FormatVersion: 1, NormalizationVersion: 1, CategoryDefinitions: dataset.Categories, DomainCount: n, CompressedSize: int64(len(compressed)), UncompressedSize: int64(len(raw)), ArtifactSHA256: release.Hash(compressed), DatasetSHA256: release.Hash(raw), ArtifactName: release.ArtifactName, ArtifactURL: release.AssetURL("fixture/repository", release.Tag(20261012060000), release.ArtifactName), ReleaseTag: release.Tag(20261012060000), SigningKeyID: release.KeyID(pub), SourceSummary: []release.SourceSummary{{ID: "synthetic", Accepted: n, Unique: n, DownloadSize: 1}}}
	b, e := release.Encode(m)
	must(e)
	sig := release.Sign(b, key)
	path := filepath.Join(dir, "artifact.gz")
	must(os.WriteFile(path, compressed, 0600))
	entries = nil
	raw = nil
	compressed = nil
	runtime.GC()
	var before runtime.MemStats
	runtime.ReadMemStats(&before)
	store := &updater.Store{Dir: filepath.Join(dir, "installed"), Repository: "fixture/repository", Keys: map[string]ed25519.PublicKey{release.KeyID(pub): pub}}
	started := time.Now()
	must(store.ActivateFile(b, sig, path))
	activation := time.Since(started)
	runtime.GC()
	var steady runtime.MemStats
	runtime.ReadMemStats(&steady)
	snap := store.Snapshot()
	started = time.Now()
	sum := uint16(0)
	for i := 0; i < 100000; i++ {
		sum |= snap.Dataset.LookupNormalized("d0000500.example")
	}
	lookup := time.Since(started)
	s, e := policy.Compile(nil, policy.Options{Version: 1, EnabledCategoryMask: 1})
	must(e)
	engine := policy.New(s)
	engine.SetCategorySource(category{snap.Dataset, m.DatasetVersion})
	started = time.Now()
	for i := 0; i < 100000; i++ {
		d, e := engine.Evaluate("d0000500.example")
		must(e)
		sum |= d.MatchedCategoryMask
	}
	decision := time.Since(started)
	// Reload re-verifies from disk; this is a warm-cache startup proxy, not cold OS boot.
	started = time.Now()
	must(store.LoadOffline())
	offline := time.Since(started)
	json.NewEncoder(os.Stdout).Encode(map[string]any{"domains": n, "reader_bytes": snap.Dataset.Bytes(), "compressed_bytes": m.CompressedSize, "heap_delta_bytes": int64(steady.HeapAlloc) - int64(before.HeapAlloc), "go_heap_sys_bytes": steady.HeapSys, "verification_activation_ms": float64(activation.Microseconds()) / 1000, "warm_offline_load_ms": float64(offline.Microseconds()) / 1000, "lookup_ns": float64(lookup.Nanoseconds()) / 100000, "policy_ns": float64(decision.Nanoseconds()) / 100000, "checksum": sum})
	runtime.KeepAlive(snap)
}

type category struct {
	r *dataset.Reader
	v uint64
}

func (c category) LookupNormalized(s string) (uint16, uint64) { return c.r.LookupNormalized(s), c.v }
func must(e error) {
	if e != nil {
		panic(e)
	}
}
