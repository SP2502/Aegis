package commitment

import (
	"encoding/json"
	"testing"
	"time"
)

func TestTransitionsAndPersistence(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	g := Guard{State: Inactive}
	if g.BeginCooldown() == nil {
		t.Fatal("invalid transition")
	}
	if e := g.Start(now, now.Add(time.Hour)); e != nil {
		t.Fatal(e)
	}
	if !g.Locked() {
		t.Fatal("not locked")
	}
	if g.Request(now, 0) == nil {
		t.Fatal("zero delay")
	}
	if e := g.Request(now, time.Minute); e != nil {
		t.Fatal(e)
	}
	if e := g.BeginCooldown(); e != nil {
		t.Fatal(e)
	}
	b, _ := json.Marshal(g)
	var restored Guard
	if e := json.Unmarshal(b, &restored); e != nil {
		t.Fatal(e)
	}
	if e := restored.Validate(); e != nil {
		t.Fatal(e)
	}
	if e := restored.Advance(now.Add(-time.Second)); e == nil || !restored.Locked() {
		t.Fatal("clock rollback allowed")
	}
	if e := restored.Advance(now.Add(time.Minute)); e != nil {
		t.Fatal(e)
	}
	if restored.State != Authorized || restored.Locked() {
		t.Fatal(restored)
	}
	restored.Advance(now.Add(2 * time.Hour))
	if restored.State != Expired {
		t.Fatal(restored)
	}
}
func TestRecoveryRequiresAuthority(t *testing.T) {
	g := Guard{State: Active, Until: time.Now().Add(time.Hour)}
	if g.Recover(false) == nil {
		t.Fatal("unauthorized")
	}
	if e := g.Recover(true); e != nil {
		t.Fatal(e)
	}
	if !g.Locked() {
		t.Fatal("recovery unlocked")
	}
}
