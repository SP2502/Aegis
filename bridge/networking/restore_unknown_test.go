package networking

import (
	"context"
	"testing"
)

// unreadable reports what native discovery reports when an adapter's registry
// values cannot be read: an AUTOMATIC placeholder marked unknown.
type unreadable struct {
	*fakePlatform
	broken bool
}

func (p *unreadable) Discover(ctx context.Context) ([]Adapter, error) {
	aa, err := p.fakePlatform.Discover(ctx)
	if p.broken {
		for i := range aa {
			aa[i].Mode, aa[i].Supported, aa[i].modeUnknown = "AUTOMATIC", false, true
		}
	}
	return aa, err
}

func TestUnreadableSettingIsNotReportedAsRestored(t *testing.T) {
	m, fake, resolver := fixture(t)
	platform := &unreadable{fakePlatform: fake}
	m.platform = platform
	ctx := context.Background()
	j, err := m.Prepare(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err = m.Activate(ctx, j.TransactionID, true); err != nil {
		t.Fatal(err)
	}

	platform.broken = true
	if err = m.Recover(ctx); err == nil {
		t.Fatal("restore reported success without being able to read the adapters")
	}
	if !m.Status().RecoveryRequired || resolver.stopped {
		t.Fatal("recovery must stay pending with the listeners up", m.Status())
	}
	// The effective loopback servers were enough to put the originals back.
	if fake.adapters[0].Servers[0] != "192.0.2.53" || len(fake.adapters[1].Servers) != 0 {
		t.Fatal("originals were not reapplied", fake.adapters)
	}

	platform.broken = false
	if err = m.Recover(ctx); err != nil {
		t.Fatal(err)
	}
	if m.Status().RecoveryRequired || !resolver.stopped {
		t.Fatal(m.Status())
	}
}
