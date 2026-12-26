package app

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"time"
)

// clockMark ties guard time to the Windows clock and to time since boot. Both
// only matter for the difference to a later reading.
type clockMark struct {
	Guard  time.Time `json:"guard"`
	Wall   time.Time `json:"wall"`
	Uptime int64     `json:"uptime_ms"`
	Boot   uint32    `json:"boot"`
}

// continueGuardTime returns guard time after a restart. Within one boot only
// real elapsed time counts. Across a reboot the clock must be trusted, but only
// for its change since the last mark, which already includes any earlier jump.
func continueGuardTime(m clockMark, wall time.Time, up time.Duration, boot uint32) time.Time {
	elapsed := wall.Sub(m.Wall)
	if boot != 0 && boot == m.Boot && up.Milliseconds() >= m.Uptime {
		elapsed = up - time.Duration(m.Uptime)*time.Millisecond
	}
	return m.Guard.Add(max(elapsed, 0))
}

func readClockMark(path string) (clockMark, error) {
	var m clockMark
	f, err := os.Open(path)
	if err != nil {
		return m, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, 4<<10))
	if err != nil {
		return m, err
	}
	if err = json.Unmarshal(b, &m); err == nil && (m.Guard.IsZero() || m.Wall.IsZero() || m.Uptime < 0) {
		err = errors.New("invalid guard clock")
	}
	return m, err
}

// openGuardClock runs before the host starts, so it reads the config directly.
func (h *Host) openGuardClock(path string) func() time.Time {
	guard := h.config.Commitment
	base := time.Now().Round(0)
	if guard.Locked() {
		m, err := readClockMark(path)
		switch {
		case err == nil:
			base = continueGuardTime(m, base, uptime(), bootID())
		case !errors.Is(err, os.ErrNotExist):
			// Unreadable time never shortens a wait; it continues from here.
			base = guard.LastObserved
		}
		if base.Before(guard.LastObserved) {
			base = guard.LastObserved
		}
	}
	start := uptime()
	clock := guardClockFrom(base, func() time.Duration { return uptime() - start })
	h.guardMark = func() error {
		b, err := json.Marshal(clockMark{clock().UTC(), time.Now().Round(0).UTC(), uptime().Milliseconds(), bootID()})
		if err != nil {
			return err
		}
		f, err := os.CreateTemp(filepath.Dir(path), ".guard-clock-*")
		if err != nil {
			return err
		}
		_, err = f.Write(b)
		err = errors.Join(err, f.Sync(), f.Close())
		if err == nil {
			err = os.Rename(f.Name(), path)
		}
		if err != nil {
			os.Remove(f.Name())
		}
		return err
	}
	return clock
}

// keepGuardClock records the clock every minute while locked, and at once when
// the Windows clock is changed, so a reboot cannot turn that into waiting time.
func (h *Host) keepGuardClock(ctx context.Context) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	var saved time.Time
	var skew time.Duration
	for {
		if h.Configuration().Commitment.Locked() {
			now := h.GuardTime()
			s := time.Until(now)
			if saved.IsZero() || now.Sub(saved) >= time.Minute || (s-skew).Abs() > 2*time.Second {
				if h.guardMark() == nil {
					saved, skew = now, s
				}
			}
		} else {
			saved = time.Time{}
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
