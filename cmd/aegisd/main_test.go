package main

import (
	"path/filepath"
	"testing"
)

func TestConfigCommandsAndProductionRefusal(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.json")
	if e := run([]string{"config", "init", "--config", p}); e != nil {
		t.Fatal(e)
	}
	if e := run([]string{"config", "validate", "--config", p}); e != nil {
		t.Fatal(e)
	}
	if run([]string{"run", "--config", p}) == nil {
		t.Fatal("fake production")
	}
	if run([]string{"run", "--dev", "--config", p}) == nil {
		t.Fatal("implicit upstream")
	}
}

func TestTrustRequiresActualInputs(t *testing.T) {
	if run([]string{"config", "set-intelligence-trust", "--repository", "owner/repo"}) == nil {
		t.Fatal("missing public key accepted")
	}
}
