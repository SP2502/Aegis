package app

import (
	"aegis/core/policy"
	"aegis/internal/config"
	"testing"
)

func TestReloadAndCoverage(t *testing.T) {
	c := config.Default()
	c.DNS.Upstream = "127.0.0.1:9999"
	h, e := New(c)
	if e != nil {
		t.Fatal(e)
	}
	if h.Health().SystemAttached {
		t.Fatal("fake system attachment")
	}
	for _, s := range h.Status() {
		if (s.FeatureID == "P01" || s.FeatureID == "P02") && (s.RuntimeStatus == "ACTIVE" || s.EnforcementStatus == "ENFORCED") {
			t.Fatal(s)
		}
	}
	bad := c
	bad.PolicyVersion = 2
	bad.DNS.Workers = 0
	if h.Reload(bad) == nil {
		t.Fatal("invalid reload")
	}
	d, _ := h.Engine.Evaluate("adult.example")
	if d.Action != policy.Block {
		t.Fatal("lost prior policy")
	}
	c.PolicyVersion = 2
	c.ExplicitEnabled = false
	if e = h.Reload(c); e != nil {
		t.Fatal(e)
	}
	d, _ = h.Engine.Evaluate("adult.example")
	if d.Action != policy.Allow {
		t.Fatal(d)
	}
	if h.Reload(c) == nil {
		t.Fatal("duplicate/downgrade")
	}
}

func TestHostOwnsConfigurationAfterStartAndReload(t *testing.T) {
	input := config.Default()
	input.DNS.Upstream = "127.0.0.1:9999"
	input.SafeSearch.Providers = []string{"google"}
	input.Categories = &policy.CategorySettings{Adult: true}
	h, err := New(input)
	if err != nil {
		t.Fatal(err)
	}
	for _, version := range []uint64{1, 2} {
		if version == 2 {
			input = h.Configuration()
			input.PolicyVersion = version
			if err := h.Reload(input); err != nil {
				t.Fatal(err)
			}
		}
		input.Rules[0].Domain = "edited.example"
		input.SafeSearch.Providers[0] = "bing"
		input.Categories.Adult = false
		saved := h.Configuration()
		if saved.PolicyVersion != version || saved.Rules[0].Domain != "adult.example" ||
			saved.SafeSearch.Providers[0] != "google" || !saved.Categories.Adult {
			t.Fatalf("caller changed the host configuration at version %d", version)
		}
		decision, err := h.Engine.Evaluate("adult.example")
		if err != nil || decision.Action != policy.Block {
			t.Fatalf("expected the original policy to apply, got %v, %v", decision, err)
		}
	}
}
