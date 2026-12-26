package intelligence

import (
	"aegis-intelligence/pkg/dataset"
	"aegis-intelligence/pkg/release"
	"aegis-intelligence/pkg/updater"
	"aegis/core/policy"
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

const schedulerTestTimeout = 10 * time.Second

func TestUpdateRequestStaysReservedAfterWake(t *testing.T) {
	m := &Manager{store: &updater.Store{}, running: true, queue: make(chan struct{}, 1)}
	if err := m.RequestUpdate(); err != nil {
		t.Fatal(err)
	}
	// Model a worker that has received its wake but has yet to mark CHECKING.
	select {
	case <-m.queue:
	default:
		t.Fatal("request did not wake the worker")
	}
	if err := m.RequestUpdate(); err == nil || err.Error() != "CONFLICT" {
		t.Fatalf("expected the first request to remain reserved, got %v", err)
	}
}

func TestSchedulerCanRestartAfterCanceledUpdate(t *testing.T) {
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	trust := Trust{"fixture/repository", release.KeyID(pub), base64.StdEncoding.EncodeToString(pub)}
	m, err := New(t.TempDir(), trust)
	if err != nil {
		t.Fatal(err)
	}
	// Keep scheduled work out of the test so each attempt requires a manual request.
	m.status.NextCheck = time.Now().Add(time.Hour)
	started := make(chan struct{}, 1)
	m.client.HTTP = &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		started <- struct{}{}
		<-r.Context().Done()
		return nil, r.Context().Err()
	})}
	for attempt := 1; attempt <= 2; attempt++ {
		func() {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			m.Start(ctx)
			if err := m.RequestUpdate(); err != nil {
				t.Fatalf("attempt %d: %v", attempt, err)
			}
			select {
			case <-started:
			case <-time.After(schedulerTestTimeout):
				t.Fatalf("attempt %d did not start", attempt)
			}
			cancel()
			wait, stopWaiting := context.WithTimeout(context.Background(), schedulerTestTimeout)
			defer stopWaiting()
			if err := m.Wait(wait); err != nil {
				t.Fatal(err)
			}
		}()
		if status := m.Status(); status.UpdateStatus != "IDLE" || !status.LastChecked.IsZero() {
			t.Fatalf("attempt %d left stale status: %+v", attempt, status)
		}
	}
}

func TestSchedulerSignedUpdateNoOverlapAndFailedUpdatePreservesData(t *testing.T) {
	pub, key, _ := ed25519.GenerateKey(rand.Reader)
	trust := Trust{"fixture/repository", release.KeyID(pub), base64.StdEncoding.EncodeToString(pub)}
	dir := t.TempDir()
	raw, _ := dataset.Compile([]dataset.Entry{{Domain: "blocked.test", Exact: 1}})
	gz, _ := release.Compress(raw)
	manifest := release.Manifest{SchemaVersion: 1, DatasetVersion: 20261012060000, CreatedAt: "2026-10-12T06:00:00Z", MinimumClientVersion: release.ClientVersion, FormatVersion: 1, NormalizationVersion: 1, CategoryDefinitions: dataset.Categories, DomainCount: 1, CompressedSize: int64(len(gz)), UncompressedSize: int64(len(raw)), ArtifactSHA256: release.Hash(gz), DatasetSHA256: release.Hash(raw), ArtifactName: release.ArtifactName, ArtifactURL: release.AssetURL(trust.Repository, release.Tag(20261012060000), release.ArtifactName), ReleaseTag: release.Tag(20261012060000), SigningKeyID: trust.KeyID, SourceSummary: []release.SourceSummary{{ID: "synthetic", Unique: 1, Accepted: 1, DownloadSize: 1}}}
	b, _ := release.Encode(manifest)
	sig := release.Sign(b, key)
	s := schedule{NextCheck: time.Now().Add(time.Hour)}
	if e := os.WriteFile(filepath.Join(dir, "schedule.json"), mustJSON(s), 0600); e != nil {
		t.Fatal(e)
	}
	m, e := New(dir, trust)
	if e != nil {
		t.Fatal(e)
	}
	started := make(chan struct{})
	unblock := make(chan struct{})
	var corrupt atomic.Bool
	var artifacts atomic.Int32
	m.client.HTTP = &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		var body []byte
		switch {
		case strings.HasSuffix(r.URL.Path, "manifest.json"):
			body = b
		case strings.HasSuffix(r.URL.Path, "manifest.sig"):
			body = bytes.Clone(sig)
			if corrupt.Load() {
				body[0] ^= 1
			}
		case strings.HasSuffix(r.URL.Path, release.ArtifactName):
			if artifacts.Add(1) == 1 {
				close(started)
				select {
				case <-unblock:
				case <-r.Context().Done():
					return nil, r.Context().Err()
				}
			}
			body = gz
		default:
			t.Errorf("unexpected network request: %s", r.URL.Path)
		}
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(bytes.NewReader(body)), ContentLength: int64(len(body))}, nil
	})}
	ctx, cancel := context.WithCancel(context.Background())
	m.Start(ctx)
	defer func() { cancel(); m.Wait(context.Background()) }()
	if e = m.RequestUpdate(); e != nil {
		cancel()
		t.Fatal(e)
	}
	select {
	case <-started:
	case <-time.After(schedulerTestTimeout):
		cancel()
		t.Fatal("update not started")
	}
	if m.RequestUpdate() == nil {
		cancel()
		t.Fatal("overlapping update queued")
	}
	if mask, v := m.LookupNormalized("blocked.test"); mask != 0 || v != 0 {
		cancel()
		t.Fatal("unverified data published")
	}
	close(unblock)
	await := func(predicate func(Status) bool) {
		t.Helper()
		deadline := time.NewTimer(schedulerTestTimeout)
		defer deadline.Stop()
		tick := time.NewTicker(time.Millisecond)
		defer tick.Stop()
		for {
			if predicate(m.Status()) {
				return
			}
			select {
			case <-deadline.C:
				cancel()
				t.Fatal(m.Status())
			case <-tick.C:
			}
		}
	}
	await(func(s Status) bool { return s.Available && s.UpdateStatus == "CURRENT" })
	if mask, v := m.LookupNormalized("blocked.test"); mask != 1 || v != manifest.DatasetVersion {
		cancel()
		t.Fatal(mask, v)
	}
	corrupt.Store(true)
	if e = m.RequestUpdate(); e != nil {
		cancel()
		t.Fatal(e)
	}
	await(func(s Status) bool { return s.LastError == "DATASET_SIGNATURE_INVALID" })
	if artifacts.Load() != 1 || !m.Status().Available {
		cancel()
		t.Fatal("bad signature downloaded/replaced data", m.Status())
	}
	// Publish another signed generation while the real Core reads this Manager.
	raw, _ = dataset.Compile([]dataset.Entry{{Domain: "blocked.test", Exact: 4}})
	gz, _ = release.Compress(raw)
	manifest.DatasetVersion = 20261013060000
	manifest.CreatedAt = "2026-10-13T06:00:00Z"
	manifest.ReleaseTag = release.Tag(manifest.DatasetVersion)
	manifest.ArtifactURL = release.AssetURL(trust.Repository, manifest.ReleaseTag, release.ArtifactName)
	manifest.ArtifactSHA256 = release.Hash(gz)
	manifest.DatasetSHA256 = release.Hash(raw)
	manifest.CompressedSize = int64(len(gz))
	manifest.UncompressedSize = int64(len(raw))
	b, _ = release.Encode(manifest)
	sig = release.Sign(b, key)
	corrupt.Store(false)
	snap, _ := policy.Compile(nil, policy.Options{Version: 1, EnabledCategoryMask: 1})
	engine := policy.New(snap)
	engine.SetCategorySource(m)
	stop := make(chan struct{})
	readsStarted := make(chan struct{})
	var once sync.Once
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-stop:
					return
				default:
				}
				d, e := engine.Evaluate("blocked.test")
				once.Do(func() { close(readsStarted) })
				if e != nil {
					t.Error(e)
					return
				}
				switch d.DatasetVersion {
				case 20261012060000:
					if d.MatchedCategoryMask != 1 || d.Action != policy.Block {
						t.Error(d)
						return
					}
				case 20261013060000:
					if d.MatchedCategoryMask != 4 || d.Action != policy.Allow {
						t.Error(d)
						return
					}
				default:
					t.Error("mixed or unverified snapshot", d)
					return
				}
			}
		}()
	}
	<-readsStarted
	if e = m.RequestUpdate(); e != nil {
		close(stop)
		wg.Wait()
		t.Fatal(e)
	}
	await(func(s Status) bool { return s.DatasetVersion == 20261013060000 && s.UpdateStatus == "CURRENT" })
	close(stop)
	wg.Wait()
	d, e := engine.Evaluate("blocked.test")
	if e != nil || d.Action != policy.Allow || d.MatchedCategoryMask != 4 {
		t.Fatal(d, e)
	}
	cancel()
}
func mustJSON(v any) []byte { b, _ := json.Marshal(v); return b }
