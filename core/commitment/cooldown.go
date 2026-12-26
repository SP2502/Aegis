package commitment

import (
	"fmt"
	"time"
)

type Action string

const (
	Uninstall          Action = "UNINSTALL"
	DisableAdultFilter Action = "DISABLE_ADULT_FILTER"
	DisableSafeSearch  Action = "DISABLE_SAFESEARCH"
	SwitchToCooldown   Action = "SWITCH_TO_COOLDOWN"
	SwitchToPartner    Action = "SWITCH_TO_PARTNER"
	TurnOffGuard       Action = "TURN_OFF_GUARD"

	approvalWindow = 30 * time.Minute
)

func (a Action) Valid() bool {
	switch a {
	case Uninstall, DisableAdultFilter, DisableSafeSearch, SwitchToCooldown, SwitchToPartner, TurnOffGuard:
		return true
	default:
		return false
	}
}

func validCooldownHours(hours int) bool {
	return hours == 2 || hours == 12 || hours == 24 || hours == 72
}

func (g Guard) validateCooldown() error {
	if !validCooldownHours(g.CooldownHours) || g.LastObserved.IsZero() || !g.Until.IsZero() {
		return fmt.Errorf("invalid self-managed cooldown policy")
	}
	switch g.State {
	case Active:
		if g.PendingAction == "" && g.PendingVersion == 0 && g.RequestedAt.IsZero() && g.ReadyAt.IsZero() {
			return nil
		}
	case Cooldown:
		delay := time.Duration(g.CooldownHours) * time.Hour
		if g.PendingAction.Valid() && g.PendingVersion > 0 && !g.RequestedAt.IsZero() &&
			!g.LastObserved.Before(g.RequestedAt) && g.ReadyAt.Equal(g.RequestedAt.Add(delay)) {
			return nil
		}
	}
	return fmt.Errorf("invalid self-managed cooldown request")
}

// ArmCooldown opts into an ongoing guard with a fixed delay for each request.
func (g *Guard) ArmCooldown(now time.Time, hours int) error {
	if g.State != Inactive && g.State != Expired {
		return fmt.Errorf("invalid arming transition")
	}
	if now.IsZero() || !validCooldownHours(hours) {
		return fmt.Errorf("invalid cooldown time or duration")
	}
	*g = Guard{State: Active, LastObserved: now.UTC(), CooldownHours: hours}
	return nil
}

// RequestCooldown starts a wait for one action and policy version. Repeating an
// unexpired request preserves its deadline.
func (g *Guard) RequestCooldown(now time.Time, action Action, version uint64) error {
	if err := g.validateCooldown(); err != nil {
		return err
	}
	if !action.Valid() || version == 0 {
		return fmt.Errorf("unsupported cooldown action or policy version")
	}
	now = now.UTC()
	if now.Before(g.LastObserved) {
		return fmt.Errorf("clock moved backwards; restriction retained")
	}
	if g.State == Cooldown && now.Before(g.ReadyAt.Add(approvalWindow)) {
		if g.PendingAction != action || g.PendingVersion != version {
			return fmt.Errorf("another cooldown request is pending")
		}
		g.LastObserved = now
		return nil
	}
	g.State = Cooldown
	g.LastObserved = now
	g.RequestedAt = now
	g.ReadyAt = now.Add(time.Duration(g.CooldownHours) * time.Hour)
	g.PendingAction = action
	g.PendingVersion = version
	return nil
}

// CancelCooldown discards a pending request while keeping the guard armed.
func (g *Guard) CancelCooldown(now time.Time) error {
	if err := g.validateCooldown(); err != nil {
		return err
	}
	if g.State != Cooldown || now.Before(g.LastObserved) {
		return fmt.Errorf("cannot cancel cooldown in the current state")
	}
	*g = Guard{State: Active, LastObserved: now.UTC(), CooldownHours: g.CooldownHours}
	return nil
}

// ConsumeCooldown spends the elapsed wait only for the matching action and
// policy version. A host must commit consumption and the authorized change
// together, or persist consumption before performing an external operation.
func (g *Guard) ConsumeCooldown(now time.Time, action Action, version uint64) error {
	if err := g.validateCooldown(); err != nil {
		return err
	}
	if g.State != Cooldown || g.PendingAction != action || g.PendingVersion != version {
		return fmt.Errorf("matching cooldown request required")
	}
	now = now.UTC()
	if now.Before(g.LastObserved) || now.Before(g.ReadyAt) {
		return fmt.Errorf("cooldown is not ready")
	}
	if !now.Before(g.ReadyAt.Add(approvalWindow)) {
		return fmt.Errorf("cooldown approval expired")
	}
	*g = Guard{State: Active, LastObserved: now, CooldownHours: g.CooldownHours}
	return nil
}
