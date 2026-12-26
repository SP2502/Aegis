package api

import (
	"aegis/core/commitment"
	"aegis/transport/protocol"
	"context"
)

// guardSummary is shared with the ordinary desktop session. It contains no
// credential, verifier, retry history, or private configuration.
func (h *Handler) guardSummary() map[string]any {
	guard, version := h.host.CommitmentSnapshot()
	status := map[string]any{
		"state": guard.State, "locked": guard.Locked(),
		"cooldown_hours": guard.CooldownHours, "partner_managed": guard.PartnerManaged(),
		"mode_changes": true,
	}
	if now := h.host.GuardTime(); guard.Recovery(now) != "" {
		status["recovery_state"] = guard.Recovery(now)
		status["recovery_at"] = guard.RecoveryAt
	}
	if guard.PendingAction != "" {
		now := h.host.GuardTime()
		action := guard.PendingAction
		status["pending_action"] = action
		status["ready_at"] = guard.ReadyAt
		approval := "UNAVAILABLE"
		switch {
		case guard.PendingVersion != version || now.Before(guard.LastObserved):
		case now.Before(guard.ReadyAt):
			approval = "WAITING"
		case guard.ConsumeApproval(now, action, version) == nil:
			approval = "READY"
		}
		status["approval_state"] = approval
	}
	return status
}

func (h *Handler) commitmentChange(ctx context.Context, r protocol.Request) protocol.Response {
	var input struct {
		Command         string            `json:"command"`
		ExpectedVersion uint64            `json:"expected_version"`
		Hours           *int              `json:"hours"`
		Action          commitment.Action `json:"action"`
		Secret          string            `json:"secret"`
	}
	invalid := func(message string) protocol.Response {
		return protocol.Failure(r.RequestID, "INVALID_ARGUMENT", message)
	}
	if protocol.Decode(r.Payload, &input) != nil || input.ExpectedVersion == 0 {
		return invalid("Commitment command and expected version required")
	}
	var version uint64
	var err error
	switch input.Command {
	case "arm_cooldown":
		if input.Hours == nil || input.Action != "" || input.Secret != "" {
			return invalid("Cooldown duration required")
		}
		version, err = h.host.ArmCooldown(ctx, input.ExpectedVersion, *input.Hours)
	case "arm_partner":
		if input.Hours != nil || input.Action != "" || len(input.Secret) < 12 || len(input.Secret) > 128 {
			return invalid("Partner passphrase must be 12 to 128 bytes")
		}
		version, err = h.host.ArmPartner(ctx, input.ExpectedVersion, input.Secret)
	case "switch_cooldown":
		if input.Hours == nil || input.Action != "" || input.Secret != "" {
			return invalid("Cooldown duration required")
		}
		version, err = h.host.ChangeGuardMode(ctx, input.ExpectedVersion, commitment.SwitchToCooldown, *input.Hours, "")
	case "switch_partner":
		if input.Hours != nil || input.Action != "" || len(input.Secret) < 12 || len(input.Secret) > 128 {
			return invalid("A new partner passphrase of 12 to 128 bytes is required")
		}
		version, err = h.host.ChangeGuardMode(ctx, input.ExpectedVersion, commitment.SwitchToPartner, 0, input.Secret)
	case "turn_off":
		if input.Hours != nil || input.Action != "" || input.Secret != "" {
			return invalid("Unexpected turn-off parameters")
		}
		version, err = h.host.ChangeGuardMode(ctx, input.ExpectedVersion, commitment.TurnOffGuard, 0, "")
	case "approve_partner":
		if input.Hours != nil || len(input.Secret) == 0 || len(input.Secret) > 128 || !input.Action.Valid() {
			return invalid("Partner secret and supported approval action required")
		}
		version, err = h.host.ApprovePartner(ctx, input.ExpectedVersion, input.Action, input.Secret)
	case "partner_recovery":
		if input.Hours != nil || input.Action != "" || input.Secret != "" {
			return invalid("Unexpected recovery parameters")
		}
		version, err = h.host.RequestPartnerRecovery(ctx, input.ExpectedVersion)
	case "request":
		if input.Hours != nil || input.Secret != "" || !input.Action.Valid() {
			return invalid("Supported commitment action required")
		}
		version, err = h.host.RequestCooldown(ctx, input.ExpectedVersion, input.Action)
	case "cancel":
		if input.Hours != nil || input.Action != "" || input.Secret != "" {
			return invalid("Unexpected cancel parameters")
		}
		version, err = h.host.CancelCooldown(ctx, input.ExpectedVersion)
	case "authorize_uninstall":
		if input.Hours != nil || input.Action != "" || input.Secret != "" {
			return invalid("Unexpected uninstall parameters")
		}
		version, err = h.host.AuthorizeServiceUninstall(ctx, input.ExpectedVersion)
	default:
		return invalid("Unknown commitment command")
	}
	if err != nil {
		return mapError(r.RequestID, err)
	}
	return protocol.Response{
		ProtocolVersion: protocol.Version,
		RequestID:       r.RequestID,
		Success:         true,
		Result:          Mutation{version, version != input.ExpectedVersion},
	}
}
