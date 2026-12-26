package api

import (
	"aegis/core/policy"
	"testing"
)

func TestCommitmentAllowsOnlyStricterRules(t *testing.T) {
	h, _ := fixture(t)
	version := func() uint64 { return h.host.Configuration().PolicyVersion }
	add := func(fields map[string]any) string {
		t.Helper()
		fields["expected_version"] = version()
		r := call(h, admin, "rules.add", fields)
		if r.Success {
			return ""
		}
		return r.Error.Code
	}
	if code := add(map[string]any{"domain": "allowed.example", "action": "ALLOW"}); code != "" {
		t.Fatal(code)
	}
	if code := add(map[string]any{"domain": "blocked.example"}); code != "" {
		t.Fatal(code)
	}
	if !call(h, admin, "commitment.requestChange", map[string]any{"expected_version": version(), "command": "arm_cooldown", "hours": 2}).Success {
		t.Fatal("could not commit")
	}
	action := func(host string) policy.Action {
		t.Helper()
		d, err := h.host.Engine.Evaluate(host)
		if err != nil {
			t.Fatal(err)
		}
		return d.Action
	}

	if code := add(map[string]any{"domain": "tempting.example"}); code != "" {
		t.Fatal("a new block was refused:", code)
	}
	if action("www.tempting.example") != policy.Block {
		t.Fatal("not blocked")
	}
	if code := add(map[string]any{"domain": "allowed.example"}); code != "" || action("allowed.example") != policy.Block {
		t.Fatal("an allowed site could not be blocked:", code)
	}

	disabled := false
	for name, fields := range map[string]map[string]any{
		"allow":                {"domain": "other.example", "action": "ALLOW"},
		"already off":          {"domain": "other.example", "enabled": disabled},
		"narrow":               {"domain": "other.example", "match_scope": "EXACT"},
		"narrow existing":      {"domain": "blocked.example", "match_scope": "EXACT"},
		"whole top level":      {"domain": "com"},
		"replace another rule": {"domain": "harmless.example", "id": blockedID(h, "blocked.example")},
	} {
		if code := add(fields); code == "" {
			t.Fatal("accepted:", name)
		}
	}
	for op, fields := range map[string]map[string]any{
		"rules.delete": {"domain": "tempting.example"},
		"rules.update": {"id": blockedID(h, "tempting.example"), "domain": "tempting.example", "enabled": disabled},
	} {
		fields["expected_version"] = version()
		if r := call(h, admin, op, fields); r.Success || r.Error.Code != "POLICY_LOCKED" {
			t.Fatal(op, r)
		}
	}
	for _, host := range []string{"blocked.example", "sub.blocked.example", "tempting.example"} {
		if action(host) != policy.Block {
			t.Fatal("weakened", host)
		}
	}
	if !h.host.Configuration().Commitment.Locked() {
		t.Fatal("commitment lost")
	}
}

func blockedID(h *Handler, domain string) string {
	for _, r := range h.host.Configuration().Rules {
		if r.Domain == domain {
			return r.ID
		}
	}
	return ""
}
