package api

import (
	"aegis/bridge/networking"
	"aegis/transport/auth"
	"aegis/transport/protocol"
	"context"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"
)

type contractPlatform struct{ adapters []networking.Adapter }

func (p *contractPlatform) Discover(context.Context) ([]networking.Adapter, error) {
	return slices.Clone(p.adapters), nil
}
func (p *contractPlatform) Apply(_ context.Context, adapter networking.Adapter) error {
	for i := range p.adapters {
		if p.adapters[i].ID == adapter.ID && p.adapters[i].Family == adapter.Family {
			p.adapters[i] = adapter
			return nil
		}
	}
	return &networking.Error{Code: "NETWORK_CONFLICT"}
}
func (*contractPlatform) Privileged() bool { return true }

type cancelledPlatform struct{}

func (cancelledPlatform) Discover(context.Context) ([]networking.Adapter, error) {
	return nil, context.Canceled
}
func (cancelledPlatform) Apply(context.Context, networking.Adapter) error { return context.Canceled }
func (cancelledPlatform) Privileged() bool                                { return true }

type contractResolver struct{}

func (contractResolver) Prepare(context.Context, []string) error { return nil }
func (contractResolver) Verify(context.Context) error            { return nil }
func (contractResolver) VerifySystem(context.Context) error      { return nil }
func (contractResolver) Stop(context.Context) error              { return nil }

var frozenV1Operations = []string{
	"browser.getBlockSnapshot",
	"commitment.getStatus",
	"commitment.requestChange",
	"config.get",
	"config.update",
	"config.validate",
	"dns.getConfiguration",
	"dns.getStatus",
	"events.clear",
	"events.listRecent",
	"intelligence.checkForUpdates",
	"intelligence.getCategories",
	"intelligence.getDatasetInfo",
	"intelligence.getLastError",
	"intelligence.getStatus",
	"intelligence.lookupDomain",
	"intelligence.update",
	"module.getStatus",
	"module.setEnabled",
	"network.activate",
	"network.checkCompatibility",
	"network.deactivate",
	"network.getAdapters",
	"network.getRecoveryStatus",
	"network.getStatus",
	"network.prepareActivation",
	"network.recover",
	"network.verify",
	"protection.getCategories",
	"protection.getCoverage",
	"protection.getModules",
	"protection.getStatus",
	"protection.setCategoryEnabled",
	"rules.add",
	"rules.delete",
	"rules.list",
	"rules.test",
	"rules.update",
	"rules.validate",
	"safesearch.configure",
	"safesearch.getProviders",
	"safesearch.getStatus",
	"safesearch.verify",
	"system.getCapabilities",
	"system.getHealth",
	"system.getInfo",
	"system.getResources",
}

var frozenV1AdminOperations = map[string]bool{
	"commitment.getStatus":          true,
	"commitment.requestChange":      true,
	"config.get":                    true,
	"config.update":                 true,
	"config.validate":               true,
	"dns.getConfiguration":          true,
	"events.clear":                  true,
	"intelligence.checkForUpdates":  true,
	"intelligence.lookupDomain":     true,
	"intelligence.update":           true,
	"module.setEnabled":             true,
	"network.activate":              true,
	"network.checkCompatibility":    true,
	"network.deactivate":            true,
	"network.getAdapters":           true,
	"network.prepareActivation":     true,
	"network.recover":               true,
	"network.verify":                true,
	"protection.setCategoryEnabled": true,
	"rules.add":                     true,
	"rules.delete":                  true,
	"rules.list":                    true,
	"rules.test":                    true,
	"rules.update":                  true,
	"safesearch.configure":          true,
	"safesearch.verify":             true,
}

func TestFrozenV1OperationAndPermissionContract(t *testing.T) {
	if got := operationNames(); !slices.Equal(got, frozenV1Operations) {
		t.Fatalf("advertised operations changed\ngot:  %v\nwant: %v", got, frozenV1Operations)
	}
	if len(permissions) != len(frozenV1Operations)+1 {
		t.Fatalf("permission table has %d entries; want %d operations plus one reserved stub", len(permissions), len(frozenV1Operations))
	}
	if slices.Contains(frozenV1Operations, "events.subscribe") {
		t.Fatal("reserved stub advertised")
	}
	for _, operation := range frozenV1Operations {
		want := auth.Read
		if frozenV1AdminOperations[operation] {
			want = auth.Administrative
		}
		if got := permissions[operation]; got != want {
			t.Fatalf("%s permission changed: got %v want %v", operation, got, want)
		}
	}
	if permission, ok := permissions["events.subscribe"]; !ok || permission != auth.Read {
		t.Fatal("reserved stub permissions changed")
	}

	h, _ := fixture(t)
	unauthenticated := auth.Principal{}
	for operation, permission := range permissions {
		r := call(h, unauthenticated, operation, map[string]any{})
		if r.Success || r.Error == nil || r.Error.Code != "UNAUTHORIZED" {
			t.Fatalf("%s accepted unauthenticated caller: %#v", operation, r)
		}
		if permission != auth.Administrative {
			continue
		}
		r = call(h, user, operation, map[string]any{})
		if r.Success || r.Error == nil || r.Error.Code != "PERMISSION_REQUIRED" {
			t.Fatalf("%s accepted ordinary caller: %#v", operation, r)
		}
	}
}

func TestReleaseScopeDocumentMatchesFrozenContract(t *testing.T) {
	contents, err := os.ReadFile(filepath.Join("..", "..", "docs", "RELEASE_SCOPE_V1.md"))
	if err != nil {
		t.Fatal(err)
	}
	matches := regexp.MustCompile("(?m)^\\| `([^`]+)` \\| (Read|Admin) \\|").FindAllStringSubmatch(string(contents), -1)
	if len(matches) != len(frozenV1Operations) {
		t.Fatalf("scope documents %d operations; want %d", len(matches), len(frozenV1Operations))
	}
	documented := make(map[string]string, len(matches))
	for _, match := range matches {
		if _, duplicate := documented[match[1]]; duplicate {
			t.Fatal("duplicate operation in release scope", match[1])
		}
		documented[match[1]] = match[2]
	}
	for _, operation := range frozenV1Operations {
		want := "Read"
		if frozenV1AdminOperations[operation] {
			want = "Admin"
		}
		if got := documented[operation]; got != want {
			t.Fatalf("%s scope permission is %q; want %q", operation, got, want)
		}
	}
}

func TestV1ReadAndDiagnosticSurface(t *testing.T) {
	h, _ := fixture(t)
	tests := []struct {
		operation string
		principal auth.Principal
		payload   any
	}{
		{"system.getInfo", user, map[string]any{}},
		{"system.getResources", user, map[string]any{}},
		{"system.getCapabilities", user, map[string]any{}},
		{"system.getHealth", user, map[string]any{}},
		{"protection.getStatus", user, map[string]any{}},
		{"protection.getModules", user, map[string]any{}},
		{"protection.getCoverage", user, map[string]any{}},
		{"protection.getCategories", user, map[string]any{}},
		{"module.getStatus", user, map[string]any{"feature_id": "P01"}},
		{"rules.validate", user, map[string]any{"domain": "example.test", "match_scope": "EXACT", "category": "custom", "action": "BLOCK", "enabled": true}},
		{"dns.getStatus", user, map[string]any{}},
		{"safesearch.getStatus", user, map[string]any{}},
		{"safesearch.getProviders", user, map[string]any{}},
		{"intelligence.getCategories", user, map[string]any{}},
		{"intelligence.getStatus", user, map[string]any{}},
		{"intelligence.getDatasetInfo", user, map[string]any{}},
		{"intelligence.getLastError", user, map[string]any{}},
		{"events.listRecent", user, map[string]any{}},
		{"network.getStatus", user, map[string]any{}},
		{"network.getRecoveryStatus", user, map[string]any{}},
		{"rules.list", admin, map[string]any{"offset": 0, "limit": 200}},
		{"rules.test", admin, map[string]any{"domain": "example.test"}},
		{"dns.getConfiguration", admin, map[string]any{}},
		{"config.get", admin, map[string]any{}},
		{"config.validate", admin, map[string]any{}},
		{"commitment.getStatus", admin, map[string]any{}},
		{"events.clear", admin, map[string]any{}},
	}
	for _, tt := range tests {
		t.Run(tt.operation, func(t *testing.T) {
			r := call(h, tt.principal, tt.operation, tt.payload)
			if !r.Success || r.Error != nil || r.ProtocolVersion != protocol.Version || r.RequestID != "test" {
				t.Fatalf("unexpected response: %#v", r)
			}
		})
	}
}

func TestKnownOperationsReachCancellationBeforeDispatch(t *testing.T) {
	h, _ := fixture(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	for _, operation := range frozenV1Operations {
		payload, _ := json.Marshal(map[string]any{})
		r := h.Handle(ctx, admin, protocol.Request{ProtocolVersion: protocol.Version, RequestID: operation, Operation: operation, Payload: payload})
		if r.Success || r.Error == nil || r.Error.Code != "CANCELLED" {
			t.Fatalf("%s is not recognized before dispatch: %#v", operation, r)
		}
	}
}

// The API refuses network changes on other systems, even with a test platform.
func windowsOnly(t *testing.T) {
	t.Helper()
	if runtime.GOOS != "windows" {
		t.Skip("network operations require Windows")
	}
}

func TestNetworkOperationSurfaceWithInjectedPlatform(t *testing.T) {
	windowsOnly(t)
	h, _ := fixture(t)
	platform := &contractPlatform{adapters: []networking.Adapter{{
		ID: "{00000000-0000-0000-0000-000000000001}", Index: 7, Family: "IPv4",
		Servers: []string{"192.0.2.53"}, Mode: "AUTOMATIC", Active: true, Supported: true,
	}}}
	manager, err := networking.New(t.TempDir(), platform, contractResolver{})
	if err != nil {
		t.Fatal(err)
	}
	h.host.Network = manager

	for _, operation := range []string{"network.getStatus", "network.getRecoveryStatus", "network.getAdapters", "network.checkCompatibility"} {
		if r := call(h, admin, operation, map[string]any{}); !r.Success {
			t.Fatalf("%s failed: %#v", operation, r)
		}
	}
	prepared := call(h, admin, "network.prepareActivation", map[string]any{})
	journal, ok := prepared.Result.(networking.Journal)
	if !prepared.Success || !ok || journal.TransactionID == "" {
		t.Fatalf("prepare failed: %#v", prepared)
	}
	if r := call(h, admin, "network.activate", map[string]any{"transaction_id": journal.TransactionID, "consent": true}); !r.Success {
		t.Fatalf("activate failed: %#v", r)
	}
	if r := call(h, admin, "network.verify", map[string]any{}); !r.Success {
		t.Fatalf("verify failed: %#v", r)
	}
	if r := call(h, admin, "network.deactivate", map[string]any{"consent": true}); !r.Success {
		t.Fatalf("deactivate failed: %#v", r)
	}
	if r := call(h, admin, "network.recover", map[string]any{"consent": true}); !r.Success {
		t.Fatalf("recover failed: %#v", r)
	}
}

func TestLockedRecoveryCannotCancelPendingReattachment(t *testing.T) {
	windowsOnly(t)
	h, _ := fixture(t)
	platform := &contractPlatform{adapters: []networking.Adapter{{
		ID: "{00000000-0000-0000-0000-000000000001}", Index: 7, Family: "IPv4",
		Servers: []string{"192.0.2.53"}, Mode: "AUTOMATIC", Active: true, Supported: true,
	}}}
	manager, err := networking.New(t.TempDir(), platform, contractResolver{})
	if err != nil {
		t.Fatal(err)
	}
	h.host.Network = manager
	if !call(h, admin, "commitment.requestChange", map[string]any{"expected_version": 1, "command": "arm_partner", "secret": "fixture partner phrase"}).Success {
		t.Fatal("failed to arm Guard")
	}
	r := call(h, admin, "network.recover", map[string]any{"consent": true})
	if r.Success || r.Error.Code != "POLICY_LOCKED" {
		t.Fatalf("locked recovery with untouched DNS was accepted: %#v", r)
	}
}

func TestLockedActivationAlwaysSurvivesRestart(t *testing.T) {
	windowsOnly(t)
	h, _ := fixture(t)
	platform := &contractPlatform{adapters: []networking.Adapter{{
		ID: "{00000000-0000-0000-0000-000000000001}", Index: 7, Family: "IPv4",
		Servers: []string{"192.0.2.53"}, Mode: "AUTOMATIC", Active: true, Supported: true,
	}}}
	dir := t.TempDir()
	manager, err := networking.New(dir, platform, contractResolver{})
	if err != nil {
		t.Fatal(err)
	}
	h.host.Network = manager
	if !call(h, admin, "commitment.requestChange", map[string]any{"expected_version": 1, "command": "arm_partner", "secret": "fixture partner phrase"}).Success {
		t.Fatal("failed to arm Guard")
	}
	journal, ok := call(h, admin, "network.prepareActivation", map[string]any{}).Result.(networking.Journal)
	if !ok {
		t.Fatal("prepare failed")
	}
	if r := call(h, admin, "network.activate", map[string]any{"transaction_id": journal.TransactionID, "consent": true, "resume_on_restart": false}); !r.Success {
		t.Fatalf("activate failed: %#v", r)
	}
	var saved []byte
	filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && filepath.Ext(path) == ".json" {
			b, _ := os.ReadFile(path)
			saved = append(saved, b...)
		}
		return nil
	})
	if !strings.Contains(strings.ReplaceAll(string(saved), " ", ""), `"resume_on_restart":true`) {
		t.Fatalf("a locked attach must be kept across restarts: %s", saved)
	}
}

func TestNetworkCancellationHasStructuredError(t *testing.T) {
	windowsOnly(t)
	h, _ := fixture(t)
	manager, err := networking.New(t.TempDir(), cancelledPlatform{}, contractResolver{})
	if err != nil {
		t.Fatal(err)
	}
	h.host.Network = manager
	r := call(h, admin, "network.getAdapters", map[string]any{})
	if r.Success || r.Error == nil || r.Error.Code != "CANCELLED" {
		t.Fatalf("unexpected cancellation response: %#v", r)
	}
}

func TestEveryNonNetworkV1OperationDispatches(t *testing.T) {
	tests := []struct {
		operation string
		principal auth.Principal
		payload   func(*testing.T, *Handler) any
		wantCode  string
	}{
		{"browser.getBlockSnapshot", user, emptyPayload, "BROWSER_SNAPSHOT_UNAVAILABLE"},
		{"commitment.getStatus", admin, emptyPayload, ""},
		{"commitment.requestChange", admin, fixedPayload(map[string]any{"expected_version": 1, "command": "arm_cooldown", "hours": 2}), ""},
		{"config.get", admin, emptyPayload, ""},
		{"config.update", admin, fixedPayload(map[string]any{"expected_version": 1, "custom_enabled": false}), ""},
		{"config.validate", admin, emptyPayload, ""},
		{"dns.getConfiguration", admin, emptyPayload, ""},
		{"dns.getStatus", user, emptyPayload, ""},
		{"events.clear", admin, emptyPayload, ""},
		{"events.listRecent", user, emptyPayload, ""},
		{"intelligence.checkForUpdates", admin, emptyPayload, "UPDATE_UNAVAILABLE"},
		{"intelligence.getCategories", user, emptyPayload, ""},
		{"intelligence.getDatasetInfo", user, emptyPayload, ""},
		{"intelligence.getLastError", user, emptyPayload, ""},
		{"intelligence.getStatus", user, emptyPayload, ""},
		{"intelligence.lookupDomain", admin, fixedPayload(map[string]any{"domain": "example.test"}), "DATASET_NOT_FOUND"},
		{"intelligence.update", admin, emptyPayload, "UPDATE_UNAVAILABLE"},
		{"module.getStatus", user, fixedPayload(map[string]any{"feature_id": "P01"}), ""},
		{"module.setEnabled", admin, fixedPayload(map[string]any{"expected_version": 1, "feature_id": "P01", "enabled": false}), ""},
		{"protection.getCategories", user, emptyPayload, ""},
		{"protection.getCoverage", user, emptyPayload, ""},
		{"protection.getModules", user, emptyPayload, ""},
		{"protection.getStatus", user, emptyPayload, ""},
		{"protection.setCategoryEnabled", admin, fixedPayload(map[string]any{"expected_version": 1, "category": "adult", "enabled": false}), ""},
		{"rules.add", admin, fixedPayload(map[string]any{"expected_version": 1, "id": "dispatch-add", "domain": "add.example"}), ""},
		{"rules.delete", admin, ruleMutationPayload("delete"), ""},
		{"rules.list", admin, fixedPayload(map[string]any{"offset": 0, "limit": 200}), ""},
		{"rules.test", admin, fixedPayload(map[string]any{"domain": "example.test"}), ""},
		{"rules.update", admin, ruleMutationPayload("update"), ""},
		{"rules.validate", user, fixedPayload(map[string]any{"domain": "validate.example", "match_scope": "EXACT", "category": "custom", "action": "BLOCK", "enabled": true}), ""},
		{"safesearch.configure", admin, fixedPayload(map[string]any{"expected_version": 1, "enabled": true, "providers": []string{"google"}}), ""},
		{"safesearch.getProviders", user, emptyPayload, ""},
		{"safesearch.getStatus", user, emptyPayload, ""},
		{"safesearch.verify", admin, emptyPayload, ""},
		{"system.getCapabilities", user, emptyPayload, ""},
		{"system.getHealth", user, emptyPayload, ""},
		{"system.getInfo", user, emptyPayload, ""},
		{"system.getResources", user, emptyPayload, ""},
	}
	if len(tests)+9 != len(frozenV1Operations) {
		t.Fatalf("dispatch matrix covers %d operations; want %d", len(tests)+9, len(frozenV1Operations))
	}
	for _, tt := range tests {
		t.Run(tt.operation, func(t *testing.T) {
			h, _ := fixture(t)
			r := call(h, tt.principal, tt.operation, tt.payload(t, h))
			if tt.wantCode == "" {
				if !r.Success || r.Error != nil {
					t.Fatalf("expected success: %#v", r)
				}
				return
			}
			if r.Success || r.Error == nil || r.Error.Code != tt.wantCode {
				t.Fatalf("got %#v; want %s", r, tt.wantCode)
			}
		})
	}
}

func emptyPayload(*testing.T, *Handler) any { return map[string]any{} }

func fixedPayload(value any) func(*testing.T, *Handler) any {
	return func(*testing.T, *Handler) any { return value }
}

func ruleMutationPayload(kind string) func(*testing.T, *Handler) any {
	return func(t *testing.T, h *Handler) any {
		id := "dispatch-" + kind
		added := call(h, admin, "rules.add", map[string]any{"expected_version": 1, "id": id, "domain": kind + ".example"})
		if !added.Success {
			t.Fatalf("setup add failed: %#v", added)
		}
		if kind == "delete" {
			return map[string]any{"expected_version": 2, "id": id}
		}
		return map[string]any{"expected_version": 2, "id": id, "domain": "changed-" + kind + ".example", "match_scope": "EXACT", "category": "custom", "action": "BLOCK", "enabled": true}
	}
}
