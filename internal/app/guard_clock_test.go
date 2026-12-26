package app

import (
	"aegis/core/commitment"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestGuardTimeCannotBeSkippedWithTheWindowsClock(t *testing.T) {
	at := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	m := clockMark{Guard: at, Wall: at, Uptime: time.Hour.Milliseconds(), Boot: 7}
	for name, c := range map[string]struct {
		mark clockMark
		wall time.Time
		up   time.Duration
		boot uint32
		want time.Duration
	}{
		"clock moved forward, service restarted": {m, at.Add(48 * time.Hour), time.Hour + time.Minute, 7, time.Minute},
		"PC off overnight":                       {m, at.Add(9 * time.Hour), time.Minute, 8, 9 * time.Hour},
		"clock moved forward, then rebooted":     {clockMark{at, at.Add(48 * time.Hour), 5, 7}, at.Add(48*time.Hour + time.Minute), time.Second, 8, time.Minute},
		"clock moved back, then rebooted":        {m, at.Add(-time.Hour), time.Second, 8, 0},
	} {
		if got := continueGuardTime(c.mark, c.wall, c.up, c.boot).Sub(at); got != c.want {
			t.Errorf("%s: credited %v, want %v", name, got, c.want)
		}
	}
}

func TestGuardClockIsSavedAndNeverGuessedForward(t *testing.T) {
	path := filepath.Join(t.TempDir(), "guard_clock.json")
	seen := time.Now().UTC().Add(-time.Hour)
	h := &Host{}
	h.config.Commitment.State = commitment.Inactive
	if err := h.config.Commitment.ArmCooldown(seen, 2); err != nil {
		t.Fatal(err)
	}
	clock := h.openGuardClock(path)
	if time.Since(clock()).Abs() > time.Minute || h.guardMark() != nil {
		t.Fatal("first start", clock())
	}
	if again := h.openGuardClock(path)(); again.Sub(clock()).Abs() > time.Minute {
		t.Fatal("restart", again)
	}
	if err := os.WriteFile(path, []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	if got := h.openGuardClock(path)(); got.Sub(seen).Abs() > time.Minute {
		t.Fatal("damaged clock gave away waiting time", got)
	}
	h.config.Commitment = commitment.Guard{State: commitment.Inactive}
	if got := h.openGuardClock(path)(); time.Since(got).Abs() > time.Minute {
		t.Fatal("unlocked", got)
	}
}
