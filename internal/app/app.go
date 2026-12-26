// Package app hosts portable policy and development enforcement in one process.
package app

import (
	"aegis/bridge/networking"
	"aegis/core/capabilities"
	"aegis/core/commitment"
	"aegis/core/policy"
	"aegis/enforcement/dns"
	"aegis/internal/config"
	"aegis/internal/events"
	"aegis/internal/intelligence"
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"sync"
	"time"
)

type Host struct {
	mu                      sync.Mutex
	safeVerifyMu            sync.Mutex
	safeLastVerification    time.Time
	safeVerificationVersion uint64
	config                  config.Config
	Engine                  *policy.Engine
	DNS                     *dns.Server
	Network                 *networking.Manager
	production              *production
	runContext              context.Context
	Intelligence            *intelligence.Manager
	cancel                  context.CancelFunc
	Events                  *events.Ring
	started                 bool
	store                   *config.Store
	persisted               config.Config
	lease                   io.Closer
	guardClock              func() time.Time
	guardMark               func() error // saves the clock; see guard_clock.go
	removalUntil            time.Time    // in memory only; see StopAllowed
}

func New(c config.Config) (*Host, error) {
	if e := c.Validate(); e != nil {
		return nil, e
	}
	s, e := c.Compile()
	if e != nil {
		return nil, e
	}
	engine := policy.New(s)
	server, e := dns.New(c.DNS, engine)
	if e != nil {
		return nil, e
	}
	return &Host{config: config.Clone(c), Engine: engine, DNS: server, Events: events.New(128), guardClock: newGuardClock()}, nil
}

// NewGuardLab initializes a fresh store for an isolated, private test process.
// It does not construct the native network manager or start a DNS listener.
func NewGuardLab(path string, now func() time.Time) (*Host, error) {
	initial := config.Default()
	initial.DNS.Upstream = "127.0.0.1:9"
	initial.SafeSearch.Enabled = true
	initial.SafeSearch.Providers = []string{"google", "bing"}
	store := config.NewStore(path)
	if err := store.InitConfig(initial); err != nil {
		return nil, err
	}
	lease, err := store.AcquireRuntime()
	if err != nil {
		return nil, err
	}
	h, err := New(initial)
	if err != nil {
		lease.Close()
		return nil, err
	}
	h.store, h.persisted, h.lease = store, initial, lease
	h.guardClock = now
	return h, nil
}

func (h *Host) GuardTime() time.Time { return h.guardClock() }

// newGuardClock reads the wall clock once and then counts monotonic elapsed
// time, so changing the Windows clock cannot shorten a running cooldown.
// openGuardClock carries that across restarts for a managed host.
func newGuardClock() func() time.Time {
	start := uptime()
	return guardClockFrom(time.Now().Round(0), func() time.Duration { return uptime() - start })
}

func guardClockFrom(wall time.Time, elapsed func() time.Duration) func() time.Time {
	return func() time.Time { return wall.Add(elapsed()) }
}
func (h *Host) Start(ctx context.Context) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.store != nil && h.lease == nil {
		return fmt.Errorf("managed host is stopped")
	}
	if h.started && h.DNS.Running() {
		return nil
	}
	run, cancel := context.WithCancel(ctx)
	if e := h.DNS.Start(run); e != nil {
		cancel()
		return e
	}
	h.cancel = cancel
	h.runContext = run
	if h.Network != nil {
		h.Network.Monitor(run)
	}
	if h.Intelligence != nil && h.store != nil {
		h.Intelligence.Start(run)
	}
	if h.guardMark != nil {
		go h.keepGuardClock(run)
	}
	h.started = true
	h.Events.Add(events.Event{At: time.Now().UTC(), FeatureID: "P10", ReasonCode: "DEV_RESOLVER_STARTED"})
	return nil
}
func (h *Host) Stop(ctx context.Context) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	// Restore owned system settings before closing production listeners.
	if h.Network != nil {
		h.mu.Unlock()
		err := h.Network.RestoreForRestart(ctx)
		h.mu.Lock()
		if err != nil {
			return err
		}
	}
	if h.cancel != nil {
		h.cancel()
	}
	e := h.DNS.Stop(ctx)
	if h.Intelligence != nil {
		e = errors.Join(e, h.Intelligence.Wait(ctx))
	}
	if e == nil {
		h.started = false
		if h.lease != nil {
			h.lease.Close()
			h.lease = nil
		}
	}
	return e
}

// Reload validates before publication. Listener/upstream changes require restart.
func (h *Host) Reload(c config.Config) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if e := c.Validate(); e != nil {
		return e
	}
	if c.Intelligence != h.config.Intelligence {
		return ErrRestartRequired
	}
	if c.DNS != h.config.DNS {
		return fmt.Errorf("DNS changes require restart")
	}
	if c.PolicyVersion <= h.config.PolicyVersion {
		return fmt.Errorf("policy downgrade or duplicate reload")
	}
	if h.config.Commitment.Locked() {
		return fmt.Errorf("POLICY_LOCKED")
	}
	s, e := c.Compile()
	if e != nil {
		return e
	}
	if h.store != nil {
		return fmt.Errorf("managed hosts reload through IPC only")
	}
	if e = h.Engine.Reload(s); e != nil {
		return e
	}
	h.config = config.Clone(c)
	h.Events.Add(events.Event{At: time.Now().UTC(), FeatureID: "P12", ReasonCode: "POLICY_RELOADED"})
	return nil
}
func (h *Host) Health() capabilities.Health {
	if !h.DNS.Running() {
		return capabilities.Health{State: capabilities.Unavailable, ReasonCode: "DNS_NOT_RUNNING"}
	}
	if h.DNS.UpstreamFailed() {
		return capabilities.Health{State: capabilities.Degraded, ReasonCode: "UPSTREAM_DNS_FAILURE"}
	}
	if h.Network != nil {
		status := h.Network.Status()
		if status.State == "DEGRADED" {
			return capabilities.Health{State: capabilities.Degraded, ReasonCode: status.ReasonCode}
		}
		if status.Verified {
			return capabilities.Health{State: capabilities.Partial, SystemAttached: true, ReasonCode: status.ReasonCode}
		}
	}
	return capabilities.Health{State: capabilities.Partial, SystemAttached: false, ReasonCode: "DEVELOPMENT_DNS_ONLY"}
}
func (h *Host) Status() []capabilities.ModuleStatus {
	c := h.Configuration()
	out := []capabilities.ModuleStatus{}
	for _, id := range []string{"P01", "P02"} {
		enabled := c.ExplicitEnabled
		if id == "P02" {
			enabled = c.CustomEnabled
		}
		state := capabilities.Disabled
		reason := "POLICY_DISABLED"
		if enabled {
			state = capabilities.Unavailable
			reason = "DNS_NOT_RUNNING"
			if h.DNS.Running() {
				state = capabilities.Partial
				reason = "SYSTEM_DNS_NOT_ATTACHED"
			}
		}
		if id == "P01" && c.CategorySettings().Mask() != 0 && (h.Intelligence == nil || !h.Intelligence.Status().Available) {
			state = capabilities.Degraded
			reason = "CATEGORY_DATASET_UNAVAILABLE"
		}
		out = append(out, capabilities.ModuleStatus{FeatureID: id, ConfiguredEnabled: enabled, RuntimeStatus: state, EnforcementStatus: "NOT_SYSTEM_ENFORCED", PlatformSupport: "DEVELOPMENT_ONLY", ReasonCode: reason})
	}
	safe := h.safeSearchReport(c)
	state := capabilities.Unavailable
	switch safe.EnforcementState {
	case "DISABLED":
		state = capabilities.Disabled
	case "DEGRADED":
		state = capabilities.Degraded
	case "PARTIALLY_ENFORCED":
		state = capabilities.Partial
	}
	out = append(out, capabilities.ModuleStatus{FeatureID: "P01-A", ConfiguredEnabled: c.SafeSearch.Enabled, RuntimeStatus: state, EnforcementStatus: safe.EnforcementState, PlatformSupport: "DNS_CLIENTS_USING_AEGIS", LastVerifiedAt: safe.LastVerifiedAt, ReasonCode: safe.ReasonCode})
	for _, id := range []string{"P03", "P04", "P05", "P06", "P07", "P08", "P13"} {
		out = append(out, capabilities.ModuleStatus{FeatureID: id, RuntimeStatus: capabilities.Unavailable, EnforcementStatus: "UNAVAILABLE", PlatformSupport: "NOT_IMPLEMENTED", ReasonCode: "CONTENT_PATH_OR_ADAPTER_UNAVAILABLE"})
	}
	for _, id := range []string{"P09", "P10", "P11", "P12"} {
		state := capabilities.Partial
		reason := "POLICY_FOUNDATION_ONLY"
		enabled := true
		enforcement := "NOT_APPLICABLE"
		switch id {
		case "P09":
			enabled = c.Commitment.Locked()
			enforcement = "NO_OS_GUARD"
			if !enabled {
				state = capabilities.Disabled
				reason = "COMMITMENT_INACTIVE"
			}
		case "P10":
			state = capabilities.Active
			reason = "LOCAL_LISTENER_MONITORING_ONLY"
			if !h.DNS.Running() {
				state = capabilities.Unavailable
				reason = "DNS_NOT_RUNNING"
			}
		case "P11":
			state = capabilities.Active
			reason = "BOUNDED_IN_MEMORY_EVENTS"
		case "P12":
			state = capabilities.Active
			reason = "VALIDATED_LOCAL_CONFIGURATION"
		}
		out = append(out, capabilities.ModuleStatus{FeatureID: id, ConfiguredEnabled: enabled, RuntimeStatus: state, EnforcementStatus: enforcement, PlatformSupport: "PORTABLE_FOUNDATION", ReasonCode: reason})
	}
	return out
}

// Managed state is held under Host.mu; no client receives aliased configuration slices.
func (h *Host) Configuration() config.Config {
	h.mu.Lock()
	defer h.mu.Unlock()
	return config.Clone(h.config)
}

var ErrPersistence = errors.New("persistence failed")
var ErrLocked = errors.New("POLICY_LOCKED")
var ErrRestartRequired = errors.New("DNS settings require restart")
var errPolicyUnchanged = errors.New("policy unchanged")

func NewManaged(path string, override func(*config.Config)) (*Host, error) {
	store := config.NewStore(path)
	lease, e := store.AcquireRuntime()
	if e != nil {
		return nil, e
	}
	recovery, e := networking.New(filepath.Join(filepath.Dir(path), "network"), networking.Native{}, nil)
	if e != nil {
		lease.Close()
		return nil, e
	}
	repair, cancelRepair := context.WithTimeout(context.Background(), 90*time.Second)
	e = recovery.RestoreForRestart(repair)
	cancelRepair()
	// With consent to resume, the service starts anyway and keeps retrying.
	if e != nil && !recovery.ResumeAuthorized() {
		lease.Close()
		return nil, e
	}
	base, e := store.Load()
	if e != nil {
		lease.Close()
		return nil, e
	}
	effective := config.Clone(base)
	if override != nil {
		override(&effective)
	}
	h, e := New(effective)
	if e != nil {
		lease.Close()
		return nil, e
	}
	m, e := intelligence.New(filepath.Join(filepath.Dir(path), "intelligence"), base.Intelligence)
	if e != nil {
		lease.Close()
		return nil, e
	}
	if e = h.NewNetwork(filepath.Join(filepath.Dir(path), "network")); e != nil {
		lease.Close()
		return nil, e
	}
	h.Intelligence = m
	h.Engine.SetCategorySource(m)
	h.Network.Insist(func() (string, bool) {
		c := h.Configuration()
		return c.DNS.Upstream, c.Commitment.Locked()
	})
	h.store = store
	h.persisted = base
	h.lease = lease
	h.guardClock = h.openGuardClock(filepath.Join(filepath.Dir(path), "guard_clock.json"))
	return h, nil
}

func (h *Host) Mutate(ctx context.Context, version uint64, fn func(*config.Config) error) (uint64, error) {
	return h.mutate(ctx, version, func(next *config.Config) error {
		if next.Commitment.Locked() {
			return ErrLocked
		}
		return fn(next)
	})
}

// DisableAdultFilterAfterCooldown consumes the approval in the same commit
// as disabling the adult dataset category.
func (h *Host) DisableAdultFilterAfterCooldown(ctx context.Context, version uint64) (uint64, error) {
	return h.mutate(ctx, version, func(next *config.Config) error {
		if err := next.Commitment.ConsumeApproval(h.GuardTime(), commitment.DisableAdultFilter, version); err != nil {
			return fmt.Errorf("%w: %v", ErrLocked, err)
		}
		settings := next.CategorySettings()
		settings.Adult = false
		next.Categories = &settings
		// ExplicitEnabled also gates SafeSearch and legacy explicit rules.
		return nil
	})
}

// Compile first, commit next and publish last. A post-rename fsync warning
// still publishes, so disk and runtime agree about an already-visible write.
func (h *Host) mutate(ctx context.Context, version uint64, fn func(*config.Config) error) (uint64, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if e := ctx.Err(); e != nil {
		return 0, e
	}
	if h.store == nil || h.lease == nil {
		return 0, fmt.Errorf("unmanaged host")
	}
	if version != h.config.PolicyVersion || version == ^uint64(0) {
		return 0, config.ErrConflict
	}
	next := config.Clone(h.config)
	if e := fn(&next); e != nil {
		if errors.Is(e, errPolicyUnchanged) {
			return version, nil
		}
		return 0, e
	}
	if next.Intelligence != h.config.Intelligence {
		return 0, ErrRestartRequired
	}
	if next.DNS != h.config.DNS {
		return 0, ErrRestartRequired
	}
	next.PolicyVersion = version + 1
	if e := next.Validate(); e != nil {
		return 0, e
	}
	snapshot, e := next.Compile()
	if e != nil {
		return 0, e
	}
	persisted := config.Clone(next)
	persisted.DNS = h.persisted.DNS
	if e = ctx.Err(); e != nil {
		return 0, e
	}
	e = h.store.CompareAndSwap(h.persisted, persisted)
	var ce *config.CommitError
	if e != nil && !(errors.As(e, &ce) && ce.Committed) {
		if errors.Is(e, config.ErrConflict) || errors.Is(e, config.ErrBusy) {
			return 0, e
		}
		return 0, fmt.Errorf("%w", ErrPersistence)
	}
	h.Engine.Reload(snapshot)
	h.config = next
	h.persisted = persisted
	h.Events.Add(events.Event{At: time.Now().UTC(), FeatureID: "P12", ReasonCode: "CONFIGURATION_UPDATED", Type: "configuration.updated"})
	return next.PolicyVersion, e
}

// NewDevelopment loads verified offline intelligence without launching a second
// writer/updater. Only the managed control host schedules background downloads.
func NewDevelopment(c config.Config, path string) (*Host, error) {
	h, e := New(c)
	if e != nil {
		return nil, e
	}
	m, e := intelligence.New(filepath.Join(filepath.Dir(path), "intelligence"), c.Intelligence)
	if e != nil {
		return nil, e
	}
	h.Intelligence = m
	h.Engine.SetCategorySource(m)
	return h, nil
}
