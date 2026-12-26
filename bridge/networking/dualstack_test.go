package networking

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"testing"
)

func TestDualStackResolverListRestoredAfterAttachment(t *testing.T) {
	ctx := context.Background()
	originals := []Adapter{
		{ID: "wifi", Index: 7, Family: "IPv6", Servers: []string{"2001:db8::53"}, Mode: "AUTOMATIC", Active: true, Supported: true},
		{ID: "wifi", Index: 7, Family: "IPv4", Servers: []string{"192.0.2.53", "192.0.2.54"}, Mode: "STATIC", Active: true, Supported: true},
	}
	if !CompatibleAdapters(originals) {
		t.Fatal("ordinary dual-stack profile was rejected")
	}
	p := &fakePlatform{admin: true, adapters: slices.Clone(originals)}
	dir := t.TempDir()
	m, err := New(dir, p, &fakeResolver{})
	if err != nil {
		t.Fatal(err)
	}
	journal, err := m.Prepare(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(p.adapters, originals) || !reflect.DeepEqual(journal.Originals, originals) {
		t.Fatalf("preparation changed the saved or live adapter settings: %+v", journal)
	}
	pool, err := forwardingPool(journal.Originals)
	if err != nil || !slices.Equal(pool, []string{"192.0.2.53:53", "192.0.2.54:53", "[2001:db8::53]:53"}) {
		t.Fatalf("incorrect forwarding order: %v, %v", pool, err)
	}
	if err := m.Activate(ctx, journal.TransactionID, true); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(p.adapters[0].Servers, []string{"::1"}) ||
		!slices.Equal(p.adapters[1].Servers, []string{"127.0.0.1"}) {
		t.Fatalf("incorrect attached endpoints: %+v", p.adapters)
	}
	reopened, err := New(dir, p, &fakeResolver{})
	if err != nil {
		t.Fatal(err)
	}
	if err := reopened.Recover(ctx); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(p.adapters, originals) {
		t.Fatalf("recovery did not restore DNS lists and modes: %+v", p.adapters)
	}
}

func TestAttachmentStillRejectsUnknownLoopbackAndConflictingAdapters(t *testing.T) {
	wifi := Adapter{ID: "wifi", Index: 7, Family: "IPv4", Servers: []string{"192.0.2.53", "192.0.2.54"}, Mode: "STATIC", Active: true, Supported: true}
	other := wifi
	other.ID, other.Index, other.Servers = "ethernet", 8, []string{"192.0.2.53"}
	if CompatibleAdapters([]Adapter{wifi, other}) {
		t.Fatal("different resolver environments were accepted")
	}
	wifi.Servers = []string{"127.0.0.53", "192.0.2.53"}
	if CompatibleAdapters([]Adapter{wifi}) {
		t.Fatal("unowned loopback resolver was accepted")
	}
}

func TestMixedLoopbackDNSRequiresConsentAndExclusiveClaim(t *testing.T) {
	for _, occupied := range []bool{false, true} {
		name := "available"
		if occupied {
			name = "occupied"
		}
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			m, p, r := fixture(t)
			p.adapters[0].Servers = []string{"127.0.0.1", "192.0.2.54"}
			p.adapters[1].Servers = []string{"2001:db8::53"}
			original, _ := p.Discover(ctx)
			if occupied {
				r.prepareErr = errors.New("port occupied")
			}
			j, err := m.Prepare(ctx)
			if err != nil || r.prepared || p.calls != 0 {
				t.Fatalf("preparation started serving existing loopback traffic: %v", err)
			}
			if err := m.Activate(ctx, j.TransactionID, false); err == nil || r.prepared || p.calls != 0 {
				t.Fatalf("activation without consent reached the listener: %v", err)
			}
			err = m.Activate(ctx, j.TransactionID, true)
			if !r.prepared || !slices.Equal(r.upstreams, []string{"192.0.2.54:53", "[2001:db8::53]:53"}) {
				t.Fatalf("loopback entered the forwarding pool: %v", r.upstreams)
			}
			if occupied {
				var bind *Error
				if !errors.As(err, &bind) || bind.Code != "DNS_BIND_FAILED" || p.calls != 0 {
					t.Fatalf("occupied listener did not prevent adapter writes: %v", err)
				}
			} else {
				if err != nil {
					t.Fatal(err)
				}
				if err := m.Recover(ctx); err != nil {
					t.Fatal(err)
				}
			}
			if !reflect.DeepEqual(p.adapters, original) || m.Status().RecoveryRequired {
				t.Fatalf("original resolver list and modes were not preserved: %+v", p.adapters)
			}
		})
	}
}

func TestPreparedRecoveryPreservesAnExternalLoopbackChange(t *testing.T) {
	ctx := context.Background()
	m, p, _ := fixture(t)
	p.adapters[0].Servers = []string{"127.0.0.1", "192.0.2.54"}
	j, err := m.Prepare(ctx)
	if err != nil {
		t.Fatal(err)
	}
	p.adapters[0] = j.Applied[0]
	if err := m.Recover(ctx); err != nil {
		t.Fatal(err)
	}
	if p.calls != 0 || !sameDNS(p.adapters[0], j.Applied[0]) {
		t.Fatal("a prepared journal overwrote DNS changed by another actor")
	}
}
