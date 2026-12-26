// Package testdataset creates signed synthetic fixtures with the actual cloud compiler.
package testdataset

import (
	"aegis-intelligence/pkg/dataset"
	"aegis-intelligence/pkg/release"
	"aegis-intelligence/pkg/updater"
	"aegis/internal/intelligence"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"strconv"
	"testing"
	"time"
)

func Key(t testing.TB) (ed25519.PrivateKey, intelligence.Trust) {
	t.Helper()
	pub, key, e := ed25519.GenerateKey(rand.Reader)
	if e != nil {
		t.Fatal(e)
	}
	return key, intelligence.Trust{Repository: "fixture/repository", KeyID: release.KeyID(pub), PublicKey: base64.StdEncoding.EncodeToString(pub)}
}
func Bundle(t testing.TB, key ed25519.PrivateKey, v uint64, entries []dataset.Entry) ([]byte, []byte, []byte) {
	t.Helper()
	raw, e := dataset.Compile(entries)
	if e != nil {
		t.Fatal(e)
	}
	gz, e := release.Compress(raw)
	if e != nil {
		t.Fatal(e)
	}
	stamp, e := time.Parse("20060102150405", strconv.FormatUint(v, 10))
	if e != nil {
		t.Fatal(e)
	}
	m := release.Manifest{SchemaVersion: 1, DatasetVersion: v, CreatedAt: stamp.Format(time.RFC3339), MinimumClientVersion: release.ClientVersion, FormatVersion: 1, NormalizationVersion: 1, CategoryDefinitions: dataset.Categories, DomainCount: len(entries), CompressedSize: int64(len(gz)), UncompressedSize: int64(len(raw)), ArtifactSHA256: release.Hash(gz), DatasetSHA256: release.Hash(raw), ArtifactName: release.ArtifactName, ArtifactURL: release.AssetURL("fixture/repository", release.Tag(v), release.ArtifactName), ReleaseTag: release.Tag(v), SigningKeyID: release.KeyID(key.Public().(ed25519.PublicKey)), SourceSummary: []release.SourceSummary{{ID: "synthetic-test", Accepted: len(entries), Unique: len(entries), DownloadSize: 10}}}
	b, e := release.Encode(m)
	if e != nil {
		t.Fatal(e)
	}
	return b, release.Sign(b, key), gz
}
func Store(dir string, t intelligence.Trust) *updater.Store {
	k, _ := release.Public(t.PublicKey)
	return &updater.Store{Dir: dir, Repository: t.Repository, Keys: map[string]ed25519.PublicKey{t.KeyID: k}}
}
