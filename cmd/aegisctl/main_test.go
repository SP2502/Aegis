package main

import (
	"aegis/internal/config"
	"path/filepath"
	"testing"
)

func TestOfflineRuleCommands(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.json")
	s := config.NewStore(p)
	if e := s.Init(); e != nil {
		t.Fatal(e)
	}
	invoke := func(args ...string) error { return run(append([]string{"--offline", "--config", p}, args...)) }
	if e := invoke("rules", "add", "ExAmPlE.CoM."); e != nil {
		t.Fatal(e)
	}
	c, _ := s.Load()
	if c.PolicyVersion != 2 || len(c.Rules) != 2 || c.Rules[1].Domain != "example.com" {
		t.Fatal(c)
	}
	if invoke("rules", "add", "example.com") == nil {
		t.Fatal("duplicate")
	}
	if e := invoke("rules", "test", "sub.example.com"); e != nil {
		t.Fatal(e)
	}
	if e := invoke("rules", "list"); e != nil {
		t.Fatal(e)
	}
	if e := invoke("rules", "remove", "example.com"); e != nil {
		t.Fatal(e)
	}
	c, _ = s.Load()
	if c.PolicyVersion != 3 || len(c.Rules) != 1 {
		t.Fatal(c)
	}
	if invoke("rules", "add", "https://bad.example") == nil {
		t.Fatal("bad rule")
	}
	if invoke("status") == nil {
		t.Fatal("fake IPC status")
	}
}
