package app

import (
	"aegis/internal/config"
	"context"
	"path/filepath"
	"testing"
	"time"
)

func TestGuardClockFollowsElapsedTimeOnly(t *testing.T) {
	wall := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	var elapsed time.Duration
	now := guardClockFrom(wall, func() time.Duration { return elapsed })
	elapsed = time.Hour
	if got := now(); !got.Equal(wall.Add(time.Hour)) {
		t.Fatal(got)
	}
	if real := newGuardClock()(); real != real.Round(0) || time.Since(real).Abs() > time.Minute {
		t.Fatal(real)
	}
}

func TestStopIsAllowedOnlyUnlockedOrAfterAuthorizedRemoval(t *testing.T) {
	store := config.NewStore(filepath.Join(t.TempDir(), "config.json"))
	c := config.Default()
	c.DNS.Upstream = "127.0.0.1:1053"
	if err := store.InitConfig(c); err != nil {
		t.Fatal(err)
	}
	h, err := NewManaged(store.Path, nil)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	defer h.Stop(ctx)
	now := time.Now().UTC()
	h.guardClock = func() time.Time { return now }

	if !h.StopAllowed() {
		t.Fatal("an unlocked service must accept stop")
	}
	version, err := h.ArmCooldown(ctx, 1, 2)
	if err != nil {
		t.Fatal(err)
	}
	if h.StopAllowed() {
		t.Fatal("a locked service accepted stop")
	}
	if _, err = h.AuthorizeServiceUninstall(ctx, version); err == nil || h.StopAllowed() {
		t.Fatal("removal allowed without a finished cooldown", err)
	}
	version, err = h.RequestCooldown(ctx, version, "UNINSTALL")
	if err != nil {
		t.Fatal(err)
	}
	now = now.Add(2*time.Hour + time.Second)
	if _, err = h.AuthorizeServiceUninstall(ctx, version); err != nil {
		t.Fatal(err)
	}
	if !h.StopAllowed() {
		t.Fatal("authorized removal cannot stop the service")
	}
	now = now.Add(removalStopWindow)
	if h.StopAllowed() {
		t.Fatal("removal authorization did not expire")
	}
}
