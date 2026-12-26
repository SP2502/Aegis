package commitment

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"time"
)

const (
	partnerIterations = 600_000
	partnerRetryDelay = 30 * time.Second

	// A lost passphrase must not lock a device forever, and nobody should be
	// able to hold another person's computer closed. The wait is long enough to
	// outlast an urge; the window after it is long enough not to be missed.
	partnerRecoveryDelay  = 7 * 24 * time.Hour
	partnerRecoveryWindow = 24 * time.Hour
)

func (g Guard) PartnerManaged() bool { return g.PartnerSalt != "" || g.PartnerHash != "" }

func (g Guard) validatePartner() error {
	salt, saltErr := hex.DecodeString(g.PartnerSalt)
	hash, hashErr := hex.DecodeString(g.PartnerHash)
	if saltErr != nil || hashErr != nil || len(salt) != 16 || len(hash) != sha256.Size ||
		g.CooldownHours != 0 || !g.Until.IsZero() || g.LastObserved.IsZero() {
		return fmt.Errorf("invalid partner policy")
	}
	switch g.State {
	case Active:
		if g.PendingAction == "" && g.PendingVersion == 0 && g.RequestedAt.IsZero() && g.ReadyAt.IsZero() {
			return nil
		}
	case Authorized:
		if g.PendingAction.Valid() && g.PendingVersion != 0 && !g.RequestedAt.IsZero() &&
			g.ReadyAt.Equal(g.RequestedAt) && !g.LastObserved.Before(g.ReadyAt) && g.RetryAfter.IsZero() {
			return nil
		}
	}
	return fmt.Errorf("invalid partner approval")
}

func (g *Guard) ArmPartner(now time.Time, secret string) error {
	if g.State != Inactive && g.State != Expired {
		return fmt.Errorf("invalid arming transition")
	}
	if now.IsZero() || len(secret) < 12 || len(secret) > 128 {
		return fmt.Errorf("partner passphrase must be 12 to 128 bytes")
	}
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return err
	}
	hash, err := pbkdf2.Key(sha256.New, secret, salt, partnerIterations, sha256.Size)
	if err != nil {
		return err
	}
	*g = Guard{State: Active, LastObserved: now.UTC(), PartnerSalt: hex.EncodeToString(salt), PartnerHash: hex.EncodeToString(hash)}
	return nil
}

// ApprovePartner returns false with no error for an incorrect secret. The
// caller must persist that result's retry delay before reporting the rejection.
func (g *Guard) ApprovePartner(now time.Time, secret string, action Action, version uint64) (bool, error) {
	if err := g.validatePartner(); err != nil {
		return false, err
	}
	now = now.UTC()
	if !action.Valid() || version == 0 || len(secret) < 1 || len(secret) > 128 ||
		now.Before(g.LastObserved) || now.Before(g.RetryAfter) {
		return false, fmt.Errorf("partner approval unavailable")
	}
	salt, _ := hex.DecodeString(g.PartnerSalt)
	expected, _ := hex.DecodeString(g.PartnerHash)
	hash, err := pbkdf2.Key(sha256.New, secret, salt, partnerIterations, sha256.Size)
	if err != nil {
		return false, err
	}
	if subtle.ConstantTimeCompare(expected, hash) != 1 {
		g.clearPartnerApproval(now)
		g.RetryAfter = now.Add(partnerRetryDelay)
		return false, nil
	}
	g.State = Authorized
	g.LastObserved = now
	g.RequestedAt = now
	g.ReadyAt = now
	g.PendingAction = action
	g.PendingVersion = version
	g.RetryAfter = time.Time{}
	return true, nil
}

// RequestRecovery starts the wait that ends a partner commitment without the
// partner. Asking again keeps the deadline.
func (g *Guard) RequestRecovery(now time.Time) error {
	if err := g.validatePartner(); err != nil {
		return err
	}
	now = now.UTC()
	if now.Before(g.LastObserved) {
		return fmt.Errorf("clock moved backwards; restriction retained")
	}
	g.LastObserved = now
	if g.RecoveryAt.IsZero() || !now.Before(g.RecoveryAt.Add(partnerRecoveryWindow)) {
		g.RecoveryAt = now.Add(partnerRecoveryDelay)
	}
	return nil
}

// Recovery reports "WAITING" or "READY", or "" when no recovery is in progress.
func (g Guard) Recovery(now time.Time) string {
	switch {
	case g.RecoveryAt.IsZero() || !now.Before(g.RecoveryAt.Add(partnerRecoveryWindow)):
		return ""
	case now.Before(g.RecoveryAt) || now.Before(g.LastObserved):
		return "WAITING"
	}
	return "READY"
}

func (g *Guard) CancelApproval(now time.Time) error {
	if !g.PartnerManaged() {
		return g.CancelCooldown(now)
	}
	if err := g.validatePartner(); err != nil {
		return err
	}
	if g.State != Authorized && g.RecoveryAt.IsZero() || now.Before(g.LastObserved) {
		return fmt.Errorf("no partner request can be cancelled")
	}
	g.clearPartnerApproval(now)
	g.RecoveryAt = time.Time{}
	return nil
}

func (g *Guard) ConsumeApproval(now time.Time, action Action, version uint64) error {
	if !g.PartnerManaged() {
		return g.ConsumeCooldown(now, action, version)
	}
	if err := g.validatePartner(); err != nil {
		return err
	}
	// The wait only ends the commitment itself; nothing else needs it.
	if action == TurnOffGuard && g.Recovery(now) == "READY" {
		g.clearPartnerApproval(now)
		g.RecoveryAt = time.Time{}
		return nil
	}
	if g.State != Authorized || g.PendingAction != action || g.PendingVersion != version ||
		now.Before(g.LastObserved) || !now.Before(g.ReadyAt.Add(approvalWindow)) {
		return fmt.Errorf("matching, unexpired partner approval required")
	}
	g.clearPartnerApproval(now)
	return nil
}

func (g *Guard) clearPartnerApproval(now time.Time) {
	*g = Guard{State: Active, LastObserved: now.UTC(), PartnerSalt: g.PartnerSalt, PartnerHash: g.PartnerHash, RecoveryAt: g.RecoveryAt}
}
