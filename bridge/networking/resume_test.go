package networking

import (
	"context"
	"reflect"
	"slices"
	"testing"
	"time"
)

func TestResumeAfterRestartUsesOnlyAuthorizedNetwork(t *testing.T) {
	for _, name := range []string{"clean", "crash", "recreated Wi-Fi Direct", "Wi-Fi Direct acquired DNS", "changed resolver", "new adapter", "explicit recovery", "no opt-in"} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			m, platform, _ := fixture(t)
			if name == "recreated Wi-Fi Direct" || name == "Wi-Fi Direct acquired DNS" {
				platform.adapters = append(platform.adapters, Adapter{
					ID: "wifi-direct-old", Index: 20, Family: "IPv6", Mode: "AUTOMATIC",
					Active: true, dnsInert: true, Servers: []string{"fec0:0:0:ffff::1"},
				})
			}
			j, err := m.Prepare(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if err := m.ActivateWithResume(ctx, j.TransactionID, true, name != "no opt-in"); err != nil {
				t.Fatal(err)
			}
			switch name {
			case "crash":
				// The previous process ended while Windows still used loopback.
			case "explicit recovery":
				if err := m.Recover(ctx); err != nil {
					t.Fatal(err)
				}
			default:
				if err := m.RestoreForRestart(ctx); err != nil {
					t.Fatal(err)
				}
				if err := m.RecoverActive(ctx, j.TransactionID); err != nil {
					t.Fatal(err)
				}
			}
			startup, err := New(m.dir, platform, nil)
			if err != nil {
				t.Fatal(err)
			}
			if err := startup.RestoreForRestart(ctx); err != nil {
				t.Fatal(err)
			}
			switch name {
			case "clean":
				// Windows can reassign interface indices while keeping the GUID.
				for i := range platform.adapters {
					platform.adapters[i].Index = 12
				}
			case "changed resolver":
				platform.adapters[0].Servers = []string{"192.0.2.54"}
			case "new adapter":
				another := platform.adapters[0]
				another.ID = "adapter-b"
				another.Index = 5
				platform.adapters = append(platform.adapters, another)
			case "recreated Wi-Fi Direct", "Wi-Fi Direct acquired DNS":
				virtual := &platform.adapters[2]
				virtual.ID = "wifi-direct-new"
				virtual.Index = 21
				if name == "Wi-Fi Direct acquired DNS" {
					virtual.dnsInert = false
					virtual.Servers = []string{"2001:db8::53"}
				}
			}
			beforeResume, err := platform.Discover(ctx)
			if err != nil {
				t.Fatal(err)
			}
			resumed, err := New(m.dir, platform, &fakeResolver{})
			if err != nil {
				t.Fatal(err)
			}
			callsBefore := platform.calls
			err = resumed.Resume(ctx)
			status := resumed.Status()
			switch name {
			case "clean", "crash", "recreated Wi-Fi Direct":
				if err != nil || !status.Verified || status.SystemWideEnforced || platform.calls <= callsBefore {
					t.Fatalf("approved network did not resume: %+v, %v", status, err)
				}
				if err := resumed.Recover(ctx); err != nil {
					t.Fatal(err)
				}
				afterRecovery, err := platform.Discover(ctx)
				if err != nil || !reflect.DeepEqual(beforeResume, afterRecovery) || resumed.Status().RecoveryRequired {
					t.Fatalf("DNS settings did not return to their pre-resume state: %+v, %v", afterRecovery, err)
				}
			case "Wi-Fi Direct acquired DNS":
				if err == nil || err.Error() != "NETWORK_CONFLICT" || status.State != "DEGRADED" ||
					status.Verified || status.SystemDNSConfigured || platform.calls != callsBefore {
					t.Fatalf("competing DNS path did not block resume before writes: %+v, %v", status, err)
				}
			case "changed resolver", "new adapter":
				if err == nil || status.State != "DEGRADED" || status.Verified ||
					status.ReasonCode != "DNS_RESUME_NETWORK_CHANGED" || platform.calls != callsBefore {
					t.Fatalf("changed network was altered or reported as protected: %+v, %v", status, err)
				}
			default:
				if err != nil || status.Verified || platform.calls != callsBefore {
					t.Fatalf("network resumed without permission: %+v, %v", status, err)
				}
			}
		})
	}
}

func attachedFixture(t *testing.T) (*Manager, *fakePlatform, Journal) {
	t.Helper()
	m, platform, _ := fixture(t)
	j, err := m.Prepare(context.Background())
	if err == nil {
		err = m.ActivateWithResume(context.Background(), j.TransactionID, true, true)
	}
	if err != nil {
		t.Fatal(err)
	}
	return m, platform, j
}

func TestVPNPausesFilteringAndReattachesAfterwards(t *testing.T) {
	ctx := context.Background()
	m, platform, j := attachedFixture(t)
	physical := len(platform.adapters)
	platform.adapters = append(platform.adapters, Adapter{
		ID: "vpn", Index: 50, Family: "IPv4", Mode: "STATIC", Active: true, Servers: []string{"10.2.0.1"},
	})
	if err := m.RecoverActive(ctx, j.TransactionID); err != nil {
		t.Fatal(err)
	}
	if s := m.Status(); s.SystemDNSConfigured || s.RecoveryRequired || s.ReasonCode != "DNS_RESUME_PENDING" {
		t.Fatalf("VPN did not release the adapters: %+v", s)
	}
	m.retryAfter = time.Time{}
	writes := platform.calls
	if m.Resume(ctx) == nil || platform.calls != writes || m.Status().ReasonCode != "DNS_RESUME_NETWORK_CONFLICT" {
		t.Fatalf("attached or wrote while the VPN was up: %+v", m.Status())
	}
	if !m.retryAfter.IsZero() {
		t.Fatal("a check that wrote nothing delayed reattachment")
	}
	platform.adapters = platform.adapters[:physical]
	if err := m.Resume(ctx); err != nil || !m.Status().Verified {
		t.Fatalf("did not reattach after the VPN closed: %+v, %v", m.Status(), err)
	}
}

func TestFailedResumeKeepsConsentAndBacksOff(t *testing.T) {
	ctx := context.Background()
	m, platform, _ := attachedFixture(t)
	if err := m.RestoreForRestart(ctx); err != nil {
		t.Fatal(err)
	}
	platform.failApply = platform.calls + 1
	if m.Resume(ctx) == nil || m.Status().RecoveryRequired {
		t.Fatalf("expected a clean failure: %+v", m.Status())
	}
	saved, err := New(m.dir, platform, &fakeResolver{})
	if err != nil || !saved.journal.ResumeOnRestart {
		t.Fatalf("failed attempt spent the resume consent: %v", err)
	}
	writes := platform.calls
	if err := m.Resume(ctx); err != nil || platform.calls != writes {
		t.Fatalf("retried without waiting: %v", err)
	}
	m.retryAfter = time.Time{}
	if err := m.Resume(ctx); err != nil || !m.Status().Verified {
		t.Fatalf("retry did not reattach: %+v, %v", m.Status(), err)
	}
}

func TestKeepResumedReattachesAndStops(t *testing.T) {
	m, _, _ := attachedFixture(t)
	if err := m.RestoreForRestart(context.Background()); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	done := make(chan struct{})
	var seen Status
	go func() {
		defer close(done)
		m.KeepResumed(ctx, time.Millisecond, func(s Status) { seen = s; cancel() })
	}()
	<-done
	if !seen.Verified || !m.Status().Verified {
		t.Fatalf("loop did not reattach: %+v", m.Status())
	}
}

func TestDisconnectedAdapterIsRestoredAndReattached(t *testing.T) {
	ctx := context.Background()
	for _, crash := range []bool{false, true} {
		m, platform, j := attachedFixture(t)
		for i := range platform.adapters {
			platform.adapters[i].Active = false
		}
		if crash {
			// Power was lost while attached, and Windows starts without Wi-Fi.
			next, err := New(m.dir, platform, &fakeResolver{})
			if err != nil {
				t.Fatal(err)
			}
			if err := next.RestoreForRestart(ctx); err != nil {
				t.Fatalf("service could not start while disconnected: %v", err)
			}
			m = next
		} else if err := m.RecoverActive(ctx, j.TransactionID); err != nil {
			t.Fatal(err)
		}
		if s := m.Status(); s.RecoveryRequired || s.SystemDNSConfigured {
			t.Fatalf("losing the network asked for repair: %+v", s)
		}
		for _, a := range platform.adapters {
			if slices.Contains(a.Servers, "127.0.0.1") || slices.Contains(a.Servers, "::1") {
				t.Fatalf("disconnected adapter kept Aegis DNS: %+v", a)
			}
		}
		// The fake platform copies the written adapter, including Active.
		for i := range platform.adapters {
			platform.adapters[i].Active = false
		}
		m.retryAfter = time.Time{}
		writes := platform.calls
		if m.Resume(ctx) == nil || platform.calls != writes || m.Status().ReasonCode != "DNS_RESUME_WAITING_FOR_NETWORK" {
			t.Fatalf("offline state misreported: %+v", m.Status())
		}
		for i := range platform.adapters {
			platform.adapters[i].Active = true
		}
		if err := m.Resume(ctx); err != nil || !m.Status().Verified {
			t.Fatalf("did not reattach when the network returned: %+v, %v", m.Status(), err)
		}
	}
}
