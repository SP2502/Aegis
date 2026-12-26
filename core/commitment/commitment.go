// Package commitment contains voluntary guard state. The Windows service uses it
// to decide when it may be stopped or removed; see bridge/windows/service.
package commitment

import (
	"fmt"
	"time"
)

type State string

const (
	Inactive        State = "INACTIVE"
	Active          State = "ACTIVE"
	ChangeRequested State = "CHANGE_REQUESTED"
	Cooldown        State = "COOLDOWN"
	Authorized      State = "CHANGE_AUTHORIZED"
	Expired         State = "EXPIRED"
	Recovery        State = "RECOVERY"
)

type Guard struct {
	State          State     `json:"state"`
	Until          time.Time `json:"until"`
	ReadyAt        time.Time `json:"ready_at"`
	LastObserved   time.Time `json:"last_observed"`
	CooldownHours  int       `json:"cooldown_hours,omitempty"`
	PendingAction  Action    `json:"pending_action,omitempty"`
	PendingVersion uint64    `json:"pending_policy_version,omitempty"`
	RequestedAt    time.Time `json:"requested_at,omitzero"`
	PartnerSalt    string    `json:"partner_salt,omitempty"`
	PartnerHash    string    `json:"partner_hash,omitempty"`
	RetryAfter     time.Time `json:"retry_after,omitzero"`
	RecoveryAt     time.Time `json:"recovery_at,omitzero"`
}

func (g Guard) Validate() error {
	if g.PartnerManaged() || !g.RetryAfter.IsZero() || !g.RecoveryAt.IsZero() {
		return g.validatePartner()
	}
	if g.CooldownHours != 0 || g.PendingAction != "" || g.PendingVersion != 0 || !g.RequestedAt.IsZero() {
		return g.validateCooldown()
	}
	switch g.State {
	case Inactive:
	case Active, ChangeRequested, Cooldown, Authorized, Expired, Recovery:
		if g.Until.IsZero() {
			return fmt.Errorf("missing commitment expiry")
		}
	default:
		return fmt.Errorf("invalid guard state")
	}
	if (g.State == ChangeRequested || g.State == Cooldown || g.State == Authorized) && g.ReadyAt.IsZero() {
		return fmt.Errorf("missing cooldown timestamp")
	}
	return nil
}
func (g *Guard) Start(now, until time.Time) error {
	if g.State != Inactive && g.State != Expired {
		return fmt.Errorf("invalid start transition")
	}
	if !until.After(now) {
		return fmt.Errorf("invalid expiry")
	}
	*g = Guard{State: Active, Until: until, LastObserved: now}
	return nil
}
func (g *Guard) Advance(now time.Time) error {
	if now.Before(g.LastObserved) {
		return fmt.Errorf("clock moved backwards; restriction retained")
	}
	g.LastObserved = now
	if g.CooldownHours != 0 || g.PartnerManaged() {
		return nil
	}
	if g.State != Inactive && !now.Before(g.Until) {
		g.State = Expired
	} else if g.State == Cooldown && !now.Before(g.ReadyAt) {
		g.State = Authorized
	}
	return nil
}
func (g *Guard) Request(now time.Time, delay time.Duration) error {
	if g.CooldownHours != 0 || g.PartnerManaged() || g.State != Active || delay <= 0 {
		return fmt.Errorf("invalid change request")
	}
	if err := g.Advance(now); err != nil {
		return err
	}
	if g.State != Active {
		return fmt.Errorf("commitment expired")
	}
	g.State = ChangeRequested
	g.ReadyAt = now.Add(delay)
	return nil
}
func (g *Guard) BeginCooldown() error {
	if g.State != ChangeRequested {
		return fmt.Errorf("invalid cooldown transition")
	}
	g.State = Cooldown
	return nil
}
func (g Guard) Locked() bool {
	return g.PartnerManaged() || g.State == Active || g.State == ChangeRequested || g.State == Cooldown || g.State == Recovery
}

// Recovery requires host authorization; it stays locked until the host completes recovery.
func (g *Guard) Recover(authorized bool) error {
	if !authorized {
		return fmt.Errorf("unauthorized recovery")
	}
	if g.CooldownHours != 0 || g.PartnerManaged() || !g.Locked() {
		return fmt.Errorf("invalid recovery transition")
	}
	g.State = Recovery
	return nil
}
