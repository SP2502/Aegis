package intelligence_test

import (
	"aegis-intelligence/pkg/dataset"
	"aegis-intelligence/pkg/release"
	"aegis/internal/intelligence"
	"aegis/internal/testdataset"
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestOfflineRecoveryAndFailedTrust(t *testing.T) {
	key, trust := testdataset.Key(t)
	dir := t.TempDir()
	store := testdataset.Store(dir, trust)
	for _, v := range []uint64{20261012060000, 20261013060000} {
		b, s, g := testdataset.Bundle(t, key, v, []dataset.Entry{{Domain: "blocked.test", Exact: 1}})
		if e := store.Activate(b, s, g); e != nil {
			t.Fatal(e)
		}
	}
	os.WriteFile(filepath.Join(dir, "20261013060000", release.ArtifactName), []byte("corrupt"), 0600)
	m, e := intelligence.New(dir, trust)
	if e != nil {
		t.Fatal(e)
	}
	status := m.Status()
	if !status.TrustConfigured || status.TrustedRepository != trust.Repository || status.TrustedKeyID != trust.KeyID {
		t.Fatal("configured trust identity missing", status)
	}
	if !status.Available || status.RecoveryStatus != "PREVIOUS_VERIFIED" || status.DatasetVersion != 20261012060000 {
		t.Fatal(status)
	}
	mask, v := m.LookupNormalized("blocked.test")
	if mask != 1 || v != 20261012060000 {
		t.Fatal(mask, v)
	}
	b, s, g := testdataset.Bundle(t, key, 20261014060000, []dataset.Entry{{Domain: "blocked.test", Exact: 1}})
	if e = store.LoadOffline(); e != nil {
		t.Fatal(e)
	}
	if e = store.Activate(b, s, g); e != nil {
		t.Fatal(e)
	}
	os.WriteFile(filepath.Join(dir, "20261014060000", release.ArtifactName), []byte("corrupt"), 0600)
	if e = store.LoadOffline(); e != nil || store.Snapshot().Manifest.DatasetVersion != 20261012060000 {
		t.Fatal("new update retained corrupt predecessor", e)
	}
	unconfigured, e := intelligence.New(t.TempDir(), intelligence.Trust{})
	if e != nil || unconfigured.Status().Available || unconfigured.Status().LastError != "TRUST_NOT_CONFIGURED" {
		t.Fatal(unconfigured, e)
	}
	if unconfigured.Status().TrustConfigured || unconfigured.Status().TrustedRepository != "" || unconfigured.Status().TrustedKeyID != "" {
		t.Fatal("absent trust misrepresented")
	}
	if unconfigured.RequestUpdate() == nil {
		t.Fatal("download without trust")
	}
	if _, e = intelligence.New(t.TempDir(), intelligence.Trust{Repository: "fiction/repo"}); e == nil {
		t.Fatal("partial trust accepted")
	}
}
func TestCancellationNoScheduledDownload(t *testing.T) {
	_, trust := testdataset.Key(t)
	dir := t.TempDir()
	next := time.Now().Add(time.Hour).UTC().Format(time.RFC3339Nano)
	os.WriteFile(filepath.Join(dir, "schedule.json"), []byte(`{"last_checked":"2026-10-12T00:00:00Z","last_updated":"2026-10-12T00:00:00Z","next_check":"`+next+`"}`), 0600)
	m, e := intelligence.New(dir, trust)
	if e != nil {
		t.Fatal(e)
	}
	ctx, cancel := context.WithCancel(context.Background())
	m.Start(ctx)
	cancel()
	if e = m.Wait(context.Background()); e != nil {
		t.Fatal(e)
	}
	if !m.Status().LastChecked.Equal(time.Date(2026, 10, 12, 0, 0, 0, 0, time.UTC)) {
		t.Fatal("scheduler ignored persisted schedule")
	}
}
