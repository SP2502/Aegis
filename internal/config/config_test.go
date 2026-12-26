package config

import (
	"aegis/core/commitment"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func TestStoreAndInvalidUpdate(t *testing.T) {
	s := NewStore(filepath.Join(t.TempDir(), "state", "config.json"))
	if e := s.Init(); e != nil {
		t.Fatal(e)
	}
	if s.Init() == nil {
		t.Fatal("overwrite init")
	}
	before, _ := s.Load()
	if e := s.Update(func(c *Config) error { c.DNS.Workers = 0; return nil }); e == nil {
		t.Fatal("invalid update")
	}
	after, _ := s.Load()
	if after.PolicyVersion != before.PolicyVersion || after.DNS.Workers != before.DNS.Workers {
		t.Fatal("previous config lost")
	}
	if e := s.Update(func(c *Config) error { c.CustomEnabled = false; return nil }); e != nil {
		t.Fatal(e)
	}
	after, _ = s.Load()
	if after.PolicyVersion != 2 || after.CustomEnabled {
		t.Fatal(after)
	}
}
func TestCorruptAndStrictDecode(t *testing.T) {
	s := NewStore(filepath.Join(t.TempDir(), "c.json"))
	os.WriteFile(s.Path, []byte("{broken"), 0600)
	if _, e := s.Load(); e == nil {
		t.Fatal("corruption")
	}
	if e := s.Update(func(c *Config) error { return nil }); e == nil {
		t.Fatal("overwrote corruption")
	}
	c := Default()
	b, _ := json.Marshal(c)
	for _, bad := range [][]byte{append(b, []byte("{}")...), []byte(`{"schema_version":99}`), []byte(`{"unexpected":true}`)} {
		if _, e := Decode(bad); e == nil {
			t.Fatal("invalid accepted")
		}
	}
	c.SchemaVersion = 2
	b, _ = json.Marshal(c)
	if _, e := Decode(b); e == nil {
		t.Fatal("future schema")
	}
}
func TestSymlinkAndLock(t *testing.T) {
	dir := t.TempDir()
	s := NewStore(filepath.Join(dir, "c.json"))
	target := filepath.Join(dir, "outside")
	os.WriteFile(target, []byte("private"), 0600)
	if e := os.Symlink(target, s.Path); e != nil {
		t.Skip(e)
	}
	if _, e := s.Load(); e == nil {
		t.Fatal("symlink read")
	}
	if s.Init() == nil {
		t.Fatal("symlink init")
	}
	os.Remove(s.Path)
	if e := s.Init(); e != nil {
		t.Fatal(e)
	}
	r, n, e := s.root(false)
	if e != nil {
		t.Fatal(e)
	}
	defer r.Close()
	lock, e := lockFile(r, n+".lock")
	if e != nil {
		t.Fatal(e)
	}
	defer lock.Close()
	if s.Update(func(c *Config) error { return nil }) == nil {
		t.Fatal("lock ignored")
	}
}
func TestConcurrency(t *testing.T) {
	s := NewStore(filepath.Join(t.TempDir(), "c.json"))
	s.Init()
	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if e := s.Update(func(c *Config) error { return nil }); e != nil {
				t.Error(e)
			}
		}()
	}
	wg.Wait()
	c, e := s.Load()
	if e != nil || c.PolicyVersion != 11 {
		t.Fatal(c, e)
	}
}
func TestDNSValidation(t *testing.T) {
	for _, up := range []string{"127.0.0.1:5353", "[::1]:5353", "0.0.0.0:53", "224.0.0.1:53", "resolver.example:53"} {
		c := Default()
		c.DNS.Upstream = up
		if c.Validate() == nil {
			t.Fatal(up)
		}
	}
	c := Default()
	c.DNS.Listen = "0.0.0.0:5353"
	if c.Validate() == nil {
		t.Fatal("public resolver")
	}
}
func TestDuplicateKeys(t *testing.T) {
	if _, e := Decode([]byte(`{"schema_version":1,"schema_version":1}`)); e == nil {
		t.Fatal("duplicate keys accepted")
	}
	if e := rejectDuplicateKeys([]byte(`{"a":{"x":1,"x":2}}`)); e == nil {
		t.Fatal("nested duplicate")
	}
}
func BenchmarkConfigReload(b *testing.B) {
	c := Default()
	encoded, _ := json.Marshal(c)
	b.ReportAllocs()
	for b.Loop() {
		v, e := Decode(encoded)
		if e != nil {
			b.Fatal(e)
		}
		v.Compile()
	}
}
func TestCrashArtifactsAndCAS(t *testing.T) {
	s := NewStore(filepath.Join(t.TempDir(), "config.json"))
	s.Init()
	os.WriteFile(s.Path+".lock", nil, 0600)
	os.WriteFile(s.Path+".tmp", []byte("partial"), 0600)
	c, e := s.Load()
	if e != nil {
		t.Fatal(e)
	}
	next := Clone(c)
	next.PolicyVersion++
	next.CustomEnabled = false
	if e = s.CompareAndSwap(c, next); e != nil {
		t.Fatal(e)
	}
	if e = s.CompareAndSwap(c, next); !errors.Is(e, ErrConflict) {
		t.Fatal(e)
	}
}

func TestCASWithClonedConfigPreservesEmptyLists(t *testing.T) {
	s := NewStore(filepath.Join(t.TempDir(), "config.json"))
	initial := Default()
	initial.Rules = initial.Rules[:0]
	if err := s.InitConfig(initial); err != nil {
		t.Fatal(err)
	}
	current, err := s.Load()
	if err != nil {
		t.Fatal(err)
	}
	expected := Clone(current)
	next := Clone(expected)
	next.PolicyVersion++
	if err := s.CompareAndSwap(expected, next); err != nil {
		t.Fatal(err)
	}
	saved, err := s.Load()
	if err != nil {
		t.Fatal(err)
	}
	if saved.Rules == nil || saved.SafeSearch.Providers == nil {
		t.Fatal("empty configuration lists were changed to null")
	}
}

func TestRuntimeLeaseAndRelease(t *testing.T) {
	s := NewStore(filepath.Join(t.TempDir(), "config.json"))
	s.Init()
	lease, e := s.AcquireRuntime()
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.AcquireRuntime(); e == nil {
		t.Fatal("duplicate runtime")
	}
	if e = s.Update(func(c *Config) error { return nil }); !errors.Is(e, ErrRuntimeActive) {
		t.Fatal(e)
	}
	lease.Close()
	if e = s.Update(func(c *Config) error { return nil }); e != nil {
		t.Fatal(e)
	}
}

func TestSelfManagedCooldownSurvivesConfigReload(t *testing.T) {
	s := NewStore(filepath.Join(t.TempDir(), "config.json"))
	initial := Default()
	at := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	if err := initial.Commitment.ArmCooldown(at, 2); err != nil {
		t.Fatal(err)
	}
	if err := initial.Commitment.RequestCooldown(at, commitment.Uninstall, initial.PolicyVersion); err != nil {
		t.Fatal(err)
	}
	if err := s.InitConfig(initial); err != nil {
		t.Fatal(err)
	}
	reloaded, err := NewStore(s.Path).Load()
	if err != nil {
		t.Fatal(err)
	}
	ready := at.Add(2 * time.Hour)
	if !reloaded.Commitment.ReadyAt.Equal(ready) || !reloaded.Commitment.Locked() {
		t.Fatalf("lost commitment state: %+v", reloaded.Commitment)
	}
	if err := reloaded.Commitment.ConsumeCooldown(ready, commitment.Uninstall, reloaded.PolicyVersion); err != nil {
		t.Fatal(err)
	}
}

func TestServiceUninstallConsumesOnlyReadyRemovalApproval(t *testing.T) {
	s := NewStore(filepath.Join(t.TempDir(), "config.json"))
	initial := Default()
	requested := time.Now().UTC().Add(-2*time.Hour - time.Minute)
	if err := initial.Commitment.ArmCooldown(requested, 2); err != nil {
		t.Fatal(err)
	}
	if err := initial.Commitment.RequestCooldown(requested, commitment.Uninstall, initial.PolicyVersion); err != nil {
		t.Fatal(err)
	}
	if err := s.InitConfig(initial); err != nil {
		t.Fatal(err)
	}
	lease, err := s.AcquireRuntime()
	if err != nil {
		t.Fatal(err)
	}
	err = s.AuthorizeServiceUninstall()
	lease.Close()
	if !errors.Is(err, ErrRuntimeActive) {
		t.Fatalf("offline removal bypassed the live host: %v", err)
	}
	if err := s.AuthorizeServiceUninstall(); err != nil {
		t.Fatal(err)
	}
	if err := s.AuthorizeServiceUninstall(); err == nil {
		t.Fatal("reused a removal approval")
	}
}
