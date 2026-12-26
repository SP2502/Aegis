package networking

import (
	"context"
	"slices"
	"testing"
	"time"
)

const fallbackDNS = "192.0.2.200:53"

func lockedFixture(t *testing.T) (*Manager, *fakePlatform, *bool) {
	t.Helper()
	m, platform, _ := attachedFixture(t)
	locked := true
	m.Insist(func() (string, bool) { return fallbackDNS, locked })
	return m, platform, &locked
}

func resumed(t *testing.T, m *Manager, platform *fakePlatform, why string) {
	t.Helper()
	m.retryAfter, m.driftAt = time.Time{}, time.Time{}
	if err := m.Resume(context.Background()); err != nil || !m.Status().Verified {
		t.Fatalf("%s turned filtering off: %+v, %v", why, m.Status(), err)
	}
	for _, a := range platform.adapters {
		if a.participatesInDNS() && !slices.Equal(a.Servers, loopback(a).Servers) {
			t.Fatalf("%s left an unfiltered adapter: %+v", why, a)
		}
	}
}

func TestLockFollowsToEveryNetwork(t *testing.T) {
	ctx := context.Background()
	m, platform, locked := lockedFixture(t)
	if err := m.RestoreForRestart(ctx); err != nil {
		t.Fatal(err)
	}
	platform.adapters[0].Servers = []string{"198.51.100.7"}
	*locked = false
	if m.Resume(ctx) == nil || m.Status().ReasonCode != "DNS_RESUME_NETWORK_CHANGED" {
		t.Fatal("an unlocked install joined a new network without approval", m.Status())
	}
	*locked = true
	resumed(t, m, platform, "another network")

	// Two networks that disagree use the configured server instead.
	if err := m.RestoreForRestart(ctx); err != nil {
		t.Fatal(err)
	}
	other := platform.adapters[0]
	other.ID, other.Index, other.Servers = "hotspot", 77, []string{"203.0.113.9"}
	platform.adapters = append(platform.adapters, other)
	resumed(t, m, platform, "a second network")
	if m.journal.Upstream != fallbackDNS {
		t.Fatal(m.journal.Upstream)
	}
}

func TestTypingAnotherDNSServerDoesNotEndTheLock(t *testing.T) {
	ctx := context.Background()
	m, platform, locked := lockedFixture(t)
	platform.adapters[0].Mode, platform.adapters[0].Servers = "STATIC", []string{"198.51.100.1"}
	resumed(t, m, platform, "a typed DNS server")

	// The person's own choice becomes the setting that is given back later.
	*locked = false
	if err := m.Recover(ctx); err != nil {
		t.Fatal(err)
	}
	if got := platform.adapters[0].Servers; !slices.Equal(got, []string{"198.51.100.1"}) {
		t.Fatal("external choice was lost", got)
	}
}

func TestEmergencyRepairKeepsTheLock(t *testing.T) {
	m, platform, _ := lockedFixture(t)
	if err := m.RecoverUntilResumed(context.Background()); err != nil {
		t.Fatal(err)
	}
	if s := m.Status(); s.SystemDNSConfigured || s.ReasonCode != "DNS_RESUME_PENDING" {
		t.Fatalf("the network was not repaired: %+v", s)
	}
	resumed(t, m, platform, "an emergency repair")
}

func TestUnpluggedAdapterIsRestoredWhenItReturns(t *testing.T) {
	ctx := context.Background()
	m, platform, locked := lockedFixture(t)
	original, _ := find(m.journal.Originals, key(platform.adapters[0]))
	gone := platform.adapters[0]
	kept := platform.adapters[0]
	kept.ID, kept.Index, kept.Mode, kept.Servers = "other", 91, "STATIC", []string{"198.51.100.3"}
	platform.adapters[0] = kept
	if err := m.RestoreForRestart(ctx); err != nil {
		t.Fatal("the service could not start without the adapter", err)
	}
	next, err := New(m.dir, platform, &fakeResolver{})
	if err != nil || len(next.journal.Lost) != 1 {
		t.Fatal("the original settings were forgotten", err)
	}
	next.Insist(func() (string, bool) { return fallbackDNS, *locked })
	resumed(t, next, platform, "an unplugged adapter")

	platform.adapters = append(platform.adapters, gone)
	if err = next.RestoreForRestart(ctx); err != nil {
		t.Fatal(err)
	}
	resumed(t, next, platform, "a returning adapter")
	*locked = false
	if err = next.Recover(ctx); err != nil || len(next.journal.Lost) != 0 {
		t.Fatal(err, next.journal.Lost)
	}
	if back, _ := find(platform.adapters, key(gone)); back.Mode != original.Mode || !slices.Equal(back.Servers, original.Servers) {
		t.Fatalf("returned adapter kept %+v, want %+v", back, original)
	}
}

type profilePlatform struct {
	*fakePlatform
	cleared int
}

func (p *profilePlatform) ClearProfileDNS(_ context.Context, a Adapter) error {
	for i := range p.adapters {
		if key(p.adapters[i]) == key(a) {
			p.adapters[i].profileDNS, p.adapters[i].Servers = false, []string{"127.0.0.1"}
			p.cleared++
		}
	}
	return nil
}

func TestVirtualAdapterDNSDoesNotEndTheLock(t *testing.T) {
	ctx := context.Background()
	m, platform, locked := lockedFixture(t)
	virtual := Adapter{ID: "virtual", Index: 60, Family: "IPv4", Mode: "STATIC", Active: true, Servers: []string{"8.8.8.8"}, claimable: true}
	platform.adapters = append(platform.adapters, virtual)
	resumed(t, m, platform, "a virtual adapter")

	platform.adapters[0].Mode, platform.adapters[0].Servers = "STATIC", []string{"8.8.8.8"}
	last := len(platform.adapters) - 1
	platform.adapters[last] = virtual
	resumed(t, m, platform, "every adapter at once")

	*locked = false
	if err := m.Recover(ctx); err != nil {
		t.Fatal(err)
	}
	if got := platform.adapters[last].Servers; !slices.Equal(got, []string{"8.8.8.8"}) {
		t.Fatal("the virtual adapter was not given back", got)
	}
}

func TestWiFiNetworkDNSDoesNotEndTheLock(t *testing.T) {
	m, fake, locked := lockedFixture(t)
	p := &profilePlatform{fakePlatform: fake}
	m.platform = p
	set := func() {
		fake.adapters[0].Servers = []string{"8.8.8.8"}
		fake.adapters[0].Supported, fake.adapters[0].claimable, fake.adapters[0].profileDNS = false, true, true
	}
	original := m.journal.Originals[0]
	set()
	resumed(t, m, fake, "a DNS server for this Wi-Fi network")
	if p.cleared != 1 || !slices.Equal(m.journal.Originals[0].Servers, original.Servers) {
		t.Fatalf("the original setting was replaced by our own: %+v", m.journal.Originals[0])
	}
	*locked = false
	set()
	if _, err := m.discoverLocked(context.Background()); err != nil || p.cleared != 1 {
		t.Fatal("an unlocked install changed a Wi-Fi network's settings")
	}
}
