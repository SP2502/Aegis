//go:build windows

package service

import (
	"context"
	"errors"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRejectUntrustedExecutable(t *testing.T) {
	p := filepath.Join(t.TempDir(), "unsafe.exe")
	os.WriteFile(p, []byte("not executable"), 0600)
	if ValidateExecutable(p) == nil {
		t.Fatal("user-controlled service binary accepted")
	}
}
func TestStartupFailureNeverReportsRunning(t *testing.T) {
	requests := make(chan svc.ChangeRequest)
	states := make(chan svc.Status, 4)
	h := handler{path: filepath.Join(t.TempDir(), "missing.json")}
	specific, code := h.Execute(nil, requests, states)
	if !specific || code == 0 {
		t.Fatal("startup failure hidden")
	}
	close(states)
	for state := range states {
		if state.State == svc.Running {
			t.Fatal("running before successful startup")
		}
	}
}

func TestPendingProgressJoinsBeforeReturn(t *testing.T) {
	states := make(chan svc.Status, 4)
	want := errors.New("startup failure")
	if err := pendingProgress(states, svc.StartPending, 90000, func() error { return want }); err != want {
		t.Fatal(err)
	}
	first := <-states
	if first.State != svc.StartPending || first.CheckPoint != 1 || first.WaitHint != 90000 {
		t.Fatal(first)
	}
	select {
	case late := <-states:
		t.Fatal("late pending status", late)
	default:
	}
}

type startupServiceStub struct {
	statuses []svc.Status
	startErr error
	starts   int
	queries  int
}

func (s *startupServiceStub) Start(...string) error {
	s.starts++
	return s.startErr
}

func (s *startupServiceStub) Query() (svc.Status, error) {
	index := min(s.queries, len(s.statuses)-1)
	s.queries++
	return s.statuses[index], nil
}

func TestStartServiceWaitsForRunning(t *testing.T) {
	for _, tt := range []struct {
		name   string
		states []svc.State
		err    error
		starts int
	}{
		{"request then wait", []svc.State{svc.Stopped, svc.StartPending, svc.Running}, nil, 1},
		{"join pending start", []svc.State{svc.StartPending, svc.Running}, nil, 0},
		{"already running", []svc.State{svc.Running}, nil, 0},
		{"concurrent start", []svc.State{svc.Stopped, svc.StartPending, svc.Running}, windows.ERROR_SERVICE_ALREADY_RUNNING, 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			stub := &startupServiceStub{startErr: tt.err}
			for _, state := range tt.states {
				stub.statuses = append(stub.statuses, svc.Status{State: state})
			}
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if err := startService(ctx, stub); err != nil {
				t.Fatal(err)
			}
			if stub.starts != tt.starts || stub.queries != len(tt.states) {
				t.Fatalf("got %d start requests and %d status queries", stub.starts, stub.queries)
			}
		})
	}
}

func TestStartServiceReportsStartupFailure(t *testing.T) {
	stub := &startupServiceStub{statuses: []svc.Status{
		{State: svc.Stopped},
		{State: svc.StartPending},
		{State: svc.Stopped, Win32ExitCode: uint32(windows.ERROR_SERVICE_SPECIFIC_ERROR), ServiceSpecificExitCode: 1},
	}}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	err := startService(ctx, stub)
	if err == nil || !strings.Contains(err.Error(), "Windows exit 1066, service exit 1") {
		t.Fatalf("expected SCM exit codes, got %v", err)
	}
}

func TestStartServiceTimesOutWhilePending(t *testing.T) {
	stub := &startupServiceStub{statuses: []svc.Status{{State: svc.StartPending}}}
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Millisecond)
	defer cancel()
	if err := startService(ctx, stub); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected startup timeout, got %v", err)
	}
	if stub.starts != 0 {
		t.Fatal("reissued a pending start")
	}
}
