// Package networking implements fail-safe DNS transactions; native operations are injected.
package networking

import (
	"aegis/internal/jsonutil"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"
	"time"
)

type Adapter struct {
	ID        string   `json:"id"`
	Index     uint32   `json:"index"`
	Family    string   `json:"family"`
	Servers   []string `json:"servers"`
	Mode      string   `json:"mode"`
	Active    bool     `json:"active"`
	Supported bool     `json:"supported"`
	Reason    string   `json:"reason,omitempty"`
	dnsInert  bool
	// modeUnknown: the DNS source setting could not be read, so Mode is a
	// placeholder and must never be taken as evidence of a restored adapter.
	modeUnknown bool
	// claimable: not supported for ordinary activation, but its settings are
	// readable and no organization decides them, so a lock may still use it.
	claimable bool
	// profileDNS: Windows Wi-Fi settings hold a DNS server for this network,
	// which overrides the adapter's own.
	profileDNS bool
}

func (a Adapter) participatesInDNS() bool { return a.Active && !a.dnsInert }

type Platform interface {
	Discover(context.Context) ([]Adapter, error)
	Apply(context.Context, Adapter) error
	Privileged() bool
}
type Resolver interface {
	// Prepare reserves the local DNS listeners exclusively before any adapter write.
	Prepare(context.Context, []string) error
	Verify(context.Context) error
	Stop(context.Context) error
}
type Journal struct {
	SchemaVersion   int       `json:"schema_version"`
	TransactionID   string    `json:"transaction_id"`
	Phase           string    `json:"phase"`
	At              time.Time `json:"at"`
	Originals       []Adapter `json:"originals"`
	Applied         []Adapter `json:"applied"`
	Upstream        string    `json:"upstream"`
	ResumeOnRestart bool      `json:"resume_on_restart,omitempty"`
	// Original settings of adapters that disappeared before restoration.
	Lost []Adapter `json:"lost,omitempty"`
}
type Status struct {
	VerificationScope   string    `json:"verification_scope,omitempty"`
	RecoveryRequired    bool      `json:"recovery_required"`
	State               string    `json:"state"`
	SystemDNSConfigured bool      `json:"system_dns_configured"`
	Verified            bool      `json:"verified"`
	SystemWideEnforced  bool      `json:"system_wide_enforced"`
	ReasonCode          string    `json:"reason_code"`
	LastVerifiedAt      time.Time `json:"last_verified_at,omitempty"`
	TransactionID       string    `json:"transaction_id,omitempty"`
	Conflicts           []string  `json:"conflicts,omitempty"`
}
type Error struct{ Code string }

func (e *Error) Error() string { return e.Code }
func failure(c string) error   { return &Error{c} }

type Manager struct {
	mu         sync.Mutex
	dir        string
	platform   Platform
	resolver   Resolver
	journal    *Journal
	status     Status
	statusView atomic.Pointer[Status]
	// Spacing for automatic reattachment after an attempt that wrote settings.
	attachedAt, retryAfter time.Time
	failures               int
	// A VPN's own DNS rule while it points at Aegis; see tunnel.go.
	tunnel         *tunnelJournal
	tunnelLocal    string
	tunnelRetry    time.Time
	tunnelFailures int
	tunnelSettle   time.Duration
	// See insist.go.
	insist  func() (string, bool)
	driftAt time.Time
}

func New(dir string, p Platform, r Resolver) (*Manager, error) {
	m, e := load(dir, p, r)
	if e == nil {
		e = m.loadTunnel()
	}
	if e != nil {
		return nil, e
	}
	return m, nil
}

func load(dir string, p Platform, r Resolver) (*Manager, error) {
	m := &Manager{dir: dir, platform: p, resolver: r, tunnelSettle: time.Second, status: Status{State: "DISABLED", ReasonCode: "NOT_ATTACHED"}}
	m.publish()
	if e := os.MkdirAll(dir, 0700); e != nil {
		return nil, e
	}
	fi, e := os.Lstat(dir)
	if e != nil || !fi.IsDir() || fi.Mode()&os.ModeSymlink != 0 {
		return nil, failure("NETWORK_CONFLICT")
	}
	file := filepath.Join(dir, "transaction.json")
	if st, err := os.Lstat(file); err == nil && !st.Mode().IsRegular() {
		return nil, failure("RECOVERY_STATE_CORRUPT")
	}
	f, e := os.Open(file)
	if errors.Is(e, os.ErrNotExist) {
		return m, nil
	}
	if e != nil {
		return nil, failure("RECOVERY_STATE_CORRUPT")
	}
	defer f.Close()
	b, e := io.ReadAll(io.LimitReader(f, (128<<10)+1))
	if errors.Is(e, os.ErrNotExist) {
		return m, nil
	}
	if e != nil || len(b) > 128<<10 {
		return nil, failure("RECOVERY_STATE_CORRUPT")
	}
	var j Journal
	if jsonutil.Validate(b) != nil {
		return nil, failure("RECOVERY_STATE_CORRUPT")
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if d.Decode(&j) != nil || validateJournal(j) != nil {
		return nil, failure("RECOVERY_STATE_CORRUPT")
	}
	m.journal = &j
	if j.Phase == "INACTIVE" {
		m.status = Status{State: "DISABLED", ReasonCode: "ORIGINAL_DNS_RESTORED", TransactionID: j.TransactionID}
		if j.ResumeOnRestart {
			m.status.State = "DEGRADED"
			m.status.ReasonCode = "DNS_RESUME_PENDING"
		}
		m.publish()
		return m, nil
	}
	m.status.State = "DEGRADED"
	m.status.RecoveryRequired = j.Phase != "INACTIVE"
	m.status.ReasonCode = "RECOVERY_REQUIRED"
	m.publish()
	return m, nil
}
func validateAdapter(a Adapter) error {
	if a.ID == "" || len(a.ID) > 128 || a.Index == 0 || (a.Family != "IPv4" && a.Family != "IPv6") || (a.Mode != "STATIC" && a.Mode != "AUTOMATIC") || len(a.Servers) > 16 {
		return failure("NETWORK_CONFLICT")
	}
	for _, s := range a.Servers {
		ip, e := netip.ParseAddr(s)
		if e != nil || (ip.Is4() != (a.Family == "IPv4")) || ip.IsUnspecified() || ip.IsMulticast() {
			return failure("NETWORK_CONFLICT")
		}
	}
	return nil
}
func validateJournal(j Journal) error {
	if j.SchemaVersion != 1 || len(j.TransactionID) != 32 || len(j.Originals) == 0 || len(j.Originals) > 64 || len(j.Applied) != len(j.Originals) {
		return failure("RECOVERY_STATE_CORRUPT")
	}
	if _, e := hex.DecodeString(j.TransactionID); e != nil {
		return e
	}
	switch j.Phase {
	case "PREPARED", "APPLYING":
		if j.ResumeOnRestart {
			return failure("RECOVERY_STATE_CORRUPT")
		}
	case "ACTIVE", "RESTORING", "CONFLICT", "INACTIVE":
	default:
		return failure("RECOVERY_STATE_CORRUPT")
	}
	if a, e := netip.ParseAddrPort(j.Upstream); e != nil || a.Port() != 53 || a.Addr().IsLoopback() {
		return failure("RECOVERY_STATE_CORRUPT")
	}
	seen := map[string]bool{}
	for i, a := range j.Originals {
		if e := validateAdapter(a); e != nil {
			return e
		}
		b := j.Applied[i]
		if validateAdapter(b) != nil || key(a) != key(b) || a.Index != b.Index || b.Mode != "STATIC" || len(b.Servers) != 1 {
			return failure("RECOVERY_STATE_CORRUPT")
		}
		expected := "127.0.0.1"
		if a.Family == "IPv6" {
			expected = "::1"
		}
		if b.Servers[0] != expected || seen[key(a)] {
			return failure("RECOVERY_STATE_CORRUPT")
		}
		seen[key(a)] = true
	}
	if len(j.Lost) > 64 {
		return failure("RECOVERY_STATE_CORRUPT")
	}
	for _, a := range j.Lost {
		if validateAdapter(a) != nil {
			return failure("RECOVERY_STATE_CORRUPT")
		}
	}
	return nil
}
func key(a Adapter) string { return a.ID + "/" + a.Family }
func same(a, b Adapter) bool {
	return a.Index == b.Index && sameDNS(a, b)
}

func sameDNS(a, b Adapter) bool {
	return key(a) == key(b) && a.Mode == b.Mode && slices.Equal(a.Servers, b.Servers)
}

// Status reads an immutable view without waiting for native transaction IO.
func (m *Manager) Status() Status {
	v := m.statusView.Load()
	if v == nil {
		return Status{State: "UNAVAILABLE"}
	}
	s := *v
	s.Conflicts = append([]string(nil), s.Conflicts...)
	return s
}
func (m *Manager) publish() {
	s := m.status
	s.Conflicts = append([]string(nil), s.Conflicts...)
	m.statusView.Store(&s)
}

func (m *Manager) Adapters(ctx context.Context) ([]Adapter, error) { return m.platform.Discover(ctx) }
func (m *Manager) save() error {
	b, _ := json.Marshal(m.journal)
	f, e := os.CreateTemp(m.dir, ".transaction-*")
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
	if e = replaceFile(f.Name(), filepath.Join(m.dir, "transaction.json")); e != nil {
		return e
	}
	return syncDirectory(m.dir)
}
func (m *Manager) Prepare(ctx context.Context) (Journal, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.prepareLocked(ctx, nil)
}

func (m *Manager) prepareLocked(ctx context.Context, previous *Journal) (Journal, error) {
	if m.resolver == nil {
		return Journal{}, failure("DNS_BIND_FAILED")
	}
	if !m.platform.Privileged() {
		return Journal{}, failure("PERMISSION_REQUIRED")
	}
	if m.tunnel != nil || m.journal != nil && m.journal.Phase != "INACTIVE" {
		return Journal{}, failure("NETWORK_CONFLICT")
	}
	adapters, e := m.discoverLocked(ctx)
	if e != nil {
		return Journal{}, e
	}
	originals, upstreams, e := m.candidatesLocked(adapters)
	if e != nil {
		return Journal{}, e
	}
	applied := make([]Adapter, 0, len(originals))
	for _, a := range originals {
		applied = append(applied, loopback(a))
	}
	upstream := upstreams[0]
	if _, locked := m.insisted(); previous != nil && !locked && !matchesPreviousNetwork(previous, originals, upstream) {
		return Journal{}, failure("DNS_RESUME_NETWORK_CHANGED")
	}
	var id [16]byte
	if _, e = rand.Read(id[:]); e != nil {
		return Journal{}, e
	}
	// A listener would already receive Windows queries if an adapter has a
	// loopback entry. Wait for activation consent before starting it.
	if !hasLoopbackDNS(originals) {
		if e = m.prepareResolver(ctx, upstreams); e != nil {
			return Journal{}, e
		}
	}
	j := Journal{
		SchemaVersion: 1, TransactionID: hex.EncodeToString(id[:]), Phase: "PREPARED",
		At: time.Now().UTC(), Originals: originals, Applied: applied, Upstream: upstream,
	}
	if m.journal != nil {
		j.Lost = m.journal.Lost
	}
	m.journal = &j
	if e = m.save(); e != nil {
		m.journal = nil
		m.resolver.Stop(context.Background())
		return Journal{}, e
	}
	m.status = Status{State: "DISABLED", ReasonCode: "PREPARED_NO_SETTINGS_CHANGED", TransactionID: j.TransactionID}
	m.publish()
	return cloneJournal(j), nil
}

func (m *Manager) prepareResolver(ctx context.Context, upstreams []string) error {
	if err := m.resolver.Prepare(ctx, upstreams); err != nil {
		return failure("DNS_BIND_FAILED")
	}
	if err := m.resolver.Verify(ctx); err != nil {
		m.resolver.Stop(context.Background())
		return failure("ENFORCEMENT_FAILED")
	}
	return nil
}

func hasLoopbackDNS(adapters []Adapter) bool {
	for _, adapter := range adapters {
		for _, server := range adapter.Servers {
			if ip, err := netip.ParseAddr(server); err == nil && ip.IsLoopback() {
				return true
			}
		}
	}
	return false
}

// CompatibleAdapters checks the adapter snapshot using the same rules as prepare.
// Actual activation still needs successful listener and connectivity checks.
func CompatibleAdapters(adapters []Adapter) bool {
	_, _, err := attachmentCandidates(adapters)
	return err == nil
}

func attachmentCandidates(adapters []Adapter) ([]Adapter, []string, error) {
	var originals []Adapter
	seen := make(map[string]bool)
	for _, adapter := range adapters {
		if !adapter.participatesInDNS() {
			continue
		}
		id := key(adapter)
		if !adapter.Supported || validateAdapter(adapter) != nil || seen[id] ||
			(len(adapter.Servers) == 0 && adapter.Mode == "STATIC") {
			return nil, nil, failure("NETWORK_CONFLICT")
		}
		seen[id] = true
		adapter.Servers = slices.Clone(adapter.Servers)
		originals = append(originals, adapter)
	}
	if len(originals) == 0 {
		return nil, nil, failure("NETWORK_UNAVAILABLE")
	}
	if len(originals) > 64 {
		return nil, nil, failure("NETWORK_CONFLICT")
	}
	pool, err := forwardingPool(originals)
	return originals, pool, err
}

// Each listener uses the same upstreams. Conflicting adapter-specific DNS
// lists require routing information that a loopback listener cannot infer.
func forwardingPool(adapters []Adapter) ([]string, error) {
	families := make(map[string][]string, 2)
	for _, adapter := range adapters {
		if prior, ok := families[adapter.Family]; ok && !slices.Equal(prior, adapter.Servers) {
			return nil, failure("NETWORK_CONFLICT")
		}
		families[adapter.Family] = adapter.Servers
	}
	var pool []string
	for _, family := range []string{"IPv4", "IPv6"} {
		servers := families[family]
		hasLocal, hasRemote := false, false
		for _, server := range servers {
			ip, err := netip.ParseAddr(server)
			if err != nil || ip.Zone() != "" || ip.Is4In6() ||
				(family == "IPv6" && ip.IsLinkLocalUnicast()) {
				return nil, failure("NETWORK_CONFLICT")
			}
			if ip.IsLoopback() {
				// A mixed list can only be replaced if activation acquires
				// both protocols on these exact local endpoints.
				if ip.String() != "127.0.0.1" && ip.String() != "::1" {
					return nil, failure("NETWORK_CONFLICT")
				}
				hasLocal = true
				continue
			}
			hasRemote = true
			endpoint := netip.AddrPortFrom(ip, 53).String()
			if !slices.Contains(pool, endpoint) {
				pool = append(pool, endpoint)
			}
		}
		if hasLocal && !hasRemote {
			return nil, failure("NETWORK_CONFLICT")
		}
	}
	if len(pool) == 0 {
		// Connected, but the network has not supplied DNS servers yet.
		return nil, failure("NETWORK_UNAVAILABLE")
	}
	return pool, nil
}
func cloneJournal(j Journal) Journal {
	b, _ := json.Marshal(j)
	var out Journal
	json.Unmarshal(b, &out)
	return out
}
func (m *Manager) Activate(ctx context.Context, id string, consent bool) error {
	return m.ActivateWithResume(ctx, id, consent, false)
}

func (m *Manager) ActivateWithResume(ctx context.Context, id string, consent, resume bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !consent {
		return failure("CONSENT_REQUIRED")
	}
	err := m.activateLocked(ctx, id, resume)
	if err != nil && m.journal != nil && m.journal.Phase == "PREPARED" && m.journal.TransactionID == id {
		cleanup, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		err = errors.Join(err, m.restoreLocked(cleanup))
	}
	return err
}

func (m *Manager) activateLocked(ctx context.Context, id string, resume bool) error {
	if !m.platform.Privileged() {
		return failure("PERMISSION_REQUIRED")
	}
	if m.resolver == nil || m.journal == nil || m.journal.Phase != "PREPARED" || m.journal.TransactionID != id || time.Since(m.journal.At) > 5*time.Minute {
		return failure("NETWORK_CONFLICT")
	}
	adapters, e := m.discoverLocked(ctx)
	if e != nil {
		return e
	}
	current := map[string]Adapter{}
	for _, a := range adapters {
		if _, duplicate := current[key(a)]; duplicate {
			return failure("NETWORK_CONFLICT")
		}
		current[key(a)] = a
		if a.participatesInDNS() {
			if _, prepared := find(m.journal.Originals, key(a)); !prepared || !a.Supported {
				return failure("NETWORK_CONFLICT")
			}
		}
	}
	for _, a := range m.journal.Originals {
		if b, ok := current[key(a)]; !ok || !b.participatesInDNS() || !b.Supported || !same(b, a) {
			return failure("NETWORK_CONFLICT")
		}
	}
	deferredClaim := hasLoopbackDNS(m.journal.Originals)
	if deferredClaim {
		_, upstreams, e := m.candidatesLocked(m.journal.Originals)
		if e != nil {
			return e
		}
		if e = m.prepareResolver(ctx, upstreams); e != nil {
			cleanup, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if m.restoreLocked(cleanup) != nil {
				return failure("ROLLBACK_FAILED")
			}
			return e
		}
	} else if e = m.resolver.Verify(ctx); e != nil {
		return failure("ENFORCEMENT_FAILED")
	}
	m.journal.Phase = "APPLYING"
	m.status.State = "INITIALIZING"
	m.status.ReasonCode = "APPLYING_DNS_SETTINGS"
	m.publish()
	if e = m.save(); e != nil {
		if deferredClaim {
			cleanup, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			return errors.Join(e, m.resolver.Stop(cleanup))
		}
		return e
	}
	stage := "DNS_SETTINGS_VERIFICATION_FAILED"
	for _, a := range m.journal.Applied {
		if e = m.platform.Apply(ctx, a); e != nil {
			stage = "DNS_APPLY_FAILED_" + a.Family
			break
		}
	}
	if e == nil {
		e = m.verifyLocked(ctx)
	}
	if e != nil {
		recovery, cancel := context.WithTimeout(context.Background(), 70*time.Second)
		defer cancel()
		if restoreErr := m.restoreLocked(recovery); restoreErr != nil {
			return failure("ROLLBACK_FAILED")
		}
		var diagnostic *Error
		if errors.As(e, &diagnostic) && stage == "DNS_SETTINGS_VERIFICATION_FAILED" {
			return diagnostic
		}
		return failure(stage)
	}
	m.journal.Phase = "ACTIVE"
	m.journal.ResumeOnRestart = resume
	if e = m.save(); e != nil {
		m.journal.ResumeOnRestart = false
		recovery, cancel := context.WithTimeout(context.Background(), 70*time.Second)
		defer cancel()
		if m.restoreLocked(recovery) != nil {
			return failure("ROLLBACK_FAILED")
		}
		return failure("ENFORCEMENT_FAILED")
	}
	m.attachedAt, m.retryAfter = time.Now(), time.Time{}
	m.status = Status{State: "PARTIAL", VerificationScope: "SAMPLED_WINDOWS_DEFAULT_DNS_PATH", LastVerifiedAt: time.Now().UTC(), SystemDNSConfigured: true, Verified: true, ReasonCode: "WINDOWS_DNS_ATTACHED_BYPASS_POSSIBLE", TransactionID: id}
	m.publish()
	return nil
}
func (m *Manager) verifyLocked(ctx context.Context) error {
	if m.journal == nil || m.resolver == nil {
		return failure("ENFORCEMENT_FAILED")
	}
	aa, e := m.discoverLocked(ctx)
	if e != nil {
		return e
	}
	current := map[string]Adapter{}
	for _, a := range aa {
		current[key(a)] = a
		if a.participatesInDNS() && !a.Supported {
			return failure("NETWORK_CONFLICT")
		}
	}
	for _, a := range m.journal.Applied {
		b, ok := current[key(a)]
		if !ok || !b.participatesInDNS() || !same(b, a) {
			return failure("NETWORK_CONFLICT")
		}
	}
	for _, a := range aa {
		if a.participatesInDNS() && len(a.Servers) > 0 {
			if _, owned := find(m.journal.Applied, key(a)); !owned {
				return failure("NETWORK_CONFLICT")
			}
		}
	}
	if e = m.resolver.Verify(ctx); e != nil {
		return failure("DNS_LISTENER_VERIFICATION_FAILED")
	}
	if r, ok := m.resolver.(interface{ VerifySystem(context.Context) error }); ok {
		if err := r.VerifySystem(ctx); err != nil {
			return failure("SYSTEM_DNS_UNVERIFIED")
		}
		return nil
	}
	// Local listener health and matching adapter settings alone are not proof
	// that the Windows DNS client actually reached this resolver.
	return failure("SYSTEM_DNS_UNVERIFIED")
}

// ownsDNS reports whether an adapter still carries the settings Aegis applied.
// Without a readable source setting, the effective loopback server decides.
func ownsDNS(current, applied Adapter) bool {
	return sameDNS(current, applied) || current.modeUnknown && slices.Equal(current.Servers, applied.Servers)
}

func find(aa []Adapter, k string) (Adapter, bool) {
	for _, a := range aa {
		if key(a) == k {
			return a, true
		}
	}
	return Adapter{}, false
}
func (m *Manager) Verify(ctx context.Context) error {
	return m.verifyTransaction(ctx, "")
}

func (m *Manager) verifyTransaction(ctx context.Context, transactionID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.tunnel != nil {
		if transactionID != "" && m.tunnel.TransactionID != transactionID {
			return failure("ENFORCEMENT_FAILED")
		}
		return m.verifyTunnelLocked(ctx)
	}
	if m.journal == nil || m.journal.Phase != "ACTIVE" ||
		(transactionID != "" && m.journal.TransactionID != transactionID) {
		return failure("ENFORCEMENT_FAILED")
	}
	e := m.verifyLocked(ctx)
	if e == nil {
		m.status.LastVerifiedAt = time.Now().UTC()
		m.status.State = "PARTIAL"
		m.status.VerificationScope = "SAMPLED_WINDOWS_DEFAULT_DNS_PATH"
		m.status.Verified = true
		m.status.SystemDNSConfigured = true
		m.status.ReasonCode = "WINDOWS_DNS_ATTACHED_BYPASS_POSSIBLE"
	}
	if e != nil {
		m.status.State = "DEGRADED"
		m.status.Verified = false
		m.status.ReasonCode = "ENFORCEMENT_LOST"
	}
	m.publish()
	return e
}

// Recover bypasses voluntary policy locks but never bypasses native authorization.
// Only owned settings are restored; external changes and missing adapters are retained.
func (m *Manager) Recover(ctx context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return errors.Join(m.releaseTunnelLocked(ctx), m.recoverLocked(ctx))
}

// RecoverActive only handles faults from the same live transaction. A fault,
// such as a VPN connecting, releases the adapters but keeps any resume consent,
// so KeepResumed can reattach once the approved network is back.
func (m *Manager) RecoverActive(ctx context.Context, transactionID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.tunnel != nil {
		if m.tunnel.TransactionID != transactionID {
			return nil
		}
		return m.releaseTunnelLocked(ctx)
	}
	if m.journal == nil || m.journal.Phase != "ACTIVE" || m.journal.TransactionID != transactionID {
		return nil
	}
	if time.Since(m.attachedAt) > 10*time.Minute {
		m.failures = 0
	}
	m.backoffLocked()
	err := m.restoreLocked(ctx)
	if err == nil && m.journal.ResumeOnRestart {
		m.status.State = "DEGRADED"
		m.status.ReasonCode = "DNS_RESUME_PENDING"
		m.publish()
	}
	return err
}

func (m *Manager) recoverLocked(ctx context.Context) error {
	if m.journal != nil && m.journal.ResumeOnRestart {
		m.journal.ResumeOnRestart = false
		if err := m.save(); err != nil {
			m.journal.ResumeOnRestart = true
			return err
		}
		if m.journal.Phase == "INACTIVE" {
			m.status = Status{State: "DISABLED", ReasonCode: "ORIGINAL_DNS_RESTORED", TransactionID: m.journal.TransactionID}
			m.publish()
		}
	}
	if err := m.restoreLocked(ctx); err != nil {
		return err
	}
	if m.journal != nil && len(m.journal.Lost) > 0 {
		if err := m.returnLostLocked(ctx); err != nil {
			return err
		}
		if len(m.journal.Lost) > 0 {
			return failure("ROLLBACK_FAILED") // Reconnect the adapter first.
		}
	}
	return nil
}

// RestoreForRestart releases the adapters before listeners close, retaining
// any explicit permission to resume on the same network at service startup.
func (m *Manager) RestoreForRestart(ctx context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return errors.Join(m.releaseTunnelLocked(ctx), m.restoreLocked(ctx))
}
func (m *Manager) restoreLocked(ctx context.Context) (result error) {
	defer func() {
		if result != nil {
			m.status.RecoveryRequired = m.journal != nil && m.journal.Phase != "INACTIVE"
			m.status.State = "DEGRADED"
			m.status.Verified = false
			if m.status.ReasonCode == "RESTORING_DNS_SETTINGS" {
				m.status.ReasonCode = "RECOVERY_FAILED"
			}
			if m.journal != nil && m.journal.Phase == "INACTIVE" {
				m.status.SystemDNSConfigured = false
			}
			m.publish()
		}
	}()
	if m.journal == nil || m.journal.Phase == "INACTIVE" {
		if m.resolver != nil {
			return m.resolver.Stop(ctx)
		}
		return nil
	}
	if !m.platform.Privileged() {
		return failure("PERMISSION_REQUIRED")
	}
	// A prepared transaction has never written adapter settings. Do not
	// interpret a coincident external change as an Aegis-owned write.
	if m.journal.Phase == "PREPARED" {
		return m.finishRestore(ctx)
	}
	m.journal.Phase = "RESTORING"
	m.status.State = "INITIALIZING"
	m.status.Verified = false
	m.status.ReasonCode = "RESTORING_DNS_SETTINGS"
	m.publish()
	if e := m.save(); e != nil {
		return e
	}
	aa, e := m.platform.Discover(ctx)
	if e != nil {
		return e
	}
	for i, applied := range m.journal.Applied {
		original := m.journal.Originals[i]
		current, ok := find(aa, key(applied))
		if !ok {
			continue
		}
		// DHCP/RA may return newer addresses after restoration; preserve source mode.
		if !current.modeUnknown && (sameDNS(current, original) || current.Mode == "AUTOMATIC" && original.Mode == "AUTOMATIC") {
			continue
		}
		if !ownsDNS(current, applied) {
			continue
		}
		// Interface GUID is stable across reboots; rebase the ephemeral index only
		// after discovering the same owned GUID/family. Native Apply checks both.
		original.Index = current.Index
		// A native write can return an error after applying the setting.
		// Determine the result from the final adapter snapshot.
		_ = m.platform.Apply(ctx, original)
	}
	// Verify the whole restoration after all family commands, to catch a native
	// command unexpectedly changing a previously restored sibling family.
	final, err := m.platform.Discover(ctx)
	if err != nil {
		return err
	}
	conflicts := []string{}
	for _, original := range m.journal.Originals {
		current, ok := find(final, key(original))
		if ok && !current.modeUnknown && current.Mode == original.Mode && (original.Mode != "STATIC" || sameDNS(current, original)) {
			continue
		}
		// With consent to resume, neither an unplugged adapter nor a setting
		// someone else chose may leave filtering stuck. The first is restored
		// when it returns; the second is kept and becomes the new original.
		if m.journal.ResumeOnRestart {
			if !ok {
				m.journal.lose(original)
				continue
			}
			if !current.modeUnknown && !ownsDNS(current, loopback(original)) {
				continue
			}
		}
		conflicts = append(conflicts, key(original))
	}
	if len(conflicts) > 0 {
		m.journal.Phase = "CONFLICT"
		persistErr := m.save()
		ownedRemain := false
		for _, applied := range m.journal.Applied {
			if current, ok := find(final, key(applied)); ok && ownsDNS(current, applied) {
				ownedRemain = true
			}
		}
		m.status = Status{State: "DEGRADED", SystemDNSConfigured: ownedRemain, RecoveryRequired: true, ReasonCode: "ROLLBACK_CONFLICT", TransactionID: m.journal.TransactionID, Conflicts: conflicts}
		m.publish()
		return errors.Join(failure("ROLLBACK_FAILED"), persistErr)
	}
	return m.finishRestore(ctx)
}

func (m *Manager) finishRestore(ctx context.Context) error {
	m.journal.Phase = "INACTIVE"
	if e := m.save(); e != nil {
		return e
	}
	if m.resolver != nil {
		if e := m.resolver.Stop(ctx); e != nil {
			return e
		}
	}
	m.status = Status{State: "DISABLED", ReasonCode: "ORIGINAL_DNS_RESTORED", TransactionID: m.journal.TransactionID}
	m.publish()
	return nil
}
