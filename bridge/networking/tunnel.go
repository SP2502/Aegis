package networking

import (
	"aegis/internal/jsonutil"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Aegis filters behind a VPN by listening where the VPN's firewall still lets
// this PC reach it, usually the tunnel's own address, and by directing Windows
// there with one name resolution rule. Allowed lookups go on to the VPN's own
// DNS server, so nothing leaves the tunnel.
//
// Proton VPN already has such a rule and deletes it when it disconnects; that
// rule is pointed at Aegis. For any other VPN, Aegis adds a rule of its own and
// changes nothing that belongs to the VPN. Whether a VPN permits this cannot be
// known in advance, so a change is kept only after Windows proves the path.

// Tunnel is a connected VPN that carries this PC's traffic.
type Tunnel struct {
	RuleID  string // the one rule that exists now, or empty
	Servers string // exactly as stored in that rule
	Own     bool   // the rule was added by Aegis
	DNS     string // the VPN's servers when they come from its adapter
	// Local is this PC's address inside the tunnel. It is empty while the VPN
	// holds Windows DNS without a connection, as a kill switch does.
	Local string
}

type TunnelPlatform interface {
	// FindTunnel returns nil when no recognized VPN controls Windows DNS.
	FindTunnel(context.Context) (*Tunnel, error)
	// SwapTunnelServers replaces from with to. It reports false, without a
	// write, when the rule is gone or no longer holds from.
	SwapTunnelServers(ctx context.Context, ruleID, from, to string) (bool, error)
	AddTunnelRule(ctx context.Context, ruleID, servers string) error
	// DeleteTunnelRule removes only a rule that Aegis added.
	DeleteTunnelRule(ctx context.Context, ruleID string) error
	RefreshDNS()
}

type TunnelResolver interface {
	PrepareTunnel(ctx context.Context, local string, upstreams []string) error
	// VerifyTunnel checks the listener through to the VPN's server.
	VerifyTunnel(context.Context) error
	// VerifyTunnelSystem proves that the Windows DNS client reaches it.
	VerifyTunnelSystem(context.Context) error
	TunnelRunning() bool
	StopTunnel(context.Context) error
}

type tunnelJournal struct {
	SchemaVersion int       `json:"schema_version"`
	TransactionID string    `json:"transaction_id"`
	At            time.Time `json:"at"`
	RuleID        string    `json:"rule_id"`
	Original      string    `json:"original"`
	Applied       string    `json:"applied"`
	Created       bool      `json:"created,omitempty"`
}

const tunnelReason = "VPN_DNS_FILTERED_BYPASS_POSSIBLE"

var ruleIDPattern = regexp.MustCompile(`^\{[0-9A-Fa-f]{8}(-[0-9A-Fa-f]{4}){3}-[0-9A-Fa-f]{12}\}$`)

func parseRuleServers(value string) ([]netip.Addr, bool) {
	var out []netip.Addr
	for _, field := range strings.FieldsFunc(value, func(r rune) bool { return r == ';' || r == ',' || r == ' ' }) {
		ip, err := netip.ParseAddr(field)
		if err != nil || ip.Zone() != "" || ip.IsUnspecified() || ip.IsMulticast() {
			return nil, false
		}
		out = append(out, ip)
	}
	return out, len(out) > 0 && len(out) <= 16
}

func validTunnelJournal(j tunnelJournal) bool {
	id, err := hex.DecodeString(j.TransactionID)
	applied, e := netip.ParseAddr(j.Applied)
	_, ok := parseRuleServers(j.Original)
	return j.SchemaVersion == 1 && err == nil && len(id) == 16 && ruleIDPattern.MatchString(j.RuleID) &&
		ok && e == nil && applied.Is4() && j.Original != j.Applied &&
		(!applied.IsLoopback() || j.Created && j.Applied == "127.0.0.1")
}

func (m *Manager) tunnelFile() string { return filepath.Join(m.dir, "tunnel.json") }

// loadTunnel finds a rule change that an earlier process did not undo.
func (m *Manager) loadTunnel() error {
	st, err := os.Lstat(m.tunnelFile())
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil || !st.Mode().IsRegular() {
		return failure("RECOVERY_STATE_CORRUPT")
	}
	f, err := os.Open(m.tunnelFile())
	if err != nil {
		return failure("RECOVERY_STATE_CORRUPT")
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, (8<<10)+1))
	if err != nil || len(b) > 8<<10 || jsonutil.Validate(b) != nil {
		return failure("RECOVERY_STATE_CORRUPT")
	}
	var j tunnelJournal
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if d.Decode(&j) != nil || !validTunnelJournal(j) {
		return failure("RECOVERY_STATE_CORRUPT")
	}
	m.tunnel = &j
	m.status.State, m.status.ReasonCode, m.status.RecoveryRequired = "DEGRADED", "RECOVERY_REQUIRED", true
	m.publish()
	return nil
}

func (m *Manager) saveTunnel(j tunnelJournal) error {
	b, _ := json.Marshal(j)
	f, err := os.CreateTemp(m.dir, ".tunnel-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(b); err == nil {
		err = f.Sync()
	}
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	if err = replaceFile(f.Name(), m.tunnelFile()); err != nil {
		return err
	}
	return syncDirectory(m.dir)
}

// releaseTunnelLocked gives the VPN its own DNS server back. A rule that the VPN
// removed or changed is left alone.
func (m *Manager) releaseTunnelLocked(ctx context.Context) error {
	if m.tunnel == nil {
		return nil
	}
	p, ok := m.platform.(TunnelPlatform)
	err := error(failure("UNSUPPORTED"))
	if ok {
		if err = failure("PERMISSION_REQUIRED"); m.platform.Privileged() {
			if m.tunnel.Created {
				err = p.DeleteTunnelRule(ctx, m.tunnel.RuleID)
			} else {
				_, err = p.SwapTunnelServers(ctx, m.tunnel.RuleID, m.tunnel.Applied, m.tunnel.Original)
			}
		}
	}
	if err == nil {
		if e := os.Remove(m.tunnelFile()); e != nil && !errors.Is(e, os.ErrNotExist) {
			err = e
		}
	}
	if err != nil {
		// The listener keeps running, so lookups are still answered.
		m.status.State, m.status.ReasonCode = "DEGRADED", "RECOVERY_FAILED"
		m.status.Verified, m.status.RecoveryRequired = false, true
		m.publish()
		return err
	}
	m.tunnel = nil
	id := ""
	if m.journal != nil {
		id = m.journal.TransactionID
	}
	m.status = Status{State: "DISABLED", ReasonCode: "ORIGINAL_DNS_RESTORED", TransactionID: id}
	if m.journal != nil && m.journal.Phase != "INACTIVE" {
		m.status.State, m.status.ReasonCode, m.status.RecoveryRequired = "DEGRADED", "RECOVERY_REQUIRED", true
	} else if m.journal != nil && m.journal.ResumeOnRestart {
		m.status.State, m.status.ReasonCode = "DEGRADED", "DNS_RESUME_PENDING"
	}
	m.publish()
	if r, ok := m.resolver.(TunnelResolver); ok {
		return r.StopTunnel(ctx)
	}
	return nil
}

func (m *Manager) tunnelIntact(t *Tunnel, r TunnelResolver) bool {
	return t != nil && t.RuleID == m.tunnel.RuleID && t.Servers == m.tunnel.Applied && t.Own == m.tunnel.Created &&
		t.Local == m.tunnelLocal && (!m.tunnel.Created || t.DNS == m.tunnel.Original) && r.TunnelRunning()
}

// resumeTunnelLocked keeps filtering while a recognized VPN is connected. It
// needs the same standing consent as a restart, and reports whether the VPN
// decides the outcome, in which case the adapters must stay untouched.
func (m *Manager) resumeTunnelLocked(ctx context.Context) (bool, error) {
	p, supported := m.platform.(TunnelPlatform)
	r, ready := m.resolver.(TunnelResolver)
	if !supported || !ready || m.journal == nil || !m.journal.ResumeOnRestart ||
		(m.journal.Phase != "INACTIVE" && m.journal.Phase != "ACTIVE") {
		return false, nil
	}
	t, err := p.FindTunnel(ctx)
	if m.tunnel != nil {
		if err != nil {
			return true, err // Cannot tell; the running listener still answers.
		}
		if m.tunnelIntact(t, r) {
			return true, nil
		}
		// Disconnected, reconnected with a new rule, or changed by someone else.
		if err = m.releaseTunnelLocked(ctx); err != nil {
			return true, err
		}
		m.failures, m.retryAfter = 0, time.Time{}
		t, err = p.FindTunnel(ctx)
	}
	if err != nil || t == nil {
		m.tunnelFailures, m.tunnelRetry = 0, time.Time{}
		return false, nil
	}
	if t.Own && m.tunnel == nil {
		// Our own rule without a record points at nothing.
		if err = p.DeleteTunnelRule(ctx, t.RuleID); err != nil {
			return true, err
		}
		if t, err = p.FindTunnel(ctx); err != nil || t == nil {
			return false, nil
		}
	}
	if m.journal.Phase == "ACTIVE" {
		// Connecting the VPN already took Windows DNS away from the adapters.
		if err = m.restoreLocked(ctx); err != nil {
			return true, err
		}
	}
	if t.Local == "" {
		// A kill switch, or a VPN still connecting. There is no internet to
		// filter, and the adapters must not be changed behind it.
		m.tunnelFailures, m.tunnelRetry = 0, time.Time{}
		m.status.State, m.status.Verified, m.status.ReasonCode = "DEGRADED", false, "DNS_RESUME_VPN_DISCONNECTED"
		m.publish()
		return true, nil
	}
	if time.Now().Before(m.tunnelRetry) {
		return true, nil
	}
	if err = m.attachTunnelLocked(ctx, p, r, t); err != nil {
		m.tunnelFailures = min(m.tunnelFailures+1, 5)
		m.tunnelRetry = time.Now().Add(5 * time.Second << (m.tunnelFailures - 1))
		if !m.status.RecoveryRequired {
			m.status.State, m.status.Verified, m.status.ReasonCode = "DEGRADED", false, "DNS_RESUME_VPN_FAILED"
			m.publish()
		}
	} else {
		m.tunnelFailures, m.tunnelRetry = 0, time.Time{}
	}
	return true, err
}

func (m *Manager) attachTunnelLocked(ctx context.Context, p TunnelPlatform, r TunnelResolver, t *Tunnel) error {
	if !m.platform.Privileged() {
		return failure("PERMISSION_REQUIRED")
	}
	original := t.Servers
	if t.RuleID == "" {
		original = t.DNS
	}
	servers, ok := parseRuleServers(original)
	if !ok {
		return failure("NETWORK_CONFLICT")
	}
	var upstreams []string
	for _, ip := range servers {
		if ip.Is4() && !ip.IsLoopback() && ip.String() != t.Local {
			upstreams = append(upstreams, netip.AddrPortFrom(ip, 53).String())
		}
	}
	if len(upstreams) == 0 {
		return failure("NETWORK_CONFLICT")
	}
	cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 110*time.Second)
	defer cancel()
	// Nothing in Windows has changed yet: this only finds an address that the
	// VPN's firewall lets this PC reach.
	addresses := []string{t.Local}
	if t.RuleID == "" {
		addresses = append(addresses, "127.0.0.1")
	}
	listen := ""
	reason := failure("DNS_BIND_FAILED")
	for _, address := range addresses {
		if r.PrepareTunnel(ctx, address, slices.Clone(upstreams)) != nil {
			continue
		}
		if r.VerifyTunnel(ctx) == nil {
			listen = address
			break
		}
		reason = failure("ENFORCEMENT_FAILED")
		if err := r.StopTunnel(cleanup); err != nil {
			return errors.Join(reason, err)
		}
	}
	if listen == "" {
		return reason
	}
	var id [16]byte
	if _, err := rand.Read(id[:]); err != nil {
		return errors.Join(err, r.StopTunnel(cleanup))
	}
	j := tunnelJournal{SchemaVersion: 1, TransactionID: hex.EncodeToString(id[:]), At: time.Now().UTC(),
		RuleID: t.RuleID, Original: original, Applied: listen}
	if j.RuleID == "" {
		var g [16]byte
		if _, err := rand.Read(g[:]); err != nil {
			return errors.Join(err, r.StopTunnel(cleanup))
		}
		j.Created, j.RuleID = true, fmt.Sprintf("{%X-%X-%X-%X-%X}", g[:4], g[4:6], g[6:8], g[8:10], g[10:])
	}
	if !validTunnelJournal(j) {
		return errors.Join(failure("NETWORK_CONFLICT"), r.StopTunnel(cleanup))
	}
	if err := m.saveTunnel(j); err != nil {
		return errors.Join(err, r.StopTunnel(cleanup))
	}
	m.tunnel, m.tunnelLocal = &j, t.Local
	var err error
	if j.Created {
		err = p.AddTunnelRule(ctx, j.RuleID, j.Applied)
	} else {
		var changed bool
		if changed, err = p.SwapTunnelServers(ctx, j.RuleID, j.Original, j.Applied); err == nil && !changed {
			err = failure("NETWORK_CONFLICT")
		}
	}
	if err == nil {
		err = m.proveTunnel(ctx, p, r)
	}
	if err != nil {
		return errors.Join(err, m.releaseTunnelLocked(cleanup))
	}
	m.publishTunnel()
	return nil
}

// proveTunnel allows Windows a moment to load the changed rule.
func (m *Manager) proveTunnel(ctx context.Context, p TunnelPlatform, r TunnelResolver) error {
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(m.tunnelSettle):
			}
		}
		p.RefreshDNS()
		if r.VerifyTunnelSystem(ctx) == nil {
			return nil
		}
	}
	return failure("SYSTEM_DNS_UNVERIFIED")
}

func (m *Manager) publishTunnel() {
	m.status = Status{State: "PARTIAL", VerificationScope: "SAMPLED_WINDOWS_DEFAULT_DNS_PATH", LastVerifiedAt: time.Now().UTC(),
		SystemDNSConfigured: true, Verified: true, ReasonCode: tunnelReason, TransactionID: m.tunnel.TransactionID}
	m.publish()
}

// verifyTunnelLocked is the tunnel's half of Verify.
func (m *Manager) verifyTunnelLocked(ctx context.Context) error {
	p, supported := m.platform.(TunnelPlatform)
	r, ready := m.resolver.(TunnelResolver)
	err := error(failure("ENFORCEMENT_FAILED"))
	if supported && ready {
		var t *Tunnel
		if t, err = p.FindTunnel(ctx); err == nil && !m.tunnelIntact(t, r) {
			err = failure("NETWORK_CONFLICT")
		}
		if err == nil {
			err = r.VerifyTunnel(ctx)
		}
		if err == nil {
			err = m.proveTunnel(ctx, p, r)
		}
	}
	if err != nil {
		m.status.State, m.status.Verified, m.status.ReasonCode = "DEGRADED", false, "ENFORCEMENT_LOST"
		m.publish()
		return err
	}
	m.publishTunnel()
	return nil
}
