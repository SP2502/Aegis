package networking

import (
	"context"
	"errors"
	"time"
)

// Resume runs during service startup and again from KeepResumed. Only a
// previous verified activation with resume consent can authorize it.
func (m *Manager) Resume(ctx context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if decided, err := m.resumeTunnelLocked(ctx); decided {
		return err
	}
	if m.journal == nil || !m.journal.ResumeOnRestart || time.Now().Before(m.retryAfter) {
		return nil
	}
	if err := m.settleLocked(ctx); err != nil || m.journal.Phase != "INACTIVE" {
		return err
	}
	previous := m.journal
	j, err := m.prepareLocked(ctx, previous)
	if err == nil {
		err = m.activateLocked(ctx, j.TransactionID, true)
		if err != nil && m.journal.Phase == "PREPARED" {
			cleanup, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			err = errors.Join(err, m.restoreLocked(cleanup))
		}
	}
	if err == nil {
		return nil
	}
	if m.journal == nil {
		m.journal = previous
	} else if m.journal != previous {
		m.backoffLocked()
		// A failed attempt must not spend the consent to try again.
		if m.journal.Phase == "INACTIVE" && !m.status.RecoveryRequired {
			m.journal.ResumeOnRestart = true
			if e := m.save(); e != nil {
				m.journal.ResumeOnRestart = false
				err = errors.Join(err, e)
			}
		}
	}
	if !m.status.RecoveryRequired {
		m.status.State = "DEGRADED"
		m.status.Verified = false
		m.status.ReasonCode = resumeReason(err)
		m.publish()
	}
	return err
}

func resumeReason(err error) string {
	var networkErr *Error
	if errors.As(err, &networkErr) {
		switch networkErr.Code {
		case "DNS_RESUME_NETWORK_CHANGED":
			return networkErr.Code
		case "NETWORK_UNAVAILABLE":
			return "DNS_RESUME_WAITING_FOR_NETWORK"
		case "NETWORK_CONFLICT":
			// A VPN, an unsupported adapter or disagreeing DNS lists.
			return "DNS_RESUME_NETWORK_CONFLICT"
		case "ENFORCEMENT_FAILED", "DNS_LISTENER_VERIFICATION_FAILED":
			// The filter runs, but the network's DNS server does not answer it.
			return "DNS_RESUME_UPSTREAM_UNREACHABLE"
		case "DNS_BIND_FAILED":
			return "DNS_RESUME_BIND_FAILED"
		}
	}
	return "DNS_RESUME_FAILED"
}

// backoffLocked waits 15s after the first failure, doubling to 2 minutes, since
// every wait is time without filtering.
func (m *Manager) backoffLocked() {
	m.failures = min(m.failures+1, 4)
	m.retryAfter = time.Now().Add(min(15*time.Second<<(m.failures-1), 2*time.Minute))
}

// KeepResumed retries an authorized reattachment until ctx ends. An attempt on
// an unsuitable network stops before any adapter write. changed receives each
// new status reason. The caller must wait for it to return before stopping.
func (m *Manager) KeepResumed(ctx context.Context, every time.Duration, changed func(Status)) {
	last := m.Status().ReasonCode
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		attempt, done := context.WithTimeout(ctx, 100*time.Second)
		m.Resume(attempt)
		done()
		if s := m.Status(); s.ReasonCode != last {
			last = s.ReasonCode
			changed(s)
		}
	}
}

func matchesPreviousNetwork(previous *Journal, adapters []Adapter, upstream string) bool {
	if len(previous.Originals) != len(adapters) || previous.Upstream != upstream {
		return false
	}
	seen := make(map[string]bool, len(adapters))
	for _, adapter := range adapters {
		id := key(adapter)
		original, ok := find(previous.Originals, id)
		if seen[id] || !ok || !sameDNS(adapter, original) {
			return false
		}
		seen[id] = true
	}
	return true
}
