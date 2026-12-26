package main

import (
	"aegis/core/domain"
	"aegis/core/policy"
	"aegis/core/safesearch"
	"aegis/internal/config"
	"aegis/internal/intelligence"
	"aegis/transport/local"
	"crypto/sha256"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
)

func main() {
	if e := run(os.Args[1:]); e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
}
func output(v any) error { return json.NewEncoder(os.Stdout).Encode(v) }
func run(args []string) error {
	f := flag.NewFlagSet("aegisctl", flag.ContinueOnError)
	path := f.String("config", "state/config.json", "offline config path")
	scope := f.String("scope", "SUBDOMAINS", "EXACT or SUBDOMAINS")
	action := f.String("action", "BLOCK", "BLOCK or ALLOW")
	offline := f.Bool("offline", false, "explicit offline config access; refused while control host holds runtime lease")
	live := f.Bool("live", false, "require live IPC; never fall back to files")
	endpoint := f.String("endpoint", "", "local control endpoint")
	pid := f.Uint("server-pid", 0, "trusted expected development pipe server PID")
	consent := f.Bool("yes", false, "explicit consent to network activation/deactivation/recovery")
	jsonOutput := f.Bool("json", false, "print complete structured service response")
	if e := f.Parse(args); e != nil {
		return e
	}
	a := f.Args()
	if len(a) < 1 {
		return fmt.Errorf("usage: aegisctl [--config PATH] rules list|test|add|remove DOMAIN; safesearch status; config validate")
	}
	if *offline && (*live || *endpoint != "") {
		return fmt.Errorf("offline and live options conflict")
	}
	if !*offline && (*live || *endpoint != "" || runtime.GOOS == "windows") {
		if *endpoint == "" {
			*endpoint = local.ServicePipe
		}
		if *consent {
			a = append(a, "--consent")
		}
		return runLive(*endpoint, uint32(*pid), *scope, *action, *jsonOutput, a)
	}
	store := config.NewStore(*path)
	if a[0] == "config" && len(a) == 2 && a[1] == "validate" {
		_, e := store.Load()
		return e
	}
	c, e := store.Load()
	if e != nil {
		return e
	}
	if a[0] == "safesearch" && len(a) == 2 && a[1] == "status" {
		return output(safesearch.GetStatus(c.SafeSearch))
	}
	if a[0] != "rules" || len(a) < 2 {
		return fmt.Errorf("NOT_IMPLEMENTED: service IPC unavailable; use offline rule commands")
	}
	if a[1] == "list" && len(a) == 2 {
		return output(c.Rules)
	}
	if len(a) != 3 {
		return fmt.Errorf("domain required")
	}
	h, e := domain.Normalize(a[2])
	if e != nil {
		return e
	}
	if h.Kind != domain.Name {
		return fmt.Errorf("IP rules unavailable")
	}
	switch a[1] {
	case "test":
		s, e := c.Compile()
		if e != nil {
			return e
		}
		manager, e := intelligence.New(filepath.Join(filepath.Dir(*path), "intelligence"), c.Intelligence)
		if e != nil {
			return e
		}
		engine := policy.New(s)
		engine.SetCategorySource(manager)
		d, e := engine.Evaluate(h.Value)
		if e != nil {
			return e
		}
		return output(map[string]any{"decision": d, "enforcement": "NOT_EVALUATED_OFFLINE"})
	case "add":
		r := policy.Rule{ID: fmt.Sprintf("user:%x", sha256.Sum256([]byte(h.Value))), Domain: h.Value, Scope: policy.Scope(*scope), Category: "custom", Action: policy.Action(*action), Source: "user", Enabled: true, Revision: 1}
		if e = r.Validate(); e != nil {
			return e
		}
		return store.Update(func(c *config.Config) error {
			for _, existing := range c.Rules {
				if existing.ID == r.ID {
					return fmt.Errorf("CONFLICT: rule exists")
				}
			}
			c.Rules = append(c.Rules, r)
			return nil
		})
	case "remove":
		return store.Update(func(c *config.Config) error {
			for i, r := range c.Rules {
				n, _ := domain.Normalize(r.Domain)
				if r.Source == "user" && n.Value == h.Value {
					c.Rules = append(c.Rules[:i], c.Rules[i+1:]...)
					return nil
				}
			}
			return fmt.Errorf("rule not found")
		})
	default:
		return fmt.Errorf("unknown rules operation")
	}
}
