// Package intelligence hosts the supplied cloud client without per-domain networking.
package intelligence

import (
	"aegis-intelligence/pkg/release"
	"aegis-intelligence/pkg/updater"
	"aegis/internal/jsonutil"
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

type Trust struct {
	Repository string `json:"repository"`
	KeyID      string `json:"signing_key_id"`
	PublicKey  string `json:"public_key_base64"`
}

func (t Trust) Validate() error {
	if t == (Trust{}) {
		return nil
	}
	k, e := release.Public(t.PublicKey)
	if e != nil || !release.ValidRepository(t.Repository) || release.KeyID(k) != t.KeyID {
		return fmt.Errorf("invalid dataset trust configuration")
	}
	return nil
}

type Status struct {
	TrustConfigured   bool      `json:"trust_configured"`
	TrustedRepository string    `json:"trusted_repository,omitempty"`
	TrustedKeyID      string    `json:"trusted_key_id,omitempty"`
	Available         bool      `json:"available"`
	DatasetVersion    uint64    `json:"dataset_version"`
	CreatedAt         string    `json:"created_at,omitempty"`
	DomainCount       int       `json:"domain_count"`
	ReaderBytes       int       `json:"reader_bytes"`
	AgeSeconds        int64     `json:"dataset_age_seconds"`
	LastChecked       time.Time `json:"last_checked,omitempty"`
	LastUpdated       time.Time `json:"last_updated,omitempty"`
	NextCheck         time.Time `json:"next_check,omitempty"`
	UpdateStatus      string    `json:"update_status"`
	RecoveryStatus    string    `json:"recovery_status"`
	SignatureVerified bool      `json:"signature_verified"`
	LastError         string    `json:"last_error_code,omitempty"`
}
type schedule struct {
	LastChecked time.Time `json:"last_checked"`
	LastUpdated time.Time `json:"last_updated"`
	NextCheck   time.Time `json:"next_check"`
}
type Manager struct {
	store         *updater.Store
	client        *updater.Client
	mu            sync.Mutex
	verifyMu      sync.Mutex
	status        Status
	queue         chan struct{}
	done          chan struct{}
	running       bool
	updatePending bool // A manual request is reserved, or the worker is already checking.
}

// VerifyActive revalidates a fresh snapshot without publishing it or requesting an update.
func (m *Manager) VerifyActive() string {
	if m.store == nil {
		return "NOT_LOADED"
	}
	active := m.store.Snapshot()
	if active == nil {
		return "NOT_LOADED"
	}
	if !m.verifyMu.TryLock() {
		return "BUSY"
	}
	defer m.verifyMu.Unlock()
	check := &updater.Store{Dir: m.store.Dir, Repository: m.store.Repository, Keys: m.store.Keys}
	if check.LoadOffline() != nil {
		return "UNVERIFIED"
	}
	verified := check.Snapshot()
	if verified == nil || verified.Manifest.DatasetVersion != active.Manifest.DatasetVersion ||
		verified.Manifest.ArtifactSHA256 != active.Manifest.ArtifactSHA256 ||
		verified.UsingPrevious != active.UsingPrevious || m.store.Snapshot() != active {
		return "UNVERIFIED"
	}
	return "VERIFIED"
}

func New(dir string, t Trust) (*Manager, error) {
	if e := t.Validate(); e != nil {
		return nil, e
	}
	m := &Manager{queue: make(chan struct{}, 1), status: Status{UpdateStatus: "UNAVAILABLE", RecoveryStatus: "NO_DATASET", LastError: "TRUST_NOT_CONFIGURED"}}
	if t == (Trust{}) {
		return m, nil
	}
	// Directory is below the host's protected config root; reject symlink/reparse
	// data directories. All writer ownership comes from the host runtime lease.
	if e := os.MkdirAll(dir, 0700); e != nil {
		return nil, e
	}
	fi, e := os.Lstat(dir)
	if e != nil || !fi.IsDir() || fi.Mode()&os.ModeSymlink != 0 {
		return nil, fmt.Errorf("unsafe dataset directory")
	}
	key, _ := release.Public(t.PublicKey)
	m.status.TrustConfigured = true
	m.status.TrustedRepository = t.Repository
	m.status.TrustedKeyID = t.KeyID
	m.store = &updater.Store{Dir: dir, Repository: t.Repository, Keys: map[string]ed25519.PublicKey{t.KeyID: key}}
	m.client = &updater.Client{Store: m.store}
	m.status.UpdateStatus = "IDLE"
	m.status.LastError = "DATASET_NOT_FOUND"
	if e = m.store.LoadOffline(); e == nil {
		m.status.LastError = ""
		m.status.RecoveryStatus = "CURRENT"
		if m.store.Snapshot().UsingPrevious {
			m.status.RecoveryStatus = "PREVIOUS_VERIFIED"
		}
	} else if _, err := os.Stat(filepath.Join(dir, "CURRENT.json")); err == nil {
		m.status.LastError = "DATASET_CORRUPT"
		m.status.RecoveryStatus = "FAILED"
	}
	if b, e := os.ReadFile(filepath.Join(dir, "schedule.json")); e == nil && len(b) < 4096 {
		var s schedule
		if decodeSchedule(b, &s) == nil && s.NextCheck.Before(time.Now().Add(30*time.Hour)) {
			m.status.LastChecked = s.LastChecked
			m.status.LastUpdated = s.LastUpdated
			m.status.NextCheck = s.NextCheck
		}
	}
	return m, nil
}
func (m *Manager) LookupNormalized(s string) (uint16, uint64) {
	if m.store == nil {
		return 0, 0
	}
	snap := m.store.Snapshot()
	if snap == nil {
		return 0, 0
	}
	return snap.Dataset.LookupNormalized(s), snap.Manifest.DatasetVersion
}
func (m *Manager) Status() Status {
	m.mu.Lock()
	out := m.status
	m.mu.Unlock()
	if m.store != nil {
		if s := m.store.Snapshot(); s != nil {
			out.Available = true
			out.SignatureVerified = true
			out.DatasetVersion = s.Manifest.DatasetVersion
			out.CreatedAt = s.Manifest.CreatedAt
			out.DomainCount = s.Dataset.Count()
			out.ReaderBytes = s.Dataset.Bytes()
			t, _ := time.Parse(time.RFC3339, out.CreatedAt)
			out.AgeSeconds = int64(time.Since(t).Seconds())
			if out.AgeSeconds < 0 {
				out.AgeSeconds = 0
			}
		}
	}
	return out
}
func (m *Manager) RequestUpdate() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.store == nil {
		return fmt.Errorf("UPDATE_UNAVAILABLE")
	}
	if !m.running {
		return fmt.Errorf("UPDATE_UNAVAILABLE")
	}
	if m.updatePending {
		return fmt.Errorf("CONFLICT")
	}
	m.updatePending = true
	m.queue <- struct{}{}
	return nil
}
func (m *Manager) Start(ctx context.Context) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.running || m.store == nil {
		return
	}
	m.running = true
	m.done = make(chan struct{})
	go m.run(ctx)
}
func (m *Manager) Wait(ctx context.Context) error {
	m.mu.Lock()
	d := m.done
	m.mu.Unlock()
	if d == nil {
		return nil
	}
	select {
	case <-d:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
func (m *Manager) run(ctx context.Context) {
	defer func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		select {
		case <-m.queue:
		default:
		}
		m.updatePending = false
		m.running = false
		close(m.done)
	}()
	failures := 0
	for {
		m.mu.Lock()
		next := m.status.NextCheck
		m.mu.Unlock()
		// One startup background check when metadata is absent; never on startup path.
		delay := time.Until(next)
		if delay < 0 {
			delay = 0
		}
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-m.queue:
			timer.Stop()
		case <-timer.C:
		}
		m.mu.Lock()
		if ctx.Err() != nil {
			m.mu.Unlock()
			return
		}
		// A request queued just as a scheduled check became due is satisfied
		// by the same check.
		select {
		case <-m.queue:
		default:
		}
		m.updatePending = true
		previousStatus := m.status.UpdateStatus
		previousCheck := m.status.LastChecked
		m.status.UpdateStatus = "CHECKING"
		m.status.LastChecked = time.Now().UTC()
		m.mu.Unlock()
		updateCtx, cancel := context.WithTimeout(ctx, 5*time.Minute)
		changed, err := m.client.Update(updateCtx)
		cancel()
		if ctx.Err() != nil {
			m.mu.Lock()
			m.status.UpdateStatus = previousStatus
			m.status.LastChecked = previousCheck
			m.mu.Unlock()
			return
		}
		next, _ = updater.NextCheck(time.Now().UTC())
		m.mu.Lock()
		if err != nil {
			failures++
			m.status.UpdateStatus = "FAILED"
			m.status.LastError = "UPDATE_FAILED"
			var re *release.Error
			if errors.As(err, &re) {
				m.status.LastError = re.Code
			}
			backoff := time.Hour * time.Duration(1<<min(failures-1, 4))
			next = time.Now().UTC().Add(backoff)
		} else {
			failures = 0
			m.status.UpdateStatus = "CURRENT"
			m.status.LastError = ""
			if changed {
				m.status.LastUpdated = time.Now().UTC()
				m.status.RecoveryStatus = "CURRENT"
			}
		}
		m.status.NextCheck = next
		m.updatePending = false
		s := schedule{m.status.LastChecked, m.status.LastUpdated, next}
		m.mu.Unlock()
		if e := m.persist(s); e != nil {
			m.mu.Lock()
			m.status.LastError = "STATE_PERSISTENCE_FAILED"
			m.mu.Unlock()
		}
	}
}
func (m *Manager) persist(s schedule) error {
	b, _ := json.Marshal(s)
	f, e := os.CreateTemp(m.store.Dir, ".schedule-*")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	if _, e = f.Write(b); e == nil {
		e = f.Sync()
	}
	ce := f.Close()
	if e != nil {
		return e
	}
	if ce != nil {
		return ce
	}
	return os.Rename(f.Name(), filepath.Join(m.store.Dir, "schedule.json"))
}

func decodeSchedule(b []byte, s *schedule) error {
	if e := jsonutil.Validate(b); e != nil {
		return e
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	return d.Decode(s)
}
