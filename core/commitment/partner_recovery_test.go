package commitment

import (
	"testing"
	"time"
)

func TestPartnerRecovery(t *testing.T) {
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	armed := func() Guard {
		g := Guard{State: Inactive}
		if err := g.ArmPartner(start, "correct horse battery"); err != nil {
			t.Fatal(err)
		}
		if err := g.RequestRecovery(start); err != nil {
			t.Fatal(err)
		}
		return g
	}
	ready := start.Add(7 * 24 * time.Hour)

	g := armed()
	if err := g.ConsumeApproval(ready.Add(-time.Second), TurnOffGuard, 2); err == nil {
		t.Fatal("ended before the wait was over")
	}
	// Asking again, or a wrong passphrase, neither restarts nor ends the wait.
	if err := g.RequestRecovery(start.Add(time.Hour)); err != nil || !g.RecoveryAt.Equal(ready) {
		t.Fatal("deadline moved", err, g.RecoveryAt)
	}
	if ok, err := g.ApprovePartner(start.Add(2*time.Hour), "wrong passphrase!", Uninstall, 2); ok || err != nil || !g.RecoveryAt.Equal(ready) {
		t.Fatal("wrong passphrase changed the wait", ok, err)
	}
	if err := g.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, action := range []Action{Uninstall, DisableAdultFilter, DisableSafeSearch, SwitchToCooldown, SwitchToPartner} {
		if g.ConsumeApproval(ready, action, 2) == nil {
			t.Fatal("recovery allowed", action)
		}
	}
	if err := g.ConsumeApproval(ready, TurnOffGuard, 2); err != nil || !g.RecoveryAt.IsZero() {
		t.Fatal("could not end after the wait", err)
	}

	g = armed()
	if g.ConsumeApproval(ready.Add(24*time.Hour), TurnOffGuard, 2) == nil {
		t.Fatal("window never closes")
	}
	g = armed()
	if err := g.CancelApproval(start.Add(time.Hour)); err != nil || !g.RecoveryAt.IsZero() || !g.Locked() {
		t.Fatal("cancel failed", err)
	}
	if g.ConsumeApproval(ready, TurnOffGuard, 2) == nil {
		t.Fatal("cancelled wait still counted")
	}
	var self Guard
	self.State = Inactive
	if err := self.ArmCooldown(start, 2); err != nil || self.RequestRecovery(start) == nil {
		t.Fatal("recovery is for partner locks only", err)
	}
}
