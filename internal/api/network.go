package api

import (
	"aegis/bridge/networking"
	"aegis/transport/auth"
	"aegis/transport/protocol"
	"context"
	"errors"
	"runtime"
)

func init() {
	for _, op := range []string{"network.getStatus", "network.getRecoveryStatus"} {
		permissions[op] = auth.Read
	}
	for _, op := range []string{"network.getAdapters", "network.checkCompatibility", "network.prepareActivation", "network.activate", "network.deactivate", "network.verify", "network.recover"} {
		permissions[op] = auth.Administrative
	}
}
func (h *Handler) network(ctx context.Context, r protocol.Request) (protocol.Response, bool) {
	if len(r.Operation) < 8 || r.Operation[:8] != "network." {
		return protocol.Response{}, false
	}
	fail := func(code, msg string) (protocol.Response, bool) {
		return protocol.Failure(r.RequestID, code, msg), true
	}
	if runtime.GOOS != "windows" && r.Operation != "network.getStatus" && r.Operation != "network.getRecoveryStatus" {
		return fail("UNSUPPORTED", "Native network integration requires Windows")
	}
	if h.host.Network == nil {
		return fail("UNSUPPORTED", "Network bridge unavailable")
	}
	ok := func(v any) (protocol.Response, bool) {
		return protocol.Response{ProtocolVersion: 1, RequestID: r.RequestID, Success: true, Result: v}, true
	}
	empty := func() bool { var v struct{}; return protocol.Decode(r.Payload, &v) == nil }
	var result any
	var err error
	switch r.Operation {
	case "network.getStatus", "network.getRecoveryStatus":
		if !empty() {
			return fail("INVALID_ARGUMENT", "Empty payload required")
		}
		return ok(h.host.Network.Status())
	case "network.getAdapters", "network.checkCompatibility":
		if !empty() {
			return fail("INVALID_ARGUMENT", "Empty payload required")
		}
		aa, e := h.host.Network.Adapters(ctx)
		err = e
		result = aa
		if r.Operation == "network.checkCompatibility" && e == nil {
			supported := networking.CompatibleAdapters(aa)
			result = map[string]any{"adapters_supported": supported, "activation_requires_preparation": true, "native_qualification": "UNVERIFIED", "system_wide_enforced": false}
		}
	case "network.prepareActivation":
		if !empty() {
			return fail("INVALID_ARGUMENT", "Empty payload required")
		}
		result, err = h.host.Network.Prepare(ctx)
	case "network.activate":
		var v struct {
			TransactionID   string `json:"transaction_id"`
			Consent         bool   `json:"consent"`
			ResumeOnRestart bool   `json:"resume_on_restart,omitempty"`
		}
		if protocol.Decode(r.Payload, &v) != nil || v.TransactionID == "" || !v.Consent {
			return fail("INVALID_ARGUMENT", "Prepared transaction ID and explicit consent required")
		}
		guard := h.host.Configuration().Commitment
		if guard.Locked() && guard.CooldownHours == 0 && !guard.PartnerManaged() {
			return fail("POLICY_LOCKED", "Commitment restrictions are active")
		}
		// While locked, attaching always survives a restart.
		err = h.host.Network.ActivateWithResume(ctx, v.TransactionID, v.Consent, v.ResumeOnRestart || guard.Locked())
		result = h.host.Network.Status()
	case "network.deactivate", "network.recover":
		var v struct {
			Consent bool `json:"consent"`
		}
		if protocol.Decode(r.Payload, &v) != nil || !v.Consent {
			return fail("CONSENT_REQUIRED", "Explicit consent required")
		}
		if h.host.Configuration().Commitment.Locked() {
			if r.Operation == "network.deactivate" {
				return fail("POLICY_LOCKED", "Use authorized emergency recovery for broken networking")
			}
			// Nothing is attached or pending repair, so recovery would only
			// cancel the pending reattachment that the commitment relies on.
			if s := h.host.Network.Status(); !s.SystemDNSConfigured && !s.RecoveryRequired {
				return fail("POLICY_LOCKED", "Windows DNS settings are not changed; there is nothing to recover")
			}
			// Recovery is for a broken path. A verification that fails for any
			// reason, including a dead upstream, keeps it available.
			healthy := h.host.Network.Verify(ctx) == nil
			if ctx.Err() != nil {
				return fail("CANCELLED", "Network operation cancelled")
			}
			if healthy {
				return fail("POLICY_LOCKED", "Windows DNS is working; recovery is available while locked only when it is not")
			}
		}
		if h.host.Configuration().Commitment.Locked() {
			// Repairs the network now; filtering returns once it works.
			err = h.host.Network.RecoverUntilResumed(ctx)
		} else {
			err = h.host.Network.Recover(ctx)
		}
		result = h.host.Network.Status()
	case "network.verify":
		if !empty() {
			return fail("INVALID_ARGUMENT", "Empty payload required")
		}
		err = h.host.Network.Verify(ctx)
		result = h.host.Network.Status()
	}
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return fail("CANCELLED", "Network operation cancelled")
		}
		var ne *networking.Error
		if errors.As(err, &ne) {
			return fail(ne.Code, "Network operation failed; inspect recovery status")
		}
		return fail("NETWORK_OPERATION_FAILED", "Network operation failed; settings may require recovery")
	}
	return ok(result)
}
