package networking

import (
	"context"
	"errors"
	"net/netip"
	"slices"
	"time"
)

// driftCheck bounds how long an outside DNS change can last while insisted.
const driftCheck = 5 * time.Second

// Insist installs a callback that reports whether a voluntary lock is active,
// and the configured fallback DNS server. Arming the lock is the consent to
// keep filtering on every network until it ends, so while it is active a
// different network or an outside DNS change does not end filtering. Call it
// before Resume.
func (m *Manager) Insist(active func() (upstream string, locked bool)) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.insist = active
}

func (m *Manager) insisted() (string, bool) {
	if m.insist == nil {
		return "", false
	}
	return m.insist()
}

// profileClearer removes a DNS server saved for the connected Wi-Fi network.
type profileClearer interface {
	ClearProfileDNS(context.Context, Adapter) error
}

// discoverLocked lists the adapters. A lock covers every adapter whose settings
// Aegis can read and give back, including virtual ones: otherwise a DNS server
// typed into one of them would end filtering.
func (m *Manager) discoverLocked(ctx context.Context) ([]Adapter, error) {
	adapters, err := m.platform.Discover(ctx)
	if _, locked := m.insisted(); err != nil || !locked {
		return adapters, err
	}
	if p, ok := m.platform.(profileClearer); ok {
		cleared := false
		for _, a := range adapters {
			if a.Active && a.claimable && a.profileDNS {
				if err = p.ClearProfileDNS(ctx, a); err != nil {
					return nil, err
				}
				cleared = true
			}
		}
		if cleared {
			if adapters, err = m.platform.Discover(ctx); err != nil {
				return nil, err
			}
		}
	}
	for i := range adapters {
		if a := &adapters[i]; a.claimable && !a.Supported && !a.profileDNS {
			a.Supported, a.Reason = true, ""
		}
	}
	return adapters, nil
}

// candidatesLocked is attachmentCandidates, except that a lock may use the
// configured server when the adapters do not agree on one that can be used.
// A network that has not supplied any DNS server yet is still waited for.
func (m *Manager) candidatesLocked(adapters []Adapter) ([]Adapter, []string, error) {
	originals, pool, err := attachmentCandidates(adapters)
	var reason *Error
	if err == nil || originals == nil || !errors.As(err, &reason) || reason.Code != "NETWORK_CONFLICT" {
		return originals, pool, err
	}
	upstream, locked := m.insisted()
	address, invalid := netip.ParseAddrPort(upstream)
	if !locked || invalid != nil || address.Port() != 53 || address.Addr().IsLoopback() {
		return originals, pool, err
	}
	return originals, []string{address.String()}, nil
}

// RecoverUntilResumed restores a broken network without spending the consent to
// filter, so an emergency repair cannot be used to turn a lock off.
func (m *Manager) RecoverUntilResumed(ctx context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	err := errors.Join(m.releaseTunnelLocked(ctx), m.restoreLocked(ctx))
	m.backoffLocked()
	if err == nil && m.journal != nil && m.journal.ResumeOnRestart {
		m.status.State, m.status.ReasonCode = "DEGRADED", "DNS_RESUME_PENDING"
		m.publish()
	}
	return err
}

// ResumeAuthorized reports whether a failed restoration will be retried.
func (m *Manager) ResumeAuthorized() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.journal != nil && m.journal.ResumeOnRestart
}

// settleLocked brings a previous attachment to INACTIVE so it can be resumed.
func (m *Manager) settleLocked(ctx context.Context) error {
	switch m.journal.Phase {
	case "ACTIVE":
		if _, locked := m.insisted(); !locked || time.Since(m.driftAt) < driftCheck {
			return nil
		}
		m.driftAt = time.Now()
		adapters, err := m.discoverLocked(ctx)
		if err != nil {
			return err
		}
		changed := false
		for _, applied := range m.journal.Applied {
			current, ok := find(adapters, key(applied))
			// Interface changes have their own monitor; this finds someone
			// typing another server into Windows settings.
			changed = changed || ok && !current.modeUnknown && !ownsDNS(current, applied)
		}
		for _, a := range adapters {
			_, applied := find(m.journal.Applied, key(a))
			changed = changed || !applied && a.participatesInDNS() && a.Supported && len(a.Servers) > 0
		}
		if !changed {
			return nil
		}
		return m.restoreLocked(ctx)
	case "RESTORING", "CONFLICT":
		if err := m.restoreLocked(ctx); err != nil {
			m.backoffLocked()
			return err
		}
	}
	return m.returnLostLocked(ctx)
}

// returnLostLocked finishes restoring an adapter that was unplugged or disabled
// while it carried Aegis DNS, once Windows lists it again.
func (m *Manager) returnLostLocked(ctx context.Context) error {
	if len(m.journal.Lost) == 0 {
		return nil
	}
	adapters, err := m.platform.Discover(ctx)
	if err != nil {
		return err
	}
	var remain []Adapter
	for _, original := range m.journal.Lost {
		current, ok := find(adapters, key(original))
		if !ok || current.modeUnknown {
			remain = append(remain, original)
			continue
		}
		if !ownsDNS(current, loopback(original)) {
			continue // Already changed by someone else.
		}
		original.Index = current.Index
		if err = m.platform.Apply(ctx, original); err != nil {
			remain = append(remain, original)
		}
	}
	if len(remain) == len(m.journal.Lost) {
		return nil
	}
	previous := m.journal.Lost
	m.journal.Lost = remain
	if err = m.save(); err != nil {
		m.journal.Lost = previous
	}
	return err
}

func loopback(a Adapter) Adapter {
	a.Mode, a.Servers = "STATIC", []string{"127.0.0.1"}
	if a.Family == "IPv6" {
		a.Servers = []string{"::1"}
	}
	return a
}

func (j *Journal) lose(a Adapter) {
	j.Lost = slices.DeleteFunc(j.Lost, func(b Adapter) bool { return key(a) == key(b) })
	j.Lost = append(j.Lost, a)
}
