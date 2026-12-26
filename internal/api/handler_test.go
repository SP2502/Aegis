package api

import (
	"aegis/core/policy"
	"aegis/internal/app"
	"aegis/internal/config"
	"aegis/transport/auth"
	"aegis/transport/protocol"
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"sync"
	"testing"
)

var admin = auth.Principal{Authenticated: true, ID: "admin", Interactive: true, Administrator: true, Elevated: true}
var user = auth.Principal{Authenticated: true, ID: "user", Interactive: true}

func fixture(t testing.TB) (*Handler, *config.Store) {
	t.Helper()
	store := config.NewStore(filepath.Join(t.TempDir(), "config.json"))
	c := config.Default()
	c.DNS.Upstream = "127.0.0.1:1053"
	if e := store.InitConfig(c); e != nil {
		t.Fatal(e)
	}
	h, e := app.NewManaged(store.Path, nil)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { h.Stop(context.Background()) })
	return New(h), store
}
func call(h *Handler, p auth.Principal, op string, v any) protocol.Response {
	b, _ := json.Marshal(v)
	return h.Handle(context.Background(), p, protocol.Request{ProtocolVersion: 1, RequestID: "test", Operation: op, Payload: b})
}
func TestMutationsUseRealCoreAndPersist(t *testing.T) {
	h, s := fixture(t)
	r := call(h, admin, "rules.add", map[string]any{"domain": "blocked.example", "expected_version": 1})
	if !r.Success {
		t.Fatal(r)
	}
	d, _ := h.host.Engine.Evaluate("sub.blocked.example")
	if d.Action != policy.Block || d.PolicyVersion != 2 {
		t.Fatal(d)
	}
	c, e := s.Load()
	if e != nil || c.PolicyVersion != 2 || len(c.Rules) != 2 {
		t.Fatal(c, e)
	}
	r = call(h, admin, "rules.delete", map[string]any{"domain": "blocked.example", "expected_version": 2})
	if !r.Success {
		t.Fatal(r)
	}
	d, _ = h.host.Engine.Evaluate("blocked.example")
	if d.Action != policy.Allow {
		t.Fatal(d)
	}
	if e = s.Update(func(c *config.Config) error { return nil }); !errors.Is(e, config.ErrRuntimeActive) {
		t.Fatal("offline write bypassed active host", e)
	}
}

func TestRuleMetadataPersistence(t *testing.T) {
	h, s := fixture(t)
	// Add rule with notes
	r := call(h, admin, "rules.add", map[string]any{
		"domain":           "manual-block.example",
		"notes":            "Testing manual block note",
		"expected_version": 1,
	})
	if !r.Success {
		t.Fatal(r)
	}
	// Verify listed rules contain notes and created_at
	listResp := call(h, admin, "rules.list", map[string]any{"offset": 0, "limit": 10})
	if !listResp.Success {
		t.Fatal(listResp)
	}
	var listData struct {
		Rules []Rule `json:"rules"`
	}
	b, _ := json.Marshal(listResp.Result)
	if err := json.Unmarshal(b, &listData); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, rule := range listData.Rules {
		if rule.Domain == "manual-block.example" {
			found = true
			if rule.Notes != "Testing manual block note" {
				t.Errorf("expected note %q, got %q", "Testing manual block note", rule.Notes)
			}
			if rule.CreatedAt == "" {
				t.Error("expected non-empty created_at timestamp")
			}
			break
		}
	}
	if !found {
		t.Fatal("rule not found in listing")
	}
	// Verify persisted in store
	cfg, err := s.Load()
	if err != nil {
		t.Fatal(err)
	}
	storeFound := false
	for _, rule := range cfg.Rules {
		if rule.Domain == "manual-block.example" {
			storeFound = true
			if rule.Notes != "Testing manual block note" || rule.CreatedAt == "" {
				t.Errorf("persisted rule mismatch: %+v", rule)
			}
			break
		}
	}
	if !storeFound {
		t.Fatal("persisted rule not found in store")
	}
}
func TestPermissionsErrorsAndNoFakeEnforcement(t *testing.T) {
	h, _ := fixture(t)
	for _, op := range []string{"rules.add", "rules.list", "config.get", "module.setEnabled", "commitment.requestChange", "intelligence.update", "protection.setCategoryEnabled", "network.activate", "network.recover"} {
		r := call(h, user, op, map[string]any{})
		if r.Success || r.Error.Code != "PERMISSION_REQUIRED" {
			t.Fatal(op, r)
		}
	}
	if r := call(h, user, "system.getHealth", map[string]any{}); !r.Success {
		t.Fatal(r)
	}
	r := call(h, admin, "rules.add", map[string]any{"domain": "x.example", "expected_version": 1, "is_admin": true})
	if r.Success || r.Error.Code != "INVALID_ARGUMENT" {
		t.Fatal(r)
	}
	if r := call(h, admin, "events.subscribe", map[string]any{}); r.Success || r.Error.Code != "NOT_IMPLEMENTED" {
		t.Fatal(r)
	}
	if r := call(h, user, "unknown.operation", map[string]any{}); r.Success || r.Error.Code != "UNSUPPORTED" {
		t.Fatal(r)
	}
	for _, m := range h.Modules() {
		if m.SystemWideEnforced {
			t.Fatal("fake system coverage")
		}
	}
}
func TestConcurrentCASAndInvalidUpdate(t *testing.T) {
	h, s := fixture(t)
	var wg sync.WaitGroup
	results := make(chan protocol.Response, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results <- call(h, admin, "config.update", map[string]any{"expected_version": 1, "custom_enabled": false})
		}()
	}
	wg.Wait()
	close(results)
	success := 0
	for r := range results {
		if r.Success {
			success++
		} else if r.Error.Code != "CONFLICT" {
			t.Fatal(r)
		}
	}
	if success != 1 {
		t.Fatal(success)
	}
	bad := call(h, admin, "safesearch.configure", map[string]any{"expected_version": 2, "enabled": true, "providers": []string{"unknown"}})
	if bad.Success {
		t.Fatal(bad)
	}
	c, _ := s.Load()
	if c.PolicyVersion != 2 {
		t.Fatal("invalid write published")
	}
	r := call(h, admin, "rules.update", map[string]any{"expected_version": 2, "id": "example-explicit", "domain": "changed.example"})
	if r.Success || r.Error.Code != "CONFLICT" {
		t.Fatal("example source was modified", r)
	}
}
func TestRestartPersistence(t *testing.T) {
	h, s := fixture(t)
	if r := call(h, admin, "rules.add", map[string]any{"expected_version": 1, "domain": "restart.example"}); !r.Success {
		t.Fatal(r)
	}
	h.host.Stop(context.Background())
	next, e := app.NewManaged(s.Path, nil)
	if e != nil {
		t.Fatal(e)
	}
	defer next.Stop(context.Background())
	d, _ := next.Engine.Evaluate("restart.example")
	if d.Action != policy.Block || d.PolicyVersion != 2 {
		t.Fatal(d)
	}
}
func BenchmarkReadAPI(b *testing.B) {
	h, _ := fixture(b)
	payload := map[string]any{}
	b.ReportAllocs()
	for b.Loop() {
		call(h, user, "system.getHealth", payload)
	}
}
func BenchmarkRuleUpdate(b *testing.B) {
	h, _ := fixture(b)
	version := uint64(1)
	on := false
	b.ReportAllocs()
	for b.Loop() {
		r := call(h, admin, "config.update", map[string]any{"expected_version": version, "custom_enabled": on})
		if !r.Success {
			b.Fatal(r)
		}
		version++
		on = !on
	}
}
func BenchmarkRuleAddDeletePair(b *testing.B) {
	h, _ := fixture(b)
	version := uint64(1)
	b.ReportAllocs()
	for b.Loop() {
		r := call(h, admin, "rules.add", map[string]any{"expected_version": version, "domain": "benchmark.example"})
		if !r.Success {
			b.Fatal(r)
		}
		version++
		r = call(h, admin, "rules.delete", map[string]any{"expected_version": version, "domain": "benchmark.example"})
		if !r.Success {
			b.Fatal(r)
		}
		version++
	}
}
