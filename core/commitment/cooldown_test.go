package commitment

import (
	"testing"
	"time"
)

func TestSelfManagedCooldownAuthorizesOnlyMatchingChange(t *testing.T) {
	start := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	g := Guard{State: Inactive}
	if err := g.ArmCooldown(start, 2); err != nil || !g.Locked() {
		t.Fatalf("expected armed guard, got %v, %v", g, err)
	}
	if err := g.RequestCooldown(start, Uninstall, 8); err != nil {
		t.Fatal(err)
	}
	ready := start.Add(2 * time.Hour)
	if err := g.RequestCooldown(start.Add(time.Hour), Uninstall, 8); err != nil || !g.ReadyAt.Equal(ready) {
		t.Fatalf("repeat changed deadline: %v, %v", g.ReadyAt, err)
	}
	if err := g.RequestCooldown(start.Add(time.Hour), DisableAdultFilter, 8); err == nil {
		t.Fatal("different action replaced the request")
	}
	if err := g.ConsumeCooldown(ready.Add(-time.Second), Uninstall, 8); err == nil {
		t.Fatal("accepted before deadline")
	}
	if err := g.Advance(ready); err != nil || !g.Locked() {
		t.Fatalf("elapsed time released the guard: %v, %v", g, err)
	}
	if err := g.ConsumeCooldown(ready.Add(-time.Second), Uninstall, 8); err == nil {
		t.Fatal("accepted after a clock rollback")
	}
	if err := g.ConsumeCooldown(ready, DisableAdultFilter, 8); err == nil {
		t.Fatal("approved a different action")
	}
	if err := g.ConsumeCooldown(ready, Uninstall, 9); err == nil {
		t.Fatal("approved a different policy version")
	}
	if err := g.ConsumeCooldown(ready, Uninstall, 8); err != nil || !g.Locked() {
		t.Fatalf("matching action did not consume exactly one approval: %v, %v", g, err)
	}
	if err := g.ConsumeCooldown(ready, Uninstall, 8); err == nil {
		t.Fatal("reused spent approval")
	}
}

func TestSelfManagedCooldownExpiryCancellationAndValidation(t *testing.T) {
	start := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	g := Guard{State: Inactive}
	if err := g.ArmCooldown(start, 0); err == nil {
		t.Fatal("accepted an unsupported duration")
	}
	if err := g.ArmCooldown(start, 12); err != nil {
		t.Fatal(err)
	}
	if err := g.RequestCooldown(start, DisableAdultFilter, 8); err != nil {
		t.Fatal(err)
	}
	corrupt := g
	corrupt.ReadyAt = start
	if err := corrupt.Validate(); err == nil {
		t.Fatal("accepted an inconsistent persisted deadline")
	}
	expired := g.ReadyAt.Add(approvalWindow)
	if err := g.ConsumeCooldown(expired, DisableAdultFilter, 8); err == nil {
		t.Fatal("accepted expired approval")
	}
	if err := g.RequestCooldown(expired, DisableAdultFilter, 8); err != nil ||
		!g.ReadyAt.Equal(expired.Add(12*time.Hour)) {
		t.Fatalf("expected a new full wait, got %v, %v", g.ReadyAt, err)
	}
	if err := g.CancelCooldown(expired); err != nil || g.State != Active || !g.Locked() {
		t.Fatalf("cancellation changed the armed policy: %v, %v", g, err)
	}
}
