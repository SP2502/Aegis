package api

import (
	"aegis/core/commitment"
	"encoding/json"
	"strings"
	"testing"
)

func TestPartnerGuardApprovalRoundTrip(t *testing.T) {
	h, _ := fixture(t)
	r := call(h, admin, "commitment.requestChange", map[string]any{
		"expected_version": 1, "command": "arm_partner", "secret": "fixture partner phrase",
	})
	if !r.Success {
		t.Fatal(r.Error)
	}
	r = call(h, admin, "commitment.getStatus", map[string]any{})
	if !r.Success {
		t.Fatal(r.Error)
	}
	payload, err := json.Marshal(r.Result)
	if err != nil || !strings.Contains(string(payload), `"partner_managed":true`) ||
		strings.Contains(string(payload), "partner_hash") || strings.Contains(string(payload), "partner_salt") {
		t.Fatal("Guard status exposed verifier data or omitted the mode")
	}
	r = call(h, admin, "commitment.requestChange", map[string]any{
		"expected_version": 2, "command": "approve_partner", "secret": "fixture partner phrase",
		"action": "DISABLE_ADULT_FILTER",
	})
	if !r.Success {
		t.Fatal(r.Error)
	}
	public := call(h, user, "protection.getCoverage", map[string]any{})
	if !public.Success {
		t.Fatal(public.Error)
	}
	summary := public.Result.(map[string]any)["guard"].(map[string]any)
	if summary["locked"] != true || summary["partner_managed"] != true ||
		summary["pending_action"] != commitment.DisableAdultFilter || summary["approval_state"] != "READY" {
		t.Fatalf("ordinary desktop received incomplete Guard status: %+v", summary)
	}
	for _, key := range []string{"secret", "partner_hash", "partner_salt", "retry_after"} {
		if _, exposed := summary[key]; exposed {
			t.Fatalf("ordinary desktop received private field %q", key)
		}
	}
	r = call(h, admin, "commitment.requestChange", map[string]any{
		"expected_version": 3, "command": "authorize_uninstall",
	})
	if r.Success || r.Error.Code != "POLICY_LOCKED" {
		t.Fatal("adult approval authorized service removal")
	}
	r = call(h, admin, "protection.setCategoryEnabled", map[string]any{
		"expected_version": 3, "category": "adult", "enabled": false, "confirm_cooldown": true,
	})
	if !r.Success || h.host.Configuration().CategorySettings().Adult {
		t.Fatal(r.Error)
	}
	r = call(h, admin, "commitment.requestChange", map[string]any{
		"expected_version": 4, "command": "approve_partner", "secret": "wrong", "action": "UNINSTALL",
	})
	if r.Success || r.Error.Code != "POLICY_LOCKED" || h.host.Configuration().Commitment.RetryAfter.IsZero() {
		t.Fatal("incorrect passphrase did not enforce a retry delay")
	}
	r = call(h, admin, "commitment.requestChange", map[string]any{
		"expected_version": 5, "command": "approve_partner", "secret": "fixture partner phrase", "action": "UNINSTALL",
	})
	if r.Success || r.Error.Code != "POLICY_LOCKED" {
		t.Fatal("accepted approval during the retry delay")
	}
}

func TestGuardModeSwitchRequiresMatchingCurrentApproval(t *testing.T) {
	h, _ := fixture(t)
	change := func(p map[string]any) bool {
		return call(h, admin, "commitment.requestChange", p).Success
	}
	if !change(map[string]any{"expected_version": 1, "command": "arm_partner", "secret": "fixture partner phrase"}) {
		t.Fatal("failed to arm partner Guard")
	}
	trySwitch := map[string]any{"expected_version": 2, "command": "switch_cooldown", "hours": 24}
	if change(trySwitch) {
		t.Fatal("administrator could switch without the partner")
	}
	approve := func(version int, action commitment.Action) bool {
		return change(map[string]any{"expected_version": version, "command": "approve_partner",
			"secret": "fixture partner phrase", "action": action})
	}
	if !approve(2, commitment.DisableAdultFilter) {
		t.Fatal("failed to approve adult filter change")
	}
	trySwitch["expected_version"] = 3
	if change(trySwitch) || change(map[string]any{"expected_version": 3, "command": "turn_off"}) {
		t.Fatal("an adult filter approval changed the Guard")
	}
	if !approve(3, commitment.SwitchToCooldown) {
		t.Fatal("failed to approve conversion to a cooldown")
	}
	if change(map[string]any{"expected_version": 4, "command": "turn_off"}) {
		t.Fatal("approval for a cooldown could turn off Guard")
	}
	trySwitch["expected_version"] = 4
	trySwitch["hours"] = 1
	if change(trySwitch) {
		t.Fatal("accepted unsupported cooldown duration")
	}
	trySwitch["hours"] = 24
	if !change(trySwitch) {
		t.Fatal("valid conversion did not apply after an invalid attempt")
	}
	cfg := h.host.Configuration()
	if !cfg.Commitment.Locked() || cfg.Commitment.PartnerManaged() ||
		cfg.Commitment.CooldownHours != 24 || cfg.Commitment.PendingAction != "" ||
		!cfg.CategorySettings().Adult {
		t.Fatal("conversion did not preserve protection or clear the approval")
	}
	trySwitch["expected_version"] = 5
	if change(trySwitch) {
		t.Fatal("consumed approval could be replayed")
	}
	if !change(map[string]any{"expected_version": 5, "command": "request", "action": commitment.TurnOffGuard}) ||
		change(map[string]any{"expected_version": 6, "command": "turn_off"}) {
		t.Fatal("new cooldown failed to enforce its wait")
	}
}
