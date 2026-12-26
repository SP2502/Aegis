//go:build windows

package networking

import (
	"context"
	"testing"

	"golang.org/x/sys/windows/registry"
)

// Runs against a throwaway key of the current user, never the real DNS rules.
func TestVPNRuleRegistry(t *testing.T) {
	const base = `Software\AegisTunnelTest`
	remove := func() {
		for _, id := range []string{ruleA, ruleB} {
			registry.DeleteKey(registry.CURRENT_USER, base+`\`+id)
		}
		registry.DeleteKey(registry.CURRENT_USER, base)
	}
	remove()
	t.Cleanup(remove)
	if rule, foreign, err := readVPNRule(registry.CURRENT_USER, base); rule != nil || foreign || err != nil {
		t.Fatal("missing table", rule, err)
	}
	write := func(id, comment string, domains []string, options uint32) {
		t.Helper()
		k, _, err := registry.CreateKey(registry.CURRENT_USER, base+`\`+id, registry.ALL_ACCESS)
		if err != nil {
			t.Fatal(err)
		}
		defer k.Close()
		for _, err := range []error{k.SetStringValue("Comment", comment), k.SetStringsValue("Name", domains),
			k.SetDWordValue("ConfigOptions", options), k.SetStringValue(rulesValue, protonServer)} {
			if err != nil {
				t.Fatal(err)
			}
		}
	}
	const proton = "Force all DNS requests via Proton VPN"
	for _, bad := range []struct {
		comment string
		domains []string
		options uint32
	}{{"Company policy", []string{"."}, 8}, {proton, []string{".corp.example"}, 8}, {proton, []string{"."}, 2}} {
		write(ruleA, bad.comment, bad.domains, bad.options)
		if rule, foreign, err := readVPNRule(registry.CURRENT_USER, base); rule != nil || !foreign || err != nil {
			t.Fatal("accepted", bad, err)
		}
	}
	write(ruleA, proton, []string{"."}, 8)
	rule, foreign, err := readVPNRule(registry.CURRENT_USER, base)
	if err != nil || foreign || rule == nil || *rule != (dnsRule{ruleA, protonServer, false}) {
		t.Fatal(rule, foreign, err)
	}
	if err = deleteOwnRule(registry.CURRENT_USER, base, ruleA); err != nil {
		t.Fatal(err)
	}
	if rule, _, _ = readVPNRule(registry.CURRENT_USER, base); rule == nil {
		t.Fatal("deleted the VPN's own rule")
	}
	if ok, err := swapRuleServers(registry.CURRENT_USER, base, ruleA, "10.9.9.9", tunnelLocal); ok || err != nil {
		t.Fatal("overwrote an unexpected value", ok, err)
	}
	if ok, err := swapRuleServers(registry.CURRENT_USER, base, ruleA, protonServer, tunnelLocal); !ok || err != nil {
		t.Fatal(ok, err)
	}
	if rule, _, _ = readVPNRule(registry.CURRENT_USER, base); rule == nil || rule.servers != tunnelLocal {
		t.Fatal(rule)
	}
	write(ruleB, "Company policy", []string{".corp.example"}, 8)
	if rule, foreign, err = readVPNRule(registry.CURRENT_USER, base); rule != nil || !foreign || err != nil {
		t.Fatal("worked around a second rule", rule, err)
	}
	remove()
	if k, _, e := registry.CreateKey(registry.CURRENT_USER, base, registry.READ); e == nil {
		k.Close()
	}
	if err = addRule(registry.CURRENT_USER, base, ruleB, "10.64.7.9"); err != nil {
		t.Fatal(err)
	}
	if addRule(registry.CURRENT_USER, base, ruleB, "10.64.7.9") == nil {
		t.Fatal("overwrote an existing rule")
	}
	if rule, _, _ = readVPNRule(registry.CURRENT_USER, base); rule == nil || *rule != (dnsRule{ruleB, "10.64.7.9", true}) {
		t.Fatal(rule)
	}
	for range 2 {
		if err = deleteOwnRule(registry.CURRENT_USER, base, ruleB); err != nil {
			t.Fatal(err)
		}
	}
	if rule, foreign, _ = readVPNRule(registry.CURRENT_USER, base); rule != nil || foreign {
		t.Fatal("own rule survived", rule)
	}
	if ok, err := swapRuleServers(registry.CURRENT_USER, base, ruleA, tunnelLocal, protonServer); ok || err != nil {
		t.Fatal("a deleted rule must be a quiet no-op", ok, err)
	}
}

func TestNativeTunnelReadOnly(t *testing.T) {
	found, err := Native{}.FindTunnel(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("recognized VPN now: %+v", found)
}
