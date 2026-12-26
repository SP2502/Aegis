//go:build windows

package service

import (
	"aegis/bridge/networking"
	"aegis/internal/config"
	"aegis/internal/daemon"
	"aegis/internal/events"
	"aegis/transport/client"
	"aegis/transport/local"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"
	"os"
	"path/filepath"
	"time"
)

func Command(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("service install/uninstall/start/stop/status/run required")
	}
	defaults, e := ConfigPath()
	if e != nil {
		return e
	}
	f := flag.NewFlagSet("service", flag.ContinueOnError)
	path := f.String("config", defaults, "canonical service config")
	networkCapable := f.Bool("system-dns-capable", false, "explicitly install as LocalSystem for experimental DNS configuration support")
	consent := f.Bool("yes", false, "explicit consent for emergency DNS recovery")
	upstream := f.String("upstream", "", "explicit numeric DNS upstream for initial config")
	if e = f.Parse(args[1:]); e != nil {
		return e
	}
	switch args[0] {
	case "recover-network":
		if !*consent {
			return fmt.Errorf("explicit --yes required")
		}
		if !(networking.Native{}).Privileged() {
			return fmt.Errorf("PERMISSION_REQUIRED")
		}
		if *path != defaults {
			return fmt.Errorf("canonical config path required")
		}
		if e = ValidateProtected(filepath.Dir(*path), true); e != nil {
			return e
		}
		lease, e := config.NewStore(*path).AcquireRuntime()
		if e != nil {
			return fmt.Errorf("stop service before independent recovery: %w", e)
		}
		defer lease.Close()
		manager, e := networking.New(filepath.Join(filepath.Dir(*path), "network"), networking.Native{}, nil)
		if e != nil {
			return e
		}
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		// While locked, this repairs the network but filtering resumes with the
		// service. An unreadable config must not prevent the repair.
		if c, e := config.NewStore(*path).Load(); e == nil && c.Commitment.Locked() {
			return manager.RecoverUntilResumed(ctx)
		}
		return manager.Recover(ctx)
	case "run":
		is, e := svc.IsWindowsService()
		if e != nil {
			return e
		}
		if !is {
			return fmt.Errorf("service run requires Windows SCM; use run --dev --control")
		}

		return svc.Run(local.ServiceName, &handler{path: *path})
	case "status":
		status, e := local.ServiceStatus()
		if e != nil {
			return e
		}
		return json.NewEncoder(os.Stdout).Encode(status)
	case "install", "uninstall", "start", "stop":
		return manage(args[0], *path, *upstream, *networkCapable)
	default:
		return fmt.Errorf("unsupported service operation")
	}
}
func manage(op, path, upstream string, networkCapable bool) error {
	token := windows.GetCurrentProcessToken()
	if !token.IsElevated() {
		return fmt.Errorf("PERMISSION_REQUIRED: elevated administrator required")
	}
	m, e := mgr.Connect()
	if e != nil {
		return e
	}
	defer m.Disconnect()
	if op == "install" {
		existing, e := m.OpenService(local.ServiceName)
		if e == nil {
			existing.Close()
			return fmt.Errorf("CONFLICT: service already installed")
		}
		if !errors.Is(e, windows.ERROR_SERVICE_DOES_NOT_EXIST) {
			return e
		}
		expected, e := ConfigPath()
		if e != nil || path != expected {
			return fmt.Errorf("canonical service config required")
		}
		exe, e := os.Executable()
		if e != nil {
			return e
		}
		if e = ValidateExecutable(exe); e != nil {
			return e
		}
		account := `NT SERVICE\AEGIS`
		if networkCapable {
			account = "LocalSystem"
		}
		s, e := m.CreateService(local.ServiceName, exe, mgr.Config{DisplayName: "AEGIS Protection Backend", Description: "Filters website lookups on this PC in the background. The Aegis window does not need to be open.", StartType: mgr.StartAutomatic, Dependencies: []string{"Dnscache"}, ServiceStartName: account}, "service", "run", "--config", path)
		if e != nil {
			return e
		}
		defer s.Close()
		ok := false
		defer func() {
			if !ok {
				s.Delete()
			}
		}()
		if e = ProvisionDirectory(path); e != nil {
			return e
		}
		store := config.NewStore(path)
		if _, e = os.Lstat(path); os.IsNotExist(e) {
			if upstream == "" {
				return fmt.Errorf("explicit --upstream required for first installation")
			}
			initial := config.Default()
			initial.DNS.Upstream = upstream
			if e = store.InitConfig(initial); e != nil {
				return e
			}

		} else if e != nil {
			return e
		}
		if e = ValidateConfig(path); e != nil {
			return e
		}
		c, e := store.Load()
		if e != nil || c.DNS.Upstream == "" {
			return fmt.Errorf("valid persisted upstream required")
		}
		if e = setServiceSecurity(s.Handle, windows.DACL_SECURITY_INFORMATION|windows.OWNER_SECURITY_INFORMATION, "O:BAG:BA"+serviceOpen); e != nil {
			return e
		}
		if e = s.SetRecoveryActions(recoveryActions, 86400); e != nil {
			return e
		}
		if e = s.SetRecoveryActionsOnNonCrashFailures(false); e != nil {
			return e
		}
		ok = true
		return nil
	}
	// A locked service grants administrators only these rights.
	limited, e := openService(m, windows.SERVICE_START|windows.SERVICE_QUERY_STATUS)
	if e != nil {
		return e
	}
	defer limited.Close()
	if op == "start" {
		ctx, cancel := context.WithTimeout(context.Background(), 280*time.Second)
		defer cancel()
		return startService(ctx, limited)
	}
	q, e := limited.Query()
	if e != nil {
		return e
	}
	switch op {
	case "stop", "uninstall":
		if e = authorizeServiceChange(op, path, q.State); e != nil {
			return e
		}
		var s *mgr.Service
		if e = retryWhile(windows.ERROR_ACCESS_DENIED, 10*time.Second, func() (e error) {
			s, e = openService(m, windows.SERVICE_STOP|windows.SERVICE_QUERY_STATUS|windows.DELETE)
			return e
		}); e != nil {
			return e
		}
		defer s.Close()
		if q.State != svc.Stopped {
			if e = requestStop(func() error { _, e := s.Control(svc.Stop); return e }, 5*time.Second); e != nil {
				return e
			}
			deadline := time.Now().Add(95 * time.Second)
			for {
				q, e = s.Query()
				if e != nil {
					return e
				}
				if q.State == svc.Stopped {
					break
				}
				if time.Now().After(deadline) {
					return fmt.Errorf("service stop timed out; no uninstall performed")
				}
				time.Sleep(250 * time.Millisecond)
			}
		}
		if op == "uninstall" {
			lease, e := config.NewStore(path).AcquireRuntime()
			if e != nil {
				return e
			}
			defer lease.Close()
			network, e := networking.New(filepath.Join(filepath.Dir(path), "network"), networking.Native{}, nil)
			if e != nil {
				return e
			}
			repair, cancel := context.WithTimeout(context.Background(), 60*time.Second)
			defer cancel()
			if e = network.Recover(repair); e != nil {
				return fmt.Errorf("network recovery required before uninstall: %w", e)
			}
			return s.Delete()
		}
		return nil
	}
	return fmt.Errorf("unsupported service operation")
}

// A killed service returns quickly, so ending the process is not a way out.
var recoveryActions = []mgr.RecoveryAction{
	{Type: mgr.ServiceRestart, Delay: 2 * time.Second}, {Type: mgr.ServiceRestart, Delay: 2 * time.Second},
	{Type: mgr.ServiceRestart, Delay: 10 * time.Second},
}

func openService(m *mgr.Mgr, access uint32) (*mgr.Service, error) {
	name, e := windows.UTF16PtrFromString(local.ServiceName)
	if e != nil {
		return nil, e
	}
	h, e := windows.OpenService(m.Handle, name, access)
	if e != nil {
		return nil, e
	}
	return &mgr.Service{Name: local.ServiceName, Handle: h}, nil
}

func retryWhile(transient error, wait time.Duration, fn func() error) error {
	deadline := time.Now().Add(wait)
	for {
		e := fn()
		if e == nil || !errors.Is(e, transient) || time.Now().After(deadline) {
			return e
		}
		time.Sleep(250 * time.Millisecond)
	}
}

// A locked service does not advertise Stop, and needs a moment to start doing so
// after it has authorized a removal.
func requestStop(control func() error, wait time.Duration) error {
	deadline := time.Now().Add(wait)
	for {
		e := control()
		if e == nil || !(errors.Is(e, windows.ERROR_INVALID_SERVICE_CONTROL) || errors.Is(e, windows.ERROR_SERVICE_CANNOT_ACCEPT_CTRL)) ||
			time.Now().After(deadline) {
			return e
		}
		time.Sleep(250 * time.Millisecond)
	}
}

// Shutdown is always accepted. Stop (sc.exe, services.msc) is accepted only
// while the Commitment Guard permits it.
func acceptedControls(stopAllowed bool) svc.Accepted {
	accepted := svc.AcceptShutdown
	if stopAllowed {
		accepted |= svc.AcceptStop
	}
	return accepted
}

// serve answers SCM requests until a permitted stop (true) or a host failure.
func serve(requests <-chan svc.ChangeRequest, status chan<- svc.Status, done <-chan struct{}, stopAllowed func() bool, poll <-chan time.Time) bool {
	current := svc.Status{State: svc.Running, Accepts: acceptedControls(stopAllowed())}
	status <- current
	for {
		select {
		case req, ok := <-requests:
			if !ok {
				return true
			}
			switch req.Cmd {
			case svc.Interrogate:
				status <- current
			case svc.Stop:
				if stopAllowed() {
					return true
				}
				status <- current
			case svc.Shutdown:
				return true
			}
		case <-poll:
			if accepted := acceptedControls(stopAllowed()); accepted != current.Accepts {
				current.Accepts = accepted
				status <- current
			}
		case <-done:
			return false
		}
	}
}

func authorizeServiceChange(op, path string, state svc.State) error {
	if err := ValidateConfig(path); err != nil {
		return err
	}
	store := config.NewStore(path)
	if op == "stop" {
		cfg, err := store.Load()
		if err != nil {
			return err
		}
		if cfg.Commitment.Locked() && state != svc.Stopped {
			return fmt.Errorf("POLICY_LOCKED: use the authorized removal or network recovery workflow")
		}
		return nil
	}
	switch state {
	case svc.Stopped:
		return store.AuthorizeServiceUninstall()
	case svc.Running:
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		c := client.Client{Endpoint: local.ServicePipe}
		response, err := c.Call(ctx, "config.get", struct{}{})
		if err != nil {
			return err
		}
		raw, err := json.Marshal(response.Result)
		if err != nil {
			return err
		}
		var result struct {
			PolicyVersion uint64 `json:"policy_version"`
		}
		if err := json.Unmarshal(raw, &result); err != nil || result.PolicyVersion == 0 {
			return fmt.Errorf("service did not return a valid policy version")
		}
		_, err = c.Call(ctx, "commitment.requestChange", map[string]any{
			"command": "authorize_uninstall", "expected_version": result.PolicyVersion,
		})
		return err
	default:
		return fmt.Errorf("wait for the service transition before uninstalling")
	}
}

type serviceStarter interface {
	Query() (svc.Status, error)
	Start(...string) error
}

// The SCM accepts a start request before AEGIS has opened its DNS and IPC listeners.
// A caller can proceed only after the service handler reports Running.
func startService(ctx context.Context, s serviceStarter) error {
	status, err := s.Query()
	if err != nil {
		return fmt.Errorf("query service before start: %w", err)
	}
	switch status.State {
	case svc.Running:
		return nil
	case svc.Stopped:
		if err = s.Start(); err != nil && !errors.Is(err, windows.ERROR_SERVICE_ALREADY_RUNNING) {
			return fmt.Errorf("request service start: %w", err)
		}
	case svc.StartPending:
		// Automatic startup or another caller may have requested it already.
	default:
		return fmt.Errorf("service cannot start from SCM state %d", status.State)
	}

	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	for {
		if err = ctx.Err(); err != nil {
			return fmt.Errorf("wait for service startup: %w", err)
		}
		status, err = s.Query()
		if err != nil {
			return fmt.Errorf("query service during startup: %w", err)
		}
		switch status.State {
		case svc.Running:
			return nil
		case svc.StartPending:
		default:
			return fmt.Errorf("service did not reach Running (SCM state %d, Windows exit %d, service exit %d)",
				status.State, status.Win32ExitCode, status.ServiceSpecificExitCode)
		}
		select {
		case <-ticker.C:
		case <-ctx.Done():
			return fmt.Errorf("wait for service startup: %w", ctx.Err())
		}
	}
}

type handler struct{ path string }

func (h *handler) Execute(_ []string, requests <-chan svc.ChangeRequest, status chan<- svc.Status) (bool, uint32) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var run *daemon.Runtime
	e := pendingProgress(status, svc.StartPending, 270000, func() error {
		if e := validateStartupConfig(h.path); e != nil {
			return e
		}
		var e error
		run, e = daemon.StartService(ctx, h.path)
		return e
	})
	if e != nil {
		return true, 1
	}
	protect := startProtection(h.path, run.Host.StopAllowed, func(error) {
		run.Host.Events.Add(events.Event{Type: "service.protection_failed", At: time.Now().UTC(), FeatureID: "P09", ReasonCode: "LOCK_PROTECTION_INCOMPLETE"})
	})
	defer protect()
	poll := time.NewTicker(500 * time.Millisecond)
	defer poll.Stop()
	exitCode := uint32(0)
	if !serve(requests, status, run.Done(), run.Host.StopAllowed, poll.C) {
		exitCode = 2
	}
	stop, done := context.WithTimeout(context.Background(), 90*time.Second)
	defer done()
	if e = pendingProgress(status, svc.StopPending, 90000, func() error { return run.Stop(stop) }); e != nil {
		exitCode = 3
	}
	return exitCode != 0, exitCode
}

// Keep SCM informed during bounded recovery/shutdown work. Join the reporter
// before publishing RUNNING or returning, so pending states cannot arrive late.
func pendingProgress(status chan<- svc.Status, state svc.State, hint uint32, fn func() error) error {
	status <- svc.Status{State: state, WaitHint: hint, CheckPoint: 1}
	done, joined := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(joined)
		ticker := time.NewTicker(2 * time.Second)
		defer ticker.Stop()
		checkpoint := uint32(1)
		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				checkpoint++
				select {
				case status <- svc.Status{State: state, WaitHint: hint, CheckPoint: checkpoint}:
				case <-done:
					return
				}
			}
		}
	}()
	err := fn()
	close(done)
	<-joined
	return err
}
