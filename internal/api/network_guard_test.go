//go:build windows

package api

import (
	"aegis/bridge/networking"
	"context"
	"errors"
	"path/filepath"
	"testing"
)

type guardPlatform struct{ adapters []networking.Adapter }

func (p *guardPlatform) Discover(context.Context) ([]networking.Adapter, error) {
	return append([]networking.Adapter(nil), p.adapters...), nil
}
func (p *guardPlatform) Privileged() bool { return true }
func (p *guardPlatform) Apply(_ context.Context, a networking.Adapter) error {
	p.adapters[0] = a
	return nil
}

type guardResolver struct{ broken bool }

func (r *guardResolver) Prepare(context.Context, []string) error { return nil }
func (r *guardResolver) Stop(context.Context) error              { return nil }
func (r *guardResolver) Verify(context.Context) error {
	if r.broken {
		return errors.New("upstream unreachable")
	}
	return nil
}
func (r *guardResolver) VerifySystem(context.Context) error { return nil }

func TestLockedRecoveryOnlyWhenDNSIsBroken(t *testing.T) {
	h, _ := fixture(t)
	platform := &guardPlatform{adapters: []networking.Adapter{{ID: "a", Index: 1, Family: "IPv4", Mode: "STATIC", Servers: []string{"192.0.2.1"}, Active: true, Supported: true}}}
	resolver := &guardResolver{}
	manager, err := networking.New(filepath.Join(t.TempDir(), "network"), platform, resolver)
	if err != nil {
		t.Fatal(err)
	}
	h.host.Network = manager
	ctx := context.Background()
	journal, err := manager.Prepare(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err = manager.Activate(ctx, journal.TransactionID, true); err != nil {
		t.Fatal(err)
	}
	if _, err = h.host.ArmCooldown(ctx, 1, 2); err != nil {
		t.Fatal(err)
	}
	for _, op := range []string{"network.recover", "network.deactivate"} {
		r := call(h, admin, op, map[string]any{"consent": true})
		if r.Success || r.Error.Code != "POLICY_LOCKED" || platform.adapters[0].Servers[0] != "127.0.0.1" {
			t.Fatalf("%s detached a healthy locked install: %+v", op, r)
		}
	}
	resolver.broken = true
	if r := call(h, admin, "network.recover", map[string]any{"consent": true}); !r.Success {
		t.Fatal(r.Error)
	}
	if platform.adapters[0].Servers[0] != "192.0.2.1" {
		t.Fatal("original DNS was not restored", platform.adapters[0].Servers)
	}
}
