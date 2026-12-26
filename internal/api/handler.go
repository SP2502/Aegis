package api

import (
	"aegis/core/domain"
	"aegis/core/policy"
	"aegis/core/safesearch"
	"aegis/internal/app"
	"aegis/internal/config"
	"aegis/transport/auth"
	"aegis/transport/protocol"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"runtime"
	"sync/atomic"
	"time"
)

type Handler struct {
	host  *app.Host
	state atomic.Value
}

func New(h *app.Host) *Handler       { x := &Handler{host: h}; x.state.Store("CREATED"); return x }
func (h *Handler) SetState(s string) { h.state.Store(s) }

var permissions = map[string]auth.Permission{
	"system.getInfo": auth.Read, "system.getResources": auth.Read, "system.getCapabilities": auth.Read, "system.getHealth": auth.Read,
	"protection.getStatus": auth.Read, "protection.getModules": auth.Read, "protection.getCoverage": auth.Read,
	"module.getStatus": auth.Read, "module.setEnabled": auth.Administrative,
	"rules.list": auth.Administrative, "rules.add": auth.Administrative, "rules.update": auth.Administrative, "rules.delete": auth.Administrative, "rules.validate": auth.Read, "rules.test": auth.Administrative,
	"dns.getStatus": auth.Read, "dns.getConfiguration": auth.Administrative,
	"safesearch.getStatus": auth.Read, "safesearch.getProviders": auth.Read, "safesearch.configure": auth.Administrative, "safesearch.verify": auth.Administrative,
	"config.get": auth.Administrative, "config.update": auth.Administrative, "config.validate": auth.Administrative,
	"commitment.getStatus": auth.Administrative, "commitment.requestChange": auth.Administrative,
	"events.listRecent": auth.Read, "events.clear": auth.Administrative, "events.subscribe": auth.Read,
	"browser.getBlockSnapshot": auth.Read,
}

func (h *Handler) Modules() []Module {
	ss := h.host.Status()
	out := make([]Module, 0, len(ss))
	for _, s := range ss {
		enforcement := s.EnforcementStatus
		if s.FeatureID == "P01" || s.FeatureID == "P02" {
			if !s.ConfiguredEnabled {
				enforcement = "DISABLED"
			} else if h.host.Network != nil && h.host.Network.Status().Verified {
				enforcement = "PARTIAL"
			} else if h.host.DNS.Running() {
				enforcement = "DEVELOPMENT_ONLY"
			} else {
				enforcement = "UNAVAILABLE"
			}
		}
		out = append(out, Module{s.FeatureID, s.ConfiguredEnabled, string(s.RuntimeStatus), enforcement, s.PlatformSupport, s.LastVerifiedAt, s.ReasonCode, false})
	}
	return out
}
func (h *Handler) Handle(ctx context.Context, p auth.Principal, r protocol.Request) protocol.Response {
	fail := func(code, msg string) protocol.Response { return protocol.Failure(r.RequestID, code, msg) }
	if r.ProtocolVersion != protocol.Version {
		return fail("PROTOCOL_VERSION_MISMATCH", "Protocol version 1 required")
	}
	permission, known := permissions[r.Operation]
	if !known {
		permission = auth.Read
	}
	if e := auth.Authorize(p, permission); e != nil {
		return fail(e.Code, e.Message)
	}
	if !known {
		return fail("UNSUPPORTED", "Unknown operation")
	}
	if e := ctx.Err(); e != nil {
		return fail("CANCELLED", "Request cancelled")
	}
	if response, handled := h.intelligence(ctx, r); handled {
		return response
	}
	if response, handled := h.network(ctx, r); handled {
		return response
	}
	var result any
	var err error
	empty := func() bool { var v struct{}; return protocol.Decode(r.Payload, &v) == nil }
	switch r.Operation {
	case "system.getInfo":
		if !empty() {
			return fail("INVALID_ARGUMENT", "Empty payload required")
		}
		result = struct {
			Product         string `json:"product"`
			Version         string `json:"version"`
			Platform        string `json:"platform"`
			ServiceState    string `json:"service_state"`
			ProtocolVersion int    `json:"protocol_version"`
		}{"AEGIS", "0.1.0", runtime.GOOS, h.state.Load().(string), 1}
	case "system.getResources":
		if !empty() {
			return fail("INVALID_ARGUMENT", "Empty payload required")
		}
		var memory runtime.MemStats
		runtime.ReadMemStats(&memory)
		result = map[string]any{"sampled_at": time.Now().UTC(), "go_heap_alloc_bytes": memory.HeapAlloc, "go_heap_sys_bytes": memory.HeapSys, "go_stack_inuse_bytes": memory.StackInuse, "go_goroutines": runtime.NumGoroutine(), "scope": "GO_RUNTIME_NOT_PROCESS_PRIVATE_MEMORY"}
	case "system.getCapabilities":
		if !empty() {
			return fail("INVALID_ARGUMENT", "Empty payload required")
		}
		result = map[string]any{"protocol_version": 1, "control_transport": "LOCAL_OS_IPC", "system_dns_attachment": runtime.GOOS == "windows", "native_network_qualification": "UNVERIFIED", "domain_category_classification": h.datasetAvailable(), "safesearch_rewrite": true, "content_classification": false, "event_streaming": false, "administrative_mutations_require_elevation": true, "supported_operations": operationNames(), "not_implemented_operations": []string{"events.subscribe"}}
	case "system.getHealth":
		if !empty() {
			return fail("INVALID_ARGUMENT", "Empty payload required")
		}
		health := h.host.Health()
		result = map[string]any{"service_state": h.state.Load(), "service_pid": os.Getpid(), "runtime_status": string(health.State), "reason_code": health.ReasonCode, "system_wide_enforced": false, "dns_running": h.host.DNS.Running(), "dns_listener": h.host.DNS.Address(), "network": h.networkStatus(), "intelligence": h.intelligenceStatus()}
	case "protection.getStatus", "protection.getModules", "protection.getCoverage":
		if !empty() {
			return fail("INVALID_ARGUMENT", "Empty payload required")
		}
		coverage := map[string]any{"modules": h.Modules(), "system_wide_enforced": false, "coverage": h.coverage(), "intelligence": h.intelligenceStatus(), "network": h.networkStatus()}
		if r.Operation == "protection.getCoverage" {
			coverage["guard"] = h.guardSummary()
		}
		result = coverage
	case "module.getStatus":
		var v struct {
			FeatureID string `json:"feature_id"`
		}
		if protocol.Decode(r.Payload, &v) != nil {
			return fail("INVALID_ARGUMENT", "Invalid module payload")
		}
		found := false
		for _, m := range h.Modules() {
			if m.FeatureID == v.FeatureID {
				result = m
				found = true
				break
			}
		}
		if !found {
			return fail("UNSUPPORTED", "Unknown module")
		}
	case "module.setEnabled":
		var v struct {
			ExpectedVersion uint64 `json:"expected_version"`
			FeatureID       string `json:"feature_id"`
			Enabled         *bool  `json:"enabled"`
		}
		if protocol.Decode(r.Payload, &v) != nil || v.Enabled == nil || v.ExpectedVersion == 0 {
			return fail("INVALID_ARGUMENT", "Version, feature and enabled required")
		}
		if v.FeatureID != "P01" && v.FeatureID != "P02" && v.FeatureID != "P01-A" {
			return fail("NOT_IMPLEMENTED", "Module configuration unavailable")
		}
		result, err = h.mutate(ctx, v.ExpectedVersion, func(c *config.Config) error {
			switch v.FeatureID {
			case "P01":
				c.ExplicitEnabled = *v.Enabled
				if c.Categories != nil {
					c.Categories.Adult = *v.Enabled
				}
			case "P02":
				c.CustomEnabled = *v.Enabled
			case "P01-A":
				c.SafeSearch.Enabled = *v.Enabled
			}
			return nil
		})
	case "rules.list":
		var v struct {
			Offset int `json:"offset"`
			Limit  int `json:"limit"`
		}
		if protocol.Decode(r.Payload, &v) != nil {
			return fail("INVALID_ARGUMENT", "Invalid pagination")
		}
		if v.Limit == 0 {
			v.Limit = 100
		}
		c := h.host.Configuration()
		if v.Offset < 0 || v.Offset > len(c.Rules) || v.Limit < 1 || v.Limit > 200 {
			return fail("INVALID_ARGUMENT", "Pagination outside bounds")
		}
		end := v.Offset + v.Limit
		if end > len(c.Rules) {
			end = len(c.Rules)
		}
		rr := make([]Rule, 0, end-v.Offset)
		for _, rule := range c.Rules[v.Offset:end] {
			rr = append(rr, ruleView(rule))
		}
		next := -1
		if end < len(c.Rules) {
			next = end
		}
		result = map[string]any{"rules": rr, "policy_version": c.PolicyVersion, "next_offset": next}
	case "rules.add", "rules.update":
		var v RuleWrite
		if protocol.Decode(r.Payload, &v) != nil || v.ExpectedVersion == 0 {
			return fail("INVALID_ARGUMENT", "Invalid rule payload or version")
		}
		result, err = h.writeRule(ctx, r.Operation == "rules.update", v)
	case "rules.delete":
		var v struct {
			ExpectedVersion uint64 `json:"expected_version"`
			ID              string `json:"id"`
			Domain          string `json:"domain"`
		}
		if protocol.Decode(r.Payload, &v) != nil || v.ExpectedVersion == 0 || (v.ID == "") == (v.Domain == "") {
			return fail("INVALID_ARGUMENT", "Version and exactly one rule identifier required")
		}
		if v.Domain != "" {
			d, e := domain.Normalize(v.Domain)
			if e != nil || d.Kind != domain.Name {
				return fail("INVALID_ARGUMENT", "Invalid domain")
			}
			v.Domain = d.Value
		}
		result, err = h.mutate(ctx, v.ExpectedVersion, func(c *config.Config) error {
			index := -1
			for i, rule := range c.Rules {
				d, _ := domain.Normalize(rule.Domain)
				if rule.Source == "user" && (v.ID != "" && rule.ID == v.ID || v.Domain != "" && d.Value == v.Domain) {
					if index >= 0 {
						return config.ErrConflict
					}
					index = i
				}
			}
			if index < 0 {
				return errNotFound
			}
			c.Rules = append(c.Rules[:index], c.Rules[index+1:]...)
			return nil
		})
	case "rules.validate":
		var v RuleWrite
		if protocol.Decode(r.Payload, &v) != nil {
			return fail("INVALID_ARGUMENT", "Invalid rule payload")
		}
		_, err = makeRule(v)
		result = map[string]bool{"valid": true}
	case "browser.getBlockSnapshot":
		if !empty() {
			return fail("INVALID_ARGUMENT", "Empty payload required")
		}
		snapshot, e := h.browserBlockSnapshot()
		if e != nil {
			return fail("BROWSER_SNAPSHOT_UNAVAILABLE", e.Error())
		}
		result = snapshot
	case "rules.test":
		var v struct {
			Domain string `json:"domain"`
		}
		if protocol.Decode(r.Payload, &v) != nil {
			return fail("INVALID_ARGUMENT", "Invalid test payload")
		}
		d, e := h.host.Engine.Evaluate(v.Domain)
		err = e
		result = map[string]any{"action": string(d.Action), "feature_id": d.FeatureID, "reason_code": d.ReasonCode, "matched_rule_id": d.MatchedRuleID, "policy_version": d.PolicyVersion, "enforcement_requirement": d.EnforcementRequirement, "matched_category_mask": d.MatchedCategoryMask, "active_category_mask": d.ActiveCategoryMask, "dataset_version": d.DatasetVersion, "redirect_target": d.RedirectTarget, "provider_id": d.ProviderID, "enforcement": "NOT_EVALUATED_BY_POLICY_TEST"}
	case "dns.getStatus":
		if !empty() {
			return fail("INVALID_ARGUMENT", "Empty payload required")
		}
		m := h.host.DNS.Metrics()
		udp, tcp := h.host.DNS.VerifyLocal(ctx)
		result = map[string]any{"running": h.host.DNS.Running(), "system_wide_enforced": false, "enforcement_status": h.dnsCoverageState(), "network": h.networkStatus(), "counter_scope": "DEVELOPMENT_LISTENER", "upstream_failed": h.host.DNS.UpstreamFailed(), "received": m.Received, "blocked": m.Blocked, "upstream_failures": m.UpstreamFailures, "dropped": m.Dropped, "listener": h.host.DNS.Address(), "loopback_udp_verified": udp, "loopback_tcp_verified": tcp}
	case "dns.getConfiguration":
		if !empty() {
			return fail("INVALID_ARGUMENT", "Empty payload required")
		}
		result = dnsView(h.host.Configuration().DNS)
	case "safesearch.getStatus":
		if !empty() {
			return fail("INVALID_ARGUMENT", "Empty payload required")
		}
		result = h.host.SafeSearchStatus()
	case "safesearch.verify":
		if !empty() {
			return fail("INVALID_ARGUMENT", "Empty payload required")
		}
		result = h.host.VerifySafeSearch(ctx)
	case "safesearch.getProviders":
		if !empty() {
			return fail("INVALID_ARGUMENT", "Empty payload required")
		}
		result = providerViews()
	case "safesearch.configure":
		var v struct {
			ExpectedVersion uint64   `json:"expected_version"`
			Enabled         *bool    `json:"enabled"`
			Providers       []string `json:"providers"`
			ConfirmApproval bool     `json:"confirm_approval,omitempty"`
		}
		if protocol.Decode(r.Payload, &v) != nil || v.ExpectedVersion == 0 || v.Enabled == nil {
			return fail("INVALID_ARGUMENT", "Invalid SafeSearch configuration")
		}
		version, writeErr := h.host.ConfigureSafeSearch(ctx, v.ExpectedVersion, safesearch.Config{Enabled: *v.Enabled, Providers: v.Providers}, v.ConfirmApproval)
		if version != 0 {
			result = Mutation{version, version != v.ExpectedVersion}
		}
		err = writeErr
	case "config.get":
		if !empty() {
			return fail("INVALID_ARGUMENT", "Empty payload required")
		}
		result = configView(h.host.Configuration())
	case "config.validate":
		if !empty() {
			return fail("INVALID_ARGUMENT", "Empty payload required")
		}
		err = h.host.Configuration().Validate()
		result = map[string]any{"valid": err == nil, "scope": "ACTIVE_RUNTIME_CONFIGURATION"}
	case "config.update":
		var v struct {
			ExpectedVersion uint64 `json:"expected_version"`
			ExplicitEnabled *bool  `json:"explicit_enabled"`
			CustomEnabled   *bool  `json:"custom_enabled"`
		}
		if protocol.Decode(r.Payload, &v) != nil || v.ExpectedVersion == 0 || (v.ExplicitEnabled == nil && v.CustomEnabled == nil) {
			return fail("INVALID_ARGUMENT", "Supported setting and version required")
		}
		result, err = h.mutate(ctx, v.ExpectedVersion, func(c *config.Config) error {
			if v.ExplicitEnabled != nil {
				c.ExplicitEnabled = *v.ExplicitEnabled
				if c.Categories != nil {
					c.Categories.Adult = *v.ExplicitEnabled
				}
			}
			if v.CustomEnabled != nil {
				c.CustomEnabled = *v.CustomEnabled
			}
			return nil
		})
	case "commitment.getStatus":
		if !empty() {
			return fail("INVALID_ARGUMENT", "Empty payload required")
		}
		guard, _ := h.host.CommitmentSnapshot()
		result = guardView(guard)
	case "commitment.requestChange":
		return h.commitmentChange(ctx, r)
	case "events.listRecent":
		if !empty() {
			return fail("INVALID_ARGUMENT", "Empty payload required")
		}
		rr := []Event{}
		for _, e := range h.host.Events.Recent() {
			rr = append(rr, Event{Type: e.Type, At: e.At, FeatureID: e.FeatureID, ReasonCode: e.ReasonCode})
		}
		result = rr
	case "events.clear":
		if !empty() {
			return fail("INVALID_ARGUMENT", "Empty payload required")
		}
		h.host.Events.Clear()
		result = map[string]bool{"cleared": true}
	case "events.subscribe":
		return fail("NOT_IMPLEMENTED", "Streaming is not implemented")
	}
	if err != nil {
		response := mapError(r.RequestID, err)
		if result != nil {
			response.Result = result
		}
		return response
	}
	return protocol.Response{ProtocolVersion: 1, RequestID: r.RequestID, Success: true, Result: result}
}

var errNotFound = errors.New("rule not found")

func mapError(id string, e error) protocol.Response {
	code, msg := "INVALID_ARGUMENT", "Invalid configuration or rule"
	switch {
	case errors.Is(e, app.ErrLocked):
		code, msg = "POLICY_LOCKED", "Commitment restrictions are active"
	case errors.Is(e, config.ErrConflict), errors.Is(e, config.ErrBusy):
		code, msg = "CONFLICT", "Configuration changed or is busy"
	case errors.Is(e, errNotFound):
		code, msg = "NOT_FOUND", "Rule not found"
	case errors.Is(e, app.ErrPersistence):
		code, msg = "PERSISTENCE_FAILED", "Update not applied; storage failed"
	case errors.Is(e, app.ErrRestartRequired):
		code, msg = "RESTART_REQUIRED", "DNS configuration requires restart"
	case errors.Is(e, context.Canceled), errors.Is(e, context.DeadlineExceeded):
		code, msg = "CANCELLED", "Request cancelled"
	}
	var ce *config.CommitError
	if errors.As(e, &ce) && ce.Committed {
		r := protocol.Failure(id, "PERSISTENCE_UNCERTAIN", "Update applied; durable storage confirmation failed")
		r.Error.Committed = true
		return r
	}
	return protocol.Failure(id, code, msg)
}
func (h *Handler) mutate(ctx context.Context, v uint64, fn func(*config.Config) error) (any, error) {
	version, e := h.host.Mutate(ctx, v, fn)
	if version == 0 {
		return nil, e
	}
	return Mutation{version, true}, e
}
func makeRule(v RuleWrite) (policy.Rule, error) {
	d, e := domain.Normalize(v.Domain)
	if e != nil || d.Kind != domain.Name {
		return policy.Rule{}, fmt.Errorf("invalid domain")
	}
	if v.MatchScope == "" {
		v.MatchScope = "SUBDOMAINS"
	}
	if v.Action == "" {
		v.Action = "BLOCK"
	}
	if v.Category == "" {
		v.Category = "custom"
	}
	if v.ID == "" {
		v.ID = fmt.Sprintf("user:%x", sha256.Sum256([]byte(d.Value)))
	}
	enabled := true
	if v.Enabled != nil {
		enabled = *v.Enabled
	}
	createdAt := v.CreatedAt
	if createdAt == "" {
		createdAt = time.Now().UTC().Format(time.RFC3339)
	}
	r := policy.Rule{ID: v.ID, Domain: d.Value, Scope: policy.Scope(v.MatchScope), Category: v.Category, Action: policy.Action(v.Action), Source: "user", Enabled: enabled, Revision: 1, Notes: v.Notes, CreatedAt: createdAt}
	return r, r.Validate()
}
func (h *Handler) writeRule(ctx context.Context, update bool, v RuleWrite) (any, error) {
	if update && v.ID == "" {
		return nil, fmt.Errorf("rule ID required")
	}
	r, e := makeRule(v)
	if e != nil {
		return nil, e
	}
	if !update && h.host.Configuration().Commitment.Locked() {
		version, err := h.host.AddBlock(ctx, v.ExpectedVersion, r)
		if version == 0 {
			return nil, err
		}
		return Mutation{version, true}, err
	}
	return h.mutate(ctx, v.ExpectedVersion, func(c *config.Config) error {
		for i, old := range c.Rules {
			if old.ID == r.ID {
				if !update || old.Source != "user" || old.Revision == ^uint64(0) {
					return config.ErrConflict
				}
				r.Revision = old.Revision + 1
				if r.Notes == "" && old.Notes != "" {
					r.Notes = old.Notes
				}
				if old.CreatedAt != "" {
					r.CreatedAt = old.CreatedAt
				}
				c.Rules[i] = r
				return nil
			}
		}
		if update {
			return errNotFound
		}
		c.Rules = append(c.Rules, r)
		return nil
	})
}

func dnsEnforcement(running bool) string {
	if running {
		return "DEVELOPMENT_ONLY"
	}
	return "UNAVAILABLE"
}
