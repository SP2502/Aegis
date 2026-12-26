package main

import (
	"aegis/core/commitment"
	"aegis/internal/config"
	"aegis/internal/intelligence"
	"crypto/ed25519"
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"aegis-intelligence/pkg/release"
)

func setup(t *testing.T, change func(*config.Config)) (dir string, args []string) {
	t.Helper()
	dir = t.TempDir()
	c := config.Default()
	if change != nil {
		change(&c)
	}
	path := filepath.Join(dir, "config.json")
	if err := config.NewStore(path).InitConfig(c); err != nil {
		t.Fatal(err)
	}
	list := filepath.Join(dir, "list.txt")
	if err := os.WriteFile(list, []byte("one.example\n"), 0600); err != nil {
		t.Fatal(err)
	}
	return dir, []string{"-input", list, "-config", path}
}

func expectRefused(t *testing.T, dir string, args []string, want string) {
	t.Helper()
	before, err := os.ReadFile(filepath.Join(dir, "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := run(args); err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("error = %v, want one containing %q", err, want)
	}
	after, err := os.ReadFile(filepath.Join(dir, "config.json"))
	if err != nil || string(after) != string(before) {
		t.Fatalf("config changed: %v", err)
	}
	for _, name := range []string{"intelligence", "keys"} {
		if _, err := os.Stat(filepath.Join(dir, name)); !os.IsNotExist(err) {
			t.Fatalf("%s was created: %v", name, err)
		}
	}
}

func cloudTrust(t *testing.T) intelligence.Trust {
	t.Helper()
	pub, _, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	return intelligence.Trust{Repository: "owner/repo", KeyID: release.KeyID(pub), PublicKey: base64.StdEncoding.EncodeToString(pub)}
}

func TestImportRefusedWhileGuardActive(t *testing.T) {
	dir, args := setup(t, func(c *config.Config) {
		c.Commitment = commitment.Guard{State: commitment.Active, CooldownHours: 72, LastObserved: time.Now().UTC()}
	})
	expectRefused(t, dir, args, "Commitment Guard")
	expectRefused(t, dir, append(args, "-replace"), "Commitment Guard")
}

func TestImportRefusedWhileServiceOwnsRuntime(t *testing.T) {
	dir, args := setup(t, nil)
	lease, err := config.NewStore(filepath.Join(dir, "config.json")).AcquireRuntime()
	if err != nil {
		t.Fatal(err)
	}
	defer lease.Close()
	expectRefused(t, dir, args, "service is running")
}

func TestImportDoesNotReplaceAnotherSourceWithoutFlag(t *testing.T) {
	trust := cloudTrust(t)
	dir, args := setup(t, func(c *config.Config) { c.Intelligence = trust })
	expectRefused(t, dir, args, "-replace")

	if err := run(append(args, "-replace")); err != nil {
		t.Fatal(err)
	}
	c, err := config.NewStore(filepath.Join(dir, "config.json")).Load()
	if err != nil || c.Intelligence == trust || c.Intelligence.Repository != "local/database" {
		t.Fatalf("trust = %+v, %v", c.Intelligence, err)
	}
}

func TestLocalImportCanBeRepeated(t *testing.T) {
	dir, args := setup(t, nil)
	if err := run(args); err != nil {
		t.Fatal(err)
	}
	time.Sleep(1100 * time.Millisecond) // dataset versions have one-second resolution
	if err := run(args); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "intelligence", "CURRENT.json")); err != nil {
		t.Fatal(err)
	}
}

func TestDamagedKeyIsNotOverwritten(t *testing.T) {
	dir, args := setup(t, nil)
	key := filepath.Join(dir, "damaged.key")
	if err := os.WriteFile(key, []byte("short"), 0600); err != nil {
		t.Fatal(err)
	}
	expectRefused(t, dir, append(args, "-key", key), "damaged")
	if data, err := os.ReadFile(key); err != nil || string(data) != "short" {
		t.Fatalf("key changed: %q, %v", data, err)
	}
}
