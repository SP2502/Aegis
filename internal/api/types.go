// Package api maps public v1 DTOs to the existing portable Core.
package api

import (
	"aegis/core/commitment"
	"aegis/core/policy"
	"aegis/core/safesearch"
	"aegis/internal/config"
	"time"
)

type Rule struct {
	ID         string `json:"id"`
	Domain     string `json:"domain"`
	MatchScope string `json:"match_scope"`
	Category   string `json:"category"`
	Action     string `json:"action"`
	Source     string `json:"source"`
	Enabled    bool   `json:"enabled"`
	Revision   uint64 `json:"revision"`
	Notes      string `json:"notes,omitempty"`
	CreatedAt  string `json:"created_at,omitempty"`
}

func ruleView(r policy.Rule) Rule {
	return Rule{r.ID, r.Domain, string(r.Scope), r.Category, string(r.Action), r.Source, r.Enabled, r.Revision, r.Notes, r.CreatedAt}
}

type DNSConfiguration struct {
	Listen        string `json:"listen"`
	Upstream      string `json:"upstream"`
	Workers       int    `json:"workers"`
	Queue         int    `json:"queue"`
	TimeoutMS     int    `json:"timeout_ms"`
	BlockResponse string `json:"block_response"`
}

func dnsView(d config.DNS) DNSConfiguration {
	return DNSConfiguration{d.Listen, d.Upstream, d.Workers, d.Queue, d.TimeoutMS, d.BlockResponse}
}

type SafeSearch struct {
	Enabled   bool     `json:"enabled"`
	Providers []string `json:"providers"`
}

func safeView(s safesearch.Config) SafeSearch {
	return SafeSearch{s.Enabled, append([]string{}, s.Providers...)}
}

type Guard struct {
	State           string    `json:"state"`
	Until           time.Time `json:"until"`
	ReadyAt         time.Time `json:"ready_at"`
	LastObserved    time.Time `json:"last_observed"`
	OSGuardEnforced bool      `json:"os_guard_enforced"`
	CooldownHours   int       `json:"cooldown_hours,omitempty"`
	PendingAction   string    `json:"pending_action,omitempty"`
	PartnerManaged  bool      `json:"partner_managed,omitempty"`
	Locked          bool      `json:"locked"`
}

func guardView(g commitment.Guard) Guard {
	return Guard{
		State: string(g.State), Until: g.Until, ReadyAt: g.ReadyAt, LastObserved: g.LastObserved,
		CooldownHours: g.CooldownHours, PendingAction: string(g.PendingAction),
		PartnerManaged: g.PartnerManaged(), Locked: g.Locked(),
	}
}

type Configuration struct {
	SchemaVersion   int              `json:"schema_version"`
	PolicyVersion   uint64           `json:"policy_version"`
	ExplicitEnabled bool             `json:"explicit_enabled"`
	CustomEnabled   bool             `json:"custom_enabled"`
	RuleCount       int              `json:"rule_count"`
	DNS             DNSConfiguration `json:"dns"`
	SafeSearch      SafeSearch       `json:"safesearch"`
	Commitment      Guard            `json:"commitment"`
}

func configView(c config.Config) Configuration {
	return Configuration{c.SchemaVersion, c.PolicyVersion, c.ExplicitEnabled, c.CustomEnabled, len(c.Rules), dnsView(c.DNS), safeView(c.SafeSearch), guardView(c.Commitment)}
}

type Module struct {
	FeatureID          string     `json:"feature_id"`
	ConfiguredEnabled  bool       `json:"configured_enabled"`
	RuntimeStatus      string     `json:"runtime_status"`
	EnforcementStatus  string     `json:"enforcement_status"`
	PlatformSupport    string     `json:"platform_support"`
	LastVerifiedAt     *time.Time `json:"last_verified_at"`
	ReasonCode         string     `json:"reason_code"`
	SystemWideEnforced bool       `json:"system_wide_enforced"`
}
type RuleWrite struct {
	ExpectedVersion uint64 `json:"expected_version"`
	ID              string `json:"id,omitempty"`
	Domain          string `json:"domain"`
	MatchScope      string `json:"match_scope"`
	Category        string `json:"category"`
	Action          string `json:"action"`
	Enabled         *bool  `json:"enabled,omitempty"`
	Notes           string `json:"notes,omitempty"`
	CreatedAt       string `json:"created_at,omitempty"`
}
type Mutation struct {
	PolicyVersion uint64 `json:"policy_version"`
	Committed     bool   `json:"committed"`
}

type Provider struct {
	ProviderID         string   `json:"provider_id"`
	Hostnames          []string `json:"hostnames"`
	DocumentedTarget   string   `json:"documented_target"`
	Documentation      string   `json:"documentation"`
	Strategy           string   `json:"strategy"`
	SupportedPlatforms []string `json:"supported_platforms"`
	Limitations        []string `json:"limitations"`
	AdapterAvailable   bool     `json:"adapter_available"`
}

func providerViews() []Provider {
	out := []Provider{}
	for _, p := range safesearch.Providers() {
		out = append(out, Provider{ProviderID: p.ID(), Hostnames: p.Hostnames(), DocumentedTarget: p.Target, Documentation: p.Documentation, Strategy: p.Strategy(), SupportedPlatforms: p.SupportedPlatforms(), Limitations: p.Limitations(), AdapterAvailable: true})
	}
	return out
}

type Event struct {
	Type       string    `json:"type,omitempty"`
	At         time.Time `json:"at"`
	FeatureID  string    `json:"feature_id"`
	ReasonCode string    `json:"reason_code"`
}
