// Package safesearch separates requested policy from verified enforcement.
package safesearch

import "fmt"

type Config struct {
	Enabled   bool     `json:"enabled"`
	Providers []string `json:"providers"`
}
type Provider interface {
	ID() string
	Hostnames() []string
	Strategy() string
	ValidationStrategy() string
	SupportedPlatforms() []string
	Limitations() []string
}
type Status struct {
	PolicyEnabled bool   `json:"policy_enabled"`
	State         string `json:"enforcement_state"`
	ReasonCode    string `json:"reason_code"`
}

func Validate(c Config) error {
	seen := map[string]bool{}
	for _, id := range c.Providers {
		if !Known(id) {
			return fmt.Errorf("unknown provider")
		}
		if seen[id] {
			return fmt.Errorf("duplicate provider")
		}
		seen[id] = true
	}
	if c.Enabled && len(c.Providers) == 0 {
		return fmt.Errorf("enabled SafeSearch needs providers")
	}
	return nil
}

// Configuration alone cannot imply enforcement, even with available adapters.
func GetStatus(c Config) Status {
	if !c.Enabled {
		return Status{false, "DISABLED", "POLICY_DISABLED"}
	}
	return Status{true, "UNAVAILABLE", "DNS_MAPPING_NOT_VERIFIED"}
}

// Mappings returns independent exact-host mappings. Callers own the returned map.
func Mappings(c Config, parentEnabled bool) (map[string]Descriptor, error) {
	if err := Validate(c); err != nil {
		return nil, err
	}
	out := make(map[string]Descriptor)
	if !c.Enabled || !parentEnabled {
		return out, nil
	}
	for _, p := range Providers() {
		for _, id := range c.Providers {
			if id == p.ID() {
				for _, host := range p.Hosts {
					out[host] = p
				}
				for _, host := range p.Regional {
					out[host] = p
				}
			}
		}
	}
	return out, nil
}
