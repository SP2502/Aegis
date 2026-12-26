package networking

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

type fakePlatform struct {
	adapters  []Adapter
	admin     bool
	failApply int
	calls     int
	external  bool
	block     chan struct{}
	entered   chan struct{}
}

func (p *fakePlatform) Discover(context.Context) ([]Adapter, error) {
	aa := append([]Adapter(nil), p.adapters...)
	for i := range aa {
		aa[i].Servers = append([]string{}, aa[i].Servers...)
	}
	return aa, nil
}
func (p *fakePlatform) Privileged() bool { return p.admin }
func (p *fakePlatform) Apply(ctx context.Context, a Adapter) error {
	p.calls++
	if p.calls == 1 && p.block != nil {
		close(p.entered)
		<-p.block
	}
	if p.calls == p.failApply {
		return errors.New("test failure")
	}
	for i, b := range p.adapters {
		if key(a) == key(b) {
			p.adapters[i] = a
			return nil
		}
	}
	return errors.New("not found")
}

type fakeResolver struct {
	prepared, stopped bool
	bad               bool
	prepareErr        error
	upstreams         []string
	failNextVerify    bool
}

func (r *fakeResolver) Prepare(_ context.Context, upstreams []string) error {
	r.prepared = true
	r.upstreams = append([]string(nil), upstreams...)
	return r.prepareErr
}
func (r *fakeResolver) Verify(context.Context) error {
	if r.failNextVerify {
		r.failNextVerify = false
		return errors.New("transient DNS failure")
	}
	if r.bad {
		return errors.New("test DNS failure")
	}
	return nil
}

func TestInterfaceNotificationRetriesTransientVerificationFailure(t *testing.T) {
	m, p, r := fixture(t)
	ctx := context.Background()
	j, err := m.Prepare(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := m.Activate(ctx, j.TransactionID, true); err != nil {
		t.Fatal(err)
	}
	applied := p.calls
	r.failNextVerify = true
	if !m.verifyAfterInterfaceChange(ctx, j.TransactionID) {
		t.Fatal("verification did not recover")
	}
	if p.calls != applied || !m.Status().Verified {
		t.Fatal("transient failure should leave DNS attached and verified")
	}
}

// Model-only system verification; not native Windows evidence.
func (r *fakeResolver) VerifySystem(ctx context.Context) error { return r.Verify(ctx) }
func (r *fakeResolver) Stop(context.Context) error             { r.stopped = true; return nil }
func fixture(t *testing.T) (*Manager, *fakePlatform, *fakeResolver) {
	t.Helper()
	p := &fakePlatform{admin: true, adapters: []Adapter{{ID: "adapter-a", Index: 2, Family: "IPv4", Servers: []string{"192.0.2.53"}, Mode: "STATIC", Active: true, Supported: true}, {ID: "adapter-a", Index: 2, Family: "IPv6", Servers: []string{}, Mode: "AUTOMATIC", Active: true, Supported: true}}}
	r := &fakeResolver{}
	m, e := New(t.TempDir(), p, r)
	if e != nil {
		t.Fatal(e)
	}
	return m, p, r
}
func TestLocalOnlyAdapterIsReevaluatedAcrossActivation(t *testing.T) {
	m, p, _ := fixture(t)
	ctx := context.Background()
	p.adapters = append(p.adapters, Adapter{
		ID: "wifi-direct", Index: 20, Family: "IPv6", Mode: "AUTOMATIC",
		Active: true, dnsInert: true, Servers: []string{"fec0:0:0:ffff::1"},
	})
	j, err := m.Prepare(ctx)
	if err != nil || len(j.Originals) != 2 {
		t.Fatalf("prepare failed or included local-only adapter: %v, %v", j.Originals, err)
	}
	if err := m.Activate(ctx, j.TransactionID, true); err != nil {
		t.Fatal(err)
	}
	p.adapters[2].ID = "recreated-wifi-direct"
	if err := m.Verify(ctx); err != nil {
		t.Fatal(err)
	}
	p.adapters[2].dnsInert = false
	if err := m.Verify(ctx); err == nil {
		t.Fatal("new competing DNS path should invalidate verification")
	}
	if err := m.Recover(ctx); err != nil {
		t.Fatal(err)
	}
	if p.calls != 4 {
		t.Fatalf("expected writes only on the two physical adapter families, got %d", p.calls)
	}
}

func TestActivationAndExactRestoration(t *testing.T) {
	m, p, r := fixture(t)
	original, _ := p.Discover(context.Background())
	j, e := m.Prepare(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	if p.calls != 0 || !r.prepared {
		t.Fatal("prepare changed settings")
	}
	if e = m.Activate(context.Background(), j.TransactionID, false); e == nil {
		t.Fatal("no consent accepted")
	}
	if e = m.Activate(context.Background(), j.TransactionID, true); e != nil {
		t.Fatal(e)
	}
	if m.Status().SystemWideEnforced || !m.Status().Verified {
		t.Fatal(m.Status())
	}
	if e = m.Verify(context.Background()); e != nil {
		t.Fatal(e)
	}
	if e = m.Recover(context.Background()); e != nil {
		t.Fatal(e)
	}
	if !reflect.DeepEqual(p.adapters, original) || !r.stopped {
		t.Fatal(p.adapters, original, r)
	}
}
func TestPartialApplyRollbackAndRestartRecovery(t *testing.T) {
	m, p, _ := fixture(t)
	original, _ := p.Discover(context.Background())
	j, e := m.Prepare(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	p.failApply = 2
	if e = m.Activate(context.Background(), j.TransactionID, true); e == nil {
		t.Fatal("apply failure ignored")
	}
	if !reflect.DeepEqual(p.adapters, original) {
		t.Fatal("rollback failed", p.adapters)
	}
	p.failApply = 0
	j, e = m.Prepare(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	m.journal.Phase = "APPLYING"
	if e = m.save(); e != nil {
		t.Fatal(e)
	}
	p.Apply(context.Background(), j.Applied[0]) // crash between apply steps
	restarted, e := New(m.dir, p, nil)
	if e != nil {
		t.Fatal(e)
	}
	if e = restarted.Recover(context.Background()); e != nil {
		t.Fatal(e)
	}
	if !reflect.DeepEqual(p.adapters, original) {
		t.Fatal("interrupted activation not restored")
	}
}
func TestExternalModificationPreserved(t *testing.T) {
	m, p, _ := fixture(t)
	j, _ := m.Prepare(context.Background())
	if e := m.Activate(context.Background(), j.TransactionID, true); e != nil {
		t.Fatal(e)
	}
	p.adapters[0].Servers = []string{"198.51.100.1"}
	if e := m.Recover(context.Background()); e == nil {
		t.Fatal("conflict ignored")
	}
	if p.adapters[0].Servers[0] != "198.51.100.1" || m.Status().State != "DEGRADED" {
		t.Fatal("external overwrite", p.adapters, m.Status())
	}
	if p.adapters[1].Mode != "AUTOMATIC" {
		t.Fatal("safe family not restored")
	}
}
func TestIncompatibleConfigurations(t *testing.T) {
	for _, tc := range []string{"no-admin", "vpn", "loop", "mixed", "bind"} {
		t.Run(tc, func(t *testing.T) {
			m, p, r := fixture(t)
			switch tc {
			case "no-admin":
				p.admin = false
			case "vpn":
				p.adapters[0].Supported = false
			case "loop":
				p.adapters[0].Servers = []string{"127.0.0.1"}
			case "mixed":
				a := p.adapters[0]
				a.ID = "other"
				a.Index = 3
				a.Servers = []string{"198.51.100.53"}
				p.adapters = append(p.adapters, a)
			case "bind":
				r.bad = true
			}
			if _, e := m.Prepare(context.Background()); e == nil {
				t.Fatal("conflict ignored")
			}
			if p.calls != 0 {
				t.Fatal("settings changed")
			}
		})
	}
}
func TestChangedAdapterBeforeApply(t *testing.T) {
	m, p, _ := fixture(t)
	j, _ := m.Prepare(context.Background())
	p.adapters[0].Servers = []string{"198.51.100.53"}
	if e := m.Activate(context.Background(), j.TransactionID, true); e == nil || p.calls != 0 {
		t.Fatal("stale prepare applied")
	}
}
func TestCorruptRecoveryState(t *testing.T) {
	m, p, r := fixture(t)
	os.WriteFile(filepath.Join(m.dir, "transaction.json"), []byte(`{"schema_version":1}`), 0600)
	if _, e := New(m.dir, p, r); e == nil {
		t.Fatal("corrupt state accepted")
	}
}

func TestMultiAdapterAndOrderedStaticRecovery(t *testing.T) {
	m, p, _ := fixture(t)
	a := p.adapters[0]
	a.ID = "adapter-b"
	a.Index = 3
	p.adapters = append(p.adapters, a)
	j, e := m.Prepare(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	if e = m.Activate(context.Background(), j.TransactionID, true); e != nil {
		t.Fatal(e)
	}
	if e = m.Recover(context.Background()); e != nil {
		t.Fatal(e)
	}
	// Recovery restores previously journaled lists independently of the rules
	// for starting a new attachment.
	j.Originals[0].Servers = []string{"192.0.2.53", "192.0.2.54"}
	j.Phase = "ACTIVE"
	m.journal = &j
	p.adapters[0] = j.Applied[0]
	if e = m.save(); e != nil {
		t.Fatal(e)
	}
	restarted, e := New(m.dir, p, nil)
	if e != nil {
		t.Fatal(e)
	}
	if e = restarted.Recover(context.Background()); e != nil {
		t.Fatal(e)
	}
	if len(p.adapters[0].Servers) != 2 || p.adapters[0].Servers[1] != "192.0.2.54" {
		t.Fatal("static order lost")
	}
}

func TestStatusRemainsResponsiveDuringNativeApply(t *testing.T) {
	m, p, _ := fixture(t)
	j, e := m.Prepare(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	p.block = make(chan struct{})
	p.entered = make(chan struct{})
	done := make(chan error, 1)
	go func() { done <- m.Activate(context.Background(), j.TransactionID, true) }()
	<-p.entered
	statuses := make(chan Status, 1)
	go func() { statuses <- m.Status() }()
	blocked := false
	select {
	case s := <-statuses:
		if s.State != "INITIALIZING" {
			t.Error(s)
		}
	case <-time.After(200 * time.Millisecond):
		blocked = true
	}
	close(p.block)
	if e = <-done; e != nil {
		t.Fatal(e)
	}
	if blocked {
		t.Fatal("status waited on native transaction IO")
	}
	if e = m.Recover(context.Background()); e != nil {
		t.Fatal(e)
	}
}

func TestRecoveryUsesStableGUIDAfterIndexChange(t *testing.T) {
	m, p, _ := fixture(t)
	j, e := m.Prepare(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	if e = m.Activate(context.Background(), j.TransactionID, true); e != nil {
		t.Fatal(e)
	}
	for i := range p.adapters {
		p.adapters[i].Index = 9
	}
	if e = m.Recover(context.Background()); e != nil {
		t.Fatal(e)
	}
	if p.adapters[0].Index != 9 || p.adapters[0].Servers[0] != "192.0.2.53" {
		t.Fatal(p.adapters)
	}
}

func TestFailedActivationCanBeRetried(t *testing.T) {
	ctx := context.Background()
	m, platform, _ := fixture(t)
	j, err := m.Prepare(ctx)
	if err != nil {
		t.Fatal(err)
	}
	original := platform.adapters[0].Servers
	platform.adapters[0].Servers = []string{"192.0.2.99"}
	writes := platform.calls
	if m.Activate(ctx, j.TransactionID, true) == nil || platform.calls != writes {
		t.Fatal("activation on a changed network should fail without writing")
	}
	platform.adapters[0].Servers = original
	if j, err = m.Prepare(ctx); err != nil {
		t.Fatalf("a failed attempt blocked the next one: %v", err)
	}
	if err := m.Activate(ctx, j.TransactionID, true); err != nil {
		t.Fatal(err)
	}
}
