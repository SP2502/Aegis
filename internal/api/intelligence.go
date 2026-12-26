package api

import (
	"aegis-intelligence/pkg/dataset"
	"aegis/core/domain"
	"aegis/internal/config"
	"aegis/internal/intelligence"
	"aegis/transport/auth"
	"aegis/transport/protocol"
	"context"
)

func init() {
	for _, op := range []string{"intelligence.getStatus", "intelligence.getDatasetInfo", "intelligence.getCategories", "intelligence.getLastError", "protection.getCategories"} {
		permissions[op] = auth.Read
	}
	for _, op := range []string{"intelligence.lookupDomain", "intelligence.checkForUpdates", "intelligence.update", "protection.setCategoryEnabled"} {
		permissions[op] = auth.Administrative
	}
}
func (h *Handler) intelligence(ctx context.Context, r protocol.Request) (protocol.Response, bool) {
	fail := func(code, msg string) (protocol.Response, bool) {
		return protocol.Failure(r.RequestID, code, msg), true
	}
	ok := func(v any) (protocol.Response, bool) {
		return protocol.Response{ProtocolVersion: 1, RequestID: r.RequestID, Success: true, Result: v}, true
	}
	empty := func() bool { var v struct{}; return protocol.Decode(r.Payload, &v) == nil }
	switch r.Operation {
	case "intelligence.getStatus", "intelligence.getDatasetInfo", "intelligence.getLastError":
		if !empty() {
			return fail("INVALID_ARGUMENT", "Empty payload required")
		}
		if h.host.Intelligence == nil {
			return fail("DATASET_NOT_FOUND", "Dataset manager unavailable")
		}
		status := h.host.Intelligence.Status()
		if r.Operation == "intelligence.getDatasetInfo" {
			verification := h.host.Intelligence.VerifyActive()
			return ok(struct {
				intelligence.Status
				BundleVerified     bool   `json:"bundle_verified"`
				BundleVerification string `json:"bundle_verification"`
			}{Status: status, BundleVerified: verification == "VERIFIED", BundleVerification: verification})
		}
		return ok(status)
	case "intelligence.getCategories", "protection.getCategories":
		if !empty() {
			return fail("INVALID_ARGUMENT", "Empty payload required")
		}
		c := h.host.Configuration()
		return ok(map[string]any{"definitions": dataset.Categories, "settings": c.CategorySettings(), "enabled_mask": c.CategorySettings().Mask(), "policy_version": c.PolicyVersion})
	case "intelligence.checkForUpdates", "intelligence.update":
		if !empty() {
			return fail("INVALID_ARGUMENT", "Empty payload required")
		}
		if h.host.Intelligence == nil {
			return fail("UPDATE_UNAVAILABLE", "Dataset manager unavailable")
		}
		if e := h.host.Intelligence.RequestUpdate(); e != nil {
			return fail(e.Error(), "Update request unavailable or already queued")
		}
		return ok(map[string]any{"accepted": true, "status": "QUEUED"})
	case "intelligence.lookupDomain":
		var v struct {
			Domain string `json:"domain"`
		}
		if protocol.Decode(r.Payload, &v) != nil {
			return fail("INVALID_ARGUMENT", "Domain required")
		}
		host, e := domain.Normalize(v.Domain)
		if e != nil || host.Kind != domain.Name {
			return fail("INVALID_ARGUMENT", "Valid domain required")
		}
		if h.host.Intelligence == nil || !h.host.Intelligence.Status().Available {
			return fail("DATASET_NOT_FOUND", "No verified dataset loaded")
		}
		d, e := h.host.Engine.Evaluate(host.Value)
		if e != nil {
			return fail("INVALID_ARGUMENT", "Invalid domain")
		}
		return ok(map[string]any{"normalized_domain": host.Value, "category_mask": d.MatchedCategoryMask, "matched_enabled_categories": d.MatchedCategoryMask & d.ActiveCategoryMask, "dataset_version": d.DatasetVersion, "policy_action": d.Action, "reason_code": d.ReasonCode, "classification_is_safety_verdict": false})
	case "protection.setCategoryEnabled":
		var v struct {
			ExpectedVersion uint64 `json:"expected_version"`
			Category        string `json:"category"`
			Enabled         *bool  `json:"enabled"`
			ConfirmCooldown bool   `json:"confirm_cooldown,omitempty"`
		}
		if protocol.Decode(r.Payload, &v) != nil || v.Enabled == nil || v.ExpectedVersion == 0 {
			return fail("INVALID_ARGUMENT", "Category, enabled and version required")
		}
		if v.Category != "adult" && v.Category != "gambling" && v.Category != "malware" && v.Category != "phishing" {
			return fail("INVALID_ARGUMENT", "Unknown category")
		}
		if v.ConfirmCooldown {
			if v.Category != "adult" || *v.Enabled {
				return fail("INVALID_ARGUMENT", "Cooldown confirmation applies only to disabling the adult category")
			}
			version, err := h.host.DisableAdultFilterAfterCooldown(ctx, v.ExpectedVersion)
			if err != nil {
				return mapError(r.RequestID, err), true
			}
			return ok(Mutation{version, true})
		}
		if v.Category == "adult" && *v.Enabled {
			version, err := h.host.RestoreAdultProtection(ctx, v.ExpectedVersion)
			if err != nil {
				return mapError(r.RequestID, err), true
			}
			return ok(Mutation{version, version != v.ExpectedVersion})
		}
		result, e := h.mutate(ctx, v.ExpectedVersion, func(c *config.Config) error {
			s := c.CategorySettings()
			switch v.Category {
			case "adult":
				s.Adult = *v.Enabled
			case "gambling":
				s.Gambling = *v.Enabled
			case "malware":
				s.Malware = *v.Enabled
			case "phishing":
				s.Phishing = *v.Enabled
			}
			c.Categories = &s
			return nil
		})
		if e != nil {
			return mapError(r.RequestID, e), true
		}
		return ok(result)
	}
	return protocol.Response{}, false
}
func (h *Handler) intelligenceStatus() any {
	if h.host.Intelligence == nil {
		return map[string]any{"available": false}
	}
	return h.host.Intelligence.Status()
}

func (h *Handler) datasetAvailable() bool {
	return h.host.Intelligence != nil && h.host.Intelligence.Status().Available
}
func (h *Handler) networkStatus() any {
	if h.host.Network == nil {
		return map[string]any{"state": "UNAVAILABLE", "verified": false, "reason_code": "NO_NATIVE_NETWORK_BRIDGE"}
	}
	return h.host.Network.Status()
}

func (h *Handler) coverage() string {
	if h.host.Network != nil && h.host.Network.Status().Verified {
		return "WINDOWS_DNS_CLIENTS_PARTIAL"
	}
	return "LOCAL_DNS_CLIENTS_ONLY"
}
func (h *Handler) dnsCoverageState() string {
	if h.host.Network != nil && h.host.Network.Status().Verified {
		return "PARTIAL"
	}
	return dnsEnforcement(h.host.DNS.Running())
}
