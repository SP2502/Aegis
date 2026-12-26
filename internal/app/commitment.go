package app

import (
	"aegis/core/commitment"
	"aegis/core/policy"
	"aegis/core/safesearch"
	"aegis/internal/config"
	"context"
	"fmt"
	"slices"
	"strings"
	"time"
)

func (h *Host) CommitmentSnapshot() (commitment.Guard, uint64) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.config.Commitment, h.config.PolicyVersion
}

func (h *Host) ArmCooldown(ctx context.Context, version uint64, hours int) (uint64, error) {
	return h.mutate(ctx, version, func(next *config.Config) error {
		if next.Commitment.Locked() || !next.CategorySettings().Adult {
			return ErrLocked
		}
		return next.Commitment.ArmCooldown(h.GuardTime(), hours)
	})
}

func (h *Host) ArmPartner(ctx context.Context, version uint64, secret string) (uint64, error) {
	return h.mutate(ctx, version, func(next *config.Config) error {
		if next.Commitment.Locked() || !next.CategorySettings().Adult {
			return ErrLocked
		}
		return next.Commitment.ArmPartner(h.GuardTime(), secret)
	})
}

// ChangeGuardMode commits the new policy and consumes its matching approval
// together. An invalid replacement leaves the current lock and approval intact.
func (h *Host) ChangeGuardMode(ctx context.Context, version uint64, action commitment.Action, hours int, secret string) (uint64, error) {
	return h.mutate(ctx, version, func(next *config.Config) error {
		now := h.GuardTime()
		approved := next.Commitment
		if err := approved.ConsumeApproval(now, action, version); err != nil {
			return fmt.Errorf("%w: %v", ErrLocked, err)
		}
		replacement := commitment.Guard{State: commitment.Inactive}
		switch action {
		case commitment.SwitchToCooldown:
			if !next.CategorySettings().Adult {
				return ErrLocked
			}
			if err := replacement.ArmCooldown(now, hours); err != nil {
				return err
			}
		case commitment.SwitchToPartner:
			if !next.CategorySettings().Adult {
				return ErrLocked
			}
			if err := replacement.ArmPartner(now, secret); err != nil {
				return err
			}
		case commitment.TurnOffGuard:
		default:
			return fmt.Errorf("unsupported commitment mode change")
		}
		next.Commitment = replacement
		return nil
	})
}

func (h *Host) ApprovePartner(ctx context.Context, version uint64, action commitment.Action, secret string) (uint64, error) {
	approved := false
	committed, err := h.mutate(ctx, version, func(next *config.Config) error {
		if action == commitment.DisableAdultFilter && !next.CategorySettings().Adult {
			return fmt.Errorf("adult category is already disabled")
		}
		if action == commitment.DisableSafeSearch && !next.SafeSearch.Enabled {
			return fmt.Errorf("SafeSearch is already disabled")
		}
		var err error
		approved, err = next.Commitment.ApprovePartner(h.GuardTime(), secret, action, version+1)
		if err != nil {
			return fmt.Errorf("%w: %v", ErrLocked, err)
		}
		return nil
	})
	if err != nil {
		return committed, err
	}
	if !approved {
		return committed, ErrLocked
	}
	return committed, nil
}

func (h *Host) RequestCooldown(ctx context.Context, version uint64, action commitment.Action) (uint64, error) {
	return h.mutate(ctx, version, func(next *config.Config) error {
		if action == commitment.DisableAdultFilter && !next.CategorySettings().Adult {
			return fmt.Errorf("adult category is already disabled")
		}
		if action == commitment.DisableSafeSearch && !next.SafeSearch.Enabled {
			return fmt.Errorf("SafeSearch is already disabled")
		}
		guard := &next.Commitment
		previousRequest := guard.RequestedAt
		if err := guard.RequestCooldown(h.GuardTime(), action, version); err != nil {
			return fmt.Errorf("%w: %v", ErrLocked, err)
		}
		if guard.RequestedAt.Equal(previousRequest) {
			return errPolicyUnchanged
		}
		// The request is consumed against the version at which it is persisted.
		guard.PendingVersion = version + 1
		return nil
	})
}

func (h *Host) ConfigureSafeSearch(ctx context.Context, version uint64, settings safesearch.Config, confirm bool) (uint64, error) {
	return h.mutate(ctx, version, func(next *config.Config) error {
		if confirm {
			if settings.Enabled || len(settings.Providers) != 0 || !next.SafeSearch.Enabled {
				return fmt.Errorf("approval applies only to turning SafeSearch off")
			}
			if err := next.Commitment.ConsumeApproval(h.GuardTime(), commitment.DisableSafeSearch, version); err != nil {
				return fmt.Errorf("%w: %v", ErrLocked, err)
			}
			next.SafeSearch.Enabled = false
			return nil
		}
		if next.Commitment.Locked() {
			modernGuard := next.Commitment.CooldownHours != 0 || next.Commitment.PartnerManaged()
			if !modernGuard || !settings.Enabled {
				return ErrLocked
			}
			if next.SafeSearch.Enabled {
				for _, provider := range next.SafeSearch.Providers {
					if !slices.Contains(settings.Providers, provider) {
						return ErrLocked
					}
				}
				if slices.Equal(next.SafeSearch.Providers, settings.Providers) {
					return errPolicyUnchanged
				}
			}
		}
		settings.Providers = slices.Clone(settings.Providers)
		next.SafeSearch = settings
		return nil
	})
}

// AddBlock blocks one more website. It is the only rule change allowed while a
// commitment is active, so it must never be able to loosen what already exists:
// it adds a block for a whole site, or turns the user's own rule for exactly
// that site into one.
func (h *Host) AddBlock(ctx context.Context, version uint64, rule policy.Rule) (uint64, error) {
	if rule.Action != policy.Block || rule.Scope != policy.Subdomains || !rule.Enabled || rule.Source != "user" ||
		rule.Category != "custom" || !strings.Contains(rule.Domain, ".") {
		return 0, ErrLocked
	}
	return h.mutate(ctx, version, func(next *config.Config) error {
		if next.Commitment.Locked() && next.Commitment.CooldownHours == 0 && !next.Commitment.PartnerManaged() {
			return ErrLocked
		}
		for i, old := range next.Rules {
			if old.ID != rule.ID && old.Domain != rule.Domain {
				continue
			}
			if old.Domain != rule.Domain || old.Source != "user" || old.Revision == ^uint64(0) {
				return config.ErrConflict
			}
			if old.Action == policy.Block && old.Scope == policy.Subdomains && old.Enabled {
				return config.ErrConflict
			}
			rule.ID, rule.Revision, rule.CreatedAt = old.ID, old.Revision+1, old.CreatedAt
			next.Rules[i] = rule
			return nil
		}
		next.Rules = append(next.Rules, rule)
		return nil
	})
}

// RequestPartnerRecovery starts the long wait for a lost or unavailable partner.
func (h *Host) RequestPartnerRecovery(ctx context.Context, version uint64) (uint64, error) {
	return h.mutate(ctx, version, func(next *config.Config) error {
		previous := next.Commitment.RecoveryAt
		if err := next.Commitment.RequestRecovery(h.GuardTime()); err != nil {
			return fmt.Errorf("%w: %v", ErrLocked, err)
		}
		if next.Commitment.RecoveryAt.Equal(previous) {
			return errPolicyUnchanged
		}
		return nil
	})
}

func (h *Host) CancelCooldown(ctx context.Context, version uint64) (uint64, error) {
	return h.mutate(ctx, version, func(next *config.Config) error {
		if err := next.Commitment.CancelApproval(h.GuardTime()); err != nil {
			return fmt.Errorf("%w: %v", ErrLocked, err)
		}
		return nil
	})
}

func (h *Host) AuthorizeServiceUninstall(ctx context.Context, version uint64) (uint64, error) {
	committed, err := h.mutate(ctx, version, func(next *config.Config) error {
		if !next.Commitment.Locked() {
			return errPolicyUnchanged
		}
		if err := next.Commitment.ConsumeApproval(h.GuardTime(), commitment.Uninstall, version); err != nil {
			return fmt.Errorf("%w: %v", ErrLocked, err)
		}
		return nil
	})
	// Consuming the approval re-arms the Guard, so remember that this removal
	// was authorized long enough for the service to be stopped.
	if committed != 0 {
		h.mu.Lock()
		h.removalUntil = h.GuardTime().Add(removalStopWindow)
		h.mu.Unlock()
	}
	return committed, err
}

const removalStopWindow = 5 * time.Minute

// StopAllowed reports whether the service may accept a voluntary stop request.
func (h *Host) StopAllowed() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return !h.config.Commitment.Locked() || h.GuardTime().Before(h.removalUntil)
}

// RestoreAdultProtection only strengthens an opted-in adult-category policy.
func (h *Host) RestoreAdultProtection(ctx context.Context, version uint64) (uint64, error) {
	return h.mutate(ctx, version, func(next *config.Config) error {
		modernGuard := next.Commitment.CooldownHours != 0 || next.Commitment.PartnerManaged()
		if !modernGuard && next.Commitment.Locked() {
			return ErrLocked
		}
		if next.CategorySettings().Adult && modernGuard {
			return errPolicyUnchanged
		}
		settings := next.CategorySettings()
		settings.Adult = true
		next.ExplicitEnabled = true
		next.Categories = &settings
		return nil
	})
}
