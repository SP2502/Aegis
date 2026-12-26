package app

import (
	"aegis/core/safesearch"
	"aegis/enforcement/dns"
	"aegis/internal/config"
	"context"
	"sync"
	"time"
)

type SafeSearchReport struct {
	VerificationThrottled  bool                       `json:"verification_throttled"`
	RetryAfterMS           int64                      `json:"retry_after_ms"`
	PolicyActive           bool                       `json:"policy_active"`
	SystemDNSVerified      bool                       `json:"system_dns_verified"`
	DNSSECCompatibility    string                     `json:"dnssec_compatibility"`
	BypassDetection        string                     `json:"bypass_detection"`
	Providers              []SafeSearchProviderStatus `json:"providers"`
	LastVerifiedAt         *time.Time                 `json:"last_verified_at,omitempty"`
	VerificationInProgress bool                       `json:"verification_in_progress"`
	PolicyEnabled          bool                       `json:"policy_enabled"`
	ParentEnabled          bool                       `json:"parent_enabled"`
	EnforcementState       string                     `json:"enforcement_state"`
	ReasonCode             string                     `json:"reason_code"`
	AdapterAvailable       bool                       `json:"adapter_available"`
	DNSMappingVerified     bool                       `json:"dns_mapping_verified"`
	BrowserVerified        bool                       `json:"browser_verified"`
	SystemWideEnforced     bool                       `json:"system_wide_enforced"`
	SystemDNSConfigured    bool                       `json:"system_dns_configured"`
	Scope                  string                     `json:"scope"`
	Endpoints              []dns.SafeSearchStatus     `json:"endpoints"`
}

// Copy listener pointers without holding locks over network requests. Servers
// remain valid after Stop; concurrent deactivation produces unavailable probes.
func (h *Host) safeSearchServers() ([]*dns.Server, string) {
	if h.production != nil {
		h.production.mu.Lock()
		servers := append([]*dns.Server(nil), h.production.servers...)
		if h.production.tunnel != nil {
			servers = append(servers, h.production.tunnel)
		}
		h.production.mu.Unlock()
		if len(servers) > 0 {
			return servers, "PRODUCTION_LOOPBACK_LISTENERS"
		}
	}
	return []*dns.Server{h.DNS}, "DEVELOPMENT_LISTENER"
}
func (h *Host) safeSearchReport(c config.Config) SafeSearchReport {
	servers, scope := h.safeSearchServers()
	r := SafeSearchReport{PolicyEnabled: c.SafeSearch.Enabled, ParentEnabled: c.ExplicitEnabled, EnforcementState: "UNAVAILABLE", ReasonCode: "DNS_MAPPING_NOT_VERIFIED", AdapterAvailable: true, Scope: scope, Endpoints: []dns.SafeSearchStatus{}}
	r.PolicyActive = c.SafeSearch.Enabled && c.ExplicitEnabled
	r.DNSSECCompatibility = "SYNTHESIZED_NOT_VALIDATED"
	r.BypassDetection = "NOT_IMPLEMENTED"
	if h.Network != nil {
		network := h.Network.Status()
		r.SystemDNSConfigured = network.SystemDNSConfigured
		r.SystemDNSVerified = network.Verified
	}
	all := len(servers) > 0
	for _, s := range servers {
		status := s.SafeSearchStatus(c.SafeSearch, c.ExplicitEnabled, c.PolicyVersion)
		r.Endpoints = append(r.Endpoints, status)
		if !status.DNSMappingVerified {
			all = false
		}
		if status.ReasonCode == "DNS_NOT_RUNNING" {
			r.ReasonCode = "DNS_NOT_RUNNING"
		}
		if status.EnforcementState == "DEGRADED" {
			r.EnforcementState = "DEGRADED"
			r.ReasonCode = status.ReasonCode
		}
	}
	if !c.SafeSearch.Enabled || !c.ExplicitEnabled {
		r.EnforcementState = "DISABLED"
		r.ReasonCode = "POLICY_DISABLED"
		if c.SafeSearch.Enabled {
			r.ReasonCode = "PARENT_DISABLED"
		}
	} else if all {
		r.EnforcementState = "PARTIALLY_ENFORCED"
		r.ReasonCode = "DNS_MAPPING_VERIFIED_BROWSER_UNVERIFIED"
		r.DNSMappingVerified = true
		for _, endpoint := range r.Endpoints {
			for _, probe := range endpoint.Probes {
				at := probe.CheckedAt
				if r.LastVerifiedAt == nil || at.Before(*r.LastVerifiedAt) {
					r.LastVerifiedAt = &at
				}
			}
		}
	}
	r.Providers = providerStatus(c, r.Endpoints, r.SystemDNSConfigured)
	return r
}
func (h *Host) SafeSearchStatus() SafeSearchReport { return h.safeSearchReport(h.Configuration()) }

// At most two production listeners; each probe matrix has twelve entries.
// Run them in parallel within one deadline. No persistent goroutines or polling.
func (h *Host) VerifySafeSearch(ctx context.Context) SafeSearchReport {
	if !h.safeVerifyMu.TryLock() {
		r := h.SafeSearchStatus()
		r.VerificationInProgress = true
		return r
	}
	defer h.safeVerifyMu.Unlock()
	c := h.Configuration()
	if !c.SafeSearch.Enabled || !c.ExplicitEnabled {
		return h.SafeSearchStatus()
	}
	now := time.Now()
	h.mu.Lock()
	elapsed := now.Sub(h.safeLastVerification)
	limited := h.safeVerificationVersion == c.PolicyVersion && elapsed >= 0 && elapsed < 30*time.Second
	remaining := 30*time.Second - elapsed
	if !limited {
		h.safeLastVerification = now
		h.safeVerificationVersion = c.PolicyVersion
	}
	h.mu.Unlock()
	if limited {
		r := h.SafeSearchStatus()
		r.VerificationThrottled = true
		r.RetryAfterMS = remaining.Milliseconds()
		return r
	}
	servers, _ := h.safeSearchServers()
	run, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	var wg sync.WaitGroup
	for _, s := range servers {
		wg.Add(1)
		go func(s *dns.Server) {
			defer wg.Done()
			s.VerifySafeSearch(run, c.SafeSearch, c.ExplicitEnabled, c.PolicyVersion)
		}(s)
	}
	wg.Wait()
	return h.SafeSearchStatus()
}

type SafeSearchProviderStatus struct {
	LastDNSCheckAt      *time.Time `json:"last_dns_check_at,omitempty"`
	ProviderID          string     `json:"provider_id"`
	ConfiguredEnabled   bool       `json:"configured_enabled"`
	PolicyActive        bool       `json:"policy_active"`
	AdapterState        string     `json:"local_adapter_state"`
	EnforcementState    string     `json:"enforcement_state"`
	ReasonCode          string     `json:"reason_code"`
	Hostnames           []string   `json:"hostnames"`
	DNSMappingVerified  bool       `json:"dns_mapping_verified"`
	LastVerifiedAt      *time.Time `json:"last_verified_at,omitempty"`
	SystemDNSConfigured bool       `json:"system_dns_configured"`
	BrowserVerification string     `json:"browser_verification"`
}

func providerStatus(c config.Config, endpoints []dns.SafeSearchStatus, attached bool) []SafeSearchProviderStatus {
	out := []SafeSearchProviderStatus{}
	for _, p := range safesearch.Providers() {
		selected := false
		for _, id := range c.SafeSearch.Providers {
			if id == p.ID() {
				selected = true
			}
		}
		row := SafeSearchProviderStatus{ProviderID: p.ID(), ConfiguredEnabled: selected && c.SafeSearch.Enabled, PolicyActive: selected && c.SafeSearch.Enabled && c.ExplicitEnabled, AdapterState: "AVAILABLE", EnforcementState: "DISABLED", ReasonCode: "PROVIDER_DISABLED", Hostnames: p.Hostnames(), SystemDNSConfigured: attached, BrowserVerification: "UNVERIFIED"}
		if row.PolicyActive {
			row.EnforcementState = "UNAVAILABLE"
			row.ReasonCode = "DNS_MAPPING_NOT_VERIFIED"
			complete := len(endpoints) > 0
			for _, endpoint := range endpoints {
				if endpoint.ReasonCode == "DNS_NOT_RUNNING" {
					complete = false
					row.ReasonCode = "DNS_NOT_RUNNING"
				}
				count := 0
				endpointFailed := false
				addresses := map[string]bool{}
				for _, probe := range endpoint.Probes {
					if probe.ProviderID != p.ID() {
						continue
					}
					count++
					if !probe.Verified {
						endpointFailed = true
						complete = false
						row.EnforcementState = "DEGRADED"
						row.ReasonCode = probe.FailureReason
						if probe.PolicyInvalidated {
							row.ReasonCode = "POLICY_EVIDENCE_INVALIDATED"
						}
						if row.ReasonCode == "" {
							row.ReasonCode = "TARGET_RESOLUTION_FAILED"
						}
					}
					if probe.Verified && !probe.NoAddress {
						addresses[probe.Hostname] = true
					}
					at := probe.CheckedAt
					if row.LastDNSCheckAt == nil || at.After(*row.LastDNSCheckAt) {
						row.LastDNSCheckAt = &at
					}
					if row.LastVerifiedAt == nil || at.Before(*row.LastVerifiedAt) {
						row.LastVerifiedAt = &at
					}
				}
				for _, host := range endpoint.PolicyConflicts {
					for _, expected := range p.Hosts {
						if host == expected {
							complete = false
							endpointFailed = true
							row.EnforcementState = "DEGRADED"
							row.ReasonCode = "POLICY_CONFLICT"
						}
					}
				}
				if count != len(p.Hosts)*4 {
					complete = false
				}
				if count == len(p.Hosts)*4 && !endpointFailed {
					for _, host := range p.Hosts {
						if !addresses[host] {
							complete = false
							row.EnforcementState = "DEGRADED"
							row.ReasonCode = "TARGET_NO_ADDRESS"
						}
					}
				}
			}
			if complete {
				row.DNSMappingVerified = true
				row.AdapterState = "ACTIVE_LOCAL"
				row.EnforcementState = "PARTIALLY_ENFORCED"
				row.ReasonCode = "DNS_MAPPING_VERIFIED_BROWSER_UNVERIFIED"
			} else {
				row.LastVerifiedAt = nil
			}
		} else if row.ConfiguredEnabled {
			row.ReasonCode = "PARENT_DISABLED"
		}
		out = append(out, row)
	}
	return out
}
