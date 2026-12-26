// Package config owns strict versioned configuration and atomic offline updates.
package config

import (
	"aegis/core/commitment"
	"aegis/core/policy"
	"aegis/core/safesearch"
	"aegis/internal/intelligence"
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"sync"
	"time"
)

const MaxBytes = 16 << 20
const SchemaVersion = 1

type DNS struct {
	Listen        string `json:"listen"`
	Upstream      string `json:"upstream"`
	Workers       int    `json:"workers"`
	Queue         int    `json:"queue"`
	TimeoutMS     int    `json:"timeout_ms"`
	BlockResponse string `json:"block_response"`
}
type Config struct {
	SchemaVersion   int                      `json:"schema_version"`
	PolicyVersion   uint64                   `json:"policy_version"`
	ExplicitEnabled bool                     `json:"explicit_enabled"`
	CustomEnabled   bool                     `json:"custom_enabled"`
	Rules           []policy.Rule            `json:"rules"`
	DNS             DNS                      `json:"dns"`
	SafeSearch      safesearch.Config        `json:"safesearch"`
	Categories      *policy.CategorySettings `json:"categories,omitempty"`
	Intelligence    intelligence.Trust       `json:"intelligence"`
	Commitment      commitment.Guard         `json:"commitment"`
}

func Default() Config {
	return Config{SchemaVersion: 1, PolicyVersion: 1, ExplicitEnabled: true, CustomEnabled: true, Rules: []policy.Rule{{ID: "example-explicit", Domain: "adult.example", Scope: policy.Subdomains, Category: "explicit", Action: policy.Block, Source: "example", Enabled: true, Revision: 1}}, DNS: DNS{"127.0.0.1:5353", "", 8, 64, 1500, "NXDOMAIN"}, SafeSearch: safesearch.Config{Providers: []string{}}, Commitment: commitment.Guard{State: commitment.Inactive}}
}
func (c Config) Compile() (*policy.Snapshot, error) {
	return policy.Compile(c.Rules, policy.Options{Version: c.PolicyVersion, ExplicitEnabled: c.ExplicitEnabled, CustomEnabled: c.CustomEnabled, EnabledCategoryMask: c.CategorySettings().Mask(), SafeSearch: c.SafeSearch})
}
func (c Config) CategorySettings() policy.CategorySettings {
	if c.Categories == nil {
		return policy.CategorySettings{Adult: c.ExplicitEnabled}
	}
	v := *c.Categories
	v.Adult = v.Adult && c.ExplicitEnabled
	return v
}
func (c Config) Validate() error {
	if e := c.Intelligence.Validate(); e != nil {
		return e
	}
	if c.SchemaVersion != SchemaVersion {
		return fmt.Errorf("unsupported schema version %d: migration required", c.SchemaVersion)
	}
	if _, e := c.Compile(); e != nil {
		return e
	}
	if e := safesearch.Validate(c.SafeSearch); e != nil {
		return e
	}
	if e := c.Commitment.Validate(); e != nil {
		return e
	}
	a, e := netip.ParseAddrPort(c.DNS.Listen)
	if e != nil || !a.Addr().IsLoopback() || a.Port() == 0 {
		return fmt.Errorf("DNS listener must be numeric loopback with nonzero port")
	}
	if c.DNS.Upstream != "" {
		u, e := netip.ParseAddrPort(c.DNS.Upstream)
		if e != nil || u.Port() == 0 || u.Addr().IsUnspecified() || u.Addr().IsMulticast() {
			return fmt.Errorf("upstream must be a numeric unicast IP:port")
		}
		if u.Port() == a.Port() && (u.Addr().IsLoopback() || u.Addr().Unmap() == a.Addr().Unmap()) {
			return fmt.Errorf("resolver forwarding loop")
		}
	}
	if c.DNS.Workers < 1 || c.DNS.Workers > 64 || c.DNS.Queue < 1 || c.DNS.Queue > 1024 || c.DNS.TimeoutMS < 10 || c.DNS.TimeoutMS > 10000 {
		return fmt.Errorf("invalid DNS resource bounds")
	}
	if c.DNS.BlockResponse != "NXDOMAIN" && c.DNS.BlockResponse != "REFUSED" {
		return fmt.Errorf("invalid blocking response")
	}
	return nil
}
func Decode(b []byte) (Config, error) {
	var c Config
	if len(b) > MaxBytes {
		return c, fmt.Errorf("configuration too large")
	}
	if e := rejectDuplicateKeys(b); e != nil {
		return c, e
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if e := d.Decode(&c); e != nil {
		return c, e
	}
	var extra any
	if e := d.Decode(&extra); e != io.EOF {
		return c, fmt.Errorf("trailing configuration data")
	}
	return c, c.Validate()
}

// Store requires an owner-controlled directory. The lock serializes separate CLI writers;
// a stale lock is never automatically removed. Corruption is never replaced with defaults.
type Store struct {
	mu   sync.Mutex
	Path string
}

func NewStore(path string) *Store { return &Store{Path: path} }
func (s *Store) root(create bool) (*os.Root, string, error) {
	dir := filepath.Dir(s.Path)
	if create {
		if e := os.MkdirAll(dir, 0700); e != nil {
			return nil, "", e
		}
	}
	info, e := os.Lstat(dir)
	if e != nil {
		return nil, "", e
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return nil, "", fmt.Errorf("configuration directory must not be a symlink")
	}
	if unsafeDirectoryMode(info) {
		return nil, "", fmt.Errorf("configuration directory is group/world writable")
	}
	r, e := os.OpenRoot(dir)
	return r, filepath.Base(s.Path), e
}
func load(r *os.Root, name string) (Config, error) {
	var c Config
	info, e := r.Lstat(name)
	if e != nil {
		return c, e
	}
	if !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 {
		return c, fmt.Errorf("configuration must be a regular file")
	}
	f, e := r.Open(name)
	if e != nil {
		return c, e
	}
	defer f.Close()
	b, e := io.ReadAll(io.LimitReader(f, MaxBytes+1))
	if e != nil {
		return c, e
	}
	return Decode(b)
}
func (s *Store) Load() (Config, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, n, e := s.root(false)
	if e != nil {
		return Config{}, e
	}
	defer r.Close()
	return load(r, n)
}
func save(r *os.Root, n string, c Config) error {
	if e := c.Validate(); e != nil {
		return e
	}
	if info, e := r.Lstat(n); e == nil && !info.Mode().IsRegular() {
		return fmt.Errorf("unsafe target")
	} else if e != nil && !errors.Is(e, os.ErrNotExist) {
		return e
	}
	b, e := json.MarshalIndent(c, "", "  ")
	if e != nil {
		return e
	}
	b = append(b, '\n')
	if len(b) > MaxBytes {
		return fmt.Errorf("configuration too large")
	}
	var nonce [12]byte
	if _, e = rand.Read(nonce[:]); e != nil {
		return e
	}
	tmp := fmt.Sprintf("%s.%x.tmp", n, nonce)
	f, e := r.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return e
	}
	defer r.Remove(tmp)
	_, e = f.Write(b)
	if e == nil {
		e = f.Sync()
	}
	closeErr := f.Close()
	if e != nil {
		return e
	}
	if closeErr != nil {
		return closeErr
	}
	if e = r.Rename(tmp, n); e != nil {
		return e
	}
	if e = syncDirectory(r); e != nil {
		return &CommitError{Err: e, Committed: true}
	}
	return nil
}
func (s *Store) withLock(fn func(*os.Root, string) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, n, e := s.root(true)
	if e != nil {
		return e
	}
	defer r.Close()
	lock, e := lockFile(r, n+".lock")
	if e != nil {
		return e
	}
	defer lock.Close()
	return fn(r, n)
}
func (s *Store) Init() error { return s.InitConfig(Default()) }
func (s *Store) InitConfig(initial Config) error {
	return s.withLock(func(r *os.Root, n string) error {
		if _, e := r.Lstat(n); e == nil {
			return fmt.Errorf("configuration already exists")
		} else if !errors.Is(e, os.ErrNotExist) {
			return e
		}
		return save(r, n, initial)
	})
}
func (s *Store) Update(fn func(*Config) error) error {
	return s.withLock(func(r *os.Root, n string) error {
		lease, e := lockFile(r, n+".runtime")
		if e != nil {
			return ErrRuntimeActive
		}
		defer lease.Close()
		c, e := load(r, n)
		if e != nil {
			return e
		}
		if c.Commitment.Locked() {
			return fmt.Errorf("POLICY_LOCKED")
		}
		old := c.PolicyVersion
		if e = fn(&c); e != nil {
			return e
		}
		if old == ^uint64(0) {
			return fmt.Errorf("policy version exhausted")
		}
		c.PolicyVersion = old + 1
		return save(r, n, c)
	})
}

var ErrConflict = errors.New("configuration conflict")
var ErrBusy = errors.New("configuration lock busy")
var ErrRuntimeActive = errors.New("running control host owns configuration; use IPC")

type CommitError struct {
	Err       error
	Committed bool
}

func (e *CommitError) Error() string { return "configuration durability uncertain" }
func (e *CommitError) Unwrap() error { return e.Err }
func Clone(c Config) Config {
	if c.Categories != nil {
		v := *c.Categories
		c.Categories = &v
	}
	c.Rules = slices.Clone(c.Rules)
	c.SafeSearch.Providers = slices.Clone(c.SafeSearch.Providers)
	return c
}

// CompareAndSwap commits already-validated state under a cross-process writer lock.
// The host publishes the precompiled snapshot only after successful replacement.
func (s *Store) CompareAndSwap(expected, next Config) error {
	return s.withLock(func(r *os.Root, n string) error {
		disk, e := load(r, n)
		if e != nil {
			return e
		}
		if !reflect.DeepEqual(disk, expected) {
			return ErrConflict
		}
		if expected.PolicyVersion == ^uint64(0) || next.PolicyVersion != expected.PolicyVersion+1 {
			return ErrConflict
		}
		return save(r, n, next)
	})
}
func (s *Store) AcquireRuntime() (lease io.Closer, err error) {
	err = s.withLock(func(r *os.Root, n string) error { var e error; lease, e = lockFile(r, n+".runtime"); return e })
	return
}

// AuthorizeServiceUninstall consumes a matching Guard request for a stopped
// service. A running service must authorize through its control pipe.
func (s *Store) AuthorizeServiceUninstall() error {
	return s.withLock(func(r *os.Root, n string) error {
		lease, err := lockFile(r, n+".runtime")
		if err != nil {
			return ErrRuntimeActive
		}
		defer lease.Close()
		c, err := load(r, n)
		if err != nil || !c.Commitment.Locked() {
			return err
		}
		if c.PolicyVersion == ^uint64(0) {
			return ErrConflict
		}
		if err := c.Commitment.ConsumeApproval(time.Now(), commitment.Uninstall, c.PolicyVersion); err != nil {
			return fmt.Errorf("POLICY_LOCKED: %w", err)
		}
		c.PolicyVersion++
		return save(r, n, c)
	})
}
