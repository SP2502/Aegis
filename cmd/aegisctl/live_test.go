package main

import (
	"aegis/core/commitment"
	"aegis/core/policy"
	"aegis/internal/api"
	"aegis/internal/app"
	"aegis/internal/config"
	"aegis/transport/auth"
	"aegis/transport/protocol"
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"testing"
	"time"
)

type directCaller struct {
	h *api.Handler
	p auth.Principal
}

func (c directCaller) Call(ctx context.Context, op string, payload any) (protocol.Response, error) {
	b, _ := json.Marshal(payload)
	r := c.h.Handle(ctx, c.p, protocol.Request{ProtocolVersion: 1, RequestID: "cli", Operation: op, Payload: b})
	if !r.Success {
		return r, r.Error
	}
	return r, nil
}

func TestLiveCLIConsumesAdultCooldownWithPolicyWrite(t *testing.T) {
	for _, tc := range []struct {
		name     string
		age      time.Duration
		conflict bool
	}{
		{name: "pending", age: time.Hour},
		{name: "ready", age: 2*time.Hour + time.Minute},
		{name: "storage conflict", age: 2*time.Hour + time.Minute, conflict: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := config.NewStore(filepath.Join(t.TempDir(), "config.json"))
			initial := config.Default()
			initial.DNS.Upstream = "127.0.0.1:9"
			initial.SafeSearch.Enabled = true
			initial.SafeSearch.Providers = []string{"google"}
			requested := time.Now().UTC().Add(-tc.age)
			if err := initial.Commitment.ArmCooldown(requested, 2); err != nil {
				t.Fatal(err)
			}
			if err := initial.Commitment.RequestCooldown(requested, commitment.DisableAdultFilter, initial.PolicyVersion); err != nil {
				t.Fatal(err)
			}
			if err := store.InitConfig(initial); err != nil {
				t.Fatal(err)
			}
			host, err := app.NewManaged(store.Path, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer host.Stop(context.Background())
			caller := directCaller{api.New(host), auth.Principal{
				Authenticated: true, ID: "admin", Interactive: true, Administrator: true, Elevated: true,
			}}
			disable := []string{"protection", "disable", "adult"}
			if err = executeLive(caller, "", "", false, disable); !isResponseCode(err, "POLICY_LOCKED") {
				t.Fatalf("ordinary switch consumed a cooldown: %v", err)
			}
			confirmed := append(disable, "--confirm-cooldown")
			caller.p.Elevated = false
			if err = executeLive(caller, "", "", false, confirmed); !isResponseCode(err, "PERMISSION_REQUIRED") {
				t.Fatalf("unelevated caller reached confirmation: %v", err)
			}
			caller.p.Elevated = true
			if tc.conflict {
				external := config.Clone(initial)
				external.PolicyVersion++
				if err := store.CompareAndSwap(initial, external); err != nil {
					t.Fatal(err)
				}
			}
			err = executeLive(caller, "", "", false, confirmed)
			saved, loadErr := store.Load()
			if loadErr != nil {
				t.Fatal(loadErr)
			}
			if tc.name == "pending" {
				if !isResponseCode(err, "POLICY_LOCKED") || saved.PolicyVersion != initial.PolicyVersion ||
					saved.Commitment != initial.Commitment || !saved.CategorySettings().Adult {
					t.Fatalf("early attempt changed persisted policy: %v, %+v", err, saved)
				}
				return
			}
			if tc.conflict {
				runtime := host.Configuration()
				if !isResponseCode(err, "CONFLICT") || saved.Commitment != initial.Commitment ||
					runtime.Commitment != initial.Commitment || !runtime.CategorySettings().Adult {
					t.Fatalf("failed write spent the approval or changed policy: %v, %+v", err, runtime)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if saved.PolicyVersion != initial.PolicyVersion+1 || saved.CategorySettings().Adult ||
				saved.Commitment.State != commitment.Active || !saved.Commitment.ReadyAt.IsZero() {
				t.Fatalf("approval and change were not committed together: %+v", saved)
			}
			if host.Configuration().CategorySettings().Adult {
				t.Fatal("change was saved without updating runtime policy")
			}
			decision, err := host.Engine.Evaluate("www.google.com")
			if err != nil || decision.Action != policy.Redirect {
				t.Fatalf("adult category confirmation affected SafeSearch: %v, %v", decision, err)
			}
			if err = executeLive(caller, "", "", false, confirmed); !isResponseCode(err, "POLICY_LOCKED") {
				t.Fatalf("approval could be reused: %v", err)
			}
		})
	}
}

func isResponseCode(err error, code string) bool {
	var response *protocol.Error
	return errors.As(err, &response) && response.Code == code
}

func TestLiveSafeSearchGuardApproval(t *testing.T) {
	for _, mode := range []string{"cooldown waiting", "cooldown ready", "partner", "unrelated approval"} {
		t.Run(mode, func(t *testing.T) {
			store := config.NewStore(filepath.Join(t.TempDir(), "config.json"))
			cfg := config.Default()
			cfg.DNS.Upstream = "127.0.0.1:9"
			cfg.SafeSearch.Enabled = true
			cfg.SafeSearch.Providers = []string{"google", "bing"}
			now := time.Now().UTC()
			action := commitment.DisableSafeSearch
			switch mode {
			case "partner":
				const secret = "fixture partner phrase"
				if err := cfg.Commitment.ArmPartner(now, secret); err != nil {
					t.Fatal(err)
				}
				if approved, err := cfg.Commitment.ApprovePartner(now, secret, action, cfg.PolicyVersion); err != nil || !approved {
					t.Fatalf("approve fixture: %v", err)
				}
			default:
				start := now.Add(-2*time.Hour - time.Minute)
				if mode == "cooldown waiting" {
					start = now
				}
				if mode == "unrelated approval" {
					action = commitment.Uninstall
				}
				if err := cfg.Commitment.ArmCooldown(start, 2); err != nil {
					t.Fatal(err)
				}
				if err := cfg.Commitment.RequestCooldown(start, action, cfg.PolicyVersion); err != nil {
					t.Fatal(err)
				}
			}
			if err := store.InitConfig(cfg); err != nil {
				t.Fatal(err)
			}
			host, err := app.NewManaged(store.Path, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer host.Stop(context.Background())
			caller := directCaller{api.New(host), auth.Principal{
				Authenticated: true, ID: "admin", Interactive: true, Administrator: true, Elevated: true,
			}}
			run := func(args ...string) error { return executeLive(caller, "", "", false, args) }
			if mode == "cooldown waiting" {
				if err := run("commitment", "request", "disable-safesearch"); err != nil {
					t.Fatal(err)
				}
			}
			if err := run("safesearch", "disable"); !isResponseCode(err, "POLICY_LOCKED") {
				t.Fatalf("ordinary disable bypassed the Guard: %v", err)
			}
			if err := run("safesearch", "enable", "google"); !isResponseCode(err, "POLICY_LOCKED") {
				t.Fatalf("removing a provider bypassed the Guard: %v", err)
			}
			err = run("safesearch", "disable", "--confirm-approval")
			saved, loadErr := store.Load()
			if loadErr != nil {
				t.Fatal(loadErr)
			}
			if mode == "cooldown waiting" || mode == "unrelated approval" {
				if !isResponseCode(err, "POLICY_LOCKED") || !saved.SafeSearch.Enabled || saved.Commitment != cfg.Commitment {
					t.Fatalf("inapplicable approval changed policy: %v, %+v", err, saved)
				}
				return
			}
			if err != nil || saved.SafeSearch.Enabled || len(saved.SafeSearch.Providers) != 2 ||
				!saved.CategorySettings().Adult || !saved.Commitment.Locked() || saved.Commitment.PendingAction != "" {
				t.Fatalf("wrong state after confirmed disable: %v, %+v", err, saved)
			}
			if err := run("safesearch", "restore"); err != nil {
				t.Fatal(err)
			}
			restored, err := store.Load()
			if err != nil || !restored.SafeSearch.Enabled || len(restored.SafeSearch.Providers) != 2 {
				t.Fatalf("SafeSearch providers were not restored: %v", err)
			}
			if err := run("safesearch", "disable", "--confirm-approval"); !isResponseCode(err, "POLICY_LOCKED") {
				t.Fatalf("approval could be reused: %v", err)
			}
		})
	}
}

func TestLiveCLICooldownLifecycle(t *testing.T) {
	store := config.NewStore(filepath.Join(t.TempDir(), "config.json"))
	initial := config.Default()
	initial.DNS.Upstream = "127.0.0.1:9"
	if err := store.InitConfig(initial); err != nil {
		t.Fatal(err)
	}
	host, err := app.NewManaged(store.Path, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer host.Stop(context.Background())
	caller := directCaller{api.New(host), auth.Principal{
		Authenticated: true, ID: "admin", Interactive: true, Administrator: true, Elevated: true,
	}}
	run := func(args ...string) error { return executeLive(caller, "", "", false, args) }
	if err := run("commitment", "arm-cooldown", "2"); err != nil {
		t.Fatal(err)
	}
	if err := run("commitment", "request", "disable-adult"); err != nil {
		t.Fatal(err)
	}
	pending := host.Configuration()
	if pending.Commitment.PendingVersion != pending.PolicyVersion || pending.Commitment.ReadyAt.IsZero() {
		t.Fatalf("request was not saved against its committed version: %+v", pending.Commitment)
	}
	if err := run("commitment", "request", "disable-adult"); err != nil {
		t.Fatal(err)
	}
	current := host.Configuration()
	if current.PolicyVersion != pending.PolicyVersion || !current.Commitment.ReadyAt.Equal(pending.Commitment.ReadyAt) {
		t.Fatal("repeat request reset the active cooldown")
	}
	if err := run("protection", "disable", "adult", "--confirm-cooldown"); !isResponseCode(err, "POLICY_LOCKED") {
		t.Fatalf("accepted an early confirmation: %v", err)
	}
	if err := run("commitment", "cancel"); err != nil {
		t.Fatal(err)
	}
	if err := run("commitment", "request", "uninstall"); err != nil {
		t.Fatal(err)
	}
	if err := host.Stop(context.Background()); err != nil {
		t.Fatal(err)
	}
	reopened, err := store.Load()
	if err != nil || reopened.Commitment.PendingAction != commitment.Uninstall || !reopened.Commitment.Locked() {
		t.Fatalf("lost protected uninstall request: %+v, %v", reopened.Commitment, err)
	}
}

func TestLiveCLIUsesAPIAndCore(t *testing.T) {
	s := config.NewStore(filepath.Join(t.TempDir(), "config.json"))
	c := config.Default()
	c.DNS.Upstream = "127.0.0.1:9"
	if e := s.InitConfig(c); e != nil {
		t.Fatal(e)
	}
	host, e := app.NewManaged(s.Path, nil)
	if e != nil {
		t.Fatal(e)
	}
	defer host.Stop(context.Background())
	admin := auth.Principal{Authenticated: true, ID: "a", Interactive: true, Administrator: true, Elevated: true}
	caller := directCaller{api.New(host), admin}
	if e = executeLive(caller, "SUBDOMAINS", "BLOCK", false, []string{"rules", "add", "cli.example"}); e != nil {
		t.Fatal(e)
	}
	d, _ := host.Engine.Evaluate("sub.cli.example")
	if d.Action != policy.Block {
		t.Fatal(d)
	}
	if e = executeLive(caller, "SUBDOMAINS", "BLOCK", false, []string{"rules", "remove", "cli.example"}); e != nil {
		t.Fatal(e)
	}
	d, _ = host.Engine.Evaluate("cli.example")
	if d.Action != policy.Allow {
		t.Fatal(d)
	}
	caller.p.Elevated = false
	if executeLive(caller, "SUBDOMAINS", "BLOCK", false, []string{"rules", "add", "denied.example"}) == nil {
		t.Fatal("CLI bypassed authorization")
	}
}

func TestLiveSafeSearchCommands(t *testing.T) {
	s := config.NewStore(filepath.Join(t.TempDir(), "config.json"))
	c := config.Default()
	c.DNS.Upstream = "127.0.0.1:9"
	if err := s.InitConfig(c); err != nil {
		t.Fatal(err)
	}
	host, err := app.NewManaged(s.Path, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer host.Stop(context.Background())
	caller := directCaller{api.New(host), auth.Principal{Authenticated: true, ID: "admin", Interactive: true, Administrator: true, Elevated: true}}
	for _, args := range [][]string{{"safesearch", "providers"}, {"safesearch", "enable", "google", "bing"}, {"safesearch", "status"}, {"safesearch", "verify"}} {
		if err := executeLive(caller, "SUBDOMAINS", "BLOCK", true, args); err != nil {
			t.Fatal(args, err)
		}
	}
	d, _ := host.Engine.Evaluate("edgeservices.bing.com")
	if d.Action != policy.Redirect {
		t.Fatal(d)
	}
	caller.p.Elevated = false
	if err := executeLive(caller, "SUBDOMAINS", "BLOCK", true, []string{"safesearch", "disable"}); err == nil {
		t.Fatal("unelevated disable")
	}
	caller.p.Elevated = true
	if err := executeLive(caller, "SUBDOMAINS", "BLOCK", true, []string{"safesearch", "disable"}); err != nil {
		t.Fatal(err)
	}
	d, _ = host.Engine.Evaluate("www.google.com")
	if d.Action != policy.Allow {
		t.Fatal(d)
	}
	if err := executeLive(caller, "SUBDOMAINS", "BLOCK", true, []string{"safesearch", "enable"}); err == nil {
		t.Fatal("providerless enable")
	}
}
