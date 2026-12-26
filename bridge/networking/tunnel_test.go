package networking

import (
	"context"
	"errors"
	"os"
	"slices"
	"testing"
	"time"
)

const (
	protonServer = "10.2.0.1"
	tunnelLocal  = "10.2.0.2"
	plainLocal   = "10.64.7.9"
	ruleA        = "{11111111-1111-1111-1111-111111111111}"
	ruleB        = "{22222222-2222-2222-2222-222222222222}"
)

// vpnPlatform models the VPN's single rule. A nil rule means disconnected.
type vpnPlatform struct {
	*fakePlatform
	rule      *Tunnel // the VPN's own rule
	vpnDNS    string  // set for a VPN without a rule
	added     map[string]string
	writes    []string
	failWrite bool
	onWrite   func()
}

func (p *vpnPlatform) FindTunnel(context.Context) (*Tunnel, error) {
	t := Tunnel{}
	switch {
	case p.rule != nil && len(p.added) > 0 || len(p.added) > 1:
		return nil, nil // Two rules are never interpreted.
	case p.rule != nil:
		t = *p.rule
		return &t, nil
	}
	for id, servers := range p.added {
		t.RuleID, t.Servers, t.Own = id, servers, true
	}
	if p.vpnDNS != "" {
		t.DNS, t.Local = p.vpnDNS, plainLocal
	}
	if t.RuleID == "" && t.Local == "" {
		return nil, nil
	}
	return &t, nil
}
func (p *vpnPlatform) AddTunnelRule(_ context.Context, id, servers string) error {
	if p.onWrite != nil {
		p.onWrite()
	}
	if p.added == nil {
		p.added = map[string]string{}
	}
	p.added[id] = servers // A failing write can still leave a key behind.
	if p.failWrite {
		return errors.New("registry failure")
	}
	return nil
}
func (p *vpnPlatform) DeleteTunnelRule(_ context.Context, id string) error {
	delete(p.added, id)
	return nil
}
func (p *vpnPlatform) connectPlain() {
	p.vpnDNS = "10.64.0.1;10.64.0.3"
	for i := range p.adapters {
		p.adapters[i].Supported = false
	}
}
func (p *vpnPlatform) SwapTunnelServers(_ context.Context, id, from, to string) (bool, error) {
	if p.onWrite != nil {
		p.onWrite()
	}
	if p.failWrite {
		return false, errors.New("registry failure")
	}
	if p.rule == nil || p.rule.RuleID != id || p.rule.Servers != from {
		return false, nil
	}
	p.rule.Servers = to
	p.writes = append(p.writes, to)
	return true, nil
}
func (p *vpnPlatform) RefreshDNS() {}

func (p *vpnPlatform) connect(rule string) {
	p.rule = &Tunnel{RuleID: rule, Servers: protonServer, Local: tunnelLocal}
	for i := range p.adapters {
		p.adapters[i].Supported = false // Windows reports the PC as managed.
	}
}
func (p *vpnPlatform) disconnect() {
	p.rule, p.vpnDNS = nil, ""
	for i := range p.adapters {
		p.adapters[i].Supported = true
	}
}

type vpnResolver struct {
	*fakeResolver
	running          bool
	upstreams        []string
	noAnswer, noPath bool
	refuses          map[string]bool // addresses the VPN's firewall blocks
	listening        string
}

func (r *vpnResolver) PrepareTunnel(_ context.Context, local string, upstreams []string) error {
	r.running, r.upstreams, r.listening = true, upstreams, local
	return nil
}
func (r *vpnResolver) VerifyTunnel(context.Context) error {
	if r.noAnswer || r.refuses[r.listening] {
		return errors.New("no answer")
	}
	return nil
}
func (r *vpnResolver) VerifyTunnelSystem(context.Context) error {
	if r.noPath {
		return errors.New("Windows did not use the listener")
	}
	return nil
}
func (r *vpnResolver) TunnelRunning() bool              { return r.running }
func (r *vpnResolver) StopTunnel(context.Context) error { r.running = false; return nil }

func vpnFixture(t *testing.T) (*Manager, *vpnPlatform, *vpnResolver) {
	t.Helper()
	_, base, resolver := fixture(t)
	p, r := &vpnPlatform{fakePlatform: base}, &vpnResolver{fakeResolver: resolver}
	m, err := New(t.TempDir(), p, r)
	if err != nil {
		t.Fatal(err)
	}
	m.tunnelSettle = 0
	j, err := m.Prepare(context.Background())
	if err == nil {
		err = m.ActivateWithResume(context.Background(), j.TransactionID, true, true)
	}
	if err != nil {
		t.Fatal(err)
	}
	return m, p, r
}

func wantTunnel(t *testing.T, m *Manager, p *vpnPlatform, r *vpnResolver) {
	t.Helper()
	s := m.Status()
	if !s.Verified || !s.SystemDNSConfigured || s.ReasonCode != tunnelReason || !r.running || p.rule.Servers != tunnelLocal {
		t.Fatalf("not filtering through the VPN: %+v rule=%+v", s, p.rule)
	}
	for _, a := range p.adapters {
		if slices.Contains(a.Servers, "127.0.0.1") || slices.Contains(a.Servers, "::1") {
			t.Fatalf("adapter still points at a listener the VPN blocks: %+v", a)
		}
	}
}

func TestVPNConnectFiltersAndDisconnectReturnsToAdapters(t *testing.T) {
	ctx := context.Background()
	m, p, r := vpnFixture(t)
	p.connect(ruleA)
	if err := m.Resume(ctx); err != nil {
		t.Fatal(err)
	}
	wantTunnel(t, m, p, r)
	if !slices.Equal(r.upstreams, []string{protonServer + ":53"}) {
		t.Fatal("allowed lookups would leave the VPN:", r.upstreams)
	}
	if err := m.Resume(ctx); err != nil || len(p.writes) != 1 {
		t.Fatal("a healthy tunnel was rewritten", p.writes, err)
	}
	if err := m.Verify(ctx); err != nil {
		t.Fatal(err)
	}
	p.disconnect()
	m.retryAfter = time.Now().Add(time.Hour)
	if err := m.Resume(ctx); err != nil {
		t.Fatal(err)
	}
	if s := m.Status(); !s.Verified || s.ReasonCode != "WINDOWS_DNS_ATTACHED_BYPASS_POSSIBLE" || r.running {
		t.Fatalf("did not return to the adapters: %+v", s)
	}
	if _, err := os.Stat(m.tunnelFile()); !os.IsNotExist(err) {
		t.Fatal("recovery record left behind")
	}
}

func TestVPNReconnectWithNewRule(t *testing.T) {
	ctx := context.Background()
	m, p, r := vpnFixture(t)
	p.connect(ruleA)
	if err := m.Resume(ctx); err != nil {
		t.Fatal(err)
	}
	p.connect(ruleB)
	if err := m.Resume(ctx); err != nil {
		t.Fatal(err)
	}
	wantTunnel(t, m, p, r)
	if m.tunnel.RuleID != ruleB {
		t.Fatal("still owns the deleted rule")
	}
}

func TestCrashBehindVPNIsRepairedAtStart(t *testing.T) {
	ctx := context.Background()
	m, p, _ := vpnFixture(t)
	p.connect(ruleA)
	if err := m.Resume(ctx); err != nil {
		t.Fatal(err)
	}
	// The process dies here. Service start repairs with no resolver, then resumes.
	repair, err := New(m.dir, p, nil)
	if err != nil || !repair.Status().RecoveryRequired {
		t.Fatal("unfinished change not noticed", err)
	}
	if err = repair.RestoreForRestart(ctx); err != nil || p.rule.Servers != protonServer {
		t.Fatal("VPN did not get its server back", p.rule, err)
	}
	r := &vpnResolver{fakeResolver: &fakeResolver{}}
	next, err := New(m.dir, p, r)
	if err != nil {
		t.Fatal(err)
	}
	next.tunnelSettle = 0
	if err = next.Resume(ctx); err != nil {
		t.Fatal(err)
	}
	wantTunnel(t, next, p, r)
}

func TestVPNFailuresAlwaysGiveTheServerBack(t *testing.T) {
	for name, breakIt := range map[string]func(*vpnPlatform, *vpnResolver){
		"VPN server silent":     func(_ *vpnPlatform, r *vpnResolver) { r.noAnswer = true },
		"Windows path unproven": func(_ *vpnPlatform, r *vpnResolver) { r.noPath = true },
		"rule vanishes":         func(p *vpnPlatform, _ *vpnResolver) { p.onWrite = func() { p.rule.RuleID = ruleB } },
		"no usable server":      func(p *vpnPlatform, _ *vpnResolver) { p.rule.Servers = "2001:db8::1" },
	} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			m, p, r := vpnFixture(t)
			p.connect(ruleA)
			breakIt(p, r)
			before := p.rule.Servers
			if m.Resume(ctx) == nil {
				t.Fatal("failure not reported")
			}
			s := m.Status()
			if p.rule.Servers != before || r.running || s.Verified || s.SystemDNSConfigured || s.RecoveryRequired || s.ReasonCode != "DNS_RESUME_VPN_FAILED" {
				t.Fatalf("%+v rule=%+v", s, p.rule)
			}
			if !m.journal.ResumeOnRestart || !m.tunnelRetry.After(time.Now()) {
				t.Fatal("consent lost or no pause before retrying")
			}
			// Closing the VPN must not wait for that pause.
			p.onWrite = nil
			p.disconnect()
			if err := m.Resume(ctx); err != nil || !m.Status().Verified {
				t.Fatalf("adapters did not return: %+v %v", m.Status(), err)
			}
		})
	}
}

func TestVPNChangeIsRecordedBeforeItIsMade(t *testing.T) {
	m, p, _ := vpnFixture(t)
	p.connect(ruleA)
	recorded := false
	p.onWrite = func() {
		_, err := os.Stat(m.tunnelFile())
		recorded = err == nil
		p.onWrite = nil
	}
	if err := m.Resume(context.Background()); err != nil || !recorded {
		t.Fatal("rule changed without a recovery record", err)
	}
}

func TestFailedReleaseKeepsAnsweringAndIsRetried(t *testing.T) {
	ctx := context.Background()
	m, p, r := vpnFixture(t)
	p.connect(ruleA)
	if err := m.Resume(ctx); err != nil {
		t.Fatal(err)
	}
	p.failWrite = true
	if m.RestoreForRestart(ctx) == nil {
		t.Fatal("failure hidden")
	}
	if s := m.Status(); !s.RecoveryRequired || !r.running {
		t.Fatalf("lookups would go unanswered: %+v", s)
	}
	p.failWrite = false
	if err := m.RestoreForRestart(ctx); err != nil || p.rule.Servers != protonServer || r.running {
		t.Fatal("not repaired", err)
	}
	if !m.journal.ResumeOnRestart {
		t.Fatal("a restart must keep consent")
	}
}

func TestSomeoneElsesRuleChangeIsPreserved(t *testing.T) {
	ctx := context.Background()
	m, p, _ := vpnFixture(t)
	p.connect(ruleA)
	if err := m.Resume(ctx); err != nil {
		t.Fatal(err)
	}
	p.rule.Servers = "10.9.9.9"
	if err := m.Recover(ctx); err != nil || p.rule.Servers != "10.9.9.9" {
		t.Fatal("overwrote an external change", p.rule, err)
	}
}

func TestTurningOffBehindVPNEndsConsent(t *testing.T) {
	ctx := context.Background()
	m, p, r := vpnFixture(t)
	p.connect(ruleA)
	if err := m.Resume(ctx); err != nil {
		t.Fatal(err)
	}
	if err := m.Recover(ctx); err != nil {
		t.Fatal(err)
	}
	if err := m.Resume(ctx); err != nil || r.running || p.rule.Servers != protonServer {
		t.Fatal("came back without consent", err)
	}
	if s := m.Status(); s.State != "DISABLED" || s.SystemDNSConfigured {
		t.Fatalf("%+v", s)
	}
}

func TestVPNIsUntouchedWithoutConsent(t *testing.T) {
	_, base, resolver := fixture(t)
	p, r := &vpnPlatform{fakePlatform: base}, &vpnResolver{fakeResolver: resolver}
	m, err := New(t.TempDir(), p, r)
	if err != nil {
		t.Fatal(err)
	}
	p.connect(ruleA)
	if err = m.Resume(context.Background()); err != nil || r.running || len(p.writes) != 0 {
		t.Fatal("changed the VPN without consent", err)
	}
}

func TestStaleFaultCannotDropTheTunnel(t *testing.T) {
	ctx := context.Background()
	m, p, r := vpnFixture(t)
	old := m.Status().TransactionID
	p.connect(ruleA)
	if err := m.Resume(ctx); err != nil {
		t.Fatal(err)
	}
	// The network monitor may still hold the transaction from before the VPN.
	if m.verifyTransaction(ctx, old) == nil {
		t.Fatal("old transaction accepted")
	}
	if err := m.RecoverActive(ctx, old); err != nil {
		t.Fatal(err)
	}
	wantTunnel(t, m, p, r)
}

func TestCorruptTunnelRecordIsNotReplaced(t *testing.T) {
	for name, body := range map[string]string{
		"not JSON":      "{",
		"unknown field": `{"schema_version":1,"extra":1}`,
		"loopback":      `{"schema_version":1,"transaction_id":"00000000000000000000000000000000","at":"2026-12-25T00:00:00Z","rule_id":"` + ruleA + `","original":"10.2.0.1","applied":"127.0.0.1"}`,
		"path in rule":  `{"schema_version":1,"transaction_id":"00000000000000000000000000000000","at":"2026-12-25T00:00:00Z","rule_id":"..\\x","original":"10.2.0.1","applied":"10.2.0.2"}`,
	} {
		t.Run(name, func(t *testing.T) {
			m, p, r := vpnFixture(t)
			if err := os.WriteFile(m.tunnelFile(), []byte(body), 0600); err != nil {
				t.Fatal(err)
			}
			if _, err := New(m.dir, p, r); err == nil {
				t.Fatal("accepted")
			}
			if b, _ := os.ReadFile(m.tunnelFile()); string(b) != body {
				t.Fatal("evidence changed")
			}
		})
	}
}

func TestKillSwitchWaitsAndResumesOnReconnect(t *testing.T) {
	ctx := context.Background()
	m, p, r := vpnFixture(t)
	p.connect(ruleA)
	if err := m.Resume(ctx); err != nil {
		t.Fatal(err)
	}
	// The tunnel drops, but the kill switch keeps the rule and the firewall.
	p.rule.Local = ""
	calls := p.calls
	if err := m.Resume(ctx); err != nil {
		t.Fatal(err)
	}
	s := m.Status()
	if s.Verified || s.SystemDNSConfigured || s.RecoveryRequired || s.ReasonCode != "DNS_RESUME_VPN_DISCONNECTED" {
		t.Fatalf("%+v", s)
	}
	if p.rule.Servers != protonServer || r.running || p.calls != calls {
		t.Fatal("left a dead address in the VPN's rule, or changed adapters behind it")
	}
	p.rule.Local = tunnelLocal // Same rule, tunnel back.
	if err := m.Resume(ctx); err != nil {
		t.Fatal(err)
	}
	wantTunnel(t, m, p, r)
}

func TestOrdinaryVPNUsesOnlyARuleOfOurOwn(t *testing.T) {
	ctx := context.Background()
	m, p, r := vpnFixture(t)
	p.connectPlain()
	if err := m.Resume(ctx); err != nil {
		t.Fatal(err)
	}
	s := m.Status()
	if !s.Verified || s.ReasonCode != tunnelReason || r.listening != plainLocal || len(p.added) != 1 || p.added[m.tunnel.RuleID] != plainLocal {
		t.Fatalf("%+v %v", s, p.added)
	}
	if !slices.Equal(r.upstreams, []string{"10.64.0.1:53", "10.64.0.3:53"}) || len(p.writes) != 0 {
		t.Fatal("lookups would leave the VPN, or its settings changed", r.upstreams, p.writes)
	}
	if err := m.Resume(ctx); err != nil || len(p.added) != 1 {
		t.Fatal("not stable", err)
	}
	if err := m.Verify(ctx); err != nil {
		t.Fatal(err)
	}
	p.vpnDNS = "10.64.0.9" // The VPN moved to another server.
	if err := m.Resume(ctx); err != nil || !slices.Equal(r.upstreams, []string{"10.64.0.9:53"}) || len(p.added) != 1 {
		t.Fatal("kept a stale server", r.upstreams, err)
	}
	p.disconnect()
	if err := m.Resume(ctx); err != nil || len(p.added) != 0 || m.Status().ReasonCode != "WINDOWS_DNS_ATTACHED_BYPASS_POSSIBLE" {
		t.Fatalf("%+v %v %v", m.Status(), p.added, err)
	}
}

func TestVPNThatBlocksItsOwnAddressMayAllowLoopback(t *testing.T) {
	m, p, r := vpnFixture(t)
	p.connectPlain()
	r.refuses = map[string]bool{plainLocal: true}
	if err := m.Resume(context.Background()); err != nil || r.listening != "127.0.0.1" || !m.Status().Verified {
		t.Fatalf("%+v %v", m.Status(), err)
	}
}

func TestStrictVPNIsLeftWorkingAndUntouched(t *testing.T) {
	m, p, r := vpnFixture(t)
	p.connectPlain()
	p.onWrite = func() { t.Fatal("changed Windows before the listener was reachable") }
	r.refuses = map[string]bool{plainLocal: true, "127.0.0.1": true}
	if m.Resume(context.Background()) == nil {
		t.Fatal("claimed success")
	}
	if s := m.Status(); s.Verified || s.ReasonCode != "DNS_RESUME_VPN_FAILED" || r.running || len(p.added) != 0 {
		t.Fatalf("%+v", s)
	}
}

func TestOwnRuleIsRemovedOnEveryFailure(t *testing.T) {
	for name, breakIt := range map[string]func(*vpnPlatform, *vpnResolver){
		"half-written rule":     func(p *vpnPlatform, _ *vpnResolver) { p.failWrite = true },
		"Windows path unproven": func(_ *vpnPlatform, r *vpnResolver) { r.noPath = true },
	} {
		t.Run(name, func(t *testing.T) {
			m, p, r := vpnFixture(t)
			p.connectPlain()
			breakIt(p, r)
			if m.Resume(context.Background()) == nil || len(p.added) != 0 || r.running || m.tunnel != nil {
				t.Fatal("rule left behind", p.added)
			}
		})
	}
}

func TestSwitchingBetweenVPNs(t *testing.T) {
	ctx := context.Background()
	m, p, r := vpnFixture(t)
	p.connectPlain()
	if err := m.Resume(ctx); err != nil {
		t.Fatal(err)
	}
	p.vpnDNS = ""
	p.connect(ruleA) // Now two rules exist until ours is removed.
	if err := m.Resume(ctx); err != nil || len(p.added) != 0 {
		t.Fatal(p.added, err)
	}
	wantTunnel(t, m, p, r)
}

func TestCrashWithOwnRuleIsRepairedAtStart(t *testing.T) {
	ctx := context.Background()
	m, p, _ := vpnFixture(t)
	p.connectPlain()
	if err := m.Resume(ctx); err != nil {
		t.Fatal(err)
	}
	p.vpnDNS = "" // The VPN is gone too, so the rule points at nothing.
	repair, err := New(m.dir, p, nil)
	if err == nil {
		err = repair.RestoreForRestart(ctx)
	}
	if err != nil || len(p.added) != 0 {
		t.Fatal(p.added, err)
	}
}

func TestOwnRuleWithoutARecordIsRemoved(t *testing.T) {
	m, p, _ := vpnFixture(t)
	p.connectPlain()
	p.added = map[string]string{ruleB: "10.1.1.1"}
	if err := m.Resume(context.Background()); err != nil || len(p.added) != 1 || p.added[ruleB] != "" || !m.Status().Verified {
		t.Fatal(p.added, err)
	}
}
