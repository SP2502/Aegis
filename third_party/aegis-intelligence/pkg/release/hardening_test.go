package release

import (
	"aegis-intelligence/pkg/dataset"
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"testing"
)

func TestSignedIncompatibilityAndAmbiguousJSON(t *testing.T) {
	_, key, _ := ed25519.GenerateKey(rand.Reader)
	keys := map[string]ed25519.PublicKey{KeyID(key.Public().(ed25519.PublicKey)): key.Public().(ed25519.PublicKey)}
	for _, field := range []string{"key", "schema", "format", "normalization", "client", "time", "repository", "category"} {
		t.Run(field, func(t *testing.T) {
			m, _, _, _, _ := bundle(t)
			m.SigningKeyID = KeyID(key.Public().(ed25519.PublicKey))
			switch field {
			case "key":
				m.SigningKeyID = "wrong"
			case "schema":
				m.SchemaVersion = 2
			case "format":
				m.FormatVersion = 2
			case "normalization":
				m.NormalizationVersion = 2
			case "client":
				m.MinimumClientVersion = "99.0.0"
			case "time":
				m.DatasetVersion = 20260230000000
				m.ReleaseTag = Tag(m.DatasetVersion)
			case "repository":
				m.ArtifactURL = AssetURL("wrong/repo", m.ReleaseTag, ArtifactName)
			case "category":
				m.CategoryDefinitions = []dataset.Category{{ID: "adult", Bit: 2}}
			}
			b, _ := Encode(m)
			if _, e := VerifyManifest(b, Sign(b, key), keys, "owner/repo", ClientVersion, 0); e == nil {
				t.Fatal("invalid signed manifest accepted")
			}
		})
	}
	m, _, _, _, _ := bundle(t)
	m.SigningKeyID = KeyID(key.Public().(ed25519.PublicKey))
	b, _ := Encode(m)
	bad := append([]byte(`{"schema_version":1,`), b[1:]...)
	if _, e := VerifyManifest(bad, Sign(bad, key), keys, "owner/repo", ClientVersion, 0); e == nil {
		t.Fatal("duplicate keys accepted")
	}
	for _, sig := range [][]byte{nil, make([]byte, 63), make([]byte, 65)} {
		if _, e := VerifyManifest(b, sig, keys, "owner/repo", ClientVersion, 0); e == nil {
			t.Fatal("bad signature length")
		}
	}
}
func TestStreamingIntegrityFailures(t *testing.T) {
	m, _, _, g, _ := bundle(t)
	for _, tc := range []string{"compressed-size", "raw-size", "compressed-hash", "raw-hash", "truncated"} {
		t.Run(tc, func(t *testing.T) {
			copy := m
			gz := bytes.Clone(g)
			switch tc {
			case "compressed-size":
				copy.CompressedSize++
			case "raw-size":
				copy.UncompressedSize++
			case "compressed-hash":
				copy.ArtifactSHA256 = Hash(nil)
			case "raw-hash":
				copy.DatasetSHA256 = Hash(nil)
			case "truncated":
				gz = gz[:len(gz)-5]
				copy.CompressedSize = int64(len(gz))
				copy.ArtifactSHA256 = Hash(gz)
			}
			if _, _, e := VerifyArtifact(copy, bytes.NewReader(gz)); e == nil {
				t.Fatal("stream integrity failure ignored")
			}
		})
	}
}
func TestStructuralCorruptionWithUpdatedPayloadHash(t *testing.T) {
	raw, e := dataset.Compile([]dataset.Entry{{Domain: "blocked.test", Exact: 1}})
	if e != nil {
		t.Fatal(e)
	}
	for _, tc := range []string{"offset", "length", "mask", "categories", "format", "normalization"} {
		t.Run(tc, func(t *testing.T) {
			b := bytes.Clone(raw)
			record := 64 + int(binary.LittleEndian.Uint32(b[16:20]))
			switch tc {
			case "offset":
				binary.LittleEndian.PutUint32(b[record:], 999999)
			case "length":
				binary.LittleEndian.PutUint16(b[record+4:], 0)
			case "mask":
				binary.LittleEndian.PutUint16(b[record+6:], 16)
			case "categories":
				b[65] ^= 1
			case "format":
				binary.LittleEndian.PutUint16(b[8:], 2)
			case "normalization":
				binary.LittleEndian.PutUint16(b[10:], 2)
			}
			hash := sha256.Sum256(b[64:])
			copy(b[24:56], hash[:])
			if _, e := dataset.Open(b); e == nil {
				t.Fatal("corrupt structure accepted")
			}
		})
	}
}
